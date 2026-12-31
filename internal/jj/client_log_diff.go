package jj

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

const (
	logJSONLPrefix = `"{\"change_id\":" ++ json(change_id) ++ ` +
		`",\"change_id_short\":" ++ json(change_id.shortest().prefix()) ++ ` +
		`",\"change_offset\":" ++ json(change_offset) ++ ` +
		`",\"commit_id\":" ++ json(commit_id) ++ ` +
		`",\"commit_id_short\":" ++ json(commit_id.shortest().prefix()) ++ `

	logJSONLSuffix = `",\"parents\":" ++ json(parents.map(|p| p.commit_id())) ++ ` +
		`",\"description\":" ++ json(description) ++ ` +
		`",\"author_name\":" ++ json(author.name()) ++ ` +
		`",\"author_email\":" ++ json(author.email()) ++ ` +
		`",\"author_time\":" ++ json(author.timestamp().format("%Y-%m-%d %H:%M:%S %z")) ++ ` +
		`",\"mine\":" ++ json(mine) ++ ` +
		`",\"current_working_copy\":" ++ json(current_working_copy) ++ ` +
		`",\"working_copies\":" ++ json(working_copies) ++ ` +
		`",\"empty\":" ++ json(empty) ++ ` +
		`",\"conflict\":" ++ json(conflict) ++ ` +
		`",\"immutable\":" ++ json(immutable) ++ ` +
		`",\"divergent\":" ++ json(divergent) ++ ` +
		`",\"root\":" ++ json(root) ++ ` +
		`",\"local_bookmarks\":" ++ json(local_bookmarks) ++ ` +
		`",\"remote_bookmarks\":" ++ json(remote_bookmarks) ++ ` +
		`",\"tags\":" ++ json(tags) ++ "}\n"`

	logJSONLTemplate     = logJSONLPrefix + `",\"content_fingerprint\":" ++ json(hash(stringify(self.diff().git()))) ++ ` + logJSONLSuffix
	logLiteJSONLTemplate = logJSONLPrefix + logJSONLSuffix

	fingerprintJSONLTemplate = `"{\"commit_id\":" ++ json(commit_id) ++ ` +
		`",\"content_fingerprint\":" ++ json(hash(stringify(self.diff().git()))) ++ "}\n"`
)

var (
	statChangesRe = regexp.MustCompile(`^(.+?)\s+\|\s+(\d+)\s*([+-]*)$`)
	statBinaryRe  = regexp.MustCompile(`^(.+?)\s+\|\s+\(binary\)`)
)

// Log 在 opID 快照上按 revset 与 limit 原子读取修订列表（含内容指纹）。
func (c *Client) Log(ctx context.Context, opID, revset string, limit int) ([]Revision, error) {
	return c.logWithTemplate(ctx, opID, revset, limit, logJSONLTemplate)
}

// LogLite 在 opID 快照上原子读取修订列表，但不计算昂贵的逐提交 diff 指纹。
func (c *Client) LogLite(ctx context.Context, opID, revset string, limit int) ([]Revision, error) {
	return c.logWithTemplate(ctx, opID, revset, limit, logLiteJSONLTemplate)
}

// ContentFingerprints 在 opID 快照上为指定的 commitIDs 原子计算内容差异哈希。
func (c *Client) ContentFingerprints(ctx context.Context, opID string, commitIDs []string) (map[string]string, error) {
	if strings.TrimSpace(opID) == "" {
		return nil, errors.New("opID is required for ContentFingerprints")
	}
	seen := make(map[string]bool, len(commitIDs))
	terms := make([]string, 0, len(commitIDs))
	for _, id := range commitIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		terms = append(terms, "present("+id+")")
	}
	if len(terms) == 0 {
		return nil, nil
	}

	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{"log", "--at-op=" + opID, "--no-graph", "-r", strings.Join(terms, " | "), "-T", fingerprintJSONLTemplate},
	})
	if err := resultError("jj log fingerprints", res); err != nil {
		return nil, err
	}

	out := make(map[string]string, len(terms))
	scanner := bufio.NewScanner(strings.NewReader(res.Stdout))
	scanner.Buffer(make([]byte, 0, 16*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var item struct {
			CommitID           string `json:"commit_id"`
			ContentFingerprint string `json:"content_fingerprint"`
		}
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			return nil, fmt.Errorf("parse jj fingerprint JSONL line: %w", err)
		}
		if item.CommitID != "" && item.ContentFingerprint != "" {
			out[item.CommitID] = item.ContentFingerprint
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan jj fingerprint output: %w", err)
	}
	return out, nil
}

// RevisionFiles 在 opID 快照上加载 commitID 的变更文件摘要与行数统计。
func (c *Client) RevisionFiles(ctx context.Context, opID, commitID string) ([]ChangedFile, error) {
	if strings.TrimSpace(opID) == "" {
		return nil, errors.New("opID is required")
	}
	if strings.TrimSpace(commitID) == "" {
		return nil, errors.New("commitID is required")
	}
	return c.diffFilesAtOp(ctx, "jj diff --summary", []string{"diff", "--at-op=" + opID, "-r", commitID})
}

// DiffSingleFileGit 在 opID 与 commitID 快照上加载单文件 git 格式差异，并受字节上限保护。
func (c *Client) DiffSingleFileGit(ctx context.Context, opID, commitID, filePath string, maxBytes int64) (DiffResult, error) {
	return c.DiffSingleFileGitWithOptions(ctx, opID, commitID, filePath, maxBytes, false)
}

// DiffSingleFileGitWithOptions 加载单文件 git 格式差异，并支持忽略空白字符（-w）。
func (c *Client) DiffSingleFileGitWithOptions(ctx context.Context, opID, commitID, filePath string, maxBytes int64, ignoreWhitespace bool) (DiffResult, error) {
	if strings.TrimSpace(opID) == "" {
		return DiffResult{}, errors.New("opID is required")
	}
	if strings.TrimSpace(commitID) == "" {
		return DiffResult{}, errors.New("commitID is required")
	}
	normPath := normalizeRepoPath(filePath)
	if normPath == "" {
		return DiffResult{}, errors.New("filePath is required")
	}

	args := []string{"diff", "--at-op=" + opID, "-r", commitID, "--git"}
	if ignoreWhitespace {
		args = append(args, "-w")
	}
	args = append(args, "--", filesetPath(normPath))
	res := c.Runner.Run(ctx, RunRequest{
		Dir:            c.RepoPath,
		Args:           args,
		MaxStdoutBytes: cappedStdoutLimit(maxBytes),
	})
	if err := resultError("jj diff --git", res); err != nil {
		return DiffResult{}, err
	}

	return buildDiffResult(normPath, res, maxBytes), nil
}

// DiffSingleFileGitPrefix 在 opID 与 rev 快照上按字节上限读取单文件 git 差异前缀。
// 与 DiffSingleFileGit 不同，超限时保留已读取的完整行并标记 Truncated=true；二进制补丁始终清空正文。
func (c *Client) DiffSingleFileGitPrefix(ctx context.Context, opID, rev, filePath string, maxBytes int64) (DiffResult, error) {
	opID, rev, err := validateSnapshotIDs(opID, rev)
	if err != nil {
		return DiffResult{}, err
	}
	normPath := normalizeRepoPath(filePath)
	if _, err := validateScopePath(normPath); err != nil {
		return DiffResult{}, err
	}
	if maxBytes <= 0 {
		maxBytes = DefaultPatchPrefixMaxBytes
	}

	res := c.Runner.Run(ctx, RunRequest{
		Dir:            c.RepoPath,
		Args:           []string{"diff", "--at-op=" + opID, "-r", rev, "--git", "--", filesetPath(normPath)},
		MaxStdoutBytes: cappedStdoutLimit(maxBytes),
	})
	if err := resultError("jj diff --git", res); err != nil {
		return DiffResult{}, err
	}
	return buildDiffPrefixResult(normPath, res, maxBytes), nil
}

// DiffRangeFiles 在 opID 快照上加载 fromRev 到 toRev 之间的变更文件摘要与行数统计。
func (c *Client) DiffRangeFiles(ctx context.Context, opID, fromRev, toRev string) ([]ChangedFile, error) {
	if strings.TrimSpace(opID) == "" {
		return nil, errors.New("opID is required")
	}
	fromRev = strings.TrimSpace(fromRev)
	toRev = strings.TrimSpace(toRev)
	if fromRev == "" || toRev == "" {
		return nil, errors.New("both fromRev and toRev are required")
	}
	return c.diffFilesAtOp(ctx, "jj diff --from --to --summary", []string{"diff", "--at-op=" + opID, "--from", fromRev, "--to", toRev})
}

// DiffRangeSingleFileGit 在 opID 快照上加载 fromRev 到 toRev 之间单文件的 git 格式差异。
func (c *Client) DiffRangeSingleFileGit(ctx context.Context, opID, fromRev, toRev, filePath string, maxBytes int64) (DiffResult, error) {
	return c.DiffRangeSingleFileGitWithOptions(ctx, opID, fromRev, toRev, filePath, maxBytes, false)
}

// DiffRangeSingleFileGitWithOptions 加载区间 git 格式差异，并支持忽略空白字符（-w）。
func (c *Client) DiffRangeSingleFileGitWithOptions(ctx context.Context, opID, fromRev, toRev, filePath string, maxBytes int64, ignoreWhitespace bool) (DiffResult, error) {
	if strings.TrimSpace(opID) == "" {
		return DiffResult{}, errors.New("opID is required")
	}
	fromRev = strings.TrimSpace(fromRev)
	toRev = strings.TrimSpace(toRev)
	if fromRev == "" || toRev == "" {
		return DiffResult{}, errors.New("both fromRev and toRev are required")
	}
	normPath := normalizeRepoPath(filePath)
	if normPath == "" {
		return DiffResult{}, errors.New("filePath is required")
	}

	args := []string{"diff", "--at-op=" + opID, "--from", fromRev, "--to", toRev, "--git"}
	if ignoreWhitespace {
		args = append(args, "-w")
	}
	args = append(args, "--", filesetPath(normPath))
	res := c.Runner.Run(ctx, RunRequest{
		Dir:            c.RepoPath,
		Args:           args,
		MaxStdoutBytes: cappedStdoutLimit(maxBytes),
	})
	if err := resultError("jj diff --from --to --git", res); err != nil {
		return DiffResult{}, err
	}

	return buildDiffResult(normPath, res, maxBytes), nil
}

// FileShowBytes 在 opID 快照上读取 rev 中 filePath 的原始字节。
// 路径不存在时返回 Missing=true 与 nil 错误，以便并排预览平滑处理新增/删除文件。
func (c *Client) FileShowBytes(ctx context.Context, opID, rev, filePath string, maxBytes int64) (FileContentResult, error) {
	if strings.TrimSpace(opID) == "" {
		return FileContentResult{}, errors.New("opID is required")
	}
	rev = strings.TrimSpace(rev)
	if rev == "" {
		return FileContentResult{}, errors.New("rev is required")
	}
	normPath := normalizeRepoPath(filePath)
	if normPath == "" {
		return FileContentResult{}, errors.New("filePath is required")
	}

	req := RunRequest{
		Dir:            c.RepoPath,
		Args:           []string{"file", "show", "--at-op=" + opID, "--config", `templates.file_show=""`, "-r", rev, "--", filesetPath(normPath)},
		MaxStdoutBytes: cappedStdoutLimit(maxBytes),
	}
	var (
		res RunResult
		raw []byte
	)
	if br, ok := c.Runner.(bytesRunner); ok {
		res, raw = br.runBytes(ctx, req)
	} else {
		res = c.Runner.Run(ctx, req)
		if res.Err == nil {
			raw = []byte(res.Stdout)
		}
	}
	if res.Err != nil {
		if res.ExitCode == 1 && strings.HasPrefix(strings.TrimSpace(res.Stderr), "Error: No such path: ") {
			return FileContentResult{
				Path:    normPath,
				Missing: true,
			}, nil
		}
		return FileContentResult{}, resultError("jj file show", res)
	}

	sizeBytes := int64(len(raw))
	if res.StdoutTotal > sizeBytes {
		sizeBytes = res.StdoutTotal
	}
	out := FileContentResult{
		Path:      normPath,
		SizeBytes: clampSizeInt(sizeBytes),
	}
	if res.StdoutTruncated || (maxBytes > 0 && sizeBytes > maxBytes) {
		out.Truncated = true
		return out, nil
	}
	out.Data = raw
	return out, nil
}

func (c *Client) logWithTemplate(ctx context.Context, opID, revset string, limit int, tmpl string) ([]Revision, error) {
	if strings.TrimSpace(opID) == "" {
		return nil, errors.New("opID is required for atomic Log read")
	}
	args := []string{"log", "--at-op=" + opID, "--no-graph"}
	if limit > 0 {
		args = append(args, "-n", strconv.Itoa(limit))
	}
	if strings.TrimSpace(revset) != "" {
		args = append(args, "-r", revset)
	}
	args = append(args, "-T", tmpl)

	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: args,
	})
	if err := resultError("jj log", res); err != nil {
		return nil, err
	}

	return parseJSONLines[Revision](res.Stdout, "log")
}

// diffFilesAtOp 并发执行 --summary 与 --stat，再将增删行统计合并到文件摘要列表。
func (c *Client) diffFilesAtOp(ctx context.Context, summaryLabel string, baseArgs []string) ([]ChangedFile, error) {
	summaryArgs := make([]string, len(baseArgs)+1)
	copy(summaryArgs, baseArgs)
	summaryArgs[len(baseArgs)] = "--summary"

	statArgs := make([]string, len(baseArgs)+1)
	copy(statArgs, baseArgs)
	statArgs[len(baseArgs)] = "--stat"

	var (
		sumRes  RunResult
		statRes RunResult
		wg      sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		sumRes = c.Runner.Run(ctx, RunRequest{
			Dir:  c.RepoPath,
			Args: summaryArgs,
		})
	}()
	go func() {
		defer wg.Done()
		statRes = c.Runner.Run(ctx, RunRequest{
			Dir:  c.RepoPath,
			Args: statArgs,
		})
	}()
	wg.Wait()

	if err := resultError(summaryLabel, sumRes); err != nil {
		return nil, err
	}

	files := parseDiffSummary(sumRes.Stdout)
	if len(files) == 0 {
		return files, nil
	}
	if statRes.Err == nil {
		mergeDiffStat(files, statRes.Stdout)
	}
	return files, nil
}

func buildDiffResult(normPath string, res RunResult, maxBytes int64) DiffResult {
	sizeBytes := int64(len(res.Stdout))
	if res.StdoutTotal > sizeBytes {
		sizeBytes = res.StdoutTotal
	}
	out := DiffResult{
		Path:      normPath,
		SizeBytes: clampSizeInt(sizeBytes),
	}
	if isBinaryGitPatch(res.Stdout) {
		out.Binary = true
		if res.StdoutTruncated || (maxBytes > 0 && sizeBytes > maxBytes) {
			out.Truncated = true
		} else {
			out.Patch = res.Stdout
		}
		return out
	}
	if res.StdoutTruncated || (maxBytes > 0 && sizeBytes > maxBytes) {
		out.Truncated = true
		return out
	}
	out.Patch = res.Stdout
	return out
}

func buildDiffPrefixResult(normPath string, res RunResult, maxBytes int64) DiffResult {
	sizeBytes := int64(len(res.Stdout))
	if res.StdoutTotal > sizeBytes {
		sizeBytes = res.StdoutTotal
	}
	truncated := res.StdoutTruncated || (maxBytes > 0 && sizeBytes > maxBytes)
	out := DiffResult{
		Path:      normPath,
		SizeBytes: clampSizeInt(sizeBytes),
		Truncated: truncated,
	}
	if isBinaryGitPatch(res.Stdout) {
		out.Binary = true
		return out
	}
	if !truncated {
		out.Patch = res.Stdout
		return out
	}
	raw := res.Stdout
	if maxBytes > 0 && int64(len(raw)) > maxBytes {
		raw = raw[:maxBytes]
	}
	out.Patch = trimPatchPrefix(raw)
	return out
}

// trimPatchPrefix 丢弃末尾不完整行。UTF-8 中 '\n' (0x0A) 不会出现在多字节序列内部，
// 因此截断到最后一个 '\n' 同时保证完整行与不切断多字节字符边界。
func trimPatchPrefix(raw string) string {
	lastNL := strings.LastIndexByte(raw, '\n')
	if lastNL < 0 {
		return ""
	}
	return raw[:lastNL+1]
}

func parseDiffSummary(out string) []ChangedFile {
	var files []ChangedFile
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if len(line) < 3 || line[1] != ' ' {
			continue
		}
		code := FileStatus(line[:1])
		rest := strings.TrimSpace(line[2:])
		if rest == "" {
			continue
		}
		cf := ChangedFile{Status: code}
		switch code {
		case FileAdded, FileModified, FileDeleted:
			cf.Path = normalizeRepoPath(rest)
		case FileRenamed, FileCopied:
			oldP, newP := parseRenamePair(rest)
			cf.OldPath = normalizeRepoPath(oldP)
			cf.Path = normalizeRepoPath(newP)
		default:
			cf.Status = FileUnknown
			cf.Path = normalizeRepoPath(rest)
		}
		if cf.Path != "" {
			files = append(files, cf)
		}
	}
	return files
}

func parseRenamePair(s string) (string, string) {
	// 处理 "dir/{old.go => new.go}" 和 "old.go => new.go"
	if lBrace := strings.IndexByte(s, '{'); lBrace >= 0 {
		if rBrace := strings.IndexByte(s[lBrace:], '}'); rBrace >= 0 {
			rBrace += lBrace
			prefix := s[:lBrace]
			suffix := s[rBrace+1:]
			inner := s[lBrace+1 : rBrace]
			if arrow := strings.Index(inner, " => "); arrow >= 0 {
				return prefix + inner[:arrow] + suffix, prefix + inner[arrow+4:] + suffix
			}
		}
	}
	if arrow := strings.Index(s, " => "); arrow >= 0 {
		return strings.TrimSpace(s[:arrow]), strings.TrimSpace(s[arrow+4:])
	}
	return "", s
}

func mergeDiffStat(files []ChangedFile, statOut string) {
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
				files[idx].Binary = true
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
			if plus+minus > 0 {
				if plus+minus == total {
					files[idx].Added = plus
					files[idx].Deleted = minus
				} else if total > 0 {
					// 当 jj 对 +/- 直方图进行缩放时，按比例估算增删行数。
					files[idx].Added = (total*plus + (plus+minus)/2) / (plus + minus)
					files[idx].Deleted = total - files[idx].Added
				}
			}
		}
	}
}

func matchStatPath(index map[string]int, files []ChangedFile, statPath string) (int, bool) {
	if idx, ok := index[statPath]; ok {
		return idx, true
	}
	_, newP := parseRenamePair(statPath)
	newP = normalizeRepoPath(newP)
	if idx, ok := index[newP]; ok {
		return idx, true
	}
	for i, f := range files {
		if strings.HasSuffix(statPath, "/"+f.Path) || f.Path == statPath {
			return i, true
		}
	}
	return -1, false
}

func cappedStdoutLimit(maxBytes int64) int {
	if maxBytes <= 0 {
		return 0
	}
	if maxBytes >= int64(math.MaxInt) {
		return math.MaxInt
	}
	return int(maxBytes + 1)
}

func clampSizeInt(n int64) int {
	if n < 0 {
		return 0
	}
	if n > int64(math.MaxInt) {
		return math.MaxInt
	}
	return int(n)
}

func isBinaryGitPatch(patch string) bool {
	if strings.Contains(patch, "\nGIT binary patch\n") || strings.HasPrefix(patch, "GIT binary patch\n") {
		return true
	}
	for _, line := range strings.Split(patch, "\n") {
		if strings.HasPrefix(line, "Binary files ") && strings.HasSuffix(strings.TrimSpace(line), " differ") {
			return true
		}
		if strings.HasPrefix(line, "@@ ") {
			return false
		}
	}
	return false
}
