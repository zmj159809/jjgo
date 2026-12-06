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

	"jjgo/internal/config"
	"jjgo/internal/jj"
)

type storeFile struct {
	RepoPath string            `json:"repo_path"`
	Records  map[string]Record `json:"records"`
}

// Store manages per-repository review records persisted outside the repository directory.
type Store struct {
	mu         sync.RWMutex
	path       string
	legacyPath string
	repoPath   string
	records    map[string]Record
	byReviewer map[string]map[string]Record
	onChange   func([]Record)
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

// MergeRecords merges incoming review records into Store, preserving per-reviewer records
// separately and deriving the merged per-ChangeID view with latest UpdatedAt precedence.
func (s *Store) MergeRecords(incoming []Record) (bool, error) {
	if s == nil || len(incoming) == 0 {
		return false, nil
	}
	s.mu.Lock()
	s.ensureMapsLocked()
	rollback := s.snapshotForSaveLocked()
	changed := false
	touched := make(map[string]struct{})
	for _, rec := range incoming {
		if rec.ChangeID == "" {
			continue
		}
		rk := reviewerKey(rec.Reviewer)
		if s.byReviewer[rk] == nil {
			s.byReviewer[rk] = make(map[string]Record)
		}
		existing, ok := s.byReviewer[rk][rec.ChangeID]
		if !ok || recordWins(rec, existing) {
			s.byReviewer[rk][rec.ChangeID] = cloneRecord(rec)
			touched[rec.ChangeID] = struct{}{}
			changed = true
		}
	}
	for changeID := range touched {
		s.recomputeMergedLocked(changeID)
	}
	var err error
	if changed {
		err = s.saveLocked()
	}
	if err != nil {
		rollback()
		changed = false
	}
	s.mu.Unlock()
	return changed, err
}

// StorePath computes the deterministic JSON store path for repoPath inside reviewsDir.
func StorePath(reviewsDir, repoPath string) string {
	norm := filepath.ToSlash(filepath.Clean(repoPath))
	return reviewStorePath(reviewsDir, "project:"+norm)
}

func reviewStorePath(reviewsDir, key string) string {
	sum := sha256.Sum256([]byte(key))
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
		path:       filePath,
		repoPath:   cleanRepo,
		records:    make(map[string]Record),
		byReviewer: make(map[string]map[string]Record),
	}
	if filePath == "" {
		return s, nil
	}

	raw, err := os.ReadFile(filePath)
	legacy := errors.Is(err, os.ErrNotExist)
	if legacy {
		filePath = reviewStorePath(reviewsDir, strings.ToLower(filepath.ToSlash(cleanRepo)))
		raw, err = os.ReadFile(filePath)
	}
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
	if legacy && (parsed.RepoPath == "" || !config.SameProjectPath(parsed.RepoPath, cleanRepo)) {
		return s, nil
	}
	if legacy {
		s.legacyPath = filePath
	}
	if parsed.Records != nil {
		for changeID, rec := range parsed.Records {
			if rec.ChangeID == "" {
				rec.ChangeID = changeID
			}
			s.putReviewerRecordLocked(rec)
		}
	}
	return s, nil
}

// EmptyStore returns an in-memory Store with no persistence path, used when the on-disk store
// cannot be loaded (e.g. corrupted JSON) so review features stay available without silently
// overwriting the damaged file.
func EmptyStore(repoPath string) *Store {
	return &Store{
		repoPath:   filepath.Clean(repoPath),
		records:    make(map[string]Record),
		byReviewer: make(map[string]map[string]Record),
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
	s.ensureMapsLocked()
	rec := s.reviewerRecordLocked(reviewer, rev.ChangeID)
	rec.ChangeID = rev.ChangeID
	rec.ReviewedCommitID = rev.CommitID
	rec.ContentFingerprint = rev.ContentFingerprint
	rec.Status = status
	rec.Reviewer = reviewer
	rec.UpdatedAt = nextRecordTimestamp(time.Now().UTC(), rec.UpdatedAt)
	err := s.saveRecordsLocked([]Record{rec})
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
	s.ensureMapsLocked()
	rec := s.reviewerRecordLocked(reviewer, rev.ChangeID)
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
	rec.UpdatedAt = nextRecordTimestamp(time.Now().UTC(), rec.UpdatedAt)
	err := s.saveRecordsLocked([]Record{rec})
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
	s.ensureMapsLocked()
	rec := s.reviewerRecordLocked(reviewer, rev.ChangeID)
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
	rec.UpdatedAt = nextRecordTimestamp(time.Now().UTC(), rec.UpdatedAt)
	err := s.saveRecordsLocked([]Record{rec})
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
	s.ensureMapsLocked()
	rollback := s.snapshotForSaveLocked()
	updated := make([]Record, 0, len(revs))
	for _, rev := range revs {
		if rev.ChangeID == "" {
			continue
		}
		rec := s.reviewerRecordLocked(reviewer, rev.ChangeID)
		rec.ChangeID = rev.ChangeID
		rec.ReviewedCommitID = rev.CommitID
		rec.ContentFingerprint = rev.ContentFingerprint
		rec.Status = StatusConfirmed
		rec.Reviewer = reviewer
		rec.UpdatedAt = nextRecordTimestamp(now, rec.UpdatedAt)
		s.putReviewerRecordLocked(rec)
		updated = append(updated, cloneRecord(rec))
	}
	var err error
	if len(updated) > 0 {
		err = s.saveLocked()
	}
	if err != nil {
		rollback()
	}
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

func (s *Store) saveRecordsLocked(records []Record) error {
	rollback := s.snapshotForSaveLocked()
	for _, rec := range records {
		s.putReviewerRecordLocked(rec)
	}
	if err := s.saveLocked(); err != nil {
		rollback()
		return err
	}
	return nil
}

func (s *Store) snapshotForSaveLocked() func() {
	if s.path == "" {
		return nil
	}
	records := maps.Clone(s.records)
	reviewers := make(map[string]map[string]Record, len(s.byReviewer))
	for key, byChange := range s.byReviewer {
		reviewers[key] = maps.Clone(byChange)
	}
	return func() { s.records, s.byReviewer = records, reviewers }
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

func (s *Store) ensureMapsLocked() {
	if s.records == nil {
		s.records = make(map[string]Record)
	}
	if s.byReviewer == nil {
		s.byReviewer = make(map[string]map[string]Record)
	}
}

func (s *Store) reviewerRecordLocked(reviewer, changeID string) Record {
	rk := reviewerKey(reviewer)
	if byChange := s.byReviewer[rk]; byChange != nil {
		if rec, ok := byChange[changeID]; ok {
			return cloneRecord(rec)
		}
	}
	return Record{}
}

func (s *Store) putReviewerRecordLocked(rec Record) {
	s.ensureMapsLocked()
	rk := reviewerKey(rec.Reviewer)
	if s.byReviewer[rk] == nil {
		s.byReviewer[rk] = make(map[string]Record)
	}
	s.byReviewer[rk][rec.ChangeID] = cloneRecord(rec)
	s.recomputeMergedLocked(rec.ChangeID)
}

func (s *Store) recomputeMergedLocked(changeID string) {
	var best Record
	hasBest := false
	for _, byChange := range s.byReviewer {
		rec, ok := byChange[changeID]
		if !ok {
			continue
		}
		if !hasBest || recordWins(rec, best) {
			best = rec
			hasBest = true
		}
	}
	if !hasBest {
		delete(s.records, changeID)
		return
	}
	s.records[changeID] = cloneRecord(best)
}

func nextRecordTimestamp(now, prev time.Time) time.Time {
	if !prev.IsZero() && !now.After(prev) {
		return prev.Add(time.Nanosecond)
	}
	return now
}

// recordWins defines a strict, deterministic precedence order between two records
// for the same ChangeID: newer UpdatedAt wins; equal timestamps break ties by
// normalized reviewer key, status rank, and remaining metadata fields.
func recordWins(candidate, current Record) bool {
	if candidate.UpdatedAt.After(current.UpdatedAt) {
		return true
	}
	if current.UpdatedAt.After(candidate.UpdatedAt) {
		return false
	}
	if ck, ek := reviewerKey(candidate.Reviewer), reviewerKey(current.Reviewer); ck != ek {
		return ck > ek
	}
	if cs, es := statusTieRank(candidate.Status), statusTieRank(current.Status); cs != es {
		return cs > es
	}
	if candidate.ReviewedCommitID != current.ReviewedCommitID {
		return candidate.ReviewedCommitID > current.ReviewedCommitID
	}
	if candidate.ContentFingerprint != current.ContentFingerprint {
		return candidate.ContentFingerprint > current.ContentFingerprint
	}
	return candidate.Note > current.Note
}

func statusTieRank(s Status) int {
	switch s {
	case StatusConfirmed:
		return 3
	case StatusPending:
		return 2
	case StatusUnreviewed:
		return 1
	default:
		return 0
	}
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
