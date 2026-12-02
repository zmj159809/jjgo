//go:build !windows

package github

import (
	"errors"
	"os/exec"
)

const CanRemember = false

func hideWindow(*exec.Cmd) {}
func Seal(string) (string, error) {
	return "", errors.New("persistent GitHub PAT storage requires Windows DPAPI")
}
func Unseal(string) (string, error) { return "", errors.New("saved GitHub PAT requires Windows DPAPI") }
