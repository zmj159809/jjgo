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

// Store 管理持久化在仓库目录之外的单仓库评审记录。
type Store struct {
	mu         sync.RWMutex
	path       string
	legacyPath string
	repoPath   string
	records    map[string]Record
	byReviewer map[string]map[string]Record
	onChange   func([]Record)
}

// SetOnChange 注册在本地评审变更持久化后调用的回调。
func (s *Store) SetOnChange(fn func([]Record)) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.onChange = fn
	s.mu.Unlock()
}

// MergeRecords 将传入的评审记录合并到 Store 中，按评审人分别保留记录，
// 并以 UpdatedAt 最新者优先派生按 ChangeID 合并的视图。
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

// StorePath 计算 repoPath 在 reviewsDir 下对应的确定性 JSON 存储路径。
func StorePath(reviewsDir, repoPath string) string {
	norm := filepath.ToSlash(filepath.Clean(repoPath))
	return reviewStorePath(reviewsDir, "project:"+norm)
}

func reviewStorePath(reviewsDir, key string) string {
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(reviewsDir, hex.EncodeToString(sum[:8])+".json")
}

// LoadStore 为 repoPath 加载（或初始化一个空的）评审 Store。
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

// EmptyStore 返回不带持久化路径的内存 Store，用于在磁盘存储无法加载（如 JSON 损坏）时
// 保持评审功能可用，同时避免静默覆盖损坏文件。
func EmptyStore(repoPath string) *Store {
	return &Store{
		repoPath:   filepath.Clean(repoPath),
		records:    make(map[string]Record),
		byReviewer: make(map[string]map[string]Record),
	}
}

// Records 返回存储的防御性快照，包含当前日志视图之外的评审记录。
func (s *Store) Records() []Record {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return recordsFromMap(s.records)
}

// Get 返回 changeID 对应 Record 的防御性副本（若存在）。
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

// SetStatus 更新 rev 的评审状态，并记录其当前 CommitID 与内容指纹快照。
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

// SetNote 更新 rev 的多行评审备注并归属到 reviewer。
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
	// 仅在创建记录时快照修订信息。在已有评审记录上重新保存备注不得静默清除过期状态。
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

// SetFileReviewed 切换 rev 中 filePath 的已审标记并归属到 reviewer。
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

// BatchConfirm 将 revs 中的每条修订连同其当前 CommitID 标记为 StatusConfirmed。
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

// ReviewedFileCount 返回 changeID 对应文件列表的 (已审数, 总数)。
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
		// 返回空操作闭包，避免后续错误处理误调 nil 函数引发 panic。
		return func() {}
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

// recordWins 定义同一 ChangeID 两条记录之间的严格确定性优先级：
// UpdatedAt 较新者胜出；时间戳相同时依次按规范化评审人键、状态权重及剩余元数据决胜。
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
