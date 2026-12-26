package jj

import (
	"context"
	"errors"
	"strings"
)

// FixArgs 返回 `jj fix -s <commitID>` 的 CLI 参数，用于格式化 commitID 及其可变后代。
func FixArgs(commitID string) ([]string, error) {
	id := strings.TrimSpace(commitID)
	if id == "" {
		return nil, errors.New("commitID is required")
	}
	return []string{"fix", "-s", id}, nil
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
