package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMergeGoFlagsTags(t *testing.T) {
	t.Parallel()
	cases := []struct {
		existing string
		tags     string
		want     string
	}{
		{"", "mygo_nowebview", "-tags=mygo_nowebview"},
		{"-mod=readonly", "mygo_nowebview", "-mod=readonly -tags=mygo_nowebview"},
		{"-tags=custom -race", "mygo_nowebview", "-tags=custom,mygo_nowebview -race"},
		{"-tags custom -trimpath", "mygo_nowebview,extra", "-tags=custom,mygo_nowebview,extra -trimpath"},
		{"-tags=mygo_nowebview", "mygo_nowebview", "-tags=mygo_nowebview"},
		{`"-ldflags=-s -w" '-tags=first second'`, "third", `"-ldflags=-s -w" -tags=first,second,third`},
	}
	for _, tc := range cases {
		if got, err := mergeGoFlagsTags(tc.existing, tc.tags); err != nil || got != tc.want {
			t.Errorf("mergeGoFlagsTags(%q, %q) = %q, want %q", tc.existing, tc.tags, got, tc.want)
		}
	}
}

func TestCreatePortableZipAndChecksums(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	binPath := filepath.Join(dir, "jjgo.exe")
	readmePath := filepath.Join(dir, "README.md")
	setupPath := filepath.Join(dir, "jjgo-0.4.0-windows-amd64-setup.exe")

	if err := os.WriteFile(binPath, []byte("fake-binary-bytes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(readmePath, []byte("# jjgo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(setupPath, []byte("fake-installer"), 0o755); err != nil {
		t.Fatal(err)
	}

	zipPath := filepath.Join(dir, "jjgo-0.4.0-windows-amd64-portable.zip")
	if err := writePortableZip(zipPath, []zipSource{
		{Src: binPath, Name: "jjgo.exe"},
		{Src: readmePath, Name: "README.md"},
	}); err != nil {
		t.Fatalf("writePortableZip: %v", err)
	}

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("open generated zip: %v", err)
	}
	defer zr.Close()
	if len(zr.File) != 2 || zr.File[0].Name != "jjgo.exe" || zr.File[1].Name != "README.md" {
		t.Fatalf("unexpected zip entries: %+v", zr.File)
	}
	rc, err := zr.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	gotBin, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil || string(gotBin) != "fake-binary-bytes" {
		t.Fatalf("zip binary mismatch: %q err=%v", string(gotBin), err)
	}

	sumsPath, entries, err := writeSHA256SUMS(dir, []string{zipPath, setupPath})
	if err != nil {
		t.Fatalf("writeSHA256SUMS: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 checksum entries, got %d", len(entries))
	}
	rawSums, err := os.ReadFile(sumsPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(rawSums)), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 checksum lines, got %q", string(rawSums))
	}
	wantZipHash := sha256.Sum256(mustReadFile(t, zipPath))
	wantLine := hex.EncodeToString(wantZipHash[:]) + "  jjgo-0.4.0-windows-amd64-portable.zip"
	if lines[0] != wantLine {
		t.Fatalf("first sorted checksum line = %q, want %q", lines[0], wantLine)
	}
}

func TestReleaseOutputOverlapAndArchiveSymlinks(t *testing.T) {
	build := filepath.Join(t.TempDir(), "build")
	targets := []string{"darwin/arm64"}
	for _, invalid := range []string{".", build, filepath.Join(build, "darwin-arm64", "nested")} {
		if err := validateOutputDir(invalid, build, targets); err == nil {
			t.Errorf("allowed release directory %q", invalid)
		}
	}
	if err := validateOutputDir(filepath.Join(build, "release"), build, targets); err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(t.TempDir(), "Test.app")
	if err := os.Mkdir(bundle, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("absent-target", filepath.Join(bundle, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	archive := filepath.Join(t.TempDir(), "test.zip")
	if err := writeDirZip(archive, bundle, "Test.app", ""); err != nil {
		t.Fatal(err)
	}
	reader, err := zip.OpenReader(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if len(reader.File) != 1 || reader.File[0].Name != "Test.app/link" || reader.File[0].Mode()&os.ModeSymlink == 0 {
		t.Fatalf("archive did not preserve symlink metadata: %+v", reader.File)
	}
	file, err := reader.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if data, err := io.ReadAll(file); err != nil || string(data) != "absent-target" {
		t.Fatalf("wrong symlink target: %q, %v", data, err)
	}
}

func TestCollectUpdateArtifactsAndChecksums(t *testing.T) {
	t.Parallel()
	stage := t.TempDir()
	out := t.TempDir()
	files := map[string]string{
		"jjgo.exe":                            "exe-bytes",
		"jjgo-0.5.1-windows-amd64.tar.gz":     "tar-bytes",
		"jjgo-0.5.0-to-0.5.1-windows-amd64.delta": "delta-bytes",
		"update-windows-amd64.json":           `{"version":"0.5.1"}`,
		"ignored.txt":                         "skip",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(stage, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := collectTargetArtifacts("jjgo", "jjgo", "0.5.1", "windows", "amd64", stage, out, true)
	if err != nil {
		t.Fatalf("collectTargetArtifacts: %v", err)
	}
	names := make([]string, 0, len(got))
	for _, p := range got {
		names = append(names, filepath.Base(p))
	}
	for _, want := range []string{
		"jjgo-0.5.1-windows-amd64-portable.zip",
		"jjgo-0.5.1-windows-amd64.tar.gz",
		"jjgo-0.5.0-to-0.5.1-windows-amd64.delta",
		"update-windows-amd64.json",
	} {
		found := false
		for _, n := range names {
			if n == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("missing artifact %q in %v", want, names)
		}
	}
	for _, n := range names {
		if n == "ignored.txt" {
			t.Fatalf("unexpected artifact ignored.txt in %v", names)
		}
	}
	sumsPath, entries, err := writeSHA256SUMS(out, got)
	if err != nil {
		t.Fatalf("writeSHA256SUMS: %v", err)
	}
	if len(entries) != 4 {
		t.Fatalf("expected 4 checksum entries, got %d (%+v)", len(entries), entries)
	}
	raw := string(mustReadFile(t, sumsPath))
	if !strings.Contains(raw, "update-windows-amd64.json") || !strings.Contains(raw, ".delta") || !strings.Contains(raw, ".tar.gz") {
		t.Fatalf("SHA256SUMS missing update artifacts:\n%s", raw)
	}
}

func TestParseReleaseEnvFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env.release.local")
	content := "\uFEFF# comment\r\n" +
		"\r\n" +
		"IGNORED_KEY=foo\r\n" +
		`export MYGO_UPDATER_PRIVATE_KEY_FILE="C:\Users\demo\AppData\Roaming\mygo\update-keys\jjgo\mygo-update.key"` + "\r\n" +
		"MYGO_UPDATER_PRIVATE_KEY='abc123=='\r\n"
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := parseReleaseEnvFile(envPath)
	if err != nil {
		t.Fatalf("parseReleaseEnvFile: %v", err)
	}
	if got["IGNORED_KEY"] != "" {
		t.Fatalf("unexpected non-allowlisted key in %+v", got)
	}
	wantFile := `C:\Users\demo\AppData\Roaming\mygo\update-keys\jjgo\mygo-update.key`
	if got[envUpdaterPrivateKeyFile] != wantFile {
		t.Fatalf("key file = %q, want %q", got[envUpdaterPrivateKeyFile], wantFile)
	}
	if got[envUpdaterPrivateKey] != "abc123==" {
		t.Fatalf("key = %q, want %q", got[envUpdaterPrivateKey], "abc123==")
	}

	badPath := filepath.Join(dir, "bad.env")
	secretLike := "super-secret-value-without-equals"
	if err := os.WriteFile(badPath, []byte(secretLike+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := parseReleaseEnvFile(badPath); err == nil {
		t.Fatalf("expected error on invalid line")
	} else if strings.Contains(err.Error(), secretLike) {
		t.Fatalf("error leaked line content: %v", err)
	}
}

func TestResolveSigningKey(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "mygo-update.key")
	if err := os.WriteFile(keyPath, []byte("file-key==\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	envPath := filepath.Join(dir, ".env.release.local")
	if err := os.WriteFile(envPath, []byte(envUpdaterPrivateKeyFile+"="+keyPath+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	noEnv := func(string) string { return "" }

	// Env file key path works.
	got, err := resolveSigningKey(envPath, noEnv, true)
	if err != nil || got != "file-key==" {
		t.Fatalf("env file path = (%q, %v), want (%q, nil)", got, err, "file-key==")
	}

	// Direct environment variable overrides env file.
	got, err = resolveSigningKey(envPath, func(k string) string {
		if k == envUpdaterPrivateKey {
			return "env-key=="
		}
		return ""
	}, true)
	if err != nil || got != "env-key==" {
		t.Fatalf("env override = (%q, %v), want (%q, nil)", got, err, "env-key==")
	}

	// Environment key file overrides env file.
	altKeyPath := filepath.Join(dir, "alt.key")
	if err := os.WriteFile(altKeyPath, []byte("alt-file-key==\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = resolveSigningKey(envPath, func(k string) string {
		if k == envUpdaterPrivateKeyFile {
			return altKeyPath
		}
		return ""
	}, true)
	if err != nil || got != "alt-file-key==" {
		t.Fatalf("env key file override = (%q, %v), want (%q, nil)", got, err, "alt-file-key==")
	}

	// Missing env file fails only when signing is required.
	missingEnv := filepath.Join(dir, "missing.env")
	if got, err := resolveSigningKey(missingEnv, noEnv, false); err != nil || got != "" {
		t.Fatalf("optional missing env = (%q, %v), want (\"\", nil)", got, err)
	}
	if _, err := resolveSigningKey(missingEnv, noEnv, true); err == nil {
		t.Fatalf("expected error when signing is required and env file is missing")
	}

	// Empty key file fails explicitly.
	emptyKey := filepath.Join(dir, "empty.key")
	if err := os.WriteFile(emptyKey, []byte("  \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	emptyEnv := filepath.Join(dir, "empty.env")
	if err := os.WriteFile(emptyEnv, []byte(envUpdaterPrivateKeyFile+"="+emptyKey+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveSigningKey(emptyEnv, noEnv, true); err == nil {
		t.Fatalf("expected error on empty signing key file")
	}
}

func TestValidateSignedManifests(t *testing.T) {
	t.Parallel()
	targets := []string{"windows/amd64", "linux/amd64"}
	if err := validateSignedManifests(targets, []string{
		filepath.Join("out", "update-windows-amd64.json"),
		filepath.Join("out", "update-linux-amd64.json"),
	}); err != nil {
		t.Fatalf("expected manifests valid, got %v", err)
	}
	if err := validateSignedManifests(targets, []string{
		filepath.Join("out", "update-windows-amd64.json"),
	}); err == nil || !strings.Contains(err.Error(), "update-linux-amd64.json") {
		t.Fatalf("expected missing update-linux-amd64.json error, got %v", err)
	}
}

func mustReadFile(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
