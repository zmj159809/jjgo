// Package ai defines data contracts, endpoint validation, privacy helpers,
// prompt preparation, response cleaning, and HTTP clients for AI commit
// description generation. It depends only on the Go standard library and
// github.com/egoist/mygo/netproxy (no jjgo/internal/* imports).
package ai

import (
	"context"
	"time"
)

const (
	// ProtocolOpenAICompat identifies the OpenAI-compatible Chat Completions protocol.
	ProtocolOpenAICompat = "openai_compat"
	// ProtocolAnthropic identifies the Anthropic Messages protocol.
	ProtocolAnthropic = "anthropic"

	// OpenAIChatCompletionsSuffix is the request path suffix for OpenAI-compatible endpoints.
	OpenAIChatCompletionsSuffix = "/chat/completions"
	// AnthropicMessagesSuffix is the request path suffix for Anthropic Messages endpoints.
	AnthropicMessagesSuffix = "/messages"

	// AnthropicVersion is the required anthropic-version request header value.
	AnthropicVersion = "2023-06-01"
	// AnthropicMaxTokens is the fixed max_tokens parameter sent to Anthropic Messages.
	AnthropicMaxTokens = 512

	// TestProbePrompt is the fixed probe message sent by TestConnection.
	TestProbePrompt = "Reply with OK."

	// RedactedSecretMarker replaces redacted credential assignments and tokens.
	RedactedSecretMarker = "[REDACTED_SECRET]"

	// Prompt budget and limit constants (section 5.1 & 5.4; KiB = 1024 bytes).
	DefaultMaxDiffBytes         = 32 * 1024
	MinMaxDiffBytes             = 16 * 1024
	MaxMaxDiffBytes             = 128 * 1024
	PromptOverheadBytes         = 32 * 1024
	MaxFileSummaryBytes         = 12 * 1024
	MaxPerFileCapBytes          = 8 * 1024
	MinRemainingDiffBytes       = 512
	MaxPatchFiles               = 24
	MaxExistingDescriptionRunes = 1000
	MaxRecentSubjects           = 5
	MaxRecentSubjectRunes       = 120
	MaxOutputRunes              = 2000
	MaxInstructionsRunes        = 2000

	// Request timeout bounds in seconds (aligned with internal/config/ai.go).
	DefaultTimeoutSec = 45
	MinTimeoutSec     = 10
	MaxTimeoutSec     = 180

	// Local collection and HTTP response safety caps.
	MaxResponseBodyBytes = 2 << 20  // 2 MiB
	MaxPatchPrefixBytes  = 64 << 10 // 64 KiB
	MaxSourceFileBytes   = 2 << 20  // 2 MiB
	MaxSourceTotalBytes  = 32 << 20 // 32 MiB
	MaxAPIKeyBytes       = 8192     // aligned with secret.MaxSecretBytes

	// Phase timeout defaults (section 2.3).
	DefaultCredentialTimeout     = 5 * time.Second
	DefaultCredentialAuthTimeout = 60 * time.Second
	DefaultPrepTimeout           = 15 * time.Second
)

// MaxPromptBytes returns the total UTF-8 prompt byte budget for maxDiffBytes
// (MaxDiffBytes + 32 KiB).
func MaxPromptBytes(maxDiffBytes int) int {
	if maxDiffBytes <= 0 {
		maxDiffBytes = DefaultMaxDiffBytes
	}
	return maxDiffBytes + PromptOverheadBytes
}

// PerFileCapBytes returns the per-file diff byte cap: min(8 KiB, MaxDiffBytes / 3).
func PerFileCapBytes(maxDiffBytes int) int {
	if maxDiffBytes <= 0 {
		maxDiffBytes = DefaultMaxDiffBytes
	}
	third := maxDiffBytes / 3
	if third < MaxPerFileCapBytes {
		return third
	}
	return MaxPerFileCapBytes
}

// FileStatus mirrors JJ file change status codes without importing internal/jj.
const (
	FileStatusAdded    = "A"
	FileStatusModified = "M"
	FileStatusDeleted  = "D"
	FileStatusRenamed  = "R"
	FileStatusCopied   = "C"
	FileStatusUnknown  = "?"
)

// ScopeMode describes whether generation covers the whole commit or a subset.
type ScopeMode string

const (
	ScopeAll    ScopeMode = "all"
	ScopeSubset ScopeMode = "subset"
)

// FileSide identifies the old (base) or new (target) side of a changed file.
type FileSide uint8

const (
	FileSideOld FileSide = iota + 1
	FileSideNew
)

// String returns a stable label for s.
func (s FileSide) String() string {
	switch s {
	case FileSideOld:
		return "old"
	case FileSideNew:
		return "new"
	default:
		return "unknown"
	}
}

// Skip reason codes used in FilePlan and omission notices.
const (
	SkipReasonSensitive       = "sensitive"
	SkipReasonBinary          = "binary"
	SkipReasonLockfile        = "lockfile"
	SkipReasonGenerated       = "generated"
	SkipReasonBudget          = "budget"
	SkipReasonMaxFiles        = "max_files"
	SkipReasonSummaryOnly     = "summary_only"
	SkipReasonTruncated       = "truncated"
	SkipReasonPrivacyDegraded = "privacy_degraded"
	SkipReasonPrivacyOmitted  = "privacy_omitted"
	SkipReasonPatchError      = "patch_error"
)

// FilePriority orders patch-reading candidates from highest to lowest importance.
type FilePriority int

const (
	PrioritySource FilePriority = iota
	PriorityConfig
	PriorityTest
	PriorityDocs
)

// String returns a stable label for p.
func (p FilePriority) String() string {
	switch p {
	case PrioritySource:
		return "source"
	case PriorityConfig:
		return "config"
	case PriorityTest:
		return "test"
	case PriorityDocs:
		return "docs"
	default:
		return "unknown"
	}
}

// FileInput describes a single scoped file change mapped from internal/jj.
type FileInput struct {
	Path       string
	OldPath    string
	Status     string
	Added      int
	Deleted    int
	StatKnown  bool
	StatApprox bool
	Binary     bool
	Partial    bool
}

// PatchLine records a diff line with optional 1-based old/new file line numbers
// used for local private-key interval verification.
type PatchLine struct {
	Text    string
	OldLine int
	NewLine int
}

// PatchHunk holds a structured subset of diff lines for a single hunk.
type PatchHunk struct {
	OldStart int
	OldLines int
	NewStart int
	NewLines int
	Lines    []PatchLine
}

// PatchData carries the bounded patch content returned by a PatchReader.
type PatchData struct {
	Path      string
	Patch     string
	Hunks     []PatchHunk
	Partial   bool
	Binary    bool
	Truncated bool
	SizeBytes int
}

// SourceSideData carries the bounded raw content of one side of a file for
// local private-key boundary checking. Data must never be included in prompts,
// previews, logs, or errors.
type SourceSideData struct {
	Path              string
	Data              []byte
	SizeBytes         int
	Truncated         bool
	Missing           bool
	BaselineAmbiguous bool
	BudgetExceeded    bool
}

// PatchReader fetches a bounded patch for file (whole-file prefix or verified
// partial patch). Callbacks must respect ctx cancellation and maxBytes.
type PatchReader func(ctx context.Context, file FileInput, maxBytes int64) (PatchData, error)

// SourceReader fetches one side of file at the same snapshot opID for local
// private-key interval checking.
type SourceReader func(ctx context.Context, file FileInput, side FileSide) (SourceSideData, error)

// FilePlan records filtering, prioritization, and patch-read decisions for a file.
type FilePlan struct {
	File            FileInput
	Index           int
	Priority        FilePriority
	SkipReason      string
	ShouldReadPatch bool
	AnonymousOnly   bool
}

// PrepStats tracks local preparation counts independently of model output.
type PrepStats struct {
	TotalFiles                       int
	IncludedSummaryFiles             int
	OmittedSummaryFiles              int
	IncludedPatchFiles               int
	OmittedPatchBudgetFiles          int
	OmittedPatchLimitFiles           int
	TruncatedPatchFiles              int
	SkippedSensitiveFiles            int
	SkippedBinaryFiles               int
	SkippedLockFiles                 int
	SkippedGeneratedFiles            int
	DegradedPrivacyFiles             int
	OmittedPrivacyFiles              int
	PatchErrorFiles                  int
	RedactedCount                    int
	PrivateKeyLinesRemoved           int
	IncludedRecentSubjects           int
	OmittedRecentSubjects            int
	RecentSubjectsOmittedReason      string
	IncludedExistingDescription      bool
	ExistingDescriptionTruncated     bool
	ExistingDescriptionOmittedReason string
	InstructionsTruncated            bool
	SummaryOnly                      bool
	PromptBytes                      int
	DiffBytes                        int
	FileSummaryBytes                 int
}

// SkippedTotal returns the sum of files skipped by sensitivity or file type.
func (s PrepStats) SkippedTotal() int {
	return s.SkippedSensitiveFiles + s.SkippedBinaryFiles + s.SkippedLockFiles + s.SkippedGeneratedFiles
}

// HasAnyRedaction reports whether any secret token, assignment, or private-key
// line was removed during preparation.
func (s PrepStats) HasAnyRedaction() bool {
	return s.RedactedCount > 0 || s.PrivateKeyLinesRemoved > 0
}

// PrepareInput supplies all scoped, read-only data required to assemble a
// sanitized and budgeted GenerateRequest.
type PrepareInput struct {
	Scope                            ScopeMode
	Files                            []FileInput
	ExistingDescription              string
	ExistingDescriptionOmittedReason string
	RecentSubjects                   []string
	RecentSubjectsOmittedReason      string
	Instructions                     string
	Language                         string
	MaxDiffBytes                     int
	RedactSecrets                    bool
	CurrentAPIKey                    string
	PatchReader                      PatchReader
	SourceReader                     SourceReader
}

// GenerateRequest holds the final sanitized prompt and frozen non-secret model
// configuration shared between preview and request execution.
type GenerateRequest struct {
	Protocol     string
	Endpoint     string
	Model        string
	System       string
	User         string
	MaxDiffBytes int
	Stats        PrepStats
}

// GenerateResponse contains a validated, cleaned commit description draft and
// the local preparation statistics that produced the prompt.
type GenerateResponse struct {
	Description string
	Model       string
	Latency     time.Duration
	Stats       PrepStats
}

// TestConnectionResult reports a successful connectivity probe without raw
// response bodies or credentials.
type TestConnectionResult struct {
	Endpoint string
	Model    string
	Latency  time.Duration
}

// Provider executes non-streaming description generation and connectivity probes
// against a single configured AI endpoint.
type Provider interface {
	GenerateDescription(ctx context.Context, req GenerateRequest) (GenerateResponse, error)
	TestConnection(ctx context.Context) (TestConnectionResult, error)
}
