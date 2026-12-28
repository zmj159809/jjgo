package jj

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

type recordingRunner struct {
	reqs []RunRequest
	res  RunResult
}

func TestSimplifyParentsArgsAndValidation(t *testing.T) {
	runner := &recordingRunner{}
	client := NewClient("repo", runner)
	commit := strings.Repeat("a", 40)
	if err := client.SimplifyParents(t.Context(), commit); err != nil {
		t.Fatal(err)
	}
	if len(runner.reqs) != 1 || !slices.Equal(runner.reqs[0].Args, []string{"simplify-parents", "-r", commit}) {
		t.Fatalf("simplify-parents request = %+v", runner.reqs)
	}
	if err := client.SimplifyParents(t.Context(), "short"); err == nil {
		t.Fatal("accepted a non-concrete revision")
	}
	if len(runner.reqs) != 1 {
		t.Fatalf("invalid revision ran a command, requests = %d", len(runner.reqs))
	}
}

func (r *recordingRunner) Run(_ context.Context, req RunRequest) RunResult {
	r.reqs = append(r.reqs, req)
	return r.res
}

func TestFilesetPathQuotingAndArgs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in   string
		want string
	}{
		{"~foo.txt", `root-file:"~foo.txt"`},
		{"app/(auth)/page.tsx", `root-file:"app/(auth)/page.tsx"`},
		{"a&b.txt", `root-file:"a&b.txt"`},
		{"a|b<c>.txt", `root-file:"a|b<c>.txt"`},
		{`quote"name.txt`, `root-file:"quote\"name.txt"`},
	}
	for _, tc := range cases {
		if got := filesetPath(tc.in); got != tc.want {
			t.Errorf("filesetPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	if got := RestoreArgs("abc", `app\(auth)\page.tsx`, "~foo.txt"); !slices.Equal(got, []string{
		"restore", "--changes-in", "abc", "--", `root-file:"app/(auth)/page.tsx"`, `root-file:"~foo.txt"`,
	}) {
		t.Fatalf("RestoreArgs = %v", got)
	}
	if got := SquashArgs(SquashOptions{FromCommitID: "abc", Paths: []string{"a&b.txt"}}); !slices.Equal(got, []string{
		"squash", "-r", "abc", "-m", "", "--", `root-file:"a&b.txt"`,
	}) {
		t.Fatalf("SquashArgs = %v", got)
	}
	if got := SplitArgs(SplitOptions{CommitID: "abc", Message: "m", Paths: []string{"~foo.txt"}}); !slices.Equal(got, []string{
		"split", "-r", "abc", "-m", "m", "--", `root-file:"~foo.txt"`,
	}) {
		t.Fatalf("SplitArgs = %v", got)
	}
	if got := AbsorbArgs("abc", "app/(auth)/page.tsx"); !slices.Equal(got, []string{
		"absorb", "--from", "abc", "--", `root-file:"app/(auth)/page.tsx"`,
	}) {
		t.Fatalf("AbsorbArgs = %v", got)
	}
}

func TestPositionalDoubleDashSeparatorArgs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	rec := &recordingRunner{}
	c := NewClient("/repo", rec)

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}

	must(c.BookmarkCreate(ctx, "--config=user.name=pwned", "@"))
	must(c.BookmarkSet(ctx, "-foo", "@", true))
	must(c.BookmarkAdvance(ctx, []string{"--help"}, "@"))
	must(c.BookmarkRename(ctx, "-old", "-new"))
	must(c.BookmarkTrack(ctx, "--help", "origin"))
	must(c.BookmarkUntrack(ctx, "--help", "origin"))
	must(c.BookmarkDelete(ctx, "--help"))
	must(c.BookmarkForget(ctx, "--help", true))
	must(c.TagTrack(ctx, "--help", "origin"))
	must(c.TagUntrack(ctx, "--help", "origin"))
	must(c.WorkspaceAdd(ctx, "-dest", "ws1", "@-"))
	must(c.Edit(ctx, "--ignore-immutable"))
	must(c.Describe(ctx, "--ignore-immutable", "msg"))
	must(c.New(ctx, "--no-edit"))
	must(c.Abandon(ctx, "--ignore-immutable"))
	must(c.Duplicate(ctx, "--help", "onto", "@-"))
	must(c.MergeParents(ctx, []string{"--no-edit", "@"}, "merge"))
	_, err := c.OpShow(ctx, "op1", "--help")
	must(err)
	must(c.OpRestore(ctx, "--help"))
	must(c.OpRevert(ctx, "--help"))
	must(c.OpIntegrate(ctx, "--help"))

	wantArgs := [][]string{
		{"bookmark", "create", "-r", "@", "--", `"--config=user.name=pwned"`},
		{"bookmark", "set", "-r", "@", "-B", "--", "-foo"},
		{"bookmark", "advance", "--to", "@", "--", `exact:"--help"`},
		{"bookmark", "rename", "--", "-old", "-new"},
		{"bookmark", "track", "--remote", `exact:"origin"`, "--", `exact:"--help"`},
		{"bookmark", "untrack", "--remote", `exact:"origin"`, "--", `exact:"--help"`},
		{"bookmark", "delete", "--", `exact:"--help"`},
		{"bookmark", "forget", "--include-remotes", "--", `exact:"--help"`},
		{"tag", "track", "--remote", `exact:"origin"`, "--", `exact:"--help"`},
		{"tag", "untrack", "--remote", `exact:"origin"`, "--", `exact:"--help"`},
		{"workspace", "add", "--name", "ws1", "-r", "@-", "--", "-dest"},
		{"edit", "--", "--ignore-immutable"},
		{"describe", "-m", "msg", "--", "--ignore-immutable"},
		{"new", "--", "--no-edit"},
		{"abandon", "--", "--ignore-immutable"},
		{"duplicate", "-o", "@-", "--", "--help"},
		{"new", "-m", "merge", "--", "--no-edit", "@"},
		{"op", "show", "--at-op=op1", "--no-graph", "--", "--help"},
		{"op", "restore", "--", "--help"},
		{"op", "revert", "--", "--help"},
		{"op", "integrate", "--", "--help"},
	}

	if len(rec.reqs) != len(wantArgs) {
		t.Fatalf("recorded %d requests, want %d", len(rec.reqs), len(wantArgs))
	}
	for i, want := range wantArgs {
		if !slices.Equal(rec.reqs[i].Args, want) {
			t.Errorf("call %d args = %v, want %v", i, rec.reqs[i].Args, want)
		}
	}
}

func TestFilesetSpecialPathsAndEmptyPathRejectionWithRealJJ_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir, _, client := initTestJJRepo(t)
	ctx := context.Background()

	writeFile := func(rel, content string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	const (
		tildePath  = "~foo.txt"
		parensPath = "app/(auth)/page.tsx"
		ampPath    = "a&b.txt"
		keepPath   = "keep.txt"
	)

	// 包含全部四个文件的基准提交。
	writeFile(tildePath, "tilde v1\n")
	writeFile(parensPath, "parens v1\n")
	writeFile(ampPath, "amp v1\n")
	writeFile(keepPath, "keep v1\n")
	if err := client.Commit(ctx, "feat: base special files"); err != nil {
		t.Fatalf("Commit base: %v", err)
	}
	opBase, err := client.CurrentOpID(ctx, false)
	if err != nil {
		t.Fatalf("CurrentOpID base: %v", err)
	}
	baseRevs, err := client.Log(ctx, opBase, "@-", 1)
	if err != nil || len(baseRevs) != 1 {
		t.Fatalf("Log base: %v (%d)", err, len(baseRevs))
	}
	baseCommit := baseRevs[0].CommitID

	// 工作副本修改全部四个文件。
	writeFile(tildePath, "tilde v2\n")
	writeFile(parensPath, "parens v2\n")
	writeFile(ampPath, "amp v2\n")
	writeFile(keepPath, "keep v2\n")
	if err := client.Describe(ctx, "@", "wip: modify all special files"); err != nil {
		t.Fatalf("Describe: %v", err)
	}
	opMod, err := client.CurrentOpID(ctx, true)
	if err != nil {
		t.Fatalf("CurrentOpID mod: %v", err)
	}
	wcRevs, err := client.Log(ctx, opMod, "@", 1)
	if err != nil || len(wcRevs) != 1 {
		t.Fatalf("Log wc: %v (%d)", err, len(wcRevs))
	}
	wcCommit := wcRevs[0].CommitID

	// 1. FileShowBytes、DiffSingleFileGit 和 DiffRangeSingleFileGit 准确处理特殊路径且不发生作用域反转。
	for _, tc := range []struct {
		path string
		want string
	}{
		{tildePath, "tilde v2\n"},
		{parensPath, "parens v2\n"},
		{ampPath, "amp v2\n"},
	} {
		showRes, err := client.FileShowBytes(ctx, opMod, wcCommit, tc.path, 1024*1024)
		if err != nil || showRes.Missing || showRes.Truncated || string(showRes.Data) != tc.want {
			t.Fatalf("FileShowBytes(%q) = (%q, missing=%v, trunc=%v, err=%v), want %q",
				tc.path, string(showRes.Data), showRes.Missing, showRes.Truncated, err, tc.want)
		}
		diffRes, err := client.DiffSingleFileGit(ctx, opMod, wcCommit, tc.path, 1024*1024)
		if err != nil || diffRes.Truncated || !strings.Contains(diffRes.Patch, "+"+strings.TrimSpace(tc.want)) || strings.Contains(diffRes.Patch, "keep v2") {
			t.Fatalf("DiffSingleFileGit(%q) = %+v, err=%v", tc.path, diffRes, err)
		}
		rangeRes, err := client.DiffRangeSingleFileGit(ctx, opMod, baseCommit, wcCommit, tc.path, 1024*1024)
		if err != nil || rangeRes.Truncated || !strings.Contains(rangeRes.Patch, "+"+strings.TrimSpace(tc.want)) || strings.Contains(rangeRes.Patch, "keep v2") {
			t.Fatalf("DiffRangeSingleFileGit(%q) = %+v, err=%v", tc.path, rangeRes, err)
		}
	}

	// 2. 规范化后为空的路径列表必须报错，不得升级为整提交的 Restore/Squash/Absorb。
	emptyPaths := []string{"", "   ", "./"}
	if err := client.Restore(ctx, wcCommit, emptyPaths...); err == nil {
		t.Fatal("expected Restore with empty-normalized paths to return error")
	}
	if err := client.Squash(ctx, SquashOptions{FromCommitID: wcCommit, Paths: emptyPaths, UseDestMessage: true}); err == nil {
		t.Fatal("expected Squash with empty-normalized paths to return error")
	}
	if err := client.Absorb(ctx, wcCommit, emptyPaths...); err == nil {
		t.Fatal("expected Absorb with empty-normalized paths to return error")
	}
	opCheck, _ := client.CurrentOpID(ctx, false)
	if opCheck != opMod {
		t.Fatalf("rejected empty-path calls mutated repository op: got %q, want %q", opCheck, opMod)
	}

	// 3. 对 ~foo.txt 执行 Restore 仅恢复 ~foo.txt（不得发生作用域反转误恢复其他文件！）。
	if err := client.Restore(ctx, wcCommit, tildePath); err != nil {
		t.Fatalf("Restore(%q): %v", tildePath, err)
	}
	opAfterRestore, _ := client.CurrentOpID(ctx, false)
	wcAfterRestore, _ := client.Log(ctx, opAfterRestore, "@", 1)
	changedAfterRestore, err := client.RevisionFiles(ctx, opAfterRestore, wcAfterRestore[0].CommitID)
	if err != nil {
		t.Fatalf("RevisionFiles after restore: %v", err)
	}
	gotPaths := changedPathSet(changedAfterRestore)
	if gotPaths[tildePath] || !gotPaths[parensPath] || !gotPaths[ampPath] || !gotPaths[keepPath] {
		t.Fatalf("Restore(~foo.txt) changed unexpected paths: remaining=%v", gotPaths)
	}

	// 4. 对 app/(auth)/page.tsx 执行 Split 仅将该文件移入拆分后的父提交。
	if err := client.Split(ctx, SplitOptions{
		CommitID: wcAfterRestore[0].CommitID,
		Paths:    []string{parensPath},
		Message:  "feat: split parens path",
	}); err != nil {
		t.Fatalf("Split(%q): %v", parensPath, err)
	}
	opAfterSplit, _ := client.CurrentOpID(ctx, false)
	splitParent, _ := client.Log(ctx, opAfterSplit, "@-", 1)
	splitFiles, err := client.RevisionFiles(ctx, opAfterSplit, splitParent[0].CommitID)
	if err != nil || len(splitFiles) != 1 || splitFiles[0].Path != parensPath {
		t.Fatalf("Split(%q) parent files = %+v, err=%v", parensPath, splitFiles, err)
	}

	// 5. 对 a&b.txt 执行 Squash 仅将该文件压缩合入父提交，将 keep.txt 留在 @。
	wcBeforeSquash, _ := client.Log(ctx, opAfterSplit, "@", 1)
	if err := client.Squash(ctx, SquashOptions{
		FromCommitID:   wcBeforeSquash[0].CommitID,
		IntoCommitID:   splitParent[0].CommitID,
		Paths:          []string{ampPath},
		UseDestMessage: true,
	}); err != nil {
		t.Fatalf("Squash(%q): %v", ampPath, err)
	}
	opAfterSquash, _ := client.CurrentOpID(ctx, false)
	wcAfterSquash, _ := client.Log(ctx, opAfterSquash, "@", 1)
	remAfterSquash, _ := client.RevisionFiles(ctx, opAfterSquash, wcAfterSquash[0].CommitID)
	if len(remAfterSquash) != 1 || remAfterSquash[0].Path != keepPath {
		t.Fatalf("expected only %q left in @ after squash, got %+v", keepPath, remAfterSquash)
	}

	// 6. 对 ~foo.txt 执行 Absorb 仅将该文件吸收到祖先提交，将 keep.txt 留在 @。
	writeFile(tildePath, "tilde v3\n")
	opBeforeAbsorb, _ := client.CurrentOpID(ctx, true)
	wcBeforeAbsorb, _ := client.Log(ctx, opBeforeAbsorb, "@", 1)
	if err := client.Absorb(ctx, wcBeforeAbsorb[0].CommitID, tildePath); err != nil {
		t.Fatalf("Absorb(%q): %v", tildePath, err)
	}
	opAfterAbsorb, _ := client.CurrentOpID(ctx, false)
	wcAfterAbsorb, _ := client.Log(ctx, opAfterAbsorb, "@", 1)
	remAfterAbsorb, _ := client.RevisionFiles(ctx, opAfterAbsorb, wcAfterAbsorb[0].CommitID)
	if len(remAfterAbsorb) != 1 || remAfterAbsorb[0].Path != keepPath {
		t.Fatalf("expected only %q left in @ after absorb, got %+v", keepPath, remAfterAbsorb)
	}
}

func changedPathSet(files []ChangedFile) map[string]bool {
	out := make(map[string]bool, len(files))
	for _, f := range files {
		out[f.Path] = true
	}
	return out
}

func TestLeadingDashArgsCannotInjectOptionsWithRealJJ_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir, _, client := initTestJJRepo(t)
	ctx := context.Background()

	if err := os.WriteFile(filepath.Join(dir, "base.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Describe(ctx, "@", "original description"); err != nil {
		t.Fatalf("Describe initial: %v", err)
	}
	opBefore, err := client.CurrentOpID(ctx, true)
	if err != nil {
		t.Fatalf("CurrentOpID: %v", err)
	}
	revsBefore, err := client.Log(ctx, opBefore, "@", 1)
	if err != nil || len(revsBefore) != 1 {
		t.Fatalf("Log before: %v", err)
	}

	// 所有以短横线开头的值都必须作为位置参数处理并被拒绝，
	// 绝不能被解析为 CLI 选项（如 --help、--no-edit、--ignore-immutable、--config）。
	checks := []struct {
		name string
		fn   func() error
	}{
		{"BookmarkSet --help", func() error { return client.BookmarkSet(ctx, "--help", "@", false) }},
		{"BookmarkRename --help", func() error { return client.BookmarkRename(ctx, "--help", "bm2") }},
		{"Edit --ignore-immutable", func() error { return client.Edit(ctx, "--ignore-immutable") }},
		{"Describe --ignore-immutable", func() error { return client.Describe(ctx, "--ignore-immutable", "injected") }},
		{"Abandon --ignore-immutable", func() error { return client.Abandon(ctx, "--ignore-immutable") }},
		{"New --no-edit", func() error { return client.New(ctx, "--no-edit") }},
		{"MergeParents --no-edit", func() error { return client.MergeParents(ctx, []string{"--no-edit", "@"}, "") }},
		{"Duplicate --help", func() error { return client.Duplicate(ctx, "--help", "", "") }},
		{"OpRestore --help", func() error { return client.OpRestore(ctx, "--help") }},
		{"OpRevert --help", func() error { return client.OpRevert(ctx, "--help") }},
		{"OpIntegrate --help", func() error { return client.OpIntegrate(ctx, "--help") }},
		{"OpShow --help", func() error { _, err := client.OpShow(ctx, opBefore, "--help"); return err }},
	}
	for _, tc := range checks {
		if err := tc.fn(); err == nil {
			t.Errorf("%s succeeded unexpectedly (flag injection or --help execution)", tc.name)
		}
	}

	// 验证被拒绝的命令均未修改工作副本或产生新操作。
	opAfter, err := client.CurrentOpID(ctx, false)
	if err != nil {
		t.Fatalf("CurrentOpID after: %v", err)
	}
	if opAfter != opBefore {
		t.Fatalf("repository operation changed after rejected leading-dash commands: got %q, want %q", opAfter, opBefore)
	}
	revsAfter, err := client.Log(ctx, opAfter, "@", 1)
	if err != nil || len(revsAfter) != 1 || revsAfter[0].Summary() != "original description" {
		t.Fatalf("working copy altered by rejected leading-dash commands: %+v, err=%v", revsAfter, err)
	}

	// 验证 WorkspaceAdd 能安全接受以短横线开头的目标路径（而非将 -d 解析为 CLI 标志）。
	if err := client.WorkspaceAdd(ctx, "-dash-ws", "ws-dash", "@"); err != nil {
		t.Fatalf("WorkspaceAdd(%q): %v", "-dash-ws", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "-dash-ws")); err != nil {
		t.Fatalf("expected leading-dash workspace directory created inside repo temp dir: %v", err)
	}
}

func TestLiteralBookmarkPatternsWithRealJJ_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	_, _, client := initTestJJRepo(t)
	ctx := context.Background()
	const optionName = "--config=user.name=pwned"
	for _, name := range []string{optionName, "release@local", "release{a,b}", "releasea", "releaseb"} {
		if err := client.BookmarkCreate(ctx, name, "@"); err != nil {
			t.Fatalf("create %q: %v", name, err)
		}
	}
	for _, name := range []string{optionName, "release@local", "release{a,b}"} {
		if err := client.BookmarkDelete(ctx, name); err != nil {
			t.Fatalf("delete %q: %v", name, err)
		}
	}
	opID, err := client.CurrentOpID(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	bookmarks, err := client.Bookmarks(ctx, opID)
	var local []string
	for _, bm := range bookmarks {
		if bm.Remote == "" && bm.Present {
			local = append(local, bm.Name)
		}
	}
	if err != nil || !slices.Equal(local, []string{"releasea", "releaseb"}) {
		t.Fatalf("remaining bookmarks = %+v, err = %v", bookmarks, err)
	}
}

func TestRemoteDiagnosticsSuppressCredentialPromptsAndRedactURLs(t *testing.T) {
	env := NonInteractiveGitEnv([]string{"Git_AskPass=old", "SSH_ASKPASS=old", "ASKPASS=old", "GCM_INTERACTIVE=always"})
	for _, want := range []string{"GIT_ASKPASS=", "SSH_ASKPASS=", "ASKPASS=", "GCM_INTERACTIVE=Never", "GIT_TERMINAL_PROMPT=0"} {
		if !slices.Contains(env, want) {
			t.Errorf("remote environment lacks %q: %q", want, env)
		}
	}
	diagnostic := `fatal: cannot access 'https://user:synthetic'private@example.test/repo'`
	msg := resultError("git fetch", RunResult{Stderr: diagnostic, Err: errors.New("exit status 1")}).Error()
	if strings.Contains(msg, "synthetic") || strings.Contains(msg, "private") || !strings.Contains(msg, "[redacted URL]") {
		t.Fatalf("credential contents leaked in the error: %q", msg)
	}
}

func TestLimitedBufferCapsMemoryAndTracksTruncation(t *testing.T) {
	t.Parallel()

	// 恰好到达边界时不会截断，后续空写入也不会将 truncated 置为 true。
	var exact limitedBuffer
	exact.limit = 10
	n, err := exact.Write([]byte("0123456789"))
	if err != nil || n != 10 {
		t.Fatalf("Write exact = (%d, %v)", n, err)
	}
	if _, err := exact.Write(nil); err != nil {
		t.Fatalf("Write nil = %v", err)
	}
	if exact.truncated || exact.total != 10 || exact.String() != "0123456789" {
		t.Fatalf("exact state = (trunc=%v total=%d data=%q)", exact.truncated, exact.total, exact.String())
	}

	// 超出 1 字节时会将 truncated 置为 true，且不超过容量上限。
	n, err = exact.Write([]byte("!"))
	if err != nil || n != 1 {
		t.Fatalf("Write overflow = (%d, %v)", n, err)
	}
	if !exact.truncated || exact.total != 11 || len(exact.data) != 10 || cap(exact.data) > 10 {
		t.Fatalf("overflow state = (trunc=%v total=%d len=%d cap=%d)", exact.truncated, exact.total, len(exact.data), cap(exact.data))
	}

	// 向 4 KiB limitedBuffer 流式写入 10 MiB 时，容量严格限制在 4 KiB。
	const limit = 4096
	const streamTotal = 10 << 20
	var bounded limitedBuffer
	bounded.limit = limit
	chunk := bytes.Repeat([]byte("a"), 32*1024)
	for written := 0; written < streamTotal; written += len(chunk) {
		nw, werr := bounded.Write(chunk)
		if werr != nil || nw != len(chunk) {
			t.Fatalf("Write chunk failed: (%d, %v)", nw, werr)
		}
	}
	if !bounded.truncated || bounded.total != streamTotal {
		t.Fatalf("bounded summary = (trunc=%v total=%d), want (true, %d)", bounded.truncated, bounded.total, streamTotal)
	}
	if len(bounded.data) != limit || cap(bounded.data) > limit {
		t.Fatalf("bounded allocation exceeded cap: len=%d cap=%d limit=%d", len(bounded.data), cap(bounded.data), limit)
	}
}

func TestExecRunnerBoundedStdoutAndClientTruncation(t *testing.T) {
	t.Parallel()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	runner := NewExecRunner(exe)
	const emitBytes = 2 << 20
	const capBytes = 1025
	res := runner.Run(context.Background(), RunRequest{
		UseDirOnly:     true,
		Args:           []string{"__jjgo_test_helper_emit_stdout__", strconv.Itoa(emitBytes)},
		MaxStdoutBytes: capBytes,
	})
	if res.Err != nil || res.ExitCode != 0 {
		t.Fatalf("bounded subprocess failed: exit=%d err=%v stderr=%q", res.ExitCode, res.Err, res.Stderr)
	}
	if !res.StdoutTruncated || len(res.Stdout) != capBytes || res.StdoutTotal != emitBytes {
		t.Fatalf("bounded result = (len=%d total=%d trunc=%v), want (len=%d total=%d trunc=true)",
			len(res.Stdout), res.StdoutTotal, res.StdoutTruncated, capBytes, emitBytes)
	}
	rawRes, rawOut := runner.runBytes(context.Background(), RunRequest{
		UseDirOnly:     true,
		Args:           []string{"__jjgo_test_helper_emit_stdout__", strconv.Itoa(emitBytes)},
		MaxStdoutBytes: capBytes,
	})
	if rawRes.Err != nil || rawRes.ExitCode != 0 || rawRes.Stdout != "" || !rawRes.StdoutTruncated || len(rawOut) != capBytes || rawRes.StdoutTotal != emitBytes {
		t.Fatalf("runBytes bounded result mismatch: stdoutLen=%d rawLen=%d total=%d trunc=%v err=%v",
			len(rawRes.Stdout), len(rawOut), rawRes.StdoutTotal, rawRes.StdoutTruncated, rawRes.Err)
	}

	// 在真实 JJ 仓库中端到端验证 FileShowBytes、DiffSingleFileGit 与 DiffRangeSingleFileGit。
	dir, _, client := initTestJJRepo(t)
	ctx := context.Background()
	bigContent := strings.Repeat("line of text for bounded stdout capture test\n", 2000) // 约 90 KiB
	if err := os.WriteFile(filepath.Join(dir, "big.txt"), []byte(bigContent), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Commit(ctx, "feat: add big file"); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	opID, _ := client.CurrentOpID(ctx, false)
	revs, _ := client.Log(ctx, opID, "@-", 1)
	bigCommit := revs[0].CommitID

	fileRes, err := client.FileShowBytes(ctx, opID, bigCommit, "big.txt", 1024)
	if err != nil || !fileRes.Truncated || len(fileRes.Data) != 0 || fileRes.SizeBytes < len(bigContent) {
		t.Fatalf("FileShowBytes truncated = (%+v, err=%v), want Truncated=true SizeBytes>=%d", fileRes, err, len(bigContent))
	}
	diffRes, err := client.DiffSingleFileGit(ctx, opID, bigCommit, "big.txt", 1024)
	if err != nil || !diffRes.Truncated || diffRes.Patch != "" || diffRes.SizeBytes < len(bigContent) {
		t.Fatalf("DiffSingleFileGit truncated = (%+v, err=%v), want Truncated=true SizeBytes>=%d", diffRes, err, len(bigContent))
	}
	rangeRes, err := client.DiffRangeSingleFileGit(ctx, opID, "root()", bigCommit, "big.txt", 1024)
	if err != nil || !rangeRes.Truncated || rangeRes.Patch != "" || rangeRes.SizeBytes < len(bigContent) {
		t.Fatalf("DiffRangeSingleFileGit truncated = (%+v, err=%v), want Truncated=true SizeBytes>=%d", rangeRes, err, len(bigContent))
	}
}

func TestExecRunnerCancelsProcessTreeAndReturnsPromptly(t *testing.T) {
	t.Parallel()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	runner := NewExecRunner(exe)
	pidFile := filepath.Join(t.TempDir(), "grandchild.pid")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan RunResult, 1)
	go func() {
		done <- runner.Run(ctx, RunRequest{
			UseDirOnly: true,
			Args:       []string{"__jjgo_test_helper_sleep_tree__", pidFile},
			Timeout:    30 * time.Second,
		})
	}()

	// 确定性地等待持有 stdout/stderr 管道的孙子进程启动。
	var grandchildPID int
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if raw, rerr := os.ReadFile(pidFile); rerr == nil {
			if pid, perr := strconv.Atoi(strings.TrimSpace(string(raw))); perr == nil && pid > 0 {
				grandchildPID = pid
				break
			}
		}
		time.Sleep(15 * time.Millisecond)
	}
	if grandchildPID == 0 {
		cancel()
		t.Fatal("timed out waiting for helper grandchild process to start")
	}

	cancelStart := time.Now()
	cancel()

	select {
	case res := <-done:
		elapsed := time.Since(cancelStart)
		if res.Err == nil || !errors.Is(res.Err, context.Canceled) {
			t.Fatalf("expected context.Canceled error, got res=%+v", res)
		}
		if elapsed > 5*time.Second {
			t.Fatalf("cancelled command with pipe-holding grandchild took too long: %s", elapsed)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("ExecRunner.Run hung after cancellation while grandchild held stdio pipes")
	}

	// 验证孙子进程本身也作为进程树的一部分被终止。
	killDeadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(killDeadline) && isProcessAlive(grandchildPID) {
		time.Sleep(25 * time.Millisecond)
	}
	if isProcessAlive(grandchildPID) {
		t.Fatalf("grandchild process %d survived parent cancellation", grandchildPID)
	}
}

func TestExecRunnerTimeoutKillsProcessTree(t *testing.T) {
	t.Parallel()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	runner := NewExecRunner(exe)
	pidFile := filepath.Join(t.TempDir(), "grandchild-timeout.pid")

	start := time.Now()
	res := runner.Run(context.Background(), RunRequest{
		UseDirOnly: true,
		Args:       []string{"__jjgo_test_helper_sleep_tree__", pidFile},
		Timeout:    400 * time.Millisecond,
	})
	elapsed := time.Since(start)
	if res.Err == nil || !errors.Is(res.Err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded, got res=%+v", res)
	}
	if elapsed > 5*time.Second {
		t.Fatalf("timed-out command took too long to unwind: %s", elapsed)
	}
	if raw, rerr := os.ReadFile(pidFile); rerr == nil {
		if pid, perr := strconv.Atoi(strings.TrimSpace(string(raw))); perr == nil && pid > 0 {
			killDeadline := time.Now().Add(2 * time.Second)
			for time.Now().Before(killDeadline) && isProcessAlive(pid) {
				time.Sleep(25 * time.Millisecond)
			}
			if isProcessAlive(pid) {
				t.Fatalf("grandchild process %d survived timeout", pid)
			}
		}
	}
}
