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
}
type conflictDocument struct {
	common   []string
	blocks   []mergeBlock
	original string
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

// Parse only JJ's numbered two-sided snapshot format. Keep common text as raw
// slices, including its line endings, rather than re-diffing the sides ourselves.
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
		d.blocks = append(d.blocks, mergeBlock{left: blockEditor(sides[0], true), right: blockEditor(sides[2], true), result: blockEditor(sides[1], false)})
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
	b.result = blockEditor(bufferText(src.Buffer), false)
	b.done = true
}
func (d *conflictDocument) resultText() (string, error) {
	var out strings.Builder
	for i := range d.blocks {
		b := &d.blocks[i]
		if !b.done {
			return "", fmt.Errorf("conflict %d is not marked complete", i+1)
		}
		out.WriteString(d.common[i])
		out.WriteString(bufferText(b.result.Buffer))
	}
	out.WriteString(d.common[len(d.blocks)])
	return out.String(), nil
}
func (d *conflictDocument) dirty() bool {
	if d != nil {
		for i := range d.blocks {
			if d.blocks[i].done || d.blocks[i].result.Buffer.Modified() {
				return true
			}
		}
	}
	return false
}
