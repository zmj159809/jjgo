package uiapp

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/jj"
)

func TestParseConflictDocumentAddAdd(t *testing.T) {
	t.Parallel()
	snap := strings.Join([]string{
		"<<<<<<< conflict 1 of 1",
		"+++++++ side 1 \"alpha\"",
		"alpha line 1",
		"alpha line 2",
		"------- (empty)",
		"+++++++ side 2 \"beta\"",
		"beta line 1",
		">>>>>>> conflict 1 of 1 ends",
		"",
	}, "\n")
	d, err := parseConflictDocument(snap)
	if err != nil {
		t.Fatalf("parseConflictDocument: %v", err)
	}
	d.applyEntryMeta(jj.ConflictEntry{
		Path:    "new.txt",
		Manual:  true,
		Kind:    jj.ConflictAddAdd,
		Added:   []string{"file", "file"},
		Removed: []string{"absent"},
	})
	if !d.isAddAdd() || d.isMultiSided() || d.isModifyDelete() {
		t.Fatalf("unexpected kind flags: addAdd=%v multi=%v modDel=%v", d.isAddAdd(), d.isMultiSided(), d.isModifyDelete())
	}
	b := &d.blocks[0]
	if len(b.addedSides) != 2 || len(b.removedBases) != 1 {
		t.Fatalf("sides=%d bases=%d, want 2 and 1", len(b.addedSides), len(b.removedBases))
	}
	if got := b.baseChoiceText(); got != "" {
		t.Fatalf("baseChoiceText=%q, want empty", got)
	}
	if got := bufferText(b.result.Buffer); got != "" {
		t.Fatalf("initial result=%q, want empty", got)
	}
	if !slices.Equal(d.sideLabels, []string{`side 1 "alpha"`, `side 2 "beta"`}) {
		t.Fatalf("sideLabels=%v", d.sideLabels)
	}
	b.acceptSide(1)
	got, err := d.resultText()
	if err != nil {
		t.Fatalf("resultText: %v", err)
	}
	if got != "beta line 1\n" {
		t.Fatalf("resultText=%q, want %q", got, "beta line 1\n")
	}
}

func TestParseConflictDocumentModifyDelete(t *testing.T) {
	t.Parallel()
	snap := strings.Join([]string{
		"<<<<<<< conflict 1 of 1",
		"+++++++ deleted side",
		"------- base side",
		"old line",
		"+++++++ modified side",
		"new line",
		">>>>>>> conflict 1 of 1 ends",
		"",
	}, "\n")
	d, err := parseConflictDocument(snap)
	if err != nil {
		t.Fatalf("parseConflictDocument: %v", err)
	}
	d.applyEntryMeta(jj.ConflictEntry{
		Path:            "gone.txt",
		Manual:          true,
		Kind:            jj.ConflictModifyDelete,
		Added:           []string{"absent", "file+x"},
		Removed:         []string{"file"},
		HasExecMismatch: true,
	})
	if !d.isModifyDelete() || d.isAddAdd() || d.isMultiSided() {
		t.Fatalf("unexpected kind flags: modDel=%v addAdd=%v multi=%v", d.isModifyDelete(), d.isAddAdd(), d.isMultiSided())
	}
	if !d.hasExecMismatch || !d.targetExecutable {
		t.Fatalf("exec metadata not applied: hasExecMismatch=%v targetExecutable=%v", d.hasExecMismatch, d.targetExecutable)
	}
	if got := d.presentSideIdx(); got != 1 {
		t.Fatalf("presentSideIdx=%d, want 1", got)
	}
	d.acceptAllSide(d.presentSideIdx())
	got, err := d.resultText()
	if err != nil || got != "new line\n" {
		t.Fatalf("resultText=%q err=%v, want %q", got, err, "new line\n")
	}

	// Verify presentSideIdx returns 0 when the first side holds text and the second is empty.
	snapFirst := strings.Join([]string{
		"<<<<<<< conflict 1 of 1",
		"+++++++ kept side",
		"kept",
		"------- base side",
		"old",
		"+++++++ deleted side",
		">>>>>>> conflict 1 of 1 ends",
		"",
	}, "\n")
	dFirst, err := parseConflictDocument(snapFirst)
	if err != nil {
		t.Fatalf("parseConflictDocument first: %v", err)
	}
	if got := dFirst.presentSideIdx(); got != 0 {
		t.Fatalf("presentSideIdx=%d, want 0", got)
	}
}

func TestParseConflictDocumentNoTrailingNewlineExactBytes(t *testing.T) {
	t.Parallel()
	snap := strings.Join([]string{
		"head\n",
		"<<<<<<< conflict 1 of 1\n",
		"+++++++ left (no terminating newline)\n",
		"left-no-eol\n",
		"------- base (no terminating newline)\n",
		"base-no-eol\n",
		"+++++++ right (no terminating newline)\n",
		"right-no-eol\n",
		">>>>>>> conflict 1 of 1 ends\n",
	}, "")
	d, err := parseConflictDocument(snap)
	if err != nil {
		t.Fatalf("parseConflictDocument: %v", err)
	}
	if !d.hasNoTrailingNewline || !d.blocks[0].hasNoTrailingNewline {
		t.Fatalf("expected hasNoTrailingNewline true on doc and block")
	}
	b := &d.blocks[0]
	if b.addedSides[0].Label != "left" || !b.addedSides[0].NoTrailingNewline || b.addedSides[0].Text != "left-no-eol" {
		t.Fatalf("unexpected left side: %+v", b.addedSides[0])
	}
	if b.removedBases[0].Label != "base" || !b.removedBases[0].NoTrailingNewline || b.removedBases[0].Text != "base-no-eol" {
		t.Fatalf("unexpected base side: %+v", b.removedBases[0])
	}
	if b.addedSides[1].Label != "right" || !b.addedSides[1].NoTrailingNewline || b.addedSides[1].Text != "right-no-eol" {
		t.Fatalf("unexpected right side: %+v", b.addedSides[1])
	}

	b.acceptSide(0)
	got, err := d.resultText()
	if err != nil || got != "head\nleft-no-eol" {
		t.Fatalf("acceptSide(0) resultText=%q err=%v, want %q", got, err, "head\nleft-no-eol")
	}

	d.acceptAllBase()
	got, err = d.resultText()
	if err != nil || got != "head\nbase-no-eol" {
		t.Fatalf("acceptAllBase resultText=%q err=%v, want %q", got, err, "head\nbase-no-eol")
	}

	// Verify CRLF separator stripping keeps exact byte fidelity too.
	crlf := "head\r\n<<<<<<< conflict 1 of 1\r\n+++++++ left (no terminating newline)\r\nleft-crlf\r\n------- base\r\nbase\r\n+++++++ right\r\nright\r\n>>>>>>> conflict 1 of 1 ends"
	dc, err := parseConflictDocument(crlf)
	if err != nil {
		t.Fatalf("parseConflictDocument CRLF: %v", err)
	}
	dc.blocks[0].acceptSide(0)
	got, err = dc.resultText()
	if err != nil || got != "head\r\nleft-crlf" {
		t.Fatalf("CRLF resultText=%q err=%v, want %q", got, err, "head\r\nleft-crlf")
	}
}

func TestParseConflictDocumentMultiSidedAndSwitchSides(t *testing.T) {
	t.Parallel()
	snap3 := strings.Join([]string{
		"top\n",
		"<<<<<<< conflict 1 of 2\n",
		"+++++++ side A\n",
		"a1\na2\n",
		"------- base 1\n",
		"base1\n",
		"+++++++ side B\n",
		"b1\nb2\n",
		"------- base 2\n",
		"base2\n",
		"+++++++ side C\n",
		"c1\nc2\n",
		">>>>>>> conflict 1 of 2 ends\n",
		"mid\n",
		"<<<<<<< conflict 2 of 2\n",
		"+++++++ side A\n",
		"A2\n",
		"------- base 1\n",
		"BASE2\n",
		"+++++++ side B\n",
		"B2\n",
		"------- base 2\n",
		"BASE2b\n",
		"+++++++ side C\n",
		"C2\n",
		">>>>>>> conflict 2 of 2 ends\n",
		"bot\n",
	}, "")
	d, err := parseConflictDocument(snap3)
	if err != nil {
		t.Fatalf("parseConflictDocument 3-sided: %v", err)
	}
	if !d.isMultiSided() {
		t.Fatalf("expected 3-sided doc to report isMultiSided=true")
	}
	if !slices.Equal(d.sideLabels, []string{"side A", "side B", "side C"}) {
		t.Fatalf("sideLabels=%v", d.sideLabels)
	}
	if d.blocks[0].leftSideIdx != 0 || d.blocks[0].rightSideIdx != 2 {
		t.Fatalf("default indices=(%d,%d), want (0,2)", d.blocks[0].leftSideIdx, d.blocks[0].rightSideIdx)
	}
	if got := d.blocks[0].baseChoiceText(); got != "base1\n" {
		t.Fatalf("baseChoiceText=%q, want %q", got, "base1\n")
	}

	// Toggle line on side A, switch left pane to side B, toggle line on side B, switch back to side A.
	d.mergeState.ensureInit(d, 0)
	d.blocks[0].toggleLine(false, 0)
	d.blocks[0].toggleLine(true, 1)
	d.switchViewSides(1, 2)
	if !d.mergeState.ready || !d.mergeState.sidePanesDirty {
		t.Fatalf("expected switchViewSides to keep ready=true and set sidePanesDirty=true, got ready=%v dirty=%v", d.mergeState.ready, d.mergeState.sidePanesDirty)
	}
	if d.blocks[0].leftSideIdx != 1 || d.blocks[0].leftText != "b1\nb2\n" {
		t.Fatalf("after switchViewSides(1,2): idx=%d text=%q", d.blocks[0].leftSideIdx, d.blocks[0].leftText)
	}
	if !d.blocks[0].rightSelected[1] {
		t.Fatalf("expected right side C selection preserved")
	}
	d.blocks[0].toggleLine(false, 1)
	d.switchViewSides(0, 1)
	if !d.blocks[0].leftSelected[0] {
		t.Fatalf("expected side A selection[0] preserved across switch")
	}
	if !d.blocks[0].rightSelected[1] {
		t.Fatalf("expected side B selection[1] preserved when moved to right pane")
	}

	// acceptAllBase clears fullResultEdited and resolves all blocks to removedBases[0].
	d.fullResultEdited = true
	d.acceptAllBase()
	if d.fullResultEdited {
		t.Fatalf("expected acceptAllBase to clear fullResultEdited")
	}
	got, err := d.resultText()
	if err != nil || got != "top\nbase1\nmid\nBASE2\nbot\n" {
		t.Fatalf("acceptAllBase resultText=%q err=%v", got, err)
	}

	// Test 4-sided snapshot parsing.
	snap4 := strings.Join([]string{
		"<<<<<<< conflict 1 of 1\n",
		"+++++++ s1\n", "v1\n",
		"------- b1\n", "x1\n",
		"+++++++ s2\n", "v2\n",
		"------- b2\n", "x2\n",
		"+++++++ s3\n", "v3\n",
		"------- b3\n", "x3\n",
		"+++++++ s4\n", "v4\n",
		">>>>>>> conflict 1 of 1 ends\n",
	}, "")
	d4, err := parseConflictDocument(snap4)
	if err != nil {
		t.Fatalf("parseConflictDocument 4-sided: %v", err)
	}
	if len(d4.blocks[0].addedSides) != 4 || len(d4.blocks[0].removedBases) != 3 {
		t.Fatalf("4-sided counts: added=%d removed=%d", len(d4.blocks[0].addedSides), len(d4.blocks[0].removedBases))
	}
	if d4.blocks[0].leftSideIdx != 0 || d4.blocks[0].rightSideIdx != 3 {
		t.Fatalf("4-sided default indices=(%d,%d), want (0,3)", d4.blocks[0].leftSideIdx, d4.blocks[0].rightSideIdx)
	}
	d4.acceptAllSide(2)
	got4, err := d4.resultText()
	if err != nil || got4 != "v3\n" {
		t.Fatalf("acceptAllSide(2) resultText=%q err=%v, want %q", got4, err, "v3\n")
	}
	if !d4.blocks[0].addedSides[2].Applied || d4.blocks[0].leftApplied || d4.blocks[0].rightApplied {
		t.Fatalf("unexpected applied flags: side2=%v left=%v right=%v", d4.blocks[0].addedSides[2].Applied, d4.blocks[0].leftApplied, d4.blocks[0].rightApplied)
	}
}

func TestParseConflictDocumentRejectsInvalidMultiSided(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		text string
	}{
		{"single added", "<<<<<<< conflict 1 of 1\n+++++++ a\n1\n>>>>>>> conflict 1 of 1 ends\n"},
		{"trailing base", "<<<<<<< conflict 1 of 1\n+++++++ a\n1\n------- b\n2\n>>>>>>> conflict 1 of 1 ends\n"},
		{"consecutive added", "<<<<<<< conflict 1 of 1\n+++++++ a\n1\n+++++++ b\n2\n>>>>>>> conflict 1 of 1 ends\n"},
		{"consecutive base", "<<<<<<< conflict 1 of 1\n+++++++ a\n1\n------- b1\n2\n------- b2\n3\n+++++++ c\n4\n>>>>>>> conflict 1 of 1 ends\n"},
		{"nested start", "<<<<<<< conflict 1 of 1\n+++++++ a\n<<<<<<< conflict 1 of 1\n------- b\n1\n+++++++ c\n2\n>>>>>>> conflict 1 of 1 ends\n"},
		{"too large", strings.Repeat("a", (1<<20)+1)},
		{"invalid utf8", "<<<<<<< conflict 1 of 1\n+++++++ a\n\xff\n------- b\n1\n+++++++ c\n2\n>>>>>>> conflict 1 of 1 ends\n"},
		{"nul byte", "<<<<<<< conflict 1 of 1\n+++++++ a\n\x00\n------- b\n1\n+++++++ c\n2\n>>>>>>> conflict 1 of 1 ends\n"},
		{"too many blocks", strings.Repeat("<<<<<<< conflict 1 of 257\n+++++++ a\n1\n------- b\n2\n+++++++ c\n3\n>>>>>>> conflict 1 of 257 ends\n", 1)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseConflictDocument(tc.text); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestConflictUndoRedoAcrossSideSwitch(t *testing.T) {
	t.Parallel()
	snap := strings.Join([]string{
		"<<<<<<< conflict 1 of 1\n",
		"+++++++ s1\n", "a1\na2\n",
		"------- b1\n", "base1\n",
		"+++++++ s2\n", "b1\nb2\n",
		"------- b2\n", "base2\n",
		"+++++++ s3\n", "c1\nc2\n",
		">>>>>>> conflict 1 of 1 ends\n",
	}, "")
	d, err := parseConflictDocument(snap)
	if err != nil {
		t.Fatalf("parseConflictDocument: %v", err)
	}
	s := &conflictUIState{doc: d, head: jj.ConflictHead{Commit: "abc"}, rev: jj.Revision{CommitID: "abc"}}
	p := &ProjectUIState{ActiveView: ViewConflict, ConflictUI: *s}
	app := &App{}
	d.mergeState.ensureInit(d, 0)

	// Select line 0 on side 0, record undo, then switch to sides (1, 2) and accept side 1.
	d.blocks[0].toggleLine(false, 0)
	d.mergeState.recordUndo(d, 0)
	d.switchViewSides(1, 2)
	d.blocks[0].toggleLine(false, 1)
	d.blocks[0].acceptSide(1)
	d.mergeState.ensureInit(d, 0)

	p.ConflictUI.doc = d
	if !app.undoConflictStep(p) {
		t.Fatalf("expected undoConflictStep to succeed")
	}
	b := &d.blocks[0]
	if b.leftSideIdx != 0 || b.rightSideIdx != 2 {
		t.Fatalf("after undo: sides=(%d,%d), want (0,2)", b.leftSideIdx, b.rightSideIdx)
	}
	if !b.leftSelected[0] || !b.addedSides[0].Selected[0] {
		t.Fatalf("after undo: expected side 0 line 0 selection restored")
	}
	if b.addedSides[1].Selected[1] || b.done {
		t.Fatalf("after undo: expected side 1 selection cleared and block undone")
	}
	if !d.mergeState.ready || !d.mergeState.sidePanesDirty {
		t.Fatalf("after undo across side switch: expected ready=true and sidePanesDirty=true, got ready=%v dirty=%v", d.mergeState.ready, d.mergeState.sidePanesDirty)
	}

	d.mergeState.ensureInit(d, 0)
	if !app.redoConflictStep(p) {
		t.Fatalf("expected redoConflictStep to succeed")
	}
	if b.leftSideIdx != 1 || b.rightSideIdx != 2 {
		t.Fatalf("after redo: sides=(%d,%d), want (1,2)", b.leftSideIdx, b.rightSideIdx)
	}
	if !b.leftSelected[1] || !b.addedSides[1].Selected[1] || !b.done || !b.leftApplied {
		t.Fatalf("after redo: expected side 1 selection and applied state restored: done=%v leftApplied=%v sel=%v", b.done, b.leftApplied, b.leftSelected)
	}
}

func TestPresentSideIdxUsesEntryAddedTypesForEmptyFile(t *testing.T) {
	t.Parallel()
	snap := strings.Join([]string{
		"<<<<<<< conflict 1 of 1",
		"+++++++ deleted side",
		"------- base side",
		"old line",
		"+++++++ empty present file",
		">>>>>>> conflict 1 of 1 ends",
		"",
	}, "\n")
	d, err := parseConflictDocument(snap)
	if err != nil {
		t.Fatalf("parseConflictDocument: %v", err)
	}
	d.applyEntryMeta(jj.ConflictEntry{
		Path:    "empty.txt",
		Manual:  true,
		Kind:    jj.ConflictModifyDelete,
		Added:   []string{"absent", "file"},
		Removed: []string{"file"},
	})
	if got := d.presentSideIdx(); got != 1 {
		t.Fatalf("presentSideIdx=%d, want 1 for add=absent,file with empty file", got)
	}
}

func TestSwitchViewSidesAndUndoPreserveFullResultEdited(t *testing.T) {
	t.Parallel()
	snap := strings.Join([]string{
		"header\n",
		"<<<<<<< conflict 1 of 1\n",
		"+++++++ s1\n", "a1\n",
		"------- b1\n", "base1\n",
		"+++++++ s2\n", "b1\n",
		"------- b2\n", "base2\n",
		"+++++++ s3\n", "c1\n",
		">>>>>>> conflict 1 of 1 ends\n",
		"footer\n",
	}, "")
	d, err := parseConflictDocument(snap)
	if err != nil {
		t.Fatalf("parseConflictDocument: %v", err)
	}
	d.mergeState.ensureInit(d, 0)
	editedFull := "custom-header\nmerged-body\ncustom-footer\n"
	d.mergeState.resultEd.Buffer.Edit(editor.Edit{Start: 0, End: d.mergeState.resultEd.Buffer.Len(), Text: editedFull})
	d.fullResultEdited = true
	d.blocks[0].done = true
	d.mergeState.recordUndo(d, 0)

	d.switchViewSides(1, 2)
	if !d.mergeState.ready || !d.mergeState.sidePanesDirty {
		t.Fatalf("expected ready=true and sidePanesDirty=true after switchViewSides")
	}
	if got := bufferText(d.mergeState.resultEd.Buffer); got != editedFull {
		t.Fatalf("resultEd wiped by switchViewSides: got %q, want %q", got, editedFull)
	}
	if got, err := d.resultText(); err != nil || got != editedFull {
		t.Fatalf("resultText after switchViewSides=%q err=%v, want %q", got, err, editedFull)
	}

	// Simulate frame rebuilding only side panes, then undo across side switch and verify edits stay intact.
	d.mergeState.ensureInit(d, 0)
	if d.mergeState.sidePanesDirty {
		t.Fatalf("expected ensureInit to clear sidePanesDirty")
	}
	if got := bufferText(d.mergeState.leftEd.Buffer); got != "header\nb1\nfooter\n" {
		t.Fatalf("leftEd not rebuilt for side 1: got %q", got)
	}
	if got := bufferText(d.mergeState.resultEd.Buffer); got != editedFull {
		t.Fatalf("resultEd wiped by ensureInit after side switch: got %q, want %q", got, editedFull)
	}

	d.mergeState.resultEd.Buffer.Edit(editor.Edit{Start: 0, End: d.mergeState.resultEd.Buffer.Len(), Text: "later-edit\n"})
	p := &ProjectUIState{
		ActiveView: ViewConflict,
		ConflictUI: conflictUIState{doc: d, head: jj.ConflictHead{Commit: "abc"}, rev: jj.Revision{CommitID: "abc"}},
	}
	app := &App{}
	if !app.undoConflictStep(p) {
		t.Fatalf("expected first undoConflictStep (revert later-edit) to succeed")
	}
	if d.blocks[0].leftSideIdx != 1 || d.blocks[0].rightSideIdx != 2 {
		t.Fatalf("after first undo: sides=(%d,%d), want (1,2)", d.blocks[0].leftSideIdx, d.blocks[0].rightSideIdx)
	}
	if !d.fullResultEdited || bufferText(d.mergeState.resultEd.Buffer) != editedFull {
		t.Fatalf("after first undo: fullResultEdited=%v text=%q, want true and %q", d.fullResultEdited, bufferText(d.mergeState.resultEd.Buffer), editedFull)
	}
	if !app.undoConflictStep(p) {
		t.Fatalf("expected second undoConflictStep (revert side switch) to succeed")
	}
	if d.blocks[0].leftSideIdx != 0 || d.blocks[0].rightSideIdx != 2 {
		t.Fatalf("after second undo: sides=(%d,%d), want (0,2)", d.blocks[0].leftSideIdx, d.blocks[0].rightSideIdx)
	}
	if !d.mergeState.ready || !d.mergeState.sidePanesDirty {
		t.Fatalf("after second undo: expected ready=true and sidePanesDirty=true, got ready=%v dirty=%v", d.mergeState.ready, d.mergeState.sidePanesDirty)
	}
	if !d.fullResultEdited || bufferText(d.mergeState.resultEd.Buffer) != editedFull {
		t.Fatalf("after second undo: fullResultEdited=%v text=%q, want true and %q", d.fullResultEdited, bufferText(d.mergeState.resultEd.Buffer), editedFull)
	}
	if got, err := d.resultText(); err != nil || got != editedFull {
		t.Fatalf("resultText after second undo=%q err=%v, want %q", got, err, editedFull)
	}
	d.mergeState.ensureInit(d, 0)
	if got := bufferText(d.mergeState.leftEd.Buffer); got != "header\na1\nfooter\n" {
		t.Fatalf("leftEd not rebuilt back to side 0: got %q", got)
	}
	if got := bufferText(d.mergeState.resultEd.Buffer); got != editedFull {
		t.Fatalf("resultEd wiped by ensureInit after undo: got %q, want %q", got, editedFull)
	}
}

func TestSameSideSelectionDoesNotDuplicateLines(t *testing.T) {
	t.Parallel()
	snap := strings.Join([]string{
		"<<<<<<< conflict 1 of 1\n",
		"+++++++ s1\n", "one\ntwo\n",
		"------- b1\n", "base1\n",
		"+++++++ s2\n", "alt\n",
		"------- b2\n", "base2\n",
		"+++++++ s3\n", "three\n",
		">>>>>>> conflict 1 of 1 ends\n",
	}, "")
	d, err := parseConflictDocument(snap)
	if err != nil {
		t.Fatalf("parseConflictDocument: %v", err)
	}
	b := &d.blocks[0]
	b.selectViewSides(0, 0)
	b.toggleLine(false, 0)
	if !b.rightSelected[0] || !b.addedSides[0].Selected[0] {
		t.Fatalf("expected left/right selection synced on same side: left=%v right=%v added=%v", b.leftSelected, b.rightSelected, b.addedSides[0].Selected)
	}
	txt, ok := b.applySelectedLines(false)
	if !ok || txt != "one\n" {
		t.Fatalf("applySelectedLines(false)=%q ok=%v, want %q", txt, ok, "one\n")
	}
	if !b.leftApplied || !b.rightApplied {
		t.Fatalf("expected both applied flags synced on same side: left=%v right=%v", b.leftApplied, b.rightApplied)
	}
	txt2, ok := b.applySelectedLines(true)
	if !ok || txt2 != "one\n" {
		t.Fatalf("applySelectedLines(true)=%q ok=%v, want %q without duplication", txt2, ok, "one\n")
	}
	b.toggleLine(true, 1)
	if !b.leftSelected[1] || !b.rightSelected[1] || !b.addedSides[0].Selected[1] {
		t.Fatalf("expected right toggle synced to left on same side: left=%v right=%v", b.leftSelected, b.rightSelected)
	}
	b.selectViewSides(0, 2)
	if !b.leftSelected[0] || !b.leftSelected[1] || !b.addedSides[0].Selected[0] || !b.addedSides[0].Selected[1] {
		t.Fatalf("expected selections preserved when leaving same-side view: left=%v added=%v", b.leftSelected, b.addedSides[0].Selected)
	}
}

func TestRemoveWorkspaceFileSandboxSafety(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "outside.txt")
	if err := os.WriteFile(outsideFile, []byte("keep\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Normal removal succeeds when content matches.
	subDir := filepath.Join(root, "sub")
	if err := os.MkdirAll(subDir, 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(subDir, "gone.txt")
	if err := os.WriteFile(target, []byte("expected\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := removeWorkspaceFile(root, "sub/gone.txt", "expected\n"); err != nil {
		t.Fatalf("removeWorkspaceFile normal: %v", err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("expected target removed, stat err=%v", err)
	}

	// Disk-modified file is rejected and left intact.
	modFile := filepath.Join(root, "mod.txt")
	if err := os.WriteFile(modFile, []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := removeWorkspaceFile(root, "mod.txt", "original\n"); err == nil {
		t.Fatalf("expected error on modified-on-disk file")
	}
	got, err := os.ReadFile(modFile)
	if err != nil || string(got) != "changed\n" {
		t.Fatalf("modified file was altered: %q %v", got, err)
	}

	// Path traversal, repo metadata, and directory targets are rejected.
	if err := os.MkdirAll(filepath.Join(root, "adir"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".jj"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".jj", "meta"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"../" + filepath.Base(outsideDir) + "/outside.txt", "adir", ".jj/meta", "."} {
		if err := removeWorkspaceFile(root, bad, "keep\n"); err == nil {
			t.Fatalf("expected rejection for %q", bad)
		}
	}
	if _, err := os.Stat(outsideFile); err != nil {
		t.Fatalf("outside file should still exist: %v", err)
	}

	// Symlink rejection (skip cleanly if OS forbids creating symlinks without elevation).
	linkPath := filepath.Join(root, "link.txt")
	if err := os.Symlink(outsideFile, linkPath); err == nil {
		if err := removeWorkspaceFile(root, "link.txt", "keep\n"); err == nil {
			t.Fatalf("expected rejection for symlink")
		}
		if _, err := os.Stat(outsideFile); err != nil {
			t.Fatalf("symlink target should still exist: %v", err)
		}
	}
}
