package jj

import (
	"context"
	"errors"
	"strconv"
	"strings"
)

// ParallelizeArgs returns CLI args that make commitIDs siblings, each a child
// of the set's common ancestor.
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
	// One revset makes the guards part of the mutation itself: a stale,
	// hidden, or divergent set fails the count instead of rewriting other
	// revisions.
	terms := make([]string, len(ids))
	for i, id := range ids {
		terms[i] = "commit_id(" + id + ")"
	}
	revset := "exactly((" + strings.Join(terms, " | ") + ") & visible(), " + strconv.Itoa(len(ids)) + ")"
	return []string{"parallelize", revset}, nil
}

// Parallelize moves the given commits so that they share one parent.
func (c *Client) Parallelize(ctx context.Context, commitIDs []string) error {
	args, err := ParallelizeArgs(commitIDs)
	if err != nil {
		return err
	}
	return resultError("jj parallelize", c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: args}))
}
