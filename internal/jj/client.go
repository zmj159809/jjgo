package jj

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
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

// ErrStaleWorkingCopy identifies a Jujutsu error that can be repaired with workspace update-stale.
var ErrStaleWorkingCopy = errors.New("stale working copy")

type staleWorkingCopyError struct {
	message string
}

func (e staleWorkingCopyError) Error() string { return e.message }

func (e staleWorkingCopyError) Unwrap() error { return ErrStaleWorkingCopy }

var (
	statChangesRe = regexp.MustCompile(`^(.+?)\s+\|\s+(\d+)\s*([+-]*)$`)
	statBinaryRe  = regexp.MustCompile(`^(.+?)\s+\|\s+\(binary\)`)
)

// Client wraps jj 0.47+ CLI operations for one repository root.
type Client struct {
	RepoPath string
	Runner   Runner
}

// NewClient constructs a Client bound to repoPath.
func NewClient(repoPath string, runner Runner) *Client {
	return &Client{
		RepoPath: filepath.Clean(repoPath),
		Runner:   runner,
	}
}

// DetectRepo inspects dir (and ancestors) to distinguish JJ, plain Git, or non-repository folders.
func DetectRepo(ctx context.Context, runner Runner, dir string) (RepoKind, string, error) {
	clean := filepath.Clean(dir)
	if abs, err := filepath.Abs(clean); err == nil {
		clean = abs
	}
	info, err := os.Stat(clean)
	if err != nil {
		return RepoKindNone, "", err
	}
	if !info.IsDir() {
		clean = filepath.Dir(clean)
	}

	// Walk upwards looking for the nearest .jj or .git boundary so an inner plain Git repo
	// is never shadowed by an outer enclosing Jujutsu repository.
	cur := clean
	for {
		if jjInfo, err := os.Stat(filepath.Join(cur, ".jj")); err == nil && jjInfo.IsDir() {
			if runner != nil {
				res := runner.Run(ctx, RunRequest{
					Dir:        cur,
					UseDirOnly: true,
					Args:       []string{"root", "--ignore-working-copy"},
				})
				if res.Err == nil {
					root := filepath.Clean(strings.TrimSpace(res.Stdout))
					if root != "" && sameDirectory(cur, root) {
						return RepoKindJJ, root, nil
					}
				}
			}
			return RepoKindJJ, cur, nil
		}
		if _, err := os.Stat(filepath.Join(cur, ".git")); err == nil {
			return RepoKindGit, cur, nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return RepoKindNone, "", nil
}

func sameDirectory(a, b string) bool {
	infoA, errA := os.Stat(a)
	if errA != nil {
		return false
	}
	infoB, errB := os.Stat(b)
	if errB != nil {
		return false
	}
	return os.SameFile(infoA, infoB)
}

// GitInitColocate initializes Jujutsu in an existing Git repository using --colocate.
func GitInitColocate(ctx context.Context, runner Runner, dir string) error {
	clean := filepath.Clean(dir)
	res := runner.Run(ctx, RunRequest{
		Dir:        clean,
		UseDirOnly: true,
		Args:       []string{"git", "init", "--colocate"},
	})
	return resultError("jj git init --colocate", res)
}

// CurrentOpID fetches the latest operation ID. When snapshot is true, working copy is snapshotted once.
func (c *Client) CurrentOpID(ctx context.Context, snapshot bool) (string, error) {
	args := []string{"op", "log", "--no-graph", "-n", "1", "-T", `id ++ "\n"`}
	if !snapshot {
		args = append(args, "--ignore-working-copy")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: args,
	})
	if err := resultError("jj op log", res); err != nil {
		return "", err
	}
	for _, line := range strings.Split(res.Stdout, "\n") {
		id := strings.TrimSpace(line)
		if id != "" {
			return id, nil
		}
	}
	return "", errors.New("jj op log returned empty operation id")
}

// Log reads revisions atomically at opID using revset and limit, including content fingerprints.
func (c *Client) Log(ctx context.Context, opID, revset string, limit int) ([]Revision, error) {
	return c.logWithTemplate(ctx, opID, revset, limit, logJSONLTemplate)
}

// LogLite reads revisions atomically at opID without computing expensive per-commit diff fingerprints.
func (c *Client) LogLite(ctx context.Context, opID, revset string, limit int) ([]Revision, error) {
	return c.logWithTemplate(ctx, opID, revset, limit, logLiteJSONLTemplate)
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

	var revs []Revision
	scanner := bufio.NewScanner(strings.NewReader(res.Stdout))
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var rev Revision
		if err := json.Unmarshal([]byte(line), &rev); err != nil {
			return nil, fmt.Errorf("parse jj log JSONL line: %w", err)
		}
		revs = append(revs, rev)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan jj log output: %w", err)
	}
	return revs, nil
}

// ContentFingerprints computes content diff hashes for the specified commitIDs atomically at opID.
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

// RevisionFiles loads the changed files summary and line stats for commitID at opID.
func (c *Client) RevisionFiles(ctx context.Context, opID, commitID string) ([]ChangedFile, error) {
	if strings.TrimSpace(opID) == "" {
		return nil, errors.New("opID is required")
	}
	if strings.TrimSpace(commitID) == "" {
		return nil, errors.New("commitID is required")
	}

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
			Args: []string{"diff", "--at-op=" + opID, "-r", commitID, "--summary"},
		})
	}()
	go func() {
		defer wg.Done()
		statRes = c.Runner.Run(ctx, RunRequest{
			Dir:  c.RepoPath,
			Args: []string{"diff", "--at-op=" + opID, "-r", commitID, "--stat"},
		})
	}()
	wg.Wait()

	if err := resultError("jj diff --summary", sumRes); err != nil {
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

// DiffSingleFileGit loads the git-format diff for a single path at commitID & opID with byte limit protection.
func (c *Client) DiffSingleFileGit(ctx context.Context, opID, commitID, filePath string, maxBytes int64) (DiffResult, error) {
	return c.DiffSingleFileGitWithOptions(ctx, opID, commitID, filePath, maxBytes, false)
}

// DiffSingleFileGitWithOptions loads the git-format diff with optional whitespace ignoring (-w).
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

// Describe updates the description of commitID.
func (c *Client) Describe(ctx context.Context, commitID, message string) error {
	commitID = strings.TrimSpace(commitID)
	if commitID == "" {
		return errors.New("commitID is required")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{"describe", "-m", message, "--", commitID},
	})
	return resultError("jj describe", res)
}

// Commit commits the current working copy with message and starts a new change.
// When paths are given, only those files go into the commit and the remaining
// changes stay in the new working copy.
func (c *Client) Commit(ctx context.Context, message string, paths ...string) error {
	res := c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: CommitArgs(message, paths...)})
	return resultError("jj commit", res)
}

// CommitArgs returns the CLI args for Commit.
func CommitArgs(message string, paths ...string) []string {
	args := []string{"commit", "-m", message}
	if clean := normalizeFilesetPaths(paths); len(clean) > 0 {
		args = append(args, "--")
		args = append(args, clean...)
	}
	return args
}

// New creates a new empty change on top of parentCommitIDs (or @ if empty).
func (c *Client) New(ctx context.Context, parentCommitIDs ...string) error {
	args := []string{"new"}
	var parents []string
	for _, id := range parentCommitIDs {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			parents = append(parents, trimmed)
		}
	}
	if len(parents) > 0 {
		args = append(args, "--")
		args = append(args, parents...)
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: args,
	})
	return resultError("jj new", res)
}

// Edit sets the working copy to commitID.
func (c *Client) Edit(ctx context.Context, commitID string) error {
	commitID = strings.TrimSpace(commitID)
	if commitID == "" {
		return errors.New("commitID is required")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{"edit", "--", commitID},
	})
	return resultError("jj edit", res)
}

// Restore discards changes made in commitID (for specific paths, or all paths if empty).
func (c *Client) Restore(ctx context.Context, commitID string, paths ...string) error {
	if strings.TrimSpace(commitID) == "" {
		return errors.New("commitID is required")
	}
	if len(paths) > 0 && len(normalizeRepoPaths(paths)) == 0 {
		return errors.New("at least one valid file path is required when paths are specified")
	}
	args := RestoreArgs(commitID, paths...)
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: args,
	})
	return resultError("jj restore", res)
}

// SimplifyParents removes redundant parent edges from commitID.
func (c *Client) SimplifyParents(ctx context.Context, commitID string) error {
	if !validHexID(strings.TrimSpace(commitID), 40) && !validHexID(strings.TrimSpace(commitID), 64) {
		return errors.New("a full commit ID is required")
	}
	res := c.Runner.Run(ctx, RunRequest{Dir: c.RepoPath, Args: []string{"simplify-parents", "-r", strings.TrimSpace(commitID)}})
	return resultError("jj simplify-parents", res)
}

// RestoreArgs returns the CLI args for Restore so dialogs can show an exact command preview.
func RestoreArgs(commitID string, paths ...string) []string {
	args := []string{"restore", "--changes-in", strings.TrimSpace(commitID)}
	if clean := normalizeFilesetPaths(paths); len(clean) > 0 {
		args = append(args, "--")
		args = append(args, clean...)
	}
	return args
}

// Abandon abandons commitID.
func (c *Client) Abandon(ctx context.Context, commitID string) error {
	if strings.TrimSpace(commitID) == "" {
		return errors.New("commitID is required")
	}
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: AbandonArgs(commitID),
	})
	return resultError("jj abandon", res)
}

// AbandonArgs returns the CLI args for Abandon so dialogs can show an exact command preview.
func AbandonArgs(commitID string) []string {
	return []string{"abandon", "--", strings.TrimSpace(commitID)}
}

// Undo undoes the last repository operation.
func (c *Client) Undo(ctx context.Context) error {
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{"undo"},
	})
	return resultError("jj undo", res)
}

// Redo redoes the last undone operation.
func (c *Client) Redo(ctx context.Context) error {
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{"redo"},
	})
	return resultError("jj redo", res)
}

// UpdateStaleWorkspace asks Jujutsu to reconcile this workspace with the latest operation.
func (c *Client) UpdateStaleWorkspace(ctx context.Context) error {
	res := c.Runner.Run(ctx, RunRequest{
		Dir:  c.RepoPath,
		Args: []string{"workspace", "update-stale"},
	})
	return resultError("jj workspace update-stale", res)
}

func resultError(op string, res RunResult) error {
	if res.Err == nil {
		return nil
	}
	msg := strings.TrimSpace(res.Stderr)
	if msg == "" {
		msg = strings.TrimSpace(res.Stdout)
	}
	if msg != "" {
		redacted := RedactRemoteURLs(msg)
		if strings.Contains(strings.ToLower(msg), "working copy is stale") {
			return staleWorkingCopyError{message: fmt.Sprintf("%s: %s", op, redacted)}
		}
		return fmt.Errorf("%s: %s", op, redacted)
	}
	return fmt.Errorf("%s: %w", op, res.Err)
}

func normalizeRepoPath(p string) string {
	p = strings.TrimSpace(p)
	p = strings.ReplaceAll(p, `\`, `/`)
	p = strings.TrimPrefix(p, "./")
	return p
}

// filesetPath quotes a repo-relative path as a literal JJ root-file fileset expression
// so fileset operators (~, &, |, (), etc.) in filenames are never evaluated.
func filesetPath(path string) string {
	return "root-file:" + quoteJJString(path)
}

func quoteJJString(value string) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(value)
	return strings.TrimSuffix(b.String(), "\n")
}

func normalizeFilesetPaths(paths []string) []string {
	clean := normalizeRepoPaths(paths)
	if len(clean) == 0 {
		return nil
	}
	out := make([]string, len(clean))
	for i, p := range clean {
		out[i] = filesetPath(p)
	}
	return out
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
	// Handles "dir/{old.go => new.go}" and "old.go => new.go"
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
					// Proportional estimate when jj scales the +/- histogram bar.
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
