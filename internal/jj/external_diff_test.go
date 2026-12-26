package jj

import (
	"errors"
	"slices"
	"testing"
)

func TestExternalDiffArgs(t *testing.T) {
	t.Parallel()
	if _, err := ExternalDiffArgs("", "op1", "", "", "abc", "a.go", false); !errors.Is(err, ErrNoDiffEditorConfigured) {
		t.Fatalf("empty tool err = %v, want ErrNoDiffEditorConfigured", err)
	}
	got, err := ExternalDiffArgs("meld", "op1", "rev1", "rev2", "", "dir/a b.go", true)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"diff", "--at-op=op1", "--tool=meld", "-w", "--from", "rev1", "--to", "rev2", "--", `root-file:"dir/a b.go"`}
	if !slices.Equal(got, want) {
		t.Fatalf("named tool args = %v, want %v", got, want)
	}
	gotCmd, err := ExternalDiffArgs(`["code","--diff","$left","$right"]`, "op2", "", "", "commit1", "x.go", false)
	if err != nil {
		t.Fatal(err)
	}
	wantCmd := []string{
		"diff", "--at-op=op2",
		`--config=merge-tools.jjgo-ext-diff.program="code"`,
		`--config=merge-tools.jjgo-ext-diff.diff-args=["--diff","$left","$right"]`,
		"--tool=jjgo-ext-diff",
		"-r", "commit1", "--", `root-file:"x.go"`,
	}
	if !slices.Equal(gotCmd, wantCmd) {
		t.Fatalf("command array args = %v, want %v", gotCmd, wantCmd)
	}
}
