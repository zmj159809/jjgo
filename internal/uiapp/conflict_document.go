package uiapp

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/jj"
)

const noTrailingNewlineSuffix = " (no terminating newline)"

type conflictSide struct {
	Label             string
	Text              string
	NoTrailingNewline bool
	Lines             []string
	Selected          []bool
	Applied           bool
}

type mergeBlock struct {
	left, right, result editor.State
	done                bool

	addedSides           []conflictSide
	removedBases         []conflictSide
	leftSideIdx          int
	rightSideIdx         int
	hasNoTrailingNewline bool

	baseText      string
	leftText      string
	rightText     string
	leftLines     []string
	rightLines    []string
	leftSelected  []bool
	rightSelected []bool
	leftApplied   bool
	rightApplied  bool
}

type conflictDocument struct {
	common                []string
	blocks                []mergeBlock
	original              string
	filePath              string
	fullResultEdited      bool
	mergeState            conflictMergeState
	kind                  jj.ConflictKind
	sideLabels            []string
	addedTypes            []string
	hasExecMismatch       bool
	targetExecutable      bool
	hasNoTrailingNewline  bool
	modifyDeleteShowMerge bool
}

var startMarker = regexp.MustCompile(`^<<<<<<< conflict ([1-9][0-9]*) of ([1-9][0-9]*)$`)
var unsafeConflict = errors.New("unsupported or ambiguous conflict markers; use a JJ merge tool instead")

func markerLike(line string) bool {
	for _, s := range []string{"<<<<<<<", ">>>>>>>", "+++++++", "-------", "|||||||", "=======", "%%%%%%%", `\\\\\\\`} {
		if strings.HasPrefix(line, s) {
			return true
		}
	}
	return false
}

func blockEditor(text string, ro bool) editor.State {
	return editor.State{Buffer: editor.NewBuffer(text), ReadOnly: ro}
}

// splitConflictLines 按换行符切分文本并保留每行原始 EOL；空文本返回 nil。
func splitConflictLines(text string) []string {
	if text == "" {
		return nil
	}
	parts := strings.SplitAfter(text, "\n")
	if len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	return parts
}

func parseConflictSideHeader(rawLabel string) (label string, noEOL bool) {
	if strings.HasSuffix(rawLabel, noTrailingNewlineSuffix) {
		return strings.TrimSuffix(rawLabel, noTrailingNewlineSuffix), true
	}
	if rawLabel == "(no terminating newline)" {
		return "", true
	}
	return rawLabel, false
}

func stripSingleTrailingEOL(s string) string {
	if strings.HasSuffix(s, "\r\n") {
		return strings.TrimSuffix(s, "\r\n")
	}
	return strings.TrimSuffix(s, "\n")
}

// 解析 JJ 的 ui.conflict-marker-style="snapshot" 多方快照格式。
// 公共文本保留为原始切片（含其换行符），不重新 diff 各侧内容。
func parseConflictDocument(text string) (*conflictDocument, error) {
	if len(text) > 1<<20 || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return nil, unsafeConflict
	}
	lines := strings.SplitAfter(text, "\n")
	d := new(conflictDocument)
	common := 0
	total := 0
	for i := 0; i < len(lines); {
		line := strings.TrimRight(lines[i], "\r\n")
		m := startMarker.FindStringSubmatch(line)
		if m == nil {
			if markerLike(line) {
				return nil, unsafeConflict
			}
			i++
			continue
		}
		n, err1 := strconv.Atoi(m[1])
		count, err2 := strconv.Atoi(m[2])
		if err1 != nil || err2 != nil || n != len(d.blocks)+1 || count < n || count > 256 || (total != 0 && total != count) {
			return nil, unsafeConflict
		}
		total = count
		d.common = append(d.common, strings.Join(lines[common:i], ""))
		i++

		endMarker := fmt.Sprintf(">>>>>>> conflict %d of %d ends", n, count)
		var added, removed []conflictSide
		blockNoEOL := false
		expectAdded := true
		for {
			if i >= len(lines) {
				return nil, unsafeConflict
			}
			hdr := strings.TrimRight(lines[i], "\r\n")
			if !expectAdded && len(added) >= 2 && hdr == endMarker {
				i++
				break
			}
			mark := "------- "
			if expectAdded {
				mark = "+++++++ "
			}
			if !strings.HasPrefix(hdr, mark) {
				return nil, unsafeConflict
			}
			label, noEOL := parseConflictSideHeader(hdr[len(mark):])
			i++
			start := i
			for i < len(lines) && !markerLike(lines[i]) {
				i++
			}
			sectionText := strings.Join(lines[start:i], "")
			if noEOL {
				sectionText = stripSingleTrailingEOL(sectionText)
				blockNoEOL = true
			}
			sideLines := splitConflictLines(sectionText)
			side := conflictSide{
				Label:             label,
				Text:              sectionText,
				NoTrailingNewline: noEOL,
				Lines:             sideLines,
				Selected:          make([]bool, len(sideLines)),
			}
			if expectAdded {
				added = append(added, side)
			} else {
				removed = append(removed, side)
			}
			expectAdded = !expectAdded
		}
		common = i

		if blockNoEOL {
			d.hasNoTrailingNewline = true
		}
		b := mergeBlock{
			addedSides:           added,
			removedBases:         removed,
			leftSideIdx:          0,
			rightSideIdx:         len(added) - 1,
			hasNoTrailingNewline: blockNoEOL,
		}
		base := b.baseChoiceText()
		b.baseText = base
		b.result = blockEditor(base, false)
		b.refreshViewSides()
		d.blocks = append(d.blocks, b)
	}
	if total == 0 || total != len(d.blocks) {
		return nil, unsafeConflict
	}
	d.common = append(d.common, strings.Join(lines[common:], ""))
	if len(d.blocks) > 0 {
		d.sideLabels = make([]string, len(d.blocks[0].addedSides))
		for i, s := range d.blocks[0].addedSides {
			d.sideLabels[i] = s.Label
		}
	}
	return d, nil
}

func bufferText(b *editor.Buffer) string {
	var s strings.Builder
	_, _ = b.WriteTo(&s)
	return s.String()
}

func (b *mergeBlock) baseChoiceText() string {
	if len(b.removedBases) > 0 {
		return b.removedBases[0].Text
	}
	return ""
}

func (b *mergeBlock) syncViewSidesToAdded() {
	if b.leftSideIdx >= 0 && b.leftSideIdx < len(b.addedSides) {
		b.addedSides[b.leftSideIdx].Selected = slices.Clone(b.leftSelected)
		b.addedSides[b.leftSideIdx].Applied = b.leftApplied
	}
	if b.rightSideIdx >= 0 && b.rightSideIdx < len(b.addedSides) && b.rightSideIdx != b.leftSideIdx {
		b.addedSides[b.rightSideIdx].Selected = slices.Clone(b.rightSelected)
		b.addedSides[b.rightSideIdx].Applied = b.rightApplied
	}
}

func (b *mergeBlock) refreshViewSides() {
	if len(b.addedSides) == 0 {
		return
	}
	ls := &b.addedSides[b.leftSideIdx]
	rs := &b.addedSides[b.rightSideIdx]
	b.left = blockEditor(ls.Text, true)
	b.right = blockEditor(rs.Text, true)
	b.leftText = ls.Text
	b.rightText = rs.Text
	b.leftLines = ls.Lines
	b.rightLines = rs.Lines
	b.leftSelected = slices.Clone(ls.Selected)
	b.rightSelected = slices.Clone(rs.Selected)
	b.leftApplied = ls.Applied
	b.rightApplied = rs.Applied
}

func (b *mergeBlock) selectViewSides(leftIdx, rightIdx int) {
	if len(b.addedSides) == 0 {
		return
	}
	b.syncViewSidesToAdded()
	n := len(b.addedSides)
	b.leftSideIdx = max(0, min(leftIdx, n-1))
	b.rightSideIdx = max(0, min(rightIdx, n-1))
	b.refreshViewSides()
}

func (b *mergeBlock) accept(src *editor.State) {
	text := bufferText(src.Buffer)
	b.result = blockEditor(text, false)
	b.done = true
	b.leftApplied = src == &b.left
	b.rightApplied = src == &b.right
	if b.leftSideIdx == b.rightSideIdx && (b.leftApplied || b.rightApplied) {
		b.leftApplied = true
		b.rightApplied = true
	}
	for i := range b.addedSides {
		b.addedSides[i].Applied = (b.leftApplied && i == b.leftSideIdx) || (b.rightApplied && i == b.rightSideIdx)
	}
}

func (b *mergeBlock) acceptSide(idx int) {
	if idx < 0 || idx >= len(b.addedSides) {
		return
	}
	b.result = blockEditor(b.addedSides[idx].Text, false)
	b.done = true
	for i := range b.addedSides {
		b.addedSides[i].Applied = i == idx
	}
	b.leftApplied = idx == b.leftSideIdx
	b.rightApplied = idx == b.rightSideIdx
}

func (b *mergeBlock) acceptBase() {
	b.result = blockEditor(b.baseChoiceText(), false)
	b.done = true
	b.leftApplied = false
	b.rightApplied = false
	for i := range b.addedSides {
		b.addedSides[i].Applied = false
	}
}

func (b *mergeBlock) hasSelected(right bool) bool {
	flags := b.leftSelected
	if right {
		flags = b.rightSelected
	}
	for _, on := range flags {
		if on {
			return true
		}
	}
	return false
}

func (b *mergeBlock) selectedText(right bool) string {
	lines, flags := b.leftLines, b.leftSelected
	if right {
		lines, flags = b.rightLines, b.rightSelected
	}
	var out strings.Builder
	for i, line := range lines {
		if i < len(flags) && flags[i] {
			out.WriteString(line)
		}
	}
	return out.String()
}

func (b *mergeBlock) toggleLine(right bool, idx int) {
	if right {
		if idx >= 0 && idx < len(b.rightSelected) {
			b.rightSelected[idx] = !b.rightSelected[idx]
			if b.rightSideIdx == b.leftSideIdx && idx < len(b.leftSelected) {
				b.leftSelected[idx] = b.rightSelected[idx]
			}
			if b.rightSideIdx >= 0 && b.rightSideIdx < len(b.addedSides) && idx < len(b.addedSides[b.rightSideIdx].Selected) {
				b.addedSides[b.rightSideIdx].Selected[idx] = b.rightSelected[idx]
			}
		}
		return
	}
	if idx >= 0 && idx < len(b.leftSelected) {
		b.leftSelected[idx] = !b.leftSelected[idx]
		if b.leftSideIdx == b.rightSideIdx && idx < len(b.rightSelected) {
			b.rightSelected[idx] = b.leftSelected[idx]
		}
		if b.leftSideIdx >= 0 && b.leftSideIdx < len(b.addedSides) && idx < len(b.addedSides[b.leftSideIdx].Selected) {
			b.addedSides[b.leftSideIdx].Selected[idx] = b.leftSelected[idx]
		}
	}
}

// applySelectedLines 将勾选的行按“左在上、右在下”的稳定顺序写入本块结果。
// 若该侧无任何勾选行，返回 false 且不修改块状态。
// 当左右两栏指向同一侧时，只写入一次以避免重复行。
func (b *mergeBlock) applySelectedLines(right bool) (string, bool) {
	if !b.hasSelected(right) {
		return "", false
	}
	sameSide := b.leftSideIdx == b.rightSideIdx
	if right {
		b.rightApplied = true
		if sameSide {
			b.leftApplied = true
		}
		if b.rightSideIdx >= 0 && b.rightSideIdx < len(b.addedSides) {
			b.addedSides[b.rightSideIdx].Applied = true
		}
	} else {
		b.leftApplied = true
		if sameSide {
			b.rightApplied = true
		}
		if b.leftSideIdx >= 0 && b.leftSideIdx < len(b.addedSides) {
			b.addedSides[b.leftSideIdx].Applied = true
		}
	}
	var leftPart, rightPart string
	if sameSide {
		leftPart = b.selectedText(right)
	} else {
		if b.leftApplied && b.hasSelected(false) {
			leftPart = b.selectedText(false)
		}
		if b.rightApplied && b.hasSelected(true) {
			rightPart = b.selectedText(true)
		}
	}
	var out strings.Builder
	out.WriteString(leftPart)
	if leftPart != "" && rightPart != "" && !strings.HasSuffix(leftPart, "\n") {
		out.WriteByte('\n')
	}
	out.WriteString(rightPart)
	text := out.String()
	b.result = blockEditor(text, false)
	b.done = true
	return text, true
}

func (d *conflictDocument) isMultiSided() bool {
	if d == nil {
		return false
	}
	if d.kind == jj.ConflictMultiSided {
		return true
	}
	for i := range d.blocks {
		if len(d.blocks[i].addedSides) >= 3 {
			return true
		}
	}
	return false
}

func (d *conflictDocument) isModifyDelete() bool {
	return d != nil && d.kind == jj.ConflictModifyDelete
}

func (d *conflictDocument) isAddAdd() bool {
	return d != nil && d.kind == jj.ConflictAddAdd
}

func (d *conflictDocument) presentSideIdx() int {
	if d == nil || len(d.blocks) == 0 {
		return 0
	}
	if len(d.addedTypes) > 0 {
		for i, tok := range d.addedTypes {
			if tok != "absent" && i < len(d.blocks[0].addedSides) {
				return i
			}
		}
		return 0
	}
	for i := range d.blocks[0].addedSides {
		for bi := range d.blocks {
			if i < len(d.blocks[bi].addedSides) && d.blocks[bi].addedSides[i].Text != "" {
				return i
			}
		}
	}
	return 0
}

func (d *conflictDocument) acceptAllBase() {
	if d == nil {
		return
	}
	for i := range d.blocks {
		d.blocks[i].acceptBase()
	}
	d.fullResultEdited = false
}

func (d *conflictDocument) acceptAllSide(idx int) {
	if d == nil {
		return
	}
	for i := range d.blocks {
		d.blocks[i].acceptSide(idx)
	}
	d.fullResultEdited = false
}

func (d *conflictDocument) applyEntryMeta(entry jj.ConflictEntry) {
	if d == nil {
		return
	}
	d.kind = entry.Kind
	d.addedTypes = slices.Clone(entry.Added)
	d.hasExecMismatch = entry.HasExecMismatch
	d.targetExecutable = slices.Contains(entry.Added, "file+x")
}

func (d *conflictDocument) switchViewSides(leftIdx, rightIdx int) {
	if d == nil {
		return
	}
	for i := range d.blocks {
		d.blocks[i].selectViewSides(leftIdx, rightIdx)
	}
	if d.mergeState.ready {
		d.mergeState.sidePanesDirty = true
	}
}

func parseConflictDocumentForEntry(text string, entry jj.ConflictEntry) (*conflictDocument, error) {
	// jj 0.48.0 对「一侧为 0 字节空文件、另一侧已删除」的 Modify/Delete 冲突，
	// 在 snapshot/git/diff 所有标记风格下均输出 0 字节空字符串。
	if strings.TrimSpace(text) == "" && entry.Kind == jj.ConflictModifyDelete {
		return buildEmptyModifyDeleteDocument(entry), nil
	}
	d, err := parseConflictDocument(text)
	if err != nil {
		return nil, err
	}
	d.applyEntryMeta(entry)
	return d, nil
}

func buildEmptyModifyDeleteDocument(entry jj.ConflictEntry) *conflictDocument {
	sideCount := max(2, len(entry.Added))
	sides := make([]conflictSide, sideCount)
	labels := make([]string, sideCount)
	for i := range sideCount {
		label := "empty file"
		if i < len(entry.Added) && entry.Added[i] == "absent" {
			label = "absent"
		}
		sides[i] = conflictSide{Label: label}
		labels[i] = label
	}
	base := conflictSide{Label: "base"}
	b := mergeBlock{
		left:         blockEditor("", true),
		right:        blockEditor("", true),
		result:       blockEditor("", false),
		addedSides:   sides,
		removedBases: []conflictSide{base},
		leftSideIdx:  0,
		rightSideIdx: sideCount - 1,
	}
	d := &conflictDocument{
		common:     []string{"", ""},
		blocks:     []mergeBlock{b},
		filePath:   entry.Path,
		sideLabels: labels,
	}
	d.applyEntryMeta(entry)
	return d
}

func (d *conflictDocument) resultText() (string, error) {
	for i := range d.blocks {
		if !d.blocks[i].done {
			return "", fmt.Errorf("conflict %d is not marked complete", i+1)
		}
	}
	if d.fullResultEdited && d.mergeState.resultEd.Buffer != nil {
		return bufferText(d.mergeState.resultEd.Buffer), nil
	}
	var out strings.Builder
	for i := range d.blocks {
		out.WriteString(d.common[i])
		out.WriteString(bufferText(d.blocks[i].result.Buffer))
	}
	out.WriteString(d.common[len(d.blocks)])
	return out.String(), nil
}

func (d *conflictDocument) dirty() bool {
	if d != nil {
		if d.fullResultEdited {
			return true
		}
		for i := range d.blocks {
			if d.blocks[i].done || d.blocks[i].result.Buffer.Modified() {
				return true
			}
		}
	}
	return false
}
