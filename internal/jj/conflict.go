package jj

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// ConflictHead pairs an immutable commit with the logical change being edited.
type ConflictHead struct{ Commit, Change string }
type ConflictEntry struct {
	Path   string
	Manual bool
}

var conflictID = regexp.MustCompile(`^[0-9a-f]{40,64}$`)

func (c *Client) ConflictHead(ctx context.Context) (ConflictHead, error) {
	r := c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: []string{"log", "-r", "@", "--no-graph", "-T", `commit_id ++ " " ++ change_id`}})
	if err := resultError("jj log @", r); err != nil {
		return ConflictHead{}, err
	}
	f := strings.Fields(r.Stdout)
	if len(f) != 2 || !conflictID.MatchString(f[0]) {
		return ConflictHead{}, fmt.Errorf("unexpected working-copy identity")
	}
	return ConflictHead{f[0], f[1]}, nil
}

const conflictTerms = `.map(|v| if(v,v.file_type() ++ if(v.executable(),"+x",""),"absent")).join(",")`

func (c *Client) ConflictEntries(ctx context.Context, id string) ([]ConflictEntry, error) {
	if !conflictID.MatchString(id) {
		return nil, fmt.Errorf("expected full commit id")
	}
	tmpl := `if(conflict,json(path) ++ "\t" ++ added_values` + conflictTerms + ` ++ "\t" ++ removed_values` + conflictTerms + ` ++ "\n")`
	r := c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: []string{"file", "list", "--ignore-working-copy", "-r", id, "-T", tmpl}})
	if err := resultError("jj file list", r); err != nil {
		return nil, err
	}
	var entries []ConflictEntry
	for _, line := range strings.Split(strings.TrimSuffix(r.Stdout, "\n"), "\n") {
		if line == "" {
			continue
		}
		f := strings.Split(strings.TrimSuffix(line, "\r"), "\t")
		var path string
		if len(f) != 3 || json.Unmarshal([]byte(f[0]), &path) != nil || path == "" {
			return nil, fmt.Errorf("invalid conflict listing")
		}
		entries = append(entries, ConflictEntry{path, (f[1] == "file,file" && f[2] == "file") || (f[1] == "file+x,file+x" && f[2] == "file+x")})
	}
	return entries, nil
}
func conflictFileset(path string) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(path)
	return "root-file:" + strings.TrimSuffix(b.String(), "\n")
}

// ConflictSnapshot asks JJ for complete side snapshots regardless of the user's on-disk marker style.
func (c *Client) ConflictSnapshot(ctx context.Context, id, path string) (string, error) {
	if !conflictID.MatchString(id) {
		return "", fmt.Errorf("expected full commit id")
	}
	r := c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: []string{"--config", `ui.conflict-marker-style="snapshot"`, "--config", `templates.file_show=""`, "file", "show", "--ignore-working-copy", "-r", id, "--", conflictFileset(path)}})
	return r.Stdout, resultError("jj file show", r)
}

// ResolveConflictFile pins the mutation to the exact commit, never to a moving @.
func (c *Client) ResolveConflictFile(ctx context.Context, id, path, tool string) error {
	if !conflictID.MatchString(id) {
		return fmt.Errorf("expected full commit id")
	}
	args := []string{"resolve", "-r", id + " & @"}
	switch tool {
	case "":
	case ":ours", ":theirs", ":editor":
		args = append(args, "--tool", tool)
	default:
		return fmt.Errorf("unknown conflict tool")
	}
	args = append(args, "--", conflictFileset(path))
	r := c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: args, Timeout: 2 * time.Hour})
	return resultError("jj resolve", r)
}
