package config

import "context"

const MigratedAIProfileID = "default"

// AIProfile owns one endpoint and one credential. Model is the last selection
// for this profile. The other generation settings remain in Config.AI.
type AIProfile struct {
	Name             string     `json:"name"`
	Protocol         string     `json:"protocol"`
	BaseURL          string     `json:"base_url"`
	Model            string     `json:"model,omitempty"`
	CredentialSource string     `json:"credential_source,omitempty"`
	CredentialTarget string     `json:"credential_target,omitempty"`
	APIKeyEnvVar     string     `json:"api_key_env_var,omitempty"`
	EncryptedAPIKey  string     `json:"encrypted_api_key,omitempty"`
	CredentialRef    *SecretRef `json:"credential_ref,omitempty"`
}

func (p AIProfile) Equal(other AIProfile) bool {
	if !p.CredentialRef.Equal(other.CredentialRef) {
		return false
	}
	p.CredentialRef = nil
	other.CredentialRef = nil
	return p == other
}

func (p AIProfile) WithPreferences(prefs AIConfig) AIConfig {
	prefs.Protocol = p.Protocol
	prefs.BaseURL = p.BaseURL
	prefs.Model = p.Model
	prefs.CredentialSource = p.CredentialSource
	prefs.CredentialTarget = p.CredentialTarget
	prefs.APIKeyEnvVar = p.APIKeyEnvVar
	prefs.EncryptedAPIKey = p.EncryptedAPIKey
	prefs.CredentialRef = p.CredentialRef.Clone()
	return prefs
}

func (c Config) EffectiveAI() AIConfig {
	if !c.AIProfilesMigrated {
		return c.AI
	}
	p, active := c.AIProfiles[c.AIProfileID]
	if !active {
		prefs := c.AI
		prefs.Enabled = false
		return prefs
	}
	prefs := p.WithPreferences(c.AI)
	prefs.Enabled = true
	return prefs
}

// MigrateAIProfiles copies legacy credential metadata byte for byte. Runtime
// target checks still apply, so a missing or mismatched binding stays unusable.
func (c *Config) MigrateAIProfiles() bool {
	if c.AIProfilesMigrated {
		return false
	}
	old := c.AI
	if old.BaseURL == "" && old.Model == "" && old.CredentialSource == "" && old.CredentialTarget == "" && old.EncryptedAPIKey == "" && old.CredentialRef == nil && old.APIKeyEnvVar == "" && !old.Enabled {
		c.AIProfilesMigrated = true
		return true
	}
	if c.AIProfiles == nil {
		c.AIProfiles = make(map[string]AIProfile)
	}
	id := MigratedAIProfileID
	for suffix := "-legacy"; ; id += suffix {
		if _, exists := c.AIProfiles[id]; !exists {
			break
		}
	}
	c.AIProfiles[id] = AIProfile{
		Protocol: old.Protocol, BaseURL: old.BaseURL, Model: old.Model,
		CredentialSource: old.CredentialSource, CredentialTarget: old.CredentialTarget,
		APIKeyEnvVar: old.APIKeyEnvVar, EncryptedAPIKey: old.EncryptedAPIKey, CredentialRef: old.CredentialRef.Clone(),
	}
	if old.Enabled && c.AIProfileID == "" {
		c.AIProfileID = id
	}
	c.AIProfilesMigrated = true
	c.AI = (AIProfile{Protocol: AIProtocolOpenAICompat}).WithPreferences(old)
	c.AI.Enabled = false
	return true
}

// MigrateSavedAIProfiles rereads under the coordinator lock before moving the
// legacy slot. The old config survives if publication fails.
func MigrateSavedAIProfiles(path string, loaded Config) (Config, error) {
	if loaded.AIProfilesMigrated {
		return loaded, nil
	}
	if path == "" {
		return loaded, ErrNoConfigPath
	}
	result := CoordinatorForPath(path).Commit(context.Background(), CommitRequest{
		Kind:  CommitSettings,
		Apply: func(latest *Config) (bool, error) { return latest.MigrateAIProfiles(), nil },
	})
	if result.Status != PublishPublished {
		return loaded, result.Err
	}
	return result.Config, nil
}
