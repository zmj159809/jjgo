//go:build !windows

package oslaunch

import (
	"slices"
	"testing"
)

func TestSplitEditorCommand(t *testing.T) {
	args, err := splitCommandArgs(`'/opt/my editor/bin' --wait "file type" empty\ argument ''`)
	want := []string{"/opt/my editor/bin", "--wait", "file type", "empty argument", ""}
	if err != nil || !slices.Equal(args, want) {
		t.Fatalf("splitCommandArgs = %q, %v, want %q", args, err, want)
	}
	for _, command := range []string{`vim 'incomplete`, `vim trailing\`, `'' --wait`} {
		if _, err := splitCommandArgs(command); err == nil {
			t.Errorf("accepted invalid editor command %q", command)
		}
	}
}
