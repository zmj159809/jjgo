package uiapp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/ai"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/secret"
	"jjgo/internal/workspace"
)

const (
	aiTestSyntheticKey     = "sk-synthetic-ai-test-key-0001"
	aiTestRepoSecretMarker = "REPO_PRIVATE_MARKER_ZZ9"
)

func openAIResponseJSON(content string) string {
	b, _ := json.Marshal(map[string]any{
		"choices": []map[string]any{
			{
				"finish_reason": "stop",
				"message": map[string]any{
					"role":    "assistant",
					"content": content,
				},
			},
		},
	})
	return string(b)
}

func assertTextFreeOfSecrets(t *testing.T, label, text string, forbidden ...string) {
	t.Helper()
	for _, f := range forbidden {
		if f != "" && strings.Contains(text, f) {
			t.Fatalf("%s leaked forbidden secret/marker", label)
		}
	}
}

func newFakeAIServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return srv
}

func configureSessionAI(t *testing.T, a *App, baseURL, model string) {
	t.Helper()
	a.cfg.AI.Enabled = true
	a.cfg.AI.Protocol = config.AIProtocolOpenAICompat
	a.cfg.AI.BaseURL = baseURL
	a.cfg.AI.Model = model
	a.cfg.AI.CredentialSource = config.AICredentialSourceSession
	a.cfg.AI.CredentialTarget = config.AIProtocolOpenAICompat + "\n" + baseURL + "/chat/completions"
	a.cfg.AI.MaxDiffBytes = config.DefaultAIMaxDiffBytes
	a.cfg.AI.TimeoutSec = 30
	if err := a.setAISessionKey(a.cfg.AI.Protocol, a.cfg.AI.BaseURL, aiTestSyntheticKey); err != nil {
		t.Fatalf("setAISessionKey failed")
	}
	a.aiHTTPClient = &http.Client{Timeout: 10 * time.Second}
}

func newFakeAIRunner(files map[string]string, summaryLines string, diffText string) fakeCommitRunner {
	return fakeCommitRunner{handler: func(ctx context.Context, req jj.RunRequest) jj.RunResult {
		args := req.Args
		if slices.Contains(args, "--summary") {
			return jj.RunResult{Stdout: summaryLines}
		}
		if slices.Contains(args, "--stat") {
			return jj.RunResult{Stdout: ""}
		}
		if slices.Contains(args, "diff") && slices.Contains(args, "--git") {
			return jj.RunResult{Stdout: diffText}
		}
		if len(args) >= 2 && args[0] == "file" && args[1] == "show" {
			path := args[len(args)-1]
			if content, ok := files[path]; ok {
				return jj.RunResult{Stdout: content}
			}
			return jj.RunResult{ExitCode: 1, Stderr: "no such path"}
		}
		if slices.Contains(args, "log") {
			if slices.Contains(args, `json(parents.map(|p| p.commit_id())) ++ "\n"`) {
				return jj.RunResult{Stdout: `["p0"]` + "\n"}
			}
			if slices.Contains(args, `json(description) ++ "\n"`) {
				return jj.RunResult{Stdout: "\"saved: initial\"\n"}
			}
			return jj.RunResult{Stdout: ""}
		}
		return jj.RunResult{}
	}}
}

func attachTestWCProject(t *testing.T, a *App, opID, commitID, changeID, desc string, files []string, runner jj.Runner) *ProjectUIState {
	t.Helper()
	proj := &workspace.Project{ID: "ai-test-proj", Client: jj.NewClient(t.TempDir(), runner)}
	p := newProjectUIState(proj, nil, editor.DiffSplit, ViewWorkingCopy, "")
	p.OpID = opID
	p.WorkingCopy = &jj.Revision{
		CommitID:    commitID,
		ChangeID:    changeID,
		Description: desc,
		Parents:     []string{"p0"},
	}
	p.setWCDescText(desc, false)
	p.WCFiles = make([]jj.ChangedFile, len(files))
	for i, f := range files {
		p.WCFiles[i] = jj.ChangedFile{Path: f, Status: jj.FileModified}
	}
	p.WCFileTreeData = buildFileTree(p.WCFiles)
	p.syncWCCheckboxes(p.WCFiles)
	a.projects[p.ID] = p
	a.activeProjectID = p.ID
	a.activeProjectIDSig.Set(p.ID)
	return p
}

func TestAIScopeModesAndDescribeDialogIndependence(t *testing.T) {
	t.Parallel()
	a, tt, q := newTestApp(t, i18n.LocaleEn)

	var mu sync.Mutex
	var lastBody string
	srv := newFakeAIServer(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		lastBody = string(body)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(openAIResponseJSON("feat: describe historical")))
	})
	configureSessionAI(t, a, srv.URL+"/v1", "gpt-test")

	diffAll := "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1 +1 @@\n-oldA\n+newA\n" +
		"diff --git a/b.go b/b.go\n--- a/b.go\n+++ b/b.go\n@@ -1 +1 @@\n-oldB\n+newB\n"
	runner := fakeCommitRunner{handler: func(ctx context.Context, req jj.RunRequest) jj.RunResult {
		if slices.Contains(req.Args, "--summary") {
			return jj.RunResult{Stdout: "M a.go\nM b.go\n"}
		}
		if slices.Contains(req.Args, "diff") && slices.Contains(req.Args, "--git") {
			return jj.RunResult{Stdout: diffAll}
		}
		if len(req.Args) >= 2 && req.Args[0] == "file" && req.Args[1] == "show" {
			return jj.RunResult{Stdout: "package main\n"}
		}
		if slices.Contains(req.Args, "log") {
			if slices.Contains(req.Args, `json(parents.map(|p| p.commit_id())) ++ "\n"`) {
				return jj.RunResult{Stdout: `["p0"]` + "\n"}
			}
			if slices.Contains(req.Args, `json(description) ++ "\n"`) {
				return jj.RunResult{Stdout: "\"\"\n"}
			}
		}
		return jj.RunResult{}
	}}
	p := attachTestWCProject(t, a, "op1", "c1", "chg1", "", []string{"a.go", "b.go"}, runner)
	a.setActiveView(p, ViewWorkingCopy)
	tt.Frame()

	// 1. 零勾选 -> All
	label, isSubset, isInvalid, isEmpty := a.formatWCAIScopeLabel(p)
	if isSubset || isInvalid || isEmpty || label != a.tr.Tf("ai.scope.all", 2) {
		t.Fatalf("0-checked scope = (%q, subset=%v, invalid=%v, empty=%v)", label, isSubset, isInvalid, isEmpty)
	}

	// 2. 全选 -> All
	a.setAllWCChecked(p, true)
	label, isSubset, isInvalid, isEmpty = a.formatWCAIScopeLabel(p)
	if isSubset || isInvalid || isEmpty || label != a.tr.Tf("ai.scope.all", 2) {
		t.Fatalf("all-checked scope = (%q, subset=%v, invalid=%v, empty=%v)", label, isSubset, isInvalid, isEmpty)
	}

	// 3. 子集 -> Subset
	a.setAllWCChecked(p, false)
	a.setWCFileChecked(p, "a.go", true)
	label, isSubset, isInvalid, isEmpty = a.formatWCAIScopeLabel(p)
	if !isSubset || isInvalid || isEmpty || label != a.tr.Tf("ai.scope.files.one", 1) {
		t.Fatalf("subset scope = (%q, subset=%v, invalid=%v, empty=%v)", label, isSubset, isInvalid, isEmpty)
	}

	// 4. 混合（整文件 + 局部块） -> Subset
	a.rememberPartialChange(p, jj.PartialChange{
		OpID: "op1", CommitID: "c1", Path: "b.go", Patch: testPatch(t, "b.go"),
		SelectedLines: [][]bool{{false, true}},
	})
	label, isSubset, isInvalid, isEmpty = a.formatWCAIScopeLabel(p)
	if !isSubset || isInvalid || isEmpty || label != a.tr.Tf("ai.scope.mixed", 1, 1) {
		t.Fatalf("mixed scope = (%q, subset=%v, invalid=%v, empty=%v)", label, isSubset, isInvalid, isEmpty)
	}

	// 5. 历史弹窗独立性：即使 WC 处于 Invalidated，Describe 弹窗仍使用 ChangeScopeAll。
	a.invalidateWCSelection(p)
	p.bumpData()
	tt.Frame()
	if !tt.HasText(a.tr.T("ai.scope.invalidated")) {
		t.Fatalf("expected WC invalidated label in UI")
	}

	histRev := jj.Revision{CommitID: "hist1", ChangeID: "hchg1", Description: "old hist"}
	a.openDescribeDialog(p, histRev)
	tt.Frame()
	if !tt.HasText(a.tr.Tf("ai.scope.describe_target", histRev.DisplayChangeID())) {
		t.Fatalf("expected describe target badge in dialog")
	}
	a.startDescribeAIGenerate(p)
	waitUntil(t, tt, q, "describe dialog AI draft completed", func() bool {
		return !a.describeAIDraft.isBusy() && (a.describeAIDraft.Draft != nil || a.describeAIDraft.ErrorText != "")
	})
	if a.describeAIDraft.ErrorText != "" {
		t.Fatalf("describe dialog AI generate failed: %q (kind=%v)", a.describeAIDraft.ErrorText, a.describeAIDraft.ErrorKind)
	}
	if got := a.describeDlg.msgSig.Peek(); got != "feat: describe historical" {
		t.Fatalf("describe dialog text = %q, want %q", got, "feat: describe historical")
	}
	mu.Lock()
	bodyCopy := lastBody
	mu.Unlock()
	if !strings.Contains(bodyCopy, "a.go") || !strings.Contains(bodyCopy, "b.go") {
		t.Fatal("describe dialog AI request did not include full commit scope independently of WC selection")
	}
	assertTextFreeOfSecrets(t, "describe request body", bodyCopy, aiTestSyntheticKey)
	a.closeDescribeDialog()
}

func TestAIZeroRequestLocalBlocks(t *testing.T) {
	t.Parallel()
	a, tt, q := newTestApp(t, i18n.LocaleEn)

	var hits atomic.Int32
	srv := newFakeAIServer(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	})
	configureSessionAI(t, a, srv.URL+"/v1", "gpt-test")

	runner := newFakeAIRunner(nil, "", "")
	p := attachTestWCProject(t, a, "op1", "c1", "chg1", "", nil, runner)
	a.setActiveView(p, ViewWorkingCopy)
	tt.Frame()

	// 1. 空提交 -> 零请求
	a.startWCAIGenerate(p)
	waitUntil(t, tt, q, "empty commit block settled", func() bool { return !p.WCAIDraft.isBusy() })
	if hits.Load() != 0 {
		t.Fatalf("empty commit must send 0 HTTP requests, got %d", hits.Load())
	}

	// 2. 选择失效 -> 零请求
	p.WCFiles = []jj.ChangedFile{{Path: "a.go", Status: jj.FileModified}}
	p.WCFileTreeData = buildFileTree(p.WCFiles)
	a.invalidateWCSelection(p)
	p.bumpData()
	tt.Frame()
	a.startWCAIGenerate(p)
	waitUntil(t, tt, q, "invalidated selection block settled", func() bool { return !p.WCAIDraft.isBusy() })
	if hits.Load() != 0 {
		t.Fatalf("invalidated selection must send 0 HTTP requests, got %d", hits.Load())
	}

	// 3. 局部还原未完成 -> 零请求 + PausedBusy
	a.resetWCSelectionToAll(p)
	p.chunkRevert.active = true
	a.startWCAIGenerate(p)
	if !p.WCAIDraft.PausedBusy || hits.Load() != 0 {
		t.Fatalf("active chunk revert must pause AI and send 0 requests (paused=%v hits=%d)", p.WCAIDraft.PausedBusy, hits.Load())
	}
	p.chunkRevert.active = false

	// 4. 仅敏感文件 -> 零请求 + ErrOnlySensitive
	sensRunner := newFakeAIRunner(nil, "M .env\n", "")
	p.Project.Client = jj.NewClient(t.TempDir(), sensRunner)
	p.WCFiles = []jj.ChangedFile{{Path: ".env", Status: jj.FileModified}}
	p.WCFileTreeData = buildFileTree(p.WCFiles)
	p.bumpData()
	a.startWCAIGenerate(p)
	waitUntil(t, tt, q, "sensitive-only block settled", func() bool {
		return !p.WCAIDraft.isBusy() && p.WCAIDraft.ErrorText != ""
	})
	if !errors.Is(p.WCAIDraft.ErrorKind, ai.ErrOnlySensitive) {
		t.Fatalf("expected ErrOnlySensitive, got %v", p.WCAIDraft.ErrorKind)
	}
	if hits.Load() != 0 {
		t.Fatalf("sensitive-only commit must send 0 HTTP requests, got %d", hits.Load())
	}
}

func TestAIPreviewRechecksEnvCredential(t *testing.T) {
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	var hits atomic.Int32
	srv := newFakeAIServer(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
	})
	configureSessionAI(t, a, srv.URL+"/v1", "test-model")
	cfg := &a.cfg.AI
	cfg.CredentialSource = config.AICredentialSourceEnv
	cfg.APIKeyEnvVar = "JJGO_TEST_PREVIEW_CREDENTIAL"
	t.Setenv(cfg.APIKeyEnvVar, aiTestSyntheticKey)
	unbound := *cfg
	unbound.CredentialTarget = ""
	_, err := resolveAICredential(context.Background(), unbound, nil, nil, aiCredentialResolveOptions{
		LookupEnv: func(string) (string, bool) {
			t.Fatal("read an unbound credential")
			return "", false
		},
	})
	if !errors.Is(err, ai.ErrTargetMismatch) {
		t.Fatalf("missing target: %v", err)
	}
	diff := "diff --git a/main.go b/main.go\n--- a/main.go\n+++ b/main.go\n@@ -1 +1 @@\n-old\n+new\n"
	runner := newFakeAIRunner(map[string]string{"main.go": "new\n"}, "M main.go\n", diff)
	p := attachTestWCProject(t, a, "op1", "c1", "chg1", "", []string{"main.go"}, runner)
	a.setActiveView(p, ViewWorkingCopy)
	tt.Frame()
	a.openWCAIPreview(p)
	waitUntil(t, tt, q, "preview", func() bool { return a.aiPreview.Open })
	t.Setenv(cfg.APIKeyEnvVar, "")
	a.confirmAIPreviewSend()
	waitUntil(t, tt, q, "credential recheck", func() bool { return !p.WCAIDraft.isBusy() })
	if hits.Load() != 0 || !errors.Is(p.WCAIDraft.ErrorKind, ai.ErrMissingAPIKey) {
		t.Fatalf("requests=%d error=%v", hits.Load(), p.WCAIDraft.ErrorKind)
	}
}

func TestAIPreviewNoTimerInvalidationAndKeyClearing(t *testing.T) {
	t.Parallel()
	a, tt, q := newTestApp(t, i18n.LocaleEn)

	gate := make(chan struct{})
	var hits atomic.Int32
	srv := newFakeAIServer(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		<-gate
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(openAIResponseJSON("feat: sent from preview")))
	})
	configureSessionAI(t, a, srv.URL+"/v1", "gpt-test")

	diff := "diff --git a/main.go b/main.go\n--- a/main.go\n+++ b/main.go\n@@ -1 +1 @@\n-old\n+new\n"
	runner := newFakeAIRunner(map[string]string{"main.go": "package main\n"}, "M main.go\n", diff)
	p := attachTestWCProject(t, a, "op1", "c1", "chg1", "", []string{"main.go"}, runner)
	a.setActiveView(p, ViewWorkingCopy)
	tt.Frame()

	// 打开预览并停留（无计时器自动过期）
	a.openWCAIPreview(p)
	waitUntil(t, tt, q, "preview ready", func() bool { return a.aiPreview.Open })
	if !a.aiPreview.canSend() {
		t.Fatal("expected sendable preview")
	}
	if p.WCAIDraft.Cancel != nil || p.WCAIDraft.Phase != aiPhasePreview {
		t.Fatalf("preview must not hold active background cancel context (phase=%v)", p.WCAIDraft.Phase)
	}
	tt.Advance(3 * time.Minute)
	tt.Frame()
	if !a.aiPreview.Open || a.aiPreview.Stale || !a.aiPreview.canSend() || hits.Load() != 0 {
		t.Fatalf("preview stay must not time out or trigger requests (open=%v stale=%v hits=%d)", a.aiPreview.Open, a.aiPreview.Stale, hits.Load())
	}

	// 关闭预览立即清空请求正文
	a.closeAIPreview()
	if a.aiPreview.Open || a.aiPreview.Request.User != "" {
		t.Fatal("closing preview must clear request body")
	}

	// 选择变化使预览失效且禁止发送
	a.openWCAIPreview(p)
	waitUntil(t, tt, q, "preview reopened", func() bool { return a.aiPreview.Open })
	p.WCFiles = append(p.WCFiles, jj.ChangedFile{Path: "other.go", Status: jj.FileAdded})
	a.setWCFileChecked(p, "main.go", true)
	tt.Frame()
	if !a.aiPreview.Stale || a.aiPreview.canSend() {
		t.Fatal("expected selection change to mark preview stale and non-sendable")
	}
	a.confirmAIPreviewSend()
	if hits.Load() != 0 {
		t.Fatalf("stale preview must send 0 HTTP requests, got %d", hits.Load())
	}
	a.closeAIPreview()

	// 配置变更使预览失效
	a.openWCAIPreview(p)
	waitUntil(t, tt, q, "preview reopened for config test", func() bool { return a.aiPreview.Open })
	a.cfg.AI.Model = "gpt-other"
	a.cfgStateMu.Lock()
	a.aiConfigVersion++
	a.cfgStateMu.Unlock()
	a.onAIConfigChanged()
	if !a.aiPreview.Stale || a.aiPreview.canSend() {
		t.Fatal("expected AI config change to mark preview stale")
	}
	a.closeAIPreview()

	// 确认发送在 HTTP 返回前清空预览快照
	a.cfg.AI.Model = "gpt-test"
	a.cfgStateMu.Lock()
	a.aiConfigVersion++
	a.cfgStateMu.Unlock()
	a.onAIConfigChanged()
	a.openWCAIPreview(p)
	waitUntil(t, tt, q, "preview reopened for send test", func() bool { return a.aiPreview.Open })
	a.confirmAIPreviewSend()
	if a.aiPreview.Open || a.aiPreview.Request.User != "" {
		t.Fatal("confirmAIPreviewSend must clear preview immediately before HTTP returns")
	}
	close(gate)
	waitUntil(t, tt, q, "preview send completed", func() bool {
		return p.WCAIDraft.Draft != nil && !p.WCAIDraft.isBusy()
	})
	if hits.Load() != 1 {
		t.Fatalf("expected exactly 1 HTTP request after confirm send, got %d", hits.Load())
	}
}

func TestAIConsecutiveGenerateRevertAndManualEdit(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		savedDesc string
		initText  string
		initDirty bool
	}{
		{name: "empty", savedDesc: "", initText: "", initDirty: false},
		{name: "saved", savedDesc: "saved: initial", initText: "saved: initial", initDirty: false},
		{name: "unsaved", savedDesc: "saved: baseline", initText: "unsaved: local edit", initDirty: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, tt, q := newTestApp(t, i18n.LocaleEn)
			var seq atomic.Int32
			srv := newFakeAIServer(t, func(w http.ResponseWriter, r *http.Request) {
				n := seq.Add(1)
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(openAIResponseJSON("ai draft " + string(rune('0'+n)))))
			})
			configureSessionAI(t, a, srv.URL+"/v1", "gpt-test")

			diff := "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1 +1 @@\n-old\n+new\n"
			runner := newFakeAIRunner(map[string]string{"a.go": "package main\n"}, "M a.go\n", diff)
			p := attachTestWCProject(t, a, "op1", "c1", "chg1", tc.savedDesc, []string{"a.go"}, runner)
			p.setWCDescText(tc.initText, tc.initDirty)
			a.setActiveView(p, ViewWorkingCopy)
			tt.Frame()

			for i := 1; i <= 3; i++ {
				want := "ai draft " + string(rune('0'+i))
				a.startWCAIGenerate(p)
				waitUntil(t, tt, q, "generation complete", func() bool {
					return !p.WCAIDraft.isBusy() && (p.currentWCDescText() == want || p.WCAIDraft.ErrorText != "")
				})
				if p.WCAIDraft.ErrorText != "" {
					t.Fatalf("generation %d failed: %q (kind=%v)", i, p.WCAIDraft.ErrorText, p.WCAIDraft.ErrorKind)
				}
			}

			if !a.revertWCAIDraft(p) {
				t.Fatal("expected revertWCAIDraft to succeed")
			}
			if got := p.currentWCDescText(); got != tc.initText {
				t.Fatalf("after 3 consecutive generations, revert restored %q, want original %q", got, tc.initText)
			}
			if p.WCDescDirty != tc.initDirty {
				t.Fatalf("after revert, WCDescDirty = %v, want %v", p.WCDescDirty, tc.initDirty)
			}
			if p.WCAIDraft.Draft != nil {
				t.Fatal("expected revert to consume draft record")
			}
		})
	}

	t.Run("manual edit clears revert", func(t *testing.T) {
		a, tt, q := newTestApp(t, i18n.LocaleEn)
		srv := newFakeAIServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(openAIResponseJSON("ai draft 1")))
		})
		configureSessionAI(t, a, srv.URL+"/v1", "gpt-test")
		diff := "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1 +1 @@\n-old\n+new\n"
		runner := newFakeAIRunner(map[string]string{"a.go": "package main\n"}, "M a.go\n", diff)
		p := attachTestWCProject(t, a, "op1", "c1", "chg1", "", []string{"a.go"}, runner)
		a.setActiveView(p, ViewWorkingCopy)
		tt.Frame()

		// Focus WC TextArea before generation so typing also proves focus is preserved.
		if err := tt.Focus(a.tr.T("wc.desc_placeholder")); err != nil {
			t.Fatalf("could not focus WC textarea: %v", err)
		}
		a.startWCAIGenerate(p)
		waitUntil(t, tt, q, "ai draft populated", func() bool {
			return !p.WCAIDraft.isBusy() && p.WCAIDraft.Draft != nil
		})
		tt.Frame()
		if !tt.HasText(a.tr.T("ai.action.revert")) {
			t.Fatal("expected revert button after generation")
		}
		tt.Type(" user edit")
		tt.Frame()
		hasExactRevert := false
		for _, txt := range tt.Texts() {
			if txt == a.tr.T("ai.action.revert") {
				hasExactRevert = true
				break
			}
		}
		if p.WCAIDraft.Draft != nil || hasExactRevert || !tt.HasText(a.tr.T("ai.action.generate")) {
			t.Fatalf("expected manual edit to clear revert record and hide revert button (hasDraft=%v hasExactRevert=%v hasGenerate=%v)", p.WCAIDraft.Draft != nil, hasExactRevert, tt.HasText(a.tr.T("ai.action.generate")))
		}
	})
}

func TestAIDescribeDialogPreservesWCDirtyDraft(t *testing.T) {
	t.Parallel()
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	runner := fakeCommitRunner{handler: func(ctx context.Context, req jj.RunRequest) jj.RunResult {
		return jj.RunResult{}
	}}
	p := attachTestWCProject(t, a, "op1", "c_wc", "chg_wc", "saved", []string{"a.go"}, runner)
	p.setWCDescText("wc dirty draft", true)
	p.WCAIDraft.Draft = &aiStoredDraft{
		TargetKind:   aiTargetWorkingCopy,
		ProjectID:    p.ID,
		CommitID:     "c_wc",
		ChangeID:     "chg_wc",
		Text:         "wc dirty draft",
		PreviousText: "saved",
		HadPrevious:  true,
	}

	a.execDescribeFromDialog(p, "c_hist", "hist: updated")
	waitUntil(t, tt, q, "dialog describe finished", func() bool { return !p.writing })

	if !p.WCDescDirty || p.currentWCDescText() != "wc dirty draft" {
		t.Fatalf("execDescribeFromDialog cleared WC dirty draft: dirty=%v text=%q", p.WCDescDirty, p.currentWCDescText())
	}
	if p.WCAIDraft.Draft == nil {
		t.Fatal("execDescribeFromDialog cleared WC AI draft revert record")
	}
}

func TestAIWriteFailureKeepsDraftAndConcurrentInputProtection(t *testing.T) {
	t.Parallel()

	t.Run("WC describe failure preserves draft", func(t *testing.T) {
		a, tt, q := newTestApp(t, i18n.LocaleEn)
		runner := fakeCommitRunner{handler: func(ctx context.Context, req jj.RunRequest) jj.RunResult {
			return jj.RunResult{Err: errors.New("write failed"), ExitCode: 1, Stderr: "write failed"}
		}}
		p := attachTestWCProject(t, a, "op1", "c1", "chg1", "saved", []string{"a.go"}, runner)
		p.setWCDescText("ai generated", true)
		p.WCAIDraft.Draft = &aiStoredDraft{CommitID: "c1", Text: "ai generated", PreviousText: "saved", HadPrevious: true}

		a.execDescribeFromWorkingCopy(p, "c1", "ai generated")
		waitUntil(t, tt, q, "failed WC describe finished", func() bool { return !p.writing })
		if !p.WCDescDirty || p.currentWCDescText() != "ai generated" || p.WCAIDraft.Draft == nil {
			t.Fatal("WC describe failure must preserve dirty flag, draft text, and revert record")
		}
	})

	t.Run("WC describe concurrent edit not cleared", func(t *testing.T) {
		var started atomic.Bool
		release := make(chan struct{})
		a, tt, q := newTestApp(t, i18n.LocaleEn)
		runner := fakeCommitRunner{handler: func(ctx context.Context, req jj.RunRequest) jj.RunResult {
			started.Store(true)
			<-release
			return jj.RunResult{}
		}}
		p := attachTestWCProject(t, a, "op1", "c1", "chg1", "saved", []string{"a.go"}, runner)
		p.setWCDescText("old submitted", true)
		p.WCAIDraft.Draft = &aiStoredDraft{CommitID: "c1", Text: "old submitted", PreviousText: "saved", HadPrevious: true}

		a.execDescribeFromWorkingCopy(p, "c1", "old submitted")
		waitUntil(t, tt, q, "concurrent WC describe entered runner", func() bool { return started.Load() })
		// Concurrent user typing before write finishes.
		p.setWCDescText("newer user typing", true)
		close(release)
		waitUntil(t, tt, q, "concurrent WC describe finished", func() bool { return !p.writing })

		if !p.WCDescDirty || p.currentWCDescText() != "newer user typing" {
			t.Fatalf("concurrent edit must remain dirty and intact: dirty=%v text=%q", p.WCDescDirty, p.currentWCDescText())
		}
	})

	t.Run("describe dialog save failure keeps dialog open and draft", func(t *testing.T) {
		a, tt, q := newTestApp(t, i18n.LocaleEn)
		runner := fakeCommitRunner{handler: func(ctx context.Context, req jj.RunRequest) jj.RunResult {
			if slices.Contains(req.Args, "describe") {
				return jj.RunResult{Err: errors.New("save rejected"), ExitCode: 1, Stderr: "save rejected"}
			}
			return jj.RunResult{}
		}}
		p := attachTestWCProject(t, a, "op1", "c1", "chg1", "saved", []string{"a.go"}, runner)
		a.openDescribeDialog(p, jj.Revision{CommitID: "h1", ChangeID: "chgH", Description: "old"})
		a.describeDlg.msgSig.Set("new desc draft")
		a.describeAIDraft.Draft = &aiStoredDraft{TargetKind: aiTargetDescribeDialog, CommitID: "h1", Text: "new desc draft", PreviousText: "old"}
		tt.Frame()

		if err := tt.Click(a.tr.T("dialog.save")); err != nil {
			t.Fatalf("click Save in describe dialog: %v", err)
		}
		waitUntil(t, tt, q, "failed describe dialog save finished", func() bool { return !p.writing })
		if !a.describeDlg.Open || a.describeDlg.msgSig.Peek() != "new desc draft" || a.describeAIDraft.Draft == nil {
			t.Fatal("describe dialog save failure must keep dialog open, draft text, and revert record")
		}
		a.closeDescribeDialog()
	})
}

func TestAIDraftSwitchABAndDivergentIsolation(t *testing.T) {
	t.Parallel()
	a, _ := newTestModel(t, i18n.LocaleEn)
	runner := fakeCommitRunner{handler: func(ctx context.Context, req jj.RunRequest) jj.RunResult { return jj.RunResult{} }}
	p := attachTestWCProject(t, a, "op1", "cA1", "chgA", "savedA", []string{"a.go"}, runner)
	p.WCAIDraft.Draft = &aiStoredDraft{
		TargetKind:   aiTargetWorkingCopy,
		ProjectID:    p.ID,
		CommitID:     "cA1",
		ChangeID:     "chgA",
		OpID:         "op1",
		Text:         "draft A",
		PreviousText: "savedA",
		HadPrevious:  true,
	}

	// A -> B
	p.OpID = "op2"
	p.WorkingCopy = &jj.Revision{CommitID: "cB", ChangeID: "chgB", Description: "savedB"}
	p.syncWCAIDraftAfterSnapshot(a, "cA1", "chgA", "op2")
	if p.WCAIDraft.Draft != nil {
		t.Fatal("target B must not inherit target A draft")
	}

	// B -> A
	p.OpID = "op3"
	p.WorkingCopy = &jj.Revision{CommitID: "cA1", ChangeID: "chgA", Description: "savedA"}
	p.syncWCAIDraftAfterSnapshot(a, "cB", "chgB", "op3")
	if p.WCAIDraft.Draft == nil || p.WCAIDraft.Draft.CommitID != "cA1" || p.WCAIDraft.Draft.Text != "draft A" {
		t.Fatal("returning to commit A must restore A's own draft")
	}
	if !p.WCAIDraft.Draft.Stale {
		t.Fatal("returning to commit A under newer OpID must mark draft stale")
	}

	// A -> divergent A' (same ChangeID, different CommitID)
	p.OpID = "op4"
	p.WorkingCopy = &jj.Revision{CommitID: "cA2", ChangeID: "chgA", Description: "savedA2", Divergent: true}
	p.syncWCAIDraftAfterSnapshot(a, "cA1", "chgA", "op4")
	if p.WCAIDraft.Draft == nil || !p.WCAIDraft.Draft.Stale || p.WCAIDraft.Draft.StaleReason != "target_changed" {
		t.Fatalf("same-change new commit must mark draft stale with target_changed, got %+v", p.WCAIDraft.Draft)
	}
	if parked := p.WCAIDraftsByCommit["cA1"]; parked == nil || parked.Text != "draft A" {
		t.Fatal("expected original cA1 draft to remain parked under its exact CommitID")
	}
}

func TestAIMixedCommitSplitOKSquashFails(t *testing.T) {
	t.Parallel()
	a, q := newTestModel(t, i18n.LocaleEn)
	opHex := strings.Repeat("a", 128)
	commitHex := strings.Repeat("b", 40)
	runner := fakeCommitRunner{handler: func(ctx context.Context, req jj.RunRequest) jj.RunResult {
		if slices.Contains(req.Args, "squash") {
			return jj.RunResult{Err: errors.New("squash boom"), ExitCode: 1, Stderr: "squash boom"}
		}
		if slices.Contains(req.Args, "op") && slices.Contains(req.Args, "log") {
			return jj.RunResult{Stdout: opHex + "\n"}
		}
		if slices.Contains(req.Args, "log") {
			return jj.RunResult{Stdout: `{"commit_id":"` + commitHex + `","current_working_copy":true}` + "\n"}
		}
		if slices.Contains(req.Args, "--types") {
			return jj.RunResult{Stdout: "FF a.go\n"}
		}
		return jj.RunResult{}
	}}
	p := attachTestWCProject(t, a, opHex, commitHex, "chg1", "saved", []string{"a.go", "b.go"}, runner)
	p.setWCDescText("mixed commit draft", true)
	p.WCAIDraft.Draft = &aiStoredDraft{CommitID: commitHex, Text: "mixed commit draft", PreviousText: "saved"}
	a.aiPreview.openPreview(aiPreviewState{
		TargetKind: aiTargetWorkingCopy,
		ProjectID:  p.ID,
		CommitID:   commitHex,
		OpID:       opHex,
		Request:    ai.GenerateRequest{User: "preview body"},
	})
	a.rememberPartialChange(p, jj.PartialChange{
		OpID: opHex, CommitID: commitHex, Path: "a.go", Patch: testPatch(t, "a.go"),
		SelectedLines: [][]bool{{false, true}},
	})
	a.setWCFileChecked(p, "b.go", true)

	a.execCommit(p, "mixed commit draft")
	if !a.confirmDlg.Open || p.writing {
		t.Fatal("scope change must pause the write for review")
	}
	confirm := a.confirmDlg.OnConfirm
	a.closeConfirmDialog()
	confirm()
	a.WaitIdle()
	drainUIQueue(q)

	if p.WCSelectionMode != WCSelectionInvalidated {
		t.Fatalf("expected Invalidated selection after split ok + squash fail, got %v", p.WCSelectionMode)
	}
	if !p.WCAIDraft.Draft.Stale || !p.WCAIDraft.Draft.ScopeChanged {
		t.Fatalf("expected WC AI draft marked stale & scope changed, got %+v", p.WCAIDraft.Draft)
	}
	if !a.aiPreview.Stale || a.aiPreview.StaleReason != "selection_invalidated" {
		t.Fatalf("expected AI preview marked stale(selection_invalidated), got stale=%v reason=%q", a.aiPreview.Stale, a.aiPreview.StaleReason)
	}
	if !p.WCDescDirty {
		t.Fatal("mixed commit partial failure must preserve WCDescDirty")
	}
	if !strings.Contains(p.ToastMsg, a.tr.T("ai.commit.mixed_split_ok_squash_failed")) {
		t.Fatalf("expected mixed commit failure toast, got %q", p.ToastMsg)
	}
}

func TestAICancelAndReopenDescribeLateCallbackIsolation(t *testing.T) {
	t.Parallel()
	a, tt, q := newTestApp(t, i18n.LocaleEn)

	var firstEntered atomic.Bool
	releaseFirst := make(chan struct{})
	var hits atomic.Int32
	srv := newFakeAIServer(t, func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			firstEntered.Store(true)
			<-releaseFirst
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(openAIResponseJSON("STALE LATE DRAFT")))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(openAIResponseJSON("fresh draft")))
	})
	configureSessionAI(t, a, srv.URL+"/v1", "gpt-test")

	diff := "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1 +1 @@\n-old\n+new\n"
	runner := newFakeAIRunner(map[string]string{"a.go": "package main\n"}, "M a.go\n", diff)
	p := attachTestWCProject(t, a, "op1", "c1", "chg1", "", []string{"a.go"}, runner)

	a.openDescribeDialog(p, jj.Revision{CommitID: "h1", ChangeID: "chgH1", Description: "first"})
	tt.Frame()
	a.startDescribeAIGenerate(p)
	waitUntil(t, tt, q, "first describe AI HTTP request entered", func() bool { return firstEntered.Load() })

	// 关闭并立即重开弹窗实例 2
	a.closeDescribeDialog()
	a.openDescribeDialog(p, jj.Revision{CommitID: "h2", ChangeID: "chgH2", Description: "instance 2 text"})
	tt.Frame()

	// 放行实例 1 的迟到响应
	close(releaseFirst)
	a.WaitIdle()
	q.drain(tt)
	tt.Frame()

	if got := a.describeDlg.msgSig.Peek(); got != "instance 2 text" {
		t.Fatalf("late callback polluted reopened describe dialog: got %q", got)
	}
	if a.describeAIDraft.Draft != nil || a.describeAIDraft.ErrorText != "" {
		t.Fatal("late callback leaked draft/error into reopened describe dialog")
	}
	a.closeDescribeDialog()
}

func TestSettingsAIPresetEndpointSwitchTestProbeAndPlaintextBlock(t *testing.T) {
	t.Parallel()
	a, tt, q := newTestApp(t, i18n.LocaleEn)

	var mu sync.Mutex
	var probeBody string
	srv := newFakeAIServer(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		probeBody = string(body)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(openAIResponseJSON("OK")))
	})
	a.aiHTTPClient = &http.Client{Timeout: 10 * time.Second}

	runner := newFakeAIRunner(nil, "M secret.txt\n", aiTestRepoSecretMarker)
	p := attachTestWCProject(t, a, "op1", "c1", "chg1", aiTestRepoSecretMarker, []string{"secret.txt"}, runner)
	p.setWCDescText("UNSAVED_DRAFT_"+aiTestRepoSecretMarker, true)

	a.openSettingsDialog(SettingsTabIntegrations)
	waitUntil(t, tt, q, "settings dialog secret states loaded", func() bool {
		return a.settingsDlg.AISecretLoaded
	})

	// 1. 预设与端点切换清空凭据与测试结果
	a.applyAIPreset("openai")
	a.settingsDlg.aiBaseURLSig.Set(srv.URL + "/v1")
	a.settingsDlg.aiModelSig.Set("gpt-test")
	a.settingsDlg.aiCredSourceSig.Set(config.AICredentialSourceSession)
	a.settingsDlg.aiAPIKeySig.Set(aiTestSyntheticKey)
	a.settingsDlg.AITestOK = true
	a.settingsDlg.AITestResultMsg = "Connected (12 ms)"
	tt.Frame()

	// 测试连接探测不带仓库标记且不改配置
	cfgBefore, _ := json.Marshal(a.cfg)
	a.startAITestConnection()
	waitUntil(t, tt, q, "AI test connection completed", func() bool {
		return !a.settingsDlg.AITestBusy && a.settingsDlg.AITestResultMsg != ""
	})
	if !a.settingsDlg.AITestOK {
		t.Fatalf("expected test connection OK, got %q", a.settingsDlg.AITestResultMsg)
	}
	mu.Lock()
	bodyCopy := probeBody
	mu.Unlock()
	if !strings.Contains(bodyCopy, ai.TestProbePrompt) {
		t.Fatal("test probe missing fixed probe prompt")
	}
	assertTextFreeOfSecrets(t, "test probe body", bodyCopy, aiTestRepoSecretMarker, aiTestSyntheticKey)
	cfgAfter, _ := json.Marshal(a.cfg)
	if string(cfgBefore) != string(cfgAfter) {
		t.Fatal("test connection mutated in-memory app config")
	}

	// 切换预设清空凭据与测试结果
	a.applyAIPreset("anthropic")
	tt.Frame()
	if a.settingsDlg.AICredentialSource != "" || a.settingsDlg.AICredentialTarget != "" || a.settingsDlg.AIAPIKeyInput != "" {
		t.Fatal("switching AI preset must clear credential source, target, and temp API key")
	}
	if a.settingsDlg.AITestOK || a.settingsDlg.AITestResultMsg != "" || !a.settingsDlg.AITargetChanged {
		t.Fatal("switching AI preset must clear test result and set AITargetChanged")
	}

	// 切换端点 URL 同样清空凭据与测试结果
	a.settingsDlg.aiCredSourceSig.Set(config.AICredentialSourceSession)
	a.settingsDlg.aiAPIKeySig.Set(aiTestSyntheticKey)
	a.settingsDlg.AITestOK = true
	a.settingsDlg.AITestResultMsg = "Connected"
	a.settingsDlg.aiBaseURLSig.Set("https://custom.example/v1")
	tt.Frame()
	if a.settingsDlg.AICredentialSource != "" || a.settingsDlg.AIAPIKeyInput != "" || a.settingsDlg.AITestOK || a.settingsDlg.AITestResultMsg != "" {
		t.Fatal("changing AI endpoint URL must clear credential and test result")
	}

	// 2. 保存拦截明文 Key
	a.settingsDlg.aiEnabledSig.Set(true)
	a.settingsDlg.aiBaseURLSig.Set(srv.URL + "/v1")
	a.settingsDlg.aiModelSig.Set("gpt-test")
	a.settingsDlg.aiCredSourceSig.Set(config.AICredentialSourceSession)
	a.settingsDlg.aiAPIKeySig.Set(aiTestSyntheticKey)
	a.settingsDlg.aiInstructionsSig.Set("leak " + aiTestSyntheticKey)
	tt.Frame()
	if a.applySettings() {
		t.Fatal("applySettings must block saving plaintext API key inside instructions")
	}
	if a.settingsDlg.AIErrorText != a.tr.T("settings.ai.err_instructions_has_key") {
		t.Fatalf("unexpected error text for leaked key in instructions: %q", a.settingsDlg.AIErrorText)
	}
	if raw, err := os.ReadFile(a.cfgPath); err == nil {
		assertTextFreeOfSecrets(t, "config.json", string(raw), aiTestSyntheticKey)
	}
	a.closeSettingsDialog()
}

func TestAISecretFiveStatesInSettings(t *testing.T) {
	t.Parallel()
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	store := newFakeSecretStore(secret.BackendKeychain)
	a.cfgStateMu.Lock()
	a.secretStore = store
	a.cfgStateMu.Unlock()

	a.cfg.AI.Enabled = true
	a.cfg.AI.Protocol = config.AIProtocolOpenAICompat
	a.cfg.AI.BaseURL = "https://api.openai.com/v1"
	a.cfg.AI.Model = "gpt-test"
	a.cfg.AI.CredentialSource = config.AICredentialSourceStore
	target, err := resolveAITarget(a.cfg.AI.Protocol, a.cfg.AI.BaseURL)
	if err != nil {
		t.Fatal(err)
	}
	a.cfg.AI.CredentialTarget = target.Target

	// 1. Not saved
	a.openSettingsDialog(SettingsTabIntegrations)
	waitUntil(t, tt, q, "AI not saved loaded", func() bool { return a.settingsDlg.AISecretLoaded })
	if !tt.HasText(a.tr.T("secret.status.not_saved")) {
		t.Fatal("expected AI not-saved badge")
	}
	a.closeSettingsDialog()

	// Seed stored AI key.
	res := a.saveSecret(context.Background(), saveSecretRequest{
		Purpose: secret.PurposeAIKey,
		Target:  target.TargetDigest,
		Secret:  []byte(aiTestSyntheticKey),
		ExtraAIApply: func(cfg *config.Config) {
			cfg.AI.CredentialSource = config.AICredentialSourceStore
			cfg.AI.CredentialTarget = target.Target
		},
	})
	if res.Status != config.PublishPublished || res.Config.AI.CredentialRef == nil {
		t.Fatal("failed to seed AI secret reference")
	}
	a.cfg = res.Config
	ref := a.cfg.AI.CredentialRef.Clone()

	// 2. Saved
	a.openSettingsDialog(SettingsTabIntegrations)
	waitUntil(t, tt, q, "AI saved loaded", func() bool { return a.settingsDlg.AISecretLoaded })
	if !tt.HasText(a.tr.Tf("secret.status.saved_backend", a.tr.T("secret.backend.keychain"))) {
		t.Fatal("expected AI saved backend badge")
	}
	a.closeSettingsDialog()

	// 3. Needs unlock
	store.mu.Lock()
	store.avail = secret.Availability{Status: secret.StatusNeedsUnlock, Backend: secret.BackendKeychain, UsesRef: true}
	store.mu.Unlock()
	a.openSettingsDialog(SettingsTabIntegrations)
	waitUntil(t, tt, q, "AI locked loaded", func() bool { return a.settingsDlg.AISecretLoaded })
	if !tt.HasText(a.tr.T("secret.status.locked")) || !tt.HasText(a.tr.T("settings.ai.store_locked_hint")) {
		t.Fatal("expected AI locked badge and hint")
	}
	a.closeSettingsDialog()

	// 4. Unavailable
	store.mu.Lock()
	store.avail = secret.Availability{Status: secret.StatusUnavailable, Backend: secret.BackendKeychain, UsesRef: true}
	store.mu.Unlock()
	a.openSettingsDialog(SettingsTabIntegrations)
	waitUntil(t, tt, q, "AI unavailable loaded", func() bool { return a.settingsDlg.AISecretLoaded })
	if !tt.HasText(a.tr.T("secret.status.unavailable")) || !tt.HasText(a.tr.T("settings.ai.store_unavailable_hint")) {
		t.Fatal("expected AI unavailable badge and hint")
	}
	a.closeSettingsDialog()

	// 5. Pending cleanup
	a.cfg.AI.CredentialRef = nil
	a.cfg.PendingSecretCleanup = []config.PendingSecretCleanup{{
		Backend: string(secret.BackendKeychain),
		Purpose: string(secret.PurposeAIKey),
		Target:  target.TargetDigest,
		ID:      ref.ID,
	}}
	store.mu.Lock()
	store.avail = secret.Availability{Status: secret.StatusAvailable, Backend: secret.BackendKeychain, UsesRef: true}
	store.mu.Unlock()
	a.openSettingsDialog(SettingsTabIntegrations)
	waitUntil(t, tt, q, "AI pending cleanup loaded", func() bool { return a.settingsDlg.AISecretLoaded })
	if !tt.HasText(a.tr.T("secret.status.pending_cleanup")) || !tt.HasText(a.tr.T("settings.ai.retry_cleanup")) {
		t.Fatal("expected AI pending-cleanup badge and retry button")
	}
	a.closeSettingsDialog()
}

func TestAIModelRefreshFallbackAndCancellation(t *testing.T) {
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	var hits atomic.Int32
	var waiting atomic.Bool
	srv := newFakeAIServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Method != http.MethodGet {
			t.Error("unexpected endpoint")
		}
		switch hits.Add(1) {
		case 1:
			w.WriteHeader(http.StatusNotFound)
		case 2:
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"data":[{"id":"remote-model"}]}`)
		default:
			waiting.Store(true)
			select {
			case <-r.Context().Done():
			case <-time.After(4 * time.Second):
				t.Error("model request not canceled")
			}
		}
	})
	configureSessionAI(t, a, srv.URL+"/v1", "manual-model")
	a.openSettingsDialog(SettingsTabIntegrations)
	d := &a.settingsDlg
	waitUntil(t, tt, q, "settings ready", func() bool { return d.AISecretLoaded })
	if d.modelList.cancel != nil || hits.Load() != 0 {
		t.Fatal("opening settings triggered discovery")
	}
	d.Scroll.ScrollTo(0, 400)
	tt.Frame()
	refresh := func() {
		t.Helper()
		if err := tt.Click(a.tr.T("settings.ai.models_refresh")); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	refresh()
	waitUntil(t, tt, q, "manual fallback", func() bool { return d.modelList.message != "" })
	if d.aiModelSig.Peek() != "manual-model" || d.modelList.message != a.tr.T("settings.ai.models_unsupported") {
		t.Fatal("manual fallback failed")
	}
	d.aiModelSig.Set("new-manual-model")
	tt.Frame()
	refresh()
	waitUntil(t, tt, q, "refresh successful", func() bool { return len(d.modelList.items) == 1 })
	if d.aiModelSig.Peek() != "new-manual-model" {
		t.Fatal("refresh replaced manual input")
	}
	refresh()
	waitUntil(t, tt, q, "pending request", waiting.Load)
	d.aiBaseURLSig.Set(srv.URL + "/new/v1")
	tt.Frame()
	a.WaitIdle()
	q.drain(tt)
	if d.modelList.cancel != nil || len(d.modelList.items) != 0 || d.modelList.message != "" || hits.Load() != 3 {
		t.Fatal("old endpoint retained model state")
	}
}

func TestAIMixedSelectionRealJJ_Slow(t *testing.T) {
	markSlowTest(t)
	src := createRealTestRepo(t)
	repo := filepath.Join(t.TempDir(), "repo")
	copyTestDir(t, src, repo)
	for name, body := range map[string]string{
		"hello.txt":    "NEW_SELECTED\nNEW_EXCLUDED\n",
		"whole.txt":    "WHOLE_INCLUDED\n",
		"excluded.txt": "FILE_EXCLUDED\n",
	} {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	var hits atomic.Int32
	var lists atomic.Int32
	srv := newFakeAIServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+aiTestSyntheticKey {
			t.Error("missing credential")
		}
		if r.Method == http.MethodGet {
			if r.URL.Path != "/gateway/v1/models" || r.ContentLength != 0 {
				t.Error("invalid model discovery request")
			}
			lists.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"data":[{"id":"fast-model"},{"id":"selected-model"}]}`)
			return
		}
		hits.Add(1)
		body, err := io.ReadAll(r.Body)
		if r.URL.Path != "/gateway/v1/chat/completions" || !strings.Contains(string(body), "selected-model") {
			t.Error("wrong generation endpoint or model")
		}
		if err != nil || strings.Contains(string(body), "EXCLUDED") || !strings.Contains(string(body), "NEW_SELECTED") || !strings.Contains(string(body), "WHOLE_INCLUDED") {
			t.Error("incorrect HTTP scope")
		}
		assertTextFreeOfSecrets(t, "real JJ AI request", string(body), aiTestSyntheticKey, repo)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(openAIResponseJSON("fix: update hello line")))
	})
	a.openSettingsDialog(SettingsTabIntegrations)
	d := &a.settingsDlg
	waitUntil(t, tt, q, "settings", func() bool { return d.AISecretLoaded })
	d.aiEnabledSig.Set(true)
	d.aiBaseURLSig.Set(srv.URL + "/gateway/v1")
	tt.Frame()
	d.aiCredSourceSig.Set(config.AICredentialSourceSession)
	tt.Frame()
	d.aiAPIKeySig.Set(aiTestSyntheticKey)
	tt.Frame()
	waitUntil(t, tt, q, "automatic models", func() bool { return len(d.modelList.items) == 2 })
	if lists.Load() != 1 || hits.Load() != 0 {
		t.Fatal("unexpected automatic requests")
	}
	d.Scroll.ScrollTo(0, 500)
	tt.Frame()
	if err := tt.Click(a.tr.T("settings.ai.models_pick")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("selected")
	tt.Frame()
	if tt.HasText("fast-model") {
		t.Fatal("model search failed to filter")
	}
	if err := tt.Click("selected-model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click(a.tr.T("dialog.save")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	loaded, err := config.Load(a.cfgPath)
	if err != nil || d.Open || loaded.AI.Model != "selected-model" {
		t.Fatalf("failed to persist selected model: %v %s", err, d.AIErrorText)
	}

	a.OpenDirectory(repo)
	waitUntil(t, tt, q, "real repo loaded", func() bool {
		p := a.activeProject()
		return p != nil && !p.Loading && p.WorkingCopy != nil
	})
	p := a.activeProject()
	a.setActiveView(p, ViewWorkingCopy)
	tt.Frame()
	diff, err := p.Project.Client.DiffSingleFileGit(context.Background(), p.OpID, p.WorkingCopy.CommitID, "hello.txt", 65536)
	if err != nil {
		t.Fatal(err)
	}
	patches, err := editor.ParsePatch(diff.Patch)
	if err != nil || len(patches) != 1 || len(patches[0].Hunks) != 1 || len(patches[0].Hunks[0].Lines) < 2 {
		t.Fatal(diff.Patch, err)
	}
	mask := make([]bool, len(patches[0].Hunks[0].Lines))
	mask[len(mask)-2] = true
	a.rememberPartialChange(p, jj.PartialChange{OpID: p.OpID, CommitID: p.WorkingCopy.CommitID, Path: "hello.txt", Patch: patches[0], SelectedLines: [][]bool{mask}})
	a.setWCFileChecked(p, "whole.txt", true)
	a.openWCAIPreview(p)
	waitUntil(t, tt, q, "preview", func() bool { return a.aiPreview.Open || p.WCAIDraft.ErrorKind != nil })
	if !a.aiPreview.Open {
		t.Fatal(p.WCAIDraft.ErrorKind)
	}
	user := a.aiPreview.Request.User
	if !strings.Contains(user, "NEW_SELECTED") || !strings.Contains(user, "WHOLE_INCLUDED") || strings.Contains(user, "EXCLUDED") {
		t.Error("incorrect prompt scope")
	}
	a.confirmAIPreviewSend()
	waitUntil(t, tt, q, "generate", func() bool { return !p.WCAIDraft.isBusy() })
	if hits.Load() != 1 || p.currentWCDescText() != "fix: update hello line" {
		t.Fatal(p.currentWCDescText(), p.WCAIDraft.ErrorKind)
	}
	a.setWCFileChecked(p, "whole.txt", false)
	a.execCommit(p, p.currentWCDescText())
	tt.Frame()
	if !a.confirmDlg.Open || p.writing {
		t.Fatal("stale draft was not blocked")
	}
	if err := tt.Click(a.tr.T("dialog.cancel")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.confirmDlg.Open || p.writing || p.currentWCDescText() != "fix: update hello line" {
		t.Fatal("cancel lost draft")
	}
	a.setWCFileChecked(p, "whole.txt", true)
	a.execCommit(p, p.currentWCDescText())
	tt.Frame()
	if err := tt.Click(a.tr.T("ai.review.commit")); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "commit", func() bool { return !p.writing && !p.Loading })
	cmd := exec.Command("jj", "show", "-r", "@-", "--git")
	cmd.Dir = repo
	body, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatal(string(body), err)
	}
	if !strings.Contains(string(body), "fix: update hello line") || !strings.Contains(string(body), "NEW_SELECTED") || !strings.Contains(string(body), "WHOLE_INCLUDED") || strings.Contains(string(body), "EXCLUDED") {
		t.Fatal("incorrect commit")
	}
}

func TestAIEndToEndRealJJ_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()

	src := createRealTestRepo(t)
	repo := filepath.Join(t.TempDir(), "repo")
	copyTestDir(t, src, repo)

	a, tt, q := newTestApp(t, i18n.LocaleEn)
	var hits atomic.Int32
	srv := newFakeAIServer(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		body, _ := io.ReadAll(r.Body)
		assertTextFreeOfSecrets(t, "real JJ AI request", string(body), aiTestSyntheticKey, repo)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(openAIResponseJSON("fix: update hello line")))
	})
	configureSessionAI(t, a, srv.URL+"/v1", "gpt-test")

	a.OpenDirectory(repo)
	waitUntil(t, tt, q, "real repo loaded", func() bool {
		p := a.activeProject()
		return p != nil && !p.Loading && p.WorkingCopy != nil
	})
	p := a.activeProject()
	a.setActiveView(p, ViewWorkingCopy)
	tt.Frame()

	// Preview -> verify diff included and no secret/repo path leaked -> send.
	a.openWCAIPreview(p)
	waitUntil(t, tt, q, "real JJ AI preview ready", func() bool { return a.aiPreview.Open })
	assertTextFreeOfSecrets(t, "preview user prompt", a.aiPreview.Request.User, aiTestSyntheticKey, repo)
	if !strings.Contains(a.aiPreview.Request.User, "hello.txt") {
		t.Fatal("real JJ AI preview missing hello.txt")
	}
	a.confirmAIPreviewSend()
	waitUntil(t, tt, q, "real JJ AI draft filled", func() bool {
		return !p.WCAIDraft.isBusy() && p.currentWCDescText() == "fix: update hello line"
	})
	if hits.Load() != 1 {
		t.Fatalf("expected 1 HTTP request for real JJ preview send, got %d", hits.Load())
	}

	// Only sensitive file (.env) -> zero extra HTTP requests.
	client := jj.NewClient(repo, jj.NewExecRunner("jj"))
	if err := client.New(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".env"), []byte("TOKEN=synthetic_env_only\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.RefreshProject(p, true)
	waitUntil(t, tt, q, "sensitive-only WC refreshed", func() bool {
		return !p.Loading && len(p.WCFiles) == 1 && p.WCFiles[0].Path == ".env"
	})
	a.startWCAIGenerate(p)
	waitUntil(t, tt, q, "sensitive-only error shown", func() bool {
		return !p.WCAIDraft.isBusy() && p.WCAIDraft.ErrorKind != nil
	})
	if !errors.Is(p.WCAIDraft.ErrorKind, ai.ErrOnlySensitive) {
		t.Fatalf("expected ErrOnlySensitive, got %v", p.WCAIDraft.ErrorKind)
	}
	if hits.Load() != 1 {
		t.Fatalf("sensitive-only real JJ commit sent unexpected request (hits=%d)", hits.Load())
	}
}
