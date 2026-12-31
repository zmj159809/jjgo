//go:build windows

package config

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
)

type osFileLock struct {
	file *os.File
}

func (l *osFileLock) Unlock() error {
	if l == nil || l.file == nil {
		return nil
	}
	var ol windows.Overlapped
	unlockErr := windows.UnlockFileEx(windows.Handle(l.file.Fd()), 0, 1, 0, &ol)
	closeErr := l.file.Close()
	l.file = nil
	if unlockErr != nil {
		return unlockErr
	}
	return closeErr
}

// acquireFileLock obtains an exclusive cross-process lock on lockPath without
// modifying or unlinking the lock file. Returns busyErr when ctx expires or
// timeout elapses before the lock becomes available.
func acquireFileLock(ctx context.Context, lockPath string, timeout time.Duration, busyErr error) (FileLock, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dir := filepath.Dir(lockPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create lock dir %q: %w", dir, err)
	}
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open lock file %q: %w", lockPath, err)
	}
	deadline := time.Now().Add(timeout)
	backoff := 5 * time.Millisecond
	for {
		var ol windows.Overlapped
		err := windows.LockFileEx(
			windows.Handle(f.Fd()),
			windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
			0, 1, 0, &ol,
		)
		if err == nil {
			return &osFileLock{file: f}, nil
		}
		if !errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
			_ = f.Close()
			return nil, fmt.Errorf("lock file %q: %w", lockPath, err)
		}
		if timeout <= 0 || time.Now().After(deadline) {
			_ = f.Close()
			return nil, busyErr
		}
		remaining := time.Until(deadline)
		wait := min(backoff, remaining)
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			_ = f.Close()
			return nil, ctx.Err()
		case <-timer.C:
		}
		backoff = min(backoff*2, 30*time.Millisecond)
	}
}
