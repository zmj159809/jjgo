package config

import (
	"path/filepath"
	"testing"
)

func TestAIProfileMigrationPreservesCredentials(t *testing.T) {
	for _, mode := range []string{"dpapi", "reference", "unbound", "disabled", "empty"} {
		t.Run(mode, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			cfg := DefaultConfig()
			cfg.AI.Instructions = "Global style"
			if mode != "empty" {
				cfg.AI.Protocol = AIProtocolOpenAICompat
				cfg.AI.BaseURL = "https://api.example.test/v1/"
				cfg.AI.Model = "legacy-model"
				cfg.AI.Enabled = mode != "disabled"
				cfg.AI.CredentialSource = AICredentialSourceStore
				if mode != "unbound" {
					cfg.AI.CredentialTarget = AIProtocolOpenAICompat + "\nhttps://api.example.test/v1/chat/completions"
				}
				if mode == "reference" {
					cfg.AI.CredentialRef = &SecretRef{Version: SecretRefVersionV1, Backend: SecretBackendKeychain, ID: "0123456789abcdef0123456789abcdef"}
				} else {
					cfg.AI.EncryptedAPIKey = "opaque test ciphertext"
				}
			}
			if err := Save(path, cfg); err != nil {
				t.Fatal(err)
			}
			before, err := Load(path)
			if err != nil {
				t.Fatal(err)
			}
			migrated, err := MigrateSavedAIProfiles(path, before)
			if err != nil {
				t.Fatal(err)
			}
			if !migrated.AIProfilesMigrated || migrated.AI.Instructions != before.AI.Instructions || migrated.AI.EncryptedAPIKey != "" || migrated.AI.CredentialRef != nil {
				t.Fatal("migration left legacy credentials or lost preferences")
			}
			p, found := migrated.AIProfiles[MigratedAIProfileID]
			if mode == "empty" {
				if found || migrated.AIProfileID != "" {
					t.Fatal("created profile on fresh installation")
				}
			} else if !found || p.CredentialTarget != before.AI.CredentialTarget || p.EncryptedAPIKey != before.AI.EncryptedAPIKey || !p.CredentialRef.Equal(before.AI.CredentialRef) || p.Model != before.AI.Model {
				t.Fatal("migration changed saved profile data")
			}
			if migrated.EffectiveAI().Enabled != before.AI.Enabled {
				t.Fatal("migration changed enabled state")
			}
			if mode == "reference" && !migrated.IsActiveSecretEntry(PendingSecretCleanup{Backend: p.CredentialRef.Backend, ID: p.CredentialRef.ID}) {
				t.Fatal("migrated ref eligible for deletion")
			}
			reloaded, err := Load(path)
			if err != nil {
				t.Fatal(err)
			}
			again, err := MigrateSavedAIProfiles(path, reloaded)
			if err != nil || again.Revision != reloaded.Revision || !again.AIProfiles[MigratedAIProfileID].Equal(p) {
				t.Fatal("migration should be durable and idempotent")
			}
		})
	}
}
