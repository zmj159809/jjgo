package jj

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultCmdTimeout     = 30 * time.Second
	defaultRemoteTimeout  = 120 * time.Second
	cmdWaitDelay          = 2 * time.Second
	maxLogHistory         = 200
	maxCapturedBytes      = 2048
	defaultMaxStderrBytes = 1 << 20
)

// RunRequest describes one jj CLI invocation.
type RunRequest struct {
	Dir            string
	Args           []string
	Timeout        time.Duration
	Remote         bool
	UseDirOnly     bool
	MaxStdoutBytes int
	MaxStderrBytes int
}

// RunResult holds the output and exit status of a jj invocation.
type RunResult struct {
	Stdout          string
	Stderr          string
	StdoutTotal     int64
	StdoutTruncated bool
	StderrTruncated bool
	ExitCode        int
	Duration        time.Duration
	Err             error
}

// CommandLogEntry records an executed command for the collapsible JJ console.
type CommandLogEntry struct {
	ID            uint64
	Timestamp     time.Time
	Command       string
	TargetChanges string
	Dir           string
	Duration      time.Duration
	ExitCode      int
	Stdout        string
	Stderr        string
	Err           string
}

// Runner executes jj CLI requests.
type Runner interface {
	Run(ctx context.Context, req RunRequest) RunResult
}

// ExecRunner executes real jj processes without spawning visible console windows on Windows.
type ExecRunner struct {
	Binary         string
	DefaultTimeout time.Duration
	RemoteTimeout  time.Duration

	mu       sync.RWMutex
	nextID   atomic.Uint64
	logs     []CommandLogEntry
	onLogged func(CommandLogEntry)
}

// NewExecRunner constructs an ExecRunner with default timeouts.
func NewExecRunner(binary string) *ExecRunner {
	if strings.TrimSpace(binary) == "" {
		binary = "jj"
	}
	return &ExecRunner{
		Binary:         binary,
		DefaultTimeout: defaultCmdTimeout,
		RemoteTimeout:  defaultRemoteTimeout,
	}
}

// SetOnCommand sets a callback invoked when a recorded operation finishes.
func (r *ExecRunner) SetOnCommand(fn func(CommandLogEntry)) {
	r.mu.Lock()
	r.onLogged = fn
	r.mu.Unlock()
}

// SetConfig updates binary path and remote timeout safely across goroutines.
func (r *ExecRunner) SetConfig(binary string, remoteTimeout time.Duration) {
	r.mu.Lock()
	if strings.TrimSpace(binary) != "" {
		r.Binary = binary
	} else {
		r.Binary = "jj"
	}
	if remoteTimeout > 0 {
		r.RemoteTimeout = remoteTimeout
	}
	r.mu.Unlock()
}

// Logs returns a snapshot copy of recorded command log entries (newest last).
func (r *ExecRunner) Logs() []CommandLogEntry {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]CommandLogEntry, len(r.logs))
	copy(out, r.logs)
	return out
}

// ClearLogs clears all recorded command entries.
func (r *ExecRunner) ClearLogs() {
	r.mu.Lock()
	r.logs = nil
	r.mu.Unlock()
}

// Run executes the requested jj command with --no-pager --color=never and hidden window.
func (r *ExecRunner) Run(ctx context.Context, req RunRequest) RunResult {
	r.mu.RLock()
	binary := r.Binary
	defaultTimeout := r.DefaultTimeout
	remoteTimeout := r.RemoteTimeout
	r.mu.RUnlock()

	if strings.TrimSpace(binary) == "" {
		binary = "jj"
	}

	args := buildCLIArgs(req)
	timeout := req.Timeout
	if timeout <= 0 {
		if req.Remote {
			timeout = remoteTimeout
			if timeout <= 0 {
				timeout = defaultRemoteTimeout
			}
		} else {
			timeout = defaultTimeout
			if timeout <= 0 {
				timeout = defaultCmdTimeout
			}
		}
	}

	logged := logOperation(req.Args)
	var command string
	var targets map[string]string
	if logged {
		command = RedactRemoteURLs(strings.ReplaceAll(FormatCommandPreview(req.Args...), "\n", " "))
		targets = r.consoleCommitChanges(ctx, req)
	}

	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, binary, args...)
	if req.Dir != "" {
		cmd.Dir = req.Dir
	}
	if req.Remote {
		cmd.Env = NonInteractiveGitEnv(os.Environ())
	}

	stderrLimit := defaultMaxStderrBytes
	if req.MaxStderrBytes > 0 {
		stderrLimit = req.MaxStderrBytes
	} else if req.MaxStderrBytes < 0 {
		stderrLimit = 0
	}
	stdout := limitedBuffer{limit: req.MaxStdoutBytes}
	stderr := limitedBuffer{limit: stderrLimit}
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	start := time.Now()
	err := startAndWaitProcess(runCtx, cmd)
	dur := time.Since(start)

	exitCode := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
		if runCtx.Err() == context.DeadlineExceeded {
			if errors.Is(err, context.DeadlineExceeded) {
				err = fmt.Errorf("command timed out after %s: %w", timeout, err)
			} else {
				err = fmt.Errorf("command timed out after %s: %w (%w)", timeout, context.DeadlineExceeded, err)
			}
		} else if errors.Is(runCtx.Err(), context.Canceled) && !errors.Is(err, context.Canceled) {
			err = fmt.Errorf("command canceled: %w (%w)", context.Canceled, err)
		}
	}

	res := RunResult{
		Stdout:          stdout.String(),
		Stderr:          stderr.String(),
		StdoutTotal:     stdout.total,
		StdoutTruncated: stdout.truncated,
		StderrTruncated: stderr.truncated,
		ExitCode:        exitCode,
		Duration:        dur,
		Err:             err,
	}

	if !logged {
		return res
	}
	logOut, logErr := RedactRemoteURLs(res.Stdout), RedactRemoteURLs(res.Stderr)
	prefixes := r.consoleChangePrefixes(runCtx, req, command, logOut, logErr)
	entry := CommandLogEntry{
		ID:            r.nextID.Add(1),
		Timestamp:     start,
		Command:       truncateCaptured(shortenConsoleChangeIDs(command, prefixes, false)),
		TargetChanges: consoleChangeLabels(command, targets),
		Dir:           req.Dir,
		Duration:      dur,
		ExitCode:      exitCode,
		Stdout:        truncateCaptured(shortenConsoleChangeIDs(logOut, prefixes, true)),
		Stderr:        truncateCaptured(shortenConsoleChangeIDs(logErr, prefixes, true)),
	}
	if err != nil {
		entry.Err = truncateCaptured(err.Error())
	}

	r.mu.Lock()
	r.logs = append(r.logs, entry)
	if len(r.logs) > maxLogHistory {
		r.logs = append([]CommandLogEntry(nil), r.logs[len(r.logs)-maxLogHistory:]...)
	}
	cb := r.onLogged
	r.mu.Unlock()

	if cb != nil {
		cb(entry)
	}
	return res
}

// limitedBuffer captures at most limit bytes (unbounded when limit <= 0) while
// discarding excess writes cleanly so child processes never fail with EPIPE.
type limitedBuffer struct {
	data      []byte
	limit     int
	total     int64
	truncated bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	b.total += int64(n)
	if b.limit <= 0 {
		b.data = append(b.data, p...)
		return n, nil
	}
	remain := b.limit - len(b.data)
	take := min(n, remain)
	if take > 0 {
		if len(b.data)+take > cap(b.data) {
			newCap := max(cap(b.data)*2, len(b.data)+take)
			if newCap > b.limit {
				newCap = b.limit
			}
			grown := make([]byte, len(b.data), newCap)
			copy(grown, b.data)
			b.data = grown
		}
		b.data = append(b.data, p[:take]...)
	}
	if take < n {
		b.truncated = true
	}
	return n, nil
}

func (b *limitedBuffer) String() string {
	return string(b.data)
}

func buildCLIArgs(req RunRequest) []string {
	args := make([]string, 0, len(req.Args)+4)
	args = append(args, "--no-pager", "--color=never")
	if !req.UseDirOnly && strings.TrimSpace(req.Dir) != "" {
		args = append(args, "-R", req.Dir)
	}
	args = append(args, req.Args...)
	return args
}

// FormatCommandPreview formats jj arguments into a readable command preview string.
func FormatCommandPreview(args ...string) string {
	var b strings.Builder
	b.WriteString("jj")
	for _, a := range args {
		b.WriteByte(' ')
		if a == "" || strings.ContainsAny(a, " \t\n\r\"'") {
			b.WriteByte('"')
			b.WriteString(strings.ReplaceAll(a, `"`, `\"`))
			b.WriteByte('"')
		} else {
			b.WriteString(a)
		}
	}
	return b.String()
}

// NonInteractiveGitEnv disables credential prompts for Git transports used by JJ and Git.
func NonInteractiveGitEnv(base []string) []string {
	env := make([]string, 0, len(base)+7)
	hasSSH := false
	for _, kv := range base {
		key, _, _ := strings.Cut(kv, "=")
		switch strings.ToUpper(key) {
		case "GIT_TERMINAL_PROMPT", "GIT_ASKPASS", "SSH_ASKPASS", "SSH_ASKPASS_REQUIRE", "ASKPASS", "GCM_INTERACTIVE":
			continue
		case "GIT_SSH_COMMAND":
			hasSSH = true
			env = append(env, kv)
		default:
			env = append(env, kv)
		}
	}
	env = append(env, "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "SSH_ASKPASS=", "SSH_ASKPASS_REQUIRE=never", "ASKPASS=", "GCM_INTERACTIVE=Never")
	if !hasSSH {
		env = append(env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
	}
	return env
}

// Unknown commands are unlogged so new refresh queries cannot flood the console.
func logOperation(args []string) bool {
	if len(args) == 0 {
		return false
	}
	options := args
	if i := slices.Index(options, "--"); i >= 0 {
		options = options[:i]
	}
	if slices.Contains(options, "--help") || slices.Contains(options, "-h") || slices.Contains(options, "--dry-run") {
		return false
	}
	if len(args) >= 2 {
		switch args[0] {
		case "op", "operation":
			return slices.Contains([]string{"restore", "revert", "undo", "integrate", "abandon"}, args[1])
		case "bookmark":
			return slices.Contains([]string{"create", "set", "move", "advance", "rename", "delete", "forget", "track", "untrack"}, args[1])
		case "tag":
			return slices.Contains([]string{"set", "delete", "track", "untrack"}, args[1])
		case "workspace":
			return slices.Contains([]string{"add", "remove", "forget", "rename", "update-stale"}, args[1])
		case "git":
			if args[1] == "remote" {
				return len(args) > 2 && slices.Contains([]string{"add", "remove", "rename", "set-url"}, args[2])
			}
			return !(args[1] == "push" && slices.Contains(options, "-n")) && slices.Contains([]string{"init", "clone", "fetch", "push", "import", "export"}, args[1])
		}
	}
	if args[0] == "resolve" {
		return !slices.Contains(options, "--list") && !slices.Contains(options, "-l")
	}
	return slices.Contains([]string{"new", "commit", "describe", "edit", "abandon", "restore", "rebase", "split", "squash", "simplify-parents", "duplicate", "absorb", "undo", "redo"}, args[0])
}

var (
	consoleCommitOrOpID = regexp.MustCompile(`\b(?:[0-9a-f]{128}|[0-9a-f]{64}|[0-9a-f]{40})\b`)
	consoleFullCommitID = regexp.MustCompile(`\b(?:[0-9a-f]{64}|[0-9a-f]{40})\b`)
	consoleFullChangeID = regexp.MustCompile(`\b[k-z]{32}\b`)
	// JJ's default commit summary prints the 8-character change ID followed by the commit ID.
	consoleSummaryID = regexp.MustCompile(`\b[k-z]{8}[ \t]+[0-9a-f]{8,64}\b`)
	consoleURL       = regexp.MustCompile(`(?i)[a-z][a-z0-9+.-]*://[^\s"<>]+`)
)

// consoleChangePrefixes asks JJ to resolve IDs in the repository, not just in
// the visible log or console entries. Unresolved IDs retain their original text.
func (r *ExecRunner) consoleChangePrefixes(ctx context.Context, req RunRequest, command, stdout, stderr string) map[string]string {
	if req.Dir == "" {
		return nil
	}
	const limit = 32
	ids := make(map[string]struct{})
	var terms []string
	add := func(id string) {
		if _, exists := ids[id]; exists || len(terms) >= limit {
			return
		}
		ids[id] = struct{}{}
		terms = append(terms, "present(change_id("+id+"))")
	}
	for i, text := range []string{command, stdout, stderr} {
		for _, id := range consoleFullChangeID.FindAllString(text, limit) {
			add(id)
		}
		if i > 0 {
			for _, pair := range consoleSummaryID.FindAllString(text, limit) {
				add(pair[:8])
			}
		}
	}
	if len(terms) == 0 {
		return nil
	}
	result := r.Run(ctx, RunRequest{
		Dir: req.Dir, UseDirOnly: req.UseDirOnly, Timeout: 2 * time.Second,
		Args: []string{"log", "--ignore-working-copy", "--no-graph", "-r", strings.Join(terms, " | "),
			"-T", `change_id ++ " " ++ change_id.shortest().prefix() ++ "\n"`},
	})
	if result.Err != nil {
		return nil
	}
	matched := make(map[string]string)
	prefixes := make(map[string]string)
	for _, line := range strings.Split(result.Stdout, "\n") {
		parts := strings.Fields(line)
		if len(parts) != 2 || len(parts[0]) != 32 || !strings.HasPrefix(parts[0], parts[1]) {
			continue
		}
		full, prefix := parts[0], parts[1]
		for _, id := range []string{full, full[:8]} {
			if _, requested := ids[id]; !requested || len(prefix) > len(id) {
				continue
			}
			if prev, exists := matched[id]; exists && prev != full {
				delete(prefixes, id)
				continue
			}
			matched[id], prefixes[id] = full, prefix
		}
	}
	return prefixes
}

func shortenConsoleChangeIDs(s string, prefixes map[string]string, includeSummaries bool) string {
	if len(prefixes) == 0 {
		return s
	}
	if includeSummaries {
		s = consoleSummaryID.ReplaceAllStringFunc(s, func(pair string) string {
			if prefix := prefixes[pair[:8]]; prefix != "" {
				return prefix + pair[8:]
			}
			return pair
		})
	}
	return consoleFullChangeID.ReplaceAllStringFunc(s, func(id string) string {
		if prefix := prefixes[id]; prefix != "" {
			return prefix
		}
		return id
	})
}

// Resolve exact commit selectors before a mutation can hide their revisions.
// This lookup is read-only and never changes the arguments passed to JJ.
func (r *ExecRunner) consoleCommitChanges(ctx context.Context, req RunRequest) map[string]string {
	if req.Dir == "" || len(req.Args) == 0 {
		return nil
	}
	stopAtDoubleDash := true
	switch req.Args[0] {
	case "new", "describe", "edit", "abandon", "duplicate", "simplify-parents":
		stopAtDoubleDash = false
	case "restore", "rebase", "split", "squash", "absorb", "resolve", "bookmark", "tag":
	default:
		return nil
	}
	const limit = 16
	var terms []string
	seen := make(map[string]bool)
	for i, arg := range req.Args[1:] {
		if req.Args[i] == "-m" || req.Args[i] == "--message" || strings.HasPrefix(arg, "--message=") {
			continue
		}
		if arg == "--" {
			if stopAtDoubleDash {
				break
			}
			continue
		}
		for _, id := range consoleFullCommitID.FindAllString(arg, limit) {
			if !seen[id] && len(terms) < limit {
				terms = append(terms, "present(commit_id("+id+"))")
				seen[id] = true
			}
		}
	}
	if len(terms) == 0 {
		return nil
	}
	result := r.Run(ctx, RunRequest{
		Dir: req.Dir, UseDirOnly: req.UseDirOnly, Timeout: 2 * time.Second,
		Args: []string{"log", "--ignore-working-copy", "--no-graph", "-r", strings.Join(terms, " | "),
			"-T", `commit_id ++ " " ++ change_id.shortest().prefix() ++ "\n"`},
	})
	if result.Err != nil {
		return nil
	}
	targets := make(map[string]string)
	for _, line := range strings.Split(result.Stdout, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && seen[fields[0]] {
			targets[fields[0]] = fields[1]
		}
	}
	return targets
}

func consoleChangeLabels(command string, targets map[string]string) string {
	if len(targets) == 0 {
		return ""
	}
	var labels []string
	for _, id := range consoleFullCommitID.FindAllString(command, -1) {
		if change := targets[id]; change != "" {
			label := change + " (" + id[:12] + ")"
			if !slices.Contains(labels, label) {
				labels = append(labels, label)
			}
		}
	}
	return strings.Join(labels, ", ")
}

// RedactRemoteURLs removes URLs that may contain credentials or signed parameters.
func RedactRemoteURLs(s string) string {
	return consoleURL.ReplaceAllStringFunc(s, func(raw string) string {
		if !RemoteURLSafeForLog(raw) {
			return "[redacted URL]"
		}
		return raw
	})
}

func truncateCaptured(s string) string {
	s = RedactRemoteURLs(s)
	s = consoleCommitOrOpID.ReplaceAllStringFunc(s, func(id string) string { return id[:12] })
	if len(s) <= maxCapturedBytes {
		return s
	}
	n := maxCapturedBytes
	for n > 0 && s[n]&0xc0 == 0x80 {
		n--
	}
	return s[:n] + "…"
}

// RemoteErrorKind classifies common non-interactive remote sync failures.
type RemoteErrorKind uint8

const (
	RemoteErrorOther RemoteErrorKind = iota
	RemoteErrorTimeout
	RemoteErrorAuth
)

// ClassifyRemoteError inspects a failed remote RunResult for timeout or authentication hints.
func ClassifyRemoteError(res RunResult) RemoteErrorKind {
	if res.Err != nil && (errors.Is(res.Err, context.DeadlineExceeded) || strings.Contains(strings.ToLower(res.Err.Error()), "timed out")) {
		return RemoteErrorTimeout
	}
	combined := strings.ToLower(res.Stderr + "\n" + res.Stdout)
	if res.Err != nil {
		combined += "\n" + strings.ToLower(res.Err.Error())
	}
	authNeedles := []string{
		"permission denied",
		"authentication failed",
		"could not read username",
		"terminal prompts disabled",
		"host key verification failed",
		"publickey",
		"bad credentials",
		"http basic: access denied",
		"unable to access",
	}
	for _, needle := range authNeedles {
		if strings.Contains(combined, needle) {
			return RemoteErrorAuth
		}
	}
	return RemoteErrorOther
}

// FormatRemoteError wraps a remote command failure with user-actionable diagnostics.
func FormatRemoteError(op string, res RunResult) error {
	base := resultError(op, res)
	if base == nil {
		return nil
	}
	switch ClassifyRemoteError(res) {
	case RemoteErrorTimeout:
		return fmt.Errorf("%w\n[remote-timeout] Check network/proxy connectivity or increase Remote Timeout in Settings", base)
	case RemoteErrorAuth:
		return fmt.Errorf("%w\n[remote-auth] Non-interactive auth failed; configure Git Credential Manager, `gh auth setup-git`, or `ssh-agent`", base)
	default:
		return base
	}
}
