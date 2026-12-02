package jj

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

func TestDoctorRemoteCredentialsNeverLogged(t *testing.T) {
	dir, r, c := initTestJJRepo(t)
	ctx := context.Background()
	r.ClearLogs()
	token := "do-not-log-test-marker"
	for _, u := range []string{"https://" + token + "@example.invalid/repo", "HTTPS://user:" + token + "@example.invalid/repo", "https://example.invalid/repo?key=" + token, "ssh://user:" + token + "@example.invalid/repo"} {
		for _, f := range []func(context.Context, string, string) error{c.RemoteAdd, c.RemoteSetURL} {
			if err := f(ctx, "origin", u); err == nil || strings.Contains(err.Error(), token) {
				t.Fatal("unsafe URL was accepted or echoed")
			}
		}
	}
	if len(r.Logs()) != 0 {
		t.Fatal("unsafe URL reached runner")
	}
	for _, u := range []string{"https://example.invalid/repo", "git@example.invalid:repo", "ssh://git@example.invalid/repo", `C:\src\repo`} {
		if !RemoteURLSafeForLog(u) {
			t.Errorf("rejected %q", u)
		}
	}
	// Simulate an externally configured repository, bypassing the app's validation.
	raw := "https://" + token + "@example.invalid/repo"
	cmd := exec.Command("jj", "git", "remote", "add", "origin", raw)
	cmd.Dir = dir
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	op, err := c.CurrentOpID(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	r.ClearLogs()
	var observed CommandLogEntry
	r.SetOnCommand(func(e CommandLogEntry) { observed = e })
	rows, err := c.Remotes(ctx, op)
	if err != nil || len(rows) != 1 || rows[0].URL != raw {
		t.Fatal("remote list did not return unmodified result", err)
	}
	entries := r.Logs()
	if len(entries) != 1 || !strings.Contains(entries[0].Command, "--at-op=") || entries[0] != observed || strings.Contains(fmt.Sprint(entries), token) {
		t.Fatal("unsafe or incomplete remote list history")
	}
}
