package jj

import (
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
	externalToolTimeout  = 2 * time.Hour
	cmdWaitDelay         = 2 * time.Second
	// MaxLogHistory 限制控制台命令日志的最大保留条数。
	MaxLogHistory         = 200
	maxCapturedBytes      = 2048
	defaultMaxStderrBytes = 1 << 20
)

// RunRequest 描述一次 jj CLI 调用。
type RunRequest struct {
	Dir            string
	Args           []string
	Timeout        time.Duration
	Remote         bool
	UseDirOnly     bool
	MaxStdoutBytes int
	MaxStderrBytes int
}

// RunResult 保存一次 jj 调用的输出与退出状态。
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

// CommandLogEntry 为可折叠的 JJ 控制台记录一次已执行命令。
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

// Runner 执行 jj CLI 请求。
type Runner interface {
	Run(ctx context.Context, req RunRequest) RunResult
}

type bytesRunner interface {
	runBytes(ctx context.Context, req RunRequest) (RunResult, []byte)
}

// ExecRunner 执行真实的 jj 进程，且在 Windows 上不弹出可见控制台窗口。
type ExecRunner struct {
	Binary         string
	DefaultTimeout time.Duration
	RemoteTimeout  time.Duration

	mu       sync.RWMutex
	nextID   atomic.Uint64
	logs     []CommandLogEntry
	onLogged func(CommandLogEntry)
}

// limitedBuffer 最多捕获 limit 字节（limit <= 0 时不限制），并丢弃超出字节，
// 确保子进程不会因 EPIPE 异常失败。
type limitedBuffer struct {
	data      []byte
	limit     int
	total     int64
	truncated bool
}

// NewExecRunner 使用默认超时构造一个 ExecRunner。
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

// SetOnCommand 设置在已记录操作完成时调用的回调。
func (r *ExecRunner) SetOnCommand(fn func(CommandLogEntry)) {
	r.mu.Lock()
	r.onLogged = fn
	r.mu.Unlock()
}

// SetConfig 跨 goroutine 安全地更新可执行文件路径与远端超时时间。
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

// Logs 返回已记录命令日志条目的快照副本（最新在后）。
func (r *ExecRunner) Logs() []CommandLogEntry {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]CommandLogEntry, len(r.logs))
	copy(out, r.logs)
	return out
}

// ClearLogs 清空所有已记录的命令条目。
func (r *ExecRunner) ClearLogs() {
	r.mu.Lock()
	r.logs = nil
	r.mu.Unlock()
}

// Run 使用 --no-pager --color=never 和隐藏窗口执行请求的 jj 命令。
func (r *ExecRunner) Run(ctx context.Context, req RunRequest) RunResult {
	res, _ := r.run(ctx, &req, false)
	return res
}

// FormatCommandPreview 将 jj 参数格式化为可读的命令预览字符串。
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

// NonInteractiveGitEnv 禁用 JJ 和 Git 使用的 Git 传输协议的凭据提示。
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

func (r *ExecRunner) runBytes(ctx context.Context, req RunRequest) (RunResult, []byte) {
	return r.run(ctx, &req, true)
}

func (r *ExecRunner) run(ctx context.Context, req *RunRequest, rawStdout bool) (RunResult, []byte) {
	// 1. 解析可执行文件、超时时间与 stderr 缓冲上限。
	binary, timeout, stderrLimit := r.resolveRunConfig(req)
	args := buildCLIArgs(req)

	// 2. 对需记录的操作命令做脱敏预览，并预先查询目标提交的 change ID。
	logged := logOperation(req.Args)
	var command string
	var targets map[string]string
	if logged {
		command = RedactRemoteURLs(strings.ReplaceAll(FormatCommandPreview(req.Args...), "\n", " "))
		targets = r.consoleCommitChanges(ctx, *req)
	}

	// 3. 启动子进程并限制输出缓冲，避免管道堵塞或内存膨胀。
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, binary, args...)
	if req.Dir != "" {
		cmd.Dir = req.Dir
	}
	if req.Remote {
		cmd.Env = NonInteractiveGitEnv(os.Environ())
	}
	stdout := limitedBuffer{limit: req.MaxStdoutBytes}
	stderr := limitedBuffer{limit: stderrLimit}
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	start := time.Now()
	err := startAndWaitProcess(runCtx, cmd)
	dur := time.Since(start)

	// 4. 归一化退出码与超时/取消错误。
	exitCode, err := normalizeExecError(runCtx, timeout, cmd.ProcessState, err)

	// 5. 组装运行结果，并按需写入脱敏后的控制台命令日志。
	var rawOut []byte
	res := RunResult{
		Stderr:          stderr.String(),
		StdoutTotal:     stdout.total,
		StdoutTruncated: stdout.truncated,
		StderrTruncated: stderr.truncated,
		ExitCode:        exitCode,
		Duration:        dur,
		Err:             err,
	}
	if rawStdout {
		rawOut = stdout.data
	} else {
		res.Stdout = stdout.String()
	}

	if logged {
		stdoutText := res.Stdout
		if rawStdout {
			stdoutText = string(rawOut)
		}
		r.recordCommandLog(runCtx, req, command, targets, start, dur, exitCode, stdoutText, res.Stderr, err)
	}
	return res, rawOut
}

func (r *ExecRunner) resolveRunConfig(req *RunRequest) (binary string, timeout time.Duration, stderrLimit int) {
	r.mu.RLock()
	binary = r.Binary
	defaultTimeout := r.DefaultTimeout
	remoteTimeout := r.RemoteTimeout
	r.mu.RUnlock()

	if strings.TrimSpace(binary) == "" {
		binary = "jj"
	}

	timeout = req.Timeout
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

	stderrLimit = defaultMaxStderrBytes
	if req.MaxStderrBytes > 0 {
		stderrLimit = req.MaxStderrBytes
	} else if req.MaxStderrBytes < 0 {
		stderrLimit = 0
	}
	return binary, timeout, stderrLimit
}

func (r *ExecRunner) recordCommandLog(
	ctx context.Context,
	req *RunRequest,
	command string,
	targets map[string]string,
	start time.Time,
	dur time.Duration,
	exitCode int,
	stdoutText string,
	stderrText string,
	err error,
) {
	logOut, logErr := RedactRemoteURLs(stdoutText), RedactRemoteURLs(stderrText)
	prefixes := r.consoleChangePrefixes(ctx, *req, command, logOut, logErr)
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
	if len(r.logs) > MaxLogHistory {
		copy(r.logs, r.logs[len(r.logs)-MaxLogHistory:])
		clear(r.logs[MaxLogHistory:])
		r.logs = r.logs[:MaxLogHistory]
	}
	cb := r.onLogged
	r.mu.Unlock()

	if cb != nil {
		cb(entry)
	}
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

func buildCLIArgs(req *RunRequest) []string {
	args := make([]string, 0, len(req.Args)+4)
	args = append(args, "--no-pager", "--color=never")
	if !req.UseDirOnly && strings.TrimSpace(req.Dir) != "" {
		args = append(args, "-R", req.Dir)
	}
	args = append(args, req.Args...)
	return args
}

func normalizeExecError(runCtx context.Context, timeout time.Duration, state *os.ProcessState, err error) (int, error) {
	if err == nil {
		return 0, nil
	}
	// 子进程已正常退出（exit 0）但后代进程继承了 stdout/stderr 句柄时，
	// Go 的 WaitDelay 到期会返回 exec.ErrWaitDelay；未超时且未取消时应视为成功。
	if runCtx.Err() == nil && errors.Is(err, exec.ErrWaitDelay) && state != nil && state.Exited() && state.ExitCode() == 0 {
		return 0, nil
	}
	exitCode := -1
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		exitCode = exitErr.ExitCode()
	} else if state != nil && state.Exited() {
		exitCode = state.ExitCode()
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
	return exitCode, err
}
