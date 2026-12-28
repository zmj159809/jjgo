package jj

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const bookmarkJSONLTemplate = `"{\"name\":" ++ json(name) ++ ` +
	`",\"remote\":" ++ if(remote, json(remote), "\"\"") ++ ` +
	`",\"present\":" ++ json(present) ++ ` +
	`",\"conflict\":" ++ json(conflict) ++ ` +
	`",\"tracked\":" ++ json(tracked) ++ ` +
	`",\"synced\":" ++ json(synced) ++ ` +
	`",\"target_commit_id\":" ++ if(present && !conflict, json(normal_target.commit_id()), "\"\"") ++ ` +
	`",\"target_change_id\":" ++ if(present && !conflict, json(normal_target.change_id()), "\"\"") ++ ` +
	`",\"target_description\":" ++ if(present && !conflict, json(normal_target.description()), "\"\"") ++ "}\n"`

const tagJSONLTemplate = `"{\"name\":" ++ json(name) ++ ` +
	`",\"remote\":" ++ if(remote, json(remote), "\"\"") ++ ` +
	`",\"present\":" ++ json(present) ++ ` +
	`",\"conflict\":" ++ json(conflict) ++ ` +
	`",\"tracked\":" ++ json(tracked) ++ ` +
	`",\"synced\":" ++ json(synced) ++ ` +
	`",\"target_commit_id\":" ++ if(present && !conflict, json(normal_target.commit_id()), "\"\"") ++ ` +
	`",\"target_change_id\":" ++ if(present && !conflict, json(normal_target.change_id()), "\"\"") ++ "}\n"`

const opLogJSONLTemplate = `"{\"id\":" ++ json(id) ++ ` +
	`",\"id_short\":" ++ json(id.short(12)) ++ ` +
	`",\"current\":" ++ json(current_operation) ++ ` +
	`",\"root\":" ++ json(root) ++ ` +
	`",\"snapshot\":" ++ json(snapshot) ++ ` +
	`",\"description\":" ++ json(description) ++ ` +
	`",\"user\":" ++ json(user) ++ ` +
	`",\"time\":" ++ json(time.start().format("%Y-%m-%d %H:%M:%S %z")) ++ ` +
	`",\"duration\":" ++ json(time.duration()) ++ ` +
	`",\"workspace_name\":" ++ json(workspace_name) ++ "}\n"`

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

// Bookmarks 在 opID 快照上原子列出本地和远端书签。
func (c *Client) Bookmarks(ctx context.Context, opID string) ([]Bookmark, error) {
	if strings.TrimSpace(opID) == "" {
		return nil, errors.New("opID is required for atomic Bookmarks read")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{"bookmark", "list", "-a", "--at-op=" + opID, "-T", bookmarkJSONLTemplate},
	})
	if err := resultError("jj bookmark list", res); err != nil {
		return nil, err
	}
	return parseJSONLines[Bookmark](res.Stdout, "bookmark")
}

// Tags 在 opID 快照上原子列出本地和远端标签。
func (c *Client) Tags(ctx context.Context, opID string) ([]Tag, error) {
	if strings.TrimSpace(opID) == "" {
		return nil, errors.New("opID is required for atomic Tags read")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{"tag", "list", "-a", "--at-op=" + opID, "-T", tagJSONLTemplate},
	})
	if err := resultError("jj tag list", res); err != nil {
		return nil, err
	}
	return parseJSONLines[Tag](res.Stdout, "tag")
}

// Remotes 在 opID 快照上原子列出已配置的 Git 远端。
func (c *Client) Remotes(ctx context.Context, opID string) ([]Remote, error) {
	if strings.TrimSpace(opID) == "" {
		return nil, errors.New("opID is required for atomic Remotes read")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{"git", "remote", "list", "--at-op=" + opID},
	})
	if err := resultError("jj git remote list", res); err != nil {
		return nil, err
	}
	var remotes []Remote
	for _, raw := range strings.Split(res.Stdout, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		url := ""
		if len(fields) > 1 {
			url = strings.Join(fields[1:], " ")
		}
		remotes = append(remotes, Remote{Name: fields[0], URL: url})
	}
	return remotes, nil
}

// OpLog 在 opID 快照上原子读取仓库操作历史。
func (c *Client) OpLog(ctx context.Context, opID string, limit int) ([]Operation, error) {
	if strings.TrimSpace(opID) == "" {
		return nil, errors.New("opID is required for atomic OpLog read")
	}
	args := []string{"op", "log", "--at-op=" + opID, "--no-graph"}
	if limit > 0 {
		args = append(args, "-n", strconv.Itoa(limit))
	}
	args = append(args, "-T", opLogJSONLTemplate)
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: args,
	})
	if err := resultError("jj op log", res); err != nil {
		return nil, err
	}
	return parseJSONLines[Operation](res.Stdout, "op log")
}

// OpShow 在 opID 快照上加载 targetOpID 的仓库差异/详情。
func (c *Client) OpShow(ctx context.Context, opID, targetOpID string) (string, error) {
	if strings.TrimSpace(opID) == "" {
		return "", errors.New("opID is required")
	}
	if strings.TrimSpace(targetOpID) == "" {
		return "", errors.New("targetOpID is required")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{"op", "show", "--at-op=" + opID, "--no-graph", "--", strings.TrimSpace(targetOpID)},
	})
	if err := resultError("jj op show", res); err != nil {
		return "", err
	}
	return res.Stdout, nil
}

// BookmarkCreate 创建一个指向 commitID 的新书签。
func (c *Client) BookmarkCreate(ctx context.Context, name, commitID string) error {
	name = strings.TrimSpace(name)
	commitID = strings.TrimSpace(commitID)
	if name == "" {
		return errors.New("bookmark name is required")
	}
	if commitID == "" {
		return errors.New("commitID is required")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{"bookmark", "create", "-r", commitID, "--", literalRefName(name)},
	})
	return resultError("jj bookmark create", res)
}

// BookmarkSet 创建或将书签移动到 commitID。
func (c *Client) BookmarkSet(ctx context.Context, name, commitID string, allowBackwards bool) error {
	name = strings.TrimSpace(name)
	commitID = strings.TrimSpace(commitID)
	if name == "" {
		return errors.New("bookmark name is required")
	}
	if commitID == "" {
		return errors.New("commitID is required")
	}
	args := []string{"bookmark", "set", "-r", commitID}
	if allowBackwards {
		args = append(args, "-B")
	}
	args = append(args, "--", literalRefName(name))
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: args,
	})
	return resultError("jj bookmark set", res)
}

// BookmarkAdvance 将最近的书签（或指定书签）推进到 toCommitID。
func (c *Client) BookmarkAdvance(ctx context.Context, names []string, toCommitID string) error {
	args := []string{"bookmark", "advance"}
	if strings.TrimSpace(toCommitID) != "" {
		args = append(args, "--to", strings.TrimSpace(toCommitID))
	}
	var cleanNames []string
	for _, n := range names {
		if trimmed := strings.TrimSpace(n); trimmed != "" {
			cleanNames = append(cleanNames, exactPattern(trimmed))
		}
	}
	if len(names) > 0 && len(cleanNames) == 0 {
		return errors.New("at least one bookmark name is required")
	}
	if len(cleanNames) > 0 {
		args = append(args, "--")
		args = append(args, cleanNames...)
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: args,
	})
	return resultError("jj bookmark advance", res)
}

// BookmarkRename 将书签从 oldName 重命名为 newName。
func (c *Client) BookmarkRename(ctx context.Context, oldName, newName string) error {
	oldName = strings.TrimSpace(oldName)
	newName = strings.TrimSpace(newName)
	if oldName == "" || newName == "" {
		return errors.New("both old and new bookmark names are required")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{"bookmark", "rename", "--", literalRefName(oldName), literalRefName(newName)},
	})
	return resultError("jj bookmark rename", res)
}

// BookmarkTrack 开始跟踪 name@remote。
func (c *Client) BookmarkTrack(ctx context.Context, name, remote string) error {
	return c.trackRemoteRef(ctx, "bookmark", "track", name, remote)
}

// BookmarkUntrack 停止跟踪 name@remote。
func (c *Client) BookmarkUntrack(ctx context.Context, name, remote string) error {
	return c.trackRemoteRef(ctx, "bookmark", "untrack", name, remote)
}

// BookmarkDeleteArgs 返回 jj bookmark delete 对应的 CLI 参数列表。
func BookmarkDeleteArgs(name string) []string {
	return []string{"bookmark", "delete", "--", exactPattern(name)}
}

// BookmarkDelete 删除书签（下次推送时会向远端传播删除）。
func (c *Client) BookmarkDelete(ctx context.Context, name string) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("bookmark name is required")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: BookmarkDeleteArgs(name),
	})
	return resultError("jj bookmark delete", res)
}

// BookmarkForgetArgs 返回 jj bookmark forget 对应的 CLI 参数列表。
func BookmarkForgetArgs(name string, includeRemotes bool) []string {
	args := []string{"bookmark", "forget"}
	if includeRemotes {
		args = append(args, "--include-remotes")
	}
	return append(args, "--", exactPattern(name))
}

// BookmarkForget 忘记本地书签，而不将其标记为待远端删除。
func (c *Client) BookmarkForget(ctx context.Context, name string, includeRemotes bool) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("bookmark name is required")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: BookmarkForgetArgs(name, includeRemotes),
	})
	return resultError("jj bookmark forget", res)
}

// TagSetArgs 返回 jj tag set 对应的 CLI 参数列表。
func TagSetArgs(name, commitID string, allowMove bool) []string {
	args := []string{"tag", "set", "-r", strings.TrimSpace(commitID)}
	if allowMove {
		args = append(args, "--allow-move")
	}
	return append(args, "--", literalRefName(strings.TrimSpace(name)))
}

// TagSet 创建或移动指向 commitID 的本地标签。
func (c *Client) TagSet(ctx context.Context, name, commitID string, allowMove bool) error {
	name = strings.TrimSpace(name)
	commitID = strings.TrimSpace(commitID)
	if name == "" || strings.ContainsAny(name, "\x00\r\n") {
		return errors.New("tag name must be a non-empty, single-line value")
	}
	if commitID == "" || strings.ContainsAny(commitID, "\x00\r\n") {
		return errors.New("commitID must be a non-empty, single-line value")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: TagSetArgs(name, commitID, allowMove),
	})
	return resultError("jj tag set", res)
}

// TagDeleteArgs 返回 jj tag delete 对应的 CLI 参数列表。
func TagDeleteArgs(name string) []string {
	return []string{"tag", "delete", "--", exactPattern(name)}
}

// TagDelete 删除已有的本地标签。
func (c *Client) TagDelete(ctx context.Context, name string) error {
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsAny(name, "\x00\r\n") {
		return errors.New("tag name must be a non-empty, single-line value")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: TagDeleteArgs(name),
	})
	return resultError("jj tag delete", res)
}

// TagTrack 开始跟踪远端标签 name@remote。
func (c *Client) TagTrack(ctx context.Context, name, remote string) error {
	return c.trackRemoteRef(ctx, "tag", "track", name, remote)
}

// TagUntrack 停止跟踪远端标签 name@remote。
func (c *Client) TagUntrack(ctx context.Context, name, remote string) error {
	return c.trackRemoteRef(ctx, "tag", "untrack", name, remote)
}

// GitFetchArgs 返回 jj git fetch 对应的 CLI 参数列表。
func GitFetchArgs(remote string, allRemotes bool) []string {
	args := []string{"git", "fetch"}
	if allRemotes {
		args = append(args, "--all-remotes")
	} else if r := strings.TrimSpace(remote); r != "" {
		args = append(args, "--remote", exactPattern(r))
	}
	return args
}

// GitFetch 以非交互方式从 Git 远端拉取更新。
func (c *Client) GitFetch(ctx context.Context, remote string, allRemotes bool) (string, error) {
	res := c.Runner.Run(ctx, RunRequest{
		Dir:    c.RepoPath,
		Remote: true,
		Args:   GitFetchArgs(remote, allRemotes),
	})
	if err := FormatRemoteError("jj git fetch", res); err != nil {
		return "", err
	}
	return combineCommandOutput(res), nil
}

// GitPushArgs 返回 jj git push 对应的 CLI 参数列表。
func GitPushArgs(opts GitPushOptions) []string {
	args := []string{"git", "push"}
	if r := strings.TrimSpace(opts.Remote); r != "" {
		args = append(args, "--remote", exactPattern(r))
	}
	if opts.All {
		args = append(args, "--all")
	}
	if opts.Tracked {
		args = append(args, "--tracked")
	}
	if opts.Deleted {
		args = append(args, "--deleted")
	}
	for _, bm := range opts.Bookmarks {
		if trimmed := strings.TrimSpace(bm); trimmed != "" {
			args = append(args, "-b", exactPattern(trimmed))
		}
	}
	for _, tg := range opts.Tags {
		if trimmed := strings.TrimSpace(tg); trimmed != "" {
			args = append(args, "-t", exactPattern(trimmed))
		}
	}
	if opts.AllowEmptyDescription {
		args = append(args, "--allow-empty-description")
	}
	if opts.AllowPrivate {
		args = append(args, "--allow-private")
	}
	if opts.AllowConflicts {
		args = append(args, "--allow-conflicts")
	}
	if opts.DryRun {
		args = append(args, "--dry-run")
	}
	return args
}

// GitPush 以非交互方式向 Git 远端推送（或 dry-run）书签。
func (c *Client) GitPush(ctx context.Context, opts GitPushOptions) (string, error) {
	res := c.Runner.Run(ctx, RunRequest{
		Dir:    c.RepoPath,
		Remote: true,
		Args:   GitPushArgs(opts),
	})
	if err := FormatRemoteError("jj git push", res); err != nil {
		return "", err
	}
	return combineCommandOutput(res), nil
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

// OpRestoreArgs 返回 jj op restore 对应的 CLI 参数列表。
func OpRestoreArgs(targetOpID string) []string {
	return []string{"op", "restore", "--", strings.TrimSpace(targetOpID)}
}

// OpRestore 将仓库状态恢复到 targetOpID。
func (c *Client) OpRestore(ctx context.Context, targetOpID string) error {
	targetOpID = strings.TrimSpace(targetOpID)
	if targetOpID == "" {
		return errors.New("targetOpID is required")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: OpRestoreArgs(targetOpID),
	})
	return resultError("jj op restore", res)
}

// OpRevertArgs 返回 jj op revert 对应的 CLI 参数列表。
func OpRevertArgs(targetOpID string) []string {
	return []string{"op", "revert", "--", strings.TrimSpace(targetOpID)}
}

// OpRevert 将单次操作的逆操作应用到当前仓库。
func (c *Client) OpRevert(ctx context.Context, targetOpID string) error {
	if strings.TrimSpace(targetOpID) == "" {
		return errors.New("targetOpID is required")
	}
	return resultError("jj op revert", c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: OpRevertArgs(targetOpID)}))
}

// OpAbandonArgs 返回 jj op abandon 对应的 CLI 参数列表。
func OpAbandonArgs(target string) []string {
	return []string{"op", "abandon", "--", strings.TrimSpace(target)}
}

// OpAbandon 从操作日志中丢弃指定操作或操作范围（如 "..@-"）。
func (c *Client) OpAbandon(ctx context.Context, target string) error {
	target = strings.TrimSpace(target)
	if target == "" {
		return errors.New("operation target is required")
	}
	return resultError("jj op abandon", c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: OpAbandonArgs(target),
	}))
}

// OpParentIDs 返回指定操作（默认 "@"）的直接父操作 ID 列表。
func (c *Client) OpParentIDs(ctx context.Context, targetOpID string) ([]string, error) {
	targetOpID = strings.TrimSpace(targetOpID)
	if targetOpID == "" {
		targetOpID = "@"
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir: c.RepoPath,
		Args: []string{
			"op", "log", "--no-graph", "-n", "1",
			"--at-op=" + targetOpID,
			"-T", `parents.map(|p| p.id()).join("\n") ++ "\n"`,
		},
	})
	if err := resultError("jj op log parents", res); err != nil {
		return nil, err
	}
	var parents []string
	for _, line := range strings.Split(res.Stdout, "\n") {
		id := strings.TrimSpace(line)
		if id == "" {
			continue
		}
		if !isHexPrefix(id) {
			return nil, fmt.Errorf("unexpected operation parent id %q", id)
		}
		parents = append(parents, id)
	}
	return parents, nil
}

func isRootOpID(id string) bool {
	return id != "" && strings.Trim(id, "0") == ""
}

func isHexPrefix(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
			return false
		}
	}
	return true
}

// OpAbandonAll 丢弃当前操作与根操作之间的全部历史操作，兼容合并操作（多父节点）。
func (c *Client) OpAbandonAll(ctx context.Context) error {
	const maxSteps = 64
	for step := 0; step < maxSteps; step++ {
		parents, err := c.OpParentIDs(ctx, "@")
		if err != nil {
			return err
		}
		var nonRoot []string
		for _, id := range parents {
			if !isRootOpID(id) {
				nonRoot = append(nonRoot, id)
			}
		}
		if len(nonRoot) == 0 {
			return nil
		}
		if len(parents) == 1 && len(nonRoot) == 1 {
			return c.OpAbandon(ctx, "..@-")
		}
		before, err := c.CurrentOpID(ctx, true)
		if err != nil {
			return err
		}
		if err := c.OpAbandon(ctx, ".."+nonRoot[0]); err != nil {
			return err
		}
		after, err := c.CurrentOpID(ctx, true)
		if err != nil {
			return err
		}
		if after == before {
			return fmt.Errorf("jj op abandon did not advance operation head while clearing merge parent %s", nonRoot[0])
		}
	}
	return errors.New("jj op abandon exceeded maximum iterations while clearing merge parents")
}

// OpIntegrateArgs 返回 jj op integrate 对应的 CLI 参数列表。
func OpIntegrateArgs(targetOpID string) []string {
	return []string{"op", "integrate", "--", strings.TrimSpace(targetOpID)}
}

// OpIntegrate 将未接入操作日志的旧操作（如已 abandon 但未 GC 的旧 HEAD）重新合入操作日志。
func (c *Client) OpIntegrate(ctx context.Context, targetOpID string) error {
	targetOpID = strings.TrimSpace(targetOpID)
	if targetOpID == "" {
		return errors.New("targetOpID is required")
	}
	return resultError("jj op integrate", c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: OpIntegrateArgs(targetOpID),
	}))
}

// UtilGCArgs 返回 jj util gc 对应的 CLI 参数列表。
func UtilGCArgs(expireNow bool) []string {
	args := []string{"util", "gc"}
	if expireNow {
		args = append(args, "--expire=now")
	}
	return args
}

// UtilGC 执行 jj util gc 回收不可达操作与对象；expireNow 为 true 时追加 --expire=now。
func (c *Client) UtilGC(ctx context.Context, expireNow bool) error {
	return resultError("jj util gc", c.Runner.Run(ctx, RunRequest{
		Dir:     c.RepoPath,
		Args:    UtilGCArgs(expireNow),
		Timeout: defaultRemoteTimeout,
	}))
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

func exactPattern(value string) string {
	return "exact:" + quoteJJString(strings.TrimSpace(value))
}

func literalRefName(name string) string {
	if strings.ContainsAny(name, "@:*?[]{}\"'\\()|&~ \t\r\n%!=<>") {
		return quoteJJString(name)
	}
	return name
}

func (c *Client) trackRemoteRef(ctx context.Context, kind, action, name, remote string) error {
	name = strings.TrimSpace(name)
	remote = strings.TrimSpace(remote)
	if name == "" {
		return fmt.Errorf("%s name is required", kind)
	}
	if remote == "" {
		return errors.New("remote name is required")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{kind, action, "--remote", exactPattern(remote), "--", exactPattern(name)},
	})
	return resultError("jj "+kind+" "+action, res)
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
