//go:build windows

package jj

import (
	"context"
	"errors"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// startAndWaitProcess starts cmd suspended, binds it to a kill-on-close Job Object
// before resuming its initial thread, and terminates the entire process tree on cancel.
func startAndWaitProcess(ctx context.Context, cmd *exec.Cmd) error {
	cmd.WaitDelay = cmdWaitDelay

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

	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_SUSPENDED,
	}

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
		_ = cmd.Wait()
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
		_ = cmd.Wait()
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
	for {
		if te.OwnerProcessID == pid {
			th, openErr := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, te.ThreadID)
			if openErr != nil {
				return openErr
			}
			_, resErr := windows.ResumeThread(th)
			_ = windows.CloseHandle(th)
			if resErr != nil {
				return resErr
			}
			resumed++
		}
		if err := windows.Thread32Next(snap, &te); err != nil {
			if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
				break
			}
			return err
		}
	}
	if resumed == 0 {
		return errors.New("suspended process has no threads to resume")
	}
	return nil
}
