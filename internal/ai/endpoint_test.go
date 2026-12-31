package ai

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

func TestPresets(t *testing.T) {
	presets := Presets()
	if len(presets) != 6 {
		t.Fatalf("Presets() len = %d, want 6", len(presets))
	}
	want := []Preset{
		{ID: "openai", Label: "OpenAI", Protocol: ProtocolOpenAICompat, BaseURL: "https://api.openai.com/v1", ExampleModel: "gpt-4.1-mini"},
		{ID: "deepseek", Label: "DeepSeek", Protocol: ProtocolOpenAICompat, BaseURL: "https://api.deepseek.com/v1", ExampleModel: "deepseek-chat"},
		{ID: "openrouter", Label: "OpenRouter", Protocol: ProtocolOpenAICompat, BaseURL: "https://openrouter.ai/api/v1", ExampleModel: "openai/gpt-4.1-mini"},
		{ID: "anthropic", Label: "Anthropic", Protocol: ProtocolAnthropic, BaseURL: "https://api.anthropic.com/v1", ExampleModel: "claude-sonnet-4-5"},
		{ID: "ollama", Label: "Ollama", Protocol: ProtocolOpenAICompat, BaseURL: "http://localhost:11434/v1", ExampleModel: "qwen2.5-coder:7b"},
		{ID: "custom", Label: "Custom", IsCustom: true},
	}
	for i, w := range want {
		if presets[i] != w {
			t.Errorf("Presets()[%d] = %+v, want %+v", i, presets[i], w)
		}
		if !w.IsCustom {
			if _, err := CanonicalizeEndpoint(w.Protocol, w.BaseURL); err != nil {
				t.Errorf("preset %q endpoint rejected: %v", w.ID, err)
			}
		}
	}

	// Returned slice must be an isolated copy.
	presets[0].BaseURL = "https://mutated.example"
	if got := Presets()[0].BaseURL; got != "https://api.openai.com/v1" {
		t.Fatalf("Presets() did not return a copy, got %q", got)
	}
	if p, ok := FindPreset("anthropic"); !ok || p.Protocol != ProtocolAnthropic {
		t.Fatalf("FindPreset(anthropic) = (%+v, %v)", p, ok)
	}
	if _, ok := FindPreset("unknown"); ok {
		t.Fatal("FindPreset(unknown) unexpectedly succeeded")
	}
}

func TestCanonicalizeEndpointValid(t *testing.T) {
	tests := []struct {
		name     string
		protocol string
		raw      string
		want     string
		loopback bool
	}{
		{
			name:     "private IPv4 gateway",
			protocol: ProtocolOpenAICompat,
			raw:      "http://192.168.3.127:3425/v1",
			want:     "http://192.168.3.127:3425/v1/chat/completions",
		},
		{
			name:     "private IPv6 gateway",
			protocol: ProtocolAnthropic,
			raw:      "http://[fd00::1]:8080/v1",
			want:     "http://[fd00::1]:8080/v1/messages",
		},
		{
			name:     "openai default base",
			protocol: ProtocolOpenAICompat,
			raw:      "https://api.openai.com/v1",
			want:     "https://api.openai.com/v1/chat/completions",
		},
		{
			name:     "uppercase scheme and host, default https port, trailing slashes",
			protocol: ProtocolOpenAICompat,
			raw:      "HTTPS://API.OpenAI.COM:443/v1///",
			want:     "https://api.openai.com/v1/chat/completions",
		},
		{
			name:     "preserve gateway path prefix case",
			protocol: ProtocolOpenAICompat,
			raw:      "https://Gateway.Example.com:8443/TeamA/OpenAI/V1/",
			want:     "https://gateway.example.com:8443/TeamA/OpenAI/V1/chat/completions",
		},
		{
			name:     "existing openai suffix not duplicated",
			protocol: ProtocolOpenAICompat,
			raw:      "https://api.openai.com/v1/chat/completions/",
			want:     "https://api.openai.com/v1/chat/completions",
		},
		{
			name:     "anthropic default base",
			protocol: ProtocolAnthropic,
			raw:      "https://api.anthropic.com/v1",
			want:     "https://api.anthropic.com/v1/messages",
		},
		{
			name:     "anthropic existing suffix not duplicated",
			protocol: ProtocolAnthropic,
			raw:      "https://proxy.example.com/Anthropic/v1/messages///",
			want:     "https://proxy.example.com/Anthropic/v1/messages",
		},
		{
			name:     "empty path gets suffix",
			protocol: ProtocolOpenAICompat,
			raw:      "https://example.com",
			want:     "https://example.com/chat/completions",
		},
		{
			name:     "http localhost loopback with port",
			protocol: ProtocolOpenAICompat,
			raw:      "http://LOCALHOST:11434/v1/",
			want:     "http://localhost:11434/v1/chat/completions",
			loopback: true,
		},
		{
			name:     "http localhost default port stripped",
			protocol: ProtocolOpenAICompat,
			raw:      "http://localhost:80/v1",
			want:     "http://localhost/v1/chat/completions",
			loopback: true,
		},
		{
			name:     "http 127.0.0.1 loopback",
			protocol: ProtocolOpenAICompat,
			raw:      "http://127.0.0.1:8080/v1",
			want:     "http://127.0.0.1:8080/v1/chat/completions",
			loopback: true,
		},
		{
			name:     "http ipv6 ::1 loopback",
			protocol: ProtocolAnthropic,
			raw:      "http://[::1]:11434/v1",
			want:     "http://[::1]:11434/v1/messages",
			loopback: true,
		},
		{
			name:     "https localhost is loopback",
			protocol: ProtocolOpenAICompat,
			raw:      "https://localhost:8443/v1",
			want:     "https://localhost:8443/v1/chat/completions",
			loopback: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := CanonicalizeEndpoint(tc.protocol, tc.raw)
			if err != nil {
				t.Fatalf("CanonicalizeEndpoint(%q, %q) unexpected error: %v", tc.protocol, tc.raw, err)
			}
			if got != tc.want {
				t.Fatalf("CanonicalizeEndpoint(%q, %q) = %q, want %q", tc.protocol, tc.raw, got, tc.want)
			}
			if lb := IsLoopback(tc.raw); lb != tc.loopback {
				t.Fatalf("IsLoopback(%q) = %v, want %v", tc.raw, lb, tc.loopback)
			}
			if lb := IsLoopback(got); lb != tc.loopback {
				t.Fatalf("IsLoopback(%q) = %v, want %v", got, lb, tc.loopback)
			}
			if allow := ProtocolAllowsKeyless(tc.protocol, tc.raw); allow != tc.loopback {
				t.Fatalf("ProtocolAllowsKeyless(%q, %q) = %v, want %v", tc.protocol, tc.raw, allow, tc.loopback)
			}
		})
	}
}

func TestCanonicalizeEndpointReject(t *testing.T) {
	tests := []struct {
		name     string
		protocol string
		raw      string
	}{
		{name: "empty url", protocol: ProtocolOpenAICompat, raw: ""},
		{name: "unknown protocol", protocol: "unknown", raw: "https://api.openai.com/v1"},
		{name: "remote http", protocol: ProtocolOpenAICompat, raw: "http://api.openai.com/v1"},
		{name: "public IPv4", protocol: ProtocolOpenAICompat, raw: "http://172.32.0.1/v1"},
		{name: "metadata address", protocol: ProtocolOpenAICompat, raw: "http://169.254.169.254/v1"},
		{name: "private prefix hostname", protocol: ProtocolOpenAICompat, raw: "http://192.168.3.127.example.org/v1"},
		{name: "IPv6 zone", protocol: ProtocolOpenAICompat, raw: "http://[fd00::1%25eth0]/v1"},
		{name: "mapped IPv4", protocol: ProtocolOpenAICompat, raw: "http://[::ffff:192.168.1.2]/v1"},
		{name: "http 127.0.0.2 rejected", protocol: ProtocolOpenAICompat, raw: "http://127.0.0.2:8080/v1"},
		{name: "http 0.0.0.0 rejected", protocol: ProtocolOpenAICompat, raw: "http://0.0.0.0:11434/v1"},
		{name: "http expanded ipv6 rejected", protocol: ProtocolOpenAICompat, raw: "http://[0:0:0:0:0:0:0:1]:11434/v1"},
		{name: "http localhost suffix rejected", protocol: ProtocolOpenAICompat, raw: "http://localhost.localdomain/v1"},
		{name: "http localhost trailing dot rejected", protocol: ProtocolOpenAICompat, raw: "http://localhost./v1"},
		{name: "userinfo rejected", protocol: ProtocolOpenAICompat, raw: "https://user:pass@api.openai.com/v1"},
		{name: "empty userinfo rejected", protocol: ProtocolOpenAICompat, raw: "https://@api.openai.com/v1"},
		{name: "query rejected", protocol: ProtocolOpenAICompat, raw: "https://api.openai.com/v1?api-version=2024"},
		{name: "empty query rejected", protocol: ProtocolOpenAICompat, raw: "https://api.openai.com/v1?"},
		{name: "fragment rejected", protocol: ProtocolOpenAICompat, raw: "https://api.openai.com/v1#frag"},
		{name: "empty fragment rejected", protocol: ProtocolOpenAICompat, raw: "https://api.openai.com/v1#"},
		{name: "leading whitespace rejected", protocol: ProtocolOpenAICompat, raw: " https://api.openai.com/v1"},
		{name: "trailing whitespace rejected", protocol: ProtocolOpenAICompat, raw: "https://api.openai.com/v1 "},
		{name: "inner space rejected", protocol: ProtocolOpenAICompat, raw: "https://api.openai.com/my path/v1"},
		{name: "control char rejected", protocol: ProtocolOpenAICompat, raw: "https://api.openai.com/v1\n"},
		{name: "missing host", protocol: ProtocolOpenAICompat, raw: "https:///v1"},
		{name: "opaque url", protocol: ProtocolOpenAICompat, raw: "https:api.openai.com/v1"},
		{name: "unsupported scheme", protocol: ProtocolOpenAICompat, raw: "ftp://api.openai.com/v1"},
		{name: "empty port", protocol: ProtocolOpenAICompat, raw: "https://api.openai.com:/v1"},
		{name: "port out of range", protocol: ProtocolOpenAICompat, raw: "https://api.openai.com:70000/v1"},
		{name: "unbracketed ipv6", protocol: ProtocolOpenAICompat, raw: "http://::1/v1"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := CanonicalizeEndpoint(tc.protocol, tc.raw); err == nil {
				t.Fatalf("CanonicalizeEndpoint(%q, %q) = %q, want error", tc.protocol, tc.raw, got)
			} else if !errors.Is(err, ErrInvalidConfig) {
				t.Fatalf("error %v does not wrap ErrInvalidConfig", err)
			}
			if tc.name != "unknown protocol" && IsLoopback(tc.raw) {
				t.Fatalf("IsLoopback(%q) = true, want false", tc.raw)
			}
		})
	}
}

func TestCredentialTargetMatching(t *testing.T) {
	target, err := CredentialTarget(ProtocolOpenAICompat, "HTTPS://API.OpenAI.COM:443/v1/")
	if err != nil {
		t.Fatalf("CredentialTarget error: %v", err)
	}
	wantTarget := "openai_compat\nhttps://api.openai.com/v1/chat/completions"
	if target != wantTarget {
		t.Fatalf("CredentialTarget = %q, want %q", target, wantTarget)
	}

	sum := sha256.Sum256([]byte(wantTarget))
	wantDigest := hex.EncodeToString(sum[:])
	digest, err := CredentialTargetDigest(ProtocolOpenAICompat, "https://api.openai.com/v1/chat/completions/")
	if err != nil {
		t.Fatalf("CredentialTargetDigest error: %v", err)
	}
	if digest != wantDigest {
		t.Fatalf("CredentialTargetDigest = %q, want %q", digest, wantDigest)
	}

	if !MatchesCredentialTarget(target, ProtocolOpenAICompat, "https://api.openai.com/v1") {
		t.Fatal("expected canonical target match")
	}
	if MatchesCredentialTarget("", ProtocolOpenAICompat, "https://api.openai.com/v1") {
		t.Fatal("empty recorded target must not match")
	}
	if MatchesCredentialTarget(target, ProtocolAnthropic, "https://api.openai.com/v1") {
		t.Fatal("different protocol must not match")
	}
	if MatchesCredentialTarget(target, ProtocolOpenAICompat, "https://api.openai.com/v2") {
		t.Fatal("different path must not match")
	}
	if !MatchesCredentialTargetDigest(digest, ProtocolOpenAICompat, "https://api.openai.com/v1") {
		t.Fatal("expected canonical digest match")
	}
	if MatchesCredentialTargetDigest(digest, ProtocolOpenAICompat, "https://proxy.example.com/v1") {
		t.Fatal("different host must not match digest")
	}
}

func TestValidateAPIKeyAndMarkersAndErrors(t *testing.T) {
	if err := ValidateAPIKey("sk-valid-key_123"); err != nil {
		t.Fatalf("unexpected error for valid key: %v", err)
	}
	if err := ValidateAPIKey(""); !errors.Is(err, ErrMissingAPIKey) {
		t.Fatalf("empty key err = %v, want ErrMissingAPIKey", err)
	}
	secret := "sk-secret-with space"
	if err := ValidateAPIKey(secret); !errors.Is(err, ErrInvalidAPIKey) {
		t.Fatalf("whitespace key err = %v, want ErrInvalidAPIKey", err)
	} else if strings.Contains(err.Error(), secret) {
		t.Fatalf("error leaked API key: %v", err)
	}
	if err := ValidateAPIKey("sk-bad\x00key"); !errors.Is(err, ErrInvalidAPIKey) {
		t.Fatalf("control key err = %v, want ErrInvalidAPIKey", err)
	}

	if !IsPrivateKeyBegin("+-----BEGIN OPENSSH PRIVATE KEY-----") {
		t.Fatal("expected diff-prefixed private key begin marker to match")
	}
	if !IsPrivateKeyBegin("-----BEGIN PRIVATE KEY-----") {
		t.Fatal("expected PKCS#8 private key begin marker to match")
	}
	if !IsPrivateKeyEnd("-  -----END PRIVATE KEY-----") {
		t.Fatal("expected diff-prefixed private key end marker to match")
	}
	if !IsPrivateKeyEnd("-----END RSA PRIVATE KEY-----") {
		t.Fatal("expected RSA private key end marker to match")
	}
	if IsPrivateKeyHeader("-----BEGIN CERTIFICATE-----") {
		t.Fatal("public certificate header must not match private key marker")
	}
	if !ContainsPrivateKeyMarker("line1\nPuTTY-User-Key-File-3: ssh-rsa\n") {
		t.Fatal("expected PuTTY header marker to match")
	}
	if !ContainsAPIKey(`prefix "sk-test\u0026key" suffix`, "sk-test&key") {
		t.Fatal("expected JSON-escaped API key detection")
	}

	wrapped := WrapError(ErrNetwork, "generate", "dial failed", errors.New("raw-secret-token-body"))
	if strings.Contains(wrapped.Error(), "raw-secret-token-body") {
		t.Fatalf("Error() leaked wrapped cause: %v", wrapped.Error())
	}
	if !errors.Is(wrapped, ErrNetwork) {
		t.Fatal("expected errors.Is(wrapped, ErrNetwork)")
	}
	if got := KindOf(NewHTTPError(429, "generate", "throttled")); got != ErrRateLimited {
		t.Fatalf("KindOf(429) = %v, want ErrRateLimited", got)
	}
	if got := StatusCodeOf(NewHTTPError(302, "probe", "redirect")); got != 302 {
		t.Fatalf("StatusCodeOf(302) = %d, want 302", got)
	}
}

func TestBudgetHelpers(t *testing.T) {
	if got := MaxPromptBytes(DefaultMaxDiffBytes); got != 64*1024 {
		t.Fatalf("MaxPromptBytes(32KiB) = %d, want %d", got, 64*1024)
	}
	if got := PerFileCapBytes(16 * 1024); got != (16*1024)/3 {
		t.Fatalf("PerFileCapBytes(16KiB) = %d, want %d", got, (16*1024)/3)
	}
	if got := PerFileCapBytes(64 * 1024); got != 8*1024 {
		t.Fatalf("PerFileCapBytes(64KiB) = %d, want %d", got, 8*1024)
	}
}
