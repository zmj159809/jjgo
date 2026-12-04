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
	`",\"root\":" ++ json(if(root, stringify(root.absolute()), "")) ++ ` +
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
