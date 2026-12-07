package jj

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestFileHistoryAndBlameAtSnapshot_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir, _, client := initTestJJRepo(t)
	ctx := context.Background()
	const path = "literal {path} & with spaces.txt"
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(message string) {
		t.Helper()
		if err := client.Commit(ctx, message); err != nil {
			t.Fatal(err)
		}
	}
	write(path, "old\r\nsame\r\nno newline")
	commit("initial content")
	write("unrelated.txt", "skip me")
	commit("unrelated change")
	write(path, "revised\r\nsame\r\nno newline")
	if err := client.Describe(ctx, "@", "new content"); err != nil {
		t.Fatal(err)
	}
	opID, latest := historySnapshot(t, client)
	write(path, "workspace changed again\n")
	historySnapshot(t, client)

	rows, err := client.FileHistory(ctx, opID, latest.CommitID, path, 10)
	if err != nil || len(rows) != 2 || rows[0].Summary() != "new content" || rows[1].Summary() != "initial content" {
		t.Fatalf("file history = %+v, err = %v", rows, err)
	}
	attribution, err := client.AnnotatedFile(ctx, opID, latest.CommitID, path, 1024)
	if err != nil || len(attribution.Lines) != 3 {
		t.Fatalf("file blame = %+v, err = %v", attribution, err)
	}
	first, second, third := attribution.Lines[0], attribution.Lines[1], attribution.Lines[2]
	if first.Line != 1 || first.Text != "revised" || first.ChangeID != rows[0].ChangeIDShort ||
		second.Line != 2 || second.Text != "same" || second.ChangeID != rows[1].ChangeIDShort ||
		third.Line != 3 || third.Text != "no newline" || third.ChangeID != rows[1].ChangeIDShort {
		t.Fatalf("expected lines and attribution at the pinned snapshot, got %+v", attribution.Lines)
	}
	limited, err := client.AnnotatedFile(ctx, opID, latest.CommitID, path, 5)
	if err != nil || !limited.Truncated || len(limited.Lines) != 0 {
		t.Fatalf("bounded file blame = %+v, err = %v", limited, err)
	}
}

func TestEvolutionInterdiffUsesActualPredecessor(t *testing.T) {
	t.Parallel()
	dir, _, client := initTestJJRepo(t)
	ctx := context.Background()
	file := filepath.Join(dir, "evolution.txt")
	if err := os.WriteFile(file, []byte("previous\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Describe(ctx, "@", "first description"); err != nil {
		t.Fatal(err)
	}
	_, older := historySnapshot(t, client)
	if err := os.WriteFile(file, []byte("newer\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	opID, newer := historySnapshot(t, client)

	entries, err := client.Evolution(ctx, opID, newer.CommitID, 10)
	if err != nil || len(entries) < 2 {
		t.Fatalf("change evolution = %+v, err = %v", entries, err)
	}
	if entries[0].CommitID != newer.CommitID || entries[0].ChangeID != older.ChangeID ||
		!slices.Contains(entries[0].Predecessors, older.CommitID) ||
		!slices.Contains(entries[0].PredecessorChangeIDs, older.ChangeID) || entries[0].Operation == "" || entries[0].Time == "" {
		t.Fatalf("expected exact predecessor and rewrite metadata, got %+v", entries[0])
	}
	diff, err := client.Interdiff(ctx, opID, older.CommitID, newer.CommitID, 1024)
	if err != nil || !strings.Contains(diff.Patch, "-previous\n") || !strings.Contains(diff.Patch, "+newer\n") {
		t.Fatalf("interdiff = %+v, err = %v", diff, err)
	}
}

func historySnapshot(t *testing.T, client *Client) (string, Revision) {
	t.Helper()
	ctx := context.Background()
	op, err := client.CurrentOpID(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := client.LogLite(ctx, op, "@", 1)
	if err != nil || len(rows) != 1 {
		t.Fatalf("working copy = %+v, err = %v", rows, err)
	}
	return op, rows[0]
}
