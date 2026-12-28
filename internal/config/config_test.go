package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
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
	if cfg.WindowBackdrop != "" {
		t.Fatalf("WindowBackdrop = %q, want empty default", cfg.WindowBackdrop)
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
	if cfg.UpdateMirror != DefaultUpdateMirror || !cfg.UpdateFallbackDirect {
		t.Fatalf("unexpected update defaults: mirror=%q fallback=%v", cfg.UpdateMirror, cfg.UpdateFallbackDirect)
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
	entry := want.UpsertProject(filepath.Join(t.TempDir(), "repo", "demo"), now)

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

func TestRevsetFavoritesRoundTripPerProjectAndNormalize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := DefaultConfig()
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	alpha := cfg.UpsertProject(`D:\repos\alpha`, now)
	beta := cfg.UpsertProject(`D:\repos\beta`, now.Add(time.Minute))
	rawAlpha := []RevsetFavorite{
		{Name: "  Current history  ", Expression: "  ::@  "},
		{Name: "current HISTORY", Expression: "all()"},
		{Name: "", Expression: "mine()"},
		{Name: "Empty", Expression: "   "},
		{Name: "Review queue", Expression: "  mine() | conflicts()  "},
	}
	cfg.UpdateProject(alpha.ID, func(entry *ProjectEntry) {
		entry.RevsetFavorites = append([]RevsetFavorite(nil), rawAlpha...)
	})
	cfg.UpdateProject(beta.ID, func(entry *ProjectEntry) {
		entry.RevsetFavorites = []RevsetFavorite{{Name: "Root", Expression: "root()"}}
	})

	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	gotAlpha, ok := got.FindProject(alpha.ID)
	if !ok {
		t.Fatalf("alpha project missing after reload")
	}
	wantAlpha := []RevsetFavorite{
		{Name: "Current history", Expression: "::@"},
		{Name: "Review queue", Expression: "mine() | conflicts()"},
	}
	if !slices.Equal(gotAlpha.RevsetFavorites, wantAlpha) {
		t.Fatalf("alpha favorites = %#v, want %#v", gotAlpha.RevsetFavorites, wantAlpha)
	}
	gotBeta, ok := got.FindProject(beta.ID)
	if !ok || !slices.Equal(gotBeta.RevsetFavorites, []RevsetFavorite{{Name: "Root", Expression: "root()"}}) {
		t.Fatalf("beta favorites = %#v (found=%v), want root()", gotBeta.RevsetFavorites, ok)
	}
}

func TestOpenProjectTabManagement(t *testing.T) {
	cfg := DefaultConfig()
	t1 := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	p1 := cfg.UpsertProject(`D:\repos\one`, t1)
	p2 := cfg.UpsertProject(`D:\repos\two`, t1.Add(time.Minute))
	p3 := cfg.UpsertProject(`D:\repos\three`, t1.Add(2*time.Minute))

	cfg.AddOpenProject(p1.ID) // 重复添加应被忽略
	cfg.AddOpenProject("")
	if len(cfg.OpenProjectIDs) != 3 {
		t.Fatalf("OpenProjectIDs = %v, want 3 unique items", cfg.OpenProjectIDs)
	}
	if cfg.ActiveProjectID != p3.ID {
		t.Fatalf("ActiveProjectID = %q, want %q", cfg.ActiveProjectID, p3.ID)
	}

	// 移除活动的中间/末尾标签页时应选中相邻标签页。
	cfg.RemoveOpenProject(p3.ID)
	if cfg.ActiveProjectID != p2.ID {
		t.Fatalf("ActiveProjectID after removing p3 = %q, want %q", cfg.ActiveProjectID, p2.ID)
	}

	// 移除非活动标签页时保持当前活动标签页不变。
	cfg.RemoveOpenProject(p1.ID)
	if cfg.ActiveProjectID != p2.ID || len(cfg.OpenProjectIDs) != 1 {
		t.Fatalf("unexpected state after removing p1: active=%q open=%v", cfg.ActiveProjectID, cfg.OpenProjectIDs)
	}

	// 移除最后一个标签页时应清空 ActiveProjectID。
	cfg.RemoveOpenProject(p2.ID)
	if cfg.ActiveProjectID != "" || len(cfg.OpenProjectIDs) != 0 {
		t.Fatalf("expected empty open state, active=%q open=%v", cfg.ActiveProjectID, cfg.OpenProjectIDs)
	}
}

func TestRemoveProjectDeletesRecentEntryAndOpenState(t *testing.T) {
	cfg := DefaultConfig()
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	first := cfg.UpsertProject(`D:\repos\first`, now)
	second := cfg.UpsertProject(`D:\repos\second`, now.Add(time.Minute))
	cfg.OpenProjectIDs = []string{first.ID, second.ID}
	cfg.ActiveProjectID = second.ID

	if !cfg.RemoveProject(first.ID) {
		t.Fatal("RemoveProject returned false for an existing project")
	}
	if _, ok := cfg.FindProject(first.ID); ok {
		t.Fatal("removed project remains in Projects")
	}
	if slices.Contains(cfg.OpenProjectIDs, first.ID) {
		t.Fatalf("removed project remains in OpenProjectIDs: %v", cfg.OpenProjectIDs)
	}
	if len(cfg.Projects) != 1 || cfg.Projects[0].ID != second.ID {
		t.Fatalf("unexpected remaining projects: %+v", cfg.Projects)
	}
	if cfg.ActiveProjectID != second.ID {
		t.Fatalf("ActiveProjectID = %q, want %q", cfg.ActiveProjectID, second.ID)
	}

	if cfg.RemoveProject("missing") {
		t.Fatal("RemoveProject returned true for a missing project")
	}
	if !cfg.RemoveProject(second.ID) {
		t.Fatal("RemoveProject returned false for the active project")
	}
	if len(cfg.Projects) != 0 || len(cfg.OpenProjectIDs) != 0 || cfg.ActiveProjectID != "" {
		t.Fatalf("removing the final project left stale state: projects=%+v open=%v active=%q", cfg.Projects, cfg.OpenProjectIDs, cfg.ActiveProjectID)
	}
}

func TestRemoveOpenProjectMissingActiveDoesNotPanic(t *testing.T) {
	cfg := DefaultConfig()
	cfg.OpenProjectIDs = []string{"p1", "p2"}
	cfg.ActiveProjectID = "ghost"

	cfg.RemoveOpenProject("ghost")
	if cfg.ActiveProjectID != "p2" {
		t.Fatalf("ActiveProjectID = %q, want p2", cfg.ActiveProjectID)
	}
	if len(cfg.OpenProjectIDs) != 2 || cfg.OpenProjectIDs[0] != "p1" || cfg.OpenProjectIDs[1] != "p2" {
		t.Fatalf("OpenProjectIDs = %v, want [p1 p2]", cfg.OpenProjectIDs)
	}

	cfg.RemoveOpenProject("nonexistent")
	if cfg.ActiveProjectID != "p2" || len(cfg.OpenProjectIDs) != 2 {
		t.Fatalf("removing absent non-active ID mutated state: active=%q open=%v", cfg.ActiveProjectID, cfg.OpenProjectIDs)
	}
}

func TestLoadCorruptJSONReturnsError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	for _, data := range []string{"{bad json", "", "null", "[]"} {
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); err == nil {
			t.Fatalf("expected error for config %q", data)
		}
	}
}

func TestProjectIDPreservesExistingEntryAndDistinguishesCase(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "Repo"), filepath.Join(root, "repo")
	if err := os.Mkdir(a, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.Projects = []ProjectEntry{{ID: "existing-id", Path: a}}
	if reopened := cfg.UpsertProject(a, time.Now()); reopened.ID != "existing-id" {
		t.Fatalf("reopened project lost previous ID: %+v", reopened)
	}
	err := os.Mkdir(b, 0o755)
	if err != nil && !os.IsExist(err) {
		t.Fatal(err)
	}
	second := cfg.UpsertProject(b, time.Now())
	if (second.ID == "existing-id") != os.IsExist(err) {
		t.Fatalf("unexpected identity on this filesystem: %+v (mkdir: %v)", second, err)
	}
}

func TestUpsertProjectDeduplicatesAndOrdersRecentFirst(t *testing.T) {
	cfg := DefaultConfig()
	t1 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Hour)
	t3 := t2.Add(time.Hour)
	root := t.TempDir()
	alphaPath := filepath.Join(root, "repos", "alpha")
	betaPath := filepath.Join(root, "repos", "beta")

	p1 := cfg.UpsertProject(alphaPath, t1)
	p2 := cfg.UpsertProject(betaPath, t2)
	if len(cfg.Projects) != 2 || cfg.Projects[0].ID != p2.ID {
		t.Fatalf("unexpected order after 2 inserts: %+v", cfg.Projects)
	}

	// 在所有平台带尾部分隔符重新打开 alpha，并在 Windows 大小写不敏感路径上测试大小写变化。
	reopenedAlphaPath := strings.ToUpper(alphaPath) + string(filepath.Separator)
	cfg.UpsertProject(reopenedAlphaPath, t3)
	wantCount := 2
	if runtime.GOOS != "windows" {
		wantCount = 3
	}
	if len(cfg.Projects) != wantCount {
		t.Fatalf("expected %d projects after reopening alpha, got %d", wantCount, len(cfg.Projects))
	}
	wantActiveID := cfg.Projects[0].ID
	if runtime.GOOS == "windows" && wantActiveID != p1.ID {
		t.Fatalf("Windows path spelling should reopen the existing alpha project, got %+v", cfg.Projects)
	}
	if cfg.ActiveProjectID != wantActiveID {
		t.Fatalf("ActiveProjectID = %q, want promoted project %q", cfg.ActiveProjectID, wantActiveID)
	}
}

func TestResolveAppBaseDir(t *testing.T) {
	root := t.TempDir()
	installDir := filepath.Join(root, "tools", "jjgo")
	normalExe := filepath.Join(installDir, "jjgo.exe")
	if got := resolveAppBaseDir(normalExe, filepath.Join(root, "other")); got != installDir {
		t.Fatalf("normalExe base dir = %q, want %q", got, installDir)
	}

	wd := filepath.Join(root, "project", "golang", "src", "jjgo")
	tempExe := filepath.Join(root, "go-build12345", "b001", "exe", "jjgo.exe")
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

func TestIsInstalledExecutablePath(t *testing.T) {
	cases := []struct {
		name           string
		exePath        string
		goos           string
		hasUninstaller bool
		want           bool
	}{
		{"macos app bundle in Applications", "/Applications/jjgo.app/Contents/MacOS/jjgo", "darwin", false, true},
		{"macos app bundle in Downloads", "/Users/alice/Downloads/jjgo.app/Contents/MacOS/jjgo", "darwin", false, true},
		{"macos portable binary", "/Users/alice/tools/jjgo/jjgo", "darwin", false, false},
		{"linux opt install", "/opt/jjgo/jjgo", "linux", false, true},
		{"linux usr bin install", "/usr/bin/jjgo", "linux", false, true},
		{"linux usr local bin install", "/usr/local/bin/jjgo", "linux", false, true},
		{"linux bin install", "/bin/jjgo", "linux", false, true},
		{"linux optional prefix non-match", "/optional/jjgo/jjgo", "linux", false, false},
		{"linux portable binary", "/home/alice/tools/jjgo/jjgo", "linux", false, false},
		{"windows Program Files", `C:\Program Files\jjgo\jjgo.exe`, "windows", false, true},
		{"windows Program Files x86", `C:\Program Files (x86)\jjgo\jjgo.exe`, "windows", false, true},
		{"windows extended path Program Files", `\\?\C:\Program Files\jjgo\jjgo.exe`, "windows", false, true},
		{"windows NSIS custom dir with uninstaller", `D:\Apps\jjgo\jjgo.exe`, "windows", true, true},
		{"windows portable folder", `D:\tools\jjgo\jjgo.exe`, "windows", false, false},
		{"windows non-root Program Files name", `D:\My Program Files\jjgo\jjgo.exe`, "windows", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isInstalledExecutablePath(tc.exePath, tc.goos, tc.hasUninstaller); got != tc.want {
				t.Fatalf("isInstalledExecutablePath(%q, %q, %v) = %v, want %v", tc.exePath, tc.goos, tc.hasUninstaller, got, tc.want)
			}
		})
	}
}

func TestResolvePortablePathsInstalledUsesUserDir(t *testing.T) {
	root := t.TempDir()
	cfgRoot := filepath.Join(root, "user-config")
	cacheRoot := filepath.Join(root, "user-cache")
	fallbackFn := func() (PortablePaths, error) {
		return resolveUserFallbackPathsWith(
			func() (string, error) { return cfgRoot, nil },
			func() (string, error) { return cacheRoot, nil },
		)
	}
	wantDataDir := filepath.Join(cfgRoot, "jjgo")
	wantCacheDir := filepath.Join(cacheRoot, "jjgo")

	installedCases := []struct {
		name    string
		exePath string
		goos    string
	}{
		{"macos app bundle", "/Applications/jjgo.app/Contents/MacOS/jjgo", "darwin"},
		{"linux opt", "/opt/jjgo/jjgo", "linux"},
		{"linux usr bin", "/usr/bin/jjgo", "linux"},
		{"windows Program Files", `C:\Program Files\jjgo\jjgo.exe`, "windows"},
	}
	for _, tc := range installedCases {
		t.Run(tc.name, func(t *testing.T) {
			got, usedFallback, err := resolvePortablePathsWith(tc.exePath, root, tc.goos, nil, fallbackFn)
			if err != nil {
				t.Fatalf("resolvePortablePathsWith: %v", err)
			}
			if !usedFallback {
				t.Fatalf("expected installed path %q to use user fallback dir", tc.exePath)
			}
			if got.DataDir != wantDataDir || got.CacheDir != wantCacheDir || got.ConfigPath != filepath.Join(wantDataDir, "config.json") {
				t.Fatalf("unexpected fallback paths: %+v", got)
			}
		})
	}

	t.Run("windows NSIS directory with uninstall.exe", func(t *testing.T) {
		nsisDir := filepath.Join(root, "nsis-install")
		if err := os.MkdirAll(nsisDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(nsisDir, "uninstall.exe"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		exePath := filepath.Join(nsisDir, "jjgo.exe")
		got, usedFallback, err := resolvePortablePathsWith(exePath, root, "windows", hasNSISUninstaller, fallbackFn)
		if err != nil {
			t.Fatalf("resolvePortablePathsWith NSIS: %v", err)
		}
		if !usedFallback {
			t.Fatal("expected NSIS install dir with uninstall.exe to use user fallback dir")
		}
		if got.DataDir != wantDataDir || got.ConfigPath != filepath.Join(wantDataDir, "config.json") {
			t.Fatalf("NSIS install resolved to %+v, want DataDir=%q", got, wantDataDir)
		}
	})

	t.Run("windows portable directory without uninstall.exe", func(t *testing.T) {
		portableDir := filepath.Join(root, "portable-zip")
		if err := os.MkdirAll(portableDir, 0o755); err != nil {
			t.Fatal(err)
		}
		exePath := filepath.Join(portableDir, "jjgo.exe")
		got, usedFallback, err := resolvePortablePathsWith(exePath, root, "windows", hasNSISUninstaller, fallbackFn)
		if err != nil {
			t.Fatalf("resolvePortablePathsWith portable: %v", err)
		}
		if usedFallback {
			t.Fatal("expected portable dir without uninstall.exe to stay in portable mode")
		}
		wantPortableData := filepath.Join(portableDir, DefaultDataDirName)
		if got.DataDir != wantPortableData || got.ConfigPath != filepath.Join(wantPortableData, "config.json") {
			t.Fatalf("portable dir resolved to %+v, want DataDir=%q", got, wantPortableData)
		}
	})
}

func TestResolveUserFallbackPathsCacheFallback(t *testing.T) {
	cfgRoot := filepath.Join(t.TempDir(), "cfg")
	got, err := resolveUserFallbackPathsWith(
		func() (string, error) { return cfgRoot, nil },
		func() (string, error) { return "", errors.New("cache unavailable") },
	)
	if err != nil {
		t.Fatalf("resolveUserFallbackPathsWith: %v", err)
	}
	wantDataDir := filepath.Join(cfgRoot, "jjgo")
	wantCacheDir := filepath.Join(wantDataDir, "cache")
	if got.DataDir != wantDataDir || got.CacheDir != wantCacheDir || got.LogsDir != filepath.Join(wantDataDir, "logs") || got.ReviewsDir != filepath.Join(wantDataDir, "reviews") {
		t.Fatalf("unexpected fallback paths when cache dir unavailable: %+v", got)
	}
}

func TestEnsurePortablePathsReadOnlyFallback(t *testing.T) {
	t.Run("mkdir failure falls back to writable user dir", func(t *testing.T) {
		root := t.TempDir()
		portableDir := filepath.Join(root, "readonly-portable")
		if err := os.MkdirAll(portableDir, 0o755); err != nil {
			t.Fatal(err)
		}
		// 用普通文件占用 <portable>/data，使 os.MkdirAll 在所有操作系统上都会失败。
		if err := os.WriteFile(filepath.Join(portableDir, DefaultDataDirName), []byte("blocked"), 0o644); err != nil {
			t.Fatal(err)
		}

		cfgRoot := filepath.Join(root, "fallback-cfg")
		cacheRoot := filepath.Join(root, "fallback-cache")
		fallbackFn := func() (PortablePaths, error) {
			return resolveUserFallbackPathsWith(
				func() (string, error) { return cfgRoot, nil },
				func() (string, error) { return cacheRoot, nil },
			)
		}
		resolveFn := func() (PortablePaths, bool, error) {
			return resolvePortablePathsWith(filepath.Join(portableDir, "jjgo.exe"), root, "windows", hasNSISUninstaller, fallbackFn)
		}

		got, err := ensurePortablePathsWith(resolveFn, fallbackFn, ensureDirsAndProbeWritable)
		if err != nil {
			t.Fatalf("ensurePortablePathsWith: %v", err)
		}
		wantDataDir := filepath.Join(cfgRoot, "jjgo")
		wantCacheDir := filepath.Join(cacheRoot, "jjgo")
		if got.DataDir != wantDataDir || got.CacheDir != wantCacheDir {
			t.Fatalf("got %+v, want DataDir=%q CacheDir=%q", got, wantDataDir, wantCacheDir)
		}
		for _, dir := range []string{got.DataDir, got.CacheDir, got.LogsDir} {
			info, statErr := os.Stat(dir)
			if statErr != nil || !info.IsDir() {
				t.Fatalf("expected fallback directory %q to exist: err=%v", dir, statErr)
			}
		}
		entries, err := os.ReadDir(got.DataDir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".jjgo-write-probe-") {
				t.Fatalf("write probe file was not cleaned up: %q", e.Name())
			}
		}
	})

	t.Run("writability probe failure falls back to writable user dir", func(t *testing.T) {
		root := t.TempDir()
		portableDir := filepath.Join(root, "existing-readonly-data")
		portableDataDir := filepath.Join(portableDir, DefaultDataDirName)
		if err := os.MkdirAll(portableDataDir, 0o755); err != nil {
			t.Fatal(err)
		}

		cfgRoot := filepath.Join(root, "fallback-cfg")
		cacheRoot := filepath.Join(root, "fallback-cache")
		fallbackFn := func() (PortablePaths, error) {
			return resolveUserFallbackPathsWith(
				func() (string, error) { return cfgRoot, nil },
				func() (string, error) { return cacheRoot, nil },
			)
		}
		resolveFn := func() (PortablePaths, bool, error) {
			return resolvePortablePathsWith(filepath.Join(portableDir, "jjgo.exe"), root, "windows", hasNSISUninstaller, fallbackFn)
		}
		ensureFn := func(p PortablePaths) error {
			if p.DataDir == portableDataDir {
				return os.ErrPermission
			}
			return ensureDirsAndProbeWritable(p)
		}

		got, err := ensurePortablePathsWith(resolveFn, fallbackFn, ensureFn)
		if err != nil {
			t.Fatalf("ensurePortablePathsWith probe failure: %v", err)
		}
		wantDataDir := filepath.Join(cfgRoot, "jjgo")
		if got.DataDir != wantDataDir {
			t.Fatalf("got DataDir=%q, want fallback %q", got.DataDir, wantDataDir)
		}
	})
}

func TestConfigUpperBoundClamping(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	raw := `{
		"log_limit": 9999999,
		"max_preview_bytes": 1073741824,
		"remote_timeout_sec": 864000
	}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load tampered config: %v", err)
	}
	if got.LogLimit != MaxAllowedLogLimit {
		t.Fatalf("LogLimit = %d, want clamped %d", got.LogLimit, MaxAllowedLogLimit)
	}
	if got.MaxPreviewBytes != MaxAllowedPreviewBytes {
		t.Fatalf("MaxPreviewBytes = %d, want clamped %d", got.MaxPreviewBytes, MaxAllowedPreviewBytes)
	}
	if got.RemoteTimeoutSec != MaxAllowedRemoteTimeoutSec {
		t.Fatalf("RemoteTimeoutSec = %d, want clamped %d", got.RemoteTimeoutSec, MaxAllowedRemoteTimeoutSec)
	}

	// 验证 Save 也会截断超限值，并保留恰好处于上限边界的值。
	cfg := DefaultConfig()
	cfg.LogLimit = MaxAllowedLogLimit + 1
	cfg.MaxPreviewBytes = MaxAllowedPreviewBytes + 1
	cfg.RemoteTimeoutSec = MaxAllowedRemoteTimeoutSec + 1
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save excessive config: %v", err)
	}
	reloaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load after Save: %v", err)
	}
	if reloaded.LogLimit != MaxAllowedLogLimit || reloaded.MaxPreviewBytes != MaxAllowedPreviewBytes || reloaded.RemoteTimeoutSec != MaxAllowedRemoteTimeoutSec {
		t.Fatalf("Save/Load failed to clamp upper bounds: log=%d preview=%d timeout=%d", reloaded.LogLimit, reloaded.MaxPreviewBytes, reloaded.RemoteTimeoutSec)
	}

	// 验证处于合法上限边界内的精确值不会被改动。
	cfg.LogLimit = MaxAllowedLogLimit
	cfg.MaxPreviewBytes = MaxAllowedPreviewBytes
	cfg.RemoteTimeoutSec = MaxAllowedRemoteTimeoutSec
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save exact bound config: %v", err)
	}
	reloaded, err = Load(path)
	if err != nil {
		t.Fatalf("Load exact bound config: %v", err)
	}
	if reloaded.LogLimit != MaxAllowedLogLimit || reloaded.MaxPreviewBytes != MaxAllowedPreviewBytes || reloaded.RemoteTimeoutSec != MaxAllowedRemoteTimeoutSec {
		t.Fatalf("exact upper bounds altered: log=%d preview=%d timeout=%d", reloaded.LogLimit, reloaded.MaxPreviewBytes, reloaded.RemoteTimeoutSec)
	}
}

func TestWindowBackdropNormalizationAndRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"empty default", "", ""},
		{"tabbed", "tabbed", "tabbed"},
		{"mica uppercase trimmed", "  MICA\t", "mica"},
		{"acrylic mixed case", " Acrylic ", "acrylic"},
		{"system blur", " System ", "system"},
		{"in-window glass", "IN-WINDOW", "in-window"},
		{"none uppercase", "NONE", "none"},
		{"unknown resets to empty", "vibrancy", ""},
		{"whitespace resets to empty", "   ", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.WindowBackdrop = tc.raw
			if err := Save(path, cfg); err != nil {
				t.Fatalf("Save(%q): %v", tc.raw, err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("ReadFile: %v", err)
			}
			hasField := strings.Contains(string(data), `"window_backdrop"`)
			if tc.want == "" && hasField {
				t.Fatalf("expected empty window_backdrop to be omitted from JSON: %s", data)
			}
			if tc.want != "" && !hasField {
				t.Fatalf("expected window_backdrop=%q in JSON: %s", tc.want, data)
			}
			got, err := Load(path)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if got.WindowBackdrop != tc.want {
				t.Fatalf("round-trip WindowBackdrop(%q) = %q, want %q", tc.raw, got.WindowBackdrop, tc.want)
			}
		})
	}

	rawJSON := `{"window_backdrop": "  TaBbEd "}`
	if err := os.WriteFile(path, []byte(rawJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load raw valid backdrop: %v", err)
	}
	if got.WindowBackdrop != "tabbed" {
		t.Fatalf("Load raw WindowBackdrop = %q, want %q", got.WindowBackdrop, "tabbed")
	}

	badJSON := `{"window_backdrop": "unsupported"}`
	if err := os.WriteFile(path, []byte(badJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err = Load(path)
	if err != nil {
		t.Fatalf("Load raw unknown backdrop: %v", err)
	}
	if got.WindowBackdrop != "" {
		t.Fatalf("Load unknown WindowBackdrop = %q, want empty string", got.WindowBackdrop)
	}
}

func TestUpdateMirrorConfigAndValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")

	// 内置镜像池返回独立副本且均为合法 HTTPS 前缀。
	presets := BuiltInUpdateMirrors()
	if len(presets) != 3 {
		t.Fatalf("BuiltInUpdateMirrors len = %d, want 3", len(presets))
	}
	for _, p := range presets {
		norm, err := ValidateUpdateMirror(p.URL)
		if err != nil || norm != p.URL {
			t.Fatalf("preset %q invalid: norm=%q err=%v", p.URL, norm, err)
		}
	}
	presets[0].URL = "mutated"
	if BuiltInUpdateMirrors()[0].URL == "mutated" {
		t.Fatal("BuiltInUpdateMirrors must return a fresh slice")
	}

	// 合法与非法地址校验。
	validCases := []struct {
		raw  string
		want string
	}{
		{"", UpdateMirrorAuto},
		{"  AUTO ", UpdateMirrorAuto},
		{"direct", UpdateMirrorDirect},
		{"https://ghfast.top", "https://ghfast.top/"},
		{"https://mirror.example.com/gh/", "https://mirror.example.com/gh/"},
	}
	for _, tc := range validCases {
		got, err := ValidateUpdateMirror(tc.raw)
		if err != nil || got != tc.want {
			t.Errorf("ValidateUpdateMirror(%q) = (%q, %v), want (%q, nil)", tc.raw, got, err, tc.want)
		}
	}
	invalidCases := []string{
		"http://ghfast.top/",
		"http://127.0.0.1:8080/",
		"https://user:pass@ghfast.top/",
		"https://ghfast.top/?token=1",
		"https://ghfast.top/#frag",
		"https:///missing-host",
		"https://ghfast.top/with space",
	}
	for _, raw := range invalidCases {
		if got, err := ValidateUpdateMirror(raw); err == nil {
			t.Errorf("ValidateUpdateMirror(%q) succeeded with %q, want error", raw, got)
		}
	}

	// 显式保存 direct 与 fallback=false 后可完整往返；旧配置缺字段保留默认值。
	cfg := DefaultConfig()
	cfg.UpdateMirror = UpdateMirrorDirect
	cfg.UpdateFallbackDirect = false
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.UpdateMirror != UpdateMirrorDirect || got.UpdateFallbackDirect {
		t.Fatalf("round-trip update config = (%q, %v), want (direct, false)", got.UpdateMirror, got.UpdateFallbackDirect)
	}

	if err := os.WriteFile(path, []byte(`{"theme_id":"system"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	legacy, err := Load(path)
	if err != nil {
		t.Fatalf("Load legacy config: %v", err)
	}
	if legacy.UpdateMirror != UpdateMirrorAuto || !legacy.UpdateFallbackDirect {
		t.Fatalf("legacy config defaults = (%q, %v), want (auto, true)", legacy.UpdateMirror, legacy.UpdateFallbackDirect)
	}
}
