//go:build !windows && !unix

package config

import (
	"context"
	"sync"
	"time"
)

var (
	fallbackLocksMu sync.Mutex
	fallbackLocks   = make(map[string]*sync.Mutex)
)

type fallbackFileLock struct {
	mu *sync.Mutex
}

func (l *fallbackFileLock) Unlock() error {
	if l == nil || l.mu == nil {
		return nil
	}
	l.mu.Unlock()
	l.mu = nil
	return nil
}

func acquireFileLock(ctx context.Context, lockPath string, timeout time.Duration, busyErr error) (FileLock, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	fallbackLocksMu.Lock()
	mu, ok := fallbackLocks[lockPath]
	if !ok {
		mu = &sync.Mutex{}
		fallbackLocks[lockPath] = mu
	}
	fallbackLocksMu.Unlock()

	deadline := time.Now().Add(timeout)
	backoff := 5 * time.Millisecond
	for {
		if mu.TryLock() {
			return &fallbackFileLock{mu: mu}, nil
		}
		if timeout <= 0 || time.Now().After(deadline) {
			return nil, busyErr
		}
		timer := time.NewTimer(min(backoff, time.Until(deadline)))
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
		backoff = min(backoff*2, 30*time.Millisecond)
	}
}
