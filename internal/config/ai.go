package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	AIProtocolOpenAICompat = "openai_compat"
	AIProtocolAnthropic    = "anthropic"

	AICredentialSourceSession = "session"
	AICredentialSourceEnv     = "env"
	AICredentialSourceStore   = "store"
	AICredentialSourceNone    = "none"

	DefaultAIMaxDiffBytes  = 32 * 1024
	MinAIMaxDiffBytes      = 16 * 1024
	MaxAIMaxDiffBytes      = 128 * 1024
	DefaultAITimeoutSec    = 45
	MinAITimeoutSec        = 10
	MaxAITimeoutSec        = 180
	MaxAIInstructionsRunes = 2000

	SecretRefVersionV1    = 1
	SecretBackendKeychain = "keychain"
	SecretBackendSecretSv = "secret_service"
	SecretPurposeGitHub   = "jjgo.github.pat.v1"
	SecretPurposeAI       = "jjgo.ai.key.v1"
	SecretGitHubTarget    = "github.com"
)

var aiEnvVarPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// SecretRef references an entry stored in an external OS credential store
// (macOS Keychain or Linux Secret Service). It contains no secret material.
type SecretRef struct {
	Version int    `json:"version"`
	Backend string `json:"backend"`
	ID      string `json:"id"`
}

// Validate checks that r conforms to V1 external reference rules.
func (r SecretRef) Validate() error {
	if r.Version != SecretRefVersionV1 {
		return fmt.Errorf("unsupported secret ref version %d", r.Version)
	}
	if !isRefBackend(r.Backend) {
		return fmt.Errorf("unsupported secret ref backend %q", r.Backend)
	}
	if !isLowerHexOfLen(r.ID, 32) {
		return errors.New("invalid secret ref id")
	}
	return nil
}

// Clone returns a copy of r (or nil if r is nil).
func (r *SecretRef) Clone() *SecretRef {
	if r == nil {
		return nil
	}
	cp := *r
	return &cp
}

// Equal reports whether two optional SecretRef pointers hold identical values.
func (r *SecretRef) Equal(other *SecretRef) bool {
	if r == nil || other == nil {
		return r == other
	}
	return *r == *other
}

// PendingSecretCleanup tracks an external credential entry awaiting deletion or
// recovery verification. It stores no secret value, repo path, or endpoint URL.
type PendingSecretCleanup struct {
	Backend string `json:"backend"`
	Purpose string `json:"purpose"`
	Target  string `json:"target"`
	ID      string `json:"id"`
}

// Validate checks that e is a well-formed cleanup record.
func (e PendingSecretCleanup) Validate() error {
	if !isRefBackend(e.Backend) {
		return fmt.Errorf("unsupported cleanup backend %q", e.Backend)
	}
	switch e.Purpose {
	case SecretPurposeGitHub:
		if e.Target != SecretGitHubTarget {
			return errors.New("invalid GitHub cleanup target")
		}
	case SecretPurposeAI:
		if !isLowerHexOfLen(e.Target, sha256.Size*2) {
			return errors.New("invalid AI cleanup target digest")
		}
	default:
		return fmt.Errorf("unsupported cleanup purpose %q", e.Purpose)
	}
	if !isLowerHexOfLen(e.ID, 32) {
		return errors.New("invalid cleanup entry id")
	}
	return nil
}

// AIConfig stores non-secret AI commit description preferences and credential
// metadata under the "ai" object in config.json.
type AIConfig struct {
	Enabled                    bool       `json:"enabled"`
	Protocol                   string     `json:"protocol"`
	BaseURL                    string     `json:"base_url,omitempty"`
	Model                      string     `json:"model,omitempty"`
	CredentialSource           string     `json:"credential_source,omitempty"`
	CredentialTarget           string     `json:"credential_target,omitempty"`
	APIKeyEnvVar               string     `json:"api_key_env_var,omitempty"`
	EncryptedAPIKey            string     `json:"encrypted_api_key,omitempty"`
	CredentialRef              *SecretRef `json:"credential_ref,omitempty"`
	Instructions               string     `json:"instructions,omitempty"`
	MaxDiffBytes               int        `json:"max_diff_bytes"`
	TimeoutSec                 int        `json:"timeout_sec"`
	RedactSecrets              *bool      `json:"redact_secrets,omitempty"`
	IncludeRecentSubjects      *bool      `json:"include_recent_subjects,omitempty"`
	IncludeExistingDescription *bool      `json:"include_existing_description,omitempty"`
}

// DefaultAIConfig returns the V1 default AI configuration.
func DefaultAIConfig() AIConfig {
	return AIConfig{
		Enabled:                    false,
		Protocol:                   AIProtocolOpenAICompat,
		MaxDiffBytes:               DefaultAIMaxDiffBytes,
		TimeoutSec:                 DefaultAITimeoutSec,
		RedactSecrets:              boolPtr(true),
		IncludeRecentSubjects:      boolPtr(false),
		IncludeExistingDescription: boolPtr(false),
	}
}

// EffectiveRedactSecrets returns the effective value of RedactSecrets (default true).
func (c AIConfig) EffectiveRedactSecrets() bool {
	if c.RedactSecrets == nil {
		return true
	}
	return *c.RedactSecrets
}

// EffectiveIncludeRecentSubjects returns the effective value (default false).
func (c AIConfig) EffectiveIncludeRecentSubjects() bool {
	if c.IncludeRecentSubjects == nil {
		return false
	}
	return *c.IncludeRecentSubjects
}

// EffectiveIncludeExistingDescription returns the effective value (default false).
func (c AIConfig) EffectiveIncludeExistingDescription() bool {
	if c.IncludeExistingDescription == nil {
		return false
	}
	return *c.IncludeExistingDescription
}

// Clone returns a deep copy of AIConfig.
func (c AIConfig) Clone() AIConfig {
	cp := c
	cp.CredentialRef = c.CredentialRef.Clone()
	cp.RedactSecrets = cloneBoolPtr(c.RedactSecrets)
	cp.IncludeRecentSubjects = cloneBoolPtr(c.IncludeRecentSubjects)
	cp.IncludeExistingDescription = cloneBoolPtr(c.IncludeExistingDescription)
	return cp
}

// Equal compares two AIConfig values including optional bool distinction.
func (c AIConfig) Equal(other AIConfig) bool {
	return c.Enabled == other.Enabled &&
		c.Protocol == other.Protocol &&
		c.BaseURL == other.BaseURL &&
		c.Model == other.Model &&
		c.CredentialSource == other.CredentialSource &&
		c.CredentialTarget == other.CredentialTarget &&
		c.APIKeyEnvVar == other.APIKeyEnvVar &&
		c.EncryptedAPIKey == other.EncryptedAPIKey &&
		c.CredentialRef.Equal(other.CredentialRef) &&
		c.Instructions == other.Instructions &&
		c.MaxDiffBytes == other.MaxDiffBytes &&
		c.TimeoutSec == other.TimeoutSec &&
		equalBoolPtr(c.RedactSecrets, other.RedactSecrets) &&
		equalBoolPtr(c.IncludeRecentSubjects, other.IncludeRecentSubjects) &&
		equalBoolPtr(c.IncludeExistingDescription, other.IncludeExistingDescription)
}

// applyDefaults fills omitted defaults and clamps numeric ranges without
// erasing credential fields, refs, or invalid protocol values needed for
// conflict/migration reporting.
func (c *AIConfig) applyDefaults() {
	trimmedProto := strings.TrimSpace(c.Protocol)
	if trimmedProto == "" {
		c.Protocol = AIProtocolOpenAICompat
	} else {
		lower := strings.ToLower(trimmedProto)
		if lower == AIProtocolOpenAICompat || lower == AIProtocolAnthropic {
			c.Protocol = lower
		} else {
			c.Protocol = trimmedProto
		}
	}
	if c.MaxDiffBytes <= 0 {
		c.MaxDiffBytes = DefaultAIMaxDiffBytes
	} else if c.MaxDiffBytes < MinAIMaxDiffBytes {
		c.MaxDiffBytes = MinAIMaxDiffBytes
	} else if c.MaxDiffBytes > MaxAIMaxDiffBytes {
		c.MaxDiffBytes = MaxAIMaxDiffBytes
	}
	if c.TimeoutSec <= 0 {
		c.TimeoutSec = DefaultAITimeoutSec
	} else if c.TimeoutSec < MinAITimeoutSec {
		c.TimeoutSec = MinAITimeoutSec
	} else if c.TimeoutSec > MaxAITimeoutSec {
		c.TimeoutSec = MaxAITimeoutSec
	}
	if c.RedactSecrets == nil {
		c.RedactSecrets = boolPtr(true)
	}
	if c.IncludeRecentSubjects == nil {
		c.IncludeRecentSubjects = boolPtr(false)
	}
	if c.IncludeExistingDescription == nil {
		c.IncludeExistingDescription = boolPtr(false)
	}
}

// Validate checks AIConfig schema constraints before saving user edits.
func (c AIConfig) Validate() error {
	switch c.Protocol {
	case AIProtocolOpenAICompat, AIProtocolAnthropic:
	default:
		return fmt.Errorf("unsupported AI protocol %q", c.Protocol)
	}
	switch c.CredentialSource {
	case "", AICredentialSourceSession, AICredentialSourceEnv, AICredentialSourceStore, AICredentialSourceNone:
	default:
		return fmt.Errorf("unsupported AI credential source %q", c.CredentialSource)
	}
	if c.APIKeyEnvVar != "" && !aiEnvVarPattern.MatchString(c.APIKeyEnvVar) {
		return errors.New("invalid AI API key environment variable name")
	}
	if c.EncryptedAPIKey != "" && c.CredentialRef != nil {
		return ErrSecretConflict
	}
	if c.CredentialRef != nil {
		if err := c.CredentialRef.Validate(); err != nil {
			return err
		}
	}
	if utf8.RuneCountInString(c.Instructions) > MaxAIInstructionsRunes {
		return fmt.Errorf("AI instructions exceed %d characters", MaxAIInstructionsRunes)
	}
	if c.MaxDiffBytes < MinAIMaxDiffBytes || c.MaxDiffBytes > MaxAIMaxDiffBytes {
		return fmt.Errorf("AI max_diff_bytes must be between %d and %d", MinAIMaxDiffBytes, MaxAIMaxDiffBytes)
	}
	if c.TimeoutSec < MinAITimeoutSec || c.TimeoutSec > MaxAITimeoutSec {
		return fmt.Errorf("AI timeout_sec must be between %d and %d", MinAITimeoutSec, MaxAITimeoutSec)
	}
	return nil
}

// AIConfigChanged reports whether any AI configuration field differs between a and b.
func AIConfigChanged(a, b Config) bool {
	return a.AIProfileID != b.AIProfileID || !a.EffectiveAI().Equal(b.EffectiveAI())
}

// Clone returns a deep copy of c so background writers never alias live UI state.
func (c Config) Clone() Config {
	cp := c
	if c.Projects != nil {
		cp.Projects = make([]ProjectEntry, len(c.Projects))
		for i, p := range c.Projects {
			p.RevsetFavorites = slices.Clone(p.RevsetFavorites)
			p.SplitRatios = maps.Clone(p.SplitRatios)
			cp.Projects[i] = p
		}
	}
	cp.OpenProjectIDs = slices.Clone(c.OpenProjectIDs)
	cp.SelfEmailAliases = slices.Clone(c.SelfEmailAliases)
	cp.GitHubPATRef = c.GitHubPATRef.Clone()
	cp.PendingSecretCleanup = slices.Clone(c.PendingSecretCleanup)
	cp.AI = c.AI.Clone()
	cp.AIProfiles = maps.Clone(c.AIProfiles)
	for id, profile := range cp.AIProfiles {
		profile.CredentialRef = profile.CredentialRef.Clone()
		cp.AIProfiles[id] = profile
	}
	return cp
}

// RejectPlaintextSecrets returns ErrPlaintextSecret if any non-empty sensitive
// value appears in marshaled (raw or JSON-escaped) without leaking the value.
func RejectPlaintextSecrets(marshaled []byte, secrets []string) error {
	for _, sec := range secrets {
		if sec == "" {
			continue
		}
		if bytes.Contains(marshaled, []byte(sec)) {
			return ErrPlaintextSecret
		}
		encoded, err := json.Marshal(sec)
		if err == nil && len(encoded) >= 2 {
			inner := encoded[1 : len(encoded)-1]
			if len(inner) > 0 && bytes.Contains(marshaled, inner) {
				return ErrPlaintextSecret
			}
		}
	}
	return nil
}

// HasPendingCleanup reports whether entry is already recorded in c.PendingSecretCleanup.
func (c Config) HasPendingCleanup(entry PendingSecretCleanup) bool {
	return slices.Contains(c.PendingSecretCleanup, entry)
}

// AddPendingCleanup appends entry if not already present.
func (c *Config) AddPendingCleanup(entry PendingSecretCleanup) bool {
	if c.HasPendingCleanup(entry) {
		return false
	}
	c.PendingSecretCleanup = append(c.PendingSecretCleanup, entry)
	return true
}

// RemovePendingCleanup removes entry if present.
func (c *Config) RemovePendingCleanup(entry PendingSecretCleanup) bool {
	idx := slices.Index(c.PendingSecretCleanup, entry)
	if idx < 0 {
		return false
	}
	c.PendingSecretCleanup = slices.Delete(c.PendingSecretCleanup, idx, idx+1)
	if len(c.PendingSecretCleanup) == 0 {
		c.PendingSecretCleanup = nil
	}
	return true
}

// IsActiveSecretEntry reports whether entry's ID is currently referenced by
// either GitHubPATRef or AI.CredentialRef on the same backend.
func (c Config) IsActiveSecretEntry(entry PendingSecretCleanup) bool {
	if c.GitHubPATRef != nil && c.GitHubPATRef.Backend == entry.Backend && c.GitHubPATRef.ID == entry.ID {
		return true
	}
	if c.AI.CredentialRef != nil && c.AI.CredentialRef.Backend == entry.Backend && c.AI.CredentialRef.ID == entry.ID {
		return true
	}
	for _, profile := range c.AIProfiles {
		if ref := profile.CredentialRef; ref != nil && ref.Backend == entry.Backend && ref.ID == entry.ID {
			return true
		}
	}
	return false
}

func boolPtr(v bool) *bool { return &v }

func cloneBoolPtr(p *bool) *bool {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func equalBoolPtr(a, b *bool) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func isRefBackend(b string) bool {
	return b == SecretBackendKeychain || b == SecretBackendSecretSv
}

func isLowerHexOfLen(s string, want int) bool {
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
