package uiapp

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/preview"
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
