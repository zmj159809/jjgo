package review

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"jjgo/internal/jj"
)

func TestMigrateLegacyStorePreservesNewerGitReview_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	gitDir := t.TempDir()
	if out, err := exec.Command("git", "init", "--bare", gitDir).CombinedOutput(); err != nil {
		t.Fatalf("init: %v (%s)", err, out)
	}
	ctx := context.Background()
	backend := NewGitRefBackend(gitDir, 0)
	legacyDir, repoPath := t.TempDir(), t.TempDir()
	legacy, err := LoadStore(legacyDir, repoPath)
	if err != nil {
		t.Fatal(err)
	}
	rev := jj.Revision{ChangeID: "abcde", CommitID: "deadbeef"}
	if err := legacy.SetStatus(rev, StatusPending, "me@example.com"); err != nil {
		t.Fatal(err)
	}
	newer, _ := legacy.Get(rev.ChangeID)
	newer.Status = StatusConfirmed
	newer.UpdatedAt = newer.UpdatedAt.Add(time.Hour)
	if err := backend.UpsertRecords(ctx, []Record{newer}); err != nil {
		t.Fatal(err)
	}
	path := StorePath(legacyDir, repoPath)
	if err := MigrateLegacyStore(ctx, backend, legacyDir, repoPath); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("legacy JSON not archived: %v", err)
	}
	if _, err := os.Stat(path + ".migrated"); err != nil {
		t.Fatal(err)
	}
	if err := MigrateLegacyStore(ctx, backend, legacyDir, repoPath); err != nil {
		t.Fatal(err)
	}
	if records, err := backend.LoadAll(ctx); err != nil || len(records) != 1 || records[0].Status != StatusConfirmed {
		t.Fatalf("migration changed newer review: %v, %v", records, err)
	}

	// 写入失败时不得将未持久化的状态暴露给 UI 或引用。
	lockPath := filepath.Join(gitDir, filepath.FromSlash(ReviewRef+".lock"))
	if err := os.WriteFile(lockPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if records, err := EditGitRecords(ctx, backend, func(store *Store) error {
		return store.SetNote(rev, "must not be saved", "other@example.com")
	}); err == nil || records != nil {
		t.Fatalf("edit without a writable ref should fail: %v, %v", records, err)
	}
	if records, err := backend.LoadAll(ctx); err != nil || len(records) != 1 || records[0].Note != "" {
		t.Fatalf("failed edit changed stored reviews: %v, %v", records, err)
	}
}

func TestEditGitRecordsIsolatesPerReviewerState_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	ctx := context.Background()
	backend := newBareReviewBackend(t)

	rev := jj.Revision{
		ChangeID:           "chg1",
		CommitID:           "commit1",
		ContentFingerprint: "fp1",
	}
	t1 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 1, 11, 0, 0, 0, time.UTC)

	aliceInitial := Record{
		ChangeID:           rev.ChangeID,
		ReviewedCommitID:   rev.CommitID,
		ContentFingerprint: rev.ContentFingerprint,
		Status:             StatusPending,
		Note:               "alice initial note",
		ReviewedFiles:      map[string]bool{"alice.go": true},
		Reviewer:           "alice@example.com",
		UpdatedAt:          t1,
	}
	bobInitial := Record{
		ChangeID:           rev.ChangeID,
		ReviewedCommitID:   rev.CommitID,
		ContentFingerprint: rev.ContentFingerprint,
		Status:             StatusConfirmed,
		Note:               "bob confirmed note",
		ReviewedFiles:      map[string]bool{"bob.go": true},
		Reviewer:           "bob@example.com",
		UpdatedAt:          t2,
	}
	if err := backend.UpsertRecords(ctx, []Record{aliceInitial, bobInitial}); err != nil {
		t.Fatalf("seed records: %v", err)
	}

	findByReviewer := func(recs []Record) map[string]Record {
		out := make(map[string]Record, len(recs))
		for _, r := range recs {
			if r.ChangeID == rev.ChangeID {
				out[r.Reviewer] = r
			}
		}
		return out
	}

	// Bob 已存在更新的 Confirmed 记录后，Alice 通过 EditGitRecords 更新备注。
	// Alice 必须保留自己的 Pending 状态和文件列表，不得继承 Bob 的 Confirmed 状态或文件。
	afterNote, err := EditGitRecords(ctx, backend, func(store *Store) error {
		return store.SetNote(rev, "alice updated note", "alice@example.com")
	})
	if err != nil {
		t.Fatalf("EditGitRecords SetNote: %v", err)
	}
	byRev := findByReviewer(afterNote)
	alice := byRev["alice@example.com"]
	bob := byRev["bob@example.com"]
	if alice.Status != StatusPending || alice.Note != "alice updated note" {
		t.Fatalf("alice record corrupted after SetNote: %+v", alice)
	}
	if len(alice.ReviewedFiles) != 1 || !alice.ReviewedFiles["alice.go"] || alice.ReviewedFiles["bob.go"] {
		t.Fatalf("alice files corrupted after SetNote: %+v", alice.ReviewedFiles)
	}
	if bob.Status != StatusConfirmed || bob.Note != "bob confirmed note" || len(bob.ReviewedFiles) != 1 || !bob.ReviewedFiles["bob.go"] {
		t.Fatalf("bob record changed by alice SetNote: %+v", bob)
	}

	// Alice 通过 EditGitRecords 切换已审文件：仍保留其 Pending 状态与备注，
	// 不得继承 Bob 的文件或 Confirmed 状态。
	afterFile, err := EditGitRecords(ctx, backend, func(store *Store) error {
		return store.SetFileReviewed(rev, "shared.go", "alice@example.com", true)
	})
	if err != nil {
		t.Fatalf("EditGitRecords SetFileReviewed: %v", err)
	}
	byRev = findByReviewer(afterFile)
	alice = byRev["alice@example.com"]
	bob = byRev["bob@example.com"]
	if alice.Status != StatusPending || alice.Note != "alice updated note" {
		t.Fatalf("alice record corrupted after SetFileReviewed: %+v", alice)
	}
	if len(alice.ReviewedFiles) != 2 || !alice.ReviewedFiles["alice.go"] || !alice.ReviewedFiles["shared.go"] || alice.ReviewedFiles["bob.go"] {
		t.Fatalf("alice files unexpected after SetFileReviewed: %+v", alice.ReviewedFiles)
	}
	if bob.Status != StatusConfirmed || bob.Note != "bob confirmed note" || len(bob.ReviewedFiles) != 1 || !bob.ReviewedFiles["bob.go"] {
		t.Fatalf("bob record changed by alice SetFileReviewed: %+v", bob)
	}

	// 没有历史记录的新评审人（Charlie）调用 SetFileReviewed 时从 StatusUnreviewed 开始，
	// 不得继承 Alice 或 Bob 的字段。
	afterCharlie, err := EditGitRecords(ctx, backend, func(store *Store) error {
		return store.SetFileReviewed(rev, "charlie.go", "charlie@example.com", true)
	})
	if err != nil {
		t.Fatalf("EditGitRecords charlie SetFileReviewed: %v", err)
	}
	byRev = findByReviewer(afterCharlie)
	charlie := byRev["charlie@example.com"]
	if charlie.Status != StatusUnreviewed || charlie.Note != "" || len(charlie.ReviewedFiles) != 1 || !charlie.ReviewedFiles["charlie.go"] {
		t.Fatalf("new reviewer inherited another reviewer's record: %+v", charlie)
	}
	if byRev["bob@example.com"].Status != StatusConfirmed || byRev["alice@example.com"].Status != StatusPending {
		t.Fatalf("existing reviewers disturbed by charlie edit: %+v", byRev)
	}
}
