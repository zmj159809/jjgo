package uiapp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"sync"
	"time"

	"jjgo/internal/config"
	"jjgo/internal/secret"
)

const secretEntryLockTimeout = 500 * time.Millisecond

type layoutDelta struct {
	hasActiveView  bool
	activeView     string
	activeViewSeq  uint64
	hasDiffLayout  bool
	diffLayout     string
	diffLayoutSeq  uint64
	hasSplitRatios bool
	splitRatios    map[string]float32
	splitRatiosSeq uint64
}

func (d layoutDelta) empty() bool {
	return !d.hasActiveView && !d.hasDiffLayout && !d.hasSplitRatios
}

func (d layoutDelta) clone() layoutDelta {
	cp := d
	cp.splitRatios = maps.Clone(d.splitRatios)
	return cp
}

func (a *App) ensureConfigCoord() *config.Coordinator {
	if a.cfgPath == "" || a.configLoadError != "" {
		return nil
	}
	a.cfgStateMu.Lock()
	defer a.cfgStateMu.Unlock()
	if a.cfgCoord == nil {
		a.cfgCoord = config.CoordinatorForPath(a.cfgPath)
	}
	return a.cfgCoord
}

func (a *App) configStore() secret.Store {
	a.cfgStateMu.Lock()
	defer a.cfgStateMu.Unlock()
	if a.secretStore == nil {
		a.secretStore = secret.NewPlatformStore()
	}
	return a.secretStore
}

func (a *App) isConfigUnknown() bool {
	a.cfgStateMu.Lock()
	unk := a.cfgUnknown
	coord := a.cfgCoord
	a.cfgStateMu.Unlock()
	return unk || (coord != nil && coord.IsUnknown())
}

func (a *App) currentAIConfigVersion() uint64 {
	a.cfgStateMu.Lock()
	defer a.cfgStateMu.Unlock()
	return a.aiConfigVersion
}

func (a *App) recordPublishResult(res config.PublishResult) {
	a.cfgStateMu.Lock()
	defer a.cfgStateMu.Unlock()
	switch res.Status {
	case config.PublishUnknown:
		a.cfgUnknown = true
		if res.Err != nil {
			a.cfgUnknownErr = res.Err.Error()
		}
	case config.PublishPublished:
		a.cfgUnknown = false
		a.cfgUnknownErr = ""
		if !res.NoOp && res.AIChanged {
			a.aiConfigVersion++
		}
	}
}

func (a *App) commitConfig(ctx context.Context, req config.CommitRequest) config.PublishResult {
	if a.configLoadError != "" {
		return config.PublishResult{
			Status: config.PublishNotPublished,
			Err:    fmt.Errorf("%s", a.tr.Tf("status.config_load_failed", a.configLoadError)),
		}
	}
	coord := a.ensureConfigCoord()
	if coord == nil {
		return config.PublishResult{Status: config.PublishNotPublished, Err: config.ErrNoConfigPath}
	}
	res := coord.Commit(ctx, req)
	if a.cfgPostCommitHook != nil {
		res = a.cfgPostCommitHook(req.Kind, res)
	}
	a.recordPublishResult(res)
	return res
}

func (a *App) reconcileConfig(ctx context.Context) config.PublishResult {
	coord := a.ensureConfigCoord()
	if coord == nil {
		return config.PublishResult{Status: config.PublishNotPublished, Err: config.ErrNoConfigPath}
	}
	res := coord.Reconcile(ctx)
	a.recordPublishResult(res)
	return res
}

func (a *App) commitGeneralPref(apply func(*config.Config) bool) {
	if a.cfgPath == "" || a.configLoadError != "" {
		return
	}
	res := a.commitConfig(context.Background(), config.CommitRequest{
		Kind: config.CommitGeneralPref,
		Apply: func(latest *config.Config) (bool, error) {
			return apply(latest), nil
		},
	})
	if res.Status == config.PublishPublished {
		a.cfg.Revision = res.Revision
	}
}

func (a *App) commitProjectHistory(apply func(*config.Config) (bool, error)) config.PublishResult {
	if a.cfgPath == "" || a.configLoadError != "" {
		return config.PublishResult{Status: config.PublishNotPublished, Err: config.ErrNoConfigPath}
	}
	res := a.commitConfig(context.Background(), config.CommitRequest{
		Kind:  config.CommitProjectHistory,
		Apply: apply,
	})
	if res.Status == config.PublishPublished {
		a.cfg.Revision = res.Revision
	}
	return res
}

// --- Secret lifecycle coordination (prepare / publish / clear / recover) ---

type secretSlot struct {
	purpose   secret.Purpose
	target    string
	profileID string
}

func (s secretSlot) readActive(cfg config.Config) (cipher string, ref *config.SecretRef) {
	switch s.purpose {
	case secret.PurposeGitHubPAT:
		return cfg.EncryptedGitHubPAT, cfg.GitHubPATRef.Clone()
	case secret.PurposeAIKey:
		if s.profileID != "" {
			p := cfg.AIProfiles[s.profileID]
			return p.EncryptedAPIKey, p.CredentialRef.Clone()
		}
		return cfg.AI.EncryptedAPIKey, cfg.AI.CredentialRef.Clone()
	default:
		return "", nil
	}
}

func (s secretSlot) setCipher(cfg *config.Config, cipher string) {
	switch s.purpose {
	case secret.PurposeGitHubPAT:
		cfg.EncryptedGitHubPAT = cipher
		cfg.GitHubPATRef = nil
	case secret.PurposeAIKey:
		if s.profileID != "" {
			p := cfg.AIProfiles[s.profileID]
			p.EncryptedAPIKey, p.CredentialRef = cipher, nil
			cfg.AIProfiles[s.profileID] = p
			return
		}
		cfg.AI.EncryptedAPIKey = cipher
		cfg.AI.CredentialRef = nil
	}
}

func (s secretSlot) setRef(cfg *config.Config, ref *config.SecretRef) {
	switch s.purpose {
	case secret.PurposeGitHubPAT:
		cfg.EncryptedGitHubPAT = ""
		cfg.GitHubPATRef = ref.Clone()
	case secret.PurposeAIKey:
		if s.profileID != "" {
			p := cfg.AIProfiles[s.profileID]
			p.EncryptedAPIKey, p.CredentialRef = "", ref.Clone()
			cfg.AIProfiles[s.profileID] = p
			return
		}
		cfg.AI.EncryptedAPIKey = ""
		cfg.AI.CredentialRef = ref.Clone()
	}
}

func (s secretSlot) clearActive(cfg *config.Config) {
	switch s.purpose {
	case secret.PurposeGitHubPAT:
		cfg.EncryptedGitHubPAT = ""
		cfg.GitHubPATRef = nil
	case secret.PurposeAIKey:
		cfg.AI.EncryptedAPIKey = ""
		cfg.AI.CredentialRef = nil
	}
}

func (s secretSlot) pendingEntry(ref *config.SecretRef) config.PendingSecretCleanup {
	return config.PendingSecretCleanup{
		Backend: ref.Backend,
		Purpose: string(s.purpose),
		Target:  s.target,
		ID:      ref.ID,
	}
}

type saveSecretRequest struct {
	Purpose             secret.Purpose
	Target              string
	EntryID             string // optional; reused across retries of the same save attempt
	Secret              []byte // caller retains ownership; saveSecret copies and clears its copy
	ExpectedCipher      string
	ExpectedRef         *config.SecretRef
	ProfileID           string
	OldTarget           string
	CheckConflict       func(config.Config, bool) error
	AdditionalSensitive []string
	// ExtraAIApply optionally updates AI metadata (e.g. credential_source / credential_target)
	// inside the Publish commit only.
	ExtraAIApply func(cfg *config.Config)
}

type saveSecretResult struct {
	Status         config.PublishStatus
	Config         config.Config
	Revision       uint64
	CleanupPending bool
	Err            error
}

type clearSecretRequest struct {
	Purpose        secret.Purpose
	Target         string
	ExpectedCipher string
	ExpectedRef    *config.SecretRef
	Policy         secret.InteractionPolicy
	ExtraAIApply   func(cfg *config.Config)
}

type clearSecretResult struct {
	Status         config.PublishStatus
	ConfigCleared  bool
	CleanupPending bool
	Config         config.Config
	Revision       uint64
	Err            error
}

func (a *App) saveSecret(ctx context.Context, req saveSecretRequest) saveSecretResult {
	if ctx == nil {
		ctx = context.Background()
	}
	if a.cfgPath == "" || a.configLoadError != "" {
		return saveSecretResult{Status: config.PublishNotPublished, Err: config.ErrNoConfigPath}
	}
	coord := a.ensureConfigCoord()
	if coord == nil {
		return saveSecretResult{Status: config.PublishNotPublished, Err: config.ErrNoConfigPath}
	}
	if a.isConfigUnknown() {
		return saveSecretResult{Status: config.PublishUnknown, Err: config.ErrPublishUnknown}
	}
	if err := secret.ValidateTarget(req.Purpose, req.Target); err != nil {
		return saveSecretResult{Status: config.PublishNotPublished, Err: err}
	}
	if err := secret.ValidateSecretValue(req.Secret); err != nil {
		return saveSecretResult{Status: config.PublishNotPublished, Err: err}
	}

	store := a.configStore()
	avail := store.Available(ctx, secret.InteractionNone)
	if avail.Status == secret.StatusUnavailable {
		return saveSecretResult{
			Status: config.PublishNotPublished,
			Err: &secret.Error{
				Kind:    secret.ErrUnavailable,
				Backend: avail.Backend,
				Op:      "available",
				Detail:  avail.Reason,
			},
		}
	}

	secretCopy := bytes.Clone(req.Secret)
	defer clear(secretCopy)
	sensitive := append([]string{string(secretCopy)}, req.AdditionalSensitive...)
	slot := secretSlot{purpose: req.Purpose, target: req.Target, profileID: req.ProfileID}

	// Non-reference backends (Windows DPAPI) seal in memory and publish directly.
	if !avail.UsesRef {
		item, err := store.Set(ctx, secret.SetRequest{
			Purpose: req.Purpose,
			Target:  req.Target,
			Secret:  secretCopy,
			Policy:  secret.InteractionAllow,
		})
		if err != nil {
			return saveSecretResult{Status: config.PublishNotPublished, Err: err}
		}
		if item.Ciphertext == "" || item.Ref != nil {
			return saveSecretResult{
				Status: config.PublishNotPublished,
				Err:    &secret.Error{Kind: secret.ErrCorrupt, Backend: avail.Backend, Op: "set", Detail: "unexpected stored item shape"},
			}
		}
		pubRes := a.commitConfig(ctx, config.CommitRequest{
			Kind:            config.CommitSecretPublish,
			SensitiveValues: sensitive,
			CheckConflict:   req.CheckConflict,
			Apply: func(latest *config.Config) (bool, error) {
				curCipher, curRef := slot.readActive(*latest)
				if curCipher != req.ExpectedCipher || !curRef.Equal(req.ExpectedRef) {
					return false, config.ErrConfigConflict
				}
				if req.ExtraAIApply != nil {
					req.ExtraAIApply(latest)
				}
				if req.ProfileID != "" && curRef != nil {
					latest.AddPendingCleanup(secretSlot{purpose: req.Purpose, target: req.OldTarget}.pendingEntry(curRef))
				}
				slot.setCipher(latest, item.Ciphertext)
				return true, nil
			},
		})
		return saveSecretResult{
			Status:         pubRes.Status,
			Config:         pubRes.Config,
			Revision:       pubRes.Revision,
			CleanupPending: pubRes.Status == config.PublishPublished && req.ProfileID != "" && req.ExpectedRef != nil,
			Err:            pubRes.Err,
		}
	}

	// Reference-based backends (Keychain / Secret Service) follow:
	// lock(new) -> prepare(pending) -> Set + readback -> publish(switch, old->pending) -> unlock(new) -> lock(old) -> delete(old).
	entryID := req.EntryID
	if entryID == "" {
		var err error
		entryID, err = secret.NewID()
		if err != nil {
			return saveSecretResult{Status: config.PublishNotPublished, Err: err}
		}
	} else if !secret.IsValidID(entryID) {
		return saveSecretResult{
			Status: config.PublishNotPublished,
			Err:    &secret.Error{Kind: secret.ErrInvalidInput, Backend: avail.Backend, Op: "save", Detail: "invalid entry identifier"},
		}
	}

	newRef := &config.SecretRef{
		Version: config.SecretRefVersionV1,
		Backend: string(avail.Backend),
		ID:      entryID,
	}
	newPending := slot.pendingEntry(newRef)

	newLock, err := coord.AcquireEntryLock(ctx, newPending, secretEntryLockTimeout)
	if err != nil {
		return saveSecretResult{Status: config.PublishNotPublished, Err: err}
	}
	unlockNew := true
	defer func() {
		if unlockNew && newLock != nil {
			_ = newLock.Unlock()
		}
	}()

	// Step 1: persist pending cleanup record before touching the OS credential store.
	prepRes := a.commitConfig(ctx, config.CommitRequest{
		Kind:            config.CommitSecretPrepare,
		SensitiveValues: sensitive,
		CheckConflict:   req.CheckConflict,
		Apply: func(latest *config.Config) (bool, error) {
			curCipher, curRef := slot.readActive(*latest)
			if curCipher != req.ExpectedCipher || !curRef.Equal(req.ExpectedRef) {
				return false, config.ErrConfigConflict
			}
			if latest.IsActiveSecretEntry(newPending) {
				return false, config.ErrSecretConflict
			}
			latest.AddPendingCleanup(newPending)
			return true, nil
		},
	})
	if prepRes.Status != config.PublishPublished {
		return saveSecretResult{
			Status:   prepRes.Status,
			Config:   prepRes.Config,
			Revision: prepRes.Revision,
			Err:      prepRes.Err,
		}
	}

	// Step 2: invoke store.Set in a worker so context cancellation cannot race
	// with a late-completing native call. Lock ownership transfers to the worker
	// if ctx cancels before Set finishes.
	setSecretCopy := bytes.Clone(secretCopy)
	type setOutcome struct {
		item secret.StoredItem
		err  error
	}
	setDone := make(chan setOutcome, 1)
	var handoffMu sync.Mutex
	detached := false
	a.secretWorkersWG.Add(1)
	go func() {
		defer a.secretWorkersWG.Done()
		defer clear(setSecretCopy)
		item, setErr := store.Set(ctx, secret.SetRequest{
			Purpose: req.Purpose,
			Target:  req.Target,
			EntryID: entryID,
			Secret:  setSecretCopy,
			Policy:  secret.InteractionAllow,
		})
		setDone <- setOutcome{item: item, err: setErr}
		handoffMu.Lock()
		wasDetached := detached
		handoffMu.Unlock()
		if wasDetached {
			defer func() { _ = newLock.Unlock() }()
			if setErr == nil || !errors.Is(setErr, secret.ErrUnknownOutcome) {
				_, _ = a.cleanupPendingEntryLocked(context.Background(), coord, store, newPending, secret.InteractionNone)
			}
		}
	}()

	var outcome setOutcome
	select {
	case outcome = <-setDone:
	case <-ctx.Done():
		handoffMu.Lock()
		detached = true
		handoffMu.Unlock()
		unlockNew = false
		return saveSecretResult{
			Status:         config.PublishNotPublished,
			CleanupPending: true,
			Err:            ctx.Err(),
		}
	}

	if outcome.err != nil {
		if errors.Is(outcome.err, secret.ErrUnknownOutcome) {
			return saveSecretResult{
				Status:         config.PublishNotPublished,
				CleanupPending: true,
				Err:            outcome.err,
			}
		}
		_, cleanupErr := a.cleanupPendingEntryLocked(context.Background(), coord, store, newPending, secret.InteractionAllow)
		return saveSecretResult{
			Status:         config.PublishNotPublished,
			CleanupPending: cleanupErr != nil,
			Err:            outcome.err,
		}
	}

	if outcome.item.Ref == nil || outcome.item.Ciphertext != "" ||
		outcome.item.Ref.Version != secret.RefVersion ||
		outcome.item.Ref.Backend != avail.Backend ||
		outcome.item.Ref.ID != entryID {
		_, cleanupErr := a.cleanupPendingEntryLocked(context.Background(), coord, store, newPending, secret.InteractionAllow)
		return saveSecretResult{
			Status:         config.PublishNotPublished,
			CleanupPending: cleanupErr != nil,
			Err:            &secret.Error{Kind: secret.ErrReadbackMismatch, Backend: avail.Backend, Op: "set", Detail: "stored reference mismatch"},
		}
	}

	// Read back and verify exact secret match before publishing.
	readBack, err := store.Get(ctx, secret.GetRequest{
		Purpose: req.Purpose,
		Target:  req.Target,
		Item:    outcome.item,
		Policy:  secret.InteractionAllow,
	})
	matches := err == nil && bytes.Equal(readBack, secretCopy)
	clear(readBack)
	if !matches {
		_, cleanupErr := a.cleanupPendingEntryLocked(context.Background(), coord, store, newPending, secret.InteractionAllow)
		if err == nil {
			err = &secret.Error{Kind: secret.ErrReadbackMismatch, Backend: avail.Backend, Op: "readback"}
		}
		return saveSecretResult{
			Status:         config.PublishNotPublished,
			CleanupPending: cleanupErr != nil,
			Err:            err,
		}
	}

	if err := ctx.Err(); err != nil {
		_, cleanupErr := a.cleanupPendingEntryLocked(context.Background(), coord, store, newPending, secret.InteractionAllow)
		return saveSecretResult{
			Status:         config.PublishNotPublished,
			CleanupPending: cleanupErr != nil,
			Err:            err,
		}
	}

	// Step 3: atomically swap active reference, remove newID from pending list,
	// and enqueue any replaced external ref into pending list.
	var oldPending *config.PendingSecretCleanup
	pubRes := a.commitConfig(ctx, config.CommitRequest{
		Kind:            config.CommitSecretPublish,
		SensitiveValues: sensitive,
		CheckConflict:   req.CheckConflict,
		Apply: func(latest *config.Config) (bool, error) {
			curCipher, curRef := slot.readActive(*latest)
			if curCipher != req.ExpectedCipher || !curRef.Equal(req.ExpectedRef) {
				return false, config.ErrConfigConflict
			}
			if req.ExtraAIApply != nil {
				req.ExtraAIApply(latest)
			}
			slot.setRef(latest, newRef)
			latest.RemovePendingCleanup(newPending)
			if curRef != nil {
				old := slot.pendingEntry(curRef)
				if req.OldTarget != "" {
					old.Target = req.OldTarget
				}
				oldPending = &old
				latest.AddPendingCleanup(old)
			}
			return true, nil
		},
	})

	switch pubRes.Status {
	case config.PublishUnknown:
		// Preserve BOTH new and old entries until Reconcile determines outcome.
		return saveSecretResult{
			Status:         config.PublishUnknown,
			CleanupPending: true,
			Err:            pubRes.Err,
		}
	case config.PublishNotPublished:
		_, cleanupErr := a.cleanupPendingEntryLocked(context.Background(), coord, store, newPending, secret.InteractionAllow)
		return saveSecretResult{
			Status:         config.PublishNotPublished,
			Config:         pubRes.Config,
			Revision:       pubRes.Revision,
			CleanupPending: cleanupErr != nil,
			Err:            pubRes.Err,
		}
	}

	// Release new entry lock before acquiring the replaced old entry lock.
	unlockNew = false
	_ = newLock.Unlock()

	finalCfg := pubRes.Config
	finalRev := pubRes.Revision
	cleanupPending := false
	if oldPending != nil && oldPending.Backend == string(avail.Backend) {
		oldLock, lockErr := coord.AcquireEntryLock(context.Background(), *oldPending, secretEntryLockTimeout)
		if lockErr != nil {
			cleanupPending = true
		} else {
			cleanupRes, delErr := a.cleanupPendingEntryLocked(context.Background(), coord, store, *oldPending, secret.InteractionNone)
			_ = oldLock.Unlock()
			cleanupPending = delErr != nil
			if delErr == nil && cleanupRes.Status == config.PublishPublished {
				finalCfg = cleanupRes.Config
				finalRev = cleanupRes.Revision
			}
		}
	} else if oldPending != nil {
		// Foreign-platform entry cannot be deleted here; keep pending record.
		cleanupPending = true
	}

	return saveSecretResult{
		Status:         config.PublishPublished,
		Config:         finalCfg,
		Revision:       finalRev,
		CleanupPending: cleanupPending,
	}
}

func (a *App) clearSecret(ctx context.Context, req clearSecretRequest) clearSecretResult {
	if ctx == nil {
		ctx = context.Background()
	}
	if a.cfgPath == "" || a.configLoadError != "" {
		return clearSecretResult{Status: config.PublishNotPublished, Err: config.ErrNoConfigPath}
	}
	coord := a.ensureConfigCoord()
	if coord == nil {
		return clearSecretResult{Status: config.PublishNotPublished, Err: config.ErrNoConfigPath}
	}
	if a.isConfigUnknown() {
		return clearSecretResult{Status: config.PublishUnknown, Err: config.ErrPublishUnknown}
	}
	if err := secret.ValidateTarget(req.Purpose, req.Target); err != nil {
		return clearSecretResult{Status: config.PublishNotPublished, Err: err}
	}

	slot := secretSlot{purpose: req.Purpose, target: req.Target}
	var oldPending *config.PendingSecretCleanup
	res := a.commitConfig(ctx, config.CommitRequest{
		Kind: config.CommitSecretClear,
		Apply: func(latest *config.Config) (bool, error) {
			curCipher, curRef := slot.readActive(*latest)
			if curCipher != req.ExpectedCipher || !curRef.Equal(req.ExpectedRef) {
				return false, config.ErrConfigConflict
			}
			if curCipher == "" && curRef == nil {
				return false, nil
			}
			if curRef != nil {
				old := slot.pendingEntry(curRef)
				oldPending = &old
				latest.AddPendingCleanup(old)
			}
			slot.clearActive(latest)
			if req.ExtraAIApply != nil {
				req.ExtraAIApply(latest)
			}
			return true, nil
		},
	})
	if res.Status != config.PublishPublished {
		return clearSecretResult{
			Status:   res.Status,
			Config:   res.Config,
			Revision: res.Revision,
			Err:      res.Err,
		}
	}
	if oldPending == nil {
		return clearSecretResult{
			Status:        config.PublishPublished,
			ConfigCleared: true,
			Config:        res.Config,
			Revision:      res.Revision,
		}
	}

	store := a.configStore()
	avail := store.Available(ctx, secret.InteractionNone)
	if !avail.UsesRef || oldPending.Backend != string(avail.Backend) || avail.Status == secret.StatusUnavailable {
		return clearSecretResult{
			Status:         config.PublishPublished,
			ConfigCleared:  true,
			CleanupPending: true,
			Config:         res.Config,
			Revision:       res.Revision,
		}
	}
	oldLock, lockErr := coord.AcquireEntryLock(ctx, *oldPending, secretEntryLockTimeout)
	if lockErr != nil {
		return clearSecretResult{
			Status:         config.PublishPublished,
			ConfigCleared:  true,
			CleanupPending: true,
			Config:         res.Config,
			Revision:       res.Revision,
			Err:            lockErr,
		}
	}
	cleanupRes, delErr := a.cleanupPendingEntryLocked(ctx, coord, store, *oldPending, req.Policy)
	_ = oldLock.Unlock()
	finalCfg := res.Config
	finalRev := res.Revision
	if delErr == nil && cleanupRes.Status == config.PublishPublished {
		finalCfg = cleanupRes.Config
		finalRev = cleanupRes.Revision
	}
	return clearSecretResult{
		Status:         config.PublishPublished,
		ConfigCleared:  true,
		CleanupPending: delErr != nil,
		Config:         finalCfg,
		Revision:       finalRev,
		Err:            delErr,
	}
}

// recoverPendingSecrets performs strictly non-interactive cleanup of pending
// entries owned by the current backend that are no longer referenced as active.
func (a *App) recoverPendingSecrets(ctx context.Context) (deleted int, pending int) {
	if ctx == nil {
		ctx = context.Background()
	}
	if a.cfgPath == "" || a.configLoadError != "" {
		return 0, 0
	}
	coord := a.ensureConfigCoord()
	if coord == nil || a.isConfigUnknown() {
		return 0, 0
	}
	store := a.configStore()
	avail := store.Available(ctx, secret.InteractionNone)
	if avail.Status != secret.StatusAvailable || !avail.UsesRef {
		return 0, 0
	}
	snap := coord.ReadSnapshot()
	if snap.State != config.StateLoaded {
		return 0, 0
	}

	candidates := append([]config.PendingSecretCleanup(nil), snap.Config.PendingSecretCleanup...)
	for _, entry := range candidates {
		if ctx.Err() != nil {
			pending++
			continue
		}
		if entry.Backend != string(avail.Backend) {
			pending++
			continue
		}
		lock, err := coord.AcquireEntryLock(ctx, entry, 0)
		if err != nil {
			pending++
			continue
		}
		_, delErr := a.cleanupPendingEntryLocked(ctx, coord, store, entry, secret.InteractionNone)
		_ = lock.Unlock()
		if delErr != nil {
			pending++
		} else {
			deleted++
		}
	}
	return deleted, pending
}

// cleanupPendingEntryLocked must be called while holding entry's exclusive lock.
// It re-reads config.json before deleting and skips any active or non-pending entry.
func (a *App) cleanupPendingEntryLocked(
	ctx context.Context,
	coord *config.Coordinator,
	store secret.Store,
	entry config.PendingSecretCleanup,
	policy secret.InteractionPolicy,
) (config.PublishResult, error) {
	if coord.IsUnknown() || a.isConfigUnknown() {
		return config.PublishResult{Status: config.PublishUnknown, Err: config.ErrPublishUnknown}, config.ErrPublishUnknown
	}
	snap := coord.ReadSnapshot()
	if snap.State != config.StateLoaded {
		if snap.Err != nil {
			return config.PublishResult{Status: config.PublishNotPublished, Err: snap.Err}, snap.Err
		}
		return config.PublishResult{Status: config.PublishNotPublished, Err: config.ErrConfigRead}, config.ErrConfigRead
	}
	if !snap.Config.HasPendingCleanup(entry) {
		return config.PublishResult{Status: config.PublishPublished, Revision: snap.Revision, Config: snap.Config, NoOp: true}, nil
	}
	if snap.Config.IsActiveSecretEntry(entry) {
		return config.PublishResult{Status: config.PublishNotPublished, Err: config.ErrSecretConflict}, config.ErrSecretConflict
	}
	delErr := store.Delete(ctx, secret.DeleteRequest{
		Purpose: secret.Purpose(entry.Purpose),
		Target:  entry.Target,
		Ref: secret.Ref{
			Version: secret.RefVersion,
			Backend: secret.Backend(entry.Backend),
			ID:      entry.ID,
		},
		Policy: policy,
	})
	if delErr != nil && !errors.Is(delErr, secret.ErrNotFound) {
		return config.PublishResult{Status: config.PublishNotPublished, Err: delErr}, delErr
	}
	res := a.commitConfig(ctx, config.CommitRequest{
		Kind: config.CommitSecretCleanupState,
		Apply: func(latest *config.Config) (bool, error) {
			if latest.IsActiveSecretEntry(entry) {
				return false, config.ErrSecretConflict
			}
			return latest.RemovePendingCleanup(entry), nil
		},
	})
	if res.Status != config.PublishPublished {
		return res, res.Err
	}
	return res, nil
}
