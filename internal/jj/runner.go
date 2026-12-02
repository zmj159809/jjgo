package jj

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultCmdTimeout    = 30 * time.Second
	defaultRemoteTimeout = 120 * time.Second
	maxLogHistory        = 200
	maxCapturedBytes     = 16 * 1024
)

// RunRequest describes one jj CLI invocation.
type RunRequest struct {
	Dir        string
	Args       []string
	Timeout    time.Duration
	Remote     bool
	UseDirOnly bool
}

// RunResult holds the output and exit status of a jj invocation.
type RunResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
	Duration time.Duration
	Err      error
}

// CommandLogEntry records an executed command for the collapsible JJ console.
type CommandLogEntry struct {
	ID        uint64
	Timestamp time.Time
	Command   string
	Dir       string
	Duration  time.Duration
	ExitCode  int
	Stdout    string
	Stderr    string
	Err       string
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

// SetOnCommand sets a callback invoked whenever a command finishes.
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

	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, binary, args...)
	configureHideWindow(cmd)
	if req.Dir != "" {
		cmd.Dir = req.Dir
	}
	if req.Remote {
		cmd.Env = nonInteractiveEnv(os.Environ())
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	start := time.Now()
	err := cmd.Run()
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
			err = fmt.Errorf("command timed out after %s: %w", timeout, err)
		}
	}

	res := RunResult{
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
		ExitCode: exitCode,
		Duration: dur,
		Err:      err,
	}

	entry := CommandLogEntry{
		ID:        r.nextID.Add(1),
		Timestamp: start,
		Command:   FormatCommandPreview(args...),
		Dir:       req.Dir,
		Duration:  dur,
		ExitCode:  exitCode,
		Stdout:    truncateCaptured(res.Stdout),
		Stderr:    truncateCaptured(res.Stderr),
	}
	if err != nil {
		entry.Err = err.Error()
	}

	if len(req.Args) >= 3 && req.Args[0] == "git" && req.Args[1] == "remote" && req.Args[2] == "list" {
		// Existing remotes may contain credentials. Consumers still need the full
		// result, but neither retained history nor onLogged may see this output.
		entry.Stdout, entry.Stderr, entry.Err = "", "", ""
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

func nonInteractiveEnv(base []string) []string {
	env := make([]string, 0, len(base)+2)
	hasPrompt := false
	hasSSH := false
	for _, kv := range base {
		switch {
		case strings.HasPrefix(strings.ToUpper(kv), "GIT_TERMINAL_PROMPT="):
			hasPrompt = true
			env = append(env, "GIT_TERMINAL_PROMPT=0")
		case strings.HasPrefix(strings.ToUpper(kv), "GIT_SSH_COMMAND="):
			hasSSH = true
			env = append(env, kv)
		default:
			env = append(env, kv)
		}
	}
	if !hasPrompt {
		env = append(env, "GIT_TERMINAL_PROMPT=0")
	}
	if !hasSSH {
		env = append(env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
	}
	return env
}

func truncateCaptured(s string) string {
	if len(s) <= maxCapturedBytes {
		return s
	}
	return s[:maxCapturedBytes] + "\n... [truncated]"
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
