package main

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var commitID = regexp.MustCompile("^[0-9a-f]{40}\r?\n$")

// Use the current jj snapshot, including tracked edits, without copying local
// build output, ignored credentials or repository metadata to the Mac.
func releaseCommand(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if key != envUpdaterPrivateKey && key != envUpdaterPrivateKeyFile {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	cmd.Stderr = os.Stderr
	cmd.WaitDelay = 2 * time.Second
	return cmd
}

func releaseRevision() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := releaseCommand(ctx, "jj", "--no-pager", "--color=never", "log", "--no-graph",
		"-r", "@ ~ conflicts()", "-T", `commit_id ++ "\n"`)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("read local release revision with jj: %w", err)
	}
	if !commitID.Match(out) {
		return "", errors.New("release-all needs a conflict-free jj working copy")
	}
	return string(bytes.TrimSpace(out)), nil
}

func checkRevision(want string) error {
	got, err := releaseRevision()
	if err != nil {
		return err
	}
	if got != want {
		return errors.New("local release revision changed during the build")
	}
	return nil
}

// jj does not export archives. Read the exact Git object from its backing
// store, completing the export before starting any remote execution.
func exportMacSource(ctx context.Context, dir, revision string) (*os.File, error) {
	root, err := releaseCommand(ctx, "jj", "--ignore-working-copy", "git", "root").Output()
	if err != nil {
		return nil, fmt.Errorf("locate jj Git store: %w", err)
	}
	src, err := os.CreateTemp(dir, "source-*.tar")
	if err != nil {
		return nil, err
	}
	cmd := releaseCommand(ctx, "git", "--git-dir="+strings.TrimRight(string(root), "\r\n"),
		"-c", "core.autocrlf=false", "--no-replace-objects", "archive", "--format=tar", revision)
	cmd.Stdout = src
	if err := cmd.Run(); err != nil {
		src.Close()
		return nil, fmt.Errorf("export jj snapshot: %w", err)
	}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		src.Close()
		return nil, err
	}
	return src, nil
}

// The only substitution in the remote command is a validated hex commit ID.
const macBuild = `set -e
base=${TMPDIR:-/tmp}
work=$(mktemp -d "${base%%/}/jjgo-build.XXXXXXXX")
trap 'cd / && rm -rf "$work"' EXIT
echo "Mac build directory: $work" >&2
trap 'exit 1' HUP INT TERM
cd "$work"
cat > source.tar
test "$(git get-tar-commit-id < source.tar)" = "%s"
mkdir src
tar -xf source.tar -C src
/bin/bash src/scripts/macbuilder/build.sh`

func fetchMacOS(opts releaseOptions, revision string) error {
	remote := strings.ReplaceAll(fmt.Sprintf(macBuild, revision), "\r\n", "\n")
	switch os.Getenv("MACOS_KEEP_CACHE") {
	case "0":
	case "", "1":
		remote += " --keep-cache"
	default:
		return errors.New("MACOS_KEEP_CACHE must be 0 or 1")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Minute)
	defer cancel()
	src, err := exportMacSource(ctx, opts.macOSReleaseDir, revision)
	if err != nil {
		return err
	}
	defer src.Close()
	host := os.Getenv("MACOS_SSH")
	if host == "" {
		host = "mac"
	}
	fmt.Printf("Building jj snapshot %s on %s\n", revision, host)
	cmd := releaseCommand(ctx, "ssh", "-T", "-oForwardAgent=no", "-oClearAllForwardings=yes",
		"-oConnectTimeout=10", "--", host, remote)
	cmd.Stdin = src
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	err = receiveMacOS(stdout, opts)
	if err != nil {
		cancel()
	}
	if err := errors.Join(cmd.Wait(), err); err != nil {
		return fmt.Errorf("Mac build on %s failed: %w", host, err)
	}
	return nil
}

// Only materialize the four files accepted by importMacOSRelease. Do not
// let an archive choose destination paths, permissions or link targets.
func receiveMacOS(src io.Reader, opts releaseOptions) error {
	base := resolveSlug(opts.manifest) + "-" + opts.version + "-darwin-arm64"
	if filepath.Base(base) != base {
		return errors.New("invalid macOS package name")
	}
	pending := map[string]int64{
		base + ".dmg": 1 << 30, base + "-portable.zip": 1 << 30, base + ".tar.gz": 1 << 30, "SHA256SUMS": 4096,
	}
	stream := &io.LimitedReader{R: src, N: (3 << 30) + (1 << 20)}
	tr := tar.NewReader(stream)
	for {
		entry, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if entry.Typeflag != tar.TypeReg || entry.Size <= 0 || entry.Size > pending[entry.Name] {
			return errors.New("unexpected, repeated or oversized macOS package")
		}
		delete(pending, entry.Name)
		file, err := os.OpenFile(filepath.Join(opts.macOSReleaseDir, entry.Name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		_, err = io.CopyN(file, tr, entry.Size)
		if err := errors.Join(err, file.Close()); err != nil {
			return err
		}
	}
	// Drain tar record padding before waiting for ssh.
	if _, err := io.Copy(io.Discard, stream); err != nil {
		return err
	}
	if stream.N == 0 || len(pending) != 0 {
		return errors.New("incomplete or oversized macOS packages")
	}
	return nil
}
