package jj

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// RemoteErrorKind 对常见的非交互式远端同步失败进行分类。
type RemoteErrorKind uint8

const (
	RemoteErrorOther RemoteErrorKind = iota
	RemoteErrorTimeout
	RemoteErrorAuth
)

var (
	consoleCommitOrOpID = regexp.MustCompile(`\b(?:[0-9a-f]{128}|[0-9a-f]{64}|[0-9a-f]{40})\b`)
	consoleFullCommitID = regexp.MustCompile(`\b(?:[0-9a-f]{64}|[0-9a-f]{40})\b`)
	consoleFullChangeID = regexp.MustCompile(`\b[k-z]{32}\b`)
	// JJ 的默认提交摘要会输出 8 字符 change ID 后接 commit ID。
	consoleSummaryID = regexp.MustCompile(`\b[k-z]{8}[ \t]+[0-9a-f]{8,64}\b`)
	consoleURL       = regexp.MustCompile(`(?i)[a-z][a-z0-9+.-]*://[^\s"<>]+`)
)

// RemoteURLSafeForLog 报告远端目标 URL 是否允许展示或写入日志。
// 签名查询参数可能以任意参数名携带密钥，因此拒绝所有包含查询或片段的 URL；
// SSH 用户名与 scp 风格路径仍受支持。
func RemoteURLSafeForLog(raw string) bool {
	s := strings.TrimSpace(raw)
	if strings.ContainsAny(s, "?#\r\n\x00") {
		return false
	}
	if !strings.Contains(s, "://") {
		return !strings.HasPrefix(strings.ToLower(s), "http:") && !strings.HasPrefix(strings.ToLower(s), "https:") && !strings.Contains(s, "::") && !strings.HasPrefix(s, "//")
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme == "" {
		return false
	}
	if u.User == nil {
		return true
	}
	_, password := u.User.Password()
	return strings.EqualFold(u.Scheme, "ssh") && !password
}

// RedactRemoteURLs 移除可能包含凭据或签名参数的 URL。
func RedactRemoteURLs(s string) string {
	return consoleURL.ReplaceAllStringFunc(s, func(raw string) string {
		if !RemoteURLSafeForLog(raw) {
			return "[redacted URL]"
		}
		return raw
	})
}

// ClassifyRemoteError 检查失败的远端 RunResult 中是否包含超时或认证提示。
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

// FormatRemoteError 为远端命令失败包装用户可操作的诊断信息。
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

// consoleChangePrefixes 请求 JJ 在仓库内解析 ID，而非仅依赖当前可见日志或控制台条目。
// 无法解析的 ID 保留原文。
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

// consoleCommitChanges 在变更操作可能隐藏相关修订之前，先解析精确提交选择器。
// 该查询为只读操作，不会修改传给 JJ 的参数。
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

// logOperation 决定是否将本次命令写入控制台；未知命令不予记录，避免新增的刷新查询淹没控制台。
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
		case "file":
			return args[1] == "chmod"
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
