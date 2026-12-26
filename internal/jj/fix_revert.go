package jj

import (
	"context"
	"errors"
	"strings"
)

// FixArgs returns CLI args for `jj fix -s <commitID>`, formatting commitID and mutable descendants.
func FixArgs(commitID string) ([]string, error) {
	id := strings.TrimSpace(commitID)
	if id == "" {
		return nil, errors.New("commitID is required")
	}
	return []string{"fix", "-s", id}, nil
}

// Fix runs configured formatters on commitID and its mutable descendants.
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

// RevertArgs returns CLI args for `jj revert -r <commitID> -o <onto>`.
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

// Revert applies the reverse of commitID on top of onto (defaulting to "@") as a new change.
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
