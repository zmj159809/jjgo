package jj

import (
	"context"
	"errors"
	"strconv"
	"strings"
)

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

// Parallelize 移动给定提交，使它们共享同一个父提交。
func (c *Client) Parallelize(ctx context.Context, commitIDs []string) error {
	args, err := ParallelizeArgs(commitIDs)
	if err != nil {
		return err
	}
	return resultError("jj parallelize", c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: args}))
}
