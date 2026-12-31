// Package secret defines the shared credential storage contract, identifiers,
// validation helpers, and error classifications used by jjgo credential flows.
// Platform storage backends (DPAPI, Keychain, Secret Service) are implemented
// separately behind the Store interface.
package secret

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// RefVersion is the V1 schema version for external credential references.
	RefVersion = 1

	// EntryIDBytes is the byte length of a random credential entry ID (128 bits).
	EntryIDBytes = 16

	// EntryIDHexLen is the lowercase hex length of an entry ID.
	EntryIDHexLen = EntryIDBytes * 2

	// GitHubTarget is the fixed target identifier for GitHub PAT entries.
	GitHubTarget = "github.com"

	// MaxSecretBytes bounds secret payloads accepted by the shared contract.
	// Keeping it at 8 KiB leaves room for platform envelope metadata.
	MaxSecretBytes = 8192
)

// Purpose identifies the isolated credential namespace owned by an entry point.
type Purpose string

const (
	// PurposeGitHubPAT identifies GitHub personal access tokens.
	PurposeGitHubPAT Purpose = "jjgo.github.pat.v1"

	// PurposeAIKey identifies AI provider API keys.
	PurposeAIKey Purpose = "jjgo.ai.key.v1"
)

// Valid reports whether p is a known credential purpose.
func (p Purpose) Valid() bool {
	return p == PurposeGitHubPAT || p == PurposeAIKey
}

// ServiceName returns the fixed OS keyring service name for p.
func (p Purpose) ServiceName() string {
	return string(p)
}

// Backend identifies a credential storage mechanism.
type Backend string

const (
	// BackendDPAPI represents Windows DPAPI ciphertext stored inside config.json.
	BackendDPAPI Backend = "dpapi"

	// BackendKeychain represents macOS Keychain generic password entries.
	BackendKeychain Backend = "keychain"

	// BackendSecretService represents Linux freedesktop.org Secret Service entries.
	BackendSecretService Backend = "secret_service"
)

// SupportsRef reports whether the backend stores an external entry reference in
// config.json instead of an inline DPAPI ciphertext.
func (b Backend) SupportsRef() bool {
	return b == BackendKeychain || b == BackendSecretService
}

// Valid reports whether b is a recognized backend identifier.
func (b Backend) Valid() bool {
	return b == BackendDPAPI || b == BackendKeychain || b == BackendSecretService
}

// PlatformBackend returns the expected credential backend for the given GOOS.
// Unknown platforms return the empty string.
func PlatformBackendForOS(goos string) Backend {
	switch goos {
	case "windows":
		return BackendDPAPI
	case "darwin":
		return BackendKeychain
	case "linux":
		return BackendSecretService
	default:
		return ""
	}
}

// PlatformBackend returns the expected credential backend for the current OS.
func PlatformBackend() Backend {
	return PlatformBackendForOS(runtime.GOOS)
}

// Ref is a non-sensitive reference to an external OS credential entry.
type Ref struct {
	Version int     `json:"version"`
	Backend Backend `json:"backend"`
	ID      string  `json:"id"`
}

// NewID generates a random 128-bit entry ID encoded as 32 lowercase hex digits.
func NewID() (string, error) {
	var raw [EntryIDBytes]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", &Error{
			Kind:   ErrUnavailable,
			Op:     "new_id",
			Detail: "generate random entry identifier",
			Cause:  err,
		}
	}
	return hex.EncodeToString(raw[:]), nil
}

// IsValidID reports whether id is exactly 32 lowercase hexadecimal characters.
func IsValidID(id string) bool {
	return isLowerHexLen(id, EntryIDHexLen)
}

// IsValidTargetDigest reports whether digest is a 64-char lowercase SHA-256 hex digest.
func IsValidTargetDigest(digest string) bool {
	return isLowerHexLen(digest, sha256.Size*2)
}

func isLowerHexLen(s string, want int) bool {
	if len(s) != want {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// Validate checks that r is a well-formed V1 external credential reference.
func (r Ref) Validate() error {
	if r.Version != RefVersion {
		return &Error{
			Kind:   ErrVersionMismatch,
			Op:     "validate_ref",
			Detail: fmt.Sprintf("unsupported reference version %d", r.Version),
		}
	}
	if !r.Backend.SupportsRef() {
		return &Error{
			Kind:    ErrInvalidInput,
			Backend: r.Backend,
			Op:      "validate_ref",
			Detail:  "backend does not support external references",
		}
	}
	if !IsValidID(r.ID) {
		return &Error{
			Kind:    ErrInvalidInput,
			Backend: r.Backend,
			Op:      "validate_ref",
			Detail:  "invalid entry identifier",
		}
	}
	return nil
}

// ValidateForBackend checks that r is valid and belongs to expected.
func (r Ref) ValidateForBackend(expected Backend) error {
	if err := r.Validate(); err != nil {
		return err
	}
	if r.Backend != expected {
		return &Error{
			Kind:    ErrUnsupportedPlatform,
			Backend: r.Backend,
			Op:      "validate_ref",
			Detail:  "reference belongs to a different platform backend",
		}
	}
	return nil
}

// GitHubPATTarget returns the fixed target identifier for GitHub PAT entries.
func GitHubPATTarget() string {
	return GitHubTarget
}

// AITargetDigest computes the target digest for an AI credential from the
// protocol name and canonicalized endpoint URL: sha256(protocol + "\n" + canonicalURL).
func AITargetDigest(protocol, canonicalURL string) (string, error) {
	if protocol == "" || strings.TrimSpace(protocol) != protocol || strings.ContainsAny(protocol, " \t\r\n") {
		return "", &Error{
			Kind:   ErrInvalidInput,
			Op:     "ai_target_digest",
			Detail: "invalid protocol identifier",
		}
	}
	if canonicalURL == "" || strings.TrimSpace(canonicalURL) != canonicalURL || strings.ContainsAny(canonicalURL, "\r\n") {
		return "", &Error{
			Kind:   ErrInvalidInput,
			Op:     "ai_target_digest",
			Detail: "invalid canonical endpoint URL",
		}
	}
	sum := sha256.Sum256([]byte(protocol + "\n" + canonicalURL))
	return hex.EncodeToString(sum[:]), nil
}

// ValidateTarget checks that target matches the expected format for purpose.
func ValidateTarget(purpose Purpose, target string) error {
	if !purpose.Valid() {
		return &Error{
			Kind:   ErrInvalidInput,
			Op:     "validate_target",
			Detail: "unknown credential purpose",
		}
	}
	switch purpose {
	case PurposeGitHubPAT:
		if target != GitHubTarget {
			return &Error{
				Kind:   ErrTargetMismatch,
				Op:     "validate_target",
				Detail: "GitHub PAT target must be github.com",
			}
		}
	case PurposeAIKey:
		if !IsValidTargetDigest(target) {
			return &Error{
				Kind:   ErrTargetMismatch,
				Op:     "validate_target",
				Detail: "AI credential target must be a SHA-256 hex digest",
			}
		}
	}
	return nil
}

// AccountName formats the OS keyring account key from target and entryID.
// The resulting label contains no secret value, repository path, or full URL.
func AccountName(purpose Purpose, target, entryID string) (string, error) {
	if err := ValidateTarget(purpose, target); err != nil {
		return "", err
	}
	if !IsValidID(entryID) {
		return "", &Error{
			Kind:   ErrInvalidInput,
			Op:     "account_name",
			Detail: "invalid entry identifier",
		}
	}
	return target + ":" + entryID, nil
}

// ValidateSecretValue verifies that raw is a non-empty UTF-8 credential value
// containing no whitespace or control characters and within MaxSecretBytes.
// Returned errors never include raw.
func ValidateSecretValue(raw []byte) error {
	if len(raw) == 0 {
		return &Error{Kind: ErrInvalidInput, Op: "validate_secret", Detail: "credential is empty"}
	}
	if len(raw) > MaxSecretBytes {
		return &Error{Kind: ErrInvalidInput, Op: "validate_secret", Detail: "credential exceeds size limit"}
	}
	if !utf8.Valid(raw) {
		return &Error{Kind: ErrInvalidInput, Op: "validate_secret", Detail: "credential is not valid UTF-8"}
	}
	for _, r := range string(raw) {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return &Error{Kind: ErrInvalidInput, Op: "validate_secret", Detail: "credential contains whitespace or control characters"}
		}
	}
	return nil
}

// InteractionPolicy controls whether a store call may trigger OS unlock or
// authorization prompts.
type InteractionPolicy int

const (
	// InteractionNone forbids any interactive prompt (probes, background checks, recovery).
	InteractionNone InteractionPolicy = iota

	// InteractionAllow permits interactive OS unlock/authorization for explicit user actions.
	InteractionAllow
)

// AvailabilityStatus classifies the current state of a credential backend.
type AvailabilityStatus string

const (
	StatusAvailable   AvailabilityStatus = "available"
	StatusNeedsUnlock AvailabilityStatus = "needs_unlock"
	StatusUnavailable AvailabilityStatus = "unavailable"
	StatusUnknown     AvailabilityStatus = "unknown"
)

// Availability reports backend capabilities and current readiness without
// reading secrets, creating entries, or prompting the user.
type Availability struct {
	Status  AvailabilityStatus
	Backend Backend
	UsesRef bool
	Reason  string
}

// StoredItem represents a persisted credential handle stored in config.json.
// Exactly one of Ciphertext (DPAPI) or Ref (Keychain / Secret Service) must be set.
type StoredItem struct {
	Ciphertext string
	Ref        *Ref
}

// Validate ensures exactly one representation is set and ref fields are valid.
func (s StoredItem) Validate() error {
	hasCipher := s.Ciphertext != ""
	hasRef := s.Ref != nil
	if hasCipher && hasRef {
		return &Error{Kind: ErrConflict, Op: "validate_item", Detail: "both ciphertext and external reference are present"}
	}
	if !hasCipher && !hasRef {
		return &Error{Kind: ErrNotFound, Op: "validate_item", Detail: "no stored credential present"}
	}
	if hasRef {
		return s.Ref.Validate()
	}
	return nil
}

// SetRequest carries inputs for Store.Set. Callers should clear Secret once Set returns.
type SetRequest struct {
	Purpose Purpose
	Target  string
	EntryID string
	Secret  []byte
	Policy  InteractionPolicy
}

// Validate verifies request invariants without exposing Secret in errors.
func (r SetRequest) Validate(usesRef bool) error {
	if err := ValidateTarget(r.Purpose, r.Target); err != nil {
		return err
	}
	if usesRef && !IsValidID(r.EntryID) {
		return &Error{Kind: ErrInvalidInput, Op: "set", Detail: "external backend requires a valid entry identifier"}
	}
	return ValidateSecretValue(r.Secret)
}

// GetRequest carries inputs for Store.Get.
type GetRequest struct {
	Purpose Purpose
	Target  string
	Item    StoredItem
	Policy  InteractionPolicy
}

// Validate verifies request invariants before reading from a backend.
func (r GetRequest) Validate() error {
	if err := ValidateTarget(r.Purpose, r.Target); err != nil {
		return err
	}
	return r.Item.Validate()
}

// DeleteRequest carries inputs for Store.Delete.
type DeleteRequest struct {
	Purpose Purpose
	Target  string
	Ref     Ref
	Policy  InteractionPolicy
}

// Validate verifies request invariants before deleting a specific entry version.
func (r DeleteRequest) Validate() error {
	if err := ValidateTarget(r.Purpose, r.Target); err != nil {
		return err
	}
	return r.Ref.Validate()
}

// Sentinel error classifications returned via Error.Kind.
var (
	ErrNotFound            = errors.New("credential not found")
	ErrLocked              = errors.New("credential store is locked")
	ErrDenied              = errors.New("credential access denied")
	ErrCanceled            = errors.New("credential operation canceled")
	ErrTimeout             = errors.New("credential operation timed out")
	ErrCorrupt             = errors.New("credential data is corrupt")
	ErrConflict            = errors.New("credential entries conflict")
	ErrUnavailable         = errors.New("credential store unavailable")
	ErrInvalidInput        = errors.New("invalid credential input")
	ErrUnsupportedPlatform = errors.New("unsupported credential platform or backend")
	ErrVersionMismatch     = errors.New("credential reference version mismatch")
	ErrTargetMismatch      = errors.New("credential target mismatch")
	ErrReadbackMismatch    = errors.New("credential readback mismatch")
	ErrUnknownOutcome      = errors.New("credential write outcome is unknown")
)

// Error is a classified, secret-free error returned by Store and contract helpers.
type Error struct {
	Kind    error
	Backend Backend
	Op      string
	Detail  string
	Cause   error
}

// Error formats a safe error message that never includes credential contents.
func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	var parts []string
	if e.Backend != "" {
		parts = append(parts, string(e.Backend))
	}
	if e.Op != "" {
		parts = append(parts, e.Op)
	}
	kind := e.Kind
	if kind == nil {
		kind = ErrUnavailable
	}
	msg := kind.Error()
	if e.Detail != "" {
		msg = msg + ": " + e.Detail
	}
	if len(parts) > 0 {
		return "secret " + strings.Join(parts, " ") + ": " + msg
	}
	return "secret: " + msg
}

// Unwrap returns Cause so standard error inspection can inspect underlying context errors.
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// Is matches sentinel Kind errors as well as errors wrapped in Cause.
func (e *Error) Is(target error) bool {
	if e == nil || target == nil {
		return false
	}
	if e.Kind == target {
		return true
	}
	return errors.Is(e.Cause, target)
}
