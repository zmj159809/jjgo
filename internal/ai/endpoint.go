package ai

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Preset describes a selectable provider preset shown in the AI settings UI.
type Preset struct {
	ID           string
	Label        string
	Protocol     string
	BaseURL      string
	ExampleModel string
	IsCustom     bool
}

var defaultPresets = []Preset{
	{
		ID:           "openai",
		Label:        "OpenAI",
		Protocol:     ProtocolOpenAICompat,
		BaseURL:      "https://api.openai.com/v1",
		ExampleModel: "gpt-4.1-mini",
	},
	{
		ID:           "deepseek",
		Label:        "DeepSeek",
		Protocol:     ProtocolOpenAICompat,
		BaseURL:      "https://api.deepseek.com/v1",
		ExampleModel: "deepseek-chat",
	},
	{
		ID:           "openrouter",
		Label:        "OpenRouter",
		Protocol:     ProtocolOpenAICompat,
		BaseURL:      "https://openrouter.ai/api/v1",
		ExampleModel: "openai/gpt-4.1-mini",
	},
	{
		ID:           "anthropic",
		Label:        "Anthropic",
		Protocol:     ProtocolAnthropic,
		BaseURL:      "https://api.anthropic.com/v1",
		ExampleModel: "claude-sonnet-4-5",
	},
	{
		ID:           "ollama",
		Label:        "Ollama",
		Protocol:     ProtocolOpenAICompat,
		BaseURL:      "http://localhost:11434/v1",
		ExampleModel: "qwen2.5-coder:7b",
	},
	{
		ID:       "custom",
		Label:    "Custom",
		IsCustom: true,
	},
}

// Presets returns a copy of the 6 V1 provider presets defined in section 5.4.
func Presets() []Preset {
	out := make([]Preset, len(defaultPresets))
	copy(out, defaultPresets)
	return out
}

// FindPreset returns the preset matching id, if any.
func FindPreset(id string) (Preset, bool) {
	for _, p := range defaultPresets {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
}

// ProtocolEndpointSuffix returns the required request path suffix for protocol.
func ProtocolEndpointSuffix(protocol string) (string, error) {
	switch protocol {
	case ProtocolOpenAICompat:
		return OpenAIChatCompletionsSuffix, nil
	case ProtocolAnthropic:
		return AnthropicMessagesSuffix, nil
	default:
		return "", NewError(ErrInvalidConfig, "endpoint", "unsupported protocol")
	}
}

// CanonicalizeEndpoint validates and normalizes rawURL according to section 4.4:
//   - Rejects empty input, whitespace, control characters, userinfo, query, and fragment.
//   - Allows HTTP for strict loopback hosts and literal private LAN addresses.
//   - Lowercases scheme and host, removes default ports and trailing slashes,
//     and preserves gateway path prefixes and their case.
//   - Appends the protocol suffix (/chat/completions or /messages) without
//     duplicating it if already present.
func CanonicalizeEndpoint(protocol, rawURL string) (string, error) {
	suffix, err := ProtocolEndpointSuffix(protocol)
	if err != nil {
		return "", err
	}
	parsed, err := parseValidatedEndpoint(rawURL)
	if err != nil {
		return "", err
	}
	path := strings.TrimRight(parsed.escapedPath, "/")
	// Official host roots are shorthand for the versioned API. Custom
	// gateways may deliberately serve an unversioned protocol at their root.
	if path == "" && (parsed.hostPort == "api.openai.com" || parsed.hostPort == "api.anthropic.com") {
		path = "/v1"
	}
	if !strings.HasSuffix(path, suffix) {
		path += suffix
	}
	return parsed.scheme + "://" + parsed.hostPort + path, nil
}

// IsLoopback reports whether rawURL is a syntactically valid endpoint URL
// without userinfo, query, fragment, whitespace, or control characters whose
// host is strictly localhost, 127.0.0.1, or [::1].
func IsLoopback(rawURL string) bool {
	parsed, err := parseValidatedEndpoint(rawURL)
	if err != nil {
		return false
	}
	return parsed.loopback
}

// EndpointHost returns the normalized host[:port] portion of rawURL, or "" if
// rawURL is invalid.
func EndpointHost(rawURL string) string {
	parsed, err := parseValidatedEndpoint(rawURL)
	if err != nil {
		return ""
	}
	return parsed.hostPort
}

// ProtocolAllowsKeyless reports whether protocol and rawURL refer to a valid
// loopback endpoint eligible for explicit no-key mode.
func ProtocolAllowsKeyless(protocol, rawURL string) bool {
	canonical, err := CanonicalizeEndpoint(protocol, rawURL)
	if err != nil {
		return false
	}
	return IsLoopback(canonical)
}

// CredentialTarget returns the canonical credential ownership key
// (protocol + "\n" + canonicalURL) corresponding to config.AIConfig.CredentialTarget.
func CredentialTarget(protocol, rawURL string) (string, error) {
	canonical, err := CanonicalizeEndpoint(protocol, rawURL)
	if err != nil {
		return "", err
	}
	return protocol + "\n" + canonical, nil
}

// CredentialTargetDigest computes the lowercase SHA-256 hex digest of
// protocol + "\n" + canonicalURL, matching secret.AITargetDigest.
func CredentialTargetDigest(protocol, rawURL string) (string, error) {
	target, err := CredentialTarget(protocol, rawURL)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(target))
	return hex.EncodeToString(sum[:]), nil
}

// MatchesCredentialTarget reports whether recordedTarget matches the canonical
// ownership target (protocol + "\n" + canonicalURL). Empty or invalid inputs
// always return false.
func MatchesCredentialTarget(recordedTarget, protocol, rawURL string) bool {
	if recordedTarget == "" {
		return false
	}
	expected, err := CredentialTarget(protocol, rawURL)
	if err != nil {
		return false
	}
	return recordedTarget == expected
}

// MatchesCredentialTargetDigest reports whether recordedDigest matches the
// SHA-256 hex digest of protocol + "\n" + canonicalURL. Empty or invalid inputs
// always return false.
func MatchesCredentialTargetDigest(recordedDigest, protocol, rawURL string) bool {
	if recordedDigest == "" {
		return false
	}
	expected, err := CredentialTargetDigest(protocol, rawURL)
	if err != nil {
		return false
	}
	return recordedDigest == expected
}

// ValidateAPIKey verifies that key is non-empty, valid UTF-8, within
// MaxAPIKeyBytes, and free of whitespace or control characters. The returned
// error never contains key.
func ValidateAPIKey(key string) error {
	if key == "" {
		return NewError(ErrMissingAPIKey, "credential", "API key is empty")
	}
	if len(key) > MaxAPIKeyBytes {
		return NewError(ErrInvalidAPIKey, "credential", "API key exceeds size limit")
	}
	if !utf8.ValidString(key) {
		return NewError(ErrInvalidAPIKey, "credential", "API key is not valid UTF-8")
	}
	for _, r := range key {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return NewError(ErrInvalidAPIKey, "credential", "API key contains whitespace or control characters")
		}
	}
	return nil
}

type parsedEndpoint struct {
	scheme      string
	hostPort    string
	escapedPath string
	loopback    bool
}

func parseValidatedEndpoint(rawURL string) (parsedEndpoint, error) {
	if rawURL == "" {
		return parsedEndpoint{}, NewError(ErrInvalidConfig, "endpoint", "URL is empty")
	}
	if !utf8.ValidString(rawURL) {
		return parsedEndpoint{}, NewError(ErrInvalidConfig, "endpoint", "URL is not valid UTF-8")
	}
	for _, r := range rawURL {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return parsedEndpoint{}, NewError(ErrInvalidConfig, "endpoint", "URL contains whitespace or control characters")
		}
	}
	if strings.ContainsAny(rawURL, "?#") {
		return parsedEndpoint{}, NewError(ErrInvalidConfig, "endpoint", "URL must not contain query or fragment")
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return parsedEndpoint{}, NewError(ErrInvalidConfig, "endpoint", "invalid URL syntax")
	}
	if u.Opaque != "" {
		return parsedEndpoint{}, NewError(ErrInvalidConfig, "endpoint", "URL must be absolute with authority")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return parsedEndpoint{}, NewError(ErrInvalidConfig, "endpoint", "unsupported URL scheme")
	}
	if !strings.HasPrefix(strings.ToLower(rawURL), scheme+"://") {
		return parsedEndpoint{}, NewError(ErrInvalidConfig, "endpoint", "URL must include authority separator")
	}
	if u.User != nil {
		return parsedEndpoint{}, NewError(ErrInvalidConfig, "endpoint", "URL must not contain userinfo")
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawFragment != "" {
		return parsedEndpoint{}, NewError(ErrInvalidConfig, "endpoint", "URL must not contain query or fragment")
	}
	if u.Host == "" {
		return parsedEndpoint{}, NewError(ErrInvalidConfig, "endpoint", "URL host is empty")
	}
	if strings.HasSuffix(u.Host, ":") {
		return parsedEndpoint{}, NewError(ErrInvalidConfig, "endpoint", "URL port is empty")
	}

	rawHost, rawPort, err := splitEndpointHostPort(u.Host)
	if err != nil {
		return parsedEndpoint{}, err
	}
	hostLower := strings.ToLower(rawHost)
	if hostLower == "" {
		return parsedEndpoint{}, NewError(ErrInvalidConfig, "endpoint", "URL host is empty")
	}
	if strings.ContainsAny(hostLower, "/\\@") {
		return parsedEndpoint{}, NewError(ErrInvalidConfig, "endpoint", "invalid URL host")
	}

	loopback := isStrictLoopbackHost(hostLower)

	// Normalize numeric host without brackets for net.JoinHostPort.
	bareHost := hostLower
	if strings.HasPrefix(bareHost, "[") && strings.HasSuffix(bareHost, "]") {
		bareHost = bareHost[1 : len(bareHost)-1]
	}
	if scheme == "http" && !loopback {
		// Classify the literal only. DNS names, link-local addresses and mapped
		// addresses cannot opt into cleartext transport via resolution.
		ip, err := netip.ParseAddr(bareHost)
		if err != nil || !ip.IsPrivate() || ip.Is4In6() || ip.Zone() != "" || ip.Is6() != (bareHost != hostLower) {
			return parsedEndpoint{}, NewError(ErrInvalidConfig, "endpoint", "HTTP requires loopback or a private LAN IP address")
		}
	}

	normPort := ""
	if rawPort != "" {
		portNum, convErr := strconv.Atoi(rawPort)
		if convErr != nil || portNum < 1 || portNum > 65535 {
			return parsedEndpoint{}, NewError(ErrInvalidConfig, "endpoint", "invalid URL port")
		}
		if (scheme == "https" && portNum == 443) || (scheme == "http" && portNum == 80) {
			normPort = ""
		} else {
			normPort = strconv.Itoa(portNum)
		}
	}

	hostPort := bareHost
	if normPort != "" {
		hostPort = net.JoinHostPort(bareHost, normPort)
	} else if strings.Contains(bareHost, ":") {
		hostPort = "[" + bareHost + "]"
	}

	return parsedEndpoint{
		scheme:      scheme,
		hostPort:    hostPort,
		escapedPath: u.EscapedPath(),
		loopback:    loopback,
	}, nil
}

func splitEndpointHostPort(host string) (rawHost, rawPort string, err error) {
	if strings.HasPrefix(host, "[") {
		closeIdx := strings.IndexByte(host, ']')
		if closeIdx < 0 {
			return "", "", NewError(ErrInvalidConfig, "endpoint", "unclosed IPv6 host literal")
		}
		rawHost = host[:closeIdx+1]
		rest := host[closeIdx+1:]
		if rest == "" {
			return rawHost, "", nil
		}
		if !strings.HasPrefix(rest, ":") {
			return "", "", NewError(ErrInvalidConfig, "endpoint", "invalid IPv6 host syntax")
		}
		rawPort = rest[1:]
		if rawPort == "" {
			return "", "", NewError(ErrInvalidConfig, "endpoint", "URL port is empty")
		}
		return rawHost, rawPort, nil
	}
	if strings.Count(host, ":") == 0 {
		return host, "", nil
	}
	if strings.Count(host, ":") > 1 {
		return "", "", NewError(ErrInvalidConfig, "endpoint", "IPv6 host must be bracketed")
	}
	h, p, splitErr := net.SplitHostPort(host)
	if splitErr != nil {
		return "", "", NewError(ErrInvalidConfig, "endpoint", "invalid host:port syntax")
	}
	return h, p, nil
}

// isStrictLoopbackHost enforces section 4.4 strictly: only localhost, 127.0.0.1,
// or [::1] (hostLower is already lowercased).
func isStrictLoopbackHost(hostLower string) bool {
	return hostLower == "localhost" || hostLower == "127.0.0.1" || hostLower == "[::1]"
}
