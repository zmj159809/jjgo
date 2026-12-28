package jj

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

type WorkspacePathStatus uint8

const (
	WorkspaceUntracked WorkspacePathStatus = iota + 1
	WorkspaceIgnored
)

type WorkspaceTracking struct {
	root    string
	gitDir  string
	client  *Client
	tracked []string
}

func (runner *ExecRunner) WorkspaceTracking(ctx context.Context, root string) *WorkspaceTracking {
	index := &WorkspaceTracking{root: root}
	var output string
	if _, err := os.Stat(filepath.Join(root, ".jj")); os.IsNotExist(err) {
		if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
			return nil
		}
		output, err = index.git(ctx, "", "ls-files", "--cached", "-z")
		if err != nil {
			return nil
		}
	} else {
		if err != nil || runner == nil {
			return nil
		}
		index.client = NewClient(root, runner)
		index.gitDir, err = index.client.GitRoot(ctx)
		if err != nil {
			return nil
		}
		result := runner.Run(ctx, RunRequest{
			Dir:  root,
			Args: []string{"file", "list", "--ignore-working-copy", "-T", `path ++ "\0"`},
		})
		if result.Err != nil || result.StdoutTruncated {
			return nil
		}
		output = result.Stdout
	}
	if filepath.Separator == '\\' && strings.ContainsRune(output, '\\') {
		output = strings.ReplaceAll(output, "\\", "/")
	}
	var tracked []string
	for name := range strings.SplitSeq(output, "\x00") {
		if name != "" && name != "." {
			tracked = append(tracked, name)
		}
	}
	slices.Sort(tracked)
	index.tracked = slices.Compact(tracked)
	return index
}

func (index *WorkspaceTracking) Tracked(item string) bool {
	if index == nil || item == "" || item == "." || strings.HasSuffix(item, "/") {
		return false
	}
	i, ok := slices.BinarySearch(index.tracked, item)
	if ok {
		return true
	}
	prefix := item + "/"
	j, _ := slices.BinarySearch(index.tracked[i:], prefix)
	i += j
	return i < len(index.tracked) && strings.HasPrefix(index.tracked[i], prefix)
}

func (index *WorkspaceTracking) NeedsIgnoreRule(ctx context.Context, item string, untrack bool) (bool, error) {
	if index == nil {
		return !untrack, nil
	}
	if untrack && index.client == nil {
		return false, nil
	}
	ignored, err := index.checkIgnore(ctx, item+"\x00")
	return ignored == "", err
}

func (index *WorkspaceTracking) Untrack(ctx context.Context, item string) error {
	if !index.Tracked(item) || !fs.ValidPath(item) || item == "." {
		return fmt.Errorf("not a tracked workspace entry: %q", item)
	}
	if index.client != nil {
		result := index.client.Runner.Run(ctx, RunRequest{
			Dir:  index.root,
			Args: []string{"file", "untrack", "--", "root:" + quoteJJString(item)},
		})
		return resultError("jj file untrack", result)
	}
	_, err := index.git(ctx, "", "--literal-pathspecs", "rm", "--cached", "-r", "--", item)
	return err
}

func (index *WorkspaceTracking) Statuses(ctx context.Context, entries []string) map[string]WorkspacePathStatus {
	statuses := make(map[string]WorkspacePathStatus)
	if index == nil {
		return statuses
	}
	var input strings.Builder
	for _, item := range entries {
		if !index.Tracked(item) {
			input.WriteString(item)
			input.WriteByte(0)
			statuses[item] = WorkspaceUntracked
		}
	}
	if input.Len() == 0 {
		return statuses
	}
	output, err := index.checkIgnore(ctx, input.String())
	if err != nil {
		clear(statuses)
		return statuses
	}
	for item := range strings.SplitSeq(output, "\x00") {
		if item != "" {
			statuses[item] = WorkspaceIgnored
		}
	}
	return statuses
}

func (index *WorkspaceTracking) checkIgnore(ctx context.Context, input string) (string, error) {
	output, err := index.git(ctx, input, "check-ignore", "--no-index", "--stdin", "-z")
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return "", nil
	}
	return output, err
}

func (index *WorkspaceTracking) git(ctx context.Context, input string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, defaultCmdTimeout)
	defer cancel()
	if index.gitDir != "" {
		args = append([]string{"--git-dir=" + index.gitDir, "--work-tree=" + index.root}, args...)
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = index.root
	cmd.Stdin = strings.NewReader(input)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := startAndWaitProcess(ctx, cmd)
	if err != nil && stderr.Len() != 0 {
		err = fmt.Errorf("git: %s: %w", strings.TrimSpace(stderr.String()), err)
	}
	return stdout.String(), err
}
