package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadMissingReturnsDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "config.json")
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load missing: %v", err)
	}
	if cfg.ThemeID != DefaultThemeID {
		t.Fatalf("ThemeID = %q, want %q", cfg.ThemeID, DefaultThemeID)
	}
	if cfg.JJBinary != DefaultJJBinary {
		t.Fatalf("JJBinary = %q, want %q", cfg.JJBinary, DefaultJJBinary)
	}
	if cfg.LogLimit != DefaultLogLimit {
		t.Fatalf("LogLimit = %d, want %d", cfg.LogLimit, DefaultLogLimit)
	}
	if cfg.MaxPreviewBytes != DefaultMaxPreviewBytes {
		t.Fatalf("MaxPreviewBytes = %d, want %d", cfg.MaxPreviewBytes, DefaultMaxPreviewBytes)
	}
	if !cfg.ReviewGuardEnabled {
		t.Fatal("ReviewGuardEnabled should default to true")
	}
	if !cfg.HideGitTrackingRefs {
		t.Fatal("HideGitTrackingRefs should default to true")
	}
	if !cfg.AnnotateShowChangeID || !cfg.AnnotateShowAuthor || !cfg.AnnotateShowTime {
		t.Fatal("AnnotateShow* fields should default to true")
	}
	if cfg.UIFontSize != DefaultUIFontSize || cfg.MonoFontSize != DefaultMonoFontSize || cfg.UIZoom != DefaultUIZoom {
		t.Fatalf("unexpected typography defaults: ui=%v mono=%v zoom=%v", cfg.UIFontSize, cfg.MonoFontSize, cfg.UIZoom)
	}
	if cfg.RowDensity != DefaultRowDensity || cfg.DefaultDiffLayout != DefaultDiffLayoutName {
		t.Fatalf("unexpected layout defaults: density=%q diff=%q", cfg.RowDensity, cfg.DefaultDiffLayout)
	}
}

func TestTypographyAndLayoutClamping(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := DefaultConfig()
	cfg.UIFontFamily = "Microsoft YaHei UI"
	cfg.UIFontSize = 40
	cfg.MonoFontFamily = "Cascadia Mono"
	cfg.MonoFontSize = 4
	cfg.UIZoom = 3.0
	cfg.RowDensity = "invalid"
	cfg.DefaultDiffLayout = "unified"
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.UIFontSize != 18 || got.MonoFontSize != 10 || got.UIZoom != 1.50 {
		t.Fatalf("expected clamped values, got ui=%v mono=%v zoom=%v", got.UIFontSize, got.MonoFontSize, got.UIZoom)
	}
	if got.RowDensity != DefaultRowDensity || got.DefaultDiffLayout != "unified" {
		t.Fatalf("unexpected density/diff after reload: %q / %q", got.RowDensity, got.DefaultDiffLayout)
	}

	cfg.HideGitTrackingRefs = false
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save false HideGitTrackingRefs: %v", err)
	}
	got, err = Load(path)
	if err != nil {
		t.Fatalf("Load false HideGitTrackingRefs: %v", err)
	}
	if got.HideGitTrackingRefs {
		t.Fatal("expected HideGitTrackingRefs=false to persist across Save/Load")
	}

	cfg.AnnotateShowChangeID = false
	cfg.AnnotateShowAuthor = true
	cfg.AnnotateShowTime = false
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save partial annotate fields: %v", err)
	}
	got, err = Load(path)
	if err != nil {
		t.Fatalf("Load partial annotate fields: %v", err)
	}
	if got.AnnotateShowChangeID || !got.AnnotateShowAuthor || got.AnnotateShowTime {
		t.Fatalf("unexpected annotate fields after round-trip: id=%v author=%v time=%v", got.AnnotateShowChangeID, got.AnnotateShowAuthor, got.AnnotateShowTime)
	}
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.json")
	want := DefaultConfig()
	want.ThemeID = "jetbrains-dark"
	want.Locale = "zh-Hans"
	want.SelfEmailAliases = []string{"dev@example.com"}
	now := time.Date(2026, 12, 2, 5, 0, 0, 0, time.UTC)
	entry := want.UpsertProject(`D:\repo\demo\`, now)

	if err := Save(path, want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.ThemeID != want.ThemeID || got.Locale != want.Locale {
		t.Fatalf("got theme=%q locale=%q, want %q/%q", got.ThemeID, got.Locale, want.ThemeID, want.Locale)
	}
	if got.ActiveProjectID != entry.ID || len(got.Projects) != 1 {
		t.Fatalf("unexpected projects: %+v active=%q", got.Projects, got.ActiveProjectID)
	}
	if len(got.OpenProjectIDs) != 1 || got.OpenProjectIDs[0] != entry.ID {
		t.Fatalf("unexpected OpenProjectIDs: %v", got.OpenProjectIDs)
	}
	if got.Projects[0].Name != "demo" {
		t.Fatalf("project Name = %q, want demo", got.Projects[0].Name)
	}
}

func TestOpenProjectTabManagement(t *testing.T) {
	cfg := DefaultConfig()
	t1 := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	p1 := cfg.UpsertProject(`D:\repos\one`, t1)
	p2 := cfg.UpsertProject(`D:\repos\two`, t1.Add(time.Minute))
	p3 := cfg.UpsertProject(`D:\repos\three`, t1.Add(2*time.Minute))

	cfg.AddOpenProject(p1.ID) // duplicate should be ignored
	cfg.AddOpenProject("")
	if len(cfg.OpenProjectIDs) != 3 {
		t.Fatalf("OpenProjectIDs = %v, want 3 unique items", cfg.OpenProjectIDs)
	}
	if cfg.ActiveProjectID != p3.ID {
		t.Fatalf("ActiveProjectID = %q, want %q", cfg.ActiveProjectID, p3.ID)
	}

	// Removing active middle/last tab selects adjacent tab.
	cfg.RemoveOpenProject(p3.ID)
	if cfg.ActiveProjectID != p2.ID {
		t.Fatalf("ActiveProjectID after removing p3 = %q, want %q", cfg.ActiveProjectID, p2.ID)
	}

	// Removing non-active tab keeps active unchanged.
	cfg.RemoveOpenProject(p1.ID)
	if cfg.ActiveProjectID != p2.ID || len(cfg.OpenProjectIDs) != 1 {
		t.Fatalf("unexpected state after removing p1: active=%q open=%v", cfg.ActiveProjectID, cfg.OpenProjectIDs)
	}

	// Removing last tab clears ActiveProjectID.
	cfg.RemoveOpenProject(p2.ID)
	if cfg.ActiveProjectID != "" || len(cfg.OpenProjectIDs) != 0 {
		t.Fatalf("expected empty open state, active=%q open=%v", cfg.ActiveProjectID, cfg.OpenProjectIDs)
	}
}

func TestLoadCorruptJSONReturnsError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("{bad json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected error for corrupt JSON")
	}
}

func TestUpsertProjectDeduplicatesAndOrdersRecentFirst(t *testing.T) {
	cfg := DefaultConfig()
	t1 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Hour)
	t3 := t2.Add(time.Hour)

	p1 := cfg.UpsertProject(`D:\repos\alpha`, t1)
	p2 := cfg.UpsertProject(`D:\repos\beta`, t2)
	if len(cfg.Projects) != 2 || cfg.Projects[0].ID != p2.ID {
		t.Fatalf("unexpected order after 2 inserts: %+v", cfg.Projects)
	}

	// Re-open alpha with trailing separator and different case (Windows semantics).
	cfg.UpsertProject(`d:\repos\alpha\`, t3)
	if len(cfg.Projects) != 2 {
		t.Fatalf("expected deduplication to keep 2 projects, got %d", len(cfg.Projects))
	}
	if cfg.Projects[0].ID != p1.ID || cfg.ActiveProjectID != p1.ID {
		t.Fatalf("expected alpha promoted to front & active, got %+v", cfg.Projects)
	}
}

func TestResolveAppBaseDir(t *testing.T) {
	normalExe := `D:\tools\jjgo\jjgo.exe`
	if got := resolveAppBaseDir(normalExe, `D:\other`); got != `D:\tools\jjgo` {
		t.Fatalf("normalExe base dir = %q, want %q", got, `D:\tools\jjgo`)
	}

	tempExe := `C:\Users\demo\AppData\Local\Temp\go-build12345\b001\exe\jjgo.exe`
	wd := `D:\project\golang\src\jjgo`
	if got := resolveAppBaseDir(tempExe, wd); got != wd {
		t.Fatalf("go-build temp exe base dir = %q, want %q", got, wd)
	}
}

func TestDefaultPathUsesPortableDataDir(t *testing.T) {
	got, err := DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath: %v", err)
	}
	norm := filepath.ToSlash(got)
	if !strings.HasSuffix(norm, "/data/config.json") {
		t.Fatalf("DefaultPath = %q, want suffix /data/config.json", got)
	}
	if appData, err := os.UserConfigDir(); err == nil && appData != "" {
		if strings.HasPrefix(strings.ToLower(norm), strings.ToLower(filepath.ToSlash(appData))) {
			t.Fatalf("DefaultPath %q should not be inside OS UserConfigDir %q", got, appData)
		}
	}
}
