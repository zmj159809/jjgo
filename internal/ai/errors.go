package ai

import (
	"errors"
	"fmt"
	"strings"
)

// Sentinel error classifications covering configuration, local preparation,
// privacy checks, transport, protocol compatibility, and response validation
// (section 5.4). None of these errors ever include credentials or raw bodies.
var (
	ErrInvalidConfig        = errors.New("invalid AI configuration")
	ErrMissingAPIKey        = errors.New("missing AI API key")
	ErrInvalidAPIKey        = errors.New("invalid AI API key")
	ErrTargetMismatch       = errors.New("AI credential target mismatch")
	ErrEmptyScope           = errors.New("no scoped changes available")
	ErrOnlySensitive        = errors.New("only sensitive files remain in scope")
	ErrNoUsableContext      = errors.New("no usable change context remains")
	ErrInputTooLarge        = errors.New("AI prompt exceeds budget")
	ErrPrivacyBlocked       = errors.New("sensitive material detected in prepared content")
	ErrCanceled             = errors.New("AI request canceled")
	ErrTimeout              = errors.New("AI request timed out")
	ErrRedirect             = errors.New("AI endpoint redirect rejected")
	ErrUnauthorized         = errors.New("AI authentication or authorization failed")
	ErrNotFound             = errors.New("AI endpoint or model not found")
	ErrRateLimited          = errors.New("AI request rate limited")
	ErrServerError          = errors.New("AI server error")
	ErrHTTPStatus           = errors.New("AI request rejected")
	ErrNetwork              = errors.New("AI network error")
	ErrResponseTooLarge     = errors.New("AI response exceeds size limit")
	ErrIncompatibleProtocol = errors.New("incompatible AI protocol response")
	ErrIncompleteResponse   = errors.New("incomplete AI response")
	ErrRefusal              = errors.New("AI refused to generate description")
	ErrToolCall             = errors.New("AI response requested tool execution")
	ErrInvalidOutput        = errors.New("invalid AI output text")
	ErrKeyEcho              = errors.New("AI response echoed API key")
	ErrEmptyResponse        = errors.New("empty AI response")
)

// Error is a classified, secret-free error returned by internal/ai operations.
// Error() intentionally omits Cause.Error() so underlying transport or parser
// errors can never accidentally leak API keys, auth headers, or response bodies.
type Error struct {
	Kind       error
	StatusCode int
	Op         string
	Reason     string
	Cause      error
}

// NewError builds a classified error without a wrapped cause.
func NewError(kind error, op, reason string) *Error {
	return &Error{Kind: kind, Op: op, Reason: reason}
}

// WrapError builds a classified error retaining cause for errors.Is/errors.As
// inspection without exposing cause text in Error().
func WrapError(kind error, op, reason string, cause error) *Error {
	return &Error{Kind: kind, Op: op, Reason: reason, Cause: cause}
}

// NewHTTPError builds a classified error for a non-2xx HTTP status code.
func NewHTTPError(statusCode int, op, reason string) *Error {
	return &Error{
		Kind:       ClassifyHTTPStatus(statusCode),
		StatusCode: statusCode,
		Op:         op,
		Reason:     reason,
	}
}

// ClassifyHTTPStatus maps a non-2xx HTTP status code to its sentinel error.
func ClassifyHTTPStatus(statusCode int) error {
	switch {
	case statusCode >= 300 && statusCode < 400:
		return ErrRedirect
	case statusCode == 401 || statusCode == 403:
		return ErrUnauthorized
	case statusCode == 404:
		return ErrNotFound
	case statusCode == 429:
		return ErrRateLimited
	case statusCode >= 500 && statusCode < 600:
		return ErrServerError
	default:
		return ErrHTTPStatus
	}
}

// Error formats a safe, secret-free description containing only classification,
// optional operation name, optional HTTP status code, and static reason.
func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	kind := e.Kind
	if kind == nil {
		kind = ErrHTTPStatus
	}
	var b strings.Builder
	b.WriteString("ai")
	if e.Op != "" {
		b.WriteByte(' ')
		b.WriteString(e.Op)
	}
	b.WriteString(": ")
	b.WriteString(kind.Error())
	if e.StatusCode > 0 {
		fmt.Fprintf(&b, " (HTTP %d)", e.StatusCode)
	}
	if e.Reason != "" {
		b.WriteString(": ")
		b.WriteString(e.Reason)
	}
	return b.String()
}

// Unwrap returns Cause so callers may inspect wrapped errors such as
// context.Canceled or context.DeadlineExceeded.
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// Is matches the sentinel Kind error or any error matching Cause.
func (e *Error) Is(target error) bool {
	if e == nil || target == nil {
		return false
	}
	if e.Kind == target {
		return true
	}
	return errors.Is(e.Cause, target)
}

// KindOf extracts the sentinel Kind from err if it is an *Error, otherwise nil.
func KindOf(err error) error {
	var ae *Error
	if errors.As(err, &ae) {
		return ae.Kind
	}
	return nil
}

// StatusCodeOf extracts the HTTP status code from err if it is an *Error.
func StatusCodeOf(err error) int {
	var ae *Error
	if errors.As(err, &ae) {
		return ae.StatusCode
	}
	return 0
}
