package review

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// MigrateLegacyStore imports the old app-local JSON and archives it after Git
// accepts the records. Repeated imports are idempotent: Git's same-reviewer
// record wins when its timestamp is equal or newer.
func MigrateLegacyStore(ctx context.Context, backend *GitRefBackend, reviewsDir, repoPath string) error {
	if strings.TrimSpace(reviewsDir) == "" {
		return nil
	}
	store, err := LoadStore(reviewsDir, repoPath)
	if err != nil {
		return err
	}
	records := store.Records()
	for _, rec := range records {
		if !isSafeID(rec.ChangeID) {
			return fmt.Errorf("invalid change ID in legacy review store %q: %q", StorePath(reviewsDir, repoPath), rec.ChangeID)
		}
	}
	if len(records) == 0 {
		return nil
	}
	if backend.GitDir() == "" {
		return errors.New("Git review storage is unavailable")
	}
	if err := backend.UpsertRecords(ctx, records); err != nil {
		return fmt.Errorf("import review store %q: %w", StorePath(reviewsDir, repoPath), err)
	}
	// Move the JSON out of the active filename only once Git has accepted it.
	// Preserve an earlier backup if an old app later recreates the JSON.
	path := StorePath(reviewsDir, repoPath)
	if store.legacyPath != "" {
		path = store.legacyPath
	}
	backup := path + ".migrated"
	if _, err := os.Lstat(backup); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("check review backup %q: %w", backup, err)
	}
	if err := os.Rename(path, backup); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("archive legacy review store %q: %w", path, err)
	}
	return nil
}

// EditGitRecords evaluates an edit against a fresh Git snapshot and persists
// only the modified records. The caller never observes uncommitted edits.
// Run this off the UI thread.
func EditGitRecords(ctx context.Context, backend *GitRefBackend, edit func(*Store) error) ([]Record, error) {
	if backend.GitDir() == "" {
		return nil, errors.New("Git review storage is unavailable")
	}
	loaded, err := backend.LoadAll(ctx)
	if err != nil {
		return nil, err
	}
	store := EmptyStore(filepath.Dir(backend.GitDir()))
	_, _ = store.MergeRecords(loaded)
	var changed []Record
	store.SetOnChange(func(records []Record) { changed = append(changed, records...) })
	if err := edit(store); err != nil {
		return nil, err
	}
	for _, rec := range changed {
		if !isSafeID(rec.ChangeID) {
			return nil, fmt.Errorf("invalid review change ID: %q", rec.ChangeID)
		}
	}
	if err := backend.UpsertRecords(ctx, changed); err != nil {
		return nil, err
	}
	// Read back persisted truth (a concurrent writer may have a newer record).
	return backend.LoadAll(ctx)
}
