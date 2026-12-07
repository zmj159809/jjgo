package jj

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/editor"
)

// PartialEditorFlag starts the app in the subprocess mode used by JJ's diff editor.
const PartialEditorFlag = "--jjgo-partial-editor"

const (
	maxPartialFile = 32 << 20
	maxPartialPlan = 32 << 20
)

type PartialAction string

const (
	PartialSplit   PartialAction = "split"
	PartialSquash  PartialAction = "squash"
	PartialRestore PartialAction = "restore"
)

// PartialChange identifies the displayed diff and which of its hunks to apply.
type PartialChange struct {
	OpID     string
	CommitID string
	Path     string
	Patch    editor.FilePatch
	Selected []bool
	Action   PartialAction
	Message  string
}

type partialEditPlan struct {
	Path     string
	Patch    editor.FilePatch
	Selected []bool
	Restore  bool
}

// SupportsPartialChange reports whether a patch has text hunks for a single existing path.
func SupportsPartialChange(path string, patch editor.FilePatch) bool {
	if !fs.ValidPath(path) || path == "." || normalizeRepoPath(path) != path ||
		patch.Binary || patch.OldName != path || patch.NewName != path ||
		patch.OldMode != patch.NewMode || len(patch.Hunks) == 0 {
		return false
	}
	_, err := filepath.Localize(path)
	return err == nil
}

// ApplyPartialChange lets JJ update its repo using a diff editor that applies the selected hunks.
func (c *Client) ApplyPartialChange(ctx context.Context, change PartialChange) error {
	if !validHexID(change.OpID, 128) || !(validHexID(change.CommitID, 40) || validHexID(change.CommitID, 64)) {
		return errors.New("select a concrete revision and operation before applying hunks")
	}
	plan := partialEditPlan{
		Path: change.Path, Patch: change.Patch, Selected: change.Selected,
		Restore: change.Action == PartialRestore,
	}
	if err := plan.validate(); err != nil {
		return err
	}
	currentOp, err := c.CurrentOpID(ctx, true)
	if err != nil {
		return err
	}
	if currentOp != change.OpID {
		return errors.New("the repository changed after this diff loaded; refresh it and select the hunks again")
	}
	target := change.CommitID + " & ::visible_heads()"
	revs, err := c.LogLite(ctx, change.OpID, target, 1)
	if err != nil {
		return err
	}
	if len(revs) != 1 || revs[0].CommitID != change.CommitID || revs[0].Root || revs[0].Immutable {
		return errors.New("select a visible, mutable revision before applying hunks")
	}
	if revs[0].CurrentWorkingCopy {
		target += " & @"
	}
	types := c.Runner.Run(ctx, RunRequest{
		Dir: c.RepoPath, MaxStdoutBytes: 64 << 10,
		Args: []string{"diff", "--at-op=" + change.OpID, "-r", change.CommitID, "--types", "--", filesetPath(change.Path)},
	})
	if err := resultError("inspect the selected path", types); err != nil {
		return err
	}
	// The three diff-editor directories can contain platform-specific representations of symlinks.
	if types.StdoutTruncated || !strings.HasPrefix(types.Stdout, "FF ") {
		return errors.New("select a path that is a regular file in both revisions")
	}
	paths := []string{change.Path}
	var args []string
	switch change.Action {
	case PartialSplit:
		args = SplitArgs(SplitOptions{CommitID: target, Message: change.Message, Paths: paths})
	case PartialSquash:
		args = SquashArgs(SquashOptions{FromCommitID: target, UseDestMessage: true, Paths: paths})
	case PartialRestore:
		args = RestoreArgs(target, paths...)
	default:
		return fmt.Errorf("unsupported hunk action %q", change.Action)
	}

	bin, err := os.Executable()
	if err != nil {
		return err
	}
	data, err := json.Marshal(plan)
	if err != nil {
		return err
	}
	if len(data) > maxPartialPlan {
		return errors.New("the diff is too large to apply selected hunks")
	}
	planDir, err := os.MkdirTemp("", "jjgo-hunks-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(planDir)
	planPath, err := filepath.Abs(filepath.Join(planDir, "plan.json"))
	if err != nil {
		return err
	}
	if err := os.WriteFile(planPath, data, 0o600); err != nil {
		return err
	}

	// Encode the path so '$left', '$right', and '$output' in temp directory names stay literal.
	encodedPath := base64.RawURLEncoding.EncodeToString([]byte(planPath))
	tool := "jjgo-hunks-" + strings.ToLower(rand.Text())
	key := "merge-tools." + tool
	args = slices.Insert(args, 1,
		"--tool", tool,
		"--config", key+".program="+tomlConfigString(bin),
		"--config", key+".edit-args=["+tomlConfigString(PartialEditorFlag)+","+tomlConfigString(encodedPath)+`,"$left","$right","$output"]`,
	)
	res := c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: args})
	return resultError("jj "+string(change.Action), res)
}

func validHexID(id string, length int) bool {
	if len(id) != length {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func (plan partialEditPlan) validate() error {
	if !SupportsPartialChange(plan.Path, plan.Patch) {
		return errors.New("select text hunks from a modified file")
	}
	if len(plan.Selected) != len(plan.Patch.Hunks) || !slices.Contains(plan.Selected, true) {
		return errors.New("select at least one hunk")
	}
	return nil
}

// RunPartialEditor writes JJ's temporary output for its three-pane external diff editor.
func RunPartialEditor(args []string) error {
	if len(args) != 4 {
		return errors.New("expected a hunk plan and three JJ diff directories")
	}
	planPath, err := base64.RawURLEncoding.DecodeString(args[0])
	if err != nil || !filepath.IsAbs(string(planPath)) {
		return errors.New("invalid hunk plan path")
	}
	file, err := os.Open(string(planPath))
	if err != nil {
		return err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxPartialPlan+1))
	if err != nil {
		return err
	}
	if len(data) > maxPartialPlan {
		return errors.New("the hunk plan is too large")
	}
	var plan partialEditPlan
	if err := json.Unmarshal(data, &plan); err != nil {
		return err
	}
	if err := plan.validate(); err != nil {
		return err
	}
	return plan.edit(args[1], args[2], args[3])
}

func (plan partialEditPlan) edit(leftDir, rightDir, outputDir string) error {
	nativePath, err := filepath.Localize(plan.Path)
	if err != nil {
		return err
	}
	left, err := os.OpenRoot(leftDir)
	if err != nil {
		return err
	}
	defer left.Close()
	right, err := os.OpenRoot(rightDir)
	if err != nil {
		return err
	}
	defer right.Close()
	output, err := os.OpenRoot(outputDir)
	if err != nil {
		return err
	}
	defer output.Close()
	leftText, leftInfo, err := readPartialFile(left, nativePath)
	if err != nil {
		return err
	}
	rightText, rightInfo, err := readPartialFile(right, nativePath)
	if err != nil {
		return err
	}
	outputText, outputInfo, err := readPartialFile(output, nativePath)
	if err != nil {
		return err
	}
	if outputText != rightText || os.SameFile(outputInfo, rightInfo) || os.SameFile(outputInfo, leftInfo) {
		return errors.New("the JJ diff editor output does not match the expected working file")
	}
	oldText, newText := leftText, rightText
	if plan.Restore {
		oldText, newText = rightText, leftText
	}
	full, err := plan.Patch.Apply(oldText)
	if err != nil || full != newText {
		return errors.New("the displayed diff no longer matches the two revisions; refresh it and try again")
	}
	partial := plan.Patch
	partial.Hunks = make([]editor.PatchHunk, 0, len(plan.Patch.Hunks))
	for i, hunk := range plan.Patch.Hunks {
		if plan.Selected[i] != plan.Restore {
			partial.Hunks = append(partial.Hunks, hunk)
		}
	}
	updated, err := partial.Apply(oldText)
	if err != nil {
		return fmt.Errorf("apply hunks to the JJ diff editor output: %w", err)
	}
	return writePartialFile(output, nativePath, updated, outputInfo.Mode().Perm())
}

func readPartialFile(root *os.Root, path string) (string, fs.FileInfo, error) {
	info, err := root.Lstat(path)
	if err != nil {
		return "", nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxPartialFile {
		return "", nil, errors.New("the selected file must be a regular text file no larger than 32 MiB")
	}
	file, err := root.Open(path)
	if err != nil {
		return "", nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return "", nil, err
	}
	if !os.SameFile(info, opened) {
		return "", nil, errors.New("the selected file changed while opening the diff")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxPartialFile+1))
	if err != nil {
		return "", nil, err
	}
	text := string(data)
	if len(data) > maxPartialFile || !utf8.Valid(data) || strings.IndexByte(text, 0) >= 0 {
		return "", nil, errors.New("the selected file must be UTF-8 text no larger than 32 MiB")
	}
	return text, info, nil
}

func writePartialFile(output *os.Root, path, text string, perm fs.FileMode) error {
	tmp := filepath.Join(filepath.Dir(path), ".jjgo-hunks-"+strings.ToLower(rand.Text()))
	file, err := output.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	defer output.Remove(tmp)
	_, writeErr := io.WriteString(file, text)
	if err := errors.Join(writeErr, file.Chmod(perm), file.Close()); err != nil {
		return err
	}
	return output.Rename(tmp, path)
}
