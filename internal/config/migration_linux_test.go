package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLinuxUserInstallMigratesOnlyMissingFiles(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "settings"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	app := filepath.Join(home, ".local", "jjgo.app")
	old := filepath.Join(app, "data")
	dst := filepath.Join(home, "settings", "jjgo")
	write := func(name, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(name, content string) {
		t.Helper()
		if got, err := os.ReadFile(name); err != nil || string(got) != content {
			t.Fatalf("read %s: %q, %v", name, got, err)
		}
	}
	exe := filepath.Join(app, "jjgo")
	write(exe, "")
	write(filepath.Join(old, "config.json"), `{"theme_id":"nord"}`)
	write(filepath.Join(old, "reviews", "first.json"), "first")
	write(filepath.Join(old, "reviews", "second.json"), "old")
	write(filepath.Join(dst, "reviews", "second.json"), "new")
	write(filepath.Join(old, "reviews", "third.json"), "old")
	write(filepath.Join(dst, "reviews", "third.json.migrated"), "already imported")
	write(filepath.Join(old, "logs", "previous.log"), "log")
	if err := os.Symlink(exe, filepath.Join(home, "launcher")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(exe, filepath.Join(old, "reviews", "link.json")); err != nil {
		t.Fatal(err)
	}
	resolve := func() (PortablePaths, bool, error) {
		return resolvePortablePathsWith(filepath.Join(home, "launcher"), home, "linux", nil, resolveUserFallbackPaths)
	}
	paths, installed, err := resolve()
	if err != nil || !installed || paths.DataDir != dst || paths.CacheDir != filepath.Join(home, "cache", "jjgo") {
		t.Fatalf("installed paths: %+v %v %v", paths, installed, err)
	}
	if _, err := os.Stat(paths.ConfigPath); !os.IsNotExist(err) {
		t.Fatalf("resolution must be read-only: %v", err)
	}
	if _, err := ensurePortablePathsWith(resolve, resolveUserFallbackPaths, ensureDirsAndProbeWritable); err != nil {
		t.Fatal(err)
	}
	check(paths.ConfigPath, `{"theme_id":"nord"}`)
	check(filepath.Join(paths.ReviewsDir, "first.json"), "first")
	check(filepath.Join(paths.ReviewsDir, "second.json"), "new")
	for _, name := range []string{"reviews/link.json", "reviews/third.json", "logs/previous.log"} {
		if _, err := os.Stat(filepath.Join(dst, name)); !os.IsNotExist(err) {
			t.Fatalf("unexpected migrated file %s: %v", name, err)
		}
	}
	write(paths.ConfigPath, "{}")
	if _, err := ensurePortablePathsWith(resolve, resolveUserFallbackPaths, ensureDirsAndProbeWritable); err != nil {
		t.Fatal(err)
	}
	check(paths.ConfigPath, "{}")
	check(filepath.Join(old, "config.json"), `{"theme_id":"nord"}`)
	for _, dir := range []string{"tools/jjgo.app", ".local/jjgo.app-backup"} {
		loc := filepath.Join(home, dir)
		paths, installed, err := resolvePortablePathsWith(filepath.Join(loc, "jjgo"), home, "linux", nil, resolveUserFallbackPaths)
		if err != nil || installed || paths.DataDir != filepath.Join(loc, "data") {
			t.Fatalf("portable paths: %+v %v %v", paths, installed, err)
		}
	}
}

func TestLinuxUserInstallRetriesPartialMigration(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "settings"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	app := filepath.Join(home, ".local", "jjgo.app")
	old := filepath.Join(app, "data")
	if err := os.MkdirAll(filepath.Join(old, "reviews"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"config.json", "reviews/pending.json"} {
		if err := os.WriteFile(filepath.Join(old, name), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	resolve := func() (PortablePaths, bool, error) {
		return resolvePortablePathsWith(filepath.Join(app, "jjgo"), home, "linux", nil, resolveUserFallbackPaths)
	}
	dst := filepath.Join(home, "settings", "jjgo")
	if err := os.MkdirAll(dst, 0o700); err != nil {
		t.Fatal(err)
	}
	blocker := filepath.Join(dst, "reviews")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	paths, err := ensurePortablePathsWith(resolve, resolveUserFallbackPaths, ensureDirsAndProbeWritable)
	if err == nil || paths.ConfigPath == "" {
		t.Fatalf("expected recoverable migration error, got %+v %v", paths, err)
	}
	if err := os.Rename(blocker, blocker+".bak"); err != nil {
		t.Fatal(err)
	}
	if _, err := ensurePortablePathsWith(resolve, resolveUserFallbackPaths, ensureDirsAndProbeWritable); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{paths.ConfigPath, filepath.Join(paths.ReviewsDir, "pending.json")} {
		if got, err := os.ReadFile(file); err != nil || string(got) != "{}" {
			t.Fatalf("failed to recover %s: %q, %v", file, got, err)
		}
	}
}
