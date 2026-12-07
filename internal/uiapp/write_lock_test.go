package uiapp

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestWriteLockSurvivesConcurrentReadRefreshAndGuard_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir := createRealTestRepo(t)
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	a.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo loaded", func() bool {
		p := a.activeProject()
		return p != nil && !p.Loading && p.OpID != ""
	})
	a.WaitIdle()
	q.drain(tt)
	p := a.activeProject()

	writeStarted := make(chan struct{})
	releaseWrite := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseWrite) }) }
	t.Cleanup(release)

	a.runWriteOp(p, "toast.described", func(context.Context, *jj.Client) error {
		close(writeStarted)
		<-releaseWrite
		return nil
	})
	<-writeStarted
	if !p.Loading {
		t.Fatalf("expected p.Loading=true while write op is active")
	}

	waitForPost := func(desc string) {
		t.Helper()
		deadline := time.NewTimer(10 * time.Second)
		defer deadline.Stop()
		for {
			if q.drain(tt) {
				return
			}
			select {
			case <-q.notify:
			case <-deadline.C:
				t.Fatalf("timed out waiting for %s", desc)
			}
		}
	}

	a.refreshProjectAtOp(p, p.OpID)
	waitForPost("refreshProjectAtOp completion")
	if !p.Loading || p.BusyMsg == "" {
		t.Fatalf("refreshProjectAtOp cleared Loading=%v BusyMsg=%q while write op is active", p.Loading, p.BusyMsg)
	}
	var overlapAfterWatcher atomic.Bool
	a.runWriteOp(p, "", func(context.Context, *jj.Client) error {
		overlapAfterWatcher.Store(true)
		return nil
	})
	if overlapAfterWatcher.Load() {
		t.Fatalf("concurrent write op started after refreshProjectAtOp while first write was active")
	}

	a.RefreshLogOnly(p)
	waitForPost("RefreshLogOnly completion")
	if !p.Loading || p.BusyMsg == "" {
		t.Fatalf("RefreshLogOnly cleared Loading=%v BusyMsg=%q while write op is active", p.Loading, p.BusyMsg)
	}
	var overlapAfterLogOnly atomic.Bool
	a.runWriteOp(p, "", func(context.Context, *jj.Client) error {
		overlapAfterLogOnly.Store(true)
		return nil
	})
	if overlapAfterLogOnly.Load() {
		t.Fatalf("concurrent write op started after RefreshLogOnly while first write was active")
	}

	var guardProceeded atomic.Bool
	a.guardNonSelfRewrite(p, "@", func() {
		guardProceeded.Store(true)
	})
	a.runMergeWithGuard(p, []string{"@", "@-"}, "blocked merge")
	if guardProceeded.Load() {
		t.Fatalf("guardNonSelfRewrite proceeded while write op is still running")
	}
	if !p.Loading {
		t.Fatalf("guard check cleared p.Loading while write op is still running")
	}

	release()
	waitUntil(t, tt, q, "first write and post-write refresh finished", func() bool {
		return !p.Loading && p.BusyMsg == ""
	})
	a.WaitIdle()
	q.drain(tt)

	var nextWriteRan atomic.Bool
	a.runWriteOp(p, "", func(context.Context, *jj.Client) error {
		nextWriteRan.Store(true)
		return nil
	})
	waitUntil(t, tt, q, "subsequent write finished", func() bool {
		return nextWriteRan.Load() && !p.Loading
	})
}

func TestGuardLockSurvivesConcurrentRefresh_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir := createRealTestRepo(t)
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	a.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo loaded", func() bool {
		p := a.activeProject()
		return p != nil && !p.Loading && p.OpID != ""
	})
	a.WaitIdle()
	q.drain(tt)
	p := a.activeProject()

	proceeded := atomic.Bool{}
	a.guardNonSelfRewrite(p, "@", func() {
		a.runWriteOp(p, "", func(context.Context, *jj.Client) error {
			proceeded.Store(true)
			return nil
		})
	})
	if !p.Loading {
		t.Fatalf("expected p.Loading=true while guard is active")
	}
	a.RefreshLogOnly(p)
	waitUntil(t, tt, q, "guard proceeded into write and completed", func() bool {
		return proceeded.Load() && !p.Loading
	})
}
