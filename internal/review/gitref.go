package review

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"jjgo/internal/jj"
)

const (
	// ReviewRef 是用于存储评审记录的隐藏 Git 引用，不会影响分支或工作树。
	ReviewRef = "refs/jjgo/review"

	reviewRemoteTempRefPrefix = "refs/jjgo/review-sync-tmp-"
	maxReviewRefAttempts      = 3
	defaultGitTimeout         = 30 * time.Second
	defaultGitWaitDelay       = 2 * time.Second
	defaultRemoteSync         = 120 * time.Second

	// maxReviewBlobBytes 限制单个评审记录 Blob 大小；maxReviewTotalBytes 限制单次读取引用时的总大小；
	// maxGitStdoutBytes / maxGitStderrBytes 限制底层 git 子进程输出缓冲上限，防止异常或恶意引用耗尽内存。
	maxReviewBlobBytes  = int64(1 << 20)   // 1 MiB
	maxReviewTotalBytes = int64(100 << 20) // 100 MiB
	maxGitStdoutBytes   = int(128 << 20)   // 128 MiB（给 cat-file 头部及单次批处理留出余量）
	maxGitStderrBytes   = int(1 << 20)     // 1 MiB
)

var errReviewRefChanged = errors.New("review ref changed concurrently")

type treeEntry struct {
	mode string
	typ  string
	sha  string
}

// GitRefBackend 通过 Git 底层命令在 refs/jjgo/review 中存储和同步按评审人隔离的评审记录。
type GitRefBackend struct {
	gitBinary     string
	gitDir        string
	remoteTimeout time.Duration
	mu            sync.Mutex
}

// cappedBuffer 限制最多保留 limit 字节的输出，同时丢弃多余字节避免子进程因 EPIPE 异常退出。
type cappedBuffer struct {
	data      []byte
	limit     int
	truncated bool
}

// NewGitRefBackend 创建一个绑定到 gitDir（来自 `jj git root` 或 `.git`）的 GitRefBackend。
func NewGitRefBackend(gitDir string, remoteTimeout time.Duration) *GitRefBackend {
	if remoteTimeout <= 0 {
		remoteTimeout = defaultRemoteSync
	}
	return &GitRefBackend{
		gitBinary:     "git",
		gitDir:        filepath.Clean(gitDir),
		remoteTimeout: remoteTimeout,
	}
}

// GitDir 返回配置的 Git 仓库目录。
func (b *GitRefBackend) GitDir() string {
	if b == nil {
		return ""
	}
	return b.gitDir
}

// LoadAll 读取存储在 refs/jjgo/review 下的所有评审记录。
func (b *GitRefBackend) LoadAll(ctx context.Context) ([]Record, error) {
	if b == nil || b.gitDir == "" {
		return nil, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	_, _, recs, err := b.loadRefRecordsLocked(ctx, ReviewRef)
	if err != nil {
		return nil, err
	}
	return recordsFromMap(recs), nil
}

// UpsertRecords 在不触碰工作树或索引的情况下，向 refs/jjgo/review 写入或更新记录。
func (b *GitRefBackend) UpsertRecords(ctx context.Context, records []Record) error {
	if b == nil || b.gitDir == "" || len(records) == 0 {
		return nil
	}
	var valid []Record
	for _, r := range records {
		if !isSafeID(r.ChangeID) {
			return fmt.Errorf("invalid review change ID %q", r.ChangeID)
		}
		valid = append(valid, cloneRecord(r))
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	return b.upsertLocked(ctx, valid, 0)
}

// PushRemote 将 refs/jjgo/review 推送到指定的 Git 远端（默认为 "origin"）。
func (b *GitRefBackend) PushRemote(ctx context.Context, remote string) error {
	if b == nil || b.gitDir == "" {
		return nil
	}
	remote = strings.TrimSpace(remote)
	if remote == "" {
		remote = "origin"
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	commitSHA, err := b.resolveRefLocked(ctx, ReviewRef)
	if err != nil || commitSHA == "" {
		return err
	}
	return b.pushRefLocked(ctx, remote)
}

// SyncRemote 拉取远端 refs/jjgo/review，合并记录（UpdatedAt 最新者优先）并推回。
// 推送失败时会连同错误一并返回本地已有的记录。
func (b *GitRefBackend) SyncRemote(ctx context.Context, remote string) ([]Record, error) {
	if b == nil || b.gitDir == "" {
		return nil, nil
	}
	remote = strings.TrimSpace(remote)
	if remote == "" {
		remote = "origin"
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	// 该互斥锁仅保护当前 backend 实例，不保护共享同一 Git 目录的其他进程。
	tempRef := reviewRemoteTempRefPrefix + strings.ToLower(rand.Text())
	defer func() {
		_ = b.deleteRefLocked(context.Background(), tempRef)
	}()

	fetched, err := b.fetchRefLocked(ctx, remote, tempRef)
	if err != nil {
		return nil, err
	}

	var records []Record
	for range maxReviewRefAttempts {
		records, err = b.syncFetchedRefLocked(ctx, remote, tempRef, fetched)
		if !errors.Is(err, errReviewRefChanged) || ctx.Err() != nil {
			return records, err
		}
	}
	return records, err
}

func (b *GitRefBackend) syncFetchedRefLocked(ctx context.Context, remote, tempRef string, fetched bool) ([]Record, error) {
	localCommit, localEntries, localRecs, err := b.loadRefRecordsLocked(ctx, ReviewRef)
	if err != nil {
		return nil, err
	}

	if !fetched {
		var pushErr error
		if localCommit != "" {
			pushErr = b.pushRefLocked(ctx, remote)
		}
		return recordsFromMap(localRecs), pushErr
	}

	remoteCommit, remoteEntries, remoteRecs, err := b.loadRefRecordsLocked(ctx, tempRef)
	if err != nil {
		return nil, err
	}

	if localCommit == remoteCommit && localCommit != "" {
		return recordsFromMap(localRecs), nil
	}

	mergedEntries := make(map[string]treeEntry, len(localEntries)+len(remoteEntries))
	mergedRecs := make(map[string]Record, len(localRecs)+len(remoteRecs))
	changedLocal := localCommit == ""

	for path, ent := range localEntries {
		mergedEntries[path] = ent
		if r, ok := localRecs[path]; ok {
			mergedRecs[path] = r
		}
	}
	for path, rEnt := range remoteEntries {
		lEnt, hasLocal := mergedEntries[path]
		if !hasLocal {
			mergedEntries[path] = rEnt
			if rr, ok := remoteRecs[path]; ok {
				mergedRecs[path] = rr
			}
			changedLocal = true
			continue
		}
		if lEnt.sha == rEnt.sha {
			continue
		}
		lr, localValid := localRecs[path]
		rr, remoteValid := remoteRecs[path]
		if remoteValid && (!localValid || recordWins(rr, lr) || (rr.UpdatedAt.Equal(lr.UpdatedAt) && !recordWins(lr, rr) && rEnt.sha > lEnt.sha)) {
			mergedEntries[path] = rEnt
			mergedRecs[path] = rr
			changedLocal = true
		}
	}

	if changedLocal || localCommit != remoteCommit {
		rootTree, err := b.buildTreeLocked(ctx, mergedEntries)
		if err != nil {
			return nil, err
		}
		var parents []string
		if localCommit != "" {
			parents = append(parents, localCommit)
		}
		if remoteCommit != "" && remoteCommit != localCommit {
			parents = append(parents, remoteCommit)
		}
		newCommit, err := b.commitTreeLocked(ctx, rootTree, parents, "jjgo: sync review records")
		if err != nil {
			return nil, err
		}
		if err := b.updateRefCASLocked(ctx, ReviewRef, newCommit, localCommit); err != nil {
			return nil, err
		}
	}

	return recordsFromMap(mergedRecs), b.pushRefLocked(ctx, remote)
}

func (b *GitRefBackend) upsertLocked(ctx context.Context, records []Record, attempt int) error {
	oldCommit, entries, existing, err := b.loadRefRecordsLocked(ctx, ReviewRef)
	if err != nil {
		return err
	}
	if entries == nil {
		entries = make(map[string]treeEntry)
	}
	if existing == nil {
		existing = make(map[string]Record)
	}

	changed := false
	for _, rec := range records {
		relPath := reviewerKey(rec.Reviewer) + "/" + rec.ChangeID + ".json"
		// 本地快照可能落后于被其他同步或评审编辑更新后的 Git 引用。
		if prev, ok := existing[relPath]; ok && !rec.UpdatedAt.After(prev.UpdatedAt) {
			continue
		}
		data, err := json.MarshalIndent(rec, "", "  ")
		if err != nil {
			return fmt.Errorf("marshal review record: %w", err)
		}
		data = append(data, '\n')
		blobSHA, err := b.hashObjectLocked(ctx, data)
		if err != nil {
			return err
		}
		entries[relPath] = treeEntry{
			mode: "100644",
			typ:  "blob",
			sha:  blobSHA,
		}
		existing[relPath] = rec
		changed = true
	}
	if !changed {
		return nil
	}

	rootTree, err := b.buildTreeLocked(ctx, entries)
	if err != nil {
		return err
	}
	var parents []string
	if oldCommit != "" {
		parents = []string{oldCommit}
	}
	newCommit, err := b.commitTreeLocked(ctx, rootTree, parents, "jjgo: update review records")
	if err != nil {
		return err
	}
	if err := b.updateRefCASLocked(ctx, ReviewRef, newCommit, oldCommit); err != nil {
		if errors.Is(err, errReviewRefChanged) && attempt+1 < maxReviewRefAttempts && ctx.Err() == nil {
			return b.upsertLocked(ctx, records, attempt+1)
		}
		return err
	}
	return nil
}

func (b *GitRefBackend) loadRefRecordsLocked(ctx context.Context, ref string) (string, map[string]treeEntry, map[string]Record, error) {
	commitSHA, err := b.resolveRefLocked(ctx, ref)
	if err != nil || commitSHA == "" {
		return "", nil, nil, err
	}

	// -l 会附加对象大小，以便在 cat-file 将对象载入内存前拒绝超大记录。
	stdout, stderr, _, err := b.runGit(ctx, false, nil, "ls-tree", "-r", "-l", "-z", commitSHA)
	if err != nil {
		return "", nil, nil, fmt.Errorf("git ls-tree %s: %s (%w)", ref, strings.TrimSpace(stderr), err)
	}

	entries := make(map[string]treeEntry)
	var shas []string
	shaToPaths := make(map[string][]string)
	var totalSize int64

	for _, chunk := range strings.Split(stdout, "\x00") {
		if chunk == "" {
			continue
		}
		tabIdx := strings.IndexByte(chunk, '\t')
		if tabIdx <= 0 {
			continue
		}
		meta := strings.Fields(chunk[:tabIdx])
		path := chunk[tabIdx+1:]
		if len(meta) < 3 || path == "" {
			continue
		}
		ent := treeEntry{mode: meta[0], typ: meta[1], sha: meta[2]}
		entries[path] = ent
		reviewer, filename, nested := strings.Cut(path, "/")
		if ent.typ != "blob" || (ent.mode != "100644" && ent.mode != "100755") || !nested || reviewer == "" ||
			!strings.HasSuffix(filename, ".json") || !isSafeID(strings.TrimSuffix(filename, ".json")) {
			continue
		}
		if _, seen := shaToPaths[ent.sha]; !seen {
			size := int64(-1)
			if len(meta) >= 4 {
				if n, convErr := strconv.ParseInt(meta[3], 10, 64); convErr == nil {
					size = n
				}
			}
			if size >= 0 && ((maxReviewBlobBytes > 0 && size > maxReviewBlobBytes) ||
				(maxReviewTotalBytes > 0 && totalSize+size > maxReviewTotalBytes)) {
				// 超大记录：保留其树条目，但绝不加载其内容。
				shaToPaths[ent.sha] = append(shaToPaths[ent.sha], path)
				continue
			}
			shas = append(shas, ent.sha)
			if size > 0 {
				totalSize += size
			}
		}
		shaToPaths[ent.sha] = append(shaToPaths[ent.sha], path)
	}

	recs := make(map[string]Record, len(entries))
	if len(shas) == 0 {
		return commitSHA, entries, recs, nil
	}

	var batchInput bytes.Buffer
	for _, s := range shas {
		batchInput.WriteString(s)
		batchInput.WriteByte('\n')
	}
	batchOut, err := b.runGitRaw(ctx, false, batchInput.Bytes(), "cat-file", "--batch")
	if err != nil {
		return "", nil, nil, err
	}
	parsedBlobs, err := parseCatFileBatch(batchOut, maxReviewBlobBytes, maxReviewTotalBytes)
	if err != nil {
		return "", nil, nil, err
	}
	for sha, raw := range parsedBlobs {
		var rec Record
		if err := json.Unmarshal(raw, &rec); err != nil {
			continue
		}
		for _, p := range shaToPaths[sha] {
			if isSafeID(rec.ChangeID) && p == reviewerKey(rec.Reviewer)+"/"+rec.ChangeID+".json" {
				recs[p] = cloneRecord(rec)
			}
		}
	}
	return commitSHA, entries, recs, nil
}

func (b *GitRefBackend) fetchRefLocked(ctx context.Context, remote, tempRef string) (bool, error) {
	spec := ReviewRef + ":" + tempRef
	_, stderr, _, err := b.runGit(ctx, true, nil, "fetch", "--no-tags", "--no-prune", "--no-write-fetch-head", "--refmap=", "--", remote, spec)
	if err == nil {
		return true, nil
	}
	// 远端还没有 refs/jjgo/review 是首次同步的正常情况，必须与真正的 fetch 失败区分。
	// 判定只看 ls-remote 的 refname，不匹配 git 的 stderr 文案——该文案随 locale 变化
	// （中文环境输出「致命错误：无法找到远程引用 …」，英文环境输出 "couldn't find remote ref"）。
	exists, lsErr := b.remoteRefExistsLocked(ctx, remote, ReviewRef)
	if lsErr == nil && !exists {
		return false, nil
	}
	return false, fmt.Errorf("git fetch %s %s: %s (%w)", jj.RedactRemoteURLs(remote), ReviewRef, strings.TrimSpace(stderr), err)
}

// remoteRefExistsLocked 用 ls-remote 判断远端是否存在给定引用：命令成功且输出含精确的 refname 才算存在。
func (b *GitRefBackend) remoteRefExistsLocked(ctx context.Context, remote, ref string) (bool, error) {
	stdout, stderr, _, err := b.runGit(ctx, true, nil, "ls-remote", "--refs", "--", remote, ref)
	if err != nil {
		return false, fmt.Errorf("git ls-remote %s %s: %s (%w)", jj.RedactRemoteURLs(remote), ref, strings.TrimSpace(stderr), err)
	}
	return lsRemoteRefPresent(stdout, ref), nil
}

// lsRemoteRefPresent 报告 ls-remote 输出中是否含精确等于 ref 的引用行。
// ls-remote 的模式匹配是后缀式的（refs/jjgo/review 也会命中 refs/foo/refs/jjgo/review），
// 因此逐行比对完整 refname，而不是只看输出是否非空。
func lsRemoteRefPresent(stdout, ref string) bool {
	for _, line := range strings.Split(stdout, "\n") {
		if _, name, ok := strings.Cut(line, "\t"); ok && strings.TrimSpace(name) == ref {
			return true
		}
	}
	return false
}

func (b *GitRefBackend) pushRefLocked(ctx context.Context, remote string) error {
	spec := ReviewRef + ":" + ReviewRef
	_, stderr, _, err := b.runGit(ctx, true, nil, "push", "--no-follow-tags", "--no-mirror", "--", remote, spec)
	if err != nil {
		return fmt.Errorf("git push %s %s: %s (%w)", jj.RedactRemoteURLs(remote), ReviewRef, strings.TrimSpace(stderr), err)
	}
	return nil
}

func (b *GitRefBackend) updateRefCASLocked(ctx context.Context, ref, newCommit, oldCommit string) error {
	args := []string{"update-ref", ref, newCommit, oldCommit}
	var input []byte
	if oldCommit == "" {
		// create 事务在任一对象格式（SHA-1/SHA-256）下均可表达旧值不存在。
		args = []string{"update-ref", "--stdin"}
		input = []byte("create " + ref + " " + newCommit + "\n")
	}
	_, stderr, _, err := b.runGit(ctx, false, input, args...)
	if err != nil {
		if ctx.Err() == nil {
			current, resolveErr := b.resolveRefLocked(ctx, ref)
			if resolveErr == nil && current != oldCommit {
				return fmt.Errorf("%w: git update-ref %s: %s", errReviewRefChanged, ref, strings.TrimSpace(stderr))
			}
		}
		return fmt.Errorf("git update-ref %s: %s (%w)", ref, strings.TrimSpace(stderr), err)
	}
	return nil
}

func (b *GitRefBackend) resolveRefLocked(ctx context.Context, ref string) (string, error) {
	stdout, stderr, code, err := b.runGit(ctx, false, nil, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if err != nil {
		if code == 1 && strings.TrimSpace(stderr) == "" {
			return "", nil
		}
		return "", fmt.Errorf("git rev-parse %s: %s (%w)", ref, strings.TrimSpace(stderr), err)
	}
	return strings.TrimSpace(stdout), nil
}

func (b *GitRefBackend) deleteRefLocked(ctx context.Context, ref string) error {
	_, _, _, err := b.runGit(ctx, false, nil, "update-ref", "-d", ref)
	return err
}

func parseCatFileBatch(data []byte, maxBlobSize, maxTotalSize int64) (map[string][]byte, error) {
	out := make(map[string][]byte)
	r := bufio.NewReader(bytes.NewReader(data))
	var total int64
	for {
		header, err := r.ReadString('\n')
		if errors.Is(err, io.EOF) && header == "" {
			break
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("read git cat-file header: %w", err)
		}
		header = strings.TrimRight(header, "\r\n")
		if header == "" {
			continue
		}
		parts := strings.Fields(header)
		if len(parts) < 3 || parts[1] == "missing" {
			continue
		}
		size, convErr := strconv.Atoi(parts[2])
		if convErr != nil || size < 0 {
			return nil, fmt.Errorf("invalid git cat-file size in %q", header)
		}
		// 跳过超大 blob，避免将其载荷缓冲到内存中。
		if (maxBlobSize > 0 && int64(size) > maxBlobSize) || (maxTotalSize > 0 && total+int64(size) > maxTotalSize) {
			if _, discardErr := io.CopyN(io.Discard, r, int64(size)); discardErr != nil {
				return nil, fmt.Errorf("discard oversized git cat-file body: %w", discardErr)
			}
			_, _ = r.ReadByte()
			continue
		}
		buf := make([]byte, size)
		if _, readErr := io.ReadFull(r, buf); readErr != nil {
			return nil, fmt.Errorf("read git cat-file body: %w", readErr)
		}
		// 消费对象载荷之后的结尾换行符。
		_, _ = r.ReadByte()
		out[parts[0]] = buf
		total += int64(size)
	}
	return out, nil
}

func (b *GitRefBackend) hashObjectLocked(ctx context.Context, content []byte) (string, error) {
	stdout, stderr, _, err := b.runGit(ctx, false, content, "hash-object", "-w", "--stdin")
	if err != nil {
		return "", fmt.Errorf("git hash-object: %s (%w)", strings.TrimSpace(stderr), err)
	}
	sha := strings.TrimSpace(stdout)
	if sha == "" {
		return "", errors.New("git hash-object returned empty sha")
	}
	return sha, nil
}

func (b *GitRefBackend) buildTreeLocked(ctx context.Context, entries map[string]treeEntry) (string, error) {
	byDir := make(map[string]map[string]treeEntry)
	rootEntries := make(map[string]treeEntry)

	for path, ent := range entries {
		slash := strings.IndexByte(path, '/')
		if slash < 0 {
			rootEntries[path] = ent
			continue
		}
		dir := path[:slash]
		name := path[slash+1:]
		if byDir[dir] == nil {
			byDir[dir] = make(map[string]treeEntry)
		}
		byDir[dir][name] = ent
	}

	dirs := make([]string, 0, len(byDir))
	for d := range byDir {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)

	for _, d := range dirs {
		if _, conflict := rootEntries[d]; conflict {
			return "", fmt.Errorf("review tree path %q is both a file and a directory", d)
		}
		subTreeSHA, err := b.buildTreeLocked(ctx, byDir[d])
		if err != nil {
			return "", err
		}
		rootEntries[d] = treeEntry{mode: "040000", typ: "tree", sha: subTreeSHA}
	}
	return b.mktreeLocked(ctx, rootEntries)
}

func (b *GitRefBackend) mktreeLocked(ctx context.Context, entries map[string]treeEntry) (string, error) {
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	sort.Strings(names)

	var buf bytes.Buffer
	for _, name := range names {
		ent := entries[name]
		fmt.Fprintf(&buf, "%s %s %s\t%s\x00", ent.mode, ent.typ, ent.sha, name)
	}
	stdout, stderr, _, err := b.runGit(ctx, false, buf.Bytes(), "mktree", "-z")
	if err != nil {
		return "", fmt.Errorf("git mktree: %s (%w)", strings.TrimSpace(stderr), err)
	}
	sha := strings.TrimSpace(stdout)
	if sha == "" {
		return "", errors.New("git mktree returned empty sha")
	}
	return sha, nil
}

func (b *GitRefBackend) commitTreeLocked(ctx context.Context, treeSHA string, parents []string, msg string) (string, error) {
	args := []string{"commit-tree", treeSHA}
	for _, p := range parents {
		if strings.TrimSpace(p) != "" {
			args = append(args, "-p", p)
		}
	}
	args = append(args, "-m", msg)
	stdout, stderr, code, err := b.runGit(ctx, false, nil, args...)
	if err != nil && code == 128 && ctx.Err() == nil {
		// 针对缺少 Git user.name/user.email 的纯 JJ 环境（或 user.useConfigOnly=true），
		// 使用确定的回退作者/提交者身份重试。
		fallbackOut, fallbackStderr, _, fallbackErr := b.runGitWithEnv(ctx, false, withFallbackGitIdentityEnv(os.Environ()), nil, args...)
		if fallbackErr == nil {
			stdout, stderr, err = fallbackOut, fallbackStderr, nil
		}
	}
	if err != nil {
		return "", fmt.Errorf("git commit-tree: %s (%w)", strings.TrimSpace(stderr), err)
	}
	sha := strings.TrimSpace(stdout)
	if sha == "" {
		return "", errors.New("git commit-tree returned empty sha")
	}
	return sha, nil
}

func (b *GitRefBackend) runGit(ctx context.Context, remote bool, stdin []byte, args ...string) (string, string, int, error) {
	return b.runGitWithEnv(ctx, remote, nil, stdin, args...)
}

func (b *GitRefBackend) runGitWithEnv(ctx context.Context, remote bool, env []string, stdin []byte, args ...string) (string, string, int, error) {
	stdout, stderr, code, err := b.execGit(ctx, remote, env, stdin, args...)
	if remote {
		return jj.RedactRemoteURLs(string(stdout)), jj.RedactRemoteURLs(string(stderr)), code, err
	}
	return string(stdout), string(stderr), code, err
}

func (b *GitRefBackend) runGitRaw(ctx context.Context, remote bool, stdin []byte, args ...string) ([]byte, error) {
	stdout, stderr, _, err := b.execGit(ctx, remote, nil, stdin, args...)
	if err != nil {
		return nil, fmt.Errorf("git %s: %s (%w)", strings.Join(args, " "), strings.TrimSpace(string(stderr)), err)
	}
	return stdout, nil
}

func (b *GitRefBackend) execGit(ctx context.Context, remote bool, env []string, stdin []byte, args ...string) ([]byte, []byte, int, error) {
	timeout := defaultGitTimeout
	if remote {
		timeout = b.remoteTimeout
		if timeout <= 0 {
			timeout = defaultRemoteSync
		}
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	fullArgs := make([]string, 0, len(args)+2)
	fullArgs = append(fullArgs, "--git-dir", b.gitDir)
	fullArgs = append(fullArgs, args...)

	cmd := exec.CommandContext(runCtx, b.gitBinary, fullArgs...)
	cmd.WaitDelay = defaultGitWaitDelay
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	if env != nil {
		cmd.Env = env
	} else if remote {
		cmd.Env = nonInteractiveGitEnv(os.Environ())
	}

	stdout := cappedBuffer{limit: maxGitStdoutBytes}
	stderr := cappedBuffer{limit: maxGitStderrBytes}
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := runGitProcess(runCtx, cmd)
	if stdout.truncated {
		return nil, stderr.data, -1, fmt.Errorf("git output exceeded %d bytes", maxGitStdoutBytes)
	}
	exitCode := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
	}
	return stdout.data, stderr.data, exitCode, err
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if b.limit <= 0 {
		b.data = append(b.data, p...)
		return n, nil
	}
	remain := b.limit - len(b.data)
	take := min(n, remain)
	if take > 0 {
		b.data = append(b.data, p[:take]...)
	}
	if take < n {
		b.truncated = true
	}
	return n, nil
}

func withFallbackGitIdentityEnv(base []string) []string {
	defaults := map[string]string{
		"GIT_AUTHOR_NAME":     "jjgo",
		"GIT_AUTHOR_EMAIL":    "jjgo@local",
		"GIT_COMMITTER_NAME":  "jjgo",
		"GIT_COMMITTER_EMAIL": "jjgo@local",
	}
	present := make(map[string]bool, len(defaults))
	env := make([]string, 0, len(base)+len(defaults))
	for _, kv := range base {
		k, v, ok := strings.Cut(kv, "=")
		if ok {
			upperKey := strings.ToUpper(k)
			if _, managed := defaults[upperKey]; managed {
				if strings.TrimSpace(v) == "" {
					continue
				}
				present[upperKey] = true
			}
		}
		env = append(env, kv)
	}
	for _, key := range []string{"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL"} {
		if !present[key] {
			env = append(env, key+"="+defaults[key])
		}
	}
	return env
}

func nonInteractiveGitEnv(base []string) []string {
	env := make([]string, 0, len(base))
	for _, kv := range base {
		if !isStripGitEnv(strings.ToUpper(kv)) {
			env = append(env, kv)
		}
	}
	return jj.NonInteractiveGitEnv(env)
}

// isStripGitEnv 报告某环境变量（已转为大写且包含 '='）在执行远端 Git 底层命令前是否应被剥离。
func isStripGitEnv(upper string) bool {
	return strings.HasPrefix(upper, "GIT_CONFIG_") ||
		strings.HasPrefix(upper, "GIT_TRACE") ||
		strings.HasPrefix(upper, "GIT_CURL_VERBOSE")
}

func reviewerKey(reviewer string) string {
	norm := strings.ToLower(strings.TrimSpace(reviewer))
	if norm == "" {
		norm = "anonymous"
	}
	var prefix strings.Builder
	for _, r := range norm {
		if prefix.Len() >= 24 {
			break
		}
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-':
			prefix.WriteRune(r)
		case r == '@':
			prefix.WriteByte('_')
		default:
			prefix.WriteByte('-')
		}
	}
	sum := sha256.Sum256([]byte(norm))
	p := strings.Trim(prefix.String(), ".-_")
	if p == "" {
		p = "reviewer"
	}
	return p + "-" + hex.EncodeToString(sum[:4])
}

// isSafeID 校验评审记录 ChangeID 不为空且不含路径分隔符、NUL 或上级目录片段。
func isSafeID(id string) bool {
	if id == "" || strings.ContainsAny(id, "/\\\x00") || strings.Contains(id, "..") {
		return false
	}
	return true
}

func recordsFromMap(m map[string]Record) []Record {
	if len(m) == 0 {
		return nil
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]Record, 0, len(m))
	for _, k := range keys {
		out = append(out, cloneRecord(m[k]))
	}
	return out
}
