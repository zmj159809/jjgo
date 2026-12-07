package jj

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNodeActionTreeAndAncestry_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	t.Run("rebase", func(t *testing.T) {
		dir, r, c := initTestJJRepo(t)
		ctx := context.Background()
		run := func(args ...string) string {
			t.Helper()
			res := r.Run(ctx, RunRequest{Dir: dir, Args: args})
			if res.Err != nil {
				t.Fatalf("%v: %s", args, res.Stderr)
			}
			return strings.TrimSpace(res.Stdout)
		}
		id := func(expr string) string { return run("log", "-r", expr, "--no-graph", "-T", "commit_id") }
		put := func(name, value string) {
			t.Helper()
			if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0600); err != nil {
				t.Fatal(err)
			}
		}
		put("base", "base")
		run("describe", "-m", "base")
		base := id("@")
		run("new", "-m", "target")
		put("target", "target only")
		target := id("@")
		run("tag", "set", "-r", target, "saved")
		run("bookmark", "create", "selected", "-r", target)
		run("new", base, "-m", "wc")
		put("wc", "work")
		wc := id("@")
		run("new", "-m", "child")
		run("bookmark", "create", "child")
		run("edit", wc)
		wc = id("@")
		change := run("log", "-r", "@", "--no-graph", "-T", "change_id")
		if err := c.ApplyNodeAction(ctx, RebaseHere, wc, target); err != nil {
			t.Fatal(err)
		}
		if got := run("log", "-r", "@", "--no-graph", "-T", "change_id"); got != change {
			t.Fatalf("action changed @ change ID: %s", got)
		}
		if got := id("selected"); got != target {
			t.Fatal("target bookmark moved")
		}
		if got := id("child-"); got != base {
			t.Fatalf("moved subtree: child parent=%s, want %s", got, base)
		}
		if payload, e := os.ReadFile(filepath.Join(dir, "target")); e != nil || string(payload) != "target only" {
			t.Fatalf("missing target content: %v", e)
		}
		gotParent := id("@-")
		data, e := os.ReadFile(filepath.Join(dir, "wc"))
		if gotParent != target || e != nil || string(data) != "work" {
			t.Fatalf("rebase lost changes or used wrong parent: %s %q", gotParent, data)
		}
	})
}

func TestNodeActionRejectsStaleSources_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	for _, action := range []NodeAction{RebaseHere} {
		dir, r, c := initTestJJRepo(t)
		ctx := context.Background()
		run := func(args ...string) string {
			t.Helper()
			res := r.Run(ctx, RunRequest{Dir: dir, Args: args})
			if res.Err != nil {
				t.Fatalf("%v: %s", args, res.Stderr)
			}
			return strings.TrimSpace(res.Stdout)
		}
		id := func(expr string) string { return run("log", "-r", expr, "--no-graph", "-T", "commit_id") }
		run("describe", "-m", "target")
		target := id("@")
		run("new", "-m", "source")
		wc := id("@")
		if err := c.ApplyNodeAction(ctx, action, wc, wc); err == nil {
			t.Fatal("self accepted")
		}
		f := filepath.Join(dir, "fresh")
		if err := os.WriteFile(f, []byte("after confirmation"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := c.ApplyNodeAction(ctx, action, wc, target); err == nil {
			t.Fatal("accepted changed working tree")
		}
		if b, e := os.ReadFile(f); e != nil || string(b) != "after confirmation" {
			t.Fatal("overwrote new edits")
		}
		wc = id("@")
		run("new", "-m", "different @")
		if err := c.ApplyNodeAction(ctx, action, wc, target); err == nil {
			t.Fatal("wrote against stale @")
		}
		wc = id("@")
		run("config", "set", "--repo", "revset-aliases.\"immutable_heads()\"", "@")
		if err := c.ApplyNodeAction(ctx, action, wc, target); err == nil {
			t.Fatal("rewrote immutable source")
		}
	}
}
