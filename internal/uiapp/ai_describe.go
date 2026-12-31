package uiapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"jjgo/internal/ai"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/secret"
)

// 分阶段超时预算（规格 2.3）：
//   - 凭据无交互探测/读取：5s
//   - 凭据交互授权：60s
//   - 变更采集与提示词准备：15s
//   - HTTP 请求：取 cfg.TimeoutSec 并限制在 [MinTimeoutSec, MaxTimeoutSec]
//
// 预览停留不消耗任何后台上下文预算。
const (
	aiCredReadTimeout = ai.DefaultCredentialTimeout
	aiCredAuthTimeout = ai.DefaultCredentialAuthTimeout
	aiPrepTimeout     = ai.DefaultPrepTimeout
)

var aiEnvVarNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// --- internal/ai 规范化与元数据便捷封装（供 T5/T6/T7 统一复用） ---

func aiPresets() []ai.Preset {
	return ai.Presets()
}

func aiKeylessAllowed(protocol, rawURL string) bool {
	return ai.ProtocolAllowsKeyless(protocol, rawURL)
}

func aiTestProbePrompt() string {
	return ai.TestProbePrompt
}

func aiCleanDraftDescription(raw, apiKey string) (string, error) {
	return ai.CleanDescription(raw, apiKey)
}

// aiTargetInfo 描述经过规范化的单个 AI 请求目标及其凭据归属摘要。
type aiTargetInfo struct {
	Protocol     string
	CanonicalURL string
	EndpointHost string
	Target       string // protocol + "\n" + canonicalURL
	TargetDigest string // sha256(protocol + "\n" + canonicalURL) 小写 hex
	Loopback     bool
}

func resolveAITarget(protocol, rawURL string) (aiTargetInfo, error) {
	canonical, err := ai.CanonicalizeEndpoint(protocol, rawURL)
	if err != nil {
		return aiTargetInfo{}, err
	}
	digest, err := ai.CredentialTargetDigest(protocol, rawURL)
	if err != nil {
		return aiTargetInfo{}, err
	}
	return aiTargetInfo{
		Protocol:     protocol,
		CanonicalURL: canonical,
		EndpointHost: ai.EndpointHost(canonical),
		Target:       protocol + "\n" + canonical,
		TargetDigest: digest,
		Loopback:     ai.IsLoopback(canonical),
	}, nil
}

// --- 分阶段超时辅助函数 ---

func aiEffectiveTimeoutSec(timeoutSec int) int {
	if timeoutSec <= 0 {
		return ai.DefaultTimeoutSec
	}
	if timeoutSec < ai.MinTimeoutSec {
		return ai.MinTimeoutSec
	}
	if timeoutSec > ai.MaxTimeoutSec {
		return ai.MaxTimeoutSec
	}
	return timeoutSec
}

func withAICredentialTimeout(parent context.Context, policy secret.InteractionPolicy) (context.Context, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	timeout := aiCredReadTimeout
	if policy == secret.InteractionAllow {
		timeout = aiCredAuthTimeout
	}
	return context.WithTimeout(parent, timeout)
}

func withAIPrepTimeout(parent context.Context) (context.Context, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	return context.WithTimeout(parent, aiPrepTimeout)
}

func withAIRequestTimeout(parent context.Context, timeoutSec int) (context.Context, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	return context.WithTimeout(parent, time.Duration(aiEffectiveTimeoutSec(timeoutSec))*time.Second)
}

// --- 5 态凭据状态分类（GitHub 与 AI 共用） ---

// secretCredentialStatus 定义统一的系统凭据存储五态。
type secretCredentialStatus uint8

const (
	secretCredNotSaved secretCredentialStatus = iota
	secretCredSaved
	secretCredNeedsUnlock
	secretCredUnavailable
	secretCredPendingCleanup
)

// secretCredentialState 保存统一五态分类结果及附加诊断标志，不包含任何凭据内容。
type secretCredentialState struct {
	Status              secretCredentialStatus
	Backend             secret.Backend
	StoreStatus         secret.AvailabilityStatus
	HasStoredItem       bool
	OtherPlatform       bool
	Corrupted           bool
	TargetMismatch      bool
	PendingCleanupCount int
	DetailKey           string
}

func (s secretCredentialState) label(tr *i18n.Translator) string {
	switch s.Status {
	case secretCredSaved:
		if s.Backend != "" {
			return tr.Tf("secret.status.saved_backend", secretBackendLabel(tr, s.Backend))
		}
		return tr.T("secret.status.saved")
	case secretCredNeedsUnlock:
		return tr.T("secret.status.locked")
	case secretCredUnavailable:
		return tr.T("secret.status.unavailable")
	case secretCredPendingCleanup:
		return tr.T("secret.status.pending_cleanup")
	default:
		return tr.T("secret.status.not_saved")
	}
}

func secretBackendLabel(tr *i18n.Translator, backend secret.Backend) string {
	switch backend {
	case secret.BackendDPAPI:
		return tr.T("secret.backend.dpapi")
	case secret.BackendKeychain:
		return tr.T("secret.backend.keychain")
	case secret.BackendSecretService:
		return tr.T("secret.backend.secret_service")
	default:
		return tr.T("secret.backend.unknown")
	}
}

func countPendingCleanups(pending []config.PendingSecretCleanup, purpose secret.Purpose, target string) int {
	n := 0
	for _, entry := range pending {
		if entry.Purpose != string(purpose) {
			continue
		}
		if target != "" && entry.Target != target {
			continue
		}
		n++
	}
	return n
}

// classifySecretCredentialState 将存储可用性、配置引用、待清理记录与可选探测错误
// 归类为统一五态：未保存 / 已保存 / 需解锁 / 服务不可用 / 待清理。
// 该函数绝不读取凭据明文，也不会触发任何交互授权。
func classifySecretCredentialState(
	avail secret.Availability,
	ciphertext string,
	ref *config.SecretRef,
	pending []config.PendingSecretCleanup,
	purpose secret.Purpose,
	target string,
	probeErr error,
) secretCredentialState {
	pendingCount := countPendingCleanups(pending, purpose, target)
	hasCipher := ciphertext != ""
	hasRef := ref != nil
	hasActive := hasCipher || hasRef

	st := secretCredentialState{
		Backend:             avail.Backend,
		StoreStatus:         avail.Status,
		HasStoredItem:       hasActive,
		PendingCleanupCount: pendingCount,
	}

	if hasCipher && hasRef {
		st.Status = secretCredUnavailable
		st.Corrupted = true
		st.DetailKey = "secret.status.corrupted"
		return st
	}

	if hasRef {
		if err := ref.Validate(); err != nil {
			st.Status = secretCredUnavailable
			st.Corrupted = true
			st.DetailKey = "secret.status.corrupted"
			return st
		}
		st.Backend = secret.Backend(ref.Backend)
		if avail.Backend != "" && ref.Backend != string(avail.Backend) {
			st.Status = secretCredUnavailable
			st.OtherPlatform = true
			st.DetailKey = "secret.status.other_platform"
			return st
		}
	} else if hasCipher {
		st.Backend = secret.BackendDPAPI
		if avail.Backend != "" && avail.UsesRef {
			st.Status = secretCredUnavailable
			st.OtherPlatform = true
			st.DetailKey = "secret.status.other_platform"
			return st
		}
	}

	if probeErr != nil {
		switch {
		case errors.Is(probeErr, secret.ErrLocked), errors.Is(probeErr, secret.ErrDenied):
			st.Status = secretCredNeedsUnlock
			return st
		case errors.Is(probeErr, secret.ErrCorrupt), errors.Is(probeErr, secret.ErrConflict), errors.Is(probeErr, secret.ErrVersionMismatch):
			st.Status = secretCredUnavailable
			st.Corrupted = true
			st.DetailKey = "secret.status.corrupted"
			return st
		case errors.Is(probeErr, secret.ErrUnsupportedPlatform):
			st.Status = secretCredUnavailable
			st.OtherPlatform = true
			st.DetailKey = "secret.status.other_platform"
			return st
		case errors.Is(probeErr, secret.ErrUnavailable):
			st.Status = secretCredUnavailable
			return st
		case errors.Is(probeErr, secret.ErrNotFound):
			if pendingCount > 0 {
				st.Status = secretCredPendingCleanup
				st.DetailKey = "secret.status.stopped_pending_cleanup"
			} else {
				st.Status = secretCredNotSaved
			}
			return st
		}
	}

	if !hasActive {
		if pendingCount > 0 {
			st.Status = secretCredPendingCleanup
			st.DetailKey = "secret.status.stopped_pending_cleanup"
			return st
		}
		if avail.Status == secret.StatusUnavailable {
			st.Status = secretCredUnavailable
			return st
		}
		st.Status = secretCredNotSaved
		return st
	}

	switch avail.Status {
	case secret.StatusNeedsUnlock:
		st.Status = secretCredNeedsUnlock
	case secret.StatusUnavailable, secret.StatusUnknown:
		st.Status = secretCredUnavailable
	case secret.StatusAvailable:
		st.Status = secretCredSaved
	default:
		st.Status = secretCredUnavailable
	}
	return st
}

// probeSecretCredentialState 使用无交互策略（5s 超时）探测后端可用性并分类五态。
// 它不会调用 store.Get 读取秘密明文，也不会弹出系统授权框。
func probeSecretCredentialState(
	ctx context.Context,
	store secret.Store,
	ciphertext string,
	ref *config.SecretRef,
	pending []config.PendingSecretCleanup,
	purpose secret.Purpose,
	target string,
) secretCredentialState {
	probeCtx, cancel := withAICredentialTimeout(ctx, secret.InteractionNone)
	defer cancel()

	var avail secret.Availability
	if store == nil {
		avail = secret.Availability{Status: secret.StatusUnavailable}
	} else {
		avail = store.Available(probeCtx, secret.InteractionNone)
	}
	return classifySecretCredentialState(avail, ciphertext, ref, pending, purpose, target, nil)
}

func probeGitHubSecretState(ctx context.Context, store secret.Store, cfg config.Config) secretCredentialState {
	return probeSecretCredentialState(
		ctx,
		store,
		cfg.EncryptedGitHubPAT,
		cfg.GitHubPATRef,
		cfg.PendingSecretCleanup,
		secret.PurposeGitHubPAT,
		config.SecretGitHubTarget,
	)
}

func probeAISecretState(ctx context.Context, store secret.Store, cfg config.Config) secretCredentialState {
	targetDigest := ""
	targetMismatch := false
	if target, err := resolveAITarget(cfg.AI.Protocol, cfg.AI.BaseURL); err == nil {
		targetDigest = target.TargetDigest
		if cfg.AI.CredentialTarget != "" && !ai.MatchesCredentialTarget(cfg.AI.CredentialTarget, cfg.AI.Protocol, cfg.AI.BaseURL) {
			targetMismatch = true
		}
	}
	st := probeSecretCredentialState(
		ctx,
		store,
		cfg.AI.EncryptedAPIKey,
		cfg.AI.CredentialRef,
		cfg.PendingSecretCleanup,
		secret.PurposeAIKey,
		targetDigest,
	)
	if targetMismatch {
		st.TargetMismatch = true
	}
	return st
}

// --- 会话凭据与严格单源凭据解析（规格 4.2 / 4.4） ---

// aiSessionCredential 仅在内存中保存会话级 API Key，并与唯一规范目标绑定。
type aiSessionCredential struct {
	Protocol     string
	CanonicalURL string
	TargetDigest string
	APIKey       string
}

func (s *aiSessionCredential) set(protocol, rawURL, apiKey string) error {
	target, err := resolveAITarget(protocol, rawURL)
	if err != nil {
		return err
	}
	if err := ai.ValidateAPIKey(apiKey); err != nil {
		return err
	}
	s.Protocol = target.Protocol
	s.CanonicalURL = target.CanonicalURL
	s.TargetDigest = target.TargetDigest
	s.APIKey = apiKey
	return nil
}

func (s *aiSessionCredential) match(protocol, rawURL string) (string, error) {
	if s == nil || s.APIKey == "" {
		return "", ai.NewError(ai.ErrMissingAPIKey, "credential", "session API key is not set")
	}
	target, err := resolveAITarget(protocol, rawURL)
	if err != nil {
		return "", err
	}
	if s.TargetDigest != target.TargetDigest || s.Protocol != target.Protocol || s.CanonicalURL != target.CanonicalURL {
		return "", ai.NewError(ai.ErrTargetMismatch, "credential", "session API key belongs to a different target")
	}
	if err := ai.ValidateAPIKey(s.APIKey); err != nil {
		return "", err
	}
	return s.APIKey, nil
}

func (s *aiSessionCredential) clear() {
	if s == nil {
		return
	}
	s.Protocol = ""
	s.CanonicalURL = ""
	s.TargetDigest = ""
	s.APIKey = ""
}

type aiCredentialResolveOptions struct {
	Policy    secret.InteractionPolicy
	LookupEnv func(string) (string, bool)
}

type aiResolvedCredential struct {
	Source       string
	Protocol     string
	CanonicalURL string
	EndpointHost string
	TargetDigest string
	APIKey       string
	AllowKeyless bool
}

// resolveAICredential 严格按唯一 CredentialSource（session / env / store / none）
// 解析凭据。目标不匹配、缺失或读取失败时立即在本地阻断，绝不跨源或回退其他 Key。
func resolveAICredential(
	ctx context.Context,
	cfg config.AIConfig,
	session *aiSessionCredential,
	store secret.Store,
	opts aiCredentialResolveOptions,
) (aiResolvedCredential, error) {
	target, err := resolveAITarget(cfg.Protocol, cfg.BaseURL)
	if err != nil {
		return aiResolvedCredential{}, err
	}
	base := aiResolvedCredential{
		Source:       cfg.CredentialSource,
		Protocol:     target.Protocol,
		CanonicalURL: target.CanonicalURL,
		EndpointHost: target.EndpointHost,
		TargetDigest: target.TargetDigest,
	}

	switch cfg.CredentialSource {
	case config.AICredentialSourceNone:
		if !ai.ProtocolAllowsKeyless(cfg.Protocol, cfg.BaseURL) {
			return aiResolvedCredential{}, ai.NewError(ai.ErrInvalidConfig, "credential", "keyless mode requires a strict loopback endpoint")
		}
		base.AllowKeyless = true
		return base, nil

	case config.AICredentialSourceSession:
		if cfg.CredentialTarget != "" && !ai.MatchesCredentialTarget(cfg.CredentialTarget, cfg.Protocol, cfg.BaseURL) {
			return aiResolvedCredential{}, ai.NewError(ai.ErrTargetMismatch, "credential", "configured credential target does not match endpoint")
		}
		key, err := session.match(cfg.Protocol, cfg.BaseURL)
		if err != nil {
			return aiResolvedCredential{}, err
		}
		base.APIKey = key
		return base, nil

	case config.AICredentialSourceEnv:
		if cfg.CredentialTarget != "" && !ai.MatchesCredentialTarget(cfg.CredentialTarget, cfg.Protocol, cfg.BaseURL) {
			return aiResolvedCredential{}, ai.NewError(ai.ErrTargetMismatch, "credential", "configured credential target does not match endpoint")
		}
		envName := strings.TrimSpace(cfg.APIKeyEnvVar)
		if envName == "" || !aiEnvVarNameRe.MatchString(envName) {
			return aiResolvedCredential{}, ai.NewError(ai.ErrInvalidConfig, "credential", "invalid environment variable name")
		}
		lookup := opts.LookupEnv
		if lookup == nil {
			lookup = os.LookupEnv
		}
		val, ok := lookup(envName)
		if !ok || val == "" {
			return aiResolvedCredential{}, ai.NewError(ai.ErrMissingAPIKey, "credential", "configured environment variable is empty or unset")
		}
		if err := ai.ValidateAPIKey(val); err != nil {
			return aiResolvedCredential{}, err
		}
		base.APIKey = val
		return base, nil

	case config.AICredentialSourceStore:
		if cfg.CredentialTarget == "" || !ai.MatchesCredentialTarget(cfg.CredentialTarget, cfg.Protocol, cfg.BaseURL) {
			return aiResolvedCredential{}, ai.NewError(ai.ErrTargetMismatch, "credential", "stored credential target does not match endpoint")
		}
		hasCipher := cfg.EncryptedAPIKey != ""
		hasRef := cfg.CredentialRef != nil
		if hasCipher && hasRef {
			return aiResolvedCredential{}, config.ErrSecretConflict
		}
		if !hasCipher && !hasRef {
			return aiResolvedCredential{}, ai.NewError(ai.ErrMissingAPIKey, "credential", "no stored credential entry is configured")
		}
		if store == nil {
			return aiResolvedCredential{}, &secret.Error{Kind: secret.ErrUnavailable, Op: "get", Detail: "credential store is nil"}
		}

		var item secret.StoredItem
		if hasCipher {
			item.Ciphertext = cfg.EncryptedAPIKey
		} else {
			if err := cfg.CredentialRef.Validate(); err != nil {
				return aiResolvedCredential{}, &secret.Error{Kind: secret.ErrCorrupt, Op: "get", Detail: "invalid stored reference", Cause: err}
			}
			item.Ref = &secret.Ref{
				Version: cfg.CredentialRef.Version,
				Backend: secret.Backend(cfg.CredentialRef.Backend),
				ID:      cfg.CredentialRef.ID,
			}
		}

		availCtx, availCancel := withAICredentialTimeout(ctx, secret.InteractionNone)
		avail := store.Available(availCtx, secret.InteractionNone)
		availCancel()
		if avail.Status == secret.StatusUnavailable {
			return aiResolvedCredential{}, &secret.Error{
				Kind:    secret.ErrUnavailable,
				Backend: avail.Backend,
				Op:      "available",
				Detail:  avail.Reason,
			}
		}
		if item.Ref != nil && avail.Backend != "" && item.Ref.Backend != avail.Backend {
			return aiResolvedCredential{}, &secret.Error{
				Kind:    secret.ErrUnsupportedPlatform,
				Backend: item.Ref.Backend,
				Op:      "get",
				Detail:  "credential reference belongs to another platform",
			}
		}
		if item.Ciphertext != "" && avail.UsesRef {
			return aiResolvedCredential{}, &secret.Error{
				Kind:    secret.ErrUnsupportedPlatform,
				Backend: secret.BackendDPAPI,
				Op:      "get",
				Detail:  "DPAPI ciphertext belongs to Windows",
			}
		}

		readCtx, cancel := withAICredentialTimeout(ctx, opts.Policy)
		defer cancel()

		raw, err := store.Get(readCtx, secret.GetRequest{
			Purpose: secret.PurposeAIKey,
			Target:  target.TargetDigest,
			Item:    item,
			Policy:  opts.Policy,
		})
		if err != nil {
			return aiResolvedCredential{}, err
		}
		key := string(raw)
		clear(raw)
		if err := ai.ValidateAPIKey(key); err != nil {
			return aiResolvedCredential{}, err
		}
		base.APIKey = key
		return base, nil

	case "":
		return aiResolvedCredential{}, ai.NewError(ai.ErrMissingAPIKey, "credential", "credential source is not configured")

	default:
		return aiResolvedCredential{}, ai.NewError(ai.ErrInvalidConfig, "credential", "unsupported credential source")
	}
}

func newAIClientFromConfig(cfg config.AIConfig, cred aiResolvedCredential, httpClient *http.Client) (*ai.Client, error) {
	return ai.NewClient(ai.ClientConfig{
		Protocol:     cred.Protocol,
		BaseURL:      cred.CanonicalURL,
		Model:        cfg.Model,
		APIKey:       cred.APIKey,
		AllowKeyless: cred.AllowKeyless,
		TimeoutSec:   aiEffectiveTimeoutSec(cfg.TimeoutSec),
		HTTPClient:   httpClient,
	})
}

func runAITestConnection(
	ctx context.Context,
	cfg config.AIConfig,
	cred aiResolvedCredential,
	httpClient *http.Client,
) (ai.TestConnectionResult, error) {
	client, err := newAIClientFromConfig(cfg, cred, httpClient)
	if err != nil {
		return ai.TestConnectionResult{}, err
	}
	reqCtx, cancel := withAIRequestTimeout(ctx, cfg.TimeoutSec)
	defer cancel()
	return client.TestConnection(reqCtx)
}

// --- jj.ChangeCollector -> internal/ai.Prepare 适配器 ---

type aiPrepareParams struct {
	OpID          string
	CommitID      string
	Scope         jj.ChangeScope
	Config        config.AIConfig
	Language      string
	CurrentAPIKey string
}

type aiPrepareResult struct {
	Request ai.GenerateRequest
	Target  aiTargetInfo
	OpID    string
	Commit  string
	Scope   jj.ChangeScopeMode
}

// prepareAIDescription 在严格只读的 --at-op 快照上通过 jj.ChangeCollector 采集变更，
// 并调用 ai.Prepare 生成经隐私校验、脱敏与预算裁剪的 GenerateRequest。
// 绝不调用会触发工作副本快照的 CurrentOpID(ctx, true)。
func prepareAIDescription(
	ctx context.Context,
	collector *jj.ChangeCollector,
	params aiPrepareParams,
) (aiPrepareResult, error) {
	if collector == nil {
		return aiPrepareResult{}, ai.NewError(ai.ErrInvalidConfig, "prepare", "change collector is nil")
	}
	target, err := resolveAITarget(params.Config.Protocol, params.Config.BaseURL)
	if err != nil {
		return aiPrepareResult{}, err
	}
	frozenScope, err := params.Scope.Clone()
	if err != nil {
		return aiPrepareResult{}, err
	}

	prepCtx, cancel := withAIPrepTimeout(ctx)
	defer cancel()

	changeCtx, err := collector.BuildChangeContext(
		prepCtx,
		params.OpID,
		params.CommitID,
		frozenScope,
		jj.ChangeContextOptions{
			IncludeExistingDescription: params.Config.EffectiveIncludeExistingDescription(),
			IncludeRecentSubjects:      params.Config.EffectiveIncludeRecentSubjects(),
		},
	)
	if err != nil {
		return aiPrepareResult{}, err
	}
	if len(changeCtx.Files) == 0 {
		return aiPrepareResult{}, ai.NewError(ai.ErrEmptyScope, "prepare", "no scoped files in snapshot")
	}

	files, fileByPath := mapJJFilesToAI(changeCtx.Files)
	partialByPath := make(map[string]jj.PartialChange, len(frozenScope.PartialChanges))
	for _, ch := range frozenScope.PartialChanges {
		partialByPath[ch.Path] = ch
	}

	aiScope := ai.ScopeAll
	if frozenScope.Mode == jj.ChangeScopeSubset {
		aiScope = ai.ScopeSubset
	}

	req, err := ai.Prepare(prepCtx, ai.PrepareInput{
		Scope:                            aiScope,
		Files:                            files,
		ExistingDescription:              changeCtx.ExistingDescription,
		ExistingDescriptionOmittedReason: changeCtx.ExistingDescriptionOmittedReason,
		RecentSubjects:                   changeCtx.RecentSubjects,
		RecentSubjectsOmittedReason:      changeCtx.RecentSubjectsOmittedReason,
		Instructions:                     params.Config.Instructions,
		Language:                         params.Language,
		MaxDiffBytes:                     params.Config.MaxDiffBytes,
		RedactSecrets:                    params.Config.EffectiveRedactSecrets(),
		CurrentAPIKey:                    params.CurrentAPIKey,
		PatchReader:                      newJJPatchReader(collector, params.OpID, params.CommitID, partialByPath),
		SourceReader:                     newJJSourceReader(collector, params.OpID, params.CommitID, fileByPath),
	})
	if err != nil {
		return aiPrepareResult{}, err
	}

	req.Protocol = target.Protocol
	req.Endpoint = target.CanonicalURL
	req.Model = strings.TrimSpace(params.Config.Model)

	return aiPrepareResult{
		Request: req,
		Target:  target,
		OpID:    changeCtx.OpID,
		Commit:  changeCtx.CommitID,
		Scope:   changeCtx.ScopeMode,
	}, nil
}

func mapJJFilesToAI(scoped []jj.ScopedFile) ([]ai.FileInput, map[string]jj.ChangedFile) {
	out := make([]ai.FileInput, len(scoped))
	byPath := make(map[string]jj.ChangedFile, len(scoped))
	for i, sf := range scoped {
		out[i] = ai.FileInput{
			Path:       sf.File.Path,
			OldPath:    sf.File.OldPath,
			Status:     string(sf.File.Status),
			Added:      sf.Added,
			Deleted:    sf.Deleted,
			StatKnown:  sf.StatKnown,
			StatApprox: sf.StatApprox,
			Binary:     sf.File.Binary,
			Partial:    sf.Partial,
		}
		byPath[sf.File.Path] = sf.File
	}
	return out, byPath
}

func newJJPatchReader(
	collector *jj.ChangeCollector,
	opID, commitID string,
	partialByPath map[string]jj.PartialChange,
) ai.PatchReader {
	return func(ctx context.Context, file ai.FileInput, maxBytes int64) (ai.PatchData, error) {
		if file.Partial {
			ch, ok := partialByPath[file.Path]
			if !ok {
				return ai.PatchData{}, jj.ErrSelectionStale
			}
			scoped, err := collector.BuildSelectedPartialPatch(ctx, opID, commitID, ch, maxBytes)
			if err != nil {
				return ai.PatchData{}, err
			}
			return mapScopedPartialPatchToAI(scoped), nil
		}
		diffRes, err := collector.DiffSingleFileGitPrefix(ctx, opID, commitID, file.Path, maxBytes)
		if err != nil {
			return ai.PatchData{}, err
		}
		return ai.PatchData{
			Path:      diffRes.Path,
			Patch:     diffRes.Patch,
			Binary:    diffRes.Binary,
			Truncated: diffRes.Truncated,
			SizeBytes: diffRes.SizeBytes,
		}, nil
	}
}

func mapScopedPartialPatchToAI(scoped jj.ScopedPartialPatch) ai.PatchData {
	hunks := make([]ai.PatchHunk, len(scoped.Hunks))
	for i, sh := range scoped.Hunks {
		lines := make([]ai.PatchLine, len(sh.Lines))
		for j, sl := range sh.Lines {
			lines[j] = ai.PatchLine{
				Text:    sl.Text,
				OldLine: sl.OldLine,
				NewLine: sl.NewLine,
			}
		}
		hunks[i] = ai.PatchHunk{
			OldStart: sh.OldStart,
			OldLines: sh.OldLines,
			NewStart: sh.NewStart,
			NewLines: sh.NewLines,
			Lines:    lines,
		}
	}
	return ai.PatchData{
		Path:      scoped.Path,
		Patch:     scoped.Patch,
		Hunks:     hunks,
		Partial:   true,
		SizeBytes: len(scoped.Patch),
	}
}

func newJJSourceReader(
	collector *jj.ChangeCollector,
	opID, commitID string,
	fileByPath map[string]jj.ChangedFile,
) ai.SourceReader {
	return func(ctx context.Context, file ai.FileInput, side ai.FileSide) (ai.SourceSideData, error) {
		jjSide := jj.FileSideOld
		if side == ai.FileSideNew {
			jjSide = jj.FileSideNew
		}
		jjFile, ok := fileByPath[file.Path]
		if !ok {
			jjFile = jj.ChangedFile{
				Path:    file.Path,
				OldPath: file.OldPath,
				Status:  jj.FileStatus(file.Status),
				Binary:  file.Binary,
			}
		}
		res, err := collector.ReadDiffFileSide(ctx, opID, commitID, jjFile, jjSide)
		if err != nil {
			if ctx.Err() != nil {
				return ai.SourceSideData{}, ctx.Err()
			}
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return ai.SourceSideData{}, err
			}
			if errors.Is(err, jj.ErrBaselineAmbiguous) {
				return ai.SourceSideData{Path: res.Path, BaselineAmbiguous: true}, nil
			}
			if errors.Is(err, jj.ErrSourceBudgetExceeded) {
				return ai.SourceSideData{Path: res.Path, SizeBytes: res.SizeBytes, Truncated: true, BudgetExceeded: true}, nil
			}
			if errors.Is(err, jj.ErrSourceTruncated) {
				return ai.SourceSideData{Path: res.Path, SizeBytes: res.SizeBytes, Truncated: true}, nil
			}
			return ai.SourceSideData{}, err
		}
		return ai.SourceSideData{
			Path:      res.Path,
			Data:      res.Data,
			SizeBytes: res.SizeBytes,
			Truncated: res.Truncated,
			Missing:   res.Missing,
		}, nil
	}
}

// aiScopeSummaryKey 为冻结范围生成稳定摘要键，用于识别范围漂移。
func aiScopeSummaryKey(scope jj.ChangeScope) string {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "mode:%d\n", scope.Mode)
	for _, p := range scope.FullPaths {
		_, _ = fmt.Fprintf(h, "full:%s\n", p)
	}
	for _, ch := range scope.PartialChanges {
		_, _ = fmt.Fprintf(h, "partial:%s:%s:%s\n", ch.OpID, ch.CommitID, ch.Path)
		for _, sel := range ch.Selected {
			if sel {
				_, _ = h.Write([]byte("1"))
			} else {
				_, _ = h.Write([]byte("0"))
			}
		}
		_, _ = h.Write([]byte("\n"))
		for _, row := range ch.SelectedLines {
			for _, sel := range row {
				if sel {
					_, _ = h.Write([]byte("1"))
				} else {
					_, _ = h.Write([]byte("0"))
				}
			}
			_, _ = h.Write([]byte(";"))
		}
		_, _ = h.Write([]byte("\n"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// --- 草稿与预览状态机 ---

type aiTargetKind uint8

const (
	aiTargetWorkingCopy aiTargetKind = iota
	aiTargetDescribeDialog
)

type aiJobPhase uint8

const (
	aiPhaseIdle aiJobPhase = iota
	aiPhasePreparing
	aiPhasePreview
	aiPhaseGenerating
)

// aiStoredDraft 保存单次生成得到的描述草稿及其来源快照信息，支持一键还原与过期判定。
type aiStoredDraft struct {
	TargetKind         aiTargetKind
	ProjectID          string
	ChangeID           string
	CommitID           string
	OpID               string
	ScopeMode          jj.ChangeScopeMode
	WCSelectionVersion uint64
	ScopeKey           string
	Text               string
	PreviousText       string
	HadPrevious        bool
	OriginalDirty      bool
	Stale              bool
	StaleReason        string
	ScopeChanged       bool
	Stats              ai.PrepStats
	SummaryOnly        bool
	Model              string
	EndpointHost       string
	GeneratedAt        time.Time
	Elapsed            time.Duration
}

// aiDraftState 管理单个编辑入口（Working Copy 或 Describe 弹窗）的 AI 生成生命周期。
type aiDraftState struct {
	Phase          aiJobPhase
	ActiveGen      uint64
	Cancel         context.CancelFunc
	StartedAt      time.Time
	PhaseStartedAt time.Time
	Elapsed        time.Duration
	ConfigVersion  uint64
	Draft          *aiStoredDraft
	ErrorText      string
	ErrorKind      error
	ErrorStatus    int
	PausedBusy     bool
}

func (s *aiDraftState) isCurrent(gen uint64) bool {
	return gen != 0 && gen == s.ActiveGen
}

func (s *aiDraftState) isBusy() bool {
	return s.Phase == aiPhasePreparing || s.Phase == aiPhaseGenerating
}

func (s *aiDraftState) clearError() {
	s.ErrorText = ""
	s.ErrorKind = nil
	s.ErrorStatus = 0
}

func (s *aiDraftState) beginPrepare(cfgVersion uint64, now time.Time, cancel context.CancelFunc) uint64 {
	if s.Cancel != nil {
		s.Cancel()
	}
	s.ActiveGen++
	s.Phase = aiPhasePreparing
	s.Cancel = cancel
	s.StartedAt = now
	s.PhaseStartedAt = now
	s.Elapsed = 0
	s.ConfigVersion = cfgVersion
	s.PausedBusy = false
	s.clearError()
	return s.ActiveGen
}

func (s *aiDraftState) enterPreview(gen uint64) bool {
	if !s.isCurrent(gen) || s.Phase != aiPhasePreparing {
		return false
	}
	if s.Cancel != nil {
		s.Cancel()
		s.Cancel = nil
	}
	s.Phase = aiPhasePreview
	s.clearError()
	return true
}

func (s *aiDraftState) beginGenerate(gen uint64, now time.Time, cancel context.CancelFunc) bool {
	if !s.isCurrent(gen) || (s.Phase != aiPhasePreparing && s.Phase != aiPhasePreview) {
		return false
	}
	if cancel != nil {
		if s.Cancel != nil {
			s.Cancel()
		}
		s.Cancel = cancel
	}
	s.Phase = aiPhaseGenerating
	s.PhaseStartedAt = now
	s.clearError()
	return true
}

func (s *aiDraftState) cancelActive() {
	if s.Cancel != nil {
		s.Cancel()
		s.Cancel = nil
	}
	if s.Phase == aiPhasePreparing || s.Phase == aiPhaseGenerating || s.Phase == aiPhasePreview {
		s.Phase = aiPhaseIdle
		s.ActiveGen++
	}
}

func (s *aiDraftState) completeGenerate(gen uint64, draft aiStoredDraft, now time.Time) bool {
	if !s.isCurrent(gen) || s.Phase != aiPhaseGenerating {
		return false
	}
	if s.Cancel != nil {
		s.Cancel()
		s.Cancel = nil
	}
	if draft.Elapsed == 0 && !s.StartedAt.IsZero() && !now.IsZero() {
		draft.Elapsed = now.Sub(s.StartedAt)
	}
	// Preserve the first pre-generation revert point across consecutive regenerations
	// on the same editor and exact target until the user edits or reverts.
	if s.Draft != nil &&
		s.Draft.TargetKind == draft.TargetKind &&
		s.Draft.ProjectID == draft.ProjectID &&
		s.Draft.CommitID == draft.CommitID &&
		s.Draft.ChangeID == draft.ChangeID {
		draft.PreviousText = s.Draft.PreviousText
		draft.HadPrevious = s.Draft.HadPrevious
		draft.OriginalDirty = s.Draft.OriginalDirty
	}
	cp := draft
	s.Draft = &cp
	s.Elapsed = cp.Elapsed
	s.Phase = aiPhaseIdle
	s.clearError()
	return true
}

func (s *aiDraftState) failJob(gen uint64, kind error, status int, msg string) bool {
	if !s.isCurrent(gen) {
		return false
	}
	if s.Cancel != nil {
		s.Cancel()
		s.Cancel = nil
	}
	s.Phase = aiPhaseIdle
	s.ErrorKind = kind
	s.ErrorStatus = status
	s.ErrorText = msg
	return true
}

func (s *aiDraftState) revertDraft() (string, bool, bool) {
	if s.Draft == nil {
		return "", false, false
	}
	prev := s.Draft.PreviousText
	origDirty := s.Draft.OriginalDirty
	s.Draft = nil
	s.clearError()
	return prev, origDirty, true
}

func (s *aiDraftState) markDraftStale(reason string) bool {
	if s.Draft == nil {
		return false
	}
	if s.Draft.Stale && s.Draft.StaleReason == reason {
		return false
	}
	s.Draft.Stale = true
	if reason != "" {
		s.Draft.StaleReason = reason
	}
	return true
}

func (s *aiDraftState) markDraftScopeChanged() bool {
	if s.Draft == nil || s.Draft.ScopeChanged {
		return false
	}
	s.Draft.ScopeChanged = true
	return true
}

// syncDraftWithSnapshot 在不覆盖草稿正文的前提下，检测目标版本或范围变化并标记过期。
func (s *aiDraftState) syncDraftWithSnapshot(opID, commitID, changeID string, wcSelVersion uint64, scopeKey string) bool {
	if s.Draft == nil {
		return false
	}
	changed := false
	if (changeID != "" && s.Draft.ChangeID != "" && s.Draft.ChangeID != changeID) ||
		(commitID != "" && s.Draft.CommitID != "" && s.Draft.CommitID != commitID) {
		if s.markDraftStale("target_changed") {
			changed = true
		}
	} else if opID != "" && s.Draft.OpID != "" && s.Draft.OpID != opID {
		if s.markDraftStale("stale_draft") {
			changed = true
		}
	}
	if (s.Draft.TargetKind == aiTargetWorkingCopy && s.Draft.WCSelectionVersion != wcSelVersion) ||
		(scopeKey != "" && s.Draft.ScopeKey != "" && s.Draft.ScopeKey != scopeKey) {
		if s.markDraftScopeChanged() {
			changed = true
		}
	}
	return changed
}

func (s *aiDraftState) clearDraft() {
	s.Draft = nil
	s.Elapsed = 0
}

// aiPreviewState 持有仅在预览弹窗打开期间驻留内存的待发送请求快照。
// 关闭或确认发送后必须调用 clear() 释放正文与冻结的 API Key。
type aiPreviewState struct {
	Open               bool
	Gen                uint64
	TargetKind         aiTargetKind
	ProjectID          string
	OpID               string
	CommitID           string
	ChangeID           string
	WCSelectionVersion uint64
	ScopeMode          jj.ChangeScopeMode
	ScopeKey           string
	ConfigVersion      uint64
	Protocol           string
	Endpoint           string
	EndpointHost       string
	Model              string
	TargetDigest       string
	MaxDiffBytes       int
	Request            ai.GenerateRequest
	Stale              bool
	StaleReason        string
	ErrorText          string
	apiKeyFrozen       string
}

func (p *aiPreviewState) openPreview(next aiPreviewState) {
	p.clear()
	*p = next
	p.Open = true
}

func (p *aiPreviewState) matchesTarget(projectID, opID, commitID string, wcSelVersion uint64, scopeKey string, cfgVersion uint64) bool {
	if !p.Open {
		return false
	}
	return p.ProjectID == projectID &&
		p.OpID == opID &&
		p.CommitID == commitID &&
		p.WCSelectionVersion == wcSelVersion &&
		p.ScopeKey == scopeKey &&
		p.ConfigVersion == cfgVersion
}

func (p *aiPreviewState) markStale(reason string) {
	p.Stale = true
	p.StaleReason = reason
}

func (p *aiPreviewState) canSend() bool {
	return p.Open && !p.Stale && p.ErrorText == "" && strings.TrimSpace(p.Request.User) != ""
}

func (p *aiPreviewState) hasFrozenKey() bool {
	return p.apiKeyFrozen != ""
}

func (p *aiPreviewState) clearFrozenKey() {
	p.apiKeyFrozen = ""
}

func (p *aiPreviewState) clear() {
	p.apiKeyFrozen = ""
	*p = aiPreviewState{}
}

// --- 安全错误分类文案映射（绝不暴露原始响应体、凭据或传输层细节） ---

func aiErrorMessage(tr *i18n.Translator, err error) string {
	if err == nil {
		return ""
	}
	if status := ai.StatusCodeOf(err); status > 0 {
		switch {
		case errors.Is(err, ai.ErrRedirect):
			return tr.T("ai.err.redirect")
		case errors.Is(err, ai.ErrUnauthorized):
			return tr.T("ai.err.unauthorized")
		case errors.Is(err, ai.ErrNotFound):
			return tr.T("ai.err.not_found")
		case errors.Is(err, ai.ErrRateLimited):
			return tr.T("ai.err.rate_limited")
		case errors.Is(err, ai.ErrServerError):
			return tr.T("ai.err.server_error")
		default:
			return tr.Tf("ai.err.http_status", status)
		}
	}

	switch {
	case errors.Is(err, ai.ErrCanceled), errors.Is(err, context.Canceled), errors.Is(err, secret.ErrCanceled):
		return tr.T("ai.err.canceled")
	case errors.Is(err, ai.ErrTimeout), errors.Is(err, context.DeadlineExceeded), errors.Is(err, secret.ErrTimeout):
		return tr.T("ai.err.timeout")
	case errors.Is(err, ai.ErrInvalidConfig):
		return tr.T("ai.err.invalid_config")
	case errors.Is(err, ai.ErrMissingAPIKey):
		return tr.T("ai.err.missing_api_key")
	case errors.Is(err, ai.ErrInvalidAPIKey):
		return tr.T("ai.err.invalid_api_key")
	case errors.Is(err, ai.ErrTargetMismatch), errors.Is(err, secret.ErrTargetMismatch):
		return tr.T("ai.err.target_mismatch")
	case errors.Is(err, ai.ErrEmptyScope):
		return tr.T("ai.err.empty_scope")
	case errors.Is(err, ai.ErrOnlySensitive):
		return tr.T("ai.err.only_sensitive")
	case errors.Is(err, ai.ErrNoUsableContext):
		return tr.T("ai.err.no_usable_context")
	case errors.Is(err, ai.ErrInputTooLarge):
		return tr.T("ai.err.input_too_large")
	case errors.Is(err, ai.ErrPrivacyBlocked):
		return tr.T("ai.err.privacy_blocked")
	case errors.Is(err, ai.ErrRedirect):
		return tr.T("ai.err.redirect")
	case errors.Is(err, ai.ErrUnauthorized):
		return tr.T("ai.err.unauthorized")
	case errors.Is(err, ai.ErrNotFound):
		return tr.T("ai.err.not_found")
	case errors.Is(err, ai.ErrRateLimited):
		return tr.T("ai.err.rate_limited")
	case errors.Is(err, ai.ErrServerError):
		return tr.T("ai.err.server_error")
	case errors.Is(err, ai.ErrNetwork):
		return tr.T("ai.err.network")
	case errors.Is(err, ai.ErrResponseTooLarge):
		return tr.T("ai.err.response_too_large")
	case errors.Is(err, ai.ErrIncompatibleProtocol):
		return tr.T("ai.err.incompatible_protocol")
	case errors.Is(err, ai.ErrIncompleteResponse):
		return tr.T("ai.err.incomplete_response")
	case errors.Is(err, ai.ErrRefusal):
		return tr.T("ai.err.refusal")
	case errors.Is(err, ai.ErrToolCall):
		return tr.T("ai.err.tool_call")
	case errors.Is(err, ai.ErrInvalidOutput):
		return tr.T("ai.err.invalid_output")
	case errors.Is(err, ai.ErrKeyEcho):
		return tr.T("ai.err.key_echo")
	case errors.Is(err, ai.ErrEmptyResponse):
		return tr.T("ai.err.empty_response")
	case errors.Is(err, secret.ErrLocked), errors.Is(err, secret.ErrDenied):
		return tr.T("ai.err.cred_locked")
	case errors.Is(err, secret.ErrUnavailable), errors.Is(err, secret.ErrUnsupportedPlatform):
		return tr.T("ai.err.cred_unavailable")
	case errors.Is(err, secret.ErrCorrupt), errors.Is(err, secret.ErrConflict), errors.Is(err, secret.ErrVersionMismatch), errors.Is(err, config.ErrSecretConflict):
		return tr.T("ai.err.cred_corrupted")
	case errors.Is(err, config.ErrConfigConflict):
		return tr.T("ai.err.config_conflict")
	case errors.Is(err, config.ErrPublishUnknown):
		return tr.T("ai.err.config_unknown")
	case errors.Is(err, jj.ErrSelectionStale), errors.Is(err, jj.ErrInvalidScope):
		return tr.T("ai.err.selection_invalidated")
	default:
		return tr.T("ai.err.unknown")
	}
}
