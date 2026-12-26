//go:build windows

package procutil

import (
	"context"
	"errors"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// RunWithJob 在 Windows 上以挂起状态启动子进程，先绑定到关闭即终止的 Job Object
// 再恢复主线程运行，并在取消时终止整棵进程树，防止孙进程逃逸。
func RunWithJob(ctx context.Context, cmd *exec.Cmd, hideWindow bool) error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = windows.CloseHandle(job)
	}()

	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		return err
	}

	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	if hideWindow {
		cmd.SysProcAttr.HideWindow = true
		cmd.SysProcAttr.CreationFlags |= windows.CREATE_NO_WINDOW
	}
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_SUSPENDED

	// 使用互斥锁串行化取消回调与 AssignProcessToJobObject，避免退化为仅杀父进程。
	var mu sync.Mutex
	var cancelled bool
	cmd.Cancel = func() error {
		mu.Lock()
		cancelled = true
		termErr := windows.TerminateJobObject(job, 1)
		mu.Unlock()
		return termErr
	}

	if err = cmd.Start(); err != nil {
		return err
	}

	pid := uint32(cmd.Process.Pid)
	procHandle, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, pid)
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

	mu.Lock()
	if cancelled || ctx.Err() != nil {
		mu.Unlock()
		_ = windows.TerminateProcess(procHandle, 1)
		_ = windows.CloseHandle(procHandle)
		if waitErr := cmd.Wait(); waitErr != nil {
			return waitErr
		}
		return ctx.Err()
	}
	err = windows.AssignProcessToJobObject(job, procHandle)
	mu.Unlock()
	_ = windows.CloseHandle(procHandle)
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

	if resumeErr := resumeProcessThreads(pid); resumeErr != nil {
		mu.Lock()
		wasCancelled := cancelled
		mu.Unlock()
		if !wasCancelled && ctx.Err() == nil {
			_ = windows.TerminateJobObject(job, 1)
			_ = cmd.Wait()
			return resumeErr
		}
	}

	return cmd.Wait()
}

func resumeProcessThreads(pid uint32) error {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer func() {
		_ = windows.CloseHandle(snap)
	}()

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
				_, resErr := windows.ResumeThread(th)
				_ = windows.CloseHandle(th)
				if resErr != nil {
					if firstErr == nil {
						firstErr = resErr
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
		return errors.New("suspended process has no threads to resume")
	}
	return nil
}
