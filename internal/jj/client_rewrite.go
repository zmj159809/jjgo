package jj

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// NodeAction 作用于已确认的工作副本提交，绝不作用于移动中的 @。
type NodeAction uint8

const RebaseHere NodeAction = iota

var fullNodeID = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

// Describe 更新 commitID 的描述信息。
func (c *Client) Describe(ctx context.Context, commitID, message string) error {
	commitID = strings.TrimSpace(commitID)
	if commitID == "" {
		return errors.New("commitID is required")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{"describe", "-m", message, "--", commitID},
	})
	return resultError("jj describe", res)
}

// Commit 提交当前工作副本并创建新变更。若指定了 paths，则仅提交这些文件，
// 其余变更保留在新的工作副本中。
func (c *Client) Commit(ctx context.Context, message string, paths ...string) error {
	res := c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: CommitArgs(message, paths...)})
	return resultError("jj commit", res)
}

// CommitArgs 返回 Commit 对应的 CLI 参数列表。
func CommitArgs(message string, paths ...string) []string {
	args := []string{"commit", "-m", message}
	if clean := normalizeFilesetPaths(paths); len(clean) > 0 {
		args = append(args, "--")
		args = append(args, clean...)
	}
	return args
}

// New 在 parentCommitIDs（为空时为 @）之上创建一个新的空变更。
func (c *Client) New(ctx context.Context, parentCommitIDs ...string) error {
	args := []string{"new"}
	var parents []string
	for _, id := range parentCommitIDs {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			parents = append(parents, trimmed)
		}
	}
	if len(parents) > 0 {
		args = append(args, "--")
		args = append(args, parents...)
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: args,
	})
	return resultError("jj new", res)
}

// Edit 将工作副本切换到 commitID。
func (c *Client) Edit(ctx context.Context, commitID string) error {
	commitID = strings.TrimSpace(commitID)
	if commitID == "" {
		return errors.New("commitID is required")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{"edit", "--", commitID},
	})
	return resultError("jj edit", res)
}

// Restore 丢弃 commitID 中的变更（若指定 paths 则仅恢复这些路径，否则恢复全部）。
func (c *Client) Restore(ctx context.Context, commitID string, paths ...string) error {
	if strings.TrimSpace(commitID) == "" {
		return errors.New("commitID is required")
	}
	if len(paths) > 0 && len(normalizeRepoPaths(paths)) == 0 {
		return errors.New("at least one valid file path is required when paths are specified")
	}
	args := RestoreArgs(commitID, paths...)
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: args,
	})
	return resultError("jj restore", res)
}

// RestoreArgs 返回 Restore 对应的 CLI 参数列表，供对话框展示精确命令预览。
func RestoreArgs(commitID string, paths ...string) []string {
	args := []string{"restore", "--changes-in", strings.TrimSpace(commitID)}
	if clean := normalizeFilesetPaths(paths); len(clean) > 0 {
		args = append(args, "--")
		args = append(args, clean...)
	}
	return args
}

// Abandon 放弃 commitID。
func (c *Client) Abandon(ctx context.Context, commitID string) error {
	if strings.TrimSpace(commitID) == "" {
		return errors.New("commitID is required")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: AbandonArgs(commitID),
	})
	return resultError("jj abandon", res)
}

// AbandonArgs 返回 Abandon 对应的 CLI 参数列表，供对话框展示精确命令预览。
func AbandonArgs(commitID string) []string {
	return []string{"abandon", "--", strings.TrimSpace(commitID)}
}

// Squash 将修订中的变更合入其父提交或其他修订。
func (c *Client) Squash(ctx context.Context, opts SquashOptions) error {
	if strings.TrimSpace(opts.FromCommitID) == "" {
		return errors.New("FromCommitID is required")
	}
	if len(opts.Paths) > 0 && len(normalizeRepoPaths(opts.Paths)) == 0 {
		return errors.New("at least one valid file path is required when paths are specified")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: SquashArgs(opts),
	})
	return resultError("jj squash", res)
}

// SquashArgs 返回 jj squash 对应的 CLI 参数列表。
func SquashArgs(opts SquashOptions) []string {
	args := []string{"squash"}
	if strings.TrimSpace(opts.IntoCommitID) == "" {
		if from := strings.TrimSpace(opts.FromCommitID); from != "" {
			args = append(args, "-r", from)
		}
	} else {
		if from := strings.TrimSpace(opts.FromCommitID); from != "" {
			args = append(args, "--from", from)
		}
		args = append(args, "--into", strings.TrimSpace(opts.IntoCommitID))
	}
	if opts.UseDestMessage {
		args = append(args, "-u")
	} else {
		args = append(args, "-m", opts.Message)
	}
	if opts.KeepEmptied {
		args = append(args, "-k")
	}
	cleanPaths := normalizeFilesetPaths(opts.Paths)
	if len(cleanPaths) > 0 {
		args = append(args, "--")
		args = append(args, cleanPaths...)
	}
	return args
}

// Split 通过将选中路径移入新修订，非交互式地拆分 commitID。
func (c *Client) Split(ctx context.Context, opts SplitOptions) error {
	if strings.TrimSpace(opts.CommitID) == "" {
		return errors.New("CommitID is required")
	}
	if len(normalizeRepoPaths(opts.Paths)) == 0 {
		return errors.New("at least one file path is required for non-interactive split")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: SplitArgs(opts),
	})
	return resultError("jj split", res)
}

// SplitArgs 返回非交互式按文件拆分 jj split 对应的 CLI 参数列表。
func SplitArgs(opts SplitOptions) []string {
	args := []string{"split"}
	if cid := strings.TrimSpace(opts.CommitID); cid != "" {
		args = append(args, "-r", cid)
	}
	args = append(args, "-m", opts.Message)
	if opts.Parallel {
		args = append(args, "-p")
	}
	if onto := strings.TrimSpace(opts.Onto); onto != "" {
		args = append(args, "-o", onto)
	}
	if after := strings.TrimSpace(opts.InsertAfter); after != "" {
		args = append(args, "-A", after)
	}
	if before := strings.TrimSpace(opts.InsertBefore); before != "" {
		args = append(args, "-B", before)
	}
	cleanPaths := normalizeFilesetPaths(opts.Paths)
	if len(cleanPaths) > 0 {
		args = append(args, "--")
		args = append(args, cleanPaths...)
	}
	return args
}

// Rebase 将修订变基到新的父提交上。
func (c *Client) Rebase(ctx context.Context, opts RebaseOptions) error {
	if strings.TrimSpace(opts.TargetCommitID) == "" {
		return errors.New("TargetCommitID is required")
	}
	if strings.TrimSpace(opts.DestRev) == "" {
		return errors.New("DestRev is required")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: RebaseArgs(opts),
	})
	return resultError("jj rebase", res)
}

// RebaseArgs 返回 jj rebase 对应的 CLI 参数列表。
func RebaseArgs(opts RebaseOptions) []string {
	args := []string{"rebase"}
	modeFlag := "-r"
	switch opts.Mode {
	case "source":
		modeFlag = "-s"
	case "branch":
		modeFlag = "-b"
	}
	if target := strings.TrimSpace(opts.TargetCommitID); target != "" {
		args = append(args, modeFlag, target)
	}
	destFlag := "-o"
	switch opts.DestMode {
	case "after":
		destFlag = "-A"
	case "before":
		destFlag = "-B"
	}
	if dest := strings.TrimSpace(opts.DestRev); dest != "" {
		args = append(args, destFlag, dest)
	}
	if opts.SkipEmptied {
		args = append(args, "--skip-emptied")
	}
	if opts.SimplifyParents {
		args = append(args, "--simplify-parents")
	}
	return args
}

// Duplicate 创建一个与 commitID 内容相同的新变更。
func (c *Client) Duplicate(ctx context.Context, commitID, destMode, destRev string) error {
	if strings.TrimSpace(commitID) == "" {
		return errors.New("commitID is required")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: DuplicateArgs(commitID, destMode, destRev),
	})
	return resultError("jj duplicate", res)
}

// DuplicateArgs 返回 jj duplicate 对应的 CLI 参数列表。
func DuplicateArgs(commitID, destMode, destRev string) []string {
	args := []string{"duplicate"}
	if dest := strings.TrimSpace(destRev); dest != "" {
		switch destMode {
		case "after":
			args = append(args, "-A", dest)
		case "before":
			args = append(args, "-B", dest)
		default:
			args = append(args, "-o", dest)
		}
	}
	if cid := strings.TrimSpace(commitID); cid != "" {
		args = append(args, "--", cid)
	}
	return args
}

// Absorb 将 fromCommitID 中的变更吸收到可变的祖先修订中。
func (c *Client) Absorb(ctx context.Context, fromCommitID string, paths ...string) error {
	if strings.TrimSpace(fromCommitID) == "" {
		return errors.New("fromCommitID is required")
	}
	if len(paths) > 0 && len(normalizeRepoPaths(paths)) == 0 {
		return errors.New("at least one valid file path is required when paths are specified")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: AbsorbArgs(fromCommitID, paths...),
	})
	return resultError("jj absorb", res)
}

// AbsorbArgs 返回 jj absorb 对应的 CLI 参数列表。
func AbsorbArgs(fromCommitID string, paths ...string) []string {
	args := []string{"absorb"}
	if from := strings.TrimSpace(fromCommitID); from != "" {
		args = append(args, "--from", from)
	}
	cleanPaths := normalizeFilesetPaths(paths)
	if len(cleanPaths) > 0 {
		args = append(args, "--")
		args = append(args, cleanPaths...)
	}
	return args
}

// SimplifyParents 移除 commitID 上冗余的父提交边。
func (c *Client) SimplifyParents(ctx context.Context, commitID string) error {
	if !validHexID(strings.TrimSpace(commitID), 40) && !validHexID(strings.TrimSpace(commitID), 64) {
		return errors.New("a full commit ID is required")
	}
	res := c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: []string{"simplify-parents", "-r", strings.TrimSpace(commitID)}})
	return resultError("jj simplify-parents", res)
}

// Merge 创建一个以 targetRev 和 sourceRev 为父提交的多父变更。
func (c *Client) Merge(ctx context.Context, targetRev, sourceRev, description string) error {
	targetRev = strings.TrimSpace(targetRev)
	sourceRev = strings.TrimSpace(sourceRev)
	if targetRev == "" || sourceRev == "" {
		return errors.New("both targetRev and sourceRev are required")
	}
	return c.MergeParents(ctx, []string{targetRev, sourceRev}, description)
}

// MergeArgs 返回创建多父合并变更（jj new <target> <source>）的 CLI 参数列表。
func MergeArgs(targetRev, sourceRev string) []string {
	return MergeParentsArgs([]string{targetRev, sourceRev}, "")
}

// MergeParents 创建一个以 parents 为父提交列表的 N 父变更。
func (c *Client) MergeParents(ctx context.Context, parents []string, description string) error {
	cleaned := make([]string, 0, len(parents))
	for _, p := range parents {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	if len(cleaned) < 2 {
		return errors.New("at least two parents are required")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: MergeParentsArgs(cleaned, description),
	})
	return resultError("jj new (merge)", res)
}

// MergeParentsArgs 返回创建 N 父合并变更（jj new [-m <desc>] -- <p1> <p2> ...）的 CLI 参数列表。
func MergeParentsArgs(parents []string, description string) []string {
	args := []string{"new"}
	if desc := strings.TrimSpace(description); desc != "" {
		args = append(args, "-m", desc)
	}
	var clean []string
	for _, p := range parents {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			clean = append(clean, trimmed)
		}
	}
	if len(clean) > 0 {
		args = append(args, "--")
		args = append(args, clean...)
	}
	return args
}

// Fix 在 commitID 及其可变后代上运行已配置的格式化器。
func (c *Client) Fix(ctx context.Context, commitID string) error {
	args, err := FixArgs(commitID)
	if err != nil {
		return err
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: args,
	})
	return resultError("jj fix", res)
}

// FixArgs 返回 `jj fix -s <commitID>` 的 CLI 参数，用于格式化 commitID 及其可变后代。
func FixArgs(commitID string) ([]string, error) {
	id := strings.TrimSpace(commitID)
	if id == "" {
		return nil, errors.New("commitID is required")
	}
	return []string{"fix", "-s", id}, nil
}

// Revert 在 onto（默认为 "@"）之上以新变更的形式应用 commitID 的逆向变更。
func (c *Client) Revert(ctx context.Context, commitID, onto string) error {
	args, err := RevertArgs(commitID, onto)
	if err != nil {
		return err
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: args,
	})
	return resultError("jj revert", res)
}

// RevertArgs 返回 `jj revert -r <commitID> -o <onto>` 的 CLI 参数。
func RevertArgs(commitID, onto string) ([]string, error) {
	id := strings.TrimSpace(commitID)
	if id == "" {
		return nil, errors.New("commitID is required")
	}
	dest := strings.TrimSpace(onto)
	if dest == "" {
		dest = "@"
	}
	return []string{"revert", "-r", id, "-o", dest}, nil
}

// Parallelize 移动给定提交，使它们共享同一个父提交。
func (c *Client) Parallelize(ctx context.Context, commitIDs []string) error {
	args, err := ParallelizeArgs(commitIDs)
	if err != nil {
		return err
	}
	return resultError("jj parallelize", c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: args}))
}

// ParallelizeArgs 返回将 commitIDs 变为同级兄弟节点（共同祖先的子节点）的 CLI 参数。
func ParallelizeArgs(commitIDs []string) ([]string, error) {
	ids := make([]string, 0, len(commitIDs))
	seen := make(map[string]struct{}, len(commitIDs))
	for _, raw := range commitIDs {
		id := strings.TrimSpace(raw)
		if !fullNodeID.MatchString(id) {
			return nil, errors.New("each commit id must be a full 40 or 64 character hex id")
		}
		if _, dup := seen[id]; dup {
			return nil, errors.New("commit ids must be distinct")
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) < 2 {
		return nil, errors.New("at least two commit ids are required")
	}
	// 单个 revset 将守卫直接纳入变更操作本身：过期、隐藏或分叉的集合会因数量不匹配而失败，
	// 不会误改其他修订。
	terms := make([]string, len(ids))
	for i, id := range ids {
		terms[i] = "commit_id(" + id + ")"
	}
	revset := "exactly((" + strings.Join(terms, " | ") + ") & visible(), " + strconv.Itoa(len(ids)) + ")"
	return []string{"parallelize", revset}, nil
}

// ApplyNodeAction 对已确认的工作副本提交执行受 revset 守卫保护的节点操作。
func (c *Client) ApplyNodeAction(ctx context.Context, action NodeAction, expectedWC, target string) error {
	args, err := action.Args(expectedWC, target)
	if err != nil {
		return err
	}
	return resultError("jj "+args[0], c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: args}))
}

// Args 返回节点操作对应的受守卫保护的 CLI 参数。
func (action NodeAction) Args(expectedWC, target string) ([]string, error) {
	if !fullNodeID.MatchString(expectedWC) || !fullNodeID.MatchString(target) || expectedWC == target {
		return nil, errors.New("two distinct full commit IDs are required")
	}
	// JJ 在求值这些 revset 前会对磁盘上未提交的编辑进行快照。将守卫直接写入变更操作本身，
	// 而非仅依赖先前的 CLI 预检。
	wc := "exactly(@ & commit_id(" + expectedWC + ") & mutable(), 1)"
	selected := "exactly(commit_id(" + target + ") & visible(), 1)"
	switch action {
	case RebaseHere:
		return []string{"rebase", "-r", wc, "--onto", selected}, nil
	default:
		return nil, errors.New("unknown revision action")
	}
}
