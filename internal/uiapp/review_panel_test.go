package uiapp

import (
	"image"
	"math"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/review"
	"jjgo/internal/workspace"
)

func TestReviewPanelUpdatesReactivelyWithoutResettingNote(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)

	tr := i18n.NewTranslator(i18n.LocaleEn)
	a := NewApp(Options{Config: config.DefaultConfig(), Translator: tr})
	t.Cleanup(a.Close)

	dir := t.TempDir()
	entry := config.ProjectEntry{ID: "rev-proj", Name: "rev-proj", Path: dir}
	p := newProjectUIState(workspace.NewProject(entry, nil), nil, editor.DiffSplit, ViewLog, "default")
	rev := jj.Revision{
		CommitID:    "c1111111",
		ChangeID:    "ch111111",
		AuthorName:  "Alice Chen",
		AuthorEmail: "alice@example.com",
		Description: "docs: refresh onboarding",
		Mine:        false,
	}
	p.Revisions = []jj.Revision{rev}
	p.SelectedCommitID = rev.CommitID
	p.Files = []jj.ChangedFile{{Path: "a.go"}, {Path: "b.go"}}
	p.ReviewStore = review.EmptyStore(dir)
	p.ReviewNoteChangeID = rev.ChangeID
	p.ReviewNoteText = "draft note"
	p.ReviewNoteDirty = true
	p.ensureLogSignals()
	p.SelectedCommitIDSig.Set(rev.CommitID)
	a.projects[p.ID] = p
	a.setActiveProjectID(p.ID)

	tt := ui.NewTester(func() {
		a.renderLogRightPane(p)
	}, 1280, 720)
	defer tt.Close()
	defer assertCleanReactivity(t, tt)
	tt.Frame()

	unrevLabel := a.tr.T("review.action.unreviewed")
	pendingLabel := a.tr.T("review.action.pending")
	confirmedLabel := a.tr.T("review.action.confirmed")
	notePlaceholder := a.tr.T("review.note_placeholder")

	if !slices.Contains(tt.Texts(), a.tr.T("review.status.unreviewed")) {
		t.Fatalf("expected initial Unreviewed badge, texts=%q", tt.Texts())
	}
	if !slices.Contains(tt.Texts(), a.tr.Tf("review.files_progress", 0, 2)) {
		t.Fatalf("expected initial Reviewed: 0 / 2 badge, texts=%q", tt.Texts())
	}
	if p.reviewNoteTextSig == nil || p.reviewNoteTextSig.Peek() != "draft note" {
		t.Fatalf("unexpected initial note signal: %v", p.reviewNoteTextSig)
	}
	origNoteSig := p.reviewNoteTextSig

	if err := tt.Focus(notePlaceholder); err != nil {
		t.Fatalf("focus review note: %v", err)
	}
	if !tt.Focused(notePlaceholder) {
		t.Fatal("expected review note textarea to hold focus")
	}

	unrevRect, ok := tt.Find(unrevLabel)
	if !ok {
		t.Fatalf("missing button %q", unrevLabel)
	}
	pendingRect, ok := tt.Find(pendingLabel)
	if !ok {
		t.Fatalf("missing button %q", pendingLabel)
	}
	confirmedRect, ok := tt.Find(confirmedLabel)
	if !ok {
		t.Fatalf("missing button %q", confirmedLabel)
	}
	imgBefore := cloneImage(tt.Image())

	// Update store without changing selected commit (detailKey stays identical).
	if err := p.ReviewStore.SetStatus(rev, review.StatusPending, "tester@example.com"); err != nil {
		t.Fatal(err)
	}
	if err := p.ReviewStore.SetFileReviewed(rev, "a.go", "tester@example.com", true); err != nil {
		t.Fatal(err)
	}
	p.bumpData()
	tt.Frame()

	if !slices.Contains(tt.Texts(), a.tr.T("review.status.pending")) || slices.Contains(tt.Texts(), a.tr.T("review.status.unreviewed")) {
		t.Fatalf("expected Pending badge after bumpData, texts=%q", tt.Texts())
	}
	if !slices.Contains(tt.Texts(), a.tr.Tf("review.files_progress", 1, 2)) {
		t.Fatalf("expected Reviewed: 1 / 2 after bumpData, texts=%q", tt.Texts())
	}
	imgPending := cloneImage(tt.Image())
	if !rectPixelsDiffer(imgBefore, imgPending, unrevRect, 1280) {
		t.Fatal("expected Mark Unreviewed button style to update when leaving Unreviewed")
	}
	if !rectPixelsDiffer(imgBefore, imgPending, pendingRect, 1280) {
		t.Fatal("expected Mark Pending button style to update when becoming active")
	}
	if rectPixelsDiffer(imgBefore, imgPending, confirmedRect, 1280) {
		t.Fatal("expected inactive Mark Confirmed button pixels to remain unchanged")
	}
	if p.reviewNoteTextSig != origNoteSig || p.reviewNoteTextSig.Peek() != "draft note" || p.ReviewNoteText != "draft note" || !p.ReviewNoteDirty {
		t.Fatalf("note state altered on status update: sameSig=%v sig=%q text=%q dirty=%v",
			p.reviewNoteTextSig == origNoteSig, p.reviewNoteTextSig.Peek(), p.ReviewNoteText, p.ReviewNoteDirty)
	}
	if !tt.Focused(notePlaceholder) {
		t.Fatal("expected review note textarea to keep focus across review status update")
	}

	// Transition again to Confirmed + 2 / 2 reviewed files.
	if err := p.ReviewStore.SetStatus(rev, review.StatusConfirmed, "tester@example.com"); err != nil {
		t.Fatal(err)
	}
	if err := p.ReviewStore.SetFileReviewed(rev, "b.go", "tester@example.com", true); err != nil {
		t.Fatal(err)
	}
	p.bumpData()
	tt.Frame()

	if !slices.Contains(tt.Texts(), a.tr.T("review.status.confirmed")) || slices.Contains(tt.Texts(), a.tr.T("review.status.pending")) {
		t.Fatalf("expected Confirmed badge after bumpData, texts=%q", tt.Texts())
	}
	if !slices.Contains(tt.Texts(), a.tr.Tf("review.files_progress", 2, 2)) {
		t.Fatalf("expected Reviewed: 2 / 2 after bumpData, texts=%q", tt.Texts())
	}
	imgConfirmed := tt.Image()
	if !rectPixelsDiffer(imgPending, imgConfirmed, confirmedRect, 1280) {
		t.Fatal("expected Mark Confirmed button style to update when becoming active")
	}
	if p.reviewNoteTextSig != origNoteSig || p.reviewNoteTextSig.Peek() != "draft note" || !tt.Focused(notePlaceholder) {
		t.Fatal("expected note text and focus to stay preserved after confirming")
	}
}

func cloneImage(src image.Image) *image.NRGBA {
	b := src.Bounds()
	dst := image.NewNRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dst.Set(x, y, src.At(x, y))
		}
	}
	return dst
}

func rectPixelsDiffer(a, b image.Image, r ui.Rect, logicalW float32) bool {
	bounds := a.Bounds()
	scale := float64(bounds.Dx()) / float64(logicalW)
	x0 := max(bounds.Min.X, int(math.Floor(float64(r.X)*scale)))
	y0 := max(bounds.Min.Y, int(math.Floor(float64(r.Y)*scale)))
	x1 := min(bounds.Max.X, int(math.Ceil(float64(r.X+r.W)*scale)))
	y1 := min(bounds.Max.Y, int(math.Ceil(float64(r.Y+r.H)*scale)))
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			ar, ag, ab, aa := a.At(x, y).RGBA()
			br, bg, bb, ba := b.At(x, y).RGBA()
			if ar != br || ag != bg || ab != bb || aa != ba {
				return true
			}
		}
	}
	return false
}
