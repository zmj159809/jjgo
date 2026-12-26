package jj

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"
)

const historyMetadataBytes = 16 << 20

var errHistoryOutputTooLarge = errors.New("history output exceeds the preview limit")

const evolutionTemplate = `"{\"commit_id\":" ++ json(commit.commit_id()) ++ ` +
	`",\"change_id\":" ++ json(commit.change_id()) ++ ` +
	`",\"description\":" ++ json(commit.description()) ++ ` +
	`",\"operation\":" ++ json(operation.description()) ++ ` +
	`",\"time\":" ++ json(commit.committer().timestamp().local().format("%Y-%m-%d %H:%M")) ++ ` +
	`",\"predecessors\":" ++ json(predecessors.map(|p| p.commit_id())) ++ ` +
	`",\"predecessor_change_ids\":" ++ json(predecessors.map(|p| p.change_id())) ++ "}\n"`

type EvolutionEntry struct {
	Revision
	Operation            string   `json:"operation"`
	Time                 string   `json:"time"`
	Predecessors         []string `json:"predecessors"`
	PredecessorChangeIDs []string `json:"predecessor_change_ids"`
}

type AttributedLine struct {
	FileAnnotation
	Text string
}

type FileAttribution struct {
	Lines     []AttributedLine
	Missing   bool
	Binary    bool
	Truncated bool
}

func historyCommitID(id string) bool {
	if len(id) != 40 && len(id) != 64 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

// FileHistoryEntry pairs a revision with the path the file had at that revision.
type FileHistoryEntry struct {
	Revision
	Path string
}

func (c *Client) FileHistory(ctx context.Context, opID, commitID, filePath string, limit int) ([]Revision, error) {
	if !historyCommitID(commitID) || filePath == "" {
		return nil, errors.New("file history requires a full commit ID and a file path")
	}
	revset := "::commit_id(" + commitID + ") & files(" + filesetPath(filePath) + ")"
	return c.LogLite(ctx, opID, revset, limit)
}

// FileHistoryWithRenames follows rename/copy origins backwards across commits.
func (c *Client) FileHistoryWithRenames(ctx context.Context, opID, commitID, filePath string, limit int) ([]FileHistoryEntry, error) {
	if opID == "" || !historyCommitID(commitID) || filePath == "" {
		return nil, errors.New("file history requires an operation ID, a full commit ID and a file path")
	}
	curCommit := commitID
	curPath := normalizeRepoPath(filePath)
	if curPath == "" {
		return nil, errors.New("file path is required")
	}
	const maxRenameHops = 20
	seen := make(map[string]bool)
	var out []FileHistoryEntry
	for hop := 0; hop <= maxRenameHops && curCommit != "" && curPath != ""; hop++ {
		remaining := 0
		if limit > 0 {
			remaining = limit - len(out)
			if remaining <= 0 {
				break
			}
		}
		revset := "::commit_id(" + curCommit + ") & files(" + filesetPath(curPath) + ")"
		revs, err := c.LogLite(ctx, opID, revset, remaining)
		if err != nil {
			if len(out) > 0 {
				return out, nil
			}
			return nil, err
		}
		if len(revs) == 0 {
			break
		}
		for _, r := range revs {
			if seen[r.CommitID] {
				continue
			}
			seen[r.CommitID] = true
			out = append(out, FileHistoryEntry{Revision: r, Path: curPath})
			if limit > 0 && len(out) >= limit {
				return out, nil
			}
		}
		oldest := revs[len(revs)-1]
		if len(oldest.Parents) == 0 {
			break
		}
		oldPath, found := c.findRenameOrigin(ctx, opID, oldest.CommitID, curPath)
		if !found {
			break
		}
		curCommit = oldest.Parents[0]
		curPath = oldPath
	}
	return out, nil
}

func (c *Client) findRenameOrigin(ctx context.Context, opID, commitID, curPath string) (string, bool) {
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{"diff", "--at-op=" + opID, "-r", commitID, "--summary"},
	})
	if res.Err != nil {
		return "", false
	}
	for _, f := range parseDiffSummary(res.Stdout) {
		if f.Path == curPath && (f.Status == FileRenamed || f.Status == FileCopied) && f.OldPath != "" && f.OldPath != curPath {
			return f.OldPath, true
		}
	}
	return "", false
}

func (c *Client) Evolution(ctx context.Context, opID, commitID string, limit int) ([]EvolutionEntry, error) {
	if opID == "" || !historyCommitID(commitID) {
		return nil, errors.New("change evolution requires an operation ID and a full commit ID")
	}
	args := []string{"evolog", "--at-op=" + opID, "--no-graph", "-r", commitID, "-T", evolutionTemplate}
	if limit > 0 {
		args = append(args, "-n", strconv.Itoa(limit))
	}
	res := c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: args, MaxStdoutBytes: historyMetadataBytes})
	if err := resultError("jj evolog", res); err != nil {
		return nil, err
	}
	if res.StdoutTruncated {
		return nil, errHistoryOutputTooLarge
	}
	return parseJSONLines[EvolutionEntry](res.Stdout, "change evolution")
}

func (c *Client) Interdiff(ctx context.Context, opID, older, newer string, maxBytes int64) (DiffResult, error) {
	if opID == "" || !historyCommitID(older) || !historyCommitID(newer) {
		return DiffResult{}, errors.New("interdiff requires an operation ID and two full commit IDs")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:            c.RepoPath,
		Args:           []string{"interdiff", "--at-op=" + opID, "--from", older, "--to", newer, "--git"},
		MaxStdoutBytes: cappedStdoutLimit(maxBytes),
	})
	if err := resultError("jj interdiff", res); err != nil {
		return DiffResult{}, err
	}
	return buildDiffResult("", res, maxBytes), nil
}

func (c *Client) AnnotatedFile(ctx context.Context, opID, commitID, filePath string, maxBytes int64) (FileAttribution, error) {
	content, err := c.FileShowBytes(ctx, opID, commitID, filePath, maxBytes)
	if err != nil {
		return FileAttribution{}, err
	}
	if content.Missing || content.Truncated || len(content.Data) == 0 {
		return FileAttribution{Missing: content.Missing, Truncated: content.Truncated}, nil
	}
	if !utf8.Valid(content.Data) || bytes.IndexByte(content.Data, 0) >= 0 {
		return FileAttribution{Binary: true}, nil
	}
	metadata, err := c.fileAnnotate(ctx, opID, commitID, filePath, historyMetadataBytes)
	if errors.Is(err, errHistoryOutputTooLarge) {
		return FileAttribution{Truncated: true}, nil
	}
	if err != nil {
		return FileAttribution{}, err
	}
	lines := strings.Split(strings.TrimSuffix(string(content.Data), "\n"), "\n")
	if len(lines) != len(metadata) {
		return FileAttribution{}, errors.New("annotated line count differs from the file at this revision")
	}
	result := FileAttribution{Lines: make([]AttributedLine, len(lines))}
	for i, line := range lines {
		result.Lines[i] = AttributedLine{FileAnnotation: metadata[i+1], Text: strings.TrimSuffix(line, "\r")}
	}
	return result, nil
}
