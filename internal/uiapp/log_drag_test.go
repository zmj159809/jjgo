package uiapp

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
)

func TestDropActionEnabled(t *testing.T) {
	t.Parallel()
	mutA := jj.Revision{CommitID: "aaa", ChangeID: "ca"}
	mutB := jj.Revision{CommitID: "bbb", ChangeID: "cb"}
	imm := jj.Revision{CommitID: "iii", ChangeID: "ci", Immutable: true}
	root := jj.Revision{CommitID: "000", ChangeID: "00", Root: true}

	if dropActionEnabled(dropRebaseOnto, nil, mutB) {
		t.Fatal("expected empty sources to be disabled")
	}
	for _, act := range allDropActions {
		if dropActionEnabled(act, []jj.Revision{imm}, mutB) {
			t.Fatalf("expected immutable source disabled for %s", act)
		}
		if dropActionEnabled(act, []jj.Revision{root}, mutB) {
			t.Fatalf("expected root source disabled for %s", act)
		}
		if dropActionEnabled(act, []jj.Revision{mutA, mutB}, mutB) {
			t.Fatalf("expected target-in-sources disabled for %s", act)
		}
	}

	// Immutable target: rebase -r/-s/-A and merge allowed; rebase -B and squash disabled.
	for _, act := range []dropAction{dropRebaseOnto, dropRebaseSource, dropInsertAfter, dropMerge} {
		if !dropActionEnabled(act, []jj.Revision{mutA}, imm) {
			t.Fatalf("expected %s enabled onto immutable target", act)
		}
	}
	for _, act := range []dropAction{dropInsertBefore, dropSquash} {
		if dropActionEnabled(act, []jj.Revision{mutA}, imm) {
			t.Fatalf("expected %s disabled onto immutable target", act)
		}
		if dropActionEnabled(act, []jj.Revision{mutA}, root) {
			t.Fatalf("expected %s disabled onto root target", act)
		}
	}
}

func TestDropActionArgs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		st   DropActionDialogState
		want []string
	}{
		{
			name: "rebase onto single",
			st:   DropActionDialogState{SourceIDs: []string{"s1"}, TargetID: "t1", Action: dropRebaseOnto},
			want: []string{"rebase", "-r", "s1", "-o", "t1"},
		},
		{
			name: "rebase onto multi",
			st:   DropActionDialogState{SourceIDs: []string{"s2", "s1"}, TargetID: "t1", Action: dropRebaseOnto},
			want: []string{"rebase", "-r", "s2 | s1", "-o", "t1"},
		},
		{
			name: "rebase source with skip emptied",
			st:   DropActionDialogState{SourceIDs: []string{"s1"}, TargetID: "t1", Action: dropRebaseSource, SkipEmptied: true},
			want: []string{"rebase", "-s", "s1", "-o", "t1", "--skip-emptied"},
		},
		{
			name: "insert after",
			st:   DropActionDialogState{SourceIDs: []string{"s1"}, TargetID: "t1", Action: dropInsertAfter},
			want: []string{"rebase", "-r", "s1", "-A", "t1"},
		},
		{
			name: "insert before",
			st:   DropActionDialogState{SourceIDs: []string{"s1"}, TargetID: "t1", Action: dropInsertBefore},
			want: []string{"rebase", "-r", "s1", "-B", "t1"},
		},
		{
			name: "squash with -u",
			st:   DropActionDialogState{SourceIDs: []string{"s2", "s1"}, TargetID: "t1", Action: dropSquash, UseDestMessage: true},
			want: []string{"squash", "--from", "s2 | s1", "--into", "t1", "-u"},
		},
		{
			name: "squash with custom message",
			st:   DropActionDialogState{SourceIDs: []string{"s1"}, TargetID: "t1", Action: dropSquash, Message: "combined"},
			want: []string{"squash", "--from", "s1", "--into", "t1", "-m", "combined"},
		},
		{
			name: "merge target first and sources oldest-first",
			st:   DropActionDialogState{SourceIDs: []string{"newer", "older"}, TargetID: "t1", Action: dropMerge, MergeDesc: "octopus"},
			want: []string{"new", "-m", "octopus", "--", "t1", "older", "newer"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := dropActionArgs(tc.st)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("dropActionArgs() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLogDragRebaseAndImmutableGuard(t *testing.T) {
	t.Parallel()
	dir, r, client := createShortM3Repo(t, "drag-rebase")
	ctx := context.Background()
	run := func(args ...string) {
		t.Helper()
		res := r.Run(ctx, jj.RunRequest{Dir: dir, Args: args})
		if res.Err != nil {
			t.Fatalf("%v: %v %s", args, res.Err, res.Stderr)
		}
	}

	op0, _ := client.CurrentOpID(ctx, false)
	baseRevs, _ := client.Log(ctx, op0, "@-", 1)
	if len(baseRevs) == 0 {
		t.Fatal("missing @-")
	}
	baseID := baseRevs[0].CommitID

	if err := os.WriteFile(filepath.Join(dir, "target.txt"), []byte("target\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("describe", "-m", "drag target commit")
	run("new", baseID, "-m", "drag source commit")
	if err := os.WriteFile(filepath.Join(dir, "source.txt"), []byte("source\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "drag repo loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && tt.HasText("drag source commit") && tt.HasText("drag target commit")
	})
	p := app.activeProject()

	var srcRev, dstRev jj.Revision
	for _, rev := range p.Revisions {
		switch rev.Summary() {
		case "drag source commit":
			srcRev = rev
		case "drag target commit":
			dstRev = rev
		}
	}
	if srcRev.CommitID == "" || dstRev.CommitID == "" {
		t.Fatalf("missing source/target revisions: src=%+v dst=%+v", srcRev, dstRev)
	}

	// Dragging root (immutable) row must not open the drop dialog.
	rootRect, okRoot := tt.Find("(root)")
	dstRect, okDst := tt.Find("drag target commit")
	if !okRoot || !okDst {
		t.Fatalf("missing rows: okRoot=%v okDst=%v", okRoot, okDst)
	}
	tt.Press(rootRect.X+rootRect.W/2, rootRect.Y+rootRect.H/2)
	tt.Move(rootRect.X+rootRect.W/2+10, rootRect.Y+rootRect.H/2)
	tt.Move(dstRect.X+dstRect.W/2, dstRect.Y+dstRect.H/2)
	tt.Frame()
	tt.Release(dstRect.X+dstRect.W/2, dstRect.Y+dstRect.H/2)
	tt.Frame()
	if app.dropDlg.Open {
		t.Fatal("dragging root row should not open drop dialog")
	}

	// Dragging mutable source onto target opens the drop dialog.
	srcRect, okSrc := tt.Find("drag source commit")
	dstRect, okDst = tt.Find("drag target commit")
	if !okSrc || !okDst {
		t.Fatalf("missing source/target rects: okSrc=%v okDst=%v", okSrc, okDst)
	}
	sx, sy := srcRect.X+srcRect.W/2, srcRect.Y+srcRect.H/2
	dx, dy := dstRect.X+dstRect.W/2, dstRect.Y+dstRect.H/2
	tt.Press(sx, sy)
	tt.Move(sx+10, sy)
	tt.Move(dx, dy)
	tt.Frame()
	tt.Release(dx, dy)
	tt.Frame()

	if !app.dropDlg.Open {
		t.Fatal("expected drop dialog to open after dragging mutable row onto target")
	}
	if !slices.Equal(app.dropDlg.SourceIDs, []string{srcRev.CommitID}) || app.dropDlg.TargetID != dstRev.CommitID {
		t.Fatalf("unexpected drop dialog state: srcs=%v target=%q (want src=%q dst=%q)",
			app.dropDlg.SourceIDs, app.dropDlg.TargetID, srcRev.CommitID, dstRev.CommitID)
	}

	if err := tt.Click("Move onto target (as child)"); err != nil {
		t.Fatalf("click rebase_onto: %v", err)
	}
	if err := tt.Click("Run"); err != nil {
		t.Fatalf("click Run: %v", err)
	}
	waitUntil(t, tt, q, "drag rebase completed", func() bool {
		if p.Loading || app.dropDlg.Open {
			return false
		}
		for _, rev := range p.Revisions {
			if rev.ChangeID == srcRev.ChangeID {
				return slices.Contains(rev.Parents, dstRev.CommitID)
			}
		}
		return false
	})
}

func TestMultiSelectionThreeParentMerge(t *testing.T) {
	t.Parallel()
	dir, r, client := createShortM3Repo(t, "merge-3p")
	ctx := context.Background()
	run := func(args ...string) {
		t.Helper()
		res := r.Run(ctx, jj.RunRequest{Dir: dir, Args: args})
		if res.Err != nil {
			t.Fatalf("%v: %v %s", args, res.Err, res.Stderr)
		}
	}

	op0, _ := client.CurrentOpID(ctx, false)
	baseRevs, _ := client.Log(ctx, op0, "@-", 1)
	baseID := baseRevs[0].CommitID

	mkHead := func(file, msg string) {
		run("new", baseID, "-m", msg)
		if err := os.WriteFile(filepath.Join(dir, file), []byte(file+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mkHead("p1.txt", "parent one")
	mkHead("p2.txt", "parent two")
	mkHead("p3.txt", "parent three")

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "3-parent repo loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && tt.HasText("parent one") && tt.HasText("parent two") && tt.HasText("parent three")
	})
	p := app.activeProject()

	p.LogSelection.Clear()
	var selectedIDs []string
	for _, rev := range p.Revisions {
		if strings.HasPrefix(rev.Summary(), "parent ") {
			p.LogSelection.Add(rev.CommitID)
			selectedIDs = append(selectedIDs, rev.CommitID)
		}
	}
	if len(selectedIDs) != 3 {
		t.Fatalf("expected 3 parent revisions, got %d", len(selectedIDs))
	}
	tt.Frame()
	if !tt.HasText("3 revisions selected:") || !tt.HasText("Merge as N-parent change") {
		t.Fatalf("expected 3-selection merge banner, texts=%q", tt.Texts())
	}

	tt.Key(ui.Ctrl, ui.KeyM)
	tt.Frame()
	if !app.mergeDlg.Open {
		t.Fatal("expected Ctrl+M to open merge dialog for 3 selected revisions")
	}
	if len(app.mergeDlg.ExtraSources) != 1 {
		t.Fatalf("expected 1 extra source in merge dialog, got %v", app.mergeDlg.ExtraSources)
	}
	preview := jj.FormatCommandPreview(jj.MergeParentsArgs(mergeDialogParents(app.mergeDlg), "")...)
	for _, id := range selectedIDs {
		if !strings.Contains(preview, id) {
			t.Fatalf("expected command preview %q to contain %q", preview, id)
		}
	}

	if err := tt.Click("Merge"); err != nil {
		t.Fatalf("click Merge: %v", err)
	}
	waitUntil(t, tt, q, "3-parent merge created", func() bool {
		return !p.Loading && p.WorkingCopy != nil && len(p.WorkingCopy.Parents) == 3
	})
}

func TestLogDragCancelClearsHover(t *testing.T) {
	t.Parallel()
	dir, r, client := createShortM3Repo(t, "drag-cancel")
	ctx := context.Background()
	run := func(args ...string) {
		t.Helper()
		res := r.Run(ctx, jj.RunRequest{Dir: dir, Args: args})
		if res.Err != nil {
			t.Fatalf("%v: %v %s", args, res.Err, res.Stderr)
		}
	}

	op0, _ := client.CurrentOpID(ctx, false)
	baseRevs, _ := client.Log(ctx, op0, "@-", 1)
	baseID := baseRevs[0].CommitID

	run("describe", "-m", "cancel target commit")
	run("new", baseID, "-m", "cancel source commit")

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "drag-cancel repo loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && tt.HasText("cancel source commit") && tt.HasText("cancel target commit")
	})
	p := app.activeProject()

	var dstID string
	for _, rev := range p.Revisions {
		if rev.Summary() == "cancel target commit" {
			dstID = rev.CommitID
			break
		}
	}
	srcRect, okSrc := tt.Find("cancel source commit")
	dstRect, okDst := tt.Find("cancel target commit")
	if !okSrc || !okDst || dstID == "" {
		t.Fatalf("missing rows: okSrc=%v okDst=%v dstID=%q", okSrc, okDst, dstID)
	}

	sx, sy := srcRect.X+srcRect.W/2, srcRect.Y+srcRect.H/2
	dx, dy := dstRect.X+dstRect.W/2, dstRect.Y+dstRect.H/2
	tt.Press(sx, sy)
	tt.Move(sx+10, sy)
	tt.Move(dx, dy)
	tt.Frame()
	if p.logDropHover != dstID {
		t.Fatalf("expected hover target %q while dragging over row, got %q", dstID, p.logDropHover)
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Release(dx, dy)
	tt.Frame()
	if p.logDropHover != "" {
		t.Fatalf("expected hover cleared after Escape, got %q", p.logDropHover)
	}
	if app.dropDlg.Open {
		t.Fatal("drop dialog must not open after Escape cancel")
	}
}

func TestMergeDialogRemoveExtraSource(t *testing.T) {
	t.Parallel()
	dir, r, client := createShortM3Repo(t, "merge-rm-extra")
	ctx := context.Background()
	run := func(args ...string) {
		t.Helper()
		res := r.Run(ctx, jj.RunRequest{Dir: dir, Args: args})
		if res.Err != nil {
			t.Fatalf("%v: %v %s", args, res.Err, res.Stderr)
		}
	}
	op0, _ := client.CurrentOpID(ctx, false)
	baseRevs, _ := client.Log(ctx, op0, "@-", 1)
	baseID := baseRevs[0].CommitID
	for _, msg := range []string{"extra p1", "extra p2", "extra p3", "extra p4"} {
		run("new", baseID, "-m", msg)
	}

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "merge-rm-extra loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && tt.HasText("extra p4")
	})
	p := app.activeProject()

	var parents []string
	for _, rev := range p.Revisions {
		if strings.HasPrefix(rev.Summary(), "extra ") {
			parents = append(parents, rev.CommitID)
		}
	}
	if len(parents) != 4 {
		t.Fatalf("expected 4 parents, got %d", len(parents))
	}

	app.openMergeDialogParents(p, parents)
	tt.Frame()
	if len(app.mergeDlg.ExtraSources) != 2 {
		t.Fatalf("expected 2 extra sources, got %v", app.mergeDlg.ExtraSources)
	}
	wantRemaining := parents[3]
	if err := tt.Click("×"); err != nil {
		t.Fatalf("click first remove button: %v", err)
	}
	if !slices.Equal(app.mergeDlg.ExtraSources, []string{wantRemaining}) {
		t.Fatalf("expected ExtraSources=[%q] after removing first, got %v", wantRemaining, app.mergeDlg.ExtraSources)
	}
}

func TestDropInsertBeforeTriggersNonSelfReviewGuard(t *testing.T) {
	t.Parallel()
	dir, r, client := createShortM3Repo(t, "drag-guard-before")
	ctx := context.Background()
	run := func(args ...string) {
		t.Helper()
		res := r.Run(ctx, jj.RunRequest{Dir: dir, Args: args})
		if res.Err != nil {
			t.Fatalf("%v: %v %s", args, res.Err, res.Stderr)
		}
	}

	op0, _ := client.CurrentOpID(ctx, false)
	baseRevs, _ := client.Log(ctx, op0, "@-", 1)
	baseID := baseRevs[0].CommitID

	run("describe", "-m", "alice unreviewed target")
	run("metaedit", "--author", "Alice <alice@example.com>", "@")
	run("new", baseID, "-m", "self dragged commit")

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "guard test repo loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && p.GitRefBackend != nil && tt.HasText("self dragged commit") && tt.HasText("alice unreviewed target")
	})

	srcRect, okSrc := tt.Find("self dragged commit")
	dstRect, okDst := tt.Find("alice unreviewed target")
	if !okSrc || !okDst {
		t.Fatalf("missing rows: okSrc=%v okDst=%v", okSrc, okDst)
	}
	sx, sy := srcRect.X+srcRect.W/2, srcRect.Y+srcRect.H/2
	dx, dy := dstRect.X+dstRect.W/2, dstRect.Y+dstRect.H/2
	tt.Press(sx, sy)
	tt.Move(sx+10, sy)
	tt.Move(dx, dy)
	tt.Frame()
	tt.Release(dx, dy)
	tt.Frame()

	if !app.dropDlg.Open {
		t.Fatal("expected drop dialog to open")
	}
	if err := tt.Click("Insert before target"); err != nil {
		t.Fatalf("click Insert before target: %v", err)
	}
	if err := tt.Click("Run"); err != nil {
		t.Fatalf("click Run: %v", err)
	}

	waitUntil(t, tt, q, "review guard opened for insert-before target", func() bool {
		return app.guardDlg.Open
	})
	if len(app.guardDlg.Result.Issues) != 1 || app.guardDlg.Result.Issues[0].Revision.Summary() != "alice unreviewed target" {
		t.Fatalf("expected alice unreviewed target in guard issues, got %+v", app.guardDlg.Result.Issues)
	}
}
