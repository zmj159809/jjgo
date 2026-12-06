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

// ResolveOpHeadsDir locates the repository's op_heads directory (following .jj/repo pointer files for secondary workspaces).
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

// Bookmarks lists local and remote bookmarks atomically at opID.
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

// Tags lists local and remote tags atomically at opID.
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

// Remotes lists configured Git remotes atomically at opID.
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

// OpLog reads repository operation history atomically at opID.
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

// OpShow loads the repository diff/details for targetOpID atomically at opID.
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

// BookmarkCreate creates a new bookmark pointing to commitID.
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

// BookmarkSet creates or moves a bookmark to commitID.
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

// BookmarkAdvance advances closest bookmarks (or named bookmarks) to toCommitID.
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

// BookmarkRename renames a bookmark from oldName to newName.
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

// BookmarkTrack starts tracking name@remote.
func (c *Client) BookmarkTrack(ctx context.Context, name, remote string) error {
	return c.trackRemoteRef(ctx, "bookmark", "track", name, remote)
}

// BookmarkUntrack stops tracking name@remote.
func (c *Client) BookmarkUntrack(ctx context.Context, name, remote string) error {
	return c.trackRemoteRef(ctx, "bookmark", "untrack", name, remote)
}

// BookmarkDeleteArgs returns CLI args for jj bookmark delete.
func BookmarkDeleteArgs(name string) []string {
	return []string{"bookmark", "delete", "--", exactPattern(name)}
}

// BookmarkDelete deletes a bookmark (propagating deletion to remotes on next push).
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

// BookmarkForgetArgs returns CLI args for jj bookmark forget.
func BookmarkForgetArgs(name string, includeRemotes bool) []string {
	args := []string{"bookmark", "forget"}
	if includeRemotes {
		args = append(args, "--include-remotes")
	}
	return append(args, "--", exactPattern(name))
}

// BookmarkForget forgets a local bookmark without marking it for remote deletion.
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

// TagSetArgs returns CLI args for jj tag set.
func TagSetArgs(name, commitID string, allowMove bool) []string {
	args := []string{"tag", "set", "-r", strings.TrimSpace(commitID)}
	if allowMove {
		args = append(args, "--allow-move")
	}
	return append(args, "--", literalRefName(strings.TrimSpace(name)))
}

// TagSet creates or moves a local tag pointing to commitID.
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

// TagDeleteArgs returns CLI args for jj tag delete.
func TagDeleteArgs(name string) []string {
	return []string{"tag", "delete", "--", exactPattern(name)}
}

// TagDelete deletes an existing local tag.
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

// TagTrack starts tracking remote tag name@remote.
func (c *Client) TagTrack(ctx context.Context, name, remote string) error {
	return c.trackRemoteRef(ctx, "tag", "track", name, remote)
}

// TagUntrack stops tracking remote tag name@remote.
func (c *Client) TagUntrack(ctx context.Context, name, remote string) error {
	return c.trackRemoteRef(ctx, "tag", "untrack", name, remote)
}

// GitFetchArgs returns CLI args for jj git fetch.
func GitFetchArgs(remote string, allRemotes bool) []string {
	args := []string{"git", "fetch"}
	if allRemotes {
		args = append(args, "--all-remotes")
	} else if r := strings.TrimSpace(remote); r != "" {
		args = append(args, "--remote", exactPattern(r))
	}
	return args
}

// GitFetch fetches updates non-interactively from a Git remote.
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

// GitPushArgs returns CLI args for jj git push.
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

// GitPush pushes (or dry-runs) bookmarks non-interactively to a Git remote.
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

// SquashArgs returns CLI args for jj squash.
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

// Squash moves changes from a revision into its parent or another revision.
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

// SplitArgs returns CLI args for non-interactive file-based jj split.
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

// Split splits commitID non-interactively by moving the selected paths into a separate revision.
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

// RebaseArgs returns CLI args for jj rebase.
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

// Rebase moves revisions to new parent(s).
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

// DuplicateArgs returns CLI args for jj duplicate.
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

// Duplicate creates a new change with the same content as commitID.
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

// AbsorbArgs returns CLI args for jj absorb.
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

// Absorb moves changes from fromCommitID into mutable ancestor revisions.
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

// OpRestoreArgs returns CLI args for jj op restore.
func OpRestoreArgs(targetOpID string) []string {
	return []string{"op", "restore", "--", strings.TrimSpace(targetOpID)}
}

// OpRestore restores repository state to targetOpID.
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

// OpRevertArgs returns CLI args for jj op revert.
func OpRevertArgs(targetOpID string) []string {
	return []string{"op", "revert", "--", strings.TrimSpace(targetOpID)}
}

// OpRevert applies the inverse of a single operation to the current repo.
func (c *Client) OpRevert(ctx context.Context, targetOpID string) error {
	if strings.TrimSpace(targetOpID) == "" {
		return errors.New("targetOpID is required")
	}
	return resultError("jj op revert", c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: OpRevertArgs(targetOpID)}))
}

// GitRoot resolves the backing Git repository directory via `jj git root`.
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
