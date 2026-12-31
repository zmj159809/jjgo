package uiapp

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/ai"
	"jjgo/internal/config"
	"jjgo/internal/secret"
	"jjgo/internal/uikit"
)

type aiProfileDialog struct {
	open                                      *ui.Signal[bool]
	revision                                  *ui.Signal[uint64]
	name, protocol, address, source, env, key *ui.Signal[string]
	replacing                                 *ui.Signal[bool]
	id                                        string
	base                                      config.AIProfile
	exists                                    bool
	busy                                      bool
	message                                   string
	cancel                                    context.CancelFunc
	status                                    secretCredentialState
	statusLoaded                              bool
	testing                                   bool
	testContext                               context.Context
	testCancel                                context.CancelFunc
	testMessage                               string
	testOK                                    bool
}

func (d *aiProfileDialog) ensureSignals() {
	ensureSignal(&d.open, false)
	ensureSignal(&d.revision, 0)
	for _, field := range []**ui.Signal[string]{&d.name, &d.protocol, &d.address, &d.source, &d.env, &d.key} {
		ensureSignal(field, "")
	}
	ensureSignal(&d.replacing, false)
}

func (a *App) sessionForAIProfile(id string) aiSessionCredential {
	if id == "" && !a.cfg.AIProfilesMigrated {
		return a.aiSession
	}
	return a.aiProfileSessions[id]
}

func (a *App) aiProfileName(p config.AIProfile) string {
	if p.Name != "" {
		return p.Name
	}
	return a.tr.T("settings.ai.profile_default")
}

func (a *App) sortedAIProfileIDs() []string {
	ids := make([]string, 0, len(a.cfg.AIProfiles))
	for id := range a.cfg.AIProfiles {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		left, right := a.aiProfileName(a.cfg.AIProfiles[ids[i]]), a.aiProfileName(a.cfg.AIProfiles[ids[j]])
		if left == right {
			return ids[i] < ids[j]
		}
		return left < right
	})
	return ids
}

func (a *App) applyAIProfilePublication(saved config.Config, id string, session aiSessionCredential) {
	previous := a.cfg.AIProfiles
	if config.AIConfigChanged(a.cfg, saved) {
		a.cancelSupersededAIRequests()
	}
	a.cfg.AIProfilesMigrated = saved.AIProfilesMigrated
	a.cfg.AIProfiles = saved.AIProfiles
	a.cfg.AIProfileID = saved.AIProfileID
	a.cfg.AI = saved.AI
	a.cfg.Revision = saved.Revision
	a.cfg.PendingSecretCleanup = saved.PendingSecretCleanup
	if session.APIKey != "" {
		if a.aiProfileSessions == nil {
			a.aiProfileSessions = make(map[string]aiSessionCredential)
		}
		a.aiProfileSessions[id] = session
	} else {
		delete(a.aiProfileSessions, id)
	}
	for id, session := range a.aiProfileSessions {
		p, exists := saved.AIProfiles[id]
		if !exists || p.CredentialSource != config.AICredentialSourceSession || p.CredentialTarget != session.Protocol+"\n"+session.CanonicalURL {
			delete(a.aiProfileSessions, id)
		}
	}
	d := &a.settingsDlg
	if d.Open {
		for profileID := range d.aiProfileModels {
			p, exists := saved.AIProfiles[profileID]
			prior := previous[profileID]
			if !exists || aiFormTargetKey(p.Protocol, p.BaseURL) != aiFormTargetKey(prior.Protocol, prior.BaseURL) || p.Model != prior.Model {
				delete(d.aiProfileModels, profileID)
			}
		}
		d.OrigConfig.AIProfileID = saved.AIProfileID
		d.OrigConfig.AIProfiles = saved.Clone().AIProfiles
		d.OrigConfig.AIProfilesMigrated = saved.AIProfilesMigrated
		if _, exists := saved.AIProfiles[d.aiProfileID]; !exists && d.aiProfileID != "" {
			d.aiProfileID = ""
		}
		a.selectAIProfile(d.aiProfileID)
	}
	a.onAIConfigChanged()
	a.bumpStatus()
	for _, p := range a.projects {
		p.bumpData()
	}
}

func (a *App) selectAIProfile(id string) {
	d := &a.settingsDlg
	d.modelList.reset()
	a.cancelAITestConnection()
	d.AIErrorText = ""
	p, exists := a.cfg.AIProfiles[id]
	if !exists {
		id = ""
	}
	d.aiProfileID = id
	ensureSignal(&d.aiProfileIDSig, "").Set(id)
	model := p.Model
	if edited, ok := d.aiProfileModels[id]; ok {
		model = edited
	}
	d.AIModel = model
	d.aiModelSig.Set(model)
	d.AIEnabled = exists
	d.aiEnabledSig.Set(exists)
	bumpSignal(&d.revSig)
}

func (a *App) cancelSupersededAIRequests() {
	if a.describeAIDraft.isBusy() {
		a.describeAIDraft.cancelActive()
	}
	for _, p := range a.projects {
		if p.WCAIDraft.isBusy() {
			p.WCAIDraft.cancelActive()
			p.bumpData()
		}
	}
	if a.aiPreview.Open {
		a.aiPreview.markStale("config_changed")
	}
	a.bumpStatus()
}

func (a *App) pushAIProfileCleanupNotice() {
	a.pushToast(uikit.ToastError, a.tr.T("settings.ai.profile_cleanup_pending"))
}

func (a *App) openAIProfileDialog() {
	d := &a.aiProfileDlg
	d.ensureSignals()
	if d.busy || d.open.Peek() {
		return
	}
	a.settingsDlg.modelList.reset()
	a.cancelAITestConnection()
	d.open.Set(true)
	if id := a.settingsDlg.aiProfileID; id != "" {
		if _, ok := a.cfg.AIProfiles[id]; ok {
			a.editAIProfile(id)
			return
		}
	}
	ids := a.sortedAIProfileIDs()
	if len(ids) > 0 {
		a.editAIProfile(ids[0])
		return
	}
	a.editAIProfile("")
}

func (a *App) closeAIProfileDialog() {
	d := &a.aiProfileDlg
	if d.open == nil {
		return
	}
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
	a.cancelAIProfileTest()
	d.key.Set("")
	d.open.Set(false)
}

func (a *App) editAIProfile(id string) {
	d := &a.aiProfileDlg
	if d.busy {
		return
	}
	a.cancelAIProfileTest()
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
	profile, exists := a.cfg.AIProfiles[id]
	d.id, d.base, d.exists = id, profile, exists
	d.statusLoaded = false
	d.message = ""
	d.name.Set("")
	d.address.Set(profile.BaseURL)
	d.protocol.Set(config.AIProtocolOpenAICompat)
	d.source.Set(config.AICredentialSourceStore)
	if exists {
		d.name.Set(a.aiProfileName(profile))
		d.protocol.Set(profile.Protocol)
		d.source.Set(profile.CredentialSource)
	}
	d.env.Set(profile.APIKeyEnvVar)
	d.key.Set("")
	d.replacing.Set(!exists || (profile.EncryptedAPIKey == "" && profile.CredentialRef == nil && a.sessionForAIProfile(id).APIKey == ""))
	bumpSignal(&d.revision)
	snap := a.cfg.Clone()
	snap.AI = profile.WithPreferences(snap.AI)
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	store := a.configStore()
	a.goBG(func() {
		status := probeAISecretState(ctx, store, snap)
		a.postUI(func() {
			if ctx.Err() != nil || !d.open.Peek() {
				return
			}
			d.cancel = nil
			cancel()
			d.status, d.statusLoaded = status, true
			bumpSignal(&d.revision)
		})
	})
}

// Switching rows is allowed once the current form has been saved or discarded.
func (a *App) requestAIProfileEdit(id string) {
	d := &a.aiProfileDlg
	if d.busy || (id != "" && id == d.id) {
		return
	}
	if d.dirty(a.aiProfileName(d.base)) {
		a.openConfirmDialog(ConfirmDialogState{
			Open: true, Title: a.tr.T("settings.ai.profile_discard_title"),
			Message:      a.tr.T("settings.ai.profile_discard_detail"),
			ConfirmLabel: a.tr.T("settings.ai.profile_discard_action"),
			OnConfirm:    func() { a.editAIProfile(id) },
		})
		return
	}
	a.editAIProfile(id)
}

func (d *aiProfileDialog) dirty(baseName string) bool {
	if !d.exists {
		baseName = ""
	}
	return d.name.Peek() != baseName || d.address.Peek() != d.base.BaseURL ||
		(d.exists && (d.protocol.Peek() != d.base.Protocol || d.source.Peek() != d.base.CredentialSource)) ||
		(!d.exists && (d.protocol.Peek() != config.AIProtocolOpenAICompat || d.source.Peek() != config.AICredentialSourceStore)) ||
		d.env.Peek() != d.base.APIKeyEnvVar || d.key.Peek() != ""
}

func (a *App) profileSettingsError(message string) {
	a.aiProfileDlg.message = message
	bumpSignal(&a.aiProfileDlg.revision)
}

func (a *App) cancelAIProfileTest() {
	d := &a.aiProfileDlg
	if d.testCancel != nil {
		d.testCancel()
		d.testContext, d.testCancel = nil, nil
	}
	d.testing = false
	d.testMessage = ""
	if d.revision != nil {
		bumpSignal(&d.revision)
	}
}

func (a *App) testSavedAIProfile() {
	d := &a.aiProfileDlg
	if !d.exists || d.busy || d.testing || d.dirty(a.aiProfileName(d.base)) {
		return
	}
	if a.isConfigUnknown() {
		a.profileSettingsError(a.tr.T("secret.status.config_unknown"))
		return
	}
	snap := d.base.WithPreferences(a.cfg.AI)
	if model := strings.TrimSpace(a.settingsDlg.aiProfileModels[d.id]); model != "" {
		snap.Model = model
	}
	if strings.TrimSpace(snap.Model) == "" {
		a.profileSettingsError(a.tr.T("settings.ai.profile_test_select_model"))
		return
	}
	session := a.sessionForAIProfile(d.id)
	store, httpClient := a.configStore(), a.aiHTTPClient
	ctx, cancel := context.WithCancel(context.Background())
	d.testContext, d.testCancel = ctx, cancel
	d.testing, d.testMessage, d.message = true, "", ""
	bumpSignal(&d.revision)
	a.goBG(func() {
		defer cancel()
		start := time.Now()
		cred, err := resolveAICredential(ctx, snap, &session, store, aiCredentialResolveOptions{Policy: secret.InteractionAllow})
		if err == nil {
			_, err = runAITestConnection(ctx, snap, cred, httpClient)
		}
		elapsed := time.Since(start).Milliseconds()
		a.postUI(func() {
			if !d.open.Peek() || d.testContext != ctx {
				return
			}
			d.testContext, d.testCancel = nil, nil
			d.testing, d.testOK = false, err == nil
			if err == nil {
				d.testMessage = a.tr.Tf("settings.ai.test_ok_ms", elapsed)
			} else {
				d.testMessage = a.tr.Tf("settings.ai.test_failed", aiErrorMessage(a.tr, err))
			}
			bumpSignal(&d.revision)
		})
	})
}

func (a *App) saveAIProfile() {
	d := &a.aiProfileDlg
	if d.busy {
		return
	}
	name := strings.TrimSpace(d.name.Peek())
	if name == "" || utf8.RuneCountInString(name) > 80 || strings.ContainsFunc(name, unicode.IsControl) {
		a.profileSettingsError(a.tr.T("settings.ai.profile_name_invalid"))
		return
	}
	for id, p := range a.cfg.AIProfiles {
		if id != d.id && strings.EqualFold(a.aiProfileName(p), name) {
			a.profileSettingsError(a.tr.T("settings.ai.profile_name_duplicate"))
			return
		}
	}
	next := config.AIProfile{Name: name, Protocol: d.protocol.Peek(), BaseURL: strings.TrimSpace(d.address.Peek()), CredentialSource: d.source.Peek()}
	target, err := resolveAITarget(next.Protocol, next.BaseURL)
	if err != nil {
		a.profileSettingsError(a.tr.T("settings.ai.err_base_url_invalid"))
		return
	}
	next.BaseURL = target.CanonicalURL
	prev := d.base
	prevTarget, err := resolveAITarget(prev.Protocol, prev.BaseURL)
	sameEndpoint := err == nil && prevTarget.Target == target.Target
	if sameEndpoint {
		next.Model = prev.Model
	}
	key := d.key.Peek()
	oldBindingMatches := prev.CredentialTarget == target.Target
	var session aiSessionCredential
	switch next.CredentialSource {
	case config.AICredentialSourceStore:
		next.CredentialTarget = target.Target
		if key != "" {
			if err := ai.ValidateAPIKey(key); err != nil {
				a.profileSettingsError(aiErrorMessage(a.tr, err))
				return
			}
		} else if oldBindingMatches && (prev.EncryptedAPIKey != "" || prev.CredentialRef != nil) {
			next.EncryptedAPIKey, next.CredentialRef = prev.EncryptedAPIKey, prev.CredentialRef
		} else {
			a.profileSettingsError(a.tr.T("settings.ai.err_cred_source_required"))
			return
		}
	case config.AICredentialSourceSession:
		next.CredentialTarget = target.Target
		if key != "" {
			err = session.set(next.Protocol, next.BaseURL, key)
		} else {
			session = a.sessionForAIProfile(d.id)
			_, err = session.match(next.Protocol, next.BaseURL)
		}
		if err != nil {
			a.profileSettingsError(aiErrorMessage(a.tr, err))
			return
		}
		key = ""
	case config.AICredentialSourceEnv:
		next.APIKeyEnvVar = strings.TrimSpace(d.env.Peek())
		if !aiEnvVarNameRe.MatchString(next.APIKeyEnvVar) {
			a.profileSettingsError(a.tr.T("settings.ai.err_env_var_invalid"))
			return
		}
		next.CredentialTarget = target.Target
		key = ""
	case config.AICredentialSourceNone:
		if !aiKeylessAllowed(next.Protocol, next.BaseURL) {
			a.profileSettingsError(a.tr.T("settings.ai.err_keyless_not_loopback"))
			return
		}
		key = ""
	default:
		a.profileSettingsError(a.tr.T("settings.ai.err_cred_source_required"))
		return
	}
	id := d.id
	if id == "" {
		id, err = secret.NewID()
		if err != nil {
			a.profileSettingsError(a.tr.T("settings.ai.profile_save_failed"))
			return
		}
	}
	oldDigest := aiProfileCredentialDigest(prev)
	if prev.CredentialRef != nil && !prev.CredentialRef.Equal(next.CredentialRef) && oldDigest == "" {
		a.profileSettingsError(a.tr.T("settings.ai.profile_unknown_binding"))
		return
	}
	secrets := a.collectActiveAISecretValues()
	secrets = append(secrets, key, session.APIKey)
	if a.settingsDlg.Open {
		for _, value := range secrets {
			if value != "" && strings.Contains(a.settingsDlg.aiInstructionsSig.Peek(), value) {
				a.profileSettingsError(a.tr.T("settings.ai.err_instructions_has_key"))
				return
			}
		}
	}
	a.publishAIProfile(id, prev, d.exists, &next, key, session, oldDigest, secrets)
}

func aiProfileCredentialDigest(profile config.AIProfile) string {
	if profile.CredentialTarget == "" {
		return ""
	}
	return aiStoredTargetDigest(profile.WithPreferences(config.AIConfig{}))
}

func (a *App) confirmDeleteAIProfile() {
	d := &a.aiProfileDlg
	if d.busy || !d.exists {
		return
	}
	id, expected := d.id, d.base
	a.openConfirmDialog(ConfirmDialogState{
		Open: true, Title: a.tr.Tf("settings.ai.profile_delete_title", a.aiProfileName(expected)),
		Message:      a.tr.T("settings.ai.profile_delete_detail"),
		ConfirmLabel: a.tr.T("settings.ai.profile_delete_action"),
		Destructive:  true,
		OnConfirm: func() {
			if !d.open.Peek() || d.id != id {
				return
			}
			digest := aiProfileCredentialDigest(expected)
			if expected.CredentialRef != nil && digest == "" {
				a.profileSettingsError(a.tr.T("settings.ai.profile_unknown_binding"))
				return
			}
			a.publishAIProfile(id, expected, true, nil, "", aiSessionCredential{}, digest, nil)
		},
	})
}

func (a *App) publishAIProfile(id string, expected config.AIProfile, exists bool, next *config.AIProfile, key string, session aiSessionCredential, oldDigest string, sensitive []string) {
	d := &a.aiProfileDlg
	a.cancelAIProfileTest()
	if d.cancel != nil {
		d.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	d.busy = true
	d.message = ""
	if id == a.cfg.AIProfileID {
		a.cancelSupersededAIRequests()
	}
	bumpSignal(&d.revision)
	locale := a.tr.T("settings.ai.profile_default")
	check := func(latest config.Config, _ bool) error {
		latest.MigrateAIProfiles()
		current, found := latest.AIProfiles[id]
		if found != exists || !current.Equal(expected) {
			return config.ErrConfigConflict
		}
		if next != nil {
			for other, p := range latest.AIProfiles {
				label := p.Name
				if label == "" {
					label = locale
				}
				if other != id && strings.EqualFold(label, next.Name) {
					return config.ErrConfigConflict
				}
			}
		}
		return nil
	}
	apply := func(latest *config.Config) {
		latest.MigrateAIProfiles()
		latest.AIProfilesMigrated = true
		if latest.AIProfiles == nil {
			latest.AIProfiles = make(map[string]config.AIProfile)
		}
		if next == nil {
			delete(latest.AIProfiles, id)
			if latest.AIProfileID == id {
				latest.AIProfileID = ""
			}
			return
		}
		latest.AIProfiles[id] = *next
	}
	a.goBG(func() {
		var saved config.Config
		var status config.PublishStatus
		var err error
		var pending bool
		if next != nil && next.CredentialSource == config.AICredentialSourceStore && key != "" {
			bytes := []byte(key)
			result := a.saveSecret(ctx, saveSecretRequest{
				Purpose: secret.PurposeAIKey, Target: aiProfileCredentialDigest(*next), ProfileID: id, OldTarget: oldDigest,
				Secret: bytes, ExpectedCipher: expected.EncryptedAPIKey, ExpectedRef: expected.CredentialRef,
				ExtraAIApply: apply, CheckConflict: check, AdditionalSensitive: sensitive,
			})
			clear(bytes)
			saved, status, err, pending = result.Config, result.Status, result.Err, result.CleanupPending
		} else {
			result := a.commitConfig(ctx, config.CommitRequest{
				Kind: config.CommitSettings, CheckConflict: check, SensitiveValues: sensitive,
				Apply: func(latest *config.Config) (bool, error) {
					apply(latest)
					if expected.CredentialRef != nil && (next == nil || !expected.CredentialRef.Equal(next.CredentialRef)) {
						latest.AddPendingCleanup(secretSlot{purpose: secret.PurposeAIKey, target: oldDigest}.pendingEntry(expected.CredentialRef))
					}
					return true, nil
				},
			})
			saved, status, err = result.Config, result.Status, result.Err
			if status == config.PublishPublished && expected.CredentialRef != nil && (next == nil || !expected.CredentialRef.Equal(next.CredentialRef)) {
				entry := secretSlot{purpose: secret.PurposeAIKey, target: oldDigest}.pendingEntry(expected.CredentialRef)
				coord, store := a.ensureConfigCoord(), a.configStore()
				cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), secretEntryLockTimeout*10)
				defer cleanupCancel()
				lock, lockErr := coord.AcquireEntryLock(cleanupCtx, entry, secretEntryLockTimeout)
				pending = true
				if lockErr == nil {
					avail := store.Available(cleanupCtx, secret.InteractionNone)
					if avail.UsesRef && string(avail.Backend) == entry.Backend {
						cleanup, delErr := a.cleanupPendingEntryLocked(cleanupCtx, coord, store, entry, secret.InteractionNone)
						pending = delErr != nil
						if delErr == nil && !cleanup.NoOp {
							saved = cleanup.Config
						}
					}
					_ = lock.Unlock()
				}
			}
		}
		a.postUI(func() {
			d.busy = false
			d.cancel = nil
			cancel()
			if status != config.PublishPublished {
				if pending {
					a.pushAIProfileCleanupNotice()
				}
				switch {
				case errors.Is(err, config.ErrConfigConflict):
					a.profileSettingsError(a.tr.T("ai.err.config_conflict"))
				case errors.Is(err, config.ErrPublishUnknown):
					a.profileSettingsError(a.tr.T("secret.status.config_unknown"))
				case errors.Is(err, config.ErrPlaintextSecret):
					a.profileSettingsError(a.tr.T("ai.err.privacy_blocked"))
				case errors.Is(err, secret.ErrUnavailable), errors.Is(err, secret.ErrUnsupportedPlatform), errors.Is(err, secret.ErrLocked), errors.Is(err, secret.ErrDenied):
					a.profileSettingsError(aiErrorMessage(a.tr, err))
				default:
					a.profileSettingsError(a.tr.T("settings.ai.profile_save_failed"))
				}
				return
			}
			a.applyAIProfilePublication(saved, id, session)
			if key != "" && a.settingsDlg.Open {
				a.settingsDlg.aiProfileKeyGuards = append(a.settingsDlg.aiProfileKeyGuards, []byte(key))
			}
			if d.open.Peek() {
				if next == nil {
					a.editAIProfile("")
				} else {
					a.closeAIProfileDialog()
				}
			}
			if pending {
				a.pushAIProfileCleanupNotice()
			} else if next != nil {
				a.pushToast(uikit.ToastSuccess, a.tr.T("settings.ai.profile_saved"))
			}
		})
	})
}

func (a *App) retryAIProfileCleanup() {
	d := &a.aiProfileDlg
	if d.busy {
		return
	}
	d.busy = true
	bumpSignal(&d.revision)
	a.retryPendingCleanupFor(secret.PurposeAIKey, "", func(_ int, remaining int, saved config.Config, rev uint64, err error) {
		d.busy = false
		if rev > 0 {
			a.cfg.PendingSecretCleanup = saved.PendingSecretCleanup
			a.cfg.Revision = rev
		}
		if err != nil || remaining > 0 {
			a.profileSettingsError(a.tr.T("secret.status.cleanup_pending"))
			return
		}
		d.message = ""
		bumpSignal(&d.revision)
		a.pushToast(uikit.ToastSuccess, a.tr.T("secret.status.cleanup_done"))
	})
}
