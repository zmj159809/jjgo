package github

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var repoName = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,100}$`)

// Keep clone destinations portable and reject device names even when an import originates off Windows.
var reservedName = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[1-9]|lpt[1-9])(?:\.|$)`)

type Source struct {
	Name, URL string
	SSH       bool
}

// Parse accepts only canonicalizable GitHub HTTPS/SSH or owner/repo input. Never accept credentials, flags, local paths, or arbitrary transports.
func Parse(input string) (Source, error) {
	bad := errors.New("expected owner/repo or a GitHub.com HTTPS/SSH clone URL")
	s := strings.TrimSpace(input)
	ssh := false
	switch {
	case strings.HasPrefix(s, "git@github.com:"):
		ssh = true
		s = strings.TrimPrefix(s, "git@github.com:")
	case strings.Contains(s, "://"):
		u, e := url.Parse(s)
		if e != nil || !strings.EqualFold(u.Host, "github.com") || strings.ContainsAny(s, "?#%\\") {
			return Source{}, bad
		}
		switch u.Scheme {
		case "https":
			if u.User != nil {
				return Source{}, bad
			}
		case "ssh":
			if u.User == nil || u.User.String() != "git" {
				return Source{}, bad
			}
			ssh = true
		default:
			return Source{}, bad
		}
		s = strings.TrimPrefix(u.Path, "/")
	}
	s = strings.TrimSuffix(strings.TrimSuffix(s, "/"), ".git")
	p := strings.Split(s, "/")
	if len(p) != 2 || !ownerName.MatchString(p[0]) || !repoName.MatchString(p[1]) || reservedName.MatchString(p[1]) || strings.HasSuffix(p[1], ".") || !filepath.IsLocal(p[1]) || strings.EqualFold(p[1], ".git") || strings.EqualFold(p[1], ".jj") {
		return Source{}, bad
	}
	base := "https://github.com/"
	if ssh {
		base = "git@github.com:"
	}
	return Source{s, base + s + ".git", ssh}, nil
}

type cloneRunner func(context.Context, string, string, []string, []string, io.Writer) error

func execClone(ctx context.Context, binary, dir string, args, env []string, log io.Writer) error {
	cmd := exec.CommandContext(ctx, binary, args...)
	hideWindow(cmd)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout = log
	cmd.Stderr = log
	cmd.WaitDelay = 2 * time.Second
	return runCloneProcess(ctx, cmd)
}
func cloneEnv(src Source, auth Auth) []string {
	var env []string
	for _, s := range os.Environ() {
		k, _, _ := strings.Cut(strings.ToUpper(s), "=")
		if strings.HasPrefix(k, "GIT_TRACE") || (strings.HasPrefix(k, "GIT_CONFIG_") && k != "GIT_CONFIG_GLOBAL" && k != "GIT_CONFIG_SYSTEM" && k != "GIT_CONFIG_NOSYSTEM") || k == "GIT_CURL_VERBOSE" || k == "RUST_LOG" || k == "GIT_TERMINAL_PROMPT" || k == "GCM_INTERACTIVE" || k == "GH_TOKEN" || k == "GITHUB_TOKEN" || k == "GIT_SSH_COMMAND" {
			continue
		}
		env = append(env, s)
	}
	env = append(env, "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never")
	if src.SSH {
		return append(env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes -o StrictHostKeyChecking=yes")
	}
	if auth.token != "" {
		basic := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + auth.token))
		env = append(env, "GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_0=http."+src.URL+".extraHeader", "GIT_CONFIG_VALUE_0=Authorization: Basic "+basic, "GIT_CONFIG_KEY_1=http.followRedirects", "GIT_CONFIG_VALUE_1=false")
	}
	return env
}

// Progress deliberately emits only known stages and numeric percentages, never remote-controlled output, auth headers, or credential-helper diagnostics.
type progressSink struct {
	partial []byte
	emit    func(string)
	last    string
	lastAt  time.Time
	lines   int
}

var percent = regexp.MustCompile(`(?:^|\s)(100|[1-9]?[0-9])%`)

func (p *progressSink) flush() {
	line := strings.ToLower(string(p.partial))
	p.partial = p.partial[:0]
	if line == "" {
		return
	}
	p.lines++
	msg := fmt.Sprintf("JJ · %d", p.lines)
	for _, key := range []string{"fetching", "receiving objects", "resolving deltas", "counting objects", "compressing objects", "checking out", "cloning", "working copy"} {
		if strings.Contains(line, key) {
			msg = key
			break
		}
	}
	if m := percent.FindStringSubmatch(line); len(m) > 0 {
		msg += " " + m[1] + "%"
	}
	if p.emit != nil && msg != p.last && (p.lastAt.IsZero() || time.Since(p.lastAt) > 100*time.Millisecond) {
		p.last = msg
		p.lastAt = time.Now()
		p.emit(msg)
	}
}
func (p *progressSink) Write(data []byte) (int, error) {
	for _, b := range data {
		if b == '\n' || b == '\r' {
			p.flush()
		} else if len(p.partial) < 2048 {
			p.partial = append(p.partial, b)
		}
	}
	return len(data), nil
}

// Clone reserves a new directory atomically. Never reuse or recursively remove a directory (including on failure).
func (s Service) Clone(ctx context.Context, input, parent string, auth Auth, progress func(string)) (string, error) {
	src, err := Parse(input)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(parent) {
		return "", errors.New("choose an absolute parent directory")
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	parent = filepath.Clean(parent)
	base := strings.Split(src.Name, "/")[1]
	dest := filepath.Join(parent, base)
	if err = os.Mkdir(dest, 0700); err != nil {
		return "", fmt.Errorf("cannot create new clone directory: %w", err)
	}
	bin := s.JJ
	if bin == "" {
		bin = "jj"
	}
	run := s.runClone
	if run == nil {
		run = execClone
	}
	sink := &progressSink{emit: progress}
	err = run(ctx, bin, parent, []string{"git", "clone", "--colocate", "--color=never", "--", src.URL, dest}, cloneEnv(src, auth), sink)
	sink.flush()
	if ctx.Err() != nil {
		return "", fmt.Errorf("%w; inspect %s before retrying", ctx.Err(), dest)
	}
	if err != nil {
		return "", fmt.Errorf("JJ clone failed; check network, access and destination %s", dest)
	}
	return dest, nil
}
