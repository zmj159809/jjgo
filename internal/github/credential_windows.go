//go:build windows

package github

import (
	"encoding/base64"
	"errors"
	"golang.org/x/sys/windows"
	"os/exec"
	"syscall"
	"unsafe"
)

const CanRemember = true

func hideWindow(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

// Only the current Windows user can decrypt; never opt in to CRYPTPROTECT_LOCAL_MACHINE.
func dpapi(data []byte, encrypt bool) ([]byte, error) {
	if len(data) == 0 || len(data) > 16384 {
		return nil, errors.New("invalid credential blob")
	}
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var out windows.DataBlob
	var err error
	if encrypt {
		err = windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil {
		return nil, errors.New("Windows DPAPI could not process GitHub PAT")
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	b := unsafe.Slice(out.Data, out.Size)
	defer clear(b)
	return append([]byte(nil), b...), nil
}
func Seal(t string) (string, error) {
	if !validToken(t) {
		return "", errors.New("invalid GitHub PAT")
	}
	b := []byte(t)
	defer clear(b)
	cipher, e := dpapi(b, true)
	return base64.StdEncoding.EncodeToString(cipher), e
}
func Unseal(s string) (string, error) {
	if len(s) > 24000 {
		return "", errors.New("invalid saved PAT")
	}
	b, e := base64.StdEncoding.DecodeString(s)
	if e != nil {
		return "", errors.New("invalid saved PAT")
	}
	plain, e := dpapi(b, false)
	defer clear(plain)
	return string(plain), e
}
