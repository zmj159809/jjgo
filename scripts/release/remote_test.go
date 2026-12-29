package main

import (
	"archive/tar"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const remoteBase = "jjgo-1.2.3-darwin-arm64"

func remoteArchive(t *testing.T, extra *tar.Header) []byte {
	t.Helper()
	var buf, sums bytes.Buffer
	tw := tar.NewWriter(&buf)
	for suffix, content := range map[string][]byte{
		".dmg": []byte("DMG"), "-portable.zip": []byte("ZIP"), ".tar.gz": testMacArchive(t, "1.2.3"),
	} {
		name := remoteBase + suffix
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(content), name)
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0644, Size: int64(len(content))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.WriteHeader(&tar.Header{Name: "SHA256SUMS", Mode: 0644, Size: int64(sums.Len())}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(sums.Bytes()); err != nil {
		t.Fatal(err)
	}
	if extra != nil {
		if err := tw.WriteHeader(extra); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte("x")[:extra.Size]); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestRemoteDownloadRejectsInvalidPackages(t *testing.T) {
	for _, h := range []*tar.Header{
		{Name: "../outside", Size: 1}, {Name: "SHA256SUMS", Size: 1},
		{Name: "unknown", Size: 1}, {Name: "link", Typeflag: tar.TypeSymlink, Linkname: "../outside"},
		nil,
	} {
		opts := releaseOptions{macOSReleaseDir: t.TempDir(), manifest: mygoManifest{Name: "jjgo"}, version: "1.2.3"}
		data := remoteArchive(t, h)
		if h == nil {
			data = data[:len(data)/2]
		}
		if err := receiveMacOS(bytes.NewReader(data), opts); err == nil {
			t.Fatalf("accepted invalid download: %v", h)
		}
	}
}

func TestRemoteMacBuildAndLocalSigning(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux release coordinator")
	}
	for _, name := range []string{"jj", "git", "bash", "tar", "sha256sum"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skipf("integration test requires %s", name)
		}
	}
	worker := mustReadFile(t, "../macbuilder/build.sh")
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("JJ_CONFIG", os.DevNull)
	t.Setenv("JJ_USER", "Test")
	t.Setenv("JJ_EMAIL", "test@example.invalid")
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	repo := filepath.Join(dir, "repo")
	if out, err := exec.Command("jj", "git", "init", repo).CombinedOutput(); err != nil {
		t.Fatalf("init fixture: %s %v", out, err)
	}
	t.Chdir(repo)
	if err := os.MkdirAll("scripts/macbuilder", 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(name, data, 0700); err != nil {
			t.Fatal(err)
		}
	}
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(envUpdaterPrivateKey, base64.StdEncoding.EncodeToString(key))
	t.Setenv(envUpdaterPrivateKeyFile, "")
	manifest := mygoManifest{Name: "jjgo", Version: "1.2.3", Identifier: "org.example.jjgo"}
	manifest.Updates.PublicKey = base64.StdEncoding.EncodeToString(pub)
	manifest.Updates.GitHub = "org/jjgo"
	raw, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	write("mygo.json", raw)
	data := remoteArchive(t, nil)
	write("scripts/macbuilder/build.sh", worker)
	write(".gitignore", []byte(".env.release.local\nbuild/\n"))
	write(".env.release.local", []byte("stay on Linux"))
	write(filepath.Join(dir, "packages.tar"), data)
	stub := func(name, script string) {
		write(filepath.Join(dir, name), []byte("#!/bin/bash\nset -eu\n"+script))
	}
	// Run the actual SSH command locally against a disposable jj repository.
	// Stand in for the Mac packaging tools and verify both streams and cleanup.
	stub("ssh", `test -z "${MYGO_UPDATER_PRIVATE_KEY-}${MYGO_UPDATER_PRIVATE_KEY_FILE-}"
while [[ $1 != -- ]]; do shift; done
[[ $2 == "$(cat "$HOME/expected-host")" ]]
unset MACOS_KEEP_CACHE
export TMPDIR="$HOME/tmp"
/bin/bash -c "$3"
if [[ -e "$HOME/change" ]]; then echo changed > changed; fi
[[ ! -e "$HOME/fail" ]]`)
	stub("uname", "echo Darwin arm64")
	stub("go", `[[ $* == 'run ./scripts/release -platform darwin/arm64' ]]
[[ -f mygo.json && ! -e .env.release.local && ! -e .jj && ! -e .git ]]
work=${PWD%/src}
[[ $work == "$HOME/tmp"/jjgo-build.* && $GOFLAGS == *-modcacherw* ]]
for dir in "$TMPDIR" "$GOTMPDIR" "$GOPATH"; do
    [[ $dir == "$work/"* ]]
done
cache=$work
if [[ -f "$HOME/keep" ]]; then cache="$HOME/Library/Caches/jjgo-macbuilder"; fi
[[ $GOCACHE == "$cache/go-build" && $GOMODCACHE == "$cache/mod" ]]
for dir in "$GOCACHE" "$GOMODCACHE"; do
    mkdir -p "$dir"
    echo run >> "$dir/fixture"
done
mkdir -p build/darwin-arm64/jjgo.app build/release
tar -xf "$HOME/packages.tar" -C build/release
echo 'build output'`)
	stub("shasum", "shift 2; exec sha256sum \"$@\"")
	stub("codesign", `[[ -d ${!#} && ! -e "$HOME/badsig" ]]
echo "$*" >> "$HOME/signatures"
echo 'Signature=adhoc' >&2`)
	stub("ditto", `if [[ $1 == -x ]]; then mkdir "$4/jjgo.app"; else mkdir "$2"; fi`)
	stub("diskutil", "exit 0")
	if err := os.Mkdir(filepath.Join(dir, "tmp"), 0700); err != nil {
		t.Fatal(err)
	}
	args := []string{"-macos-ssh", "-platform", "darwin/arm64", "-require-signing"}
	checkClean := func() {
		t.Helper()
		if files, err := os.ReadDir(filepath.Join(dir, "tmp")); err != nil || len(files) != 0 {
			t.Fatalf("remote leftovers: %v %v", files, err)
		}
	}
	t.Setenv("MACOS_KEEP_CACHE", "0")
	t.Setenv("MACOS_SSH", "builder@mac.local")
	write(filepath.Join(dir, "expected-host"), []byte("builder@mac.local"))
	for _, fail := range []string{"badsig", "fail", "change"} {
		flag := filepath.Join(dir, fail)
		write(flag, nil)
		if err := run(args); err == nil {
			t.Fatalf("accepted %s", fail)
		}
		checkClean()
		if _, err := os.Stat("build/release/update-darwin-arm64.json"); !os.IsNotExist(err) {
			t.Fatal("failed build published an update")
		}
		if err := os.Remove(flag); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("MACOS_SSH", "")
	t.Setenv("MACOS_KEEP_CACHE", "")
	write(filepath.Join(dir, "keep"), nil)
	write(filepath.Join(dir, "expected-host"), []byte("mac"))
	write(filepath.Join(dir, "signatures"), nil)
	if err := run(args); err != nil {
		t.Fatal(err)
	}
	if calls := string(mustReadFile(t, filepath.Join(dir, "signatures"))); strings.Count(calls, "--verify") != 4 {
		t.Fatalf("missing signature checks: %s", calls)
	}
	checkClean()
	if got := mustReadFile(t, "build/release/"+remoteBase+".tar.gz"); !bytes.Contains(data, got) {
		t.Fatal("local signing changed the downloaded update")
	}
	mustReadFile(t, "build/release/update-darwin-arm64.json")

	cache := filepath.Join(dir, "Library", "Caches", "jjgo-macbuilder")
	t.Setenv("MACOS_KEEP_CACHE", "1")
	if err := run(args); err != nil {
		t.Fatal(err)
	}
	checkClean()
	if err := os.Remove(filepath.Join(dir, "keep")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MACOS_KEEP_CACHE", "0")
	if err := run(args); err != nil {
		t.Fatal(err)
	}
	checkClean()
	for _, name := range []string{"go-build", "mod"} {
		if got := string(mustReadFile(t, filepath.Join(cache, name, "fixture"))); got != "run\nrun\n" {
			t.Fatalf("expected two cached builds for %s, got %q", name, got)
		}
	}
	t.Setenv("MACOS_KEEP_CACHE", "invalid")
	if err := run(args); err == nil || !strings.Contains(err.Error(), "MACOS_KEEP_CACHE") {
		t.Fatalf("unexpected cache option result: %v", err)
	}
}
