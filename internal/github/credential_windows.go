//go:build windows

package github

import (
	"encoding/base64"
	"errors"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
	"jjgo/internal/secret"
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
	cipher, e := secret.ProtectDPAPI(b)
	if e != nil {
		return "", errors.New("Windows DPAPI could not process GitHub PAT")
	}
	return base64.StdEncoding.EncodeToString(cipher), nil
}

// Unseal 使用 Windows DPAPI 解密此前通过 Seal 保存的 Base64 编码 GitHub PAT。
func Unseal(s string) (string, error) {
	if len(s) > 28000 {
		return "", errors.New("invalid saved PAT")
	}
	b, e := base64.StdEncoding.DecodeString(s)
	if e != nil || len(b) == 0 {
		return "", errors.New("invalid saved PAT")
	}
	plain, e := secret.UnprotectDPAPI(b)
	if e != nil {
		return "", errors.New("Windows DPAPI could not process GitHub PAT")
	}
	defer clear(plain)
	if secret.IsAIEnvelope(plain) {
		return "", errors.New("invalid saved PAT")
	}
	return string(plain), nil
}

func hideWindow(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}
