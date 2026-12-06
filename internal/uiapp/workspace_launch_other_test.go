//go:build !windows

package uiapp

import (
	"slices"
	"testing"
)

func TestSplitEditorCommand(t *testing.T) {
	args, err := splitEditorCommand(`'/opt/my editor/bin' --wait "file type" empty\ argument ''`)
	want := []string{"/opt/my editor/bin", "--wait", "file type", "empty argument", ""}
	if err != nil || !slices.Equal(args, want) {
		t.Fatalf("splitEditorCommand = %q, %v, want %q", args, err, want)
	}
	for _, command := range []string{`vim 'incomplete`, `vim trailing\`, `'' --wait`} {
		if _, err := splitEditorCommand(command); err == nil {
			t.Errorf("accepted invalid editor command %q", command)
		}
	}
}
