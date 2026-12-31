package jj

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui/editor"
)

const (
	// DefaultSummaryMaxBytes 限制 --summary 原始输出上限（2 MiB）。
	DefaultSummaryMaxBytes int64 = 2 << 20
	// DefaultStatMaxBytes 限制 --stat 原始输出上限（2 MiB）。
	DefaultStatMaxBytes int64 = 2 << 20
	// DefaultMaxCandidateFiles 限制单次变更清单最大候选文件数。
	DefaultMaxCandidateFiles = 10000
	// DefaultPatchPrefixMaxBytes 限制单文件补丁读取上限（64 KiB）。
	DefaultPatchPrefixMaxBytes int64 = 64 << 10
	// DefaultSourceFileMaxBytes 限制单个文件单侧来源读取上限（2 MiB）。
	DefaultSourceFileMaxBytes int64 = 2 << 20
	// DefaultSourceTotalMaxBytes 限制单次采集累计来源读取预算（32 MiB）。
	DefaultSourceTotalMaxBytes int64 = 32 << 20
	// DefaultMetadataMaxBytes 限制历史标题或已有描述查询的原始输出上限（256 KiB）。
	DefaultMetadataMaxBytes int64 = 256 << 10
	// DefaultRecentSubjectsLimit 限制历史提交标题查询候选数量。
	DefaultRecentSubjectsLimit = 12
	// DefaultChangeConcurrency 限制同一变更采集任务的 JJ 子进程并发上限。
	DefaultChangeConcurrency = 2
)

var (
	// ErrInvalidScope 表示 ChangeScope 或路径参数不符合契约约束。
	ErrInvalidScope = errors.New("invalid change scope")
	// ErrSelectionStale 表示所选文件或局部片段与目标快照不匹配或已消失。
	ErrSelectionStale = errors.New("selection is stale")
	// ErrBaselineAmbiguous 表示合并提交存在多个父提交，无法唯一确定与 jj diff 一致的旧侧基线。
	ErrBaselineAmbiguous = errors.New("merge baseline is ambiguous")
	// ErrCandidateLimitExceeded 表示 --summary 候选文件数超过上限。
	ErrCandidateLimitExceeded = errors.New("candidate file limit exceeded")
	// ErrSummaryTruncated 表示 --summary 输出被字节上限截断。
	ErrSummaryTruncated = errors.New("diff summary output truncated")
	// ErrSourceTruncated 表示来源文件单侧超过读取上限。
	ErrSourceTruncated = errors.New("source file exceeds read limit")
	// ErrSourceBudgetExceeded 表示本次采集的累计来源读取预算已耗尽。
	ErrSourceBudgetExceeded = errors.New("source read budget exceeded")
	// ErrPatchTruncated 表示原始文件补丁超过读取上限。
	ErrPatchTruncated = errors.New("diff patch exceeds read limit")
	// ErrPatchMismatch 表示局部选择的补丁内容与目标快照不一致。
	ErrPatchMismatch = errors.New("selected patch does not match snapshot")
	// ErrPatchBinary 表示二进制差异补丁不支持局部文本提取。
	ErrPatchBinary = errors.New("binary diff patch is not supported for partial selection")
)

// ChangeScopeMode 描述 JJ 采集允许的范围模式（不含 UI 层 Invalidated 状态）。
type ChangeScopeMode uint8

const (
	ChangeScopeAll ChangeScopeMode = iota + 1
	ChangeScopeSubset
)

// String 返回 ChangeScopeMode 的稳定文本标签。
func (m ChangeScopeMode) String() string {
	switch m {
	case ChangeScopeAll:
		return "all"
	case ChangeScopeSubset:
		return "subset"
	default:
		return "unknown"
	}
}

// ChangeScope 定义单次只读变更采集的范围快照。
type ChangeScope struct {
	Mode           ChangeScopeMode
	FullPaths      []string
	PartialChanges []PartialChange
}

// Validate 校验范围模式、路径合法性、去重互斥及局部选择位图维度。
func (s ChangeScope) Validate() error {
	_, err := validateAndCloneScope(s)
	return err
}

// Clone 校验并返回与调用方内存完全隔离的深拷贝 ChangeScope。
func (s ChangeScope) Clone() (ChangeScope, error) {
	return validateAndCloneScope(s)
}

func validateAndCloneScope(scope ChangeScope) (ChangeScope, error) {
	switch scope.Mode {
	case ChangeScopeAll:
		if len(scope.FullPaths) > 0 || len(scope.PartialChanges) > 0 {
			return ChangeScope{}, fmt.Errorf("all scope must not specify paths or partial changes: %w", ErrInvalidScope)
		}
		return ChangeScope{Mode: ChangeScopeAll}, nil
	case ChangeScopeSubset:
		if len(scope.FullPaths)+len(scope.PartialChanges) == 0 {
			return ChangeScope{}, fmt.Errorf("subset scope requires at least one file or partial change: %w", ErrInvalidScope)
		}
		fullSeen := make(map[string]struct{}, len(scope.FullPaths))
		fullOut := make([]string, 0, len(scope.FullPaths))
		for _, p := range scope.FullPaths {
			norm, err := validateScopePath(p)
			if err != nil {
				return ChangeScope{}, err
			}
			if _, dup := fullSeen[norm]; dup {
				return ChangeScope{}, fmt.Errorf("duplicate full path %q: %w", norm, ErrInvalidScope)
			}
			fullSeen[norm] = struct{}{}
			fullOut = append(fullOut, norm)
		}

		partialSeen := make(map[string]struct{}, len(scope.PartialChanges))
		partialOut := make([]PartialChange, 0, len(scope.PartialChanges))
		for _, ch := range scope.PartialChanges {
			if err := validatePartialChangeSelection(ch); err != nil {
				return ChangeScope{}, err
			}
			if _, dup := partialSeen[ch.Path]; dup {
				return ChangeScope{}, fmt.Errorf("duplicate partial path %q: %w", ch.Path, ErrInvalidScope)
			}
			if _, clash := fullSeen[ch.Path]; clash {
				return ChangeScope{}, fmt.Errorf("path %q cannot be both full and partial: %w", ch.Path, ErrInvalidScope)
			}
			partialSeen[ch.Path] = struct{}{}
			partialOut = append(partialOut, clonePartialChangeDeep(ch))
		}
		slices.Sort(fullOut)
		slices.SortFunc(partialOut, func(a, b PartialChange) int {
			return strings.Compare(a.Path, b.Path)
		})
		return ChangeScope{
			Mode:           ChangeScopeSubset,
			FullPaths:      fullOut,
			PartialChanges: partialOut,
		}, nil
	default:
		return ChangeScope{}, fmt.Errorf("unknown scope mode %d: %w", scope.Mode, ErrInvalidScope)
	}
}

func validateScopePath(path string) (string, error) {
	if path == "" || path == "." || strings.ContainsRune(path, 0) || strings.ContainsAny(path, "\r\n") {
		return "", fmt.Errorf("invalid repository path %q: %w", path, ErrInvalidScope)
	}
	if strings.HasPrefix(path, "/") || strings.HasPrefix(path, `\`) || strings.HasSuffix(path, "/") {
		return "", fmt.Errorf("invalid repository path %q: %w", path, ErrInvalidScope)
	}
	if normalizeRepoPath(path) != path || !fs.ValidPath(path) {
		return "", fmt.Errorf("invalid repository path %q: %w", path, ErrInvalidScope)
	}
	if _, err := filepath.Localize(path); err != nil {
		return "", fmt.Errorf("invalid repository path %q: %w", path, ErrInvalidScope)
	}
	return path, nil
}

func validatePartialChangeSelection(ch PartialChange) error {
	if _, _, err := validateSnapshotIDs(ch.OpID, ch.CommitID); err != nil {
		return fmt.Errorf("partial change %q: %w", ch.Path, err)
	}
	if _, err := validateScopePath(ch.Path); err != nil {
		return err
	}
	if !SupportsPartialChange(ch.Path, ch.Patch) {
		return fmt.Errorf("partial change %q must reference text hunks of a modified file: %w", ch.Path, ErrInvalidScope)
	}
	hunkCount := len(ch.Patch.Hunks)
	if len(ch.Selected) > 0 && len(ch.Selected) != hunkCount {
		return fmt.Errorf("partial change %q hunk selection length mismatch: %w", ch.Path, ErrInvalidScope)
	}
	if len(ch.SelectedLines) > 0 {
		if len(ch.SelectedLines) != hunkCount {
			return fmt.Errorf("partial change %q line selection hunk count mismatch: %w", ch.Path, ErrInvalidScope)
		}
		for i, row := range ch.SelectedLines {
			if len(row) > 0 && len(row) != len(ch.Patch.Hunks[i].Lines) {
				return fmt.Errorf("partial change %q hunk %d line selection length mismatch: %w", ch.Path, i, ErrInvalidScope)
			}
		}
	}
	if !partialFileHasSelection(partialEditFile{
		Path:          ch.Path,
		Patch:         ch.Patch,
		Selected:      ch.Selected,
		SelectedLines: ch.SelectedLines,
	}) {
		return fmt.Errorf("partial change %q has no selected hunks or lines: %w", ch.Path, ErrInvalidScope)
	}
	return nil
}

func clonePartialChangeDeep(ch PartialChange) PartialChange {
	cp := ch
	cp.Selected = slices.Clone(ch.Selected)
	if ch.SelectedLines != nil {
		cp.SelectedLines = make([][]bool, len(ch.SelectedLines))
		for i, row := range ch.SelectedLines {
			cp.SelectedLines[i] = slices.Clone(row)
		}
	}
	if ch.Patch.Hunks != nil {
		cp.Patch.Hunks = make([]editor.PatchHunk, len(ch.Patch.Hunks))
		for i, h := range ch.Patch.Hunks {
			h.Lines = slices.Clone(h.Lines)
			cp.Patch.Hunks[i] = h
		}
	}
	return cp
}

// ChangeCollectorOptions 配置只读变更采集器的并发与字节上限。
type ChangeCollectorOptions struct {
	Concurrency        int
	SummaryMaxBytes    int64
	StatMaxBytes       int64
	MaxCandidateFiles  int
	PatchPrefixBytes   int64
	SourceFileMaxBytes int64
	SourceTotalBytes   int64
	MetadataMaxBytes   int64
	RecentSubjectsMax  int
}

func (o ChangeCollectorOptions) withDefaults() ChangeCollectorOptions {
	if o.Concurrency <= 0 {
		o.Concurrency = DefaultChangeConcurrency
	}
	if o.SummaryMaxBytes <= 0 {
		o.SummaryMaxBytes = DefaultSummaryMaxBytes
	}
	if o.StatMaxBytes <= 0 {
		o.StatMaxBytes = DefaultStatMaxBytes
	}
	if o.MaxCandidateFiles <= 0 {
		o.MaxCandidateFiles = DefaultMaxCandidateFiles
	}
	if o.PatchPrefixBytes <= 0 {
		o.PatchPrefixBytes = DefaultPatchPrefixMaxBytes
	}
	if o.SourceFileMaxBytes <= 0 {
		o.SourceFileMaxBytes = DefaultSourceFileMaxBytes
	}
	if o.SourceTotalBytes <= 0 {
		o.SourceTotalBytes = DefaultSourceTotalMaxBytes
	}
	if o.MetadataMaxBytes <= 0 {
		o.MetadataMaxBytes = DefaultMetadataMaxBytes
	}
	if o.RecentSubjectsMax <= 0 {
		o.RecentSubjectsMax = DefaultRecentSubjectsLimit
	}
	return o
}

// ChangeCollector 为单次采集任务共享 JJ 子进程并发上限（默认 2）与来源读取累计预算（默认 32 MiB）。
// 所有操作均严格只读，使用传入的 --at-op，绝不调用 CurrentOpID(ctx, true) 或创建临时提交。
type ChangeCollector struct {
	client *Client
	opts   ChangeCollectorOptions
	sem    chan struct{}

	budgetMu   sync.Mutex
	sourceUsed int64

	parentsMu    sync.Mutex
	parentsCache map[string]CommitParentsInfo
}

// NewChangeCollector 构造绑定到 c 的任务级只读采集器。
func (c *Client) NewChangeCollector(opts ChangeCollectorOptions) *ChangeCollector {
	resolved := opts.withDefaults()
	return &ChangeCollector{
		client:       c,
		opts:         resolved,
		sem:          make(chan struct{}, resolved.Concurrency),
		parentsCache: make(map[string]CommitParentsInfo),
	}
}

// SourceBytesUsed 返回采集器当前已预留/消耗的来源读取字节数。
func (cc *ChangeCollector) SourceBytesUsed() int64 {
	cc.budgetMu.Lock()
	defer cc.budgetMu.Unlock()
	return cc.sourceUsed
}

func (cc *ChangeCollector) acquire(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case cc.sem <- struct{}{}:
		if err := ctx.Err(); err != nil {
			<-cc.sem
			return err
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (cc *ChangeCollector) release() {
	<-cc.sem
}

func (cc *ChangeCollector) runLimited(ctx context.Context, req RunRequest) (RunResult, error) {
	if err := cc.acquire(ctx); err != nil {
		return RunResult{}, err
	}
	defer cc.release()
	return cc.client.Runner.Run(ctx, req), nil
}

// ChangeContextOptions 控制 BuildChangeContext 的可选参考信息读取。
type ChangeContextOptions struct {
	IncludeExistingDescription bool
	IncludeRecentSubjects      bool
}

// ScopedFile 表示范围内的单个文件及统计可信度元信息。
type ScopedFile struct {
	File       ChangedFile
	Partial    bool
	StatKnown  bool
	StatApprox bool
	Added      int
	Deleted    int
}

// ChangeContext 保存同一 --at-op 快照上按范围采集的文件清单与可选参考文本。
type ChangeContext struct {
	OpID                             string
	CommitID                         string
	ScopeMode                        ChangeScopeMode
	Files                            []ScopedFile
	ExistingDescription              string
	ExistingDescriptionOmittedReason string
	RecentSubjects                   []string
	RecentSubjectsOmittedReason      string
	StatAvailable                    bool
}

// BuildChangeContext 使用默认上限在单次只读采集器中构造 ChangeContext。
func (c *Client) BuildChangeContext(ctx context.Context, opID, commitID string, scope ChangeScope, opts ChangeContextOptions) (ChangeContext, error) {
	return c.NewChangeCollector(ChangeCollectorOptions{}).BuildChangeContext(ctx, opID, commitID, scope, opts)
}

// BuildChangeContext 在 (opID, commitID) 快照上严格只读地采集范围内的变更清单与可选参考信息。
func (cc *ChangeCollector) BuildChangeContext(ctx context.Context, opID, commitID string, scope ChangeScope, opts ChangeContextOptions) (ChangeContext, error) {
	opID, commitID, err := validateSnapshotIDs(opID, commitID)
	if err != nil {
		return ChangeContext{}, err
	}
	frozen, err := validateAndCloneScope(scope)
	if err != nil {
		return ChangeContext{}, err
	}
	if err := ctx.Err(); err != nil {
		return ChangeContext{}, err
	}

	// 1. 并发执行有界 --summary 与 --stat（共享采集器并发上限）。
	sumCtx, cancelSum := context.WithCancel(ctx)
	defer cancelSum()

	var (
		sumRes  RunResult
		sumErr  error
		statRes RunResult
		statErr error
		wg      sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		sumRes, sumErr = cc.runLimited(sumCtx, RunRequest{
			Dir:            cc.client.RepoPath,
			Args:           []string{"diff", "--at-op=" + opID, "-r", commitID, "--summary"},
			MaxStdoutBytes: cappedStdoutLimit(cc.opts.SummaryMaxBytes),
		})
		if sumErr != nil || sumRes.Err != nil || sumRes.StdoutTruncated || (cc.opts.SummaryMaxBytes > 0 && sumRes.StdoutTotal > cc.opts.SummaryMaxBytes) {
			cancelSum()
		}
	}()
	go func() {
		defer wg.Done()
		statRes, statErr = cc.runLimited(sumCtx, RunRequest{
			Dir:            cc.client.RepoPath,
			Args:           []string{"diff", "--at-op=" + opID, "-r", commitID, "--stat"},
			MaxStdoutBytes: cappedStdoutLimit(cc.opts.StatMaxBytes),
		})
	}()
	wg.Wait()

	if err := ctx.Err(); err != nil {
		return ChangeContext{}, err
	}
	if sumErr != nil {
		return ChangeContext{}, sumErr
	}
	if err := resultError("jj diff --summary", sumRes); err != nil {
		return ChangeContext{}, err
	}
	if sumRes.StdoutTruncated || (cc.opts.SummaryMaxBytes > 0 && sumRes.StdoutTotal > cc.opts.SummaryMaxBytes) {
		return ChangeContext{}, fmt.Errorf("summary exceeded %d bytes: %w", cc.opts.SummaryMaxBytes, ErrSummaryTruncated)
	}

	allFiles := parseDiffSummary(sumRes.Stdout)
	if len(allFiles) > cc.opts.MaxCandidateFiles {
		return ChangeContext{}, fmt.Errorf("summary returned %d files (limit %d): %w", len(allFiles), cc.opts.MaxCandidateFiles, ErrCandidateLimitExceeded)
	}

	out := ChangeContext{
		OpID:      opID,
		CommitID:  commitID,
		ScopeMode: frozen.Mode,
		Files:     make([]ScopedFile, 0, len(allFiles)),
	}

	var stats []diffStatInfo
	if statErr == nil && statRes.Err == nil && !statRes.StdoutTruncated &&
		(cc.opts.StatMaxBytes <= 0 || statRes.StdoutTotal <= cc.opts.StatMaxBytes) {
		stats = parseDiffStatInfo(allFiles, statRes.Stdout)
		matchedAny := false
		for i := range stats {
			if stats[i].known || stats[i].binary {
				matchedAny = true
			}
			if stats[i].binary {
				allFiles[i].Binary = true
			}
		}
		out.StatAvailable = len(allFiles) == 0 || matchedAny
	}

	// 2. 严格按范围过滤与核验，不暴露任何范围外文件。
	byPath := make(map[string]int, len(allFiles))
	for i, f := range allFiles {
		byPath[f.Path] = i
	}
	makeScopedFile := func(idx int) ScopedFile {
		sf := ScopedFile{File: allFiles[idx]}
		if out.StatAvailable && idx < len(stats) && stats[idx].known {
			sf.StatKnown = true
			sf.StatApprox = stats[idx].approx
			sf.Added = stats[idx].added
			sf.Deleted = stats[idx].deleted
			sf.File.Added = stats[idx].added
			sf.File.Deleted = stats[idx].deleted
		}
		return sf
	}

	switch frozen.Mode {
	case ChangeScopeAll:
		for i := range allFiles {
			out.Files = append(out.Files, makeScopedFile(i))
		}
	case ChangeScopeSubset:
		for _, p := range frozen.FullPaths {
			idx, ok := byPath[p]
			if !ok {
				return ChangeContext{}, fmt.Errorf("full path %q not found in snapshot: %w", p, ErrSelectionStale)
			}
			out.Files = append(out.Files, makeScopedFile(idx))
		}
		for _, ch := range frozen.PartialChanges {
			if ch.OpID != opID || ch.CommitID != commitID {
				return ChangeContext{}, fmt.Errorf("partial selection %q belongs to different snapshot: %w", ch.Path, ErrSelectionStale)
			}
			idx, ok := byPath[ch.Path]
			if !ok {
				return ChangeContext{}, fmt.Errorf("partial path %q not found in snapshot: %w", ch.Path, ErrSelectionStale)
			}
			if allFiles[idx].Binary {
				return ChangeContext{}, fmt.Errorf("partial path %q is binary in snapshot: %w", ch.Path, ErrPatchBinary)
			}
			scoped, err := ExtractSelectedPartialPatch(ch)
			if err != nil {
				return ChangeContext{}, err
			}
			f := allFiles[idx]
			f.Added = scoped.Added
			f.Deleted = scoped.Deleted
			out.Files = append(out.Files, ScopedFile{
				File:       f,
				Partial:    true,
				StatKnown:  true,
				StatApprox: false,
				Added:      scoped.Added,
				Deleted:    scoped.Deleted,
			})
		}
	}

	slices.SortFunc(out.Files, func(a, b ScopedFile) int {
		return strings.Compare(a.File.Path, b.File.Path)
	})

	// 3. 在范围核验通过后再读取可选的已有描述与历史标题，避免浪费子进程。
	wantDesc := opts.IncludeExistingDescription && frozen.Mode == ChangeScopeAll
	if !opts.IncludeExistingDescription {
		out.ExistingDescriptionOmittedReason = "disabled"
	} else if frozen.Mode != ChangeScopeAll {
		out.ExistingDescriptionOmittedReason = "subset"
	}
	wantSubjects := opts.IncludeRecentSubjects
	if !wantSubjects {
		out.RecentSubjectsOmittedReason = "disabled"
	}

	if wantDesc || wantSubjects {
		metaCtx, cancelMeta := context.WithCancel(ctx)
		defer cancelMeta()
		var metaWG sync.WaitGroup
		var descText, descReason string
		var subjects []string
		var subjReason string
		var descCtxErr, subjCtxErr error

		if wantDesc {
			metaWG.Add(1)
			go func() {
				defer metaWG.Done()
				descText, descReason, descCtxErr = cc.readExistingDescription(metaCtx, opID, commitID)
				if descCtxErr != nil {
					cancelMeta()
				}
			}()
		}
		if wantSubjects {
			metaWG.Add(1)
			go func() {
				defer metaWG.Done()
				subjects, subjReason, subjCtxErr = cc.readRecentSubjects(metaCtx, opID, commitID)
				if subjCtxErr != nil {
					cancelMeta()
				}
			}()
		}
		metaWG.Wait()

		if err := ctx.Err(); err != nil {
			return ChangeContext{}, err
		}
		if descCtxErr != nil {
			return ChangeContext{}, descCtxErr
		}
		if subjCtxErr != nil {
			return ChangeContext{}, subjCtxErr
		}
		if wantDesc {
			out.ExistingDescription = descText
			out.ExistingDescriptionOmittedReason = descReason
		}
		if wantSubjects {
			out.RecentSubjects = subjects
			out.RecentSubjectsOmittedReason = subjReason
		}
	}

	return out, nil
}

func (cc *ChangeCollector) readExistingDescription(ctx context.Context, opID, commitID string) (string, string, error) {
	res, err := cc.runLimited(ctx, RunRequest{
		Dir:            cc.client.RepoPath,
		Args:           []string{"log", "--at-op=" + opID, "--no-graph", "-n", "1", "-r", commitID, "-T", `json(description) ++ "\n"`},
		MaxStdoutBytes: cappedStdoutLimit(cc.opts.MetadataMaxBytes),
	})
	if err != nil {
		return "", "error", err
	}
	if ctx.Err() != nil {
		return "", "error", ctx.Err()
	}
	if res.Err != nil {
		return "", "error", nil
	}
	if res.StdoutTruncated || (cc.opts.MetadataMaxBytes > 0 && res.StdoutTotal > cc.opts.MetadataMaxBytes) {
		return "", "truncated", nil
	}
	line := strings.TrimSpace(res.Stdout)
	if line == "" {
		return "", "empty", nil
	}
	var desc string
	if err := json.Unmarshal([]byte(line), &desc); err != nil {
		return "", "error", nil
	}
	desc = strings.TrimRight(desc, "\r\n")
	if strings.TrimSpace(desc) == "" {
		return "", "empty", nil
	}
	return desc, "", nil
}

func (cc *ChangeCollector) readRecentSubjects(ctx context.Context, opID, commitID string) ([]string, string, error) {
	revset := fmt.Sprintf("ancestors(%s, %d) ~ %s", commitID, cc.opts.RecentSubjectsMax, commitID)
	res, err := cc.runLimited(ctx, RunRequest{
		Dir:            cc.client.RepoPath,
		Args:           []string{"log", "--at-op=" + opID, "--no-graph", "-n", strconv.Itoa(cc.opts.RecentSubjectsMax), "-r", revset, "-T", logLiteJSONLTemplate},
		MaxStdoutBytes: cappedStdoutLimit(cc.opts.MetadataMaxBytes),
	})
	if err != nil {
		return nil, "error", err
	}
	if ctx.Err() != nil {
		return nil, "error", ctx.Err()
	}
	if res.Err != nil {
		return nil, "error", nil
	}
	if res.StdoutTruncated || (cc.opts.MetadataMaxBytes > 0 && res.StdoutTotal > cc.opts.MetadataMaxBytes) {
		return nil, "truncated", nil
	}
	revs, err := parseJSONLines[Revision](res.Stdout, "log")
	if err != nil {
		return nil, "error", nil
	}
	var subjects []string
	for _, r := range revs {
		if r.CommitID == commitID {
			continue
		}
		if s := r.Summary(); s != "" {
			subjects = append(subjects, s)
		}
	}
	if len(subjects) == 0 {
		return nil, "empty", nil
	}
	return subjects, "", nil
}

// DiffSingleFileGitPrefix 通过采集器共享并发上限读取单文件 git diff 前缀。
func (cc *ChangeCollector) DiffSingleFileGitPrefix(ctx context.Context, opID, rev, filePath string, maxBytes int64) (DiffResult, error) {
	if maxBytes <= 0 {
		maxBytes = cc.opts.PatchPrefixBytes
	}
	if err := cc.acquire(ctx); err != nil {
		return DiffResult{}, err
	}
	defer cc.release()
	return cc.client.DiffSingleFileGitPrefix(ctx, opID, rev, filePath, maxBytes)
}

// BuildSelectedPartialPatch 通过采集器共享并发上限校验并提取局部补丁。
func (cc *ChangeCollector) BuildSelectedPartialPatch(ctx context.Context, opID, commitID string, change PartialChange, maxBytes int64) (ScopedPartialPatch, error) {
	opID, commitID, err := validateSnapshotIDs(opID, commitID)
	if err != nil {
		return ScopedPartialPatch{}, err
	}
	if change.OpID != opID || change.CommitID != commitID {
		return ScopedPartialPatch{}, fmt.Errorf("partial selection %q belongs to different snapshot: %w", change.Path, ErrSelectionStale)
	}
	scoped, err := ExtractSelectedPartialPatch(change)
	if err != nil {
		return ScopedPartialPatch{}, err
	}
	if maxBytes <= 0 {
		maxBytes = cc.opts.PatchPrefixBytes
	}
	if err := cc.acquire(ctx); err != nil {
		return ScopedPartialPatch{}, err
	}
	diffRes, diffErr := cc.client.DiffSingleFileGit(ctx, opID, commitID, change.Path, maxBytes)
	cc.release()
	if diffErr != nil {
		return ScopedPartialPatch{}, diffErr
	}
	return verifySelectedPartialPatch(scoped, change.Patch, diffRes)
}

// FileSide 标识差异文件的旧侧或新侧。
type FileSide uint8

const (
	FileSideOld FileSide = iota + 1
	FileSideNew
)

// CommitParentsInfo 记录提交在指定 opID 下的父提交基线信息。
type CommitParentsInfo struct {
	OpID              string
	CommitID          string
	Parents           []string
	HasExactOldBase   bool
	OldBaseRev        string
	BaselineAmbiguous bool
}

// InspectCommitParents 只读查询 commitID 在 opID 下的父提交列表并判定旧侧基线是否唯一。
func (cc *ChangeCollector) InspectCommitParents(ctx context.Context, opID, commitID string) (CommitParentsInfo, error) {
	opID, commitID, err := validateSnapshotIDs(opID, commitID)
	if err != nil {
		return CommitParentsInfo{}, err
	}
	key := opID + "\x00" + commitID
	cc.parentsMu.Lock()
	if cached, ok := cc.parentsCache[key]; ok {
		cc.parentsMu.Unlock()
		cached.Parents = slices.Clone(cached.Parents)
		return cached, nil
	}
	cc.parentsMu.Unlock()

	res, err := cc.runLimited(ctx, RunRequest{
		Dir:            cc.client.RepoPath,
		Args:           []string{"log", "--at-op=" + opID, "--no-graph", "-n", "1", "-r", commitID, "-T", `json(parents.map(|p| p.commit_id())) ++ "\n"`},
		MaxStdoutBytes: cappedStdoutLimit(cc.opts.MetadataMaxBytes),
	})
	if err != nil {
		return CommitParentsInfo{}, err
	}
	if err := resultError("jj log parents", res); err != nil {
		return CommitParentsInfo{}, err
	}
	if res.StdoutTruncated || (cc.opts.MetadataMaxBytes > 0 && res.StdoutTotal > cc.opts.MetadataMaxBytes) {
		return CommitParentsInfo{}, fmt.Errorf("commit parents output truncated for %s: %w", commitID, ErrSourceTruncated)
	}
	line := strings.TrimSpace(res.Stdout)
	if line == "" {
		return CommitParentsInfo{}, fmt.Errorf("commit %s not found at op %s: %w", commitID, opID, ErrSelectionStale)
	}
	var parents []string
	if err := json.Unmarshal([]byte(line), &parents); err != nil {
		return CommitParentsInfo{}, fmt.Errorf("parse commit parents: %w", err)
	}
	info := CommitParentsInfo{
		OpID:     opID,
		CommitID: commitID,
		Parents:  parents,
	}
	switch len(parents) {
	case 0:
		info.HasExactOldBase = false
	case 1:
		info.HasExactOldBase = true
		info.OldBaseRev = parents[0]
	default:
		info.BaselineAmbiguous = true
	}

	cc.parentsMu.Lock()
	cached := info
	cached.Parents = slices.Clone(info.Parents)
	cc.parentsCache[key] = cached
	cc.parentsMu.Unlock()
	return info, nil
}

// ReadDiffFileSide 按文件状态、基线校验、单文件上限与采集器累计预算读取文件单侧原始字节。
// 错误消息绝不包含文件内容。合并提交请求旧侧时返回 ErrBaselineAmbiguous。
func (cc *ChangeCollector) ReadDiffFileSide(ctx context.Context, opID, commitID string, file ChangedFile, side FileSide) (FileContentResult, error) {
	opID, commitID, err := validateSnapshotIDs(opID, commitID)
	if err != nil {
		return FileContentResult{}, err
	}
	if side != FileSideOld && side != FileSideNew {
		return FileContentResult{}, fmt.Errorf("unknown file side %d: %w", side, ErrInvalidScope)
	}

	var rev, targetPath string
	switch side {
	case FileSideNew:
		if file.Status == FileDeleted {
			return FileContentResult{Path: file.Path, Missing: true}, nil
		}
		targetPath, err = validateScopePath(file.Path)
		if err != nil {
			return FileContentResult{}, err
		}
		rev = commitID
	case FileSideOld:
		if file.Status == FileAdded {
			return FileContentResult{Path: file.Path, Missing: true}, nil
		}
		if file.Status == FileRenamed || file.Status == FileCopied {
			if strings.TrimSpace(file.OldPath) == "" {
				return FileContentResult{}, fmt.Errorf("missing old path for %s file %q: %w", file.Status, file.Path, ErrInvalidScope)
			}
			targetPath, err = validateScopePath(file.OldPath)
		} else {
			rawOld := file.Path
			if file.OldPath != "" {
				rawOld = file.OldPath
			}
			targetPath, err = validateScopePath(rawOld)
		}
		if err != nil {
			return FileContentResult{}, err
		}
		parents, err := cc.InspectCommitParents(ctx, opID, commitID)
		if err != nil {
			return FileContentResult{}, err
		}
		if parents.BaselineAmbiguous {
			return FileContentResult{Path: targetPath}, fmt.Errorf("cannot resolve unambiguous old baseline for merge commit %s (%s): %w", commitID, targetPath, ErrBaselineAmbiguous)
		}
		if !parents.HasExactOldBase {
			return FileContentResult{Path: targetPath, Missing: true}, nil
		}
		rev = parents.OldBaseRev
	}

	// 在调用子进程前乐观预留预算，保证并发调用也不突破 SourceTotalBytes。
	perFileMax := cc.opts.SourceFileMaxBytes
	totalMax := cc.opts.SourceTotalBytes
	cc.budgetMu.Lock()
	remaining := totalMax - cc.sourceUsed
	if remaining <= 0 {
		cc.budgetMu.Unlock()
		return FileContentResult{Path: targetPath, Truncated: true}, fmt.Errorf("source budget exhausted reading %q: %w", targetPath, ErrSourceBudgetExceeded)
	}
	readLimit := min(perFileMax, remaining)
	cc.sourceUsed += readLimit
	cc.budgetMu.Unlock()

	refund := func(actualUsed int64) {
		if actualUsed < 0 {
			actualUsed = 0
		}
		if actualUsed > readLimit {
			actualUsed = readLimit
		}
		cc.budgetMu.Lock()
		cc.sourceUsed -= readLimit - actualUsed
		cc.budgetMu.Unlock()
	}

	if err := cc.acquire(ctx); err != nil {
		refund(0)
		return FileContentResult{}, err
	}
	out, showErr := cc.client.FileShowBytes(ctx, opID, rev, targetPath, readLimit)
	cc.release()
	if showErr != nil {
		refund(0)
		return FileContentResult{}, showErr
	}
	if out.Missing {
		refund(0)
		return out, nil
	}
	if out.Truncated {
		refund(readLimit)
		if readLimit < perFileMax {
			return FileContentResult{Path: targetPath, SizeBytes: out.SizeBytes, Truncated: true},
				fmt.Errorf("source read for %q exceeded remaining total budget: %w", targetPath, ErrSourceBudgetExceeded)
		}
		return FileContentResult{Path: targetPath, SizeBytes: out.SizeBytes, Truncated: true},
			fmt.Errorf("source read for %q exceeded %d bytes: %w", targetPath, perFileMax, ErrSourceTruncated)
	}
	refund(int64(len(out.Data)))
	return out, nil
}

func validateSnapshotIDs(opID, commitID string) (string, string, error) {
	if !isSafeSnapshotToken(opID) {
		return "", "", fmt.Errorf("opID is required and must be a safe identifier: %w", ErrInvalidScope)
	}
	if !isSafeSnapshotToken(commitID) {
		return "", "", fmt.Errorf("commitID is required and must be a safe identifier: %w", ErrInvalidScope)
	}
	return opID, commitID, nil
}

// isSafeSnapshotToken 允许十六进制提交/操作 ID 及简短测试标识，拒绝空白、前导 '-' 与 revset 元字符。
func isSafeSnapshotToken(s string) bool {
	if s == "" || s[0] == '-' {
		return false
	}
	for i := 0; i < len(s); i++ {
		b := s[i]
		if (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_' || b == '-' {
			continue
		}
		return false
	}
	return true
}

type diffStatInfo struct {
	known   bool
	approx  bool
	binary  bool
	added   int
	deleted int
}

func parseDiffStatInfo(files []ChangedFile, statOut string) []diffStatInfo {
	out := make([]diffStatInfo, len(files))
	indexByPath := make(map[string]int, len(files)*2)
	for i, f := range files {
		indexByPath[f.Path] = i
		if f.OldPath != "" {
			indexByPath[fmt.Sprintf("{%s => %s}", f.OldPath, f.Path)] = i
			indexByPath[fmt.Sprintf("%s => %s", f.OldPath, f.Path)] = i
		}
	}
	for _, raw := range strings.Split(statOut, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" {
			continue
		}
		if m := statBinaryRe.FindStringSubmatch(line); len(m) == 2 {
			path := normalizeRepoPath(m[1])
			if idx, ok := matchStatPath(indexByPath, files, path); ok {
				out[idx].binary = true
			}
			continue
		}
		if m := statChangesRe.FindStringSubmatch(line); len(m) == 4 {
			path := normalizeRepoPath(m[1])
			idx, ok := matchStatPath(indexByPath, files, path)
			if !ok {
				continue
			}
			plus := strings.Count(m[3], "+")
			minus := strings.Count(m[3], "-")
			total, _ := strconv.Atoi(m[2])
			if total == 0 && plus+minus == 0 {
				out[idx].known = true
				continue
			}
			if plus+minus > 0 {
				if plus+minus == total {
					out[idx].known = true
					out[idx].approx = false
					out[idx].added = plus
					out[idx].deleted = minus
				} else if total > 0 {
					out[idx].known = true
					out[idx].approx = true
					out[idx].added = (total*plus + (plus+minus)/2) / (plus + minus)
					out[idx].deleted = total - out[idx].added
				}
			}
		}
	}
	return out
}
