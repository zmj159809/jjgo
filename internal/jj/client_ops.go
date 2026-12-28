package jj

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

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

// Undo 撤销上一次仓库操作。
func (c *Client) Undo(ctx context.Context) error {
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{"undo"},
	})
	return resultError("jj undo", res)
}

// Redo 重做上一次被撤销的操作。
func (c *Client) Redo(ctx context.Context) error {
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{"redo"},
	})
	return resultError("jj redo", res)
}

// UpdateStaleWorkspace 请求 Jujutsu 将当前工作区与最新操作对齐。
func (c *Client) UpdateStaleWorkspace(ctx context.Context) error {
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{"workspace", "update-stale"},
	})
	return resultError("jj workspace update-stale", res)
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

// OpRestoreArgs 返回 jj op restore 对应的 CLI 参数列表。
func OpRestoreArgs(targetOpID string) []string {
	return []string{"op", "restore", "--", strings.TrimSpace(targetOpID)}
}

// OpRevert 将单次操作的逆操作应用到当前仓库。
func (c *Client) OpRevert(ctx context.Context, targetOpID string) error {
	if strings.TrimSpace(targetOpID) == "" {
		return errors.New("targetOpID is required")
	}
	return resultError("jj op revert", c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: OpRevertArgs(targetOpID)}))
}

// OpRevertArgs 返回 jj op revert 对应的 CLI 参数列表。
func OpRevertArgs(targetOpID string) []string {
	return []string{"op", "revert", "--", strings.TrimSpace(targetOpID)}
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

// OpAbandonArgs 返回 jj op abandon 对应的 CLI 参数列表。
func OpAbandonArgs(target string) []string {
	return []string{"op", "abandon", "--", strings.TrimSpace(target)}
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

// OpIntegrateArgs 返回 jj op integrate 对应的 CLI 参数列表。
func OpIntegrateArgs(targetOpID string) []string {
	return []string{"op", "integrate", "--", strings.TrimSpace(targetOpID)}
}

// UtilGC 执行 jj util gc 回收不可达操作与对象；expireNow 为 true 时追加 --expire=now。
func (c *Client) UtilGC(ctx context.Context, expireNow bool) error {
	return resultError("jj util gc", c.Runner.Run(ctx, RunRequest{
		Dir:     c.RepoPath,
		Args:    UtilGCArgs(expireNow),
		Timeout: defaultRemoteTimeout,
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
