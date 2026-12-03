package uiapp

import (
	"context"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/preview"
	"jjgo/internal/review"
)

const testPNG1x1B64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII="

func createShortM3Repo(t *testing.T, name string) (string, *jj.ExecRunner, *jj.Client) {
	t.Helper()
	requireJJBinary(t)
	base, err := os.MkdirTemp("", "jjgo-m3-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	dir := filepath.Join(base, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	runner := jj.NewExecRunner("jj")
	ctx := context.Background()
	if res := runner.Run(ctx, jj.RunRequest{Dir: dir, UseDirOnly: true, Args: []string{"git", "init"}}); res.Err != nil {
		t.Fatalf("jj git init: %v (%s)", res.Err, res.Stderr)
	}
	for _, kv := range [][2]string{
		{"user.name", "Self Tester"},
		{"user.email", "self@example.com"},
	} {
		if res := runner.Run(ctx, jj.RunRequest{Dir: dir, Args: []string{"config", "set", "--repo", kv[0], kv[1]}}); res.Err != nil {
			t.Fatalf("config set: %v (%s)", res.Err, res.Stderr)
		}
	}
	return dir, runner, jj.NewClient(dir, runner)
}

func TestCompareAndRenderedPreviews(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("JJ_CONFIG", filepath.Join(t.TempDir(), "jj-config.toml"))

	dir, _, client := createShortM3Repo(t, "cmp-repo")
	ctx := context.Background()

	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# V1\n\ninitial\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"v":1}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "icon.svg"), []byte(`<svg width="16" height="16"><circle cx="8" cy="8" r="6"/></svg>`), 0o644); err != nil {
		t.Fatal(err)
	}
	pngBytes, err := base64.StdEncoding.DecodeString(testPNG1x1B64)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "logo.png"), pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Commit(ctx, "feat: v1 assets"); err != nil {
		t.Fatalf("Commit v1: %v", err)
	}

	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# V2\n\nupdated\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"v":2,"ok":true}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "icon.svg"), []byte(`<svg width="24" height="24"><rect width="20" height="20"/></svg>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plain.txt"), []byte("ordinary diff\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Describe(ctx, "@", "feat: v2 assets"); err != nil {
		t.Fatalf("Describe v2: %v", err)
	}

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && len(p.Revisions) >= 2
	})
	p := app.activeProject()

	// Compare @- with @.
	var v1ID, v2ID string
	for _, r := range p.Revisions {
		if r.Summary() == "feat: v1 assets" {
			v1ID = r.CommitID
		}
		if r.Summary() == "feat: v2 assets" {
			v2ID = r.CommitID
		}
	}
	if v1ID == "" || v2ID == "" {
		t.Fatalf("missing v1/v2 revisions: %+v", p.Revisions)
	}

	app.openCompare(p, v1ID, v2ID)
	waitUntil(t, tt, q, "compare files loaded", func() bool {
		return p.ActiveView == ViewCompare && !p.CompareLoading && len(p.CompareFiles) == 4
	})

	if err := tt.Click("README.md"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Render Preview"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "Markdown rendered", func() bool { return !p.Preview.Loading && p.Preview.AfterContent != nil })
	if err := tt.Click("plain.txt"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "plain text diff", func() bool {
		return !p.DiffLoading && p.CompareSelectedFile == "plain.txt" && p.DiffResult != nil && p.DiffResult.Path == "plain.txt"
	})
	if p.Preview.Mode != PreviewDiff || p.Preview.AfterContent != nil {
		t.Fatalf("plain text retained previous preview: mode=%v path=%q", p.Preview.Mode, p.Preview.FilePath)
	}
	for _, label := range []string{"Render Preview", "Side-by-Side Preview"} {
		if _, ok := tt.Find(label); ok {
			t.Fatalf("unexpected %q for plain text", label)
		}
	}
	if err := tt.Click("README.md"); err != nil {
		t.Fatal(err)
	}

	// Switch to Side-by-Side Preview and inspect Markdown, JSON, and SVG.
	if err := tt.Click("Side-by-Side Preview"); err != nil {
		t.Fatalf("click Side-by-Side Preview: %v", err)
	}

	for _, tc := range []struct {
		file string
		kind preview.Kind
	}{
		{"README.md", preview.KindMarkdown},
		{"config.json", preview.KindStructured},
		{"icon.svg", preview.KindSVG},
	} {
		p.CompareSelectedFile = tc.file
		app.loadPreviewContent(p, v1ID, v2ID, tc.file, false)
		waitUntil(t, tt, q, "preview "+tc.file, func() bool {
			return !p.Preview.Loading && p.Preview.FilePath == tc.file && p.Preview.AfterContent != nil
		})
		if p.Preview.Kind != tc.kind {
			t.Fatalf("file %q kind = %v, want %v", tc.file, p.Preview.Kind, tc.kind)
		}
	}

	// Verify PNG image decoding in Log Render Preview.
	app.setActiveView(p, ViewLog)
	app.onSelectLogRevision(p, 1, p.Revisions[1])
	waitUntil(t, tt, q, "v1 files loaded", func() bool {
		return len(p.Files) == 4
	})
	p.SelectedFile = "assets/logo.png"
	app.setPreviewMode(p, PreviewRender, "", v1ID, "assets/logo.png")
	waitUntil(t, tt, q, "PNG image decoded", func() bool {
		return !p.Preview.Loading && p.Preview.FilePath == "assets/logo.png" && p.Preview.AfterImage != nil
	})
	if p.Preview.Kind != preview.KindImage || p.Preview.AfterBitmapW != 1 || p.Preview.AfterBitmapH != 1 {
		t.Fatalf("unexpected PNG preview: kind=%v size=%dx%d", p.Preview.Kind, p.Preview.AfterBitmapW, p.Preview.AfterBitmapH)
	}

	// Swap direction button swaps From and To.
	app.setActiveView(p, ViewCompare)
	tt.Frame()
	beforeFrom, beforeTo := p.CompareFromRev, p.CompareToRev
	if err := tt.Click("Swap"); err != nil {
		t.Fatalf("click Swap: %v", err)
	}
	waitUntil(t, tt, q, "swapped compare loaded", func() bool {
		return !p.CompareLoading && p.CompareFromRev == beforeTo && p.CompareToRev == beforeFrom
	})
}

func TestNonSelfReviewLifecycleAndStaleDetection(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("JJ_CONFIG", filepath.Join(t.TempDir(), "jj-config.toml"))

	dir, runner, client := createShortM3Repo(t, "rev-repo")
	ctx := context.Background()

	if err := os.WriteFile(filepath.Join(dir, "api.go"), []byte("package api\nfunc V1() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Commit(ctx, "feat: alice endpoint"); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if res := runner.Run(ctx, jj.RunRequest{Dir: dir, Args: []string{"metaedit", "--author", "Alice <alice@example.com>", "@-"}}); res.Err != nil {
		t.Fatalf("metaedit: %v (%s)", res.Err, res.Stderr)
	}

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && p.GitRefBackend != nil && !p.ReviewBusy && len(p.Revisions) >= 3
	})
	p := app.activeProject()

	// Find Alice's commit and select it.
	aliceIdx := -1
	var aliceRev jj.Revision
	for i, r := range p.Revisions {
		if r.AuthorEmail == "alice@example.com" {
			aliceIdx = i
			aliceRev = r
			break
		}
	}
	if aliceIdx < 0 {
		t.Fatalf("Alice revision not found in %+v", p.Revisions)
	}
	app.onSelectLogRevision(p, aliceIdx, aliceRev)
	waitUntil(t, tt, q, "alice files loaded", func() bool {
		return p.SelectedCommitID == aliceRev.CommitID && len(p.Files) == 1
	})
	if !tt.HasText("Non-Self Change Review") || !tt.HasText("Unreviewed") {
		t.Fatalf("expected Review Panel and Unreviewed badge, texts=%q", tt.Texts())
	}

	// Mark Pending -> Confirmed + save multi-line note + check file reviewed.
	if err := tt.Click("Mark Pending"); err != nil {
		t.Fatalf("click Mark Pending: %v", err)
	}
	waitUntil(t, tt, q, "pending saved", func() bool { return !p.ReviewBusy })
	if err := tt.Click("Mark Confirmed"); err != nil {
		t.Fatalf("click Mark Confirmed: %v", err)
	}
	waitUntil(t, tt, q, "confirmation saved", func() bool { return !p.ReviewBusy })
	p.ReviewNoteText = "Looks good\nChecked edge cases"
	p.ReviewNoteDirty = true
	tt.Frame()
	if err := tt.Click("Save Note"); err != nil {
		t.Fatalf("click Save Note: %v", err)
	}
	waitUntil(t, tt, q, "note saved", func() bool { return !p.ReviewBusy })
	app.saveReview(p, func(store *review.Store) error {
		return store.SetFileReviewed(aliceRev, "api.go", "self@example.com", true)
	}, nil)
	waitUntil(t, tt, q, "file reviewed", func() bool { return !p.ReviewBusy })
	tt.Frame()
	if !tt.HasText("Reviewed: 1 / 1") {
		t.Fatalf("expected Reviewed: 1 / 1 badge, texts=%q", tt.Texts())
	}

	// Description-only update externally -> CommitID changes but content is unchanged, so the
	// review must stay confirmed rather than becoming stale.
	if err := client.Describe(ctx, aliceRev.CommitID, "feat: alice endpoint v2"); err != nil {
		t.Fatalf("Describe alice: %v", err)
	}
	app.RefreshProject(p, false)
	waitUntil(t, tt, q, "refreshed after alice description update", func() bool {
		r := p.selectedRevision()
		return !p.Loading && r != nil && r.Summary() == "feat: alice endpoint v2" && r.CommitID != aliceRev.CommitID
	})
	if tt.HasText("Needs Re-review") {
		t.Fatalf("description-only update must not make the review stale, texts=%q", tt.Texts())
	}

	// Actual content change -> Stale.
	describedRev := p.selectedRevision()
	if describedRev == nil {
		t.Fatal("expected a selected revision after description update")
	}
	if err := client.Edit(ctx, describedRev.CommitID); err != nil {
		t.Fatalf("Edit alice: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "api.go"), []byte("package api\nfunc V1() {}\nfunc V2() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Describe @ so the working-copy snapshot and the description happen in one revision;
	// targeting the pre-edit commit ID here would diverge the change.
	if err := client.Describe(ctx, "@", "feat: alice endpoint v3"); err != nil {
		t.Fatalf("Describe alice content update: %v", err)
	}
	app.RefreshProject(p, false)
	waitUntil(t, tt, q, "refreshed after alice content update", func() bool {
		r := p.selectedRevision()
		return !p.Loading && r != nil && r.Summary() == "feat: alice endpoint v3" && r.CommitID != describedRev.CommitID
	})
	if !tt.HasText("Needs Re-review") {
		t.Fatalf("expected Needs Re-review (Stale) indicator, texts=%q", tt.Texts())
	}

	// Clicking Compare Reviewed ↔ Current opens Compare View with old vs new CommitID.
	if err := tt.Click("Compare Reviewed ↔ Current"); err != nil {
		t.Fatalf("click Compare Reviewed ↔ Current: %v, texts=%q", err, tt.Texts())
	}
	waitUntil(t, tt, q, "stale incremental compare loaded", func() bool {
		return p.ActiveView == ViewCompare && !p.CompareLoading && p.CompareFromRev == aliceRev.CommitID
	})

	// Add alice@example.com to SelfEmailAliases -> Alice's commit is now treated as self.
	app.setActiveView(p, ViewLog)
	app.openSettingsDialog(SettingsTabIntegrations)
	app.settingsDlg.SelfAliasesText = "alice@example.com"
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("save Settings: %v", err)
	}
	if review.IsSelf(*p.selectedRevision(), app.cfg.SelfEmailAliases) != true {
		t.Fatal("expected Alice revision to match SelfEmailAliases")
	}
	if tt.HasText("Non-Self Change Review") {
		t.Fatalf("expected Review Panel hidden after adding alice@example.com to SelfEmailAliases")
	}
}

func TestMergeGuardInterceptionAndFlows(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("JJ_CONFIG", filepath.Join(t.TempDir(), "jj-config.toml"))

	dir, runner, client := createShortM3Repo(t, "guard-repo")
	ctx := context.Background()

	// Self main commit
	if err := os.WriteFile(filepath.Join(dir, "main.txt"), []byte("main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Commit(ctx, "feat: main base"); err != nil {
		t.Fatalf("Commit main: %v", err)
	}
	op1, _ := client.CurrentOpID(ctx, false)
	mainRevs, _ := client.Log(ctx, op1, "@-", 1)
	mainID := mainRevs[0].CommitID
	if err := client.BookmarkCreate(ctx, "main", mainID); err != nil {
		t.Fatal(err)
	}

	// Non-self branch feat/alice
	if err := client.New(ctx, mainID); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "alice.txt"), []byte("alice\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Describe(ctx, "@", "feat: alice work"); err != nil {
		t.Fatal(err)
	}
	if res := runner.Run(ctx, jj.RunRequest{Dir: dir, Args: []string{"metaedit", "--author", "Alice <alice@example.com>", "@"}}); res.Err != nil {
		t.Fatalf("metaedit: %v (%s)", res.Err, res.Stderr)
	}
	op2, _ := client.CurrentOpID(ctx, false)
	aliceRevs, _ := client.Log(ctx, op2, "@", 1)
	aliceID := aliceRevs[0].CommitID
	if err := client.BookmarkCreate(ctx, "feat/alice", aliceID); err != nil {
		t.Fatal(err)
	}

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo loaded", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && p.GitRefBackend != nil && !p.ReviewBusy && len(p.localBookmarks()) == 2
	})
	p := app.activeProject()

	// Open Merge dialog -> merge feat/alice into main -> MergeGuard must intercept.
	app.openMergeDialog(p, "main", "feat/alice")
	app.mergeDlg.Description = "merge: main + feat/alice"
	tt.Frame()
	if err := tt.Click("Merge"); err != nil {
		t.Fatalf("click Merge: %v", err)
	}
	waitUntil(t, tt, q, "MergeGuard dialog opened", func() bool {
		return app.guardDlg.Open && len(app.guardDlg.Result.Issues) == 1
	})
	if !tt.HasText("Unreviewed Non-Self Changes Detected") {
		t.Fatalf("expected MergeGuard dialog title, texts=%q", tt.Texts())
	}

	// Click "Review" to jump straight to Alice's commit in Log.
	if err := tt.Click("Review"); err != nil {
		t.Fatalf("click Review jump button: %v", err)
	}
	if app.guardDlg.Open || p.SelectedCommitID != aliceID {
		t.Fatalf("expected guardDlg closed and jumped to aliceID=%q, got selected=%q", aliceID, p.SelectedCommitID)
	}

	// Re-trigger Merge -> Confirm All & Continue -> batch confirms Alice & creates 2-parent merge commit.
	app.runMergeWithGuard(p, "main", "feat/alice", "merge: main + feat/alice")
	waitUntil(t, tt, q, "MergeGuard re-opened", func() bool {
		return app.guardDlg.Open
	})
	if err := tt.Click("Confirm All & Continue"); err != nil {
		t.Fatalf("click Confirm All & Continue: %v", err)
	}
	waitUntil(t, tt, q, "merge completed", func() bool {
		return !p.Loading && p.WorkingCopy != nil && len(p.WorkingCopy.Parents) == 2
	})
	if rec, ok := p.ReviewStore.Get(aliceRevs[0].ChangeID); !ok || rec.Status != review.StatusConfirmed {
		t.Fatalf("expected Alice change Confirmed after BatchConfirm, got rec=%+v ok=%v", rec, ok)
	}
}

func TestReviewGitRefSyncAndPush(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("JJ_CONFIG", filepath.Join(t.TempDir(), "jj-config.toml"))

	dir := createNamedTestRepo(t, "gitref-repo", "feat: local work")
	bareDir, err := os.MkdirTemp("", "jjgo-bare-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(bareDir) })
	if out, err := exec.Command("git", "init", "--bare", bareDir).CombinedOutput(); err != nil {
		t.Skipf("git init --bare unavailable: %v (%s)", err, string(out))
	}

	runner := jj.NewExecRunner("jj")
	ctx := context.Background()
	if res := runner.Run(ctx, jj.RunRequest{Dir: dir, Args: []string{"git", "remote", "add", "origin", bareDir}}); res.Err != nil {
		t.Fatalf("git remote add: %v", res.Err)
	}
	if res := runner.Run(ctx, jj.RunRequest{
		Dir:  dir,
		Args: []string{"new", "--no-edit", "-m", "feat: alice change", "--config", `user.name="Alice"`, "--config", `user.email="alice@example.com"`, "root()"},
	}); res.Err != nil {
		t.Fatalf("create alice change: %v (%s)", res.Err, res.Stderr)
	}

	app, tt, q := newTestApp(t, i18n.LocaleEn)
	app.OpenDirectory(dir)
	waitUntil(t, tt, q, "repo and GitRefBackend initialized", func() bool {
		p := app.activeProject()
		return p != nil && !p.Loading && p.GitRefBackend != nil && !p.ReviewBusy && len(p.Revisions) >= 2
	})
	p := app.activeProject()

	var aliceRev jj.Revision
	for _, r := range p.Revisions {
		if r.AuthorEmail == "alice@example.com" {
			aliceRev = r
			break
		}
	}
	if aliceRev.CommitID == "" {
		t.Fatalf("alice revision not found in %+v", p.Revisions)
	}

	// Simulate an old installation's JSON appearing before the first review push.
	legacy, err := review.LoadStore(app.reviewsDir, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := legacy.SetStatus(aliceRev, review.StatusPending, "me@example.com"); err != nil {
		t.Fatal(err)
	}
	legacyPath := review.StorePath(app.reviewsDir, dir)
	if recs, err := p.GitRefBackend.LoadAll(ctx); err != nil || len(recs) != 0 {
		t.Fatalf("expected no Git-ref records before migration, got %v, %v", recs, err)
	}
	tt.Frame()

	// Block the local ref update. Sync must show a failure instead of treating
	// the absent local and remote refs as a successful empty sync.
	lock := filepath.Join(p.GitRefBackend.GitDir(), filepath.FromSlash(review.ReviewRef+".lock"))
	if err := os.MkdirAll(filepath.Dir(lock), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Push Review Records"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "review push failed", func() bool { return !p.ReviewBusy })
	if !strings.Contains(p.StatusErr, "import review store") || p.ToastMsg != "" {
		t.Fatalf("expected backfill error without success toast, got error=%q toast=%q", p.StatusErr, p.ToastMsg)
	}
	if _, err := os.Stat(legacyPath); err != nil {
		t.Fatalf("legacy JSON lost on failed migration: %v", err)
	}
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}

	if err := tt.Click("Push Review Records"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "review push backfilled", func() bool { return !p.ReviewBusy })
	if p.StatusErr != "" || p.ToastMsg != app.tr.T("toast.review_synced") {
		t.Fatalf("expected sync success, got error=%q toast=%q", p.StatusErr, p.ToastMsg)
	}
	for _, backend := range []*review.GitRefBackend{p.GitRefBackend, review.NewGitRefBackend(bareDir, 0)} {
		recs, err := backend.LoadAll(ctx)
		if err != nil || len(recs) != 1 || recs[0].ChangeID != aliceRev.ChangeID || recs[0].Status != review.StatusPending {
			t.Fatalf("expected pending review backfilled to %s, got %v, %v", backend.GitDir(), recs, err)
		}
	}

	if _, err := os.Stat(legacyPath + ".migrated"); err != nil {
		t.Fatalf("legacy backup unavailable: %v", err)
	}
	app.saveReview(p, func(store *review.Store) error {
		return store.SetStatus(aliceRev, review.StatusConfirmed, "me@example.com")
	}, nil)
	waitUntil(t, tt, q, "refs/jjgo/review updated", func() bool {
		recs, err := p.GitRefBackend.LoadAll(ctx)
		return !p.ReviewBusy && err == nil && len(recs) == 1 && recs[0].ChangeID == aliceRev.ChangeID && recs[0].Status == review.StatusConfirmed
	})

	// Push to the bare remote with the default review option.
	if err := tt.Click("Push"); err != nil {
		t.Fatalf("click Push: %v", err)
	}
	waitUntil(t, tt, q, "push dialog ready", func() bool {
		return app.pushDlg.Open && !app.pushDlg.DryRunLoading
	})
	if !app.pushDlg.SyncReviews {
		t.Fatal("review push not checked by default")
	}
	tt.Frame()
	if err := tt.Click("Push Now"); err != nil {
		t.Fatalf("click Push Now: %v", err)
	}
	waitUntil(t, tt, q, "push + review ref completed", func() bool {
		return !p.Loading
	})

	recs, err := review.NewGitRefBackend(bareDir, 0).LoadAll(ctx)
	if err != nil || len(recs) != 1 || recs[0].ChangeID != aliceRev.ChangeID || recs[0].Status != review.StatusConfirmed {
		t.Fatalf("expected confirmed review on bare remote after push, got %v, %v", recs, err)
	}

	// A relocated exe has a different portable data directory. No copying is needed.
	fresh, freshUI, freshQ := newTestApp(t, i18n.LocaleEn)
	fresh.OpenDirectory(dir)
	waitUntil(t, freshUI, freshQ, "repo reopens from new data directory", func() bool {
		state := fresh.activeProject()
		return state != nil && !state.Loading && state.GitRefBackend != nil
	})
	if rec, ok := fresh.activeProject().ReviewStore.Get(aliceRev.ChangeID); !ok || rec.Status != review.StatusConfirmed {
		t.Fatalf("review missing after relocating app data: %+v, found=%v", rec, ok)
	}
	if _, err := os.Stat(fresh.reviewsDir); !os.IsNotExist(err) {
		t.Fatalf("new app data should not contain review JSON: %v", err)
	}
}
