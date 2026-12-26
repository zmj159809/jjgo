package jj

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

// ErrNoDiffEditorConfigured indicates ui.diff-editor is unset in repo and user JJ config.
var ErrNoDiffEditorConfigured = errors.New("ui.diff-editor is not configured")

// ExternalDiffArgs builds arguments for `jj diff --tool ...` from a configured ui.diff-editor value.
func ExternalDiffArgs(configuredTool, opID, fromRev, toRev, commitID, filePath string, ignoreWhitespace bool) ([]string, error) {
	tool := strings.TrimSpace(configuredTool)
	if tool == "" {
		return nil, ErrNoDiffEditorConfigured
	}
	if strings.TrimSpace(opID) == "" {
		return nil, errors.New("opID is required")
	}
	args := []string{"diff", "--at-op=" + opID}
	if strings.HasPrefix(tool, "[") {
		var cmd []string
		if err := json.Unmarshal([]byte(tool), &cmd); err != nil || len(cmd) == 0 || strings.TrimSpace(cmd[0]) == "" {
			return nil, errors.New("invalid ui.diff-editor command array")
		}
		progTOML, err := json.Marshal(cmd[0])
		if err != nil {
			return nil, err
		}
		argsTOML, err := json.Marshal(cmd[1:])
		if err != nil {
			return nil, err
		}
		args = append(args,
			"--config=merge-tools.jjgo-ext-diff.program="+string(progTOML),
			"--config=merge-tools.jjgo-ext-diff.diff-args="+string(argsTOML),
			"--tool=jjgo-ext-diff",
		)
	} else {
		args = append(args, "--tool="+tool)
	}
	if ignoreWhitespace {
		args = append(args, "-w")
	}
	if fromRev != "" && toRev != "" {
		args = append(args, "--from", fromRev, "--to", toRev)
	} else if commitID != "" {
		args = append(args, "-r", commitID)
	} else {
		return nil, errors.New("revision or range is required")
	}
	if norm := normalizeRepoPath(filePath); norm != "" {
		args = append(args, "--", filesetPath(norm))
	}
	return args, nil
}

// ResolveDiffEditor returns ui.diff-editor from repo scope first, then user scope.
func (c *Client) ResolveDiffEditor(ctx context.Context) (string, error) {
	if snap, err := ReadJJConfig(ctx, c.Runner, c.RepoPath, "repo"); err == nil && strings.TrimSpace(snap.DiffEditor) != "" {
		return strings.TrimSpace(snap.DiffEditor), nil
	}
	snap, err := ReadJJConfig(ctx, c.Runner, c.RepoPath, "user")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(snap.DiffEditor), nil
}

// OpenExternalDiff runs `jj diff --tool` with the configured ui.diff-editor.
func (c *Client) OpenExternalDiff(ctx context.Context, opID, fromRev, toRev, commitID, filePath string, ignoreWhitespace bool) error {
	tool, err := c.ResolveDiffEditor(ctx)
	if err != nil {
		return err
	}
	args, err := ExternalDiffArgs(tool, opID, fromRev, toRev, commitID, filePath, ignoreWhitespace)
	if err != nil {
		return err
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: args,
	})
	return resultError("jj diff --tool", res)
}
