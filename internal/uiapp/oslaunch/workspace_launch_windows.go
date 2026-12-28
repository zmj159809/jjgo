package oslaunch

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const shellExecuteNoAssociation = 31

var shell32 = windows.NewLazySystemDLL("shell32.dll")

type openAsInfo struct {
	file  *uint16
	class *uint16
	flags uint32
}

// LaunchWorkspacePath 在 Windows 上通过 ShellExecuteW 打开目录或文件（无关联时弹出“打开方式”对话框）。
func LaunchWorkspacePath(absolute string, directory, edit bool) error {
	if edit && directory {
		return errors.New("cannot edit a directory")
	}
	if !edit && !directory {
		absolute = filepath.Dir(absolute)
	}
	return workspaceShellExecute("open", absolute)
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
	// Shell 处理程序与“打开方式”对话框可能会使用 COM。
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	initErr := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE)
	if initErr == nil || errors.Is(initErr, syscall.Errno(1)) { // S_FALSE
		defer windows.CoUninitialize()
	}

	result, _, _ := shell32.NewProc("ShellExecuteW").Call(
		0,
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(pathPtr)),
		0,
		0,
		uintptr(windows.SW_SHOWNORMAL),
	)
	if result > 32 {
		return nil
	}
	if result == shellExecuteNoAssociation {
		return workspaceOpenWithDialog(pathPtr)
	}
	return fmt.Errorf("Windows could not open %q (ShellExecute error %d)", absolute, result)
}

func workspaceOpenWithDialog(pathPtr *uint16) error {
	info := openAsInfo{file: pathPtr, flags: 1 | 4} // 允许应用注册并执行所选应用
	result, _, _ := shell32.NewProc("SHOpenWithDialog").Call(0, uintptr(unsafe.Pointer(&info)))
	if int32(result) < 0 {
		return fmt.Errorf("Open With dialog failed (HRESULT 0x%08X)", uint32(result))
	}
	return nil
}
