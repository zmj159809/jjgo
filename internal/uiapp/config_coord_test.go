package uiapp

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/secret"
	"jjgo/internal/workspace"
)

type fakeSecretKey struct {
	purpose secret.Purpose
	account string
}

type fakeSecretStore struct {
	mu          sync.Mutex
	backend     secret.Backend
	avail       secret.Availability
	items       map[fakeSecretKey][]byte
	setHook     func(ctx context.Context, req secret.SetRequest) (bool, secret.StoredItem, error)
	getHook     func(ctx context.Context, req secret.GetRequest) (bool, []byte, error)
	deleteHook  func(ctx context.Context, req secret.DeleteRequest) (bool, error)
	deleteCalls []secret.DeleteRequest
	getCalls    []secret.GetRequest
}

func newFakeSecretStore(backend secret.Backend) *fakeSecretStore {
	return &fakeSecretStore{
		backend: backend,
		avail:   secret.Availability{Status: secret.StatusAvailable, Backend: backend, UsesRef: backend.SupportsRef()},
		items:   make(map[fakeSecretKey][]byte),
	}
}

func (f *fakeSecretStore) Available(context.Context, secret.InteractionPolicy) secret.Availability {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.avail
}

func (f *fakeSecretStore) Set(ctx context.Context, req secret.SetRequest) (secret.StoredItem, error) {
	f.mu.Lock()
	hook := f.setHook
	f.mu.Unlock()
	if hook != nil {
		handled, item, err := hook(ctx, req)
		if handled {
			return item, err
		}
	}
	if err := req.Validate(f.backend.SupportsRef()); err != nil {
		return secret.StoredItem{}, err
	}
	acct, err := secret.AccountName(req.Purpose, req.Target, req.EntryID)
	if err != nil {
		return secret.StoredItem{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	k := fakeSecretKey{purpose: req.Purpose, account: acct}
	if _, exists := f.items[k]; exists {
		return secret.StoredItem{}, &secret.Error{Kind: secret.ErrConflict, Backend: f.backend, Op: "set"}
	}
	f.items[k] = bytes.Clone(req.Secret)
	ref := secret.Ref{Version: secret.RefVersion, Backend: f.backend, ID: req.EntryID}
	return secret.StoredItem{Ref: &ref}, nil
}

func (f *fakeSecretStore) Get(ctx context.Context, req secret.GetRequest) ([]byte, error) {
	f.mu.Lock()
	f.getCalls = append(f.getCalls, req)
	hook := f.getHook
	f.mu.Unlock()
	if hook != nil {
		handled, val, err := hook(ctx, req)
		if handled {
			return val, err
		}
	}
	acct, err := secret.AccountName(req.Purpose, req.Target, req.Item.Ref.ID)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	val, ok := f.items[fakeSecretKey{purpose: req.Purpose, account: acct}]
	if !ok {
		return nil, &secret.Error{Kind: secret.ErrNotFound, Backend: f.backend, Op: "get"}
	}
	return bytes.Clone(val), nil
}

func (f *fakeSecretStore) Delete(ctx context.Context, req secret.DeleteRequest) error {
	f.mu.Lock()
	f.deleteCalls = append(f.deleteCalls, req)
	hook := f.deleteHook
	f.mu.Unlock()
	if hook != nil {
		handled, err := hook(ctx, req)
		if handled {
			return err
		}
	}
	acct, err := secret.AccountName(req.Purpose, req.Target, req.Ref.ID)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.items, fakeSecretKey{purpose: req.Purpose, account: acct})
	return nil
}

func (f *fakeSecretStore) hasEntry(purpose secret.Purpose, target, id string) bool {
	acct, err := secret.AccountName(purpose, target, id)
	if err != nil {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.items[fakeSecretKey{purpose: purpose, account: acct}]
	return ok
}

func (f *fakeSecretStore) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.items)
}

func TestQueuedLayoutSaveDoesNotClobberCredentialOrPendingCleanup(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.DefaultConfig()
	entry := cfg.UpsertProject(t.TempDir(), time.Now())
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatal(err)
	}
	store := newFakeSecretStore(secret.BackendSecretService)
	app := NewApp(Options{
		ConfigPath:  cfgPath,
		Config:      cfg,
		SecretStore: store,
		Translator:  i18n.NewTranslator(i18n.LocaleEn),
	})
	defer app.Close()

	proj := &workspace.Project{ID: entry.ID, Name: entry.Name, Path: entry.Path}
	p := newProjectUIState(proj, nil, editor.DiffSplit, ViewLog, "default")
	p.SplitSignals.Log.Set(64)
	app.syncProjectSplitRatios(p)

	// Capture the queued old layout delta (simulating a debounced write that fires after a secret publish).
	app.cfgSaveMu.Lock()
	oldDelta := cloneLayoutDeltaMap(app.cfgPendingLayout)
	oldSeq := app.cfgSaveSeq
	app.cfgSaveMu.Unlock()

	// Publish a new GitHub PAT reference AND leave a pending cleanup entry in config.json.
	newID, _ := secret.NewID()
	oldID, _ := secret.NewID()
	res := app.saveSecret(context.Background(), saveSecretRequest{
		Purpose: secret.PurposeGitHubPAT,
		Target:  secret.GitHubPATTarget(),
		EntryID: newID,
		Secret:  []byte("ghp-synthetic-new"),
	})
	if res.Status != config.PublishPublished {
		t.Fatalf("saveSecret failed: %+v", res)
	}
	pending := config.PendingSecretCleanup{
		Backend: string(secret.BackendSecretService),
		Purpose: string(secret.PurposeGitHubPAT),
		Target:  secret.GitHubPATTarget(),
		ID:      oldID,
	}
	addPending := app.commitConfig(context.Background(), config.CommitRequest{
		Kind: config.CommitSecretPrepare,
		Apply: func(latest *config.Config) (bool, error) {
			return latest.AddPendingCleanup(pending), nil
		},
	})
	if addPending.Status != config.PublishPublished {
		t.Fatalf("add pending failed: %+v", addPending)
	}

	// Now execute the queued old layout save, followed by a flush on Close.
	if lr := app.commitLayoutDeltas(oldDelta, oldSeq, true); lr.Status != config.PublishPublished {
		t.Fatalf("old layout commit failed: %+v", lr)
	}
	app.flushPendingConfigSave()

	reloaded, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.GitHubPATRef == nil || reloaded.GitHubPATRef.ID != newID {
		t.Fatalf("layout save clobbered GitHubPATRef: %+v", reloaded.GitHubPATRef)
	}
	if !reloaded.HasPendingCleanup(pending) {
		t.Fatalf("layout save clobbered pending_secret_cleanup: %+v", reloaded.PendingSecretCleanup)
	}
	gotProj, ok := reloaded.FindProject(entry.ID)
	if !ok || gotProj.SplitRatios["log"] != 64 {
		t.Fatalf("layout ratio lost: %+v", gotProj.SplitRatios)
	}
	if app.currentAIConfigVersion() != 0 {
		t.Fatalf("non-AI commits bumped aiConfigVersion: %d", app.currentAIConfigVersion())
	}
}

func TestSecretPreparePublishReplaceAndClearLifecycle(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.DefaultConfig()
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatal(err)
	}
	store := newFakeSecretStore(secret.BackendKeychain)
	app := NewApp(Options{
		ConfigPath:  cfgPath,
		Config:      cfg,
		SecretStore: store,
		Translator:  i18n.NewTranslator(i18n.LocaleEn),
	})
	defer app.Close()

	// 1. Prepare failure stops before store.Set.
	setCalled := false
	store.setHook = func(context.Context, secret.SetRequest) (bool, secret.StoredItem, error) {
		setCalled = true
		return false, secret.StoredItem{}, nil
	}
	conflictRes := app.saveSecret(context.Background(), saveSecretRequest{
		Purpose:        secret.PurposeGitHubPAT,
		Target:         secret.GitHubPATTarget(),
		Secret:         []byte("tok-conflict"),
		ExpectedCipher: "stale-cipher",
	})
	if conflictRes.Status != config.PublishNotPublished || !errors.Is(conflictRes.Err, config.ErrConfigConflict) {
		t.Fatalf("expected conflict on prepare, got %+v", conflictRes)
	}
	if setCalled || store.count() != 0 {
		t.Fatalf("store.Set must not run when prepare fails: called=%v count=%d", setCalled, store.count())
	}
	store.setHook = nil

	// 2. Save first PAT.
	id1, _ := secret.NewID()
	r1 := app.saveSecret(context.Background(), saveSecretRequest{
		Purpose: secret.PurposeGitHubPAT,
		Target:  secret.GitHubPATTarget(),
		EntryID: id1,
		Secret:  []byte("tok-synthetic-one"),
	})
	if r1.Status != config.PublishPublished || r1.CleanupPending {
		t.Fatalf("first save failed: %+v", r1)
	}
	if !store.hasEntry(secret.PurposeGitHubPAT, secret.GitHubPATTarget(), id1) {
		t.Fatal("first entry missing in store")
	}

	// Verify plaintext secret never hits config.json.
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("tok-synthetic-one")) {
		t.Fatal("plaintext secret leaked into config.json")
	}

	// 3. Replace with second PAT -> id1 deleted and removed from pending_secret_cleanup.
	id2, _ := secret.NewID()
	r2 := app.saveSecret(context.Background(), saveSecretRequest{
		Purpose:     secret.PurposeGitHubPAT,
		Target:      secret.GitHubPATTarget(),
		EntryID:     id2,
		Secret:      []byte("tok-synthetic-two"),
		ExpectedRef: r1.Config.GitHubPATRef,
	})
	if r2.Status != config.PublishPublished || r2.CleanupPending {
		t.Fatalf("replace save failed: %+v", r2)
	}
	if store.hasEntry(secret.PurposeGitHubPAT, secret.GitHubPATTarget(), id1) {
		t.Fatal("replaced old entry id1 was not deleted")
	}
	if !store.hasEntry(secret.PurposeGitHubPAT, secret.GitHubPATTarget(), id2) {
		t.Fatal("new entry id2 missing in store")
	}
	if len(r2.Config.PendingSecretCleanup) != 0 {
		t.Fatalf("expected empty pending cleanup, got %+v", r2.Config.PendingSecretCleanup)
	}

	// 4. Clear PAT when store.Delete fails -> ConfigCleared=true, CleanupPending=true.
	store.deleteHook = func(context.Context, secret.DeleteRequest) (bool, error) {
		return true, &secret.Error{Kind: secret.ErrUnavailable, Backend: secret.BackendKeychain, Op: "delete"}
	}
	clr := app.clearSecret(context.Background(), clearSecretRequest{
		Purpose:     secret.PurposeGitHubPAT,
		Target:      secret.GitHubPATTarget(),
		ExpectedRef: r2.Config.GitHubPATRef,
		Policy:      secret.InteractionAllow,
	})
	if !clr.ConfigCleared || !clr.CleanupPending {
		t.Fatalf("expected ConfigCleared+CleanupPending on delete failure, got %+v", clr)
	}
	if clr.Config.GitHubPATRef != nil || len(clr.Config.PendingSecretCleanup) != 1 {
		t.Fatalf("unexpected cleared config state: %+v", clr.Config)
	}

	// 5. Recovery retry succeeds and removes pending record.
	store.deleteHook = nil
	deleted, pending := app.recoverPendingSecrets(context.Background())
	if deleted != 1 || pending != 0 {
		t.Fatalf("recoverPendingSecrets = (%d, %d), want (1, 0)", deleted, pending)
	}
	if store.count() != 0 {
		t.Fatalf("store should be empty after recovery, count=%d", store.count())
	}
	after, _ := config.Load(cfgPath)
	if len(after.PendingSecretCleanup) != 0 {
		t.Fatalf("pending cleanup record remained after recovery: %+v", after.PendingSecretCleanup)
	}
}

func TestSecretReadbackMismatchAndLateWriteCancel(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	if err := config.Save(cfgPath, config.DefaultConfig()); err != nil {
		t.Fatal(err)
	}
	store := newFakeSecretStore(secret.BackendSecretService)
	app := NewApp(Options{
		ConfigPath:  cfgPath,
		Config:      config.DefaultConfig(),
		SecretStore: store,
		Translator:  i18n.NewTranslator(i18n.LocaleEn),
	})
	defer app.Close()

	// 1. Readback mismatch deletes unused entry and keeps config clean.
	store.getHook = func(context.Context, secret.GetRequest) (bool, []byte, error) {
		return true, []byte("corrupted-value"), nil
	}
	badID, _ := secret.NewID()
	res := app.saveSecret(context.Background(), saveSecretRequest{
		Purpose: secret.PurposeGitHubPAT,
		Target:  secret.GitHubPATTarget(),
		EntryID: badID,
		Secret:  []byte("expected-value"),
	})
	if res.Status != config.PublishNotPublished || !errors.Is(res.Err, secret.ErrReadbackMismatch) || res.CleanupPending {
		t.Fatalf("expected clean readback mismatch abort, got %+v", res)
	}
	if store.count() != 0 {
		t.Fatalf("unused entry leaked after readback mismatch: %d", store.count())
	}
	store.getHook = nil

	// While Set is still executing, no additional Delete may have been issued yet.
	store.mu.Lock()
	delCountBefore := len(store.deleteCalls)
	store.mu.Unlock()
	setStarted := make(chan struct{})
	releaseSet := make(chan struct{})
	var releaseOnce sync.Once
	releaseFn := func() { releaseOnce.Do(func() { close(releaseSet) }) }
	defer func() {
		releaseFn()
		app.secretWorkersWG.Wait()
	}()
	lateID, _ := secret.NewID()
	store.setHook = func(_ context.Context, req secret.SetRequest) (bool, secret.StoredItem, error) {
		close(setStarted)
		<-releaseSet
		acct, _ := secret.AccountName(req.Purpose, req.Target, req.EntryID)
		store.mu.Lock()
		store.items[fakeSecretKey{purpose: req.Purpose, account: acct}] = bytes.Clone(req.Secret)
		store.mu.Unlock()
		ref := secret.Ref{Version: secret.RefVersion, Backend: secret.BackendSecretService, ID: req.EntryID}
		return true, secret.StoredItem{Ref: &ref}, nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan saveSecretResult, 1)
	go func() {
		done <- app.saveSecret(ctx, saveSecretRequest{
			Purpose: secret.PurposeGitHubPAT,
			Target:  secret.GitHubPATTarget(),
			EntryID: lateID,
			Secret:  []byte("late-synthetic-token"),
		})
	}()
	<-setStarted
	cancel()
	lateRes := <-done
	if !errors.Is(lateRes.Err, context.Canceled) || !lateRes.CleanupPending {
		t.Fatalf("expected canceled + pending cleanup, got %+v", lateRes)
	}
	store.mu.Lock()
	delCount := len(store.deleteCalls)
	store.mu.Unlock()
	if delCount != delCountBefore {
		t.Fatalf("must wait for late Set to finish before deleting, got %d new deletes", delCount-delCountBefore)
	}
	releaseFn()
	app.secretWorkersWG.Wait()
	if store.hasEntry(secret.PurposeGitHubPAT, secret.GitHubPATTarget(), lateID) {
		t.Fatal("late-written entry was not cleaned up after worker returned")
	}
	loaded, _ := config.Load(cfgPath)
	if loaded.GitHubPATRef != nil || len(loaded.PendingSecretCleanup) != 0 {
		t.Fatalf("expected clean config after late write cleanup, got %+v", loaded)
	}
}

func TestSecretRecoveryRespectsActiveForeignAndLockedEntries(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	store := newFakeSecretStore(secret.BackendSecretService)
	activeID, _ := secret.NewID()
	foreignID, _ := secret.NewID()
	staleID, _ := secret.NewID()

	cfg := config.DefaultConfig()
	cfg.GitHubPATRef = &config.SecretRef{Version: 1, Backend: string(secret.BackendSecretService), ID: activeID}
	// Put activeID, a foreign-platform entry, and a genuine stale entry into PendingSecretCleanup.
	activePending := config.PendingSecretCleanup{Backend: string(secret.BackendSecretService), Purpose: string(secret.PurposeGitHubPAT), Target: secret.GitHubPATTarget(), ID: activeID}
	foreignPending := config.PendingSecretCleanup{Backend: string(secret.BackendKeychain), Purpose: string(secret.PurposeGitHubPAT), Target: secret.GitHubPATTarget(), ID: foreignID}
	stalePending := config.PendingSecretCleanup{Backend: string(secret.BackendSecretService), Purpose: string(secret.PurposeGitHubPAT), Target: secret.GitHubPATTarget(), ID: staleID}
	cfg.PendingSecretCleanup = []config.PendingSecretCleanup{activePending, foreignPending, stalePending}
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatal(err)
	}
	_, _ = store.Set(context.Background(), secret.SetRequest{Purpose: secret.PurposeGitHubPAT, Target: secret.GitHubPATTarget(), EntryID: activeID, Secret: []byte("active")})
	_, _ = store.Set(context.Background(), secret.SetRequest{Purpose: secret.PurposeGitHubPAT, Target: secret.GitHubPATTarget(), EntryID: staleID, Secret: []byte("stale")})

	app := NewApp(Options{
		ConfigPath:  cfgPath,
		Config:      cfg,
		SecretStore: store,
		Translator:  i18n.NewTranslator(i18n.LocaleEn),
	})
	defer app.Close()

	// Locked store skips cleanup without deleting anything.
	store.avail.Status = secret.StatusNeedsUnlock
	deleted, pending := app.recoverPendingSecrets(context.Background())
	if deleted != 0 || pending != 0 || !store.hasEntry(secret.PurposeGitHubPAT, secret.GitHubPATTarget(), staleID) {
		t.Fatalf("locked store must skip cleanup: deleted=%d pending=%d", deleted, pending)
	}

	// Available store deletes ONLY staleID; activeID and foreignID stay untouched.
	store.avail.Status = secret.StatusAvailable
	deleted, pending = app.recoverPendingSecrets(context.Background())
	if deleted != 1 || pending != 2 {
		t.Fatalf("recoverPendingSecrets = (%d, %d), want (1, 2)", deleted, pending)
	}
	if !store.hasEntry(secret.PurposeGitHubPAT, secret.GitHubPATTarget(), activeID) {
		t.Fatal("recovery must never delete active ref")
	}
	if store.hasEntry(secret.PurposeGitHubPAT, secret.GitHubPATTarget(), staleID) {
		t.Fatal("stale entry was not deleted")
	}
	after, _ := config.Load(cfgPath)
	if !after.HasPendingCleanup(foreignPending) || after.HasPendingCleanup(stalePending) {
		t.Fatalf("unexpected pending cleanup list after recovery: %+v", after.PendingSecretCleanup)
	}
}

func TestSettingsConflictDoesNotOverwriteConcurrentEdit(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.DefaultConfig()
	cfg.Locale = i18n.LocaleEn
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatal(err)
	}
	app := NewApp(Options{
		ConfigPath: cfgPath,
		Config:     cfg,
		Translator: i18n.NewTranslator(i18n.LocaleEn),
	})
	defer func() {
		app.Close()
		app.WaitIdle()
	}()

	app.openSettingsDialog(SettingsTabAppearance)
	app.settingsDlg.ThemeID = "nord"
	app.previewSettings()

	// Concurrent external edit updates ThemeID on disk before user clicks Save.
	ext := cfg.Clone()
	ext.ThemeID = "dracula"
	if err := config.Save(cfgPath, ext); err != nil {
		t.Fatal(err)
	}

	if app.applySettings() {
		t.Fatal("expected applySettings to reject conflicting settings update")
	}
	after, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if after.ThemeID != "dracula" {
		t.Fatalf("conflicting save overwrote ThemeID: got %q, want dracula", after.ThemeID)
	}
	if app.cfg.ThemeID != config.DefaultConfig().ThemeID {
		t.Fatalf("failed save did not revert live preview theme: %q", app.cfg.ThemeID)
	}
}

func TestAIConfigVersionTracksOnlyAIFields(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	app := NewApp(Options{
		ConfigPath: cfgPath,
		Config:     config.DefaultConfig(),
		Translator: i18n.NewTranslator(i18n.LocaleEn),
	})
	defer app.Close()

	app.setTheme("nord")
	if v := app.currentAIConfigVersion(); v != 0 {
		t.Fatalf("theme change bumped aiConfigVersion to %d", v)
	}
	res := app.commitConfig(context.Background(), config.CommitRequest{
		Kind: config.CommitSettings,
		Apply: func(latest *config.Config) (bool, error) {
			latest.AI.Model = "synthetic-model"
			return true, nil
		},
	})
	if res.Status != config.PublishPublished || !res.AIChanged {
		t.Fatalf("AI commit failed: %+v", res)
	}
	if v := app.currentAIConfigVersion(); v != 1 {
		t.Fatalf("aiConfigVersion = %d, want 1", v)
	}
	if !strings.Contains(string(mustReadFile(t, cfgPath)), `"synthetic-model"`) {
		t.Fatal("AI model not persisted")
	}
}

func TestSecretPublishUnknownPreservesBothEntriesAndPausesRecovery(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	if err := config.Save(cfgPath, config.DefaultConfig()); err != nil {
		t.Fatal(err)
	}
	store := newFakeSecretStore(secret.BackendKeychain)
	app := NewApp(Options{
		ConfigPath:  cfgPath,
		Config:      config.DefaultConfig(),
		SecretStore: store,
		Translator:  i18n.NewTranslator(i18n.LocaleEn),
	})
	defer app.Close()

	oldID, _ := secret.NewID()
	r1 := app.saveSecret(context.Background(), saveSecretRequest{
		Purpose: secret.PurposeGitHubPAT,
		Target:  secret.GitHubPATTarget(),
		EntryID: oldID,
		Secret:  []byte("tok-old-synthetic"),
	})
	if r1.Status != config.PublishPublished {
		t.Fatalf("seed save failed: %+v", r1)
	}

	// Inject PublishUnknown right after the publish commit runs (modeling post-rename dir sync error).
	app.cfgPostCommitHook = func(kind config.CommitKind, res config.PublishResult) config.PublishResult {
		if kind == config.CommitSecretPublish {
			return config.PublishResult{
				Status:        config.PublishUnknown,
				DirSyncFailed: true,
				Err:           errors.New("injected post-rename sync error"),
			}
		}
		return res
	}
	newID, _ := secret.NewID()
	r2 := app.saveSecret(context.Background(), saveSecretRequest{
		Purpose:     secret.PurposeGitHubPAT,
		Target:      secret.GitHubPATTarget(),
		EntryID:     newID,
		Secret:      []byte("tok-new-synthetic"),
		ExpectedRef: r1.Config.GitHubPATRef,
	})
	if r2.Status != config.PublishUnknown || !r2.CleanupPending || !app.isConfigUnknown() {
		t.Fatalf("expected PublishUnknown preserving entries, got %+v", r2)
	}
	if !store.hasEntry(secret.PurposeGitHubPAT, secret.GitHubPATTarget(), oldID) ||
		!store.hasEntry(secret.PurposeGitHubPAT, secret.GitHubPATTarget(), newID) {
		t.Fatal("PublishUnknown must preserve BOTH old and new credential entries")
	}

	// Recovery must skip while Unknown.
	deleted, _ := app.recoverPendingSecrets(context.Background())
	if deleted != 0 {
		t.Fatalf("recovery deleted %d entries while Unknown", deleted)
	}
	// Further saveSecret attempts must pause while Unknown.
	blockedID, _ := secret.NewID()
	blocked := app.saveSecret(context.Background(), saveSecretRequest{
		Purpose:     secret.PurposeGitHubPAT,
		Target:      secret.GitHubPATTarget(),
		EntryID:     blockedID,
		Secret:      []byte("tok-blocked-synthetic"),
		ExpectedRef: r1.Config.GitHubPATRef,
	})
	if blocked.Status != config.PublishUnknown || !errors.Is(blocked.Err, config.ErrPublishUnknown) {
		t.Fatalf("expected blocked save while Unknown, got %+v", blocked)
	}

	// Once Reconcile confirms the published config, recovery cleans ONLY the old entry.
	app.cfgPostCommitHook = nil
	rec := app.reconcileConfig(context.Background())
	if rec.Status != config.PublishPublished || app.isConfigUnknown() {
		t.Fatalf("reconcile failed: %+v", rec)
	}
	deleted, pending := app.recoverPendingSecrets(context.Background())
	if deleted != 1 || pending != 0 {
		t.Fatalf("post-reconcile recovery = (%d, %d), want (1, 0)", deleted, pending)
	}
	if store.hasEntry(secret.PurposeGitHubPAT, secret.GitHubPATTarget(), oldID) {
		t.Fatal("old replaced entry should have been deleted after reconcile")
	}
	if !store.hasEntry(secret.PurposeGitHubPAT, secret.GitHubPATTarget(), newID) {
		t.Fatal("new active entry must remain after reconcile")
	}
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
