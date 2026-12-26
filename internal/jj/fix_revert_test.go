package jj

import (
	"slices"
	"testing"
)

func TestFixAndRevertArgs(t *testing.T) {
	t.Parallel()
	if _, err := FixArgs("   "); err == nil {
		t.Fatal("expected error for empty FixArgs commitID")
	}
	fixArgs, err := FixArgs("abc123")
	if err != nil || !slices.Equal(fixArgs, []string{"fix", "-s", "abc123"}) {
		t.Fatalf("FixArgs = %v, %v", fixArgs, err)
	}
	if _, err := RevertArgs("", "@"); err == nil {
		t.Fatal("expected error for empty RevertArgs commitID")
	}
	revArgs, err := RevertArgs("def456", "")
	if err != nil || !slices.Equal(revArgs, []string{"revert", "-r", "def456", "-o", "@"}) {
		t.Fatalf("RevertArgs default = %v, %v", revArgs, err)
	}
	revArgs2, err := RevertArgs("def456", "main")
	if err != nil || !slices.Equal(revArgs2, []string{"revert", "-r", "def456", "-o", "main"}) {
		t.Fatalf("RevertArgs explicit = %v, %v", revArgs2, err)
	}
}
