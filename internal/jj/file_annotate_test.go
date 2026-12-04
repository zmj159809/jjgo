package jj

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestFileAnnotateAtOperation(t *testing.T) {
	t.Parallel()
	dir, runner, client := initTestJJRepo(t)
	ctx := context.Background()
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "with spaces.txt"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("original\nuntouched\n")
	if err := client.Commit(ctx, "first version"); err != nil {
		t.Fatal(err)
	}
	write("edited\nuntouched\n")
	op, err := client.CurrentOpID(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	write("new workspace contents\nthree\nlines\n")
	if _, err := client.CurrentOpID(ctx, true); err != nil {
		t.Fatal(err)
	}

	before, err := client.Log(ctx, op, "@-", 1)
	if err != nil || len(before) != 1 {
		t.Fatalf("log before = %#v, %v", before, err)
	}
	after, err := client.Log(ctx, op, "@", 1)
	if err != nil || len(after) != 1 {
		t.Fatalf("log after = %#v, %v", after, err)
	}
	callbacks := 0
	runner.SetOnCommand(func(CommandLogEntry) { callbacks++ })
	got, err := client.FileAnnotate(ctx, op, "@", "with spaces.txt")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[1].ChangeID != after[0].ChangeIDShort || got[2].ChangeID != before[0].ChangeIDShort {
		t.Fatalf("annotation at old operation = %#v, want line 1 %q, line 2 %q", got, after[0].ChangeIDShort, before[0].ChangeIDShort)
	}
	if got[1].DisplayAuthor() != "Test User" || got[1].Time == "" {
		t.Fatalf("expected author and modified time on line 1 annotation, got %+v", got[1])
	}
	if _, err := client.FileAnnotate(ctx, op, "@", "absent.txt"); err == nil {
		t.Fatal("missing file did not report an error")
	}
	if callbacks != 0 {
		t.Fatalf("read-only annotations emitted %d console events", callbacks)
	}
}

func TestParseFileAnnotations(t *testing.T) {
	t.Parallel()
	sample := "{\"line\":1,\"change_id\":\"qp\",\"author_name\":\"Alice\",\"author_email\":\"a@b.c\",\"time\":\"2026-12-02 15:30\"}\r\n" +
		"{\"line\":2,\"change_id\":\"xzz\",\"author_name\":\"\",\"author_email\":\"bob@b.c\",\"time\":\"2026-12-01 09:00\"}\r\n"
	got, err := parseFileAnnotations(sample)
	if err != nil || len(got) != 2 {
		t.Fatalf("parsed = %#v, %v", got, err)
	}
	if got[1].ChangeID != "qp" || got[1].DisplayAuthor() != "Alice" || got[1].Time != "2026-12-02 15:30" {
		t.Fatalf("unexpected line 1: %+v", got[1])
	}
	if got[2].ChangeID != "xzz" || got[2].DisplayAuthor() != "bob@b.c" {
		t.Fatalf("unexpected line 2 fallback author: %+v", got[2])
	}
	for _, malformed := range []string{
		"{\"line\":2,\"change_id\":\"qp\"}\n",
		"{\"line\":1,\"change_id\":\"qp\"}\n{\"line\":1,\"change_id\":\"zr\"}\n",
		"{\"line\":1,\"change_id\":\"qp\"}\n{\"line\":2,\"change_id\":\"\"}\n",
		"{\"line\":1,\"change_id\":\"hello!\"}\n",
		"{not json\n",
	} {
		if _, err := parseFileAnnotations(malformed); err == nil {
			t.Errorf("accepted malformed output %q", malformed)
		}
	}
}
