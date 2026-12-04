package jj

import (
	"encoding/json"
	"fmt"
	"strings"
)

// RepoKind identifies whether a directory is a JJ repo, plain Git repo, or neither.
type RepoKind uint8

const (
	RepoKindNone RepoKind = iota
	RepoKindJJ
	RepoKindGit
)

// FileStatus represents how a file changed in a revision.
type FileStatus string

const (
	FileAdded    FileStatus = "A"
	FileModified FileStatus = "M"
	FileDeleted  FileStatus = "D"
	FileRenamed  FileStatus = "R"
	FileCopied   FileStatus = "C"
	FileUnknown  FileStatus = "?"
)

// RefList unmarshals jj JSON reference arrays whether jj emits plain strings or ref objects.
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

// Revision describes one Jujutsu commit/change parsed from jj log JSONL.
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

// DisplayChangeID returns an 8-character Change ID with /offset appended when divergent.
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

// ShortCommitID returns an 8-character Commit ID prefix.
func (r Revision) ShortCommitID() string {
	if len(r.CommitID) > 8 {
		return r.CommitID[:8]
	}
	return r.CommitID
}

// Summary returns the first non-empty line of the revision description.
func (r Revision) Summary() string {
	for _, line := range strings.Split(r.Description, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// ChangedFile describes a modified path in a revision.
type ChangedFile struct {
	Path    string
	OldPath string
	Status  FileStatus
	Added   int
	Deleted int
	Binary  bool
}

// DiffResult holds the output of a single-file git diff query.
type DiffResult struct {
	Path      string
	Patch     string
	SizeBytes int
	Truncated bool
	Binary    bool
}

// Bookmark represents a local or remote Jujutsu bookmark parsed from jj bookmark list.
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

// IsRemote reports whether this bookmark belongs to a remote.
func (b Bookmark) IsRemote() bool {
	return b.Remote != ""
}

// FullName returns name or name@remote for remote bookmarks.
func (b Bookmark) FullName() string {
	if b.Remote != "" {
		return b.Name + "@" + b.Remote
	}
	return b.Name
}

// TargetSummary returns the first non-empty line of the target revision description.
func (b Bookmark) TargetSummary() string {
	for _, line := range strings.Split(b.TargetDescription, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// ShortChangeID returns an 8-character target Change ID prefix.
func (b Bookmark) ShortChangeID() string {
	if len(b.TargetChangeID) > 8 {
		return b.TargetChangeID[:8]
	}
	return b.TargetChangeID
}

// Tag represents a local or remote Jujutsu tag parsed from jj tag list.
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

// IsRemote reports whether this tag belongs to a remote.
func (t Tag) IsRemote() bool {
	return t.Remote != ""
}

// FullName returns name or name@remote for remote tags.
func (t Tag) FullName() string {
	if t.Remote != "" {
		return t.Name + "@" + t.Remote
	}
	return t.Name
}

// Workspace represents a Jujutsu workspace parsed from jj workspace list.
type Workspace struct {
	Name              string `json:"name"`
	Current           bool   `json:"current"`
	Root              string `json:"root"`
	TargetCommitID    string `json:"target_commit_id"`
	TargetChangeID    string `json:"target_change_id"`
	TargetDescription string `json:"target_description"`
}

// ShortChangeID returns an 8-character target Change ID prefix.
func (w Workspace) ShortChangeID() string {
	if len(w.TargetChangeID) > 8 {
		return w.TargetChangeID[:8]
	}
	return w.TargetChangeID
}

// TargetSummary returns the first non-empty line of the target revision description.
func (w Workspace) TargetSummary() string {
	for _, line := range strings.Split(w.TargetDescription, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// Remote represents a configured Git remote.
type Remote struct {
	Name string
	URL  string
}

// Operation represents one repository operation entry from jj op log.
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

// ShortID returns IDShort or an 8/12-character prefix of ID.
func (o Operation) ShortID() string {
	if o.IDShort != "" {
		return o.IDShort
	}
	if len(o.ID) > 12 {
		return o.ID[:12]
	}
	return o.ID
}

// SquashOptions configures jj squash.
type SquashOptions struct {
	FromCommitID   string
	IntoCommitID   string
	Paths          []string
	Message        string
	UseDestMessage bool
	KeepEmptied    bool
}

// SplitOptions configures non-interactive file-based jj split.
type SplitOptions struct {
	CommitID     string
	Paths        []string
	Message      string
	Parallel     bool
	Onto         string
	InsertAfter  string
	InsertBefore string
}

// RebaseOptions configures jj rebase.
type RebaseOptions struct {
	Mode            string // "revision", "source", "branch"
	TargetCommitID  string
	DestMode        string // "onto", "after", "before"
	DestRev         string
	SkipEmptied     bool
	SimplifyParents bool
}

// GitPushOptions configures jj git push and dry-run previews.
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

// FileContentResult holds raw file bytes retrieved at a specific revision via jj file show.
type FileContentResult struct {
	Path      string
	Data      []byte
	SizeBytes int
	Truncated bool
	Missing   bool
}
