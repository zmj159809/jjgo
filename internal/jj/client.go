package jj

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ErrStaleWorkingCopy 标识可通过 workspace update-stale 修复的 Jujutsu 工作副本过期错误。
var ErrStaleWorkingCopy = errors.New("stale working copy")

type wrappedMessageError struct {
	message string
	cause   error
}

func (e wrappedMessageError) Error() string { return e.message }

func (e wrappedMessageError) Unwrap() error { return e.cause }

type staleWorkingCopyError struct {
	message string
	cause   error
}

func (e staleWorkingCopyError) Error() string { return e.message }

func (e staleWorkingCopyError) Unwrap() []error {
	if e.cause == nil {
		return []error{ErrStaleWorkingCopy}
	}
	return []error{ErrStaleWorkingCopy, e.cause}
}

// Client 封装单个仓库根目录下的 jj 0.47+ CLI 操作。
type Client struct {
	RepoPath string
	Runner   Runner
}

// IdentityReport 反映当前工作区生效的 JJ 身份配置（含用户、仓库、工作区及环境变量覆盖）。
type IdentityReport struct{ Name, Email string }

func (r IdentityReport) Healthy() bool { return r.Name != "" && r.Email != "" }

// NewClient 构造一个绑定到 repoPath 的 Client。
func NewClient(repoPath string, runner Runner) *Client {
	return &Client{
		RepoPath: filepath.Clean(repoPath),
		Runner:   runner,
	}
}

// DetectRepo 检查 dir 及其祖先目录，以区分 JJ 仓库、普通 Git 仓库或非仓库目录。
func DetectRepo(ctx context.Context, runner Runner, dir string) (RepoKind, string, error) {
	clean := filepath.Clean(dir)
	if abs, err := filepath.Abs(clean); err == nil {
		clean = abs
	}
	info, err := os.Stat(clean)
	if err != nil {
		return RepoKindNone, "", err
	}
	if !info.IsDir() {
		clean = filepath.Dir(clean)
	}

	// 向上遍历查找最近的 .jj 或 .git 边界，避免内层普通 Git 仓库被外层 Jujutsu 仓库遮蔽。
	cur := clean
	for {
		if jjInfo, err := os.Stat(filepath.Join(cur, ".jj")); err == nil && jjInfo.IsDir() {
			if runner != nil {
				res := runner.Run(ctx, RunRequest{
					Dir:        cur,
					UseDirOnly: true,
					Args:       []string{"root", "--ignore-working-copy"},
				})
				if res.Err == nil {
					root := filepath.Clean(strings.TrimSpace(res.Stdout))
					if root != "" && sameDirectory(cur, root) {
						return RepoKindJJ, root, nil
					}
				}
			}
			return RepoKindJJ, cur, nil
		}
		if _, err := os.Stat(filepath.Join(cur, ".git")); err == nil {
			return RepoKindGit, cur, nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return RepoKindNone, "", nil
}

// GitInitColocate 在现有 Git 仓库中使用 --colocate 初始化 Jujutsu。
func GitInitColocate(ctx context.Context, runner Runner, dir string) error {
	clean := filepath.Clean(dir)
	res := runner.Run(ctx, RunRequest{
		Dir:        clean,
		UseDirOnly: true,
		Args:       []string{"git", "init", "--colocate"},
	})
	return resultError("jj git init --colocate", res)
}

// ResolveOpHeadsDir 定位仓库的 op_heads 目录（对于次级工作区会跟随 .jj/repo 指针文件）。
func ResolveOpHeadsDir(repoPath string) (string, error) {
	jjDir := filepath.Join(filepath.Clean(repoPath), ".jj")
	repoRef := filepath.Join(jjDir, "repo")
	info, err := os.Stat(repoRef)
	if err != nil {
		return "", fmt.Errorf("stat .jj/repo: %w", err)
	}
	repoDir := repoRef
	if !info.IsDir() {
		raw, err := os.ReadFile(repoRef)
		if err != nil {
			return "", fmt.Errorf("read .jj/repo pointer: %w", err)
		}
		target := strings.TrimSpace(string(raw))
		if target == "" {
			return "", errors.New(".jj/repo pointer is empty")
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(jjDir, target)
		}
		repoDir = filepath.Clean(target)
	}
	opHeads := filepath.Join(repoDir, "op_heads")
	headsSub := filepath.Join(opHeads, "heads")
	if subInfo, err := os.Stat(headsSub); err == nil && subInfo.IsDir() {
		return headsSub, nil
	}
	if _, err := os.Stat(opHeads); err != nil {
		return "", fmt.Errorf("stat op_heads %q: %w", opHeads, err)
	}
	return opHeads, nil
}

// CurrentOpID 获取最新操作 ID。当 snapshot 为 true 时会对工作副本执行一次快照。
func (c *Client) CurrentOpID(ctx context.Context, snapshot bool) (string, error) {
	args := []string{"op", "log", "--no-graph", "-n", "1", "-T", `id ++ "\n"`}
	if !snapshot {
		args = append(args, "--ignore-working-copy")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: args,
	})
	if err := resultError("jj op log", res); err != nil {
		return "", err
	}
	for _, line := range strings.Split(res.Stdout, "\n") {
		id := strings.TrimSpace(line)
		if id != "" {
			return id, nil
		}
	}
	return "", errors.New("jj op log returned empty operation id")
}

// GitRoot 通过 `jj git root` 解析底层 Git 仓库目录。
func (c *Client) GitRoot(ctx context.Context) (string, error) {
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{"git", "root", "--ignore-working-copy"},
	})
	if err := resultError("jj git root", res); err != nil {
		return "", err
	}
	root := strings.TrimSpace(res.Stdout)
	if root == "" {
		return "", errors.New("jj git root returned empty path")
	}
	if !filepath.IsAbs(root) {
		root = filepath.Join(c.RepoPath, root)
	}
	return filepath.Clean(root), nil
}

// Doctor 读取当前工作区生效的 JJ 身份配置（仅采集 user.name 与 user.email）。
func (c *Client) Doctor(ctx context.Context) (IdentityReport, error) {
	// 仅输出身份字段，避免收集无关配置或敏感信息。
	const template = `if(name == "user.name" || name == "user.email", json(self) ++ "\n")`
	res := c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: []string{"config", "list", "--include-defaults", "--ignore-working-copy", "-T", template, "user"}})
	if err := resultError("jj config list", res); err != nil {
		return IdentityReport{}, err
	}
	entries, err := parseJSONLines[struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}](res.Stdout, "identity config")
	if err != nil {
		return IdentityReport{}, err
	}
	var r IdentityReport
	for _, e := range entries {
		switch e.Name {
		case "user.name":
			r.Name = strings.TrimSpace(e.Value)
		case "user.email":
			r.Email = strings.TrimSpace(e.Value)
		}
	}
	return r, nil
}

func resultError(op string, res RunResult) error {
	if res.Err == nil {
		return nil
	}
	msg := strings.TrimSpace(res.Stderr)
	if msg == "" {
		msg = strings.TrimSpace(res.Stdout)
	}
	if msg != "" {
		redacted := RedactRemoteURLs(msg)
		label := resultErrorLabel(op, res, redacted)
		full := fmt.Sprintf("%s: %s", label, redacted)
		if strings.Contains(strings.ToLower(msg), "working copy is stale") {
			return staleWorkingCopyError{message: full, cause: res.Err}
		}
		return wrappedMessageError{message: full, cause: res.Err}
	}
	return fmt.Errorf("%s: %w", op, res.Err)
}

func resultErrorLabel(op string, res RunResult, redactedMsg string) string {
	if !errors.Is(res.Err, context.DeadlineExceeded) &&
		!errors.Is(res.Err, context.Canceled) &&
		res.ExitCode != 0 && res.ExitCode != -1 {
		return fmt.Sprintf("%s (exit %d)", op, res.ExitCode)
	}
	if detail := strings.TrimSpace(RedactRemoteURLs(res.Err.Error())); detail != "" && detail != redactedMsg {
		return fmt.Sprintf("%s (%s)", op, detail)
	}
	return op
}

func parseJSONLines[T any](out, label string) ([]T, error) {
	var items []T
	scanner := bufio.NewScanner(strings.NewReader(out))
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var item T
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			return nil, fmt.Errorf("parse jj %s JSONL line: %w", label, err)
		}
		items = append(items, item)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan jj %s output: %w", label, err)
	}
	return items, nil
}

func normalizeRepoPath(p string) string {
	p = strings.TrimSpace(p)
	p = strings.ReplaceAll(p, `\`, `/`)
	p = strings.TrimPrefix(p, "./")
	return p
}

func normalizeRepoPaths(paths []string) []string {
	var out []string
	for _, p := range paths {
		if norm := normalizeRepoPath(p); norm != "" {
			out = append(out, norm)
		}
	}
	return out
}

// filesetPath 将仓库相对路径转义为字面量 JJ root-file fileset 表达式，
// 确保文件名中的 fileset 运算符（~、&、|、() 等）绝不会被求值。
func filesetPath(path string) string {
	return "root-file:" + quoteJJString(path)
}

func normalizeFilesetPaths(paths []string) []string {
	clean := normalizeRepoPaths(paths)
	if len(clean) == 0 {
		return nil
	}
	out := make([]string, len(clean))
	for i, p := range clean {
		out[i] = filesetPath(p)
	}
	return out
}

func quoteJJString(value string) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(value)
	return strings.TrimSuffix(b.String(), "\n")
}

func exactPattern(value string) string {
	return "exact:" + quoteJJString(strings.TrimSpace(value))
}

func literalRefName(name string) string {
	if strings.ContainsAny(name, "@:*?[]{}\"'\\()|&~ \t\r\n%!=<>") {
		return quoteJJString(name)
	}
	return name
}

func combineCommandOutput(res RunResult) string {
	out := strings.TrimSpace(RedactRemoteURLs(res.Stdout))
	errOut := strings.TrimSpace(RedactRemoteURLs(res.Stderr))
	switch {
	case out != "" && errOut != "":
		return out + "\n" + errOut
	case errOut != "":
		return errOut
	default:
		return out
	}
}

func sameDirectory(a, b string) bool {
	infoA, errA := os.Stat(a)
	if errA != nil {
		return false
	}
	infoB, errB := os.Stat(b)
	if errB != nil {
		return false
	}
	return os.SameFile(infoA, infoB)
}
