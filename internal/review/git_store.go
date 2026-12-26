package review

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// MigrateLegacyStore 导入旧版应用本地 JSON 评审记录，并在 Git 接受后将其归档。
// 重复导入具有幂等性：当 Git 中同一评审人的记录时间戳不早于本地记录时以 Git 为准。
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
	// 仅在 Git 成功接受后才将 JSON 移出活动文件名。
	// 若旧版应用后续重建了 JSON，则保留先前已有的备份。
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

// EditGitRecords 基于最新的 Git 快照执行编辑，并仅持久化发生变更的记录。
// 调用方永远不会观察到未提交的编辑。请在非 UI 线程调用此函数。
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
	// 回读持久化后的真实状态（并发写入方可能已写入更新的记录）。
	return backend.LoadAll(ctx)
}
