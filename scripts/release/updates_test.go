package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func testMacArchive(t *testing.T, version string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	plist := fmt.Sprintf(`<plist version="1.0"><dict>
        <key>CFBundleIdentifier</key><string>org.example.jjgo</string>
        <key>CFBundleExecutable</key><string>jjgo</string>
        <key>CFBundleShortVersionString</key><string>%s</string>
    </dict></plist>`, version)
	for name, data := range map[string]string{
		"Info.plist":                   plist,
		"MacOS/jjgo":                   "\xcf\xfa\xed\xfe\x0c\x00\x00\x01",
		"_CodeSignature/CodeResources": "fixture",
	} {
		h := &tar.Header{Name: "jjgo.app/Contents/" + name, Mode: 0755, Size: int64(len(data))}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestMacOSSigningFromEnvironmentRequiresNativeBundle(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("macOS can build and sign bundles locally")
	}
	t.Chdir(t.TempDir())
	if err := os.WriteFile("mygo.json", []byte(`{"name":"jjgo","version":"1.0.0"}`), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envUpdaterPrivateKey, "test-key")
	if err := run([]string{"-platform", "darwin/arm64"}); err == nil || !strings.Contains(err.Error(), "-macos-release-dir") {
		t.Fatalf("expected native artifact requirement, got %v", err)
	}
}

func TestImportSignedMacOSRelease(t *testing.T) {
	t.Parallel()
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	opts := releaseOptions{
		manifest: mygoManifest{Name: "jjgo", Identifier: "org.example.jjgo"},
		buildDir: t.TempDir(), outDir: t.TempDir(), macOSReleaseDir: t.TempDir(),
		version: "1.2.3-beta.2", targets: []string{"darwin/arm64"}, requireSigning: true,
	}
	opts.manifest.Updates.GitHub = "org/jjgo"
	opts.manifest.Updates.PublicKey = base64.StdEncoding.EncodeToString(public)
	key := base64.StdEncoding.EncodeToString(private)
	const base = "jjgo-1.2.3-beta.2-darwin-arm64"
	var files []string
	archive := testMacArchive(t, opts.version)
	for suffix, content := range map[string][]byte{
		".tar.gz": archive, ".dmg": []byte("disk image"), "-portable.zip": []byte("portable"),
	} {
		p := filepath.Join(opts.macOSReleaseDir, base+suffix)
		if err := os.WriteFile(p, content, 0644); err != nil {
			t.Fatal(err)
		}
		files = append(files, p)
	}
	if _, _, err := writeSHA256SUMS(opts.macOSReleaseDir, files); err != nil {
		t.Fatal(err)
	}
	entries, sums, err := packageAndPublishRelease(opts, key)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 4 || sums != "SHA256SUMS" {
		t.Fatalf("unexpected artifacts %v, %q", entries, sums)
	}
	manifestPath := filepath.Join(opts.outDir, "update-darwin-arm64.json")
	raw := mustReadFile(t, manifestPath)
	var m updateManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	sig, err := base64.StdEncoding.DecodeString(m.Signature)
	digest := sha256.Sum256(archive)
	if err != nil || !ed25519.Verify(public, digest[:], sig) || m.Size != int64(len(archive)) || m.Version != opts.version || m.URL != "https://github.com/org/jjgo/releases/download/v1.2.3-beta.2/"+base+".tar.gz" {
		t.Fatalf("invalid signed manifest %s", raw)
	}
	// A valid checksum alone cannot identify the bundle version or CPU.
	path := filepath.Join(opts.macOSReleaseDir, base+".tar.gz")
	if err := validateMacArchive(path, opts, "amd64"); err == nil {
		t.Fatal("accepted arm64 binary for amd64")
	}
	if err := os.WriteFile(path, testMacArchive(t, "1.2.3-beta.1"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := packageAndPublishRelease(opts, key); err == nil || !strings.Contains(err.Error(), "SHA256SUMS") {
		t.Fatalf("expected checksum failure, got %v", err)
	}
	if _, _, err := writeSHA256SUMS(opts.macOSReleaseDir, files); err != nil {
		t.Fatal(err)
	}
	if _, _, err := packageAndPublishRelease(opts, key); err == nil {
		t.Fatal("accepted old bundle under new name")
	}
	if !bytes.Equal(mustReadFile(t, manifestPath), raw) {
		t.Fatal("invalid release replaced published manifest")
	}
	for _, change := range []func(*updateManifest){
		func(m *updateManifest) { m.Version = "1.2.3" },
		func(m *updateManifest) { m.URL += ".other" },
		func(m *updateManifest) { m.Size++ },
		func(m *updateManifest) { m.Signature = "invalid" },
	} {
		altered := m
		change(&altered)
		data, err := json.Marshal(altered)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(manifestPath, data, 0644); err != nil {
			t.Fatal(err)
		}
		if err := verifyUpdates(opts, opts.outDir); err == nil {
			t.Fatalf("accepted altered manifest %s", data)
		}
	}
	if err := os.Remove(manifestPath); err != nil {
		t.Fatal(err)
	}
	if err := verifyUpdates(opts, opts.outDir); err == nil {
		t.Fatal("accepted missing update manifest")
	}
}

func TestCollectArchRecipe(t *testing.T) {
	t.Parallel()
	stage, out := t.TempDir(), t.TempDir()
	for _, name := range []string{"PKGBUILD", "jjgo-16x16.png", "jjgo-128x128.png", "jjgo-1.0.0-linux-amd64.tar.gz", "jjgo.png"} {
		if err := os.WriteFile(filepath.Join(stage, name), []byte(name), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := collectTargetArtifacts("jjgo", "jjgo", "1.0.0", "linux", "amd64", stage, out, false); err != nil {
		t.Fatal(err)
	}
	mustReadFile(t, filepath.Join(out, "jjgo-1.0.0-linux-amd64.tar.gz"))
	recipe, err := zip.OpenReader(filepath.Join(out, "jjgo-1.0.0-linux-amd64-PKGBUILD.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer recipe.Close()
	if len(recipe.File) != 3 {
		t.Fatalf("unexpected recipe entries %v", recipe.File)
	}
	for _, name := range []string{"PKGBUILD", "jjgo-16x16.png", "jjgo-128x128.png"} {
		f, err := recipe.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}
