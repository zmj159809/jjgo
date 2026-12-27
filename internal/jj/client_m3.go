package jj

import (
	"context"
	"errors"
	"strings"
	"sync"
)

// DiffRangeFiles 在 opID 快照上加载 fromRev 到 toRev 之间的变更文件摘要与行数统计。
func (c *Client) DiffRangeFiles(ctx context.Context, opID, fromRev, toRev string) ([]ChangedFile, error) {
	if strings.TrimSpace(opID) == "" {
		return nil, errors.New("opID is required")
	}
	fromRev = strings.TrimSpace(fromRev)
	toRev = strings.TrimSpace(toRev)
	if fromRev == "" || toRev == "" {
		return nil, errors.New("both fromRev and toRev are required")
	}

	var (
		sumRes  RunResult
		statRes RunResult
		wg      sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		sumRes = c.Runner.Run(ctx, RunRequest{
			Dir:  c.RepoPath,
			Args: []string{"diff", "--at-op=" + opID, "--from", fromRev, "--to", toRev, "--summary"},
		})
	}()
	go func() {
		defer wg.Done()
		statRes = c.Runner.Run(ctx, RunRequest{
			Dir:  c.RepoPath,
			Args: []string{"diff", "--at-op=" + opID, "--from", fromRev, "--to", toRev, "--stat"},
		})
	}()
	wg.Wait()

	if err := resultError("jj diff --from --to --summary", sumRes); err != nil {
		return nil, err
	}

	files := parseDiffSummary(sumRes.Stdout)
	if len(files) == 0 {
		return files, nil
	}
	if statRes.Err == nil {
		mergeDiffStat(files, statRes.Stdout)
	}
	return files, nil
}

// DiffRangeSingleFileGit 在 opID 快照上加载 fromRev 到 toRev 之间单文件的 git 格式差异。
func (c *Client) DiffRangeSingleFileGit(ctx context.Context, opID, fromRev, toRev, filePath string, maxBytes int64) (DiffResult, error) {
	return c.DiffRangeSingleFileGitWithOptions(ctx, opID, fromRev, toRev, filePath, maxBytes, false)
}

// DiffRangeSingleFileGitWithOptions 加载区间 git 格式差异，并支持忽略空白字符（-w）。
func (c *Client) DiffRangeSingleFileGitWithOptions(ctx context.Context, opID, fromRev, toRev, filePath string, maxBytes int64, ignoreWhitespace bool) (DiffResult, error) {
	if strings.TrimSpace(opID) == "" {
		return DiffResult{}, errors.New("opID is required")
	}
	fromRev = strings.TrimSpace(fromRev)
	toRev = strings.TrimSpace(toRev)
	if fromRev == "" || toRev == "" {
		return DiffResult{}, errors.New("both fromRev and toRev are required")
	}
	normPath := normalizeRepoPath(filePath)
	if normPath == "" {
		return DiffResult{}, errors.New("filePath is required")
	}

	args := []string{"diff", "--at-op=" + opID, "--from", fromRev, "--to", toRev, "--git"}
	if ignoreWhitespace {
		args = append(args, "-w")
	}
	args = append(args, "--", filesetPath(normPath))
	res := c.Runner.Run(ctx, RunRequest{
		Dir:            c.RepoPath,
		Args:           args,
		MaxStdoutBytes: cappedStdoutLimit(maxBytes),
	})
	if err := resultError("jj diff --from --to --git", res); err != nil {
		return DiffResult{}, err
	}

	return buildDiffResult(normPath, res, maxBytes), nil
}

// FileShowBytes 在 opID 快照上读取 rev 中 filePath 的原始字节。
// 路径不存在时返回 Missing=true 与 nil 错误，以便并排预览平滑处理新增/删除文件。
func (c *Client) FileShowBytes(ctx context.Context, opID, rev, filePath string, maxBytes int64) (FileContentResult, error) {
	if strings.TrimSpace(opID) == "" {
		return FileContentResult{}, errors.New("opID is required")
	}
	rev = strings.TrimSpace(rev)
	if rev == "" {
		return FileContentResult{}, errors.New("rev is required")
	}
	normPath := normalizeRepoPath(filePath)
	if normPath == "" {
		return FileContentResult{}, errors.New("filePath is required")
	}

	req := RunRequest{
		Dir:            c.RepoPath,
		Args:           []string{"file", "show", "--at-op=" + opID, "--config", `templates.file_show=""`, "-r", rev, "--", filesetPath(normPath)},
		MaxStdoutBytes: cappedStdoutLimit(maxBytes),
	}
	var (
		res RunResult
		raw []byte
	)
	if br, ok := c.Runner.(bytesRunner); ok {
		res, raw = br.runBytes(ctx, req)
	} else {
		res = c.Runner.Run(ctx, req)
		if res.Err == nil {
			raw = []byte(res.Stdout)
		}
	}
	if res.Err != nil {
		if res.ExitCode == 1 && strings.HasPrefix(strings.TrimSpace(res.Stderr), "Error: No such path: ") {
			return FileContentResult{
				Path:    normPath,
				Missing: true,
			}, nil
		}
		return FileContentResult{}, resultError("jj file show", res)
	}

	sizeBytes := int64(len(raw))
	if res.StdoutTotal > sizeBytes {
		sizeBytes = res.StdoutTotal
	}
	out := FileContentResult{
		Path:      normPath,
		SizeBytes: clampSizeInt(sizeBytes),
	}
	if res.StdoutTruncated || (maxBytes > 0 && sizeBytes > maxBytes) {
		out.Truncated = true
		return out, nil
	}
	out.Data = raw
	return out, nil
}

// MergeArgs 返回创建多父合并变更（jj new <target> <source>）的 CLI 参数列表。
func MergeArgs(targetRev, sourceRev string) []string {
	return MergeParentsArgs([]string{targetRev, sourceRev}, "")
}

// MergeParentsArgs 返回创建 N 父合并变更（jj new [-m <desc>] -- <p1> <p2> ...）的 CLI 参数列表。
func MergeParentsArgs(parents []string, description string) []string {
	args := []string{"new"}
	if desc := strings.TrimSpace(description); desc != "" {
		args = append(args, "-m", desc)
	}
	var clean []string
	for _, p := range parents {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			clean = append(clean, trimmed)
		}
	}
	if len(clean) > 0 {
		args = append(args, "--")
		args = append(args, clean...)
	}
	return args
}

// Merge 创建一个以 targetRev 和 sourceRev 为父提交的多父变更。
func (c *Client) Merge(ctx context.Context, targetRev, sourceRev, description string) error {
	targetRev = strings.TrimSpace(targetRev)
	sourceRev = strings.TrimSpace(sourceRev)
	if targetRev == "" || sourceRev == "" {
		return errors.New("both targetRev and sourceRev are required")
	}
	return c.MergeParents(ctx, []string{targetRev, sourceRev}, description)
}

// MergeParents 创建一个以 parents 为父提交列表的 N 父变更。
func (c *Client) MergeParents(ctx context.Context, parents []string, description string) error {
	cleaned := make([]string, 0, len(parents))
	for _, p := range parents {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	if len(cleaned) < 2 {
		return errors.New("at least two parents are required")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: MergeParentsArgs(cleaned, description),
	})
	return resultError("jj new (merge)", res)
}
