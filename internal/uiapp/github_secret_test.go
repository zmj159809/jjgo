package uiapp

import (
	"bytes"
	"context"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/config"
	gh "jjgo/internal/github"
	"jjgo/internal/i18n"
	"jjgo/internal/secret"
)

func TestGitHubImportRefLifecycleAndAuthInvalidation(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	store := newFakeSecretStore(secret.BackendKeychain)
	a.cfgStateMu.Lock()
	a.secretStore = store
	a.cfgStateMu.Unlock()

	aiVerBefore := a.currentAIConfigVersion()
	a.pullDlg.auth = gh.Auth{} // populate via cancel/check below
	a.pullDlg.generation = 10
	a.pullDlg.checkGeneration = 5

	a.openGitHubImportDialog()
	waitUntil(t, tt, q, "ref store availability probe", func() bool { return a.importUI.canRemember })
	tt.Frame()

	// Remember first PAT.
	const pat1 = "ghp_synthetic_ref_one_123"
	a.importUI.patSig.Set(pat1)
	a.saveGitHubPAT(false)
	waitUntil(t, tt, q, "ref save 1", func() bool {
		return !a.importUI.busy && a.cfg.GitHubPATRef != nil
	})
	ref1 := a.cfg.GitHubPATRef.Clone()
	if ref1 == nil || ref1.Backend != string(secret.BackendKeychain) || a.cfg.EncryptedGitHubPAT != "" {
		t.Fatalf("unexpected ref1 config: cipher=%q ref=%+v", a.cfg.EncryptedGitHubPAT, ref1)
	}
	if !store.hasEntry(secret.PurposeGitHubPAT, secret.GitHubTarget, ref1.ID) {
		t.Fatal("first PAT missing from fake store")
	}
	if a.pullDlg.generation <= 10 || a.pullDlg.checkGeneration <= 5 {
		t.Fatalf("expected pull auth invalidation on save: gen=%d checkGen=%d", a.pullDlg.generation, a.pullDlg.checkGeneration)
	}
	if a.currentAIConfigVersion() != aiVerBefore {
		t.Fatal("GitHub PAT save must not bump aiConfigVersion")
	}
	raw, err := os.ReadFile(a.cfgPath)
	if err != nil || bytes.Contains(raw, []byte(pat1)) {
		t.Fatal("plaintext PAT leaked into config.json")
	}

	// Replace with second PAT; old entry must be deleted.
	prevGen := a.pullDlg.generation
	const pat2 = "ghp_synthetic_ref_two_456"
	a.importUI.patSig.Set(pat2)
	a.saveGitHubPAT(false)
	waitUntil(t, tt, q, "ref replace 2", func() bool {
		return !a.importUI.busy && a.cfg.GitHubPATRef != nil && a.cfg.GitHubPATRef.ID != ref1.ID
	})
	ref2 := a.cfg.GitHubPATRef.Clone()
	if store.hasEntry(secret.PurposeGitHubPAT, secret.GitHubTarget, ref1.ID) {
		t.Fatal("replaced PAT entry was not deleted")
	}
	if !store.hasEntry(secret.PurposeGitHubPAT, secret.GitHubTarget, ref2.ID) {
		t.Fatal("replacement PAT entry missing")
	}
	if a.pullDlg.generation <= prevGen {
		t.Fatal("expected pull auth invalidation on replace")
	}
	if a.currentAIConfigVersion() != aiVerBefore {
		t.Fatal("GitHub PAT replace must not bump aiConfigVersion")
	}

	// Forget with transient delete failure clears config and surfaces notice while keeping pending record.
	store.deleteHook = func(context.Context, secret.DeleteRequest) (bool, error) {
		return true, &secret.Error{Kind: secret.ErrLocked, Backend: secret.BackendKeychain, Op: "delete", Detail: "keyring locked"}
	}
	prevGen = a.pullDlg.generation
	a.saveGitHubPAT(true)
	waitUntil(t, tt, q, "ref forget pending", func() bool {
		return !a.importUI.busy && a.cfg.GitHubPATRef == nil
	})
	if a.importUI.notice == "" || a.importUI.notice == a.tr.T("gh.updated") {
		t.Fatalf("expected cleanup-pending error notice, got %q", a.importUI.notice)
	}
	if a.pullDlg.generation <= prevGen {
		t.Fatal("expected pull auth invalidation on forget")
	}
	if a.currentAIConfigVersion() != aiVerBefore {
		t.Fatal("GitHub PAT forget must not bump aiConfigVersion")
	}
	snap := a.ensureConfigCoord().ReadSnapshot()
	if snap.State != config.StateLoaded || len(snap.Config.PendingSecretCleanup) != 1 || snap.Config.PendingSecretCleanup[0].ID != ref2.ID {
		t.Fatalf("expected pending cleanup for %s, got %+v", ref2.ID, snap.Config.PendingSecretCleanup)
	}
	if !store.hasEntry(secret.PurposeGitHubPAT, secret.GitHubTarget, ref2.ID) {
		t.Fatal("entry should remain in store after locked delete")
	}
}

func TestSettingsClearPATCancelVsSaveAndAuthInvalidation(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	store := newFakeSecretStore(secret.BackendKeychain)
	a.cfgStateMu.Lock()
	a.secretStore = store
	a.cfgStateMu.Unlock()

	res := a.saveSecret(context.Background(), saveSecretRequest{
		Purpose: secret.PurposeGitHubPAT,
		Target:  secret.GitHubTarget,
		Secret:  []byte("ghp_synthetic_settings_789"),
	})
	if res.Status != config.PublishPublished || res.Config.GitHubPATRef == nil {
		t.Fatalf("seed PAT failed: %+v", res)
	}
	a.cfg = res.Config
	ref := a.cfg.GitHubPATRef.Clone()
	aiVerBefore := a.currentAIConfigVersion()

	// Cancel path: mark ClearPAT then close settings; config and store entry must remain intact.
	a.openSettingsDialog(SettingsTabIntegrations)
	waitUntil(t, tt, q, "settings secret state loaded", func() bool {
		return a.settingsDlg.GHSecretLoaded
	})
	expectedSaved := a.tr.Tf("secret.status.saved_backend", a.tr.T("secret.backend.keychain"))
	if !tt.HasText(expectedSaved) {
		t.Fatalf("expected ref-backed PAT to show saved backend state %q, texts=%q", expectedSaved, tt.Texts())
	}
	if !tt.HasText(a.tr.T("settings.int.gh_login_label")) {
		t.Fatalf("expected gh CLI login label shown separately, texts=%q", tt.Texts())
	}
	a.settingsDlg.ClearPAT = true
	a.closeSettingsDialog()
	if a.cfg.GitHubPATRef == nil || !store.hasEntry(secret.PurposeGitHubPAT, secret.GitHubTarget, ref.ID) {
		t.Fatal("canceling settings must retain saved PAT ref and entry")
	}

	// Save path: ClearPAT commits config removal, deletes store entry, and invalidates pull auth.
	a.openSettingsDialog(SettingsTabIntegrations)
	tt.Frame()
	a.settingsDlg.ClearPAT = true
	prevGen := a.pullDlg.generation
	prevCheckGen := a.pullDlg.checkGeneration
	if !a.applySettings() {
		t.Fatalf("applySettings failed (toast=%q)", a.globalToast)
	}
	if a.cfg.GitHubPATRef != nil || a.cfg.EncryptedGitHubPAT != "" {
		t.Fatalf("expected PAT cleared from config, got cipher=%q ref=%+v", a.cfg.EncryptedGitHubPAT, a.cfg.GitHubPATRef)
	}
	if a.pullDlg.generation <= prevGen || a.pullDlg.checkGeneration <= prevCheckGen {
		t.Fatalf("expected pull auth invalidation on settings clear PAT: gen=%d/%d check=%d/%d", prevGen, a.pullDlg.generation, prevCheckGen, a.pullDlg.checkGeneration)
	}
	if a.currentAIConfigVersion() != aiVerBefore {
		t.Fatal("clearing GitHub PAT in settings must not bump aiConfigVersion")
	}
	waitUntil(t, tt, q, "settings clear PAT deletes store entry", func() bool {
		return !store.hasEntry(secret.PurposeGitHubPAT, secret.GitHubTarget, ref.ID)
	})
	// Ensure store.Delete received InteractionAllow for explicit ClearPAT save.
	store.mu.Lock()
	calls := append([]secret.DeleteRequest(nil), store.deleteCalls...)
	store.mu.Unlock()
	found := false
	for _, c := range calls {
		if c.Ref.ID == ref.ID && c.Policy == secret.InteractionAllow {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected explicit ClearPAT delete with InteractionAllow, got %+v", calls)
	}
}

func TestGitHubSecretFiveStatesAndGHLoginSeparation(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	store := newFakeSecretStore(secret.BackendKeychain)
	a.cfgStateMu.Lock()
	a.secretStore = store
	a.cfgStateMu.Unlock()

	keychainLabel := a.tr.T("secret.backend.keychain")
	savedBackendText := a.tr.Tf("secret.status.saved_backend", keychainLabel)
	notSavedText := a.tr.T("secret.status.not_saved")
	lockedText := a.tr.T("secret.status.locked")
	unavailableText := a.tr.T("secret.status.unavailable")
	pendingText := a.tr.T("secret.status.pending_cleanup")

	// 1. Not saved PAT + gh CLI signed in -> both statuses render independently.
	a.openSettingsDialog(SettingsTabIntegrations)
	waitUntil(t, tt, q, "settings diagnostics settled (not saved)", func() bool {
		return a.settingsDlg.GHSecretLoaded && !a.settingsDlg.GHChecking
	})
	a.settingsDlg.GHLogin = "octocat"
	bumpSignal(&a.settingsDlg.revSig)
	tt.Frame()
	if !tt.HasText(notSavedText) {
		t.Fatalf("expected PAT not-saved badge %q", notSavedText)
	}
	if !tt.HasText(a.tr.Tf("settings.int.gh_connected", "octocat")) {
		t.Fatalf("expected gh login status separate from unsaved PAT")
	}
	a.closeSettingsDialog()

	// Seed a ref-backed PAT without logging any synthetic secret value.
	res := a.saveSecret(context.Background(), saveSecretRequest{
		Purpose: secret.PurposeGitHubPAT,
		Target:  secret.GitHubTarget,
		Secret:  []byte("ghp_synthetic_five_states_001"),
	})
	if res.Status != config.PublishPublished || res.Config.GitHubPATRef == nil {
		t.Fatal("failed to seed synthetic PAT reference")
	}
	a.cfg = res.Config
	store.mu.Lock()
	getCallsAfterSeed := len(store.getCalls)
	store.mu.Unlock()

	// 2. Saved PAT + gh CLI signed out -> both statuses render independently.
	store.mu.Lock()
	store.avail = secret.Availability{Status: secret.StatusAvailable, Backend: secret.BackendKeychain, UsesRef: true}
	store.mu.Unlock()
	a.openSettingsDialog(SettingsTabIntegrations)
	waitUntil(t, tt, q, "settings diagnostics settled (saved)", func() bool {
		return a.settingsDlg.GHSecretLoaded && !a.settingsDlg.GHChecking
	})
	a.settingsDlg.GHLogin = ""
	bumpSignal(&a.settingsDlg.revSig)
	tt.Frame()
	if !tt.HasText(savedBackendText) {
		t.Fatalf("expected PAT saved badge %q", savedBackendText)
	}
	if !tt.HasText(a.tr.T("settings.int.gh_unavailable")) {
		t.Fatalf("expected gh unavailable status separate from saved PAT")
	}
	a.closeSettingsDialog()

	// 3. Needs unlock state.
	store.mu.Lock()
	store.avail = secret.Availability{Status: secret.StatusNeedsUnlock, Backend: secret.BackendKeychain, UsesRef: true}
	store.mu.Unlock()
	a.openSettingsDialog(SettingsTabIntegrations)
	waitUntil(t, tt, q, "settings secret state locked", func() bool {
		return a.settingsDlg.GHSecretLoaded
	})
	if !tt.HasText(lockedText) || !tt.HasText(a.tr.T("settings.int.pat_status_locked")) {
		t.Fatalf("expected locked PAT badge and detail")
	}
	a.closeSettingsDialog()

	// 4. Unavailable state.
	store.mu.Lock()
	store.avail = secret.Availability{Status: secret.StatusUnavailable, Backend: secret.BackendKeychain, UsesRef: true}
	store.mu.Unlock()
	a.openSettingsDialog(SettingsTabIntegrations)
	waitUntil(t, tt, q, "settings secret state unavailable", func() bool {
		return a.settingsDlg.GHSecretLoaded
	})
	if !tt.HasText(unavailableText) || !tt.HasText(a.tr.T("settings.int.pat_status_unavailable")) {
		t.Fatalf("expected unavailable PAT badge and detail")
	}
	a.closeSettingsDialog()

	// 5. Pending cleanup state (no active PAT, pending cleanup record present).
	ref := a.cfg.GitHubPATRef.Clone()
	a.cfg.GitHubPATRef = nil
	a.cfg.PendingSecretCleanup = []config.PendingSecretCleanup{{
		Backend: string(secret.BackendKeychain),
		Purpose: string(secret.PurposeGitHubPAT),
		Target:  secret.GitHubTarget,
		ID:      ref.ID,
	}}
	store.mu.Lock()
	store.avail = secret.Availability{Status: secret.StatusAvailable, Backend: secret.BackendKeychain, UsesRef: true}
	store.mu.Unlock()
	a.openSettingsDialog(SettingsTabIntegrations)
	waitUntil(t, tt, q, "settings secret state pending cleanup", func() bool {
		return a.settingsDlg.GHSecretLoaded
	})
	if !tt.HasText(pendingText) || !tt.HasText(a.tr.T("secret.status.stopped_pending_cleanup")) {
		t.Fatalf("expected pending-cleanup PAT badge and detail, texts=%q", tt.Texts())
	}
	if !tt.HasText(a.tr.T("settings.int.pat_retry_cleanup")) {
		t.Fatalf("expected retry cleanup button for pending PAT")
	}
	a.closeSettingsDialog()

	// Verify GitHub Import dialog also shows unified pending-cleanup badge.
	a.openGitHubImportDialog()
	waitUntil(t, tt, q, "import secret state pending cleanup", func() bool {
		return a.importUI.patStateLoaded
	})
	tt.Frame()
	if !tt.HasText(pendingText) || !tt.HasText(a.tr.T("settings.int.pat_retry_cleanup")) {
		t.Fatalf("expected GitHub Import dialog to show pending-cleanup state")
	}
	a.cancelGitHubImport()

	// Direct classification edge cases: corrupted conflict, other-platform ref, DPAPI on ref OS.
	availKeychain := secret.Availability{Status: secret.StatusAvailable, Backend: secret.BackendKeychain, UsesRef: true}
	if st := classifySecretCredentialState(availKeychain, "cipher", ref, nil, secret.PurposeGitHubPAT, secret.GitHubTarget, nil); !st.Corrupted || st.Status != secretCredUnavailable {
		t.Fatalf("expected corrupted state when both cipher and ref exist, got %+v", st)
	}
	otherRef := &config.SecretRef{Version: config.SecretRefVersionV1, Backend: string(secret.BackendSecretService), ID: ref.ID}
	if st := classifySecretCredentialState(availKeychain, "", otherRef, nil, secret.PurposeGitHubPAT, secret.GitHubTarget, nil); !st.OtherPlatform || st.Status != secretCredUnavailable {
		t.Fatalf("expected other-platform state for mismatched ref backend, got %+v", st)
	}
	if st := classifySecretCredentialState(availKeychain, "dpapi-cipher", nil, nil, secret.PurposeGitHubPAT, secret.GitHubTarget, nil); !st.OtherPlatform || st.Status != secretCredUnavailable {
		t.Fatalf("expected other-platform state for DPAPI ciphertext on ref backend, got %+v", st)
	}
	if !store.hasEntry(secret.PurposeGitHubPAT, secret.GitHubTarget, ref.ID) {
		t.Fatal("expected seeded entry to remain untouched during read-only probes")
	}
	store.mu.Lock()
	getCallsFinal := len(store.getCalls)
	store.mu.Unlock()
	if getCallsFinal != getCallsAfterSeed {
		t.Fatalf("read-only five-state probes must never call store.Get, got %d extra calls", getCallsFinal-getCallsAfterSeed)
	}
}
