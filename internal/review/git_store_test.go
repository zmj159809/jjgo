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

func TestMigrateLegacyStorePreservesNewerGitReview(t *testing.T) {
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

	// A failed write must not publish an unpersisted state to the UI or ref.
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
