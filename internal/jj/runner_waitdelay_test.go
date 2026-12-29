package jj

import (
	"context"
	"errors"
	"os/exec"
	"testing"
	"time"
)

func TestNormalizeExecErrorWaitDelayWithZeroExit(t *testing.T) {
	t.Parallel()
	// 运行一个立即以 0 退出的命令，获取真实的 Exited() && ExitCode()==0 的 ProcessState。
	cmd := exec.Command("go", "env", "GOOS")
	if err := cmd.Run(); err != nil {
		t.Fatalf("run helper command: %v", err)
	}

	code, err := normalizeExecError(context.Background(), 5*time.Second, cmd.ProcessState, exec.ErrWaitDelay)
	if code != 0 || err != nil {
		t.Fatalf("normalizeExecError(waitdelay, exit 0) = (%d, %v), want (0, nil)", code, err)
	}

	// 已超时或已取消时，即使退出码为 0 也必须保留错误。
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	code, err = normalizeExecError(canceledCtx, 5*time.Second, cmd.ProcessState, exec.ErrWaitDelay)
	if err == nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("normalizeExecError(canceled, waitdelay, exit 0) = (%d, %v), want canceled error", code, err)
	}

	// state 为 nil 时不能吞掉 ErrWaitDelay。
	code, err = normalizeExecError(context.Background(), 5*time.Second, nil, exec.ErrWaitDelay)
	if code != -1 || !errors.Is(err, exec.ErrWaitDelay) {
		t.Fatalf("normalizeExecError(nil state, waitdelay) = (%d, %v), want (-1, ErrWaitDelay)", code, err)
	}
}
