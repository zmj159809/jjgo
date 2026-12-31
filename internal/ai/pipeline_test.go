package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type capturedHTTPRequest struct {
	method         string
	path           string
	contentType    string
	accept         string
	userAgent      string
	hasAuth        bool
	authMatched    bool
	hasXAPIKey     bool
	xAPIKeyMatched bool
	anthropicVer   string
	body           string
}

func TestPipelineEndToEndDualProtocol(t *testing.T) {
	pemBegin := "-----BEGIN " + "PRIVATE KEY-----"
	pemEnd := "-----END " + "PRIVATE KEY-----"
	pkMiddleOld := "MIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQColdKeyLine001"
	pkMiddleNew := "MIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQCnewKeyLine002"

	const (
		unselectedLineSentinel = "UNSELECTED_PARTIAL_LINE_SHOULD_NEVER_LEAVE_LOCAL_9f2a"
		envContentSentinel     = "ENV_SECRET_CONTENT_SHOULD_NEVER_LEAVE_LOCAL_8c4b"
		unsavedDraftSentinel   = "UNSAVED_COMMIT_DRAFT_SHOULD_NEVER_LEAVE_LOCAL_7e1d"
		recentSubject          = "feat(auth): tighten token verification"
		inScopeAuthAdded       = "return verifySession(tok)"
		inScopeKeysAdded       = "func loadKey() {}"
	)

	tests := []struct {
		name         string
		protocol     string
		apiKey       string
		model        string
		wantPath     string
		responseBody string
		wantDesc     string
	}{
		{
			name:         "openai_compat",
			protocol:     ProtocolOpenAICompat,
			apiKey:       "sk-pipeline-openai-test-0001",
			model:        "gpt-4.1-mini",
			wantPath:     "/v1/chat/completions",
			responseBody: `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","refusal":null,"tool_calls":[],"content":"<think>drafting</think>\n` + "```" + `\nfeat(auth): verify session tokens\n` + "```" + `"}}]}`,
			wantDesc:     "feat(auth): verify session tokens",
		},
		{
			name:         "anthropic",
			protocol:     ProtocolAnthropic,
			apiKey:       "sk-ant-pipeline-test-0002",
			model:        "claude-sonnet-4-20250514",
			wantPath:     "/v1/messages",
			responseBody: `{"stop_reason":"end_turn","content":[{"type":"text","text":"feat(auth): verify session tokens"}]}`,
			wantDesc:     "feat(auth): verify session tokens",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var (
				mu       sync.Mutex
				requests []capturedHTTPRequest
			)

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				authHdr := r.Header.Get("Authorization")
				xKeyHdr := r.Header.Get("x-api-key")
				rec := capturedHTTPRequest{
					method:         r.Method,
					path:           r.URL.Path,
					contentType:    r.Header.Get("Content-Type"),
					accept:         r.Header.Get("Accept"),
					userAgent:      r.Header.Get("User-Agent"),
					hasAuth:        authHdr != "",
					authMatched:    authHdr == "Bearer "+tc.apiKey,
					hasXAPIKey:     xKeyHdr != "",
					xAPIKeyMatched: xKeyHdr == tc.apiKey,
					anthropicVer:   r.Header.Get("anthropic-version"),
					body:           string(b),
				}
				mu.Lock()
				requests = append(requests, rec)
				mu.Unlock()

				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, tc.responseBody)
			}))
			defer srv.Close()

			files := []FileInput{
				{Path: ".env", Status: FileStatusModified, Added: 5, StatKnown: true},
				{Path: "go.sum", Status: FileStatusModified, Added: 12, Deleted: 4, StatKnown: true},
				{Path: "internal/service/auth.go", Status: FileStatusModified, Added: 2, Deleted: 1, StatKnown: true, Partial: true},
				{Path: "internal/service/keys.go", Status: FileStatusModified, Added: 2, Deleted: 2, StatKnown: true},
			}

			// Step 1: PlanFiles ordering and filtering contract.
			plans := PlanFiles(files)
			if len(plans) != len(files) {
				t.Fatalf("PlanFiles len = %d, want %d", len(plans), len(files))
			}
			if !plans[0].ShouldReadPatch || !plans[1].ShouldReadPatch {
				t.Fatalf("expected source files first as patch candidates, got %+v", plans[:2])
			}
			if plans[2].File.Path != "go.sum" || plans[2].SkipReason != SkipReasonLockfile || plans[2].ShouldReadPatch {
				t.Fatalf("expected lockfile skipped before sensitive, got %+v", plans[2])
			}
			if plans[3].File.Path != ".env" || plans[3].SkipReason != SkipReasonSensitive || plans[3].ShouldReadPatch || !plans[3].AnonymousOnly {
				t.Fatalf("expected sensitive file last and anonymous-only, got %+v", plans[3])
			}

			// Step 2: Prepare sanitized & budgeted prompt with partial selection and local key verification.
			patchCalls := make(map[string]int)
			sourceCalls := make(map[string]int)

			authOld := strings.Join([]string{
				"package service",
				"func handle(tok string) bool {",
				"\treturn oldCheck(tok)",
				"\t// " + unselectedLineSentinel,
				"}",
			}, "\n") + "\n"
			authNew := strings.Join([]string{
				"package service",
				"func handle(tok string) bool {",
				"\t" + inScopeAuthAdded,
				"\t// " + unselectedLineSentinel,
				"}",
			}, "\n") + "\n"

			keysOld := strings.Join([]string{
				"package service",
				pemBegin,
				pkMiddleOld,
				pemEnd,
				"func oldKey() {}",
			}, "\n") + "\n"
			keysNew := strings.Join([]string{
				"package service",
				pemBegin,
				pkMiddleNew,
				pemEnd,
				inScopeKeysAdded,
			}, "\n") + "\n"

			req, err := Prepare(context.Background(), PrepareInput{
				Scope:               ScopeSubset,
				Files:               files,
				ExistingDescription: unsavedDraftSentinel,
				RecentSubjects:      []string{recentSubject},
				Language:            "zh-Hans",
				RedactSecrets:       true,
				CurrentAPIKey:       tc.apiKey,
				MaxDiffBytes:        DefaultMaxDiffBytes,
				PatchReader: func(ctx context.Context, file FileInput, maxBytes int64) (PatchData, error) {
					patchCalls[file.Path]++
					switch file.Path {
					case "internal/service/auth.go":
						return PatchData{
							Path:    file.Path,
							Partial: true,
							Patch: strings.Join([]string{
								"@@ -3,1 +3,1 @@",
								"-\treturn oldCheck(tok)",
								"+\t" + inScopeAuthAdded,
							}, "\n") + "\n",
						}, nil
					case "internal/service/keys.go":
						return PatchData{
							Path: file.Path,
							Patch: strings.Join([]string{
								"@@ -3,1 +3,1 @@",
								"-" + pkMiddleOld,
								"+" + pkMiddleNew,
								"@@ -5,1 +5,1 @@",
								"-func oldKey() {}",
								"+" + inScopeKeysAdded,
							}, "\n") + "\n",
						}, nil
					case ".env":
						return PatchData{Path: file.Path, Patch: "@@ -1,0 +1,1 @@\n+" + envContentSentinel + "\n"}, nil
					default:
						t.Errorf("unexpected PatchReader call for %q", file.Path)
						return PatchData{}, errors.New("unexpected file")
					}
				},
				SourceReader: func(ctx context.Context, file FileInput, side FileSide) (SourceSideData, error) {
					sourceCalls[file.Path]++
					switch file.Path {
					case "internal/service/auth.go":
						if side == FileSideOld {
							return SourceSideData{Path: file.Path, Data: []byte(authOld), SizeBytes: len(authOld)}, nil
						}
						return SourceSideData{Path: file.Path, Data: []byte(authNew), SizeBytes: len(authNew)}, nil
					case "internal/service/keys.go":
						if side == FileSideOld {
							return SourceSideData{Path: file.Path, Data: []byte(keysOld), SizeBytes: len(keysOld)}, nil
						}
						return SourceSideData{Path: file.Path, Data: []byte(keysNew), SizeBytes: len(keysNew)}, nil
					default:
						t.Errorf("unexpected SourceReader call for %q", file.Path)
						return SourceSideData{}, errors.New("unexpected source lookup")
					}
				},
			})
			if err != nil {
				t.Fatalf("Prepare error: %v", err)
			}

			if patchCalls[".env"] != 0 || sourceCalls[".env"] != 0 {
				t.Fatalf("sensitive file must never be read (patch=%d, source=%d)", patchCalls[".env"], sourceCalls[".env"])
			}
			if patchCalls["go.sum"] != 0 || sourceCalls["go.sum"] != 0 {
				t.Fatalf("lockfile must never be read (patch=%d, source=%d)", patchCalls["go.sum"], sourceCalls["go.sum"])
			}
			if req.Stats.TotalFiles != 4 {
				t.Fatalf("TotalFiles = %d, want 4", req.Stats.TotalFiles)
			}
			if req.Stats.SkippedSensitiveFiles != 1 || req.Stats.SkippedLockFiles != 1 {
				t.Fatalf("unexpected skip stats: sensitive=%d lock=%d", req.Stats.SkippedSensitiveFiles, req.Stats.SkippedLockFiles)
			}
			if req.Stats.IncludedSummaryFiles != 3 || req.Stats.IncludedPatchFiles != 2 {
				t.Fatalf("unexpected include stats: summary=%d patch=%d", req.Stats.IncludedSummaryFiles, req.Stats.IncludedPatchFiles)
			}
			if req.Stats.PrivateKeyLinesRemoved < 2 {
				t.Fatalf("PrivateKeyLinesRemoved = %d, want >= 2", req.Stats.PrivateKeyLinesRemoved)
			}
			if req.Stats.IncludedExistingDescription || req.Stats.ExistingDescriptionOmittedReason != "subset_scope" {
				t.Fatalf("expected existing draft omitted for subset_scope, got included=%v reason=%q", req.Stats.IncludedExistingDescription, req.Stats.ExistingDescriptionOmittedReason)
			}

			// Step 3: Bind frozen client target and run GenerateDescription.
			client, err := NewClient(ClientConfig{
				Protocol: tc.protocol,
				BaseURL:  srv.URL + "/v1",
				Model:    tc.model,
				APIKey:   tc.apiKey,
			})
			if err != nil {
				t.Fatalf("NewClient error: %v", err)
			}
			req.Protocol = client.Protocol()
			req.Endpoint = client.Endpoint()
			req.Model = client.Model()

			resp, err := client.GenerateDescription(context.Background(), req)
			if err != nil {
				t.Fatalf("GenerateDescription error: %v", err)
			}
			if resp.Description != tc.wantDesc {
				t.Fatalf("Description = %q, want %q", resp.Description, tc.wantDesc)
			}
			if resp.Model != tc.model {
				t.Fatalf("Model = %q, want %q", resp.Model, tc.model)
			}
			if resp.Stats.PrivateKeyLinesRemoved != req.Stats.PrivateKeyLinesRemoved || resp.Stats.SkippedSensitiveFiles != 1 {
				t.Fatalf("response stats mismatch: got %+v", resp.Stats)
			}

			// Step 4: Run TestConnection probe and verify no repository data is sent.
			probeRes, err := client.TestConnection(context.Background())
			if err != nil {
				t.Fatalf("TestConnection error: %v", err)
			}
			if probeRes.Endpoint != client.Endpoint() || probeRes.Model != tc.model {
				t.Fatalf("unexpected probe result metadata: endpoint=%q model=%q", probeRes.Endpoint, probeRes.Model)
			}

			mu.Lock()
			got := append([]capturedHTTPRequest(nil), requests...)
			mu.Unlock()
			if len(got) != 2 {
				t.Fatalf("captured %d HTTP requests, want 2", len(got))
			}

			assertProtocolHeaders := func(label string, r capturedHTTPRequest) {
				t.Helper()
				if r.method != http.MethodPost {
					t.Errorf("%s: method = %q, want POST", label, r.method)
				}
				if r.path != tc.wantPath {
					t.Errorf("%s: path = %q, want %q", label, r.path, tc.wantPath)
				}
				if r.contentType != "application/json" || r.accept != "application/json" {
					t.Errorf("%s: unexpected content/accept headers", label)
				}
				switch tc.protocol {
				case ProtocolOpenAICompat:
					if !r.hasAuth || !r.authMatched {
						t.Errorf("%s: Authorization bearer header missing or mismatched", label)
					}
					if r.hasXAPIKey {
						t.Errorf("%s: unexpected x-api-key header on openai_compat request", label)
					}
				case ProtocolAnthropic:
					if !r.hasXAPIKey || !r.xAPIKeyMatched {
						t.Errorf("%s: x-api-key header missing or mismatched", label)
					}
					if r.hasAuth {
						t.Errorf("%s: unexpected Authorization header on anthropic request", label)
					}
					if r.anthropicVer != AnthropicVersion {
						t.Errorf("%s: anthropic-version = %q, want %q", label, r.anthropicVer, AnthropicVersion)
					}
				}
			}

			genReq := got[0]
			assertProtocolHeaders("generate", genReq)
			assertRequestJSONShape(t, tc.protocol, tc.model, genReq.body, true)

			// Positive contract assertions (never print full request body).
			mustContain := []struct {
				label string
				value string
			}{
				{"auth file path", "internal/service/auth.go"},
				{"keys file path", "internal/service/keys.go"},
				{"lockfile summary path", "go.sum"},
				{"recent subject", recentSubject},
				{"in-scope auth change", inScopeAuthAdded},
				{"in-scope keys change", inScopeKeysAdded},
			}
			for _, item := range mustContain {
				if !strings.Contains(genReq.body, item.value) {
					t.Errorf("generate request missing expected %s", item.label)
				}
			}

			// Negative privacy assertions (never print auth header or full request body).
			mustNotContain := []struct {
				label string
				value string
			}{
				{"API key", tc.apiKey},
				{"unselected partial line", unselectedLineSentinel},
				{"sensitive path .env", ".env"},
				{"sensitive env content", envContentSentinel},
				{"private key begin marker", pemBegin},
				{"private key end marker", pemEnd},
				{"private key old middle line", pkMiddleOld},
				{"private key new middle line", pkMiddleNew},
				{"unsaved commit draft", unsavedDraftSentinel},
			}
			for _, item := range mustNotContain {
				if strings.Contains(genReq.body, item.value) {
					t.Errorf("generate request leaked forbidden %s", item.label)
				}
			}

			probeReq := got[1]
			assertProtocolHeaders("probe", probeReq)
			assertRequestJSONShape(t, tc.protocol, tc.model, probeReq.body, false)

			if !strings.Contains(probeReq.body, TestProbePrompt) {
				t.Errorf("probe request missing TestProbePrompt")
			}
			probeForbidden := []struct {
				label string
				value string
			}{
				{"API key", tc.apiKey},
				{"auth file path", "internal/service/auth.go"},
				{"keys file path", "internal/service/keys.go"},
				{"lockfile path", "go.sum"},
				{"recent subject", recentSubject},
				{"in-scope auth change", inScopeAuthAdded},
				{"unselected partial line", unselectedLineSentinel},
				{"sensitive path .env", ".env"},
				{"private key old middle line", pkMiddleOld},
				{"private key new middle line", pkMiddleNew},
				{"unsaved commit draft", unsavedDraftSentinel},
			}
			for _, item := range probeForbidden {
				if strings.Contains(probeReq.body, item.value) {
					t.Errorf("probe request leaked forbidden %s", item.label)
				}
			}
		})
	}
}

func TestPipelineRejectsTaintedRequestBeforeNetwork(t *testing.T) {
	const apiKey = "sk-pipeline-guard-test-0003"
	pemBegin := "-----BEGIN " + "PRIVATE KEY-----"
	hits := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	client, err := NewClient(ClientConfig{
		Protocol: ProtocolOpenAICompat,
		BaseURL:  srv.URL + "/v1",
		Model:    "gpt-4.1-mini",
		APIKey:   apiKey,
	})
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}

	cases := []struct {
		name string
		user string
	}{
		{name: "contains_api_key", user: "diff referencing " + apiKey},
		{name: "contains_private_key_marker", user: "diff containing " + pemBegin},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := client.GenerateDescription(context.Background(), GenerateRequest{
				Protocol:     client.Protocol(),
				Endpoint:     client.Endpoint(),
				Model:        client.Model(),
				System:       "system",
				User:         tc.user,
				MaxDiffBytes: DefaultMaxDiffBytes,
			})
			if !errors.Is(err, ErrPrivacyBlocked) {
				t.Fatalf("err = %v, want ErrPrivacyBlocked", err)
			}
			if strings.Contains(err.Error(), apiKey) {
				t.Fatalf("error leaked API key")
			}
		})
	}
	if hits != 0 {
		t.Fatalf("expected 0 HTTP requests for tainted payloads, got %d", hits)
	}
}

func assertRequestJSONShape(t *testing.T, protocol, wantModel, rawBody string, expectSystem bool) {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal([]byte(rawBody), &payload); err != nil {
		t.Fatalf("request body is not valid JSON: %v", err)
	}
	if gotModel, _ := payload["model"].(string); gotModel != wantModel {
		t.Errorf("model = %q, want %q", gotModel, wantModel)
	}
	msgs, ok := payload["messages"].([]any)
	if !ok || len(msgs) == 0 {
		t.Errorf("messages missing or empty")
		return
	}
	switch protocol {
	case ProtocolOpenAICompat:
		wantLen := 1
		if expectSystem {
			wantLen = 2
		}
		if len(msgs) != wantLen {
			t.Errorf("openai_compat messages len = %d, want %d", len(msgs), wantLen)
		}
	case ProtocolAnthropic:
		if maxTok, _ := payload["max_tokens"].(float64); int(maxTok) != AnthropicMaxTokens {
			t.Errorf("anthropic max_tokens = %v, want %d", payload["max_tokens"], AnthropicMaxTokens)
		}
		sysVal, _ := payload["system"].(string)
		if expectSystem && sysVal == "" {
			t.Errorf("anthropic system field missing on generate request")
		}
		if !expectSystem && sysVal != "" {
			t.Errorf("anthropic system field must be omitted on probe request")
		}
		if len(msgs) != 1 {
			t.Errorf("anthropic messages len = %d, want 1", len(msgs))
		}
	}
}
