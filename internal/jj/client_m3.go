package jj

import (
	"context"
	"errors"
	"strings"
	"sync"
)

// DiffRangeFiles loads changed file summaries and line stats between fromRev and toRev atomically at opID.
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

// DiffRangeSingleFileGit loads the git-format diff for filePath between fromRev and toRev at opID.
func (c *Client) DiffRangeSingleFileGit(ctx context.Context, opID, fromRev, toRev, filePath string, maxBytes int64) (DiffResult, error) {
	return c.DiffRangeSingleFileGitWithOptions(ctx, opID, fromRev, toRev, filePath, maxBytes, false)
}

// DiffRangeSingleFileGitWithOptions loads a range git-format diff with optional whitespace ignoring (-w).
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

// FileShowBytes reads the raw bytes of filePath at rev atomically at opID.
// Missing paths return Missing=true with a nil error so side-by-side previews handle added/deleted files cleanly.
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

	res := c.Runner.Run(ctx, RunRequest{
		Dir:            c.RepoPath,
		Args:           []string{"file", "show", "--at-op=" + opID, "--config", `templates.file_show=""`, "-r", rev, "--", filesetPath(normPath)},
		MaxStdoutBytes: cappedStdoutLimit(maxBytes),
	})
	if res.Err != nil {
		if res.ExitCode == 1 && strings.HasPrefix(strings.TrimSpace(res.Stderr), "Error: No such path: ") {
			return FileContentResult{
				Path:    normPath,
				Missing: true,
			}, nil
		}
		return FileContentResult{}, resultError("jj file show", res)
	}

	raw := []byte(res.Stdout)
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

// MergeArgs returns CLI args for creating a multi-parent merge change (jj new <target> <source>).
func MergeArgs(targetRev, sourceRev string) []string {
	return MergeParentsArgs([]string{targetRev, sourceRev}, "")
}

// MergeParentsArgs returns CLI args for creating an N-parent merge change (jj new [-m <desc>] -- <p1> <p2> ...).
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

// Merge creates a new multi-parent change with targetRev and sourceRev as parents.
func (c *Client) Merge(ctx context.Context, targetRev, sourceRev, description string) error {
	targetRev = strings.TrimSpace(targetRev)
	sourceRev = strings.TrimSpace(sourceRev)
	if targetRev == "" || sourceRev == "" {
		return errors.New("both targetRev and sourceRev are required")
	}
	return c.MergeParents(ctx, []string{targetRev, sourceRev}, description)
}

// MergeParents creates a new N-parent change with parents as its parent revisions.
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
