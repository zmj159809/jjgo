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

// PartialChange identifies a displayed file diff and its selected hunks or changed lines.
type PartialChange struct {
	OpID          string
	CommitID      string
	Path          string
	Patch         editor.FilePatch
	Selected      []bool
	SelectedLines [][]bool
	Action        PartialAction
	Message       string
}

type partialEditPlan struct {
	Path          string
	Patch         editor.FilePatch
	Selected      []bool
	SelectedLines [][]bool
	Files         []partialEditFile
	Restore       bool
}

type partialEditFile struct {
	Path          string
	Patch         editor.FilePatch
	Selected      []bool
	SelectedLines [][]bool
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

// ApplyPartialChange applies a single file's selected diff through JJ's diff editor.
func (c *Client) ApplyPartialChange(ctx context.Context, change PartialChange) error {
	return c.ApplyPartialChanges(ctx, []PartialChange{change})
}

// ApplyPartialChanges applies selected hunks from one or more files in one JJ operation.
func (c *Client) ApplyPartialChanges(ctx context.Context, changes []PartialChange) error {
	if len(changes) == 0 {
		return errors.New("select at least one file before applying hunks")
	}
	first := changes[0]
	if !validHexID(first.OpID, 128) || !(validHexID(first.CommitID, 40) || validHexID(first.CommitID, 64)) {
		return errors.New("select a concrete revision and operation before applying hunks")
	}
	paths := make([]string, 0, len(changes))
	files := make([]partialEditFile, 0, len(changes))
	for _, change := range changes {
		if change.OpID != first.OpID || change.CommitID != first.CommitID || change.Action != first.Action {
			return errors.New("selected files must belong to the same revision and operation")
		}
		file := partialEditFile{Path: change.Path, Patch: change.Patch, Selected: change.Selected, SelectedLines: change.SelectedLines}
		plan := partialEditPlan{Path: file.Path, Patch: file.Patch, Selected: file.Selected, SelectedLines: file.SelectedLines}
		if err := plan.validate(); err != nil {
			return fmt.Errorf("%s: %w", change.Path, err)
		}
		paths = append(paths, change.Path)
		files = append(files, file)
	}
	paths = normalizeRepoPaths(paths)
	if len(paths) != len(files) {
		return errors.New("selected file paths must be unique")
	}
	currentOp, err := c.CurrentOpID(ctx, true)
	if err != nil {
		return err
	}
	if currentOp != first.OpID {
		return errors.New("the repository changed after this diff loaded; refresh it and select the hunks again")
	}
	target := first.CommitID + " & ::visible_heads()"
	revs, err := c.LogLite(ctx, first.OpID, target, 1)
	if err != nil {
		return err
	}
	if len(revs) != 1 || revs[0].CommitID != first.CommitID || revs[0].Root || revs[0].Immutable {
		return errors.New("select a visible, mutable revision before applying hunks")
	}
	if revs[0].CurrentWorkingCopy {
		target += " & @"
	}
	for _, path := range paths {
		types := c.Runner.Run(ctx, RunRequest{
			Dir: c.RepoPath, MaxStdoutBytes: 64 << 10,
			Args: []string{"diff", "--at-op=" + first.OpID, "-r", first.CommitID, "--types", "--", filesetPath(path)},
		})
		if err := resultError("inspect the selected path", types); err != nil {
			return err
		}
		if types.StdoutTruncated || !strings.HasPrefix(types.Stdout, "FF ") {
			return errors.New("select paths that are regular text files in both revisions")
		}
	}

	var args []string
	switch first.Action {
	case PartialSplit:
		args = SplitArgs(SplitOptions{CommitID: target, Message: first.Message, Paths: paths})
	case PartialSquash:
		args = SquashArgs(SquashOptions{FromCommitID: target, UseDestMessage: true, Paths: paths})
	case PartialRestore:
		args = RestoreArgs(target, paths...)
	default:
		return fmt.Errorf("unsupported hunk action %q", first.Action)
	}

	bin, err := os.Executable()
	if err != nil {
		return err
	}
	plan := partialEditPlan{Files: files, Restore: first.Action == PartialRestore}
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
	encodedPath := base64.RawURLEncoding.EncodeToString([]byte(planPath))
	tool := "jjgo-hunks-" + strings.ToLower(rand.Text())
	key := "merge-tools." + tool
	args = slices.Insert(args, 1,
		"--tool", tool,
		"--config", key+".program="+tomlConfigString(bin),
		"--config", key+".edit-args=["+tomlConfigString(PartialEditorFlag)+","+tomlConfigString(encodedPath)+`,"$left","$right","$output"]`,
	)
	res := c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: args})
	return resultError("jj "+string(first.Action), res)
}

func validHexID(id string, length int) bool {
	if len(id) != length {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func (plan partialEditPlan) validate() error {
	files := plan.files()
	if len(files) == 0 {
		return errors.New("select at least one file before applying hunks")
	}
	seen := make(map[string]struct{}, len(files))
	for _, file := range files {
		if !SupportsPartialChange(file.Path, file.Patch) {
			return fmt.Errorf("%s: select text hunks from a modified file", file.Path)
		}
		if _, ok := seen[file.Path]; ok {
			return errors.New("selected file paths must be unique")
		}
		seen[file.Path] = struct{}{}
		if !partialFileHasSelection(file) {
			return fmt.Errorf("%s: select at least one hunk", file.Path)
		}
	}
	return nil
}

func partialFileHasSelection(file partialEditFile) bool {
	if len(file.Selected) == len(file.Patch.Hunks) && slices.Contains(file.Selected, true) {
		return true
	}
	if len(file.SelectedLines) != len(file.Patch.Hunks) {
		return false
	}
	for i, selected := range file.SelectedLines {
		if len(selected) != len(file.Patch.Hunks[i].Lines) {
			continue
		}
		for j, line := range file.Patch.Hunks[i].Lines {
			if selected[j] && (strings.HasPrefix(line, "+") || strings.HasPrefix(line, "-")) {
				return true
			}
		}
	}
	return false
}

func (plan partialEditPlan) files() []partialEditFile {
	if len(plan.Files) > 0 {
		return plan.Files
	}
	return []partialEditFile{{Path: plan.Path, Patch: plan.Patch, Selected: plan.Selected, SelectedLines: plan.SelectedLines}}
}

// RunPartialEditor writes selected file diffs to JJ's temporary diff-editor output.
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
	for _, file := range plan.files() {
		nativePath, err := filepath.Localize(file.Path)
		if err != nil {
			return err
		}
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
		full, err := file.Patch.Apply(oldText)
		if err != nil || full != newText {
			return errors.New("the displayed diff no longer matches the two revisions; refresh it and try again")
		}
		partial := selectedPartialPatch(file, plan.Restore)
		updated, err := partial.Apply(oldText)
		if err != nil {
			return fmt.Errorf("apply hunks to the JJ diff editor output: %w", err)
		}
		if err := writePartialFile(output, nativePath, updated, outputInfo.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}

func selectedPartialPatch(file partialEditFile, restore bool) editor.FilePatch {
	partial := file.Patch
	partial.Hunks = make([]editor.PatchHunk, 0, len(file.Patch.Hunks))
	for i, hunk := range file.Patch.Hunks {
		if i < len(file.Selected) && file.Selected[i] {
			if !restore {
				partial.Hunks = append(partial.Hunks, hunk)
			}
			continue
		}
		if i >= len(file.SelectedLines) || len(file.SelectedLines[i]) != len(hunk.Lines) {
			if restore {
				partial.Hunks = append(partial.Hunks, hunk)
			}
			continue
		}
		oldPos, newPos := max(0, hunk.OldStart-1), max(0, hunk.NewStart-1)
		var lines []string
		oldCount, newCount := 0, 0
		startOld, startNew := 0, 0
		lastLineSelected := false
		flush := func() {
			if len(lines) == 0 {
				return
			}
			partial.Hunks = append(partial.Hunks, editor.PatchHunk{
				OldStart: patchRangeStart(startOld, oldCount), OldLines: oldCount,
				NewStart: patchRangeStart(startNew, newCount), NewLines: newCount,
				Section: hunk.Section, Lines: slices.Clone(lines),
			})
			lines = nil
			oldCount, newCount = 0, 0
			lastLineSelected = false
		}
		for lineIndex, line := range hunk.Lines {
			if strings.HasPrefix(line, "\\") {
				if len(lines) > 0 && lastLineSelected {
					lines = append(lines, line)
				}
				continue
			}
			if strings.HasPrefix(line, "+") || strings.HasPrefix(line, "-") {
				if file.SelectedLines[i][lineIndex] != restore {
					if len(lines) == 0 {
						startOld, startNew = oldPos, newPos
					}
					lines = append(lines, line)
					if line[0] == '-' {
						oldCount++
						oldPos++
					} else {
						newCount++
						newPos++
					}
					lastLineSelected = true
				} else {
					flush()
					if line[0] == '-' {
						oldPos++
					} else {
						newPos++
					}
				}
				continue
			}
			if line != "" && line[0] == ' ' {
				flush()
				oldPos++
				newPos++
			}
		}
		flush()
	}
	return partial
}

func patchRangeStart(position, count int) int {
	if count == 0 {
		return position
	}
	return position + 1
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
