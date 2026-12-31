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

// PartialEditorFlag 以 JJ diff 编辑器使用的子进程模式启动应用。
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

// PartialChange 标识所展示的文件差异及其选中的 hunk 或变更行。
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

// SupportsPartialChange 报告补丁是否包含单个现有路径的文本 hunk。
func SupportsPartialChange(path string, patch editor.FilePatch) bool {
	if !fs.ValidPath(path) || path == "." || normalizeRepoPath(path) != path ||
		patch.Binary || patch.OldName != path || patch.NewName != path ||
		patch.OldMode != patch.NewMode || len(patch.Hunks) == 0 {
		return false
	}
	_, err := filepath.Localize(path)
	return err == nil
}

// ApplyPartialChange 通过 JJ 的 diff 编辑器应用单个文件的选中差异。
func (c *Client) ApplyPartialChange(ctx context.Context, change PartialChange) error {
	return c.ApplyPartialChanges(ctx, []PartialChange{change})
}

// ApplyPartialChanges 在单次 JJ 操作中应用一个或多个文件的选中 hunk。
func (c *Client) ApplyPartialChanges(ctx context.Context, changes []PartialChange) error {
	if len(changes) == 0 {
		return errors.New("select at least one file before applying hunks")
	}
	first := changes[0]
	if !validHexID(first.OpID, 128) || !(validHexID(first.CommitID, 40) || validHexID(first.CommitID, 64)) {
		return errors.New("select a concrete revision and operation before applying hunks")
	}

	// 1. 校验选中文件归属同一操作与修订、路径唯一且补丁合法。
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

	// 2. 确认仓库操作未变化，且目标修订仍可见、可变且均为常规文本文件。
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

	// 3. 组装目标命令参数并交由内置局部编辑器执行。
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
	return c.runPartialTool(ctx, bin, args, plan, "jj "+string(first.Action))
}

// RestorePartialFast 跳过多余的预检 jj 调用，直接通过 jj restore 与内置局部编辑器还原单个 @ 文件的指定块。
// 安全性由 revset（commitID & ::visible_heads() & @）与局部编辑器的 os.Root / 补丁全文校验共同保证。
// 产生的操作记录为真实的 restore into commit（snapshot=false），在操作历史中立即可见且支持逐块 jj undo。
func (c *Client) RestorePartialFast(ctx context.Context, change PartialChange) error {
	if change.Action != PartialRestore {
		return fmt.Errorf("expected PartialRestore action, got %q", change.Action)
	}
	if !(validHexID(change.CommitID, 40) || validHexID(change.CommitID, 64)) {
		return errors.New("select a concrete revision before restoring hunks")
	}
	file := partialEditFile{
		Path:          change.Path,
		Patch:         change.Patch,
		Selected:      change.Selected,
		SelectedLines: change.SelectedLines,
	}
	plan := partialEditPlan{Files: []partialEditFile{file}, Restore: true}
	if err := plan.validate(); err != nil {
		return fmt.Errorf("%s: %w", change.Path, err)
	}
	bin, err := os.Executable()
	if err != nil {
		return err
	}
	target := change.CommitID + " & ::visible_heads() & @"
	args := RestoreArgs(target, change.Path)
	return c.runPartialTool(ctx, bin, args, plan, "jj restore")
}

// PreviewPartialRestore 基于单文件旧/新全文与 PartialRestore 变更，纯内存计算还原后的文件全文与剩余补丁。
// 返回的剩余补丁已重算所有 hunk 的 NewStart，且与 jj 局部编辑器语义字节级一致。
func PreviewPartialRestore(oldText, newText string, change PartialChange) (updatedText string, remainingPatch editor.FilePatch, err error) {
	if change.Action != PartialRestore {
		return "", editor.FilePatch{}, fmt.Errorf("expected PartialRestore action, got %q", change.Action)
	}
	file := partialEditFile{
		Path:          change.Path,
		Patch:         change.Patch,
		Selected:      change.Selected,
		SelectedLines: change.SelectedLines,
	}
	plan := partialEditPlan{Files: []partialEditFile{file}, Restore: true}
	if err := plan.validate(); err != nil {
		return "", editor.FilePatch{}, err
	}
	full, err := file.Patch.Apply(oldText)
	if err != nil || full != newText {
		return "", editor.FilePatch{}, errors.New("the displayed diff no longer matches the two revisions; refresh it and try again")
	}
	remaining := selectedPartialPatch(file, true)
	recomputePatchNewStarts(&remaining)
	updated, err := remaining.Apply(oldText)
	if err != nil {
		return "", editor.FilePatch{}, fmt.Errorf("apply remaining hunks: %w", err)
	}
	return updated, remaining, nil
}

// ScopedPartialLine 记录局部补丁中保留的一条选中变更行及对应的旧/新文件 1-based 行号。
type ScopedPartialLine struct {
	Text    string
	OldLine int
	NewLine int
}

// ScopedPartialHunk 记录局部补丁中由连续选中变更行组成的最小片段。
type ScopedPartialHunk struct {
	OldStart int
	OldLines int
	NewStart int
	NewLines int
	Lines    []ScopedPartialLine
}

// ScopedPartialPatch 是仅含选中增删行与最小位置标记（无原始 hunk 标题和无关上下文）的局部补丁。
type ScopedPartialPatch struct {
	OpID     string
	CommitID string
	Path     string
	Hunks    []ScopedPartialHunk
	Patch    string
	Added    int
	Deleted  int
}

// ExtractSelectedPartialPatch 校验 PartialChange 并复用 selectedPartialPatch 提取选中增删行。
// 输出剔除未选修改、原始 hunk Section 标题与无关上下文行，并重新计算增删行数与行号。
func ExtractSelectedPartialPatch(change PartialChange) (ScopedPartialPatch, error) {
	if err := validatePartialChangeSelection(change); err != nil {
		return ScopedPartialPatch{}, err
	}
	selected := selectedPartialPatch(partialEditFile{
		Path:          change.Path,
		Patch:         change.Patch,
		Selected:      change.Selected,
		SelectedLines: change.SelectedLines,
	}, false)
	out := ScopedPartialPatch{
		OpID:     change.OpID,
		CommitID: change.CommitID,
		Path:     change.Path,
	}
	var b strings.Builder
	for _, hunk := range selected.Hunks {
		oldPos := patchZeroStart(hunk.OldStart, hunk.OldLines)
		newPos := patchZeroStart(hunk.NewStart, hunk.NewLines)
		var lines []ScopedPartialLine
		startOld, startNew := 0, 0
		oldCount, newCount := 0, 0
		lastSelected := false
		flush := func() {
			if len(lines) == 0 {
				return
			}
			sh := ScopedPartialHunk{
				OldStart: patchRangeStart(startOld, oldCount),
				OldLines: oldCount,
				NewStart: patchRangeStart(startNew, newCount),
				NewLines: newCount,
				Lines:    lines,
			}
			out.Hunks = append(out.Hunks, sh)
			fmt.Fprintf(&b, "@@ -%s +%s @@\n", formatHunkRange(sh.OldStart, sh.OldLines), formatHunkRange(sh.NewStart, sh.NewLines))
			for _, ln := range sh.Lines {
				b.WriteString(ln.Text)
				b.WriteByte('\n')
			}
			lines = nil
			oldCount, newCount = 0, 0
			lastSelected = false
		}
		for _, line := range hunk.Lines {
			switch {
			case strings.HasPrefix(line, "\\"):
				if len(lines) > 0 && lastSelected {
					lines = append(lines, ScopedPartialLine{Text: line})
				}
			case strings.HasPrefix(line, "-"):
				if len(lines) == 0 {
					startOld, startNew = oldPos, newPos
				}
				lines = append(lines, ScopedPartialLine{Text: line, OldLine: oldPos + 1})
				oldCount++
				oldPos++
				out.Deleted++
				lastSelected = true
			case strings.HasPrefix(line, "+"):
				if len(lines) == 0 {
					startOld, startNew = oldPos, newPos
				}
				lines = append(lines, ScopedPartialLine{Text: line, NewLine: newPos + 1})
				newCount++
				newPos++
				out.Added++
				lastSelected = true
			case strings.HasPrefix(line, " "):
				flush()
				oldPos++
				newPos++
			}
		}
		flush()
	}
	if out.Added == 0 && out.Deleted == 0 {
		return ScopedPartialPatch{}, fmt.Errorf("partial change %q has no selected added or deleted lines: %w", change.Path, ErrInvalidScope)
	}
	out.Patch = b.String()
	return out, nil
}

// BuildSelectedPartialPatch 在 (opID, commitID) 快照上核对完整单文件补丁与位图，再返回仅含选中行的局部补丁。
// 补丁超限、二进制或与快照不匹配时直接返回错误，绝不退回整文件补丁。
func (c *Client) BuildSelectedPartialPatch(ctx context.Context, opID, commitID string, change PartialChange, maxBytes int64) (ScopedPartialPatch, error) {
	return c.NewChangeCollector(ChangeCollectorOptions{PatchPrefixBytes: maxBytes}).
		BuildSelectedPartialPatch(ctx, opID, commitID, change, maxBytes)
}

func verifySelectedPartialPatch(scoped ScopedPartialPatch, expected editor.FilePatch, diffRes DiffResult) (ScopedPartialPatch, error) {
	if diffRes.Binary {
		return ScopedPartialPatch{}, fmt.Errorf("%s: %w", scoped.Path, ErrPatchBinary)
	}
	if diffRes.Truncated {
		return ScopedPartialPatch{}, fmt.Errorf("%s: %w", scoped.Path, ErrPatchTruncated)
	}
	if diffRes.Patch == "" {
		return ScopedPartialPatch{}, fmt.Errorf("%s: diff missing in snapshot: %w", scoped.Path, ErrSelectionStale)
	}
	patches, err := editor.ParsePatch(diffRes.Patch)
	if err != nil || len(patches) != 1 || !filePatchesEqual(expected, patches[0]) {
		return ScopedPartialPatch{}, fmt.Errorf("%s: %w (%w)", scoped.Path, ErrPatchMismatch, ErrSelectionStale)
	}
	return scoped, nil
}

func filePatchesEqual(a, b editor.FilePatch) bool {
	if a.OldName != b.OldName || a.NewName != b.NewName ||
		a.OldMode != b.OldMode || a.NewMode != b.NewMode ||
		a.Copy != b.Copy || a.Binary != b.Binary ||
		len(a.Hunks) != len(b.Hunks) {
		return false
	}
	for i := range a.Hunks {
		ah, bh := a.Hunks[i], b.Hunks[i]
		if ah.OldStart != bh.OldStart || ah.OldLines != bh.OldLines ||
			ah.NewStart != bh.NewStart || ah.NewLines != bh.NewLines ||
			ah.Section != bh.Section || !slices.Equal(ah.Lines, bh.Lines) {
			return false
		}
	}
	return true
}

func formatHunkRange(start, count int) string {
	if count == 1 {
		return fmt.Sprintf("%d", start)
	}
	return fmt.Sprintf("%d,%d", start, count)
}

// PartialFileHasSelection 报告 change 是否至少选中了一个差异块或变更行。
// 纯上下文行（' '）和 EOF 标记行（'\'）不计为选中。
func PartialFileHasSelection(change PartialChange) bool {
	return partialFileHasSelection(partialEditFile{
		Path:          change.Path,
		Patch:         change.Patch,
		Selected:      change.Selected,
		SelectedLines: change.SelectedLines,
	})
}

// PartialChangeChunkCounts 返回 change 的（已选变更块数, 总变更块数）。
// 以 hunk 内由上下文行分隔的连续 +/- 变更块为基准；若某个变更块仅有部分行被选中，
// 则按连续选中/未选中子段拆分计数，保证部分选中时严格满足 0 < selected < total。
func PartialChangeChunkCounts(change PartialChange) (selected, total int) {
	for i, hunk := range change.Patch.Hunks {
		hunkSelected := i < len(change.Selected) && change.Selected[i]
		hasLineFlags := i < len(change.SelectedLines) && len(change.SelectedLines[i]) == len(hunk.Lines)

		var block []bool
		flush := func() {
			if len(block) == 0 {
				return
			}
			if hunkSelected {
				total++
				selected++
				block = nil
				return
			}
			if !hasLineFlags {
				total++
				block = nil
				return
			}
			allOn, allOff := true, true
			for _, on := range block {
				if on {
					allOff = false
				} else {
					allOn = false
				}
			}
			switch {
			case allOn:
				total++
				selected++
			case allOff:
				total++
			default:
				prev := block[0]
				total++
				if prev {
					selected++
				}
				for _, on := range block[1:] {
					if on != prev {
						prev = on
						total++
						if on {
							selected++
						}
					}
				}
			}
			block = nil
		}

		for j, line := range hunk.Lines {
			switch {
			case strings.HasPrefix(line, "+") || strings.HasPrefix(line, "-"):
				on := false
				if hasLineFlags {
					on = change.SelectedLines[i][j]
				}
				block = append(block, on)
			case strings.HasPrefix(line, " "):
				flush()
			}
		}
		flush()
	}
	return selected, total
}

// RunPartialEditor 将选中的文件差异写入 JJ 的临时 diff 编辑器输出目录。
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

func (c *Client) runPartialTool(ctx context.Context, bin string, args []string, plan partialEditPlan, label string) error {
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
	return resultError(label, res)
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

func (plan partialEditPlan) files() []partialEditFile {
	if len(plan.Files) > 0 {
		return plan.Files
	}
	return []partialEditFile{{Path: plan.Path, Patch: plan.Patch, Selected: plan.Selected, SelectedLines: plan.SelectedLines}}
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
		oldPos := patchZeroStart(hunk.OldStart, hunk.OldLines)
		newPos := patchZeroStart(hunk.NewStart, hunk.NewLines)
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

func recomputePatchNewStarts(patch *editor.FilePatch) {
	cumDelta := 0
	for i := range patch.Hunks {
		h := &patch.Hunks[i]
		oldZero := patchZeroStart(h.OldStart, h.OldLines)
		newZero := oldZero + cumDelta
		h.NewStart = patchRangeStart(newZero, h.NewLines)
		cumDelta += h.NewLines - h.OldLines
	}
}

func patchRangeStart(position, count int) int {
	if count == 0 {
		return position
	}
	return position + 1
}

func patchZeroStart(start, count int) int {
	if count == 0 {
		return max(0, start)
	}
	return max(0, start-1)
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

func validHexID(id string, length int) bool {
	if len(id) != length {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}
