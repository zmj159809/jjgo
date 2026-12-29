package jj

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// ConflictKind 表示 JJ 冲突文件的分类结果。
type ConflictKind uint8

const (
	ConflictTwoSided ConflictKind = iota
	ConflictAddAdd
	ConflictModifyDelete
	ConflictMultiSided
	ConflictExecutableMode
	ConflictUnsupported
)

func (k ConflictKind) String() string {
	switch k {
	case ConflictTwoSided:
		return "two-sided"
	case ConflictAddAdd:
		return "add/add"
	case ConflictModifyDelete:
		return "modify/delete"
	case ConflictMultiSided:
		return "multi-sided"
	case ConflictExecutableMode:
		return "executable-mode"
	case ConflictUnsupported:
		return "unsupported"
	default:
		return fmt.Sprintf("ConflictKind(%d)", k)
	}
}

// ConflictHead 将不可变提交 ID 与当前编辑的逻辑变更配对。
type ConflictHead struct{ Commit, Change string }
type ConflictEntry struct {
	Path            string
	Manual          bool
	Kind            ConflictKind
	Added           []string
	Removed         []string
	HasExecMismatch bool
}

func (e ConflictEntry) DescribeConflict() string {
	return fmt.Sprintf("add=%s rem=%s", strings.Join(e.Added, ","), strings.Join(e.Removed, ","))
}

// ClassifyConflict 根据 JJ 的 added_values / removed_values 词项对文本冲突分类。
func ClassifyConflict(added, removed []string) (ConflictKind, bool) {
	var hasFile, hasExec bool
	for _, list := range [][]string{added, removed} {
		for _, tok := range list {
			switch tok {
			case "file":
				hasFile = true
			case "file+x":
				hasExec = true
			case "absent":
			default:
				return ConflictUnsupported, false
			}
		}
	}
	hasExecMismatch := hasFile && hasExec
	if len(added) == 2 {
		absentCount := 0
		for _, tok := range added {
			if tok == "absent" {
				absentCount++
			}
		}
		if absentCount == 1 {
			return ConflictModifyDelete, hasExecMismatch
		}
		if absentCount == 2 {
			return ConflictUnsupported, hasExecMismatch
		}
		allRemovedAbsent := true
		for _, tok := range removed {
			if tok != "absent" {
				allRemovedAbsent = false
				break
			}
		}
		if allRemovedAbsent {
			return ConflictAddAdd, hasExecMismatch
		}
		if len(removed) == 1 && removed[0] != "absent" {
			if hasExecMismatch {
				return ConflictExecutableMode, true
			}
			return ConflictTwoSided, false
		}
		return ConflictMultiSided, hasExecMismatch
	}
	if len(added) >= 3 {
		return ConflictMultiSided, hasExecMismatch
	}
	return ConflictUnsupported, hasExecMismatch
}

func parseConflictTerms(raw string) []string {
	if raw == "" {
		return nil
	}
	return strings.Split(raw, ",")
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
		added := parseConflictTerms(f[1])
		removed := parseConflictTerms(f[2])
		kind, hasExecMismatch := ClassifyConflict(added, removed)
		entries = append(entries, ConflictEntry{
			Path:            path,
			Manual:          kind != ConflictUnsupported,
			Kind:            kind,
			Added:           added,
			Removed:         removed,
			HasExecMismatch: hasExecMismatch,
		})
	}
	return entries, nil
}
// ConflictSnapshot 请求 JJ 返回完整的多方快照，不受用户磁盘冲突标记风格影响。
func (c *Client) ConflictSnapshot(ctx context.Context, id, path string) (string, error) {
	if !conflictID.MatchString(id) {
		return "", fmt.Errorf("expected full commit id")
	}
	r := c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: []string{"--config", `ui.conflict-marker-style="snapshot"`, "--config", `templates.file_show=""`, "file", "show", "--ignore-working-copy", "-r", id, "--", filesetPath(path)}})
	return r.Stdout, resultError("jj file show", r)
}

// ResolveConflictFile 将操作锁定到精确提交 ID，绝不作用于移动中的 @。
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
	args = append(args, "--", filesetPath(path))
	r := c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: args, Timeout: externalToolTimeout})
	return resultError("jj resolve", r)
}

// SetFileExecutable 设置或清除当前工作副本中路径的可执行位。
func (c *Client) SetFileExecutable(ctx context.Context, path string, executable bool) error {
	mode := "n"
	if executable {
		mode = "x"
	}
	r := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{"file", "chmod", mode, "--", filesetPath(path)},
	})
	return resultError("jj file chmod", r)
}
