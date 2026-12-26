package review

import (
	"context"
	"fmt"
	"strings"

	"jjgo/internal/jj"
)

// mergeGuardLimit 限制 CheckMerge 评估的候选修订上限。多请求一条修订以便检测截断，
// 避免静默丢弃阻塞项。
const mergeGuardLimit = 500

// CheckMerge 查询将 sourceRev 合并到 targetRev 时引入的非本人修订，
// 并返回所有未评审、待处理或已过期的项。
func CheckMerge(ctx context.Context, client *jj.Client, opID, targetRev, sourceRev string, store *Store, aliases []string) (MergeCheckResult, error) {
	targetRev = strings.TrimSpace(targetRev)
	sourceRev = strings.TrimSpace(sourceRev)
	if sourceRev == "" {
		return MergeCheckResult{}, nil
	}
	var revset string
	if targetRev != "" {
		// `::(x)` 表示 x 及其祖先，因此 `::(source) ~ ::(target)` 即 source 相对于 target
		// 引入的提交，即使 source 或 target 是复合 revset（如并集 `a | b`）也适用。
		revset = fmt.Sprintf("(::(%s) ~ ::(%s)) & ~mine()", sourceRev, targetRev)
	} else {
		revset = fmt.Sprintf("(::(%s)) & ~mine()", sourceRev)
	}
	revs, err := client.Log(ctx, opID, revset, mergeGuardLimit+1)
	if err != nil {
		return MergeCheckResult{}, err
	}
	truncated := len(revs) > mergeGuardLimit
	if truncated {
		revs = revs[:mergeGuardLimit]
	}
	res := CheckRevisions(revs, store, aliases)
	res.Truncated = truncated
	return res, nil
}

// CheckRevisions 根据 store 和 SelfEmailAliases 评估候选修订。
func CheckRevisions(revs []jj.Revision, store *Store, aliases []string) MergeCheckResult {
	var res MergeCheckResult
	for _, rev := range revs {
		var recPtr *Record
		if store != nil {
			if rec, ok := store.Get(rev.ChangeID); ok {
				recPtr = &rec
			}
		}
		isOther, eff := Evaluate(rev, recPtr, aliases)
		if !isOther || eff == EffectiveConfirmed {
			continue
		}
		res.Issues = append(res.Issues, MergeIssue{
			Revision:  rev,
			Effective: eff,
			Record:    recPtr,
		})
		switch eff {
		case EffectivePending:
			res.PendingCount++
		case EffectiveStale:
			res.StaleCount++
		default:
			res.UnreviewedCount++
		}
	}
	return res
}
