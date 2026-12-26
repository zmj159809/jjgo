package jj

import (
	"context"
	"errors"
	"regexp"
)

// NodeAction 作用于已确认的工作副本提交，绝不作用于移动中的 @。
type NodeAction uint8

const RebaseHere NodeAction = iota

var fullNodeID = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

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
func (c *Client) ApplyNodeAction(ctx context.Context, action NodeAction, expectedWC, target string) error {
	args, err := action.Args(expectedWC, target)
	if err != nil {
		return err
	}
	return resultError("jj "+args[0], c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: args}))
}
