package config

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAIConfigDefaultsOptionalBoolsAndValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")

	// Legacy config missing "ai" and "config_revision" applies defaults.
	if err := os.WriteFile(path, []byte(`{"theme_id":"nord"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	snap := LoadSnapshot(path)
	if snap.State != StateLoaded || snap.Revision != 0 {
		t.Fatalf("unexpected legacy snapshot: state=%s rev=%d err=%v", snap.State, snap.Revision, snap.Err)
	}
	if snap.Config.AI.Enabled {
		t.Fatal("AI should default to disabled")
	}
	if snap.Config.AI.Protocol != AIProtocolOpenAICompat {
		t.Fatalf("Protocol = %q, want %q", snap.Config.AI.Protocol, AIProtocolOpenAICompat)
	}
	if snap.Config.AI.MaxDiffBytes != DefaultAIMaxDiffBytes || snap.Config.AI.TimeoutSec != DefaultAITimeoutSec {
		t.Fatalf("unexpected AI numeric defaults: diff=%d timeout=%d", snap.Config.AI.MaxDiffBytes, snap.Config.AI.TimeoutSec)
	}
	if !snap.Config.AI.EffectiveRedactSecrets() || snap.Config.AI.EffectiveIncludeRecentSubjects() || snap.Config.AI.EffectiveIncludeExistingDescription() {
		t.Fatalf("unexpected AI bool defaults: redact=%v subjects=%v existing=%v",
			snap.Config.AI.EffectiveRedactSecrets(),
			snap.Config.AI.EffectiveIncludeRecentSubjects(),
			snap.Config.AI.EffectiveIncludeExistingDescription(),
		)
	}

	// Explicit false for redact_secrets must survive Save/Load round-trip.
	raw := `{"ai":{"redact_secrets":false,"include_recent_subjects":true,"max_diff_bytes":4096,"timeout_sec":999}}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.AI.RedactSecrets == nil || *loaded.AI.RedactSecrets {
		t.Fatal("explicit redact_secrets=false was lost")
	}
	if !loaded.AI.EffectiveIncludeRecentSubjects() || loaded.AI.EffectiveIncludeExistingDescription() {
		t.Fatalf("unexpected AI bools: subjects=%v existing=%v",
			loaded.AI.EffectiveIncludeRecentSubjects(), loaded.AI.EffectiveIncludeExistingDescription())
	}
	if loaded.AI.MaxDiffBytes != MinAIMaxDiffBytes || loaded.AI.TimeoutSec != MaxAITimeoutSec {
		t.Fatalf("AI range clamping failed: diff=%d timeout=%d", loaded.AI.MaxDiffBytes, loaded.AI.TimeoutSec)
	}

	if err := Save(path, loaded); err != nil {
		t.Fatalf("Save: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"redact_secrets": false`) {
		t.Fatalf("serialized JSON dropped explicit false: %s", data)
	}

	// Validation checks.
	valid := DefaultAIConfig()
	valid.APIKeyEnvVar = "OPENAI_API_KEY_1"
	valid.CredentialSource = AICredentialSourceEnv
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid AIConfig rejected: %v", err)
	}
	badEnv := valid
	badEnv.APIKeyEnvVar = "1INVALID-NAME"
	if err := badEnv.Validate(); err == nil {
		t.Fatal("invalid env var name accepted")
	}
	tooLong := valid
	tooLong.Instructions = strings.Repeat("中", MaxAIInstructionsRunes+1)
	if err := tooLong.Validate(); err == nil {
		t.Fatal("overlong instructions accepted")
	}
	conflict := valid
	conflict.EncryptedAPIKey = "cipher"
	conflict.CredentialRef = &SecretRef{Version: 1, Backend: SecretBackendKeychain, ID: strings.Repeat("a", 32)}
	if err := conflict.Validate(); !errors.Is(err, ErrSecretConflict) {
		t.Fatalf("conflict err = %v, want ErrSecretConflict", err)
	}
}

func TestConfigPreservesForeignOrConflictingSecretsOnUnrelatedSaves(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	refID := strings.Repeat("b", 32)
	raw := fmt.Sprintf(`{"theme_id":"system","encrypted_github_pat":"legacy-cipher","github_pat_ref":{"version":1,"backend":"keychain","id":"%s"},"config_revision":3}`, refID)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	coord := NewCoordinator(path)
	res := coord.Commit(context.Background(), CommitRequest{
		Kind: CommitGeneralPref,
		Apply: func(latest *Config) (bool, error) {
			latest.ThemeID = "nord"
			return true, nil
		},
	})
	if res.Status != PublishPublished || res.Revision != 4 {
		t.Fatalf("unrelated commit failed: %+v", res)
	}
	if res.Config.EncryptedGitHubPAT != "legacy-cipher" || res.Config.GitHubPATRef == nil || res.Config.GitHubPATRef.ID != refID {
		t.Fatalf("unrelated save wiped existing secret fields: %+v", res.Config)
	}
	if res.AIChanged {
		t.Fatal("theme change must not set AIChanged")
	}
}

func TestRejectPlaintextSecrets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	coord := NewCoordinator(path)
	rawSecret := `sk-synth-"quote"\slash<tag>`
	res := coord.Commit(context.Background(), CommitRequest{
		Kind:            CommitSettings,
		SensitiveValues: []string{rawSecret},
		Apply: func(latest *Config) (bool, error) {
			latest.AI.Instructions = "do not leak " + rawSecret
			return true, nil
		},
	})
	if res.Status != PublishNotPublished || !errors.Is(res.Err, ErrPlaintextSecret) {
		t.Fatalf("expected ErrPlaintextSecret, got %+v", res)
	}
	if strings.Contains(res.Err.Error(), rawSecret) {
		t.Fatalf("error leaked secret: %q", res.Err.Error())
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("config file must not be written when secret leaked: %v", err)
	}
}

func TestSnapshotStatesAndRevisionValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if got := LoadSnapshot(path); got.State != StateMissing {
		t.Fatalf("missing state = %s, want %s", got.State, StateMissing)
	}

	// Negative revision fails JSON unmarshal into uint64 -> StateCorrupt.
	if err := os.WriteFile(path, []byte(`{"config_revision":-1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := LoadSnapshot(path); got.State != StateCorrupt {
		t.Fatalf("negative revision state = %s, want %s", got.State, StateCorrupt)
	}

	// Direct Save and Coordinator must refuse to overwrite corrupt config.
	if err := Save(path, DefaultConfig()); !errors.Is(err, ErrConfigCorrupt) {
		t.Fatalf("Save on corrupt config err = %v, want ErrConfigCorrupt", err)
	}

	// Previously existing file disappearing unexpectedly must block overwrite.
	validPath := filepath.Join(t.TempDir(), "existing.json")
	coord := NewCoordinator(validPath)
	first := coord.Commit(context.Background(), CommitRequest{
		Kind: CommitGeneralPref,
		Apply: func(latest *Config) (bool, error) {
			latest.ThemeID = "nord"
			return true, nil
		},
	})
	if first.Status != PublishPublished || first.Revision != 1 {
		t.Fatalf("first commit failed: %+v", first)
	}
	if err := os.Remove(validPath); err != nil {
		t.Fatal(err)
	}
	if got := coord.ReadSnapshot(); got.State != StateUnexpectedlyMissing {
		t.Fatalf("disappeared state = %s, want %s", got.State, StateUnexpectedlyMissing)
	}
	second := coord.Commit(context.Background(), CommitRequest{
		Kind: CommitGeneralPref,
		Apply: func(latest *Config) (bool, error) {
			latest.ThemeID = "dracula"
			return true, nil
		},
	})
	if second.Status != PublishNotPublished || !errors.Is(second.Err, ErrConfigMissing) {
		t.Fatalf("expected ErrConfigMissing, got %+v", second)
	}
}

func TestCoordinatorFIFOAndDebounceDiscard(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	coord := NewCoordinator(path)

	// Stale debounce submission is discarded without writing.
	rNew := coord.Commit(context.Background(), CommitRequest{
		Kind:        CommitLayout,
		DebounceKey: "layout",
		Seq:         5,
		Apply: func(latest *Config) (bool, error) {
			latest.ThemeID = "latest"
			return true, nil
		},
	})
	if rNew.Status != PublishPublished {
		t.Fatalf("newer commit failed: %+v", rNew)
	}
	rOld := coord.Commit(context.Background(), CommitRequest{
		Kind:        CommitLayout,
		DebounceKey: "layout",
		Seq:         3,
		Apply: func(latest *Config) (bool, error) {
			latest.ThemeID = "stale"
			return true, nil
		},
	})
	if rOld.Status != PublishNotPublished || !errors.Is(rOld.Err, ErrStaleCommit) {
		t.Fatalf("stale commit = %+v, want ErrStaleCommit", rOld)
	}
	if got, _ := Load(path); got.ThemeID != "latest" {
		t.Fatalf("stale commit overwrote theme: %q", got.ThemeID)
	}

	// Concurrent non-conflicting commits serialize in order without losing updates.
	const workers = 12
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := range workers {
		wg.Add(1)
		id := fmt.Sprintf("p%02d", i)
		go func() {
			defer wg.Done()
			res := coord.Commit(context.Background(), CommitRequest{
				Kind: CommitProjectHistory,
				Apply: func(latest *Config) (bool, error) {
					latest.AddOpenProject(id)
					return true, nil
				},
			})
			if res.Status != PublishPublished {
				errs <- fmt.Errorf("commit %s: %+v", id, res)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.OpenProjectIDs) != workers {
		t.Fatalf("lost concurrent updates: got %d projects (%v), want %d", len(loaded.OpenProjectIDs), loaded.OpenProjectIDs, workers)
	}
	if loaded.Revision != 1+workers {
		t.Fatalf("Revision = %d, want %d", loaded.Revision, 1+workers)
	}
}

func TestFaultInjectionPublishOutcomesAndReconcile(t *testing.T) {
	t.Run("failure_before_rename_is_not_published", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.json")
		coord := NewCoordinator(path)
		if err := Save(path, DefaultConfig()); err != nil {
			t.Fatal(err)
		}
		coord.ops.rename = func(string, string) error {
			return errors.New("injected rename failure before move")
		}
		res := coord.Commit(context.Background(), CommitRequest{
			Kind: CommitGeneralPref,
			Apply: func(latest *Config) (bool, error) {
				latest.ThemeID = "nord"
				return true, nil
			},
		})
		if res.Status != PublishNotPublished {
			t.Fatalf("status = %s, want NotPublished (err=%v)", res.Status, res.Err)
		}
		if coord.IsUnknown() {
			t.Fatal("confirmed pre-rename failure must not enter Unknown")
		}
		if got, _ := Load(path); got.ThemeID != DefaultThemeID {
			t.Fatalf("theme changed on NotPublished: %q", got.ThemeID)
		}
	})

	t.Run("rename_error_after_actual_replace_with_sync_error_reconciles_published", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.json")
		coord := NewCoordinator(path)
		if err := Save(path, DefaultConfig()); err != nil {
			t.Fatal(err)
		}
		failSync := true
		coord.ops.rename = func(oldPath, newPath string) error {
			if err := os.Rename(oldPath, newPath); err != nil {
				return err
			}
			return errors.New("post-rename FS error")
		}
		coord.ops.syncDir = func(string) error {
			if failSync {
				return errors.New("injected dir sync error")
			}
			return nil
		}
		res := coord.Commit(context.Background(), CommitRequest{
			Kind: CommitGeneralPref,
			Apply: func(latest *Config) (bool, error) {
				latest.AI.Enabled = true
				latest.AI.Model = "test-model"
				return true, nil
			},
		})
		if res.Status != PublishUnknown || !res.DirSyncFailed || !coord.IsUnknown() {
			t.Fatalf("expected PublishUnknown with DirSyncFailed, got %+v", res)
		}
		// Subsequent writes are blocked while Unknown.
		blocked := coord.Commit(context.Background(), CommitRequest{
			Kind: CommitGeneralPref,
			Apply: func(latest *Config) (bool, error) {
				latest.ThemeID = "blocked"
				return true, nil
			},
		})
		if blocked.Status != PublishUnknown || !errors.Is(blocked.Err, ErrPublishUnknown) {
			t.Fatalf("expected write blocked during Unknown, got %+v", blocked)
		}
		// First Reconcile while syncDir still fails must remain Unknown.
		stillUnk := coord.Reconcile(context.Background())
		if stillUnk.Status != PublishUnknown || !coord.IsUnknown() {
			t.Fatalf("reconcile should remain Unknown while sync fails: %+v", stillUnk)
		}
		// Once syncDir succeeds, Reconcile resolves to Published and preserves AIChanged.
		failSync = false
		rec := coord.Reconcile(context.Background())
		if rec.Status != PublishPublished || !rec.AIChanged || rec.Config.AI.Model != "test-model" || coord.IsUnknown() {
			t.Fatalf("unexpected Reconcile result: %+v", rec)
		}
	})

	t.Run("sync_error_with_corrupt_readback_stays_unknown", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.json")
		coord := NewCoordinator(path)
		if err := Save(path, DefaultConfig()); err != nil {
			t.Fatal(err)
		}
		coord.ops.syncDir = func(string) error {
			return errors.New("sync error")
		}
		res := coord.Commit(context.Background(), CommitRequest{
			Kind: CommitGeneralPref,
			Apply: func(latest *Config) (bool, error) {
				latest.ThemeID = "nord"
				return true, nil
			},
		})
		if res.Status != PublishUnknown {
			t.Fatalf("expected Unknown, got %+v", res)
		}
		// Simulate disk corruption before Reconcile.
		if err := os.WriteFile(path, []byte("{corrupt"), 0o644); err != nil {
			t.Fatal(err)
		}
		coord.ops.syncDir = func(string) error { return nil }
		rec := coord.Reconcile(context.Background())
		if rec.Status != PublishUnknown || !coord.IsUnknown() {
			t.Fatalf("corrupt config must stay Unknown: %+v", rec)
		}
	})

	t.Run("sync_error_with_base_visible_reconciles_not_published", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.json")
		coord := NewCoordinator(path)
		base := DefaultConfig()
		base.ThemeID = "base-theme"
		if err := Save(path, base); err != nil {
			t.Fatal(err)
		}
		origBytes, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		coord.ops.syncDir = func(string) error {
			return errors.New("sync error")
		}
		res := coord.Commit(context.Background(), CommitRequest{
			Kind: CommitGeneralPref,
			Apply: func(latest *Config) (bool, error) {
				latest.ThemeID = "new-theme"
				return true, nil
			},
		})
		if res.Status != PublishUnknown {
			t.Fatalf("expected Unknown, got %+v", res)
		}
		// Restore exact base bytes on disk (simulating unsynced rename lost).
		if err := os.WriteFile(path, origBytes, 0o644); err != nil {
			t.Fatal(err)
		}
		coord.ops.syncDir = func(string) error { return nil }
		rec := coord.Reconcile(context.Background())
		if rec.Status != PublishNotPublished || coord.IsUnknown() {
			t.Fatalf("expected NotPublished after base verified post-sync: %+v", rec)
		}
	})

	t.Run("unexpected_third_revision_stays_unknown", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.json")
		coord := NewCoordinator(path)
		if err := Save(path, DefaultConfig()); err != nil {
			t.Fatal(err)
		}
		coord.ops.syncDir = func(string) error {
			return errors.New("sync error")
		}
		res := coord.Commit(context.Background(), CommitRequest{
			Kind: CommitGeneralPref,
			Apply: func(latest *Config) (bool, error) {
				latest.ThemeID = "attempt"
				return true, nil
			},
		})
		if res.Status != PublishUnknown {
			t.Fatalf("expected Unknown, got %+v", res)
		}
		third := DefaultConfig()
		third.ThemeID = "third-party"
		third.Revision = 99
		data, _ := json.Marshal(third)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		coord.ops.syncDir = func(string) error { return nil }
		rec := coord.Reconcile(context.Background())
		if rec.Status != PublishUnknown || !coord.IsUnknown() {
			t.Fatalf("unmatched revision must stay Unknown: %+v", rec)
		}
	})
}

func TestCrossProcessConfigAndEntryLocks(t *testing.T) {
	if os.Getenv("JJGO_LOCK_HELPER") == "1" {
		mode := os.Getenv("JJGO_LOCK_MODE")
		cfgPath := os.Getenv("JJGO_LOCK_PATH")
		coord := NewCoordinator(cfgPath)
		switch mode {
		case "hold_entry":
			entry := PendingSecretCleanup{
				Backend: SecretBackendSecretSv,
				Purpose: SecretPurposeGitHub,
				Target:  SecretGitHubTarget,
				ID:      strings.Repeat("a", 32),
			}
			lock, err := coord.AcquireEntryLock(context.Background(), entry, 2*time.Second)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			fmt.Println("LOCKED")
			// Wait until stdin closes or parent kills us.
			buf := make([]byte, 1)
			_, _ = os.Stdin.Read(buf)
			_ = lock.Unlock()
		case "try_config_busy":
			coord.SetLockTimeout(150 * time.Millisecond)
			res := coord.Commit(context.Background(), CommitRequest{
				Kind: CommitGeneralPref,
				Apply: func(latest *Config) (bool, error) {
					latest.ThemeID = "child"
					return true, nil
				},
			})
			if !errors.Is(res.Err, ErrConfigBusy) {
				fmt.Fprintf(os.Stderr, "expected ErrConfigBusy, got %+v\n", res)
				os.Exit(3)
			}
		}
		os.Exit(0)
	}

	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	coord := NewCoordinator(cfgPath)
	entry := PendingSecretCleanup{
		Backend: SecretBackendSecretSv,
		Purpose: SecretPurposeGitHub,
		Target:  SecretGitHubTarget,
		ID:      strings.Repeat("a", 32),
	}

	// 1. Subprocess holds entry lock; parent must observe ErrEntryBusy until child exits.
	cmd := exec.Command(os.Args[0], "-test.run=^TestCrossProcessConfigAndEntryLocks$")
	cmd.Env = append(os.Environ(), "JJGO_LOCK_HELPER=1", "JJGO_LOCK_MODE=hold_entry", "JJGO_LOCK_PATH="+cfgPath)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	line := make([]byte, 16)
	n, err := stdout.Read(line)
	if err != nil || !strings.Contains(string(line[:n]), "LOCKED") {
		_ = cmd.Process.Kill()
		t.Fatalf("helper failed to report LOCKED: %q err=%v", string(line[:n]), err)
	}

	if _, err := coord.AcquireEntryLock(context.Background(), entry, 150*time.Millisecond); !errors.Is(err, ErrEntryBusy) {
		_ = stdin.Close()
		_ = cmd.Wait()
		t.Fatalf("expected ErrEntryBusy while child holds entry lock, got %v", err)
	}
	_ = stdin.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("helper exit: %v", err)
	}
	reacquired, err := coord.AcquireEntryLock(context.Background(), entry, time.Second)
	if err != nil {
		t.Fatalf("failed to reacquire entry lock after child exit: %v", err)
	}
	_ = reacquired.Unlock()

	// 2. Parent holds config lock; subprocess must report ErrConfigBusy.
	flock, err := acquireFileLock(context.Background(), coord.lockPath, time.Second, ErrConfigBusy)
	if err != nil {
		t.Fatal(err)
	}
	child := exec.Command(os.Args[0], "-test.run=^TestCrossProcessConfigAndEntryLocks$")
	child.Env = append(os.Environ(), "JJGO_LOCK_HELPER=1", "JJGO_LOCK_MODE=try_config_busy", "JJGO_LOCK_PATH="+cfgPath)
	out, err := child.CombinedOutput()
	_ = flock.Unlock()
	if err != nil {
		t.Fatalf("config busy child failed: %v (%s)", err, out)
	}
}
