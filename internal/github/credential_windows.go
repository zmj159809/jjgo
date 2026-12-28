//go:build windows

package github

import (
	"encoding/base64"
	"errors"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// CanRemember 报告当前平台是否支持持久化加密保存 GitHub PAT。
const CanRemember = true

// Seal 使用 Windows DPAPI 加密 GitHub PAT 并返回 Base64 编码字符串。
func Seal(t string) (string, error) {
	if !validToken(t) {
		return "", errors.New("invalid GitHub PAT")
	}
	b := []byte(t)
	defer clear(b)
	cipher, e := dpapi(b, true)
	return base64.StdEncoding.EncodeToString(cipher), e
}

// Unseal 使用 Windows DPAPI 解密此前通过 Seal 保存的 Base64 编码 GitHub PAT。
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

func hideWindow(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

// 仅当前 Windows 用户可解密；绝不启用 CRYPTPROTECT_LOCAL_MACHINE。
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
