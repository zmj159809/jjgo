package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/netproxy"
)

const clientUserAgent = "jjgo"

// ClientConfig configures a non-streaming dual-protocol AI HTTP client.
type ClientConfig struct {
	Protocol     string
	BaseURL      string
	Model        string
	APIKey       string
	AllowKeyless bool
	TimeoutSec   int
	HTTPClient   *http.Client
}

// Client implements Provider for OpenAI-Compatible Chat Completions and
// Anthropic Messages endpoints.
type Client struct {
	protocol     string
	endpoint     string
	model        string
	apiKey       string
	allowKeyless bool
	timeout      time.Duration
	customClient *http.Client
}

var _ Provider = (*Client)(nil)

// NewClient validates cfg and returns a reusable Client bound to a single
// canonicalized endpoint and credential snapshot.
func NewClient(cfg ClientConfig) (*Client, error) {
	c, err := newEndpointClient(cfg)
	if err != nil {
		return nil, err
	}
	c.model, err = validateModel(cfg.Model)
	if err != nil {
		return nil, err
	}
	if err := c.validateCredentials("init"); err != nil {
		return nil, err
	}
	return c, nil
}

func newEndpointClient(cfg ClientConfig) (*Client, error) {
	canonical, err := CanonicalizeEndpoint(cfg.Protocol, cfg.BaseURL)
	if err != nil {
		return nil, err
	}
	c := &Client{
		protocol:     cfg.Protocol,
		endpoint:     canonical,
		apiKey:       cfg.APIKey,
		allowKeyless: cfg.AllowKeyless,
		timeout:      normalizeTimeout(cfg.TimeoutSec),
	}
	if cfg.HTTPClient != nil {
		cp := *cfg.HTTPClient
		c.customClient = &cp
	}
	return c, nil
}

// Endpoint returns the canonical request URL bound to this client.
func (c *Client) Endpoint() string {
	if c == nil {
		return ""
	}
	return c.endpoint
}

// Model returns the validated model identifier bound to this client.
func (c *Client) Model() string {
	if c == nil {
		return ""
	}
	return c.model
}

// Protocol returns the protocol identifier bound to this client.
func (c *Client) Protocol() string {
	if c == nil {
		return ""
	}
	return c.protocol
}

func validateModel(raw string) (string, error) {
	model := strings.TrimSpace(raw)
	if model == "" {
		return "", NewError(ErrInvalidConfig, "init", "model name is empty")
	}
	if !utf8.ValidString(model) {
		return "", NewError(ErrInvalidConfig, "init", "model name is not valid UTF-8")
	}
	for _, r := range model {
		if unicode.IsControl(r) {
			return "", NewError(ErrInvalidConfig, "init", "model name contains control characters")
		}
	}
	return model, nil
}

func normalizeTimeout(timeoutSec int) time.Duration {
	if timeoutSec <= 0 {
		timeoutSec = DefaultTimeoutSec
	} else if timeoutSec < MinTimeoutSec {
		timeoutSec = MinTimeoutSec
	} else if timeoutSec > MaxTimeoutSec {
		timeoutSec = MaxTimeoutSec
	}
	return time.Duration(timeoutSec) * time.Second
}

func (c *Client) validateTargetAndCredentials(op string) error {
	if c == nil {
		return NewError(ErrInvalidConfig, op, "client is nil")
	}
	canonical, err := CanonicalizeEndpoint(c.protocol, c.endpoint)
	if err != nil {
		return err
	}
	if canonical != c.endpoint {
		return NewError(ErrTargetMismatch, op, "endpoint does not match canonical target")
	}
	return c.validateCredentials(op)
}

func (c *Client) validateCredentials(op string) error {
	if c.apiKey == "" {
		if c.allowKeyless && IsLoopback(c.endpoint) {
			return nil
		}
		return NewError(ErrMissingAPIKey, op, "API key is required for this endpoint")
	}
	if c.allowKeyless {
		return NewError(ErrInvalidConfig, op, "API key cannot be set when keyless mode is selected")
	}
	if err := ValidateAPIKey(c.apiKey); err != nil {
		return err
	}
	if ContainsAPIKey(c.model, c.apiKey) {
		return NewError(ErrPrivacyBlocked, op, "model name contains API key")
	}
	return nil
}

// GenerateDescription executes a single non-streaming request using req's
// prepared System and User prompts, returning the cleaned commit description.
func (c *Client) GenerateDescription(ctx context.Context, req GenerateRequest) (GenerateResponse, error) {
	const op = "generate"
	if ctx == nil {
		ctx = context.Background()
	}
	if err := checkContextError(ctx, op); err != nil {
		return GenerateResponse{}, err
	}
	if err := c.validateTargetAndCredentials(op); err != nil {
		return GenerateResponse{}, err
	}
	if err := c.validateGenerateRequest(req, op); err != nil {
		return GenerateResponse{}, err
	}

	payload, err := c.marshalGeneratePayload(req.System, req.User, op)
	if err != nil {
		return GenerateResponse{}, err
	}
	if ContainsAPIKey(string(payload), c.apiKey) {
		return GenerateResponse{}, NewError(ErrPrivacyBlocked, op, "request payload contains API key")
	}

	start := time.Now()
	body, err := c.doJSON(ctx, payload, op)
	if err != nil {
		return GenerateResponse{}, err
	}
	rawText, err := c.parseResponse(body, op)
	if err != nil {
		return GenerateResponse{}, err
	}
	cleaned, err := CleanDescription(rawText, c.apiKey)
	if err != nil {
		return GenerateResponse{}, err
	}
	return GenerateResponse{
		Description: cleaned,
		Model:       c.model,
		Latency:     time.Since(start),
		Stats:       req.Stats,
	}, nil
}

// TestConnection sends only the fixed probe prompt ("Reply with OK.") with no
// repository data, history, or user instructions, and verifies a complete
// non-empty response.
func (c *Client) TestConnection(ctx context.Context) (TestConnectionResult, error) {
	const op = "probe"
	if ctx == nil {
		ctx = context.Background()
	}
	if err := checkContextError(ctx, op); err != nil {
		return TestConnectionResult{}, err
	}
	if err := c.validateTargetAndCredentials(op); err != nil {
		return TestConnectionResult{}, err
	}

	payload, err := c.marshalProbePayload(op)
	if err != nil {
		return TestConnectionResult{}, err
	}
	if ContainsAPIKey(string(payload), c.apiKey) {
		return TestConnectionResult{}, NewError(ErrPrivacyBlocked, op, "probe payload contains API key")
	}

	start := time.Now()
	body, err := c.doJSON(ctx, payload, op)
	if err != nil {
		return TestConnectionResult{}, err
	}
	rawText, err := c.parseResponse(body, op)
	if err != nil {
		return TestConnectionResult{}, err
	}
	if _, err := CleanDescription(rawText, c.apiKey); err != nil {
		return TestConnectionResult{}, err
	}
	return TestConnectionResult{
		Endpoint: c.endpoint,
		Model:    c.model,
		Latency:  time.Since(start),
	}, nil
}

func (c *Client) validateGenerateRequest(req GenerateRequest, op string) error {
	if req.Protocol != "" && req.Protocol != c.protocol {
		return NewError(ErrTargetMismatch, op, "request protocol does not match client")
	}
	if req.Endpoint != "" {
		canonical, err := CanonicalizeEndpoint(c.protocol, req.Endpoint)
		if err != nil {
			return err
		}
		if canonical != c.endpoint {
			return NewError(ErrTargetMismatch, op, "request endpoint does not match client")
		}
	}
	if req.Model != "" && req.Model != c.model {
		return NewError(ErrTargetMismatch, op, "request model does not match client")
	}
	if !utf8.ValidString(req.System) || !utf8.ValidString(req.User) {
		return NewError(ErrInvalidConfig, op, "prompt is not valid UTF-8")
	}
	if strings.TrimSpace(req.User) == "" {
		return NewError(ErrNoUsableContext, op, "user prompt is empty")
	}
	if ContainsAPIKey(req.System, c.apiKey) || ContainsAPIKey(req.User, c.apiKey) {
		return NewError(ErrPrivacyBlocked, op, "prompt contains API key")
	}
	if ContainsPrivateKeyMarker(req.System) || ContainsPrivateKeyMarker(req.User) {
		return NewError(ErrPrivacyBlocked, op, "prompt contains private key marker")
	}
	if req.MaxDiffBytes > 0 && len(req.System)+len(req.User) > MaxPromptBytes(req.MaxDiffBytes) {
		return NewError(ErrInputTooLarge, op, "prompt exceeds configured byte budget")
	}
	return nil
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openAIRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
}

type anthropicRequest struct {
	Model     string        `json:"model"`
	MaxTokens int           `json:"max_tokens"`
	System    string        `json:"system,omitempty"`
	Messages  []chatMessage `json:"messages"`
}

func (c *Client) marshalGeneratePayload(system, user, op string) ([]byte, error) {
	switch c.protocol {
	case ProtocolOpenAICompat:
		msgs := make([]chatMessage, 0, 2)
		if system != "" {
			msgs = append(msgs, chatMessage{Role: "system", Content: system})
		}
		msgs = append(msgs, chatMessage{Role: "user", Content: user})
		data, err := json.Marshal(openAIRequest{
			Model:    c.model,
			Messages: msgs,
		})
		if err != nil {
			return nil, WrapError(ErrInvalidConfig, op, "failed to encode request", err)
		}
		return data, nil
	case ProtocolAnthropic:
		data, err := json.Marshal(anthropicRequest{
			Model:     c.model,
			MaxTokens: AnthropicMaxTokens,
			System:    system,
			Messages:  []chatMessage{{Role: "user", Content: user}},
		})
		if err != nil {
			return nil, WrapError(ErrInvalidConfig, op, "failed to encode request", err)
		}
		return data, nil
	default:
		return nil, NewError(ErrInvalidConfig, op, "unsupported protocol")
	}
}

func (c *Client) marshalProbePayload(op string) ([]byte, error) {
	switch c.protocol {
	case ProtocolOpenAICompat:
		data, err := json.Marshal(openAIRequest{
			Model:    c.model,
			Messages: []chatMessage{{Role: "user", Content: TestProbePrompt}},
		})
		if err != nil {
			return nil, WrapError(ErrInvalidConfig, op, "failed to encode probe request", err)
		}
		return data, nil
	case ProtocolAnthropic:
		data, err := json.Marshal(anthropicRequest{
			Model:     c.model,
			MaxTokens: AnthropicMaxTokens,
			Messages:  []chatMessage{{Role: "user", Content: TestProbePrompt}},
		})
		if err != nil {
			return nil, WrapError(ErrInvalidConfig, op, "failed to encode probe request", err)
		}
		return data, nil
	default:
		return nil, NewError(ErrInvalidConfig, op, "unsupported protocol")
	}
}

func (c *Client) buildHTTPClient() *http.Client {
	var client http.Client
	if c.customClient != nil {
		client = *c.customClient
	} else {
		transport := netproxy.Transport().Clone()
		// Keep LAN credentials and prompts off any configured outbound proxy.
		if strings.HasPrefix(c.endpoint, "http://") && !IsLoopback(c.endpoint) {
			transport.Proxy = nil
		}
		client.Transport = transport
	}
	// Request deadline is enforced via context.WithTimeout so TimeoutSec covers
	// dial through full response body read and cancel/timeout stay distinct.
	client.Timeout = 0
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return &client
}

func (c *Client) doJSON(ctx context.Context, payload []byte, op string) ([]byte, error) {
	return c.requestJSON(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload), op)
}

func (c *Client) requestJSON(ctx context.Context, method, endpoint string, bodyReader io.Reader, op string) ([]byte, error) {
	reqCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	httpReq, err := http.NewRequestWithContext(reqCtx, method, endpoint, bodyReader)
	if err != nil {
		return nil, WrapError(ErrInvalidConfig, op, "failed to construct HTTP request", err)
	}
	if bodyReader != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("User-Agent", clientUserAgent)

	switch c.protocol {
	case ProtocolOpenAICompat:
		if !c.allowKeyless && c.apiKey != "" {
			httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
		}
	case ProtocolAnthropic:
		httpReq.Header.Set("anthropic-version", AnthropicVersion)
		if !c.allowKeyless && c.apiKey != "" {
			httpReq.Header.Set("x-api-key", c.apiKey)
		}
	default:
		return nil, NewError(ErrInvalidConfig, op, "unsupported protocol")
	}

	client := c.buildHTTPClient()
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, classifyTransportError(ctx, reqCtx, err, op)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, NewHTTPError(resp.StatusCode, op, httpStatusReason(resp.StatusCode))
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxResponseBodyBytes+1))
	if err != nil {
		return nil, classifyTransportError(ctx, reqCtx, err, op)
	}
	if len(body) > MaxResponseBodyBytes {
		return nil, NewError(ErrResponseTooLarge, op, "response body exceeds 2 MiB limit")
	}
	if err := checkResponseMediaType(resp.Header.Get("Content-Type"), op); err != nil {
		return nil, err
	}
	return body, nil
}

func httpStatusReason(code int) string {
	switch {
	case code >= 300 && code < 400:
		return "endpoint redirected"
	case code == 401 || code == 403:
		return "check API key and model permissions"
	case code == 404:
		return "check endpoint path and model name"
	case code == 429:
		return "rate limit exceeded"
	case code >= 500 && code < 600:
		return "upstream server error"
	default:
		return "request rejected by endpoint"
	}
}

func checkContextError(ctx context.Context, op string) error {
	if ctx == nil {
		return nil
	}
	err := ctx.Err()
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) {
		return WrapError(ErrCanceled, op, "request canceled", context.Canceled)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return WrapError(ErrTimeout, op, "request timed out", context.DeadlineExceeded)
	}
	return WrapError(ErrCanceled, op, "request context ended", err)
}

func classifyTransportError(parentCtx, reqCtx context.Context, err error, op string) error {
	if errors.Is(parentCtx.Err(), context.Canceled) {
		return WrapError(ErrCanceled, op, "request canceled", context.Canceled)
	}
	if errors.Is(parentCtx.Err(), context.DeadlineExceeded) || errors.Is(reqCtx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return WrapError(ErrTimeout, op, "request timed out", context.DeadlineExceeded)
	}
	if errors.Is(err, context.Canceled) {
		return WrapError(ErrCanceled, op, "request canceled", context.Canceled)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return WrapError(ErrTimeout, op, "request timed out", err)
	}
	return WrapError(ErrNetwork, op, "failed to reach AI endpoint", err)
}

func checkResponseMediaType(contentType, op string) error {
	if contentType == "" {
		return nil
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return nil
	}
	switch strings.ToLower(mediaType) {
	case "text/html", "application/xhtml+xml":
		return NewError(ErrIncompatibleProtocol, op, "endpoint returned HTML instead of JSON")
	case "text/event-stream":
		return NewError(ErrIncompatibleProtocol, op, "streaming response is not supported")
	default:
		return nil
	}
}

func (c *Client) parseResponse(body []byte, op string) (string, error) {
	if !utf8.Valid(body) {
		return "", NewError(ErrIncompatibleProtocol, op, "response body is not valid UTF-8")
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return "", NewError(ErrIncompatibleProtocol, op, "response body is empty")
	}
	if trimmed[0] == '<' {
		return "", NewError(ErrIncompatibleProtocol, op, "endpoint returned HTML instead of JSON")
	}
	if trimmed[0] != '{' {
		return "", NewError(ErrIncompatibleProtocol, op, "response body is not a JSON object")
	}

	switch c.protocol {
	case ProtocolOpenAICompat:
		return parseOpenAIResponse(trimmed, op)
	case ProtocolAnthropic:
		return parseAnthropicResponse(trimmed, op)
	default:
		return "", NewError(ErrInvalidConfig, op, "unsupported protocol")
	}
}

func decodeSingleJSON(data []byte, dst any, op string) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(dst); err != nil {
		return WrapError(ErrIncompatibleProtocol, op, "invalid JSON response", err)
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return NewError(ErrIncompatibleProtocol, op, "unexpected trailing data in JSON response")
	}
	return nil
}

type openAIResponse struct {
	Error   json.RawMessage `json:"error"`
	Choices []openAIChoice  `json:"choices"`
}

type openAIChoice struct {
	FinishReason json.RawMessage `json:"finish_reason"`
	Message      *openAIMessage  `json:"message"`
	Refusal      json.RawMessage `json:"refusal"`
	ToolCalls    json.RawMessage `json:"tool_calls"`
	FunctionCall json.RawMessage `json:"function_call"`
}

type openAIMessage struct {
	Role         string          `json:"role"`
	Content      json.RawMessage `json:"content"`
	Refusal      json.RawMessage `json:"refusal"`
	ToolCalls    json.RawMessage `json:"tool_calls"`
	FunctionCall json.RawMessage `json:"function_call"`
	ToolUse      json.RawMessage `json:"tool_use"`
}

type contentBlock struct {
	Type         string          `json:"type"`
	Text         *string         `json:"text"`
	Refusal      json.RawMessage `json:"refusal"`
	ToolUse      json.RawMessage `json:"tool_use"`
	ToolCalls    json.RawMessage `json:"tool_calls"`
	FunctionCall json.RawMessage `json:"function_call"`
}

func parseOpenAIResponse(data []byte, op string) (string, error) {
	var env openAIResponse
	if err := decodeSingleJSON(data, &env, op); err != nil {
		return "", err
	}
	if hasNonEmptyJSONValue(env.Error) {
		return "", NewError(ErrIncompatibleProtocol, op, "response contains error object")
	}
	if len(env.Choices) == 0 {
		return "", NewError(ErrIncompatibleProtocol, op, "response missing choices")
	}
	choice := env.Choices[0]
	if choice.Message == nil {
		return "", NewError(ErrIncompatibleProtocol, op, "response missing choice message")
	}
	msg := choice.Message
	if msg.Role != "" && msg.Role != "assistant" {
		return "", NewError(ErrIncompatibleProtocol, op, "unexpected message role")
	}

	if hasNonEmptyJSONValue(choice.ToolCalls) ||
		hasNonEmptyJSONValue(choice.FunctionCall) ||
		hasNonEmptyJSONValue(msg.ToolCalls) ||
		hasNonEmptyJSONValue(msg.FunctionCall) ||
		hasNonEmptyJSONValue(msg.ToolUse) {
		return "", NewError(ErrToolCall, op, "response requested tool execution")
	}
	if hasNonEmptyJSONValue(choice.Refusal) || hasNonEmptyJSONValue(msg.Refusal) {
		return "", NewError(ErrRefusal, op, "response contained refusal")
	}

	text, err := parseOpenAIContent(msg.Content, op)
	if err != nil {
		return "", err
	}

	if len(bytes.TrimSpace(choice.FinishReason)) == 0 {
		// Section 5.4: accept omitted finish_reason only for complete
		// non-streaming JSON with non-empty message content and no refusal/tool signs.
		if strings.TrimSpace(text) == "" {
			return "", NewError(ErrIncompleteResponse, op, "missing finish_reason with empty content")
		}
		return text, nil
	}

	if isJSONNull(choice.FinishReason) {
		return "", NewError(ErrIncompleteResponse, op, "finish_reason is null")
	}
	var reason string
	if err := json.Unmarshal(choice.FinishReason, &reason); err != nil {
		return "", NewError(ErrIncompatibleProtocol, op, "invalid finish_reason field")
	}
	switch reason {
	case "stop":
		return text, nil
	case "length":
		return "", NewError(ErrIncompleteResponse, op, "response truncated at length limit")
	case "content_filter":
		return "", NewError(ErrRefusal, op, "response blocked by content filter")
	case "tool_calls", "function_call":
		return "", NewError(ErrToolCall, op, "response requested tool execution")
	default:
		return "", NewError(ErrIncompleteResponse, op, "unexpected finish_reason")
	}
}

func parseOpenAIContent(raw json.RawMessage, op string) (string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || isJSONNull(trimmed) {
		return "", nil
	}
	switch trimmed[0] {
	case '"':
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return "", WrapError(ErrIncompatibleProtocol, op, "invalid string content", err)
		}
		return s, nil
	case '[':
		var blocks []json.RawMessage
		if err := json.Unmarshal(trimmed, &blocks); err != nil {
			return "", WrapError(ErrIncompatibleProtocol, op, "invalid content array", err)
		}
		var out strings.Builder
		for _, rawBlock := range blocks {
			text, ok, err := parseContentBlock(rawBlock, op)
			if err != nil {
				return "", err
			}
			if ok {
				out.WriteString(text)
			}
		}
		return out.String(), nil
	default:
		return "", NewError(ErrIncompatibleProtocol, op, "unsupported content type")
	}
}

type anthropicResponse struct {
	Type       string          `json:"type"`
	Error      json.RawMessage `json:"error"`
	Role       string          `json:"role"`
	StopReason json.RawMessage `json:"stop_reason"`
	Content    json.RawMessage `json:"content"`
	Refusal    json.RawMessage `json:"refusal"`
}

func parseAnthropicResponse(data []byte, op string) (string, error) {
	var env anthropicResponse
	if err := decodeSingleJSON(data, &env, op); err != nil {
		return "", err
	}
	if env.Type == "error" || hasNonEmptyJSONValue(env.Error) {
		return "", NewError(ErrIncompatibleProtocol, op, "response contains error object")
	}
	if env.Type != "" && env.Type != "message" {
		return "", NewError(ErrIncompatibleProtocol, op, "unexpected response type")
	}
	if env.Role != "" && env.Role != "assistant" {
		return "", NewError(ErrIncompatibleProtocol, op, "unexpected message role")
	}
	if hasNonEmptyJSONValue(env.Refusal) {
		return "", NewError(ErrRefusal, op, "response contained refusal")
	}

	rawContent := bytes.TrimSpace(env.Content)
	if len(rawContent) == 0 || isJSONNull(rawContent) || rawContent[0] != '[' {
		return "", NewError(ErrIncompatibleProtocol, op, "response missing content block array")
	}
	var blocks []json.RawMessage
	if err := json.Unmarshal(rawContent, &blocks); err != nil {
		return "", WrapError(ErrIncompatibleProtocol, op, "invalid content block array", err)
	}

	var out strings.Builder
	for _, rawBlock := range blocks {
		text, ok, err := parseContentBlock(rawBlock, op)
		if err != nil {
			return "", err
		}
		if ok {
			out.WriteString(text)
		}
	}

	rawStop := bytes.TrimSpace(env.StopReason)
	if len(rawStop) == 0 || isJSONNull(rawStop) {
		return "", NewError(ErrIncompleteResponse, op, "missing stop_reason")
	}
	var stopReason string
	if err := json.Unmarshal(rawStop, &stopReason); err != nil {
		return "", NewError(ErrIncompatibleProtocol, op, "invalid stop_reason field")
	}
	switch stopReason {
	case "end_turn":
		return out.String(), nil
	case "max_tokens":
		return "", NewError(ErrIncompleteResponse, op, "response truncated at max_tokens")
	case "tool_use":
		return "", NewError(ErrToolCall, op, "response requested tool execution")
	case "refusal":
		return "", NewError(ErrRefusal, op, "response refused by model")
	default:
		return "", NewError(ErrIncompleteResponse, op, "unexpected stop_reason")
	}
}

func parseContentBlock(raw json.RawMessage, op string) (text string, isText bool, err error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return "", false, NewError(ErrIncompatibleProtocol, op, "content block must be a JSON object")
	}
	var blk contentBlock
	if err := json.Unmarshal(trimmed, &blk); err != nil {
		return "", false, WrapError(ErrIncompatibleProtocol, op, "invalid content block", err)
	}
	if hasNonEmptyJSONValue(blk.ToolUse) ||
		hasNonEmptyJSONValue(blk.ToolCalls) ||
		hasNonEmptyJSONValue(blk.FunctionCall) {
		return "", false, NewError(ErrToolCall, op, "content block requested tool execution")
	}
	if hasNonEmptyJSONValue(blk.Refusal) {
		return "", false, NewError(ErrRefusal, op, "content block contained refusal")
	}

	switch blk.Type {
	case "tool_use", "server_tool_use", "tool_call", "tool_calls", "function_call":
		return "", false, NewError(ErrToolCall, op, "content block requested tool execution")
	case "refusal":
		return "", false, NewError(ErrRefusal, op, "content block contained refusal")
	case "text":
		if blk.Text == nil {
			return "", false, NewError(ErrIncompatibleProtocol, op, "text block missing text field")
		}
		return *blk.Text, true, nil
	default:
		// Ignore non-text blocks such as thinking, redacted_thinking, image_url, etc.
		return "", false, nil
	}
}

func isJSONNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func hasNonEmptyJSONValue(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return false
	}
	if bytes.Equal(trimmed, []byte(`""`)) {
		return false
	}
	if trimmed[0] == '[' && bytes.Equal(bytes.TrimSpace(trimmed[1:len(trimmed)-1]), nil) {
		return false
	}
	if trimmed[0] == '{' && bytes.Equal(bytes.TrimSpace(trimmed[1:len(trimmed)-1]), nil) {
		return false
	}
	return true
}
