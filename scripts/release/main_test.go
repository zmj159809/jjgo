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

func mustReadFile(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
