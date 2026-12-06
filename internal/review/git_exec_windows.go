//go:build windows

package review

import (
	"context"
	"errors"
	"os/exec"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// runGitProcess starts git suspended, binds it to a kill-on-close Job Object before
// user-mode execution starts (preventing grandchildren from escaping), and resumes it.
func runGitProcess(ctx context.Context, cmd *exec.Cmd) error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(job)
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		return err
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_NO_WINDOW | windows.CREATE_SUSPENDED

	var assigned atomic.Bool
	cmd.Cancel = func() error {
		if assigned.Load() {
			return windows.TerminateJobObject(job, 1)
		}
		if cmd.Process != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	pid := uint32(cmd.Process.Pid)
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, pid)
	if err == nil {
		err = windows.AssignProcessToJobObject(job, h)
		windows.CloseHandle(h)
	}
	if err != nil {
		_ = cmd.Process.Kill()
		waitErr := cmd.Wait()
		if ctx.Err() != nil {
			if waitErr != nil {
				return waitErr
			}
			return ctx.Err()
		}
		return err
	}
	assigned.Store(true)
	if ctx.Err() != nil {
		_ = windows.TerminateJobObject(job, 1)
		return cmd.Wait()
	}
	if err = resumeProcessThreads(pid); err != nil {
		_ = windows.TerminateJobObject(job, 1)
		waitErr := cmd.Wait()
		if ctx.Err() != nil {
			if waitErr != nil {
				return waitErr
			}
			return ctx.Err()
		}
		return err
	}
	return cmd.Wait()
}

func resumeProcessThreads(pid uint32) error {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(snap)

	var te windows.ThreadEntry32
	te.Size = uint32(unsafe.Sizeof(te))
	if err := windows.Thread32First(snap, &te); err != nil {
		return err
	}
	resumed := 0
	var firstErr error
	for {
		if te.OwnerProcessID == pid {
			th, openErr := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, te.ThreadID)
			if openErr != nil {
				if firstErr == nil {
					firstErr = openErr
				}
			} else {
				_, resumeErr := windows.ResumeThread(th)
				windows.CloseHandle(th)
				if resumeErr != nil {
					if firstErr == nil {
						firstErr = resumeErr
					}
				} else {
					resumed++
				}
			}
		}
		te.Size = uint32(unsafe.Sizeof(te))
		if err := windows.Thread32Next(snap, &te); err != nil {
			if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
				break
			}
			return err
		}
	}
	if resumed == 0 {
		if firstErr != nil {
			return firstErr
		}
		return errors.New("no threads found for suspended process")
	}
	return nil
}
