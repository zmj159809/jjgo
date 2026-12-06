package jj

import (
	"cmp"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
)

const workspaceJSONLTemplate = `"{\"name\":" ++ json(name) ++ ` +
	`",\"current\":" ++ json(current_workspace) ++ ` +
	`",\"root\":" ++ if(root, json(stringify(root.absolute())), "\"\"") ++ ` +
	`",\"target_commit_id\":" ++ json(target.commit_id()) ++ ` +
	`",\"target_change_id\":" ++ json(target.change_id()) ++ ` +
	`",\"target_description\":" ++ json(target.description()) ++ "}\n"`

// Workspaces lists all Jujutsu workspaces atomically at opID.
func (c *Client) Workspaces(ctx context.Context, opID string) ([]Workspace, error) {
	if strings.TrimSpace(opID) == "" {
		return nil, errors.New("opID is required for atomic Workspaces read")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{"workspace", "list", "--at-op=" + opID, "-T", workspaceJSONLTemplate},
	})
	if err := resultError("jj workspace list", res); err != nil {
		return nil, err
	}
	items, err := parseJSONLines[Workspace](res.Stdout, "workspace")
	if err != nil {
		return nil, err
	}
	for i := range items {
		root := strings.TrimSpace(items[i].Root)
		if root != "" {
			items[i].Root = filepath.Clean(root)
		} else if items[i].Current && c.RepoPath != "" {
			items[i].Root = filepath.Clean(c.RepoPath)
		}
	}
	slices.SortStableFunc(items, func(a, b Workspace) int {
		if a.Current != b.Current {
			if a.Current {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.Name, b.Name)
	})
	return items, nil
}

// WorkspaceRemoveResult reports how a workspace removal completed.
type WorkspaceRemoveResult struct {
	UsedForget bool
	Root       string
}

// WorkspaceAddArgs returns CLI args for jj workspace add.
func WorkspaceAddArgs(dest, name, revision string) []string {
	args := []string{"workspace", "add"}
	if trimmed := strings.TrimSpace(name); trimmed != "" {
		args = append(args, "--name", trimmed)
	}
	if rev := strings.TrimSpace(revision); rev != "" {
		args = append(args, "-r", rev)
	}
	if cleanDest := strings.TrimSpace(dest); cleanDest != "" {
		args = append(args, "--", filepath.Clean(cleanDest))
	}
	return args
}

// WorkspaceAdd creates a new Jujutsu workspace at dest, optionally named and rooted at revision.
func (c *Client) WorkspaceAdd(ctx context.Context, dest, name, revision string) error {
	dest = strings.TrimSpace(dest)
	name = strings.TrimSpace(name)
	revision = strings.TrimSpace(revision)
	if dest == "" || strings.ContainsAny(dest, "\x00\r\n") {
		return errors.New("destination path must be a non-empty, single-line value")
	}
	if strings.ContainsAny(name, "\x00\r\n") {
		return errors.New("workspace name must be a single-line value")
	}
	if name == "default" {
		return errors.New("workspace name cannot be 'default'")
	}
	if strings.ContainsAny(revision, "\x00\r\n") {
		return errors.New("revision must be a single-line value")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: WorkspaceAddArgs(dest, name, revision),
	})
	return resultError("jj workspace add", res)
}

// WorkspaceRemoveArgs returns CLI args for jj workspace remove.
func WorkspaceRemoveArgs(name string) []string {
	return []string{"workspace", "remove", "--", strings.TrimSpace(name)}
}

// WorkspaceForgetArgs returns CLI args for jj workspace forget.
func WorkspaceForgetArgs(name string) []string {
	return []string{"workspace", "forget", "--", strings.TrimSpace(name)}
}

func isWorkspaceRemoveUnsupported(res RunResult) bool {
	msg := strings.ToLower(res.Stderr + "\n" + res.Stdout)
	if !strings.Contains(msg, "remove") {
		return false
	}
	for _, marker := range []string{
		"unrecognized subcommand",
		"unknown subcommand",
		"invalid subcommand",
		"no such subcommand",
	} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}

// WorkspaceRemove removes a non-default workspace from the repository and disk,
// falling back to jj workspace forget when the installed jj binary lacks remove.
func (c *Client) WorkspaceRemove(ctx context.Context, name, knownRoot string) (WorkspaceRemoveResult, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsAny(name, "\x00\r\n") {
		return WorkspaceRemoveResult{}, errors.New("workspace name must be a non-empty, single-line value")
	}
	if name == "default" {
		return WorkspaceRemoveResult{}, errors.New("default workspace cannot be deleted")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: WorkspaceRemoveArgs(name),
	})
	if res.Err == nil {
		return WorkspaceRemoveResult{UsedForget: false, Root: knownRoot}, nil
	}
	if isWorkspaceRemoveUnsupported(res) {
		forgetRes := c.Runner.Run(ctx, RunRequest{
			Dir:  c.RepoPath,
			Args: WorkspaceForgetArgs(name),
		})
		if err := resultError("jj workspace forget", forgetRes); err != nil {
			return WorkspaceRemoveResult{}, err
		}
		return WorkspaceRemoveResult{UsedForget: true, Root: knownRoot}, nil
	}
	return WorkspaceRemoveResult{}, resultError("jj workspace remove", res)
}
