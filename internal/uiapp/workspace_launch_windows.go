package uiapp

import (
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

func isWindowsShortcutExt(ext string) bool {
	return strings.EqualFold(ext, ".lnk") || strings.EqualFold(ext, ".url")
}

func openWindowsNotepad(absolute string) error {
	sysdir, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(sysdir, "notepad.exe"), absolute)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func launchWorkspacePath(absolute string, directory, edit bool) error {
	if !edit {
		if !directory {
			absolute = filepath.Dir(absolute)
		}
		return workspaceShellExecute("open", absolute)
	}
	if directory {
		return errors.New("cannot edit a directory")
	}
	if isWindowsShortcutExt(filepath.Ext(absolute)) {
		return openWindowsNotepad(absolute)
	}
	if err := workspaceShellExecute("edit", absolute); err == nil {
		return nil
	} else {
		if noteErr := openWindowsNotepad(absolute); noteErr != nil {
			return errors.Join(err, noteErr)
		}
		return nil
	}
}

func workspaceShellExecute(verb, absolute string) error {
	verbPtr, err := syscall.UTF16PtrFromString(verb)
	if err != nil {
		return err
	}
	pathPtr, err := syscall.UTF16PtrFromString(absolute)
	if err != nil {
		return err
	}
	// A shell handler may use COM. Initialize STA on the OS thread that
	// services this call, pairing both S_OK and S_FALSE with uninitialize.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	initErr := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE)
	if initErr == nil || errors.Is(initErr, syscall.Errno(1)) { // S_FALSE
		defer windows.CoUninitialize()
	}
	return windows.ShellExecute(0, verbPtr, pathPtr, nil, nil, windows.SW_SHOWNORMAL)
}
