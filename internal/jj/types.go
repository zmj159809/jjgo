package jj

import (
	"encoding/json"
	"fmt"
	"strings"
)

// RepoKind 标识目录是 JJ 仓库、普通 Git 仓库还是非仓库。
type RepoKind uint8

const (
	RepoKindNone RepoKind = iota
	RepoKindJJ
	RepoKindGit
)

// FileStatus 表示文件在某个修订中的变更类型。
type FileStatus string

const (
	FileAdded    FileStatus = "A"
	FileModified FileStatus = "M"
	FileDeleted  FileStatus = "D"
	FileRenamed  FileStatus = "R"
	FileCopied   FileStatus = "C"
	FileUnknown  FileStatus = "?"
)

// RefList 兼容解析 jj 输出的 JSON 引用数组（纯字符串或引用对象）。
type RefList []string

func (r *RefList) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*r = nil
		return nil
	}
	var raw []json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		var s string
		if err := json.Unmarshal(item, &s); err == nil {
			if s != "" {
				out = append(out, s)
			}
			continue
		}
		var obj struct {
			Name   string `json:"name"`
			Remote string `json:"remote"`
		}
		if err := json.Unmarshal(item, &obj); err == nil && obj.Name != "" {
			if obj.Remote != "" {
				out = append(out, obj.Name+"@"+obj.Remote)
			} else {
				out = append(out, obj.Name)
			}
		}
	}
	*r = out
	return nil
}

// Revision 描述从 jj log JSONL 解析出的一条 Jujutsu 提交/变更。
type Revision struct {
	ChangeID           string   `json:"change_id"`
	ChangeIDShort      string   `json:"change_id_short"`
	ChangeOffset       int      `json:"change_offset"`
	CommitID           string   `json:"commit_id"`
	CommitIDShort      string   `json:"commit_id_short"`
	ContentFingerprint string   `json:"content_fingerprint"`
	Parents            []string `json:"parents"`
	Description        string   `json:"description"`
	AuthorName         string   `json:"author_name"`
	AuthorEmail        string   `json:"author_email"`
	AuthorTime         string   `json:"author_time"`
	Mine               bool     `json:"mine"`
	CurrentWorkingCopy bool     `json:"current_working_copy"`
	WorkingCopies      RefList  `json:"working_copies"`
	Empty              bool     `json:"empty"`
	Conflict           bool     `json:"conflict"`
	Immutable          bool     `json:"immutable"`
	Divergent          bool     `json:"divergent"`
	Root               bool     `json:"root"`
	LocalBookmarks     RefList  `json:"local_bookmarks"`
	RemoteBookmarks    RefList  `json:"remote_bookmarks"`
	Tags               RefList  `json:"tags"`
}

// DisplayChangeID 返回 8 字符 Change ID，分叉时附加 /offset。
func (r Revision) DisplayChangeID() string {
	id := r.ChangeID
	if len(id) > 8 {
		id = id[:8]
	}
	if id == "" {
		id = r.ChangeIDShort
	}
	if r.Divergent {
		return fmt.Sprintf("%s/%d", id, r.ChangeOffset)
	}
	return id
}

// ShortCommitID 返回 8 字符 Commit ID 前缀。
func (r Revision) ShortCommitID() string {
	if len(r.CommitID) > 8 {
		return r.CommitID[:8]
	}
	return r.CommitID
}

// Summary 返回修订描述中的第一条非空行。
func (r Revision) Summary() string {
	for _, line := range strings.Split(r.Description, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// ChangedFile 描述修订中的一个变更路径。
type ChangedFile struct {
	Path    string
	OldPath string
	Status  FileStatus
	Added   int
	Deleted int
	Binary  bool
}

// DiffResult 保存单文件 git diff 查询的输出。
type DiffResult struct {
	Path      string
	Patch     string
	SizeBytes int
	Truncated bool
	Binary    bool
}

// Bookmark 表示从 jj bookmark list 解析出的本地或远端 Jujutsu 书签。
type Bookmark struct {
	Name              string `json:"name"`
	Remote            string `json:"remote"`
	Present           bool   `json:"present"`
	Conflict          bool   `json:"conflict"`
	Tracked           bool   `json:"tracked"`
	Synced            bool   `json:"synced"`
	TargetCommitID    string `json:"target_commit_id"`
	TargetChangeID    string `json:"target_change_id"`
	TargetDescription string `json:"target_description"`
}

// IsRemote 报告该书签是否属于远端。
func (b Bookmark) IsRemote() bool {
	return b.Remote != ""
}

// FullName 返回 name，远端书签则返回 name@remote。
func (b Bookmark) FullName() string {
	if b.Remote != "" {
		return b.Name + "@" + b.Remote
	}
	return b.Name
}

// TargetSummary 返回目标修订描述中的第一条非空行。
func (b Bookmark) TargetSummary() string {
	for _, line := range strings.Split(b.TargetDescription, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// ShortChangeID 返回 8 字符目标 Change ID 前缀。
func (b Bookmark) ShortChangeID() string {
	if len(b.TargetChangeID) > 8 {
		return b.TargetChangeID[:8]
	}
	return b.TargetChangeID
}

// Tag 表示从 jj tag list 解析出的本地或远端 Jujutsu 标签。
type Tag struct {
	Name           string `json:"name"`
	Remote         string `json:"remote"`
	Present        bool   `json:"present"`
	Conflict       bool   `json:"conflict"`
	Tracked        bool   `json:"tracked"`
	Synced         bool   `json:"synced"`
	TargetCommitID string `json:"target_commit_id"`
	TargetChangeID string `json:"target_change_id"`
}

// IsRemote 报告该标签是否属于远端。
func (t Tag) IsRemote() bool {
	return t.Remote != ""
}

// FullName 返回 name，远端标签则返回 name@remote。
func (t Tag) FullName() string {
	if t.Remote != "" {
		return t.Name + "@" + t.Remote
	}
	return t.Name
}

// Workspace 表示从 jj workspace list 解析出的 Jujutsu 工作区。
type Workspace struct {
	Name              string `json:"name"`
	Current           bool   `json:"current"`
	Root              string `json:"root"`
	TargetCommitID    string `json:"target_commit_id"`
	TargetChangeID    string `json:"target_change_id"`
	TargetDescription string `json:"target_description"`
}

// ShortChangeID 返回 8 字符目标 Change ID 前缀。
func (w Workspace) ShortChangeID() string {
	if len(w.TargetChangeID) > 8 {
		return w.TargetChangeID[:8]
	}
	return w.TargetChangeID
}

// TargetSummary 返回目标修订描述中的第一条非空行。
func (w Workspace) TargetSummary() string {
	for _, line := range strings.Split(w.TargetDescription, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// Remote 表示已配置的 Git 远端。
type Remote struct {
	Name string
	URL  string
}

// Operation 表示从 jj op log 读取的一条仓库操作记录。
type Operation struct {
	ID            string `json:"id"`
	IDShort       string `json:"id_short"`
	Current       bool   `json:"current"`
	Root          bool   `json:"root"`
	Snapshot      bool   `json:"snapshot"`
	Description   string `json:"description"`
	User          string `json:"user"`
	Time          string `json:"time"`
	Duration      string `json:"duration"`
	WorkspaceName string `json:"workspace_name"`
}

// ShortID 返回 IDShort 或 ID 的 8/12 字符前缀。
func (o Operation) ShortID() string {
	if o.IDShort != "" {
		return o.IDShort
	}
	if len(o.ID) > 12 {
		return o.ID[:12]
	}
	return o.ID
}

// SquashOptions 配置 jj squash。
type SquashOptions struct {
	FromCommitID   string
	IntoCommitID   string
	Paths          []string
	Message        string
	UseDestMessage bool
	KeepEmptied    bool
}

// SplitOptions 配置非交互式按文件拆分的 jj split。
type SplitOptions struct {
	CommitID     string
	Paths        []string
	Message      string
	Parallel     bool
	Onto         string
	InsertAfter  string
	InsertBefore string
}

// RebaseOptions 配置 jj rebase。
type RebaseOptions struct {
	Mode            string // "revision", "source", "branch"
	TargetCommitID  string
	DestMode        string // "onto", "after", "before"
	DestRev         string
	SkipEmptied     bool
	SimplifyParents bool
}

// GitPushOptions 配置 jj git push 及 dry-run 预览。
type GitPushOptions struct {
	Remote                string
	Bookmarks             []string
	Tags                  []string
	All                   bool
	Tracked               bool
	Deleted               bool
	AllowEmptyDescription bool
	AllowPrivate          bool
	AllowConflicts        bool
	DryRun                bool
}

// FileContentResult 保存通过 jj file show 在指定修订获取的原始文件字节。
type FileContentResult struct {
	Path      string
	Data      []byte
	SizeBytes int
	Truncated bool
	Missing   bool
}
