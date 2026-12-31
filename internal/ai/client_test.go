package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestOpenAIGenerateSuccessAndRequestShape(t *testing.T) {
	const apiKey = "sk-openai-test-key"
	var gotPath, gotAuth, gotXAPIKey, gotBody string
	var hits atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotXAPIKey = r.Header.Get("x-api-key")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","refusal":null,"tool_calls":[],"content":"feat: add client"}}]}`)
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

	resp, err := client.GenerateDescription(context.Background(), GenerateRequest{
		Protocol:     ProtocolOpenAICompat,
		Endpoint:     srv.URL + "/v1/chat/completions",
		Model:        "gpt-4.1-mini",
		System:       "system rule",
		User:         "scoped diff",
		MaxDiffBytes: DefaultMaxDiffBytes,
		Stats:        PrepStats{TotalFiles: 2},
	})
	if err != nil {
		t.Fatalf("GenerateDescription error: %v", err)
	}
	if resp.Description != "feat: add client" {
		t.Fatalf("Description = %q, want %q", resp.Description, "feat: add client")
	}
	if resp.Model != "gpt-4.1-mini" || resp.Stats.TotalFiles != 2 {
		t.Fatalf("unexpected response metadata: %+v", resp)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits = %d, want 1", hits.Load())
	}
	if gotPath != "/v1/chat/completions" {
		t.Fatalf("path = %q, want /v1/chat/completions", gotPath)
	}
	if gotAuth != "Bearer "+apiKey {
		t.Fatalf("Authorization header mismatch (present=%t)", gotAuth != "")
	}
	if gotXAPIKey != "" {
		t.Fatalf("unexpected x-api-key header on OpenAI request (present=%t)", gotXAPIKey != "")
	}

	var decoded map[string]any
	if err := json.Unmarshal([]byte(gotBody), &decoded); err != nil {
		t.Fatalf("invalid request JSON: %v", err)
	}
	if _, ok := decoded["temperature"]; ok {
		t.Fatalf("OpenAI request must omit temperature, got %s", gotBody)
	}
	if _, ok := decoded["max_tokens"]; ok {
		t.Fatalf("OpenAI request must omit max_tokens, got %s", gotBody)
	}
	if _, ok := decoded["stream"]; ok {
		t.Fatalf("OpenAI request must omit stream, got %s", gotBody)
	}
	msgs, ok := decoded["messages"].([]any)
	if !ok || len(msgs) != 2 {
		t.Fatalf("expected 2 messages, got %s", gotBody)
	}
}

func TestOpenAIResponseVariants(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		wantText string
		wantErr  error
	}{
		{
			name:     "segmented text array ignores non-text block",
			body:     `{"choices":[{"finish_reason":"stop","message":{"content":[{"type":"text","text":"feat: "},{"type":"image_url","image_url":{"url":"https://example.com/a.png"}},{"type":"text","text":"support segments"}]}}]}`,
			wantText: "feat: support segments",
		},
		{
			name:     "omitted finish_reason accepted for complete non-empty response",
			body:     `{"choices":[{"message":{"role":"assistant","content":"fix: handle omitted reason"}}]}`,
			wantText: "fix: handle omitted reason",
		},
		{
			name:    "omitted finish_reason rejected when content empty",
			body:    `{"choices":[{"message":{"role":"assistant","content":""}}]}`,
			wantErr: ErrIncompleteResponse,
		},
		{
			name:    "explicit null finish_reason rejected",
			body:    `{"choices":[{"finish_reason":null,"message":{"content":"feat: ok"}}]}`,
			wantErr: ErrIncompleteResponse,
		},
		{
			name:    "finish_reason length rejected",
			body:    `{"choices":[{"finish_reason":"length","message":{"content":"feat: truncated"}}]}`,
			wantErr: ErrIncompleteResponse,
		},
		{
			name:    "finish_reason content_filter rejected",
			body:    `{"choices":[{"finish_reason":"content_filter","message":{"content":"feat: filtered"}}]}`,
			wantErr: ErrRefusal,
		},
		{
			name:    "finish_reason tool_calls rejected",
			body:    `{"choices":[{"finish_reason":"tool_calls","message":{"content":"feat: ok"}}]}`,
			wantErr: ErrToolCall,
		},
		{
			name:    "unknown finish_reason rejected",
			body:    `{"choices":[{"finish_reason":"custom_stop","message":{"content":"feat: ok"}}]}`,
			wantErr: ErrIncompleteResponse,
		},
		{
			name:    "message refusal rejected even with content and stop",
			body:    `{"choices":[{"finish_reason":"stop","message":{"content":"feat: ok","refusal":"cannot comply"}}]}`,
			wantErr: ErrRefusal,
		},
		{
			name:    "choice refusal rejected even with content and stop",
			body:    `{"choices":[{"finish_reason":"stop","refusal":"blocked","message":{"content":"feat: ok"}}]}`,
			wantErr: ErrRefusal,
		},
		{
			name:    "content block refusal rejected",
			body:    `{"choices":[{"finish_reason":"stop","message":{"content":[{"type":"text","text":"feat: ok"},{"type":"refusal","refusal":"nope"}]}}]}`,
			wantErr: ErrRefusal,
		},
		{
			name:    "tool_calls rejected even with content and stop",
			body:    `{"choices":[{"finish_reason":"stop","message":{"content":"feat: ok","tool_calls":[{"id":"c1","type":"function"}]}}]}`,
			wantErr: ErrToolCall,
		},
		{
			name:    "function_call rejected even with content and stop",
			body:    `{"choices":[{"finish_reason":"stop","message":{"content":"feat: ok","function_call":{"name":"run"}}}]}`,
			wantErr: ErrToolCall,
		},
		{
			name:    "tool_use block in content rejected",
			body:    `{"choices":[{"finish_reason":"stop","message":{"content":[{"type":"text","text":"feat: ok"},{"type":"tool_use","id":"t1"}]}}]}`,
			wantErr: ErrToolCall,
		},
		{
			name:    "empty choices rejected",
			body:    `{"choices":[]}`,
			wantErr: ErrIncompatibleProtocol,
		},
		{
			name:    "error object inside 200 rejected",
			body:    `{"error":{"message":"boom"},"choices":[{"finish_reason":"stop","message":{"content":"ok"}}]}`,
			wantErr: ErrIncompatibleProtocol,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, tc.body)
			}))
			defer srv.Close()

			client, err := NewClient(ClientConfig{
				Protocol:     ProtocolOpenAICompat,
				BaseURL:      srv.URL + "/v1",
				Model:        "test-model",
				AllowKeyless: true,
			})
			if err != nil {
				t.Fatalf("NewClient error: %v", err)
			}

			resp, err := client.GenerateDescription(context.Background(), GenerateRequest{User: "diff"})
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v (resp=%+v)", err, tc.wantErr, resp)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if resp.Description != tc.wantText {
				t.Fatalf("Description = %q, want %q", resp.Description, tc.wantText)
			}
		})
	}
}

func TestAnthropicGenerateAndResponseVariants(t *testing.T) {
	const apiKey = "sk-ant-test-key"
	var gotPath, gotVersion, gotKey, gotAuth, gotBody string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotVersion = r.Header.Get("anthropic-version")
		gotKey = r.Header.Get("x-api-key")
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"type":"message","role":"assistant","stop_reason":"end_turn","content":[{"type":"thinking","thinking":"hmm"},{"type":"text","text":"feat: "},{"type":"redacted_thinking","data":"..."},{"type":"text","text":"anthropic support"}]}`)
	}))
	defer srv.Close()

	client, err := NewClient(ClientConfig{
		Protocol: ProtocolAnthropic,
		BaseURL:  srv.URL + "/v1/messages",
		Model:    "claude-sonnet-4-5",
		APIKey:   apiKey,
	})
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}

	resp, err := client.GenerateDescription(context.Background(), GenerateRequest{
		System: "system rules",
		User:   "diff content",
	})
	if err != nil {
		t.Fatalf("GenerateDescription error: %v", err)
	}
	if resp.Description != "feat: anthropic support" {
		t.Fatalf("Description = %q, want %q", resp.Description, "feat: anthropic support")
	}
	if gotPath != "/v1/messages" {
		t.Fatalf("path = %q, want /v1/messages (no suffix duplication)", gotPath)
	}
	if gotVersion != AnthropicVersion {
		t.Fatalf("anthropic-version = %q, want %q", gotVersion, AnthropicVersion)
	}
	if gotKey != apiKey {
		t.Fatalf("x-api-key mismatch")
	}
	if gotAuth != "" {
		t.Fatalf("unexpected Authorization header on Anthropic request (present=%t)", gotAuth != "")
	}

	var reqMap map[string]any
	if err := json.Unmarshal([]byte(gotBody), &reqMap); err != nil {
		t.Fatalf("invalid request JSON: %v", err)
	}
	if reqMap["max_tokens"] != float64(AnthropicMaxTokens) {
		t.Fatalf("max_tokens = %v, want %d", reqMap["max_tokens"], AnthropicMaxTokens)
	}
	if reqMap["system"] != "system rules" {
		t.Fatalf("system = %v, want %q", reqMap["system"], "system rules")
	}

	cases := []struct {
		name    string
		body    string
		wantErr error
	}{
		{
			name:    "missing stop_reason rejected",
			body:    `{"type":"message","role":"assistant","content":[{"type":"text","text":"feat: ok"}]}`,
			wantErr: ErrIncompleteResponse,
		},
		{
			name:    "null stop_reason rejected",
			body:    `{"type":"message","stop_reason":null,"content":[{"type":"text","text":"feat: ok"}]}`,
			wantErr: ErrIncompleteResponse,
		},
		{
			name:    "max_tokens stop_reason rejected",
			body:    `{"type":"message","stop_reason":"max_tokens","content":[{"type":"text","text":"feat: cut"}]}`,
			wantErr: ErrIncompleteResponse,
		},
		{
			name:    "stop_sequence rejected",
			body:    `{"type":"message","stop_reason":"stop_sequence","content":[{"type":"text","text":"feat: ok"}]}`,
			wantErr: ErrIncompleteResponse,
		},
		{
			name:    "refusal stop_reason rejected",
			body:    `{"type":"message","stop_reason":"refusal","content":[{"type":"text","text":"feat: ok"}]}`,
			wantErr: ErrRefusal,
		},
		{
			name:    "tool_use stop_reason rejected",
			body:    `{"type":"message","stop_reason":"tool_use","content":[{"type":"text","text":"feat: ok"}]}`,
			wantErr: ErrToolCall,
		},
		{
			name:    "tool_use block alongside text rejected even with end_turn",
			body:    `{"type":"message","stop_reason":"end_turn","content":[{"type":"text","text":"feat: ok"},{"type":"tool_use","id":"t1","name":"exec"}]}`,
			wantErr: ErrToolCall,
		},
		{
			name:    "refusal block alongside text rejected even with end_turn",
			body:    `{"type":"message","stop_reason":"end_turn","content":[{"type":"text","text":"feat: ok"},{"type":"refusal","refusal":"no"}]}`,
			wantErr: ErrRefusal,
		},
		{
			name:    "thinking only yields ErrEmptyResponse",
			body:    `{"type":"message","stop_reason":"end_turn","content":[{"type":"thinking","thinking":"just thoughts"}]}`,
			wantErr: ErrEmptyResponse,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, tc.body)
			}))
			defer s.Close()

			c, err := NewClient(ClientConfig{
				Protocol:     ProtocolAnthropic,
				BaseURL:      s.URL + "/v1",
				Model:        "claude-sonnet-4-5",
				AllowKeyless: true,
			})
			if err != nil {
				t.Fatalf("NewClient error: %v", err)
			}
			_, err = c.GenerateDescription(context.Background(), GenerateRequest{User: "diff"})
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestLoopbackKeylessAndCredentialChecks(t *testing.T) {
	var authHeader, xAPIKeyHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader = r.Header.Get("Authorization")
		xAPIKeyHeader = r.Header.Get("x-api-key")
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/messages") {
			_, _ = io.WriteString(w, `{"type":"message","stop_reason":"end_turn","content":[{"type":"text","text":"OK"}]}`)
			return
		}
		_, _ = io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"content":"OK"}}]}`)
	}))
	defer srv.Close()

	for _, proto := range []string{ProtocolOpenAICompat, ProtocolAnthropic} {
		authHeader = "sentinel"
		xAPIKeyHeader = "sentinel"
		c, err := NewClient(ClientConfig{
			Protocol:     proto,
			BaseURL:      srv.URL + "/v1",
			Model:        "local-model",
			AllowKeyless: true,
		})
		if err != nil {
			t.Fatalf("%s loopback keyless NewClient error: %v", proto, err)
		}
		if _, err := c.TestConnection(context.Background()); err != nil {
			t.Fatalf("%s loopback keyless TestConnection error: %v", proto, err)
		}
		if authHeader != "" || xAPIKeyHeader != "" {
			t.Fatalf("%s keyless request sent auth headers (Authorization present=%t, x-api-key present=%t)", proto, authHeader != "", xAPIKeyHeader != "")
		}
	}

	// Loopback without explicit AllowKeyless rejects missing key locally.
	if _, err := NewClient(ClientConfig{
		Protocol: ProtocolOpenAICompat,
		BaseURL:  srv.URL + "/v1",
		Model:    "local-model",
	}); !errors.Is(err, ErrMissingAPIKey) {
		t.Fatalf("loopback missing key err = %v, want ErrMissingAPIKey", err)
	}

	// Non-loopback without key rejects locally even if AllowKeyless is true.
	if _, err := NewClient(ClientConfig{
		Protocol:     ProtocolOpenAICompat,
		BaseURL:      "https://api.openai.com/v1",
		Model:        "gpt-4.1-mini",
		AllowKeyless: true,
	}); !errors.Is(err, ErrMissingAPIKey) {
		t.Fatalf("non-loopback missing key err = %v, want ErrMissingAPIKey", err)
	}

	// Contradictory keyless + API key rejected.
	if _, err := NewClient(ClientConfig{
		Protocol:     ProtocolOpenAICompat,
		BaseURL:      srv.URL + "/v1",
		Model:        "local-model",
		APIKey:       "sk-local-key",
		AllowKeyless: true,
	}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("keyless with key err = %v, want ErrInvalidConfig", err)
	}
}

func TestTestConnectionProbePayloadOnly(t *testing.T) {
	for _, proto := range []string{ProtocolOpenAICompat, ProtocolAnthropic} {
		t.Run(proto, func(t *testing.T) {
			var gotBody map[string]any
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
					t.Errorf("decode probe body: %v", err)
				}
				w.Header().Set("Content-Type", "application/json")
				if proto == ProtocolAnthropic {
					_, _ = io.WriteString(w, `{"type":"message","stop_reason":"end_turn","content":[{"type":"text","text":"OK"}]}`)
					return
				}
				_, _ = io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"content":"OK"}}]}`)
			}))
			defer srv.Close()

			c, err := NewClient(ClientConfig{
				Protocol: proto,
				BaseURL:  srv.URL + "/v1",
				Model:    "probe-model",
				APIKey:   "sk-probe-key",
			})
			if err != nil {
				t.Fatalf("NewClient error: %v", err)
			}

			res, err := c.TestConnection(context.Background())
			if err != nil {
				t.Fatalf("TestConnection error: %v", err)
			}
			if res.Model != "probe-model" || res.Endpoint != c.Endpoint() {
				t.Fatalf("unexpected probe result: %+v", res)
			}
			if _, hasSystem := gotBody["system"]; hasSystem {
				t.Fatalf("probe must not include system prompt: %+v", gotBody)
			}
			msgs, ok := gotBody["messages"].([]any)
			if !ok || len(msgs) != 1 {
				t.Fatalf("probe must send exactly 1 message, got %+v", gotBody["messages"])
			}
			msg := msgs[0].(map[string]any)
			if msg["role"] != "user" || msg["content"] != TestProbePrompt {
				t.Fatalf("probe message = %+v, want user %q", msg, TestProbePrompt)
			}
		})
	}
}

func TestPreSendValidationZeroHTTPRequests(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	}))
	defer srv.Close()

	const apiKey = "sk-presend-secret-xyz"
	c, err := NewClient(ClientConfig{
		Protocol: ProtocolOpenAICompat,
		BaseURL:  srv.URL + "/v1",
		Model:    "gpt-4.1-mini",
		APIKey:   apiKey,
	})
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}

	cases := []struct {
		name    string
		req     GenerateRequest
		wantErr error
	}{
		{
			name:    "protocol mismatch",
			req:     GenerateRequest{Protocol: ProtocolAnthropic, User: "diff"},
			wantErr: ErrTargetMismatch,
		},
		{
			name:    "endpoint mismatch",
			req:     GenerateRequest{Endpoint: "https://other.example.com/v1", User: "diff"},
			wantErr: ErrTargetMismatch,
		},
		{
			name:    "model mismatch",
			req:     GenerateRequest{Model: "other-model", User: "diff"},
			wantErr: ErrTargetMismatch,
		},
		{
			name:    "prompt contains api key",
			req:     GenerateRequest{User: "diff with " + apiKey},
			wantErr: ErrPrivacyBlocked,
		},
		{
			name:    "prompt contains private key marker",
			req:     GenerateRequest{User: "-----BEGIN OPENSSH PRIVATE KEY-----\nabc"},
			wantErr: ErrPrivacyBlocked,
		},
		{
			name:    "prompt exceeds budget",
			req:     GenerateRequest{MaxDiffBytes: MinMaxDiffBytes, User: strings.Repeat("a", MaxPromptBytes(MinMaxDiffBytes)+1)},
			wantErr: ErrInputTooLarge,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := c.GenerateDescription(context.Background(), tc.req)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}
	if hits.Load() != 0 {
		t.Fatalf("expected 0 HTTP requests on pre-send rejections, got %d", hits.Load())
	}
}

func TestHTTPErrorsRedirectAndNoLeakOrRetry(t *testing.T) {
	const apiKey = "sk-never-leak-me"
	const rawSecretBody = "upstream-raw-error-body-secret-999"

	var redirectTargetHits atomic.Int32
	redirectTarget := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirectTargetHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"content":"should never arrive"}}]}`)
	}))
	defer redirectTarget.Close()

	cases := []struct {
		name        string
		status      int
		contentType string
		body        string
		location    string
		wantErr     error
	}{
		{name: "401 unauthorized", status: 401, body: rawSecretBody + apiKey, wantErr: ErrUnauthorized},
		{name: "403 forbidden", status: 403, body: rawSecretBody + apiKey, wantErr: ErrUnauthorized},
		{name: "404 not found", status: 404, body: rawSecretBody, wantErr: ErrNotFound},
		{name: "429 rate limited", status: 429, body: rawSecretBody, wantErr: ErrRateLimited},
		{name: "500 server error", status: 500, body: rawSecretBody, wantErr: ErrServerError},
		{name: "503 server error", status: 503, body: rawSecretBody, wantErr: ErrServerError},
		{name: "400 other status", status: 400, body: rawSecretBody, wantErr: ErrHTTPStatus},
		{name: "302 redirect rejected", status: 302, location: redirectTarget.URL, body: rawSecretBody, wantErr: ErrRedirect},
		{name: "307 redirect rejected", status: 307, location: redirectTarget.URL, body: rawSecretBody, wantErr: ErrRedirect},
		{name: "html content type rejected", status: 200, contentType: "text/html; charset=utf-8", body: "<html><body>login</body></html>", wantErr: ErrIncompatibleProtocol},
		{name: "html body without content type rejected", status: 200, body: "  <!doctype html><html></html>", wantErr: ErrIncompatibleProtocol},
		{name: "sse stream rejected", status: 200, contentType: "text/event-stream", body: "data: {}\n\n", wantErr: ErrIncompatibleProtocol},
		{name: "invalid json rejected", status: 200, contentType: "application/json", body: "{broken", wantErr: ErrIncompatibleProtocol},
		{name: "trailing garbage rejected", status: 200, contentType: "application/json", body: `{"choices":[{"finish_reason":"stop","message":{"content":"ok"}}]} trailing`, wantErr: ErrIncompatibleProtocol},
		{name: "non-object json rejected", status: 200, contentType: "application/json", body: `["ok"]`, wantErr: ErrIncompatibleProtocol},
		{name: "null json rejected", status: 200, contentType: "application/json", body: `null`, wantErr: ErrIncompatibleProtocol},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var hits atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				if tc.location != "" {
					w.Header().Set("Location", tc.location)
				}
				if tc.contentType != "" {
					w.Header().Set("Content-Type", tc.contentType)
				}
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer srv.Close()

			c, err := NewClient(ClientConfig{
				Protocol: ProtocolOpenAICompat,
				BaseURL:  srv.URL + "/v1",
				Model:    "gpt-4.1-mini",
				APIKey:   apiKey,
			})
			if err != nil {
				t.Fatalf("NewClient error: %v", err)
			}

			_, err = c.TestConnection(context.Background())
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if hits.Load() != 1 {
				t.Fatalf("hits = %d, want 1 (no auto-retry)", hits.Load())
			}
			if strings.Contains(err.Error(), apiKey) || strings.Contains(err.Error(), rawSecretBody) {
				t.Fatalf("error leaked credential or raw body: %v", err)
			}
			if tc.status >= 300 && tc.status < 400 && StatusCodeOf(err) != tc.status {
				t.Fatalf("StatusCodeOf = %d, want %d", StatusCodeOf(err), tc.status)
			}
		})
	}

	if redirectTargetHits.Load() != 0 {
		t.Fatalf("redirect target received %d requests, want 0", redirectTargetHits.Load())
	}
}

func TestResponseBody2MiBBoundary(t *testing.T) {
	prefix := `{"choices":[{"finish_reason":"stop","message":{"content":"feat: ok"}}],"pad":"`
	suffix := `"}`
	overhead := len(prefix) + len(suffix)

	exactPayload := prefix + strings.Repeat("p", MaxResponseBodyBytes-overhead) + suffix
	if len(exactPayload) != MaxResponseBodyBytes {
		t.Fatalf("exactPayload len = %d, want %d", len(exactPayload), MaxResponseBodyBytes)
	}
	overPayload := prefix + strings.Repeat("p", MaxResponseBodyBytes-overhead+1) + suffix
	if len(overPayload) != MaxResponseBodyBytes+1 {
		t.Fatalf("overPayload len = %d, want %d", len(overPayload), MaxResponseBodyBytes+1)
	}

	for _, tc := range []struct {
		name    string
		body    string
		wantErr error
	}{
		{name: "exact 2 MiB accepted", body: exactPayload},
		{name: "2 MiB + 1 byte rejected", body: overPayload, wantErr: ErrResponseTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, tc.body)
			}))
			defer srv.Close()

			c, err := NewClient(ClientConfig{
				Protocol:     ProtocolOpenAICompat,
				BaseURL:      srv.URL + "/v1",
				Model:        "gpt-4.1-mini",
				AllowKeyless: true,
			})
			if err != nil {
				t.Fatalf("NewClient error: %v", err)
			}
			resp, err := c.GenerateDescription(context.Background(), GenerateRequest{User: "diff"})
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if resp.Description != "feat: ok" {
				t.Fatalf("Description = %q, want %q", resp.Description, "feat: ok")
			}
		})
	}
}

func TestCancelTimeoutAndNetworkErrors(t *testing.T) {
	// Pre-canceled context makes zero HTTP requests.
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		<-r.Context().Done()
	}))
	defer srv.Close()

	c, err := NewClient(ClientConfig{
		Protocol:     ProtocolOpenAICompat,
		BaseURL:      srv.URL + "/v1",
		Model:        "gpt-4.1-mini",
		AllowKeyless: true,
	})
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}

	preCanceled, cancelPre := context.WithCancel(context.Background())
	cancelPre()
	if _, err := c.TestConnection(preCanceled); !errors.Is(err, ErrCanceled) {
		t.Fatalf("pre-canceled err = %v, want ErrCanceled", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("pre-canceled request hit server %d times", hits.Load())
	}

	// Mid-flight cancel while server holds connection open.
	midCtx, cancelMid := context.WithCancel(context.Background())
	go func() {
		time.Sleep(40 * time.Millisecond)
		cancelMid()
	}()
	if _, err := c.TestConnection(midCtx); !errors.Is(err, ErrCanceled) {
		t.Fatalf("mid-flight cancel err = %v, want ErrCanceled", err)
	}

	// Mid-flight timeout.
	timeoutCtx, cancelTimeout := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancelTimeout()
	if _, err := c.TestConnection(timeoutCtx); !errors.Is(err, ErrTimeout) {
		t.Fatalf("timeout err = %v, want ErrTimeout", err)
	}

	// Network failure with custom transport must not leak cause text.
	const secretCause = "dial-secret-host-token"
	netClient, err := NewClient(ClientConfig{
		Protocol: ProtocolOpenAICompat,
		BaseURL:  "https://api.openai.com/v1",
		Model:    "gpt-4.1-mini",
		APIKey:   "sk-net-key",
		HTTPClient: &http.Client{
			Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return nil, errors.New(secretCause)
			}),
		},
	})
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	_, err = netClient.TestConnection(context.Background())
	if !errors.Is(err, ErrNetwork) {
		t.Fatalf("network err = %v, want ErrNetwork", err)
	}
	if strings.Contains(err.Error(), secretCause) {
		t.Fatalf("network error leaked cause text: %v", err)
	}
}

func TestDefaultClientUsesNetproxyAndBlocksRedirects(t *testing.T) {
	c, err := NewClient(ClientConfig{
		Protocol: ProtocolOpenAICompat,
		BaseURL:  "https://api.openai.com/v1",
		Model:    "gpt-4.1-mini",
		APIKey:   "sk-test-key",
	})
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	hc := c.buildHTTPClient()
	if hc.Transport == nil {
		t.Fatal("expected non-nil default transport cloned from netproxy")
	}
	if hc.Timeout != 0 {
		t.Fatalf("expected Timeout=0 (context-driven), got %v", hc.Timeout)
	}
	if hc.CheckRedirect == nil {
		t.Fatal("expected non-nil CheckRedirect")
	}
	if err := hc.CheckRedirect(nil, nil); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("CheckRedirect err = %v, want http.ErrUseLastResponse", err)
	}
}
