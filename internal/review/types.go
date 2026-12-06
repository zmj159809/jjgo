package review

import (
	"strings"
	"time"

	"jjgo/internal/jj"
)

// Status is the stored review state of a non-self change.
type Status string

const (
	StatusUnreviewed Status = "unreviewed"
	StatusConfirmed  Status = "confirmed"
	StatusPending    Status = "pending"
)

// EffectiveStatus includes the derived Stale state when a confirmed change's CommitID updates.
type EffectiveStatus string

const (
	EffectiveUnreviewed EffectiveStatus = "unreviewed"
	EffectiveConfirmed  EffectiveStatus = "confirmed"
	EffectivePending    EffectiveStatus = "pending"
	EffectiveStale      EffectiveStatus = "stale"
)

// Record stores per-ChangeID review metadata isolated from the repository working tree.
type Record struct {
	ChangeID         string            `json:"change_id"`
	ReviewedCommitID string            `json:"reviewed_commit_id"`
	// ContentFingerprint is a hash of the reviewed change's content (jj diff vs parents).
	// When present it is preferred over ReviewedCommitID for stale detection, so pure rebases
	// and description-only edits no longer invalidate a confirmation. Empty for legacy records,
	// in which case stale detection falls back to CommitID comparison.
	ContentFingerprint string            `json:"content_fingerprint,omitempty"`
	Status             Status            `json:"status"`
	Note               string            `json:"note"`
	ReviewedFiles      map[string]bool   `json:"reviewed_files,omitempty"`
	FileNotes          map[string]string `json:"file_notes,omitempty"`
	Reviewer           string            `json:"reviewer"`
	UpdatedAt          time.Time         `json:"updated_at"`
}

// MergeIssue describes one non-self revision that requires attention before merging.
type MergeIssue struct {
	Revision  jj.Revision
	Effective EffectiveStatus
	Record    *Record
}

// MergeCheckResult summarizes MergeGuard evaluation across candidate incoming revisions.
type MergeCheckResult struct {
	Issues          []MergeIssue
	UnreviewedCount int
	PendingCount    int
	StaleCount      int
	// Truncated is true when the candidate set exceeded the guard's revision limit, so the
	// result may miss blocking issues beyond the limit.
	Truncated bool
}

// HasBlocking reports whether any non-self revision is unreviewed, pending, or stale,
// or whether the candidate scan was truncated and may have missed blocking revisions.
func (r MergeCheckResult) HasBlocking() bool {
	return len(r.Issues) > 0 || r.Truncated
}

// IsSelf reports whether rev is authored by the current user (via jj mine() or configured SelfEmailAliases).
func IsSelf(rev jj.Revision, aliases []string) bool {
	if rev.Root || rev.Mine {
		return true
	}
	email := strings.ToLower(strings.TrimSpace(rev.AuthorEmail))
	if email == "" {
		return false
	}
	for _, alias := range aliases {
		if strings.ToLower(strings.TrimSpace(alias)) == email {
			return true
		}
	}
	return false
}

// Evaluate determines whether rev is a non-self change and computes its EffectiveStatus.
func Evaluate(rev jj.Revision, rec *Record, aliases []string) (bool, EffectiveStatus) {
	if IsSelf(rev, aliases) {
		return false, ""
	}
	if rec == nil {
		return true, EffectiveUnreviewed
	}
	switch rec.Status {
	case StatusConfirmed:
		if rec.ContentFingerprint != "" && rev.ContentFingerprint != "" {
			if rec.ContentFingerprint != rev.ContentFingerprint {
				return true, EffectiveStale
			}
			return true, EffectiveConfirmed
		}
		// Legacy records without a content fingerprint fall back to CommitID comparison.
		// Require a non-empty ReviewedCommitID matching rev.CommitID so an unbound record
		// with neither fingerprint nor commit binding cannot confirm arbitrary revisions.
		if rec.ReviewedCommitID == "" || rec.ReviewedCommitID != rev.CommitID {
			return true, EffectiveStale
		}
		return true, EffectiveConfirmed
	case StatusPending:
		return true, EffectivePending
	default:
		return true, EffectiveUnreviewed
	}
}
