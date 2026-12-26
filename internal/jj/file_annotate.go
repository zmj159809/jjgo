package jj

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

const fileAnnotationJSONLTemplate = `"{\"line\":" ++ json(line_number) ++ ` +
	`",\"commit_id\":" ++ json(commit.commit_id()) ++ ` +
	`",\"change_id\":" ++ json(commit.change_id().shortest().prefix()) ++ ` +
	`",\"author_name\":" ++ json(commit.author().name()) ++ ` +
	`",\"author_email\":" ++ json(commit.author().email()) ++ ` +
	`",\"time\":" ++ json(commit.author().timestamp().local().format("%Y-%m-%d %H:%M")) ++ "}\n"`

// FileAnnotation holds per-line attribution metadata returned by `jj file annotate`.
type FileAnnotation struct {
	Line        int    `json:"line"`
	CommitID    string `json:"commit_id,omitempty"`
	ChangeID    string `json:"change_id"`
	AuthorName  string `json:"author_name"`
	AuthorEmail string `json:"author_email"`
	Time        string `json:"time"`
}

// DisplayAuthor returns the author's display name, falling back to email when empty.
func (a FileAnnotation) DisplayAuthor() string {
	if name := strings.TrimSpace(a.AuthorName); name != "" {
		return name
	}
	return strings.TrimSpace(a.AuthorEmail)
}

// FileAnnotate returns per-line Change ID, author, and modified time for each one-based
// line of filePath at rev, as seen by the same repository operation as the diff.
func (c *Client) FileAnnotate(ctx context.Context, opID, rev, filePath string) (map[int]FileAnnotation, error) {
	return c.fileAnnotate(ctx, opID, rev, filePath, 0)
}

func (c *Client) fileAnnotate(ctx context.Context, opID, rev, filePath string, maxBytes int) (map[int]FileAnnotation, error) {
	if opID == "" || rev == "" || filePath == "" {
		return nil, errors.New("opID, rev and filePath are required for file annotation")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:            c.RepoPath,
		Args:           []string{"file", "annotate", "--at-op=" + opID, "-r", rev, "-T", fileAnnotationJSONLTemplate, "--", filePath},
		MaxStdoutBytes: maxBytes,
	})
	if err := resultError("jj file annotate", res); err != nil {
		return nil, err
	}
	if res.StdoutTruncated {
		return nil, errHistoryOutputTooLarge
	}
	return parseFileAnnotations(res.Stdout)
}

func parseFileAnnotations(output string) (map[int]FileAnnotation, error) {
	entries, err := parseJSONLines[FileAnnotation](output, "file annotate")
	if err != nil {
		return nil, err
	}
	annotations := make(map[int]FileAnnotation, len(entries))
	for i, entry := range entries {
		if entry.Line != i+1 || entry.ChangeID == "" ||
			strings.ContainsFunc(entry.ChangeID, func(r rune) bool { return r < 'k' || r > 'z' }) {
			return nil, fmt.Errorf("unexpected jj file annotate output on line %d", i+1)
		}
		annotations[entry.Line] = entry
	}
	return annotations, nil
}
