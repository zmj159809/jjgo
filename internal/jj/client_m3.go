package jj

import (
	"context"
	"errors"
	"strings"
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

	sumRes := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{"diff", "--at-op=" + opID, "--from", fromRev, "--to", toRev, "--summary"},
	})
	if err := resultError("jj diff --from --to --summary", sumRes); err != nil {
		return nil, err
	}

	files := parseDiffSummary(sumRes.Stdout)
	if len(files) == 0 {
		return files, nil
	}

	statRes := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{"diff", "--at-op=" + opID, "--from", fromRev, "--to", toRev, "--stat"},
	})
	if statRes.Err == nil {
		mergeDiffStat(files, statRes.Stdout)
	}
	return files, nil
}

// DiffRangeSingleFileGit loads the git-format diff for filePath between fromRev and toRev at opID.
func (c *Client) DiffRangeSingleFileGit(ctx context.Context, opID, fromRev, toRev, filePath string, maxBytes int64) (DiffResult, error) {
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

	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{"diff", "--at-op=" + opID, "--from", fromRev, "--to", toRev, "--git", "--", normPath},
	})
	if err := resultError("jj diff --from --to --git", res); err != nil {
		return DiffResult{}, err
	}

	out := DiffResult{
		Path:      normPath,
		SizeBytes: len(res.Stdout),
	}
	if isBinaryGitPatch(res.Stdout) {
		out.Binary = true
		out.Patch = res.Stdout
		return out, nil
	}
	if maxBytes > 0 && int64(len(res.Stdout)) > maxBytes {
		out.Truncated = true
		return out, nil
	}
	out.Patch = res.Stdout
	return out, nil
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
		Dir:  c.RepoPath,
		Args: []string{"file", "show", "--at-op=" + opID, "-r", rev, "--", normPath},
	})
	if res.Err != nil {
		lowerErr := strings.ToLower(res.Stderr + "\n" + res.Err.Error())
		if strings.Contains(lowerErr, "no such path") || strings.Contains(lowerErr, "not found") {
			return FileContentResult{
				Path:    normPath,
				Missing: true,
			}, nil
		}
		return FileContentResult{}, resultError("jj file show", res)
	}

	raw := []byte(res.Stdout)
	out := FileContentResult{
		Path:      normPath,
		SizeBytes: len(raw),
	}
	if maxBytes > 0 && int64(len(raw)) > maxBytes {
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

// MergeParentsArgs returns CLI args for creating an N-parent merge change (jj new [-m <desc>] <p1> <p2> ...).
func MergeParentsArgs(parents []string, description string) []string {
	args := []string{"new"}
	if desc := strings.TrimSpace(description); desc != "" {
		args = append(args, "-m", desc)
	}
	for _, p := range parents {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			args = append(args, trimmed)
		}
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
