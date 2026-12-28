package jj

import (
	"context"
	"errors"
	"fmt"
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

// BookmarkDeleteArgs 返回 jj bookmark delete 对应的 CLI 参数列表。
func BookmarkDeleteArgs(name string) []string {
	return []string{"bookmark", "delete", "--", exactPattern(name)}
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

// BookmarkForgetArgs 返回 jj bookmark forget 对应的 CLI 参数列表。
func BookmarkForgetArgs(name string, includeRemotes bool) []string {
	args := []string{"bookmark", "forget"}
	if includeRemotes {
		args = append(args, "--include-remotes")
	}
	return append(args, "--", exactPattern(name))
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

// TagSetArgs 返回 jj tag set 对应的 CLI 参数列表。
func TagSetArgs(name, commitID string, allowMove bool) []string {
	args := []string{"tag", "set", "-r", strings.TrimSpace(commitID)}
	if allowMove {
		args = append(args, "--allow-move")
	}
	return append(args, "--", literalRefName(strings.TrimSpace(name)))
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

// TagDeleteArgs 返回 jj tag delete 对应的 CLI 参数列表。
func TagDeleteArgs(name string) []string {
	return []string{"tag", "delete", "--", exactPattern(name)}
}

// TagTrack 开始跟踪远端标签 name@remote。
func (c *Client) TagTrack(ctx context.Context, name, remote string) error {
	return c.trackRemoteRef(ctx, "tag", "track", name, remote)
}

// TagUntrack 停止跟踪远端标签 name@remote。
func (c *Client) TagUntrack(ctx context.Context, name, remote string) error {
	return c.trackRemoteRef(ctx, "tag", "untrack", name, remote)
}

// RemoteAdd 添加新的 Git 远端。
func (c *Client) RemoteAdd(ctx context.Context, name, url string) error {
	return c.editRemote(ctx, "add", name, url)
}

// RemoteSetURL 更新已有 Git 远端的 URL。
func (c *Client) RemoteSetURL(ctx context.Context, name, url string) error {
	return c.editRemote(ctx, "set-url", name, url)
}

// RemoteRename 重命名 Git 远端。
func (c *Client) RemoteRename(ctx context.Context, name, newName string) error {
	return c.editRemote(ctx, "rename", name, newName)
}

// RemoteRemove 移除 Git 远端。
func (c *Client) RemoteRemove(ctx context.Context, name string) error {
	return c.editRemote(ctx, "remove", name)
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

// editRemote 将位置参数置于 -- 之后，确保远端名称/URL 不会被解析为 CLI 选项。
func (c *Client) editRemote(ctx context.Context, op string, values ...string) error {
	if (op == "add" || op == "set-url") && !RemoteURLSafeForLog(values[1]) {
		return errors.New("use a remote URL without embedded credentials, query, or fragment; configure a credential helper instead")
	}
	args := []string{"git", "remote", op, "--"}
	for _, v := range values {
		if strings.TrimSpace(v) == "" || strings.ContainsAny(v, "\x00\r\n") {
			return errors.New("remote name and URL must be non-empty, single-line values")
		}
		args = append(args, v)
	}
	return resultError("jj git remote "+op, c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: args}))
}
