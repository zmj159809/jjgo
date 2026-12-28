package uiapp

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/editor"
)

type mergeBlock struct {
	left, right, result editor.State
	done                bool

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
	common           []string
	blocks           []mergeBlock
	original         string
	filePath         string
	fullResultEdited bool
	mergeState       conflictMergeState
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

// 仅解析 JJ 的带编号双侧快照格式。公共文本保留为原始切片（含其换行符），
// 而不是自行重新 diff 两侧内容。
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
		n, _ := strconv.Atoi(m[1])
		count, _ := strconv.Atoi(m[2])
		if n != len(d.blocks)+1 || count < n || count > 256 || (total != 0 && total != count) {
			return nil, unsafeConflict
		}
		total = count
		d.common = append(d.common, strings.Join(lines[common:i], ""))
		i++
		var sides [3]string
		for s, mark := range []string{"+++++++ ", "------- ", "+++++++ "} {
			if i >= len(lines) || !strings.HasPrefix(lines[i], mark) || strings.Contains(lines[i], "(no terminating newline)") {
				return nil, unsafeConflict
			}
			i++
			start := i
			for i < len(lines) && !markerLike(lines[i]) {
				i++
			}
			sides[s] = strings.Join(lines[start:i], "")
		}
		if i >= len(lines) || strings.TrimRight(lines[i], "\r\n") != fmt.Sprintf(">>>>>>> conflict %d of %d ends", n, count) {
			return nil, unsafeConflict
		}
		i++
		common = i
		leftLines := splitConflictLines(sides[0])
		rightLines := splitConflictLines(sides[2])
		d.blocks = append(d.blocks, mergeBlock{
			left:          blockEditor(sides[0], true),
			right:         blockEditor(sides[2], true),
			result:        blockEditor(sides[1], false),
			baseText:      sides[1],
			leftText:      sides[0],
			rightText:     sides[2],
			leftLines:     leftLines,
			rightLines:    rightLines,
			leftSelected:  make([]bool, len(leftLines)),
			rightSelected: make([]bool, len(rightLines)),
		})
	}
	if total == 0 || total != len(d.blocks) {
		return nil, unsafeConflict
	}
	d.common = append(d.common, strings.Join(lines[common:], ""))
	return d, nil
}

func bufferText(b *editor.Buffer) string {
	var s strings.Builder
	_, _ = b.WriteTo(&s)
	return s.String()
}

func (b *mergeBlock) accept(src *editor.State) {
	text := bufferText(src.Buffer)
	b.result = blockEditor(text, false)
	b.done = true
	b.leftApplied = src == &b.left
	b.rightApplied = src == &b.right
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
		}
		return
	}
	if idx >= 0 && idx < len(b.leftSelected) {
		b.leftSelected[idx] = !b.leftSelected[idx]
	}
}

// applySelectedLines 将勾选的行按“左在上、右在下”的稳定顺序写入本块结果。
// 若该侧无任何勾选行，返回 false 且不修改块状态。
func (b *mergeBlock) applySelectedLines(right bool) (string, bool) {
	if !b.hasSelected(right) {
		return "", false
	}
	if right {
		b.rightApplied = true
	} else {
		b.leftApplied = true
	}
	var leftPart, rightPart string
	if b.leftApplied && b.hasSelected(false) {
		leftPart = b.selectedText(false)
	}
	if b.rightApplied && b.hasSelected(true) {
		rightPart = b.selectedText(true)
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

func (d *conflictDocument) resultText() (string, error) {
	for i := range d.blocks {
		if !d.blocks[i].done {
			return "", fmt.Errorf("conflict %d is not marked complete", i+1)
		}
	}
	if d.fullResultEdited && d.mergeState.ready && d.mergeState.resultEd.Buffer != nil {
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
