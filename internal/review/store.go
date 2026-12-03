package review

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"jjgo/internal/jj"
)

type storeFile struct {
	RepoPath string            `json:"repo_path"`
	Records  map[string]Record `json:"records"`
}

// Store manages per-repository review records persisted outside the repository directory.
type Store struct {
	mu       sync.RWMutex
	path     string
	repoPath string
	records  map[string]Record
	onChange func([]Record)
}

// SetOnChange registers a callback invoked after local review mutations persist.
func (s *Store) SetOnChange(fn func([]Record)) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.onChange = fn
	s.mu.Unlock()
}

// MergeRecords merges incoming review records into Store using latest UpdatedAt precedence.
func (s *Store) MergeRecords(incoming []Record) (bool, error) {
	if s == nil || len(incoming) == 0 {
		return false, nil
	}
	s.mu.Lock()
	changed := false
	for _, rec := range incoming {
		if rec.ChangeID == "" {
			continue
		}
		existing, ok := s.records[rec.ChangeID]
		if !ok || rec.UpdatedAt.After(existing.UpdatedAt) {
			s.records[rec.ChangeID] = cloneRecord(rec)
			changed = true
		}
	}
	var err error
	if changed {
		err = s.saveLocked()
	}
	s.mu.Unlock()
	return changed, err
}

// StorePath computes the deterministic JSON store path for repoPath inside reviewsDir.
func StorePath(reviewsDir, repoPath string) string {
	clean := filepath.Clean(repoPath)
	norm := strings.ToLower(filepath.ToSlash(clean))
	sum := sha256.Sum256([]byte(norm))
	return filepath.Join(reviewsDir, hex.EncodeToString(sum[:8])+".json")
}

// LoadStore loads (or initializes an empty) review Store for repoPath.
func LoadStore(reviewsDir, repoPath string) (*Store, error) {
	cleanRepo := filepath.Clean(repoPath)
	var filePath string
	if strings.TrimSpace(reviewsDir) != "" {
		filePath = StorePath(reviewsDir, cleanRepo)
	}
	s := &Store{
		path:     filePath,
		repoPath: cleanRepo,
		records:  make(map[string]Record),
	}
	if filePath == "" {
		return s, nil
	}

	raw, err := os.ReadFile(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s, nil
		}
		return nil, fmt.Errorf("read review store %q: %w", filePath, err)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return s, nil
	}

	var parsed storeFile
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("parse review store %q: %w", filePath, err)
	}
	if parsed.Records != nil {
		s.records = parsed.Records
	}
	return s, nil
}

// EmptyStore returns an in-memory Store with no persistence path, used when the on-disk store
// cannot be loaded (e.g. corrupted JSON) so review features stay available without silently
// overwriting the damaged file.
func EmptyStore(repoPath string) *Store {
	return &Store{
		repoPath: filepath.Clean(repoPath),
		records:  make(map[string]Record),
	}
}

// Records returns a defensive snapshot of the store, including reviews outside the current log view.
func (s *Store) Records() []Record {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return recordsFromMap(s.records)
}

// Get returns a defensive copy of the Record for changeID if present.
func (s *Store) Get(changeID string) (Record, bool) {
	if s == nil || changeID == "" {
		return Record{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.records[changeID]
	if !ok {
		return Record{}, false
	}
	return cloneRecord(rec), true
}

// SetStatus updates the review status for rev, recording its current CommitID and content snapshots.
func (s *Store) SetStatus(rev jj.Revision, status Status, reviewer string) error {
	if s == nil || rev.ChangeID == "" {
		return nil
	}
	s.mu.Lock()
	rec := s.records[rev.ChangeID]
	rec.ChangeID = rev.ChangeID
	rec.ReviewedCommitID = rev.CommitID
	if rev.ContentFingerprint != "" {
		rec.ContentFingerprint = rev.ContentFingerprint
	}
	rec.Status = status
	rec.Reviewer = reviewer
	rec.UpdatedAt = time.Now().UTC()
	s.records[rev.ChangeID] = rec
	err := s.saveLocked()
	cb := s.onChange
	saved := cloneRecord(rec)
	s.mu.Unlock()
	if err == nil && cb != nil {
		cb([]Record{saved})
	}
	return err
}

// SetNote updates the multi-line review note for rev and attributes it to reviewer.
func (s *Store) SetNote(rev jj.Revision, note, reviewer string) error {
	if s == nil || rev.ChangeID == "" {
		return nil
	}
	s.mu.Lock()
	rec := s.records[rev.ChangeID]
	rec.ChangeID = rev.ChangeID
	if rec.Status == "" {
		rec.Status = StatusUnreviewed
	}
	// Only snapshot the revision when creating the record. Re-saving a note on an
	// already-reviewed record must not silently clear a stale state.
	if rec.ReviewedCommitID == "" {
		rec.ReviewedCommitID = rev.CommitID
		if rev.ContentFingerprint != "" {
			rec.ContentFingerprint = rev.ContentFingerprint
		}
	}
	rec.Note = note
	rec.Reviewer = reviewer
	rec.UpdatedAt = time.Now().UTC()
	s.records[rev.ChangeID] = rec
	err := s.saveLocked()
	cb := s.onChange
	saved := cloneRecord(rec)
	s.mu.Unlock()
	if err == nil && cb != nil {
		cb([]Record{saved})
	}
	return err
}

// SetFileReviewed toggles the per-file reviewed flag for filePath in rev and attributes it to reviewer.
func (s *Store) SetFileReviewed(rev jj.Revision, filePath, reviewer string, reviewed bool) error {
	if s == nil || rev.ChangeID == "" || filePath == "" {
		return nil
	}
	s.mu.Lock()
	rec := s.records[rev.ChangeID]
	rec.ChangeID = rev.ChangeID
	if rec.Status == "" {
		rec.Status = StatusUnreviewed
	}
	if rec.ReviewedCommitID == "" {
		rec.ReviewedCommitID = rev.CommitID
		if rev.ContentFingerprint != "" {
			rec.ContentFingerprint = rev.ContentFingerprint
		}
	}
	if rec.ReviewedFiles == nil {
		rec.ReviewedFiles = make(map[string]bool)
	}
	if reviewed {
		rec.ReviewedFiles[filePath] = true
	} else {
		delete(rec.ReviewedFiles, filePath)
	}
	rec.Reviewer = reviewer
	rec.UpdatedAt = time.Now().UTC()
	s.records[rev.ChangeID] = rec
	err := s.saveLocked()
	cb := s.onChange
	saved := cloneRecord(rec)
	s.mu.Unlock()
	if err == nil && cb != nil {
		cb([]Record{saved})
	}
	return err
}

// BatchConfirm marks every revision in revs as StatusConfirmed with its current CommitID.
func (s *Store) BatchConfirm(revs []jj.Revision, reviewer string) error {
	if s == nil || len(revs) == 0 {
		return nil
	}
	now := time.Now().UTC()
	s.mu.Lock()
	updated := make([]Record, 0, len(revs))
	for _, rev := range revs {
		if rev.ChangeID == "" {
			continue
		}
		rec := s.records[rev.ChangeID]
		rec.ChangeID = rev.ChangeID
		rec.ReviewedCommitID = rev.CommitID
		if rev.ContentFingerprint != "" {
			rec.ContentFingerprint = rev.ContentFingerprint
		}
		rec.Status = StatusConfirmed
		rec.Reviewer = reviewer
		rec.UpdatedAt = now
		s.records[rev.ChangeID] = rec
		updated = append(updated, cloneRecord(rec))
	}
	err := s.saveLocked()
	cb := s.onChange
	s.mu.Unlock()
	if err == nil && cb != nil && len(updated) > 0 {
		cb(updated)
	}
	return err
}

// ReviewedFileCount returns (reviewedCount, totalCount) across files for changeID.
func (s *Store) ReviewedFileCount(changeID string, files []jj.ChangedFile) (int, int) {
	if len(files) == 0 {
		return 0, 0
	}
	rec, ok := s.Get(changeID)
	if !ok || len(rec.ReviewedFiles) == 0 {
		return 0, len(files)
	}
	done := 0
	for _, f := range files {
		if rec.ReviewedFiles[f.Path] {
			done++
		}
	}
	return done, len(files)
}

func (s *Store) saveLocked() error {
	if s.path == "" {
		return nil
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create reviews dir %q: %w", dir, err)
	}
	payload := storeFile{
		RepoPath: s.repoPath,
		Records:  s.records,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal review store: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, "review-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp review store: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, s.path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func cloneRecord(rec Record) Record {
	cp := rec
	if rec.ReviewedFiles != nil {
		cp.ReviewedFiles = maps.Clone(rec.ReviewedFiles)
	}
	if rec.FileNotes != nil {
		cp.FileNotes = maps.Clone(rec.FileNotes)
	}
	return cp
}
