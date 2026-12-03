package review

import (
	"context"
	"fmt"
	"strings"

	"jjgo/internal/jj"
)

// mergeGuardLimit caps how many candidate revisions CheckMerge evaluates. One extra revision is
// requested so truncation can be detected rather than silently dropping blocking items.
const mergeGuardLimit = 500

// CheckMerge queries non-self revisions introduced by merging sourceRev into targetRev
// and returns any unreviewed, pending, or stale items.
func CheckMerge(ctx context.Context, client *jj.Client, opID, targetRev, sourceRev string, store *Store, aliases []string) (MergeCheckResult, error) {
	targetRev = strings.TrimSpace(targetRev)
	sourceRev = strings.TrimSpace(sourceRev)
	if sourceRev == "" {
		return MergeCheckResult{}, nil
	}
	var revset string
	if targetRev != "" {
		// `::x` is x and its ancestors, so `::source ~ ::target` is the commits source introduces
		// relative to target (i.e. `target..source`). A bare `source ~ ::target` would only inspect
		// the source tip and miss unreviewed ancestors on the incoming branch.
		revset = fmt.Sprintf("(::%s ~ ::%s) & ~mine()", sourceRev, targetRev)
	} else {
		revset = fmt.Sprintf("(::%s) & ~mine()", sourceRev)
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

// CheckRevisions evaluates candidate revisions against store and SelfEmailAliases.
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
