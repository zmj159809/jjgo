package review

import (
	"strings"
	"time"

	"jjgo/internal/jj"
)

// Status 表示非本人变更的已持久化评审状态。
type Status string

const (
	StatusUnreviewed Status = "unreviewed"
	StatusConfirmed  Status = "confirmed"
	StatusPending    Status = "pending"
)

// EffectiveStatus 包含已确认变更的 CommitID 更新后派生出的 Stale 状态。
type EffectiveStatus string

const (
	EffectiveUnreviewed EffectiveStatus = "unreviewed"
	EffectiveConfirmed  EffectiveStatus = "confirmed"
	EffectivePending    EffectiveStatus = "pending"
	EffectiveStale      EffectiveStatus = "stale"
)

// Record 按 ChangeID 存储与仓库工作树隔离的评审元数据。
type Record struct {
	ChangeID         string            `json:"change_id"`
	ReviewedCommitID string            `json:"reviewed_commit_id"`
	// ContentFingerprint 是被评审变更内容的哈希（相对父提交的 jj diff）。
	// 存在时优先于 ReviewedCommitID 用于过期检测，因此纯 rebase 和仅改描述的编辑
	// 不会再使确认失效。旧版记录为空，此时回退到 CommitID 比较。
	ContentFingerprint string            `json:"content_fingerprint,omitempty"`
	Status             Status            `json:"status"`
	Note               string            `json:"note"`
	ReviewedFiles      map[string]bool   `json:"reviewed_files,omitempty"`
	FileNotes          map[string]string `json:"file_notes,omitempty"`
	Reviewer           string            `json:"reviewer"`
	UpdatedAt          time.Time         `json:"updated_at"`
}

// MergeIssue 描述一条在合并前需要关注的非本人修订。
type MergeIssue struct {
	Revision  jj.Revision
	Effective EffectiveStatus
	Record    *Record
}

// MergeCheckResult 汇总 MergeGuard 对候选传入修订的评估结果。
type MergeCheckResult struct {
	Issues          []MergeIssue
	UnreviewedCount int
	PendingCount    int
	StaleCount      int
	// Truncated 为 true 表示候选集超出了守卫的修订上限，结果可能遗漏上限之外的阻塞项。
	Truncated bool
}

// HasBlocking 报告是否存在未评审、待处理或已过期的非本人修订，
// 或候选扫描是否因截断而可能遗漏阻塞项。
func (r MergeCheckResult) HasBlocking() bool {
	return len(r.Issues) > 0 || r.Truncated
}

// Evaluate 判断 rev 是否为非本人变更，并计算其 EffectiveStatus。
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
		// 不含内容指纹的旧版记录回退到 CommitID 比较。
		// 要求非空 ReviewedCommitID 与 rev.CommitID 匹配，避免既无指纹又无提交绑定的
		// 记录意外确认任意修订。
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

// IsSelf 报告 rev 是否由当前用户撰写（通过 jj mine() 或配置的 SelfEmailAliases 判断）。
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
