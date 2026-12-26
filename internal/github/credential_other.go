//go:build !windows

package github

import (
	"errors"
	"os/exec"
)

// CanRemember 报告当前平台是否支持持久化加密保存 GitHub PAT。
const CanRemember = false

func hideWindow(*exec.Cmd) {}

// Seal 在非 Windows 平台返回错误（持久化保存依赖 Windows DPAPI）。
func Seal(string) (string, error) {
	return "", errors.New("persistent GitHub PAT storage requires Windows DPAPI")
}

// Unseal 在非 Windows 平台返回错误（解密已保存令牌依赖 Windows DPAPI）。
func Unseal(string) (string, error) { return "", errors.New("saved GitHub PAT requires Windows DPAPI") }
