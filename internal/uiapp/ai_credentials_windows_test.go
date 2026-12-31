package uiapp

import (
	"context"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/secret"
)

func TestAIWindowsCredentialRestartAndClear(t *testing.T) {
	const childPath = "JJGO_TEST_AI_RESTART_CONFIG"
	if path := os.Getenv(childPath); path != "" {
		cfg, err := config.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		effective := cfg.EffectiveAI()
		cred, err := resolveAICredential(context.Background(), effective, nil, secret.NewPlatformStore(), aiCredentialResolveOptions{})
		if err != nil || cred.APIKey != aiTestSyntheticKey || effective.Model != "local-model" {
			t.Fatalf("could not recover saved credentials and model: %v", err)
		}
		return
	}
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	d := &a.settingsDlg
	open := func() {
		a.openSettingsDialog(SettingsTabIntegrations)
		waitUntil(t, tt, q, "settings", func() bool { return d.AISecretLoaded })
	}
	open()
	d.aiEnabledSig.Set(true)
	// Use the LAN endpoint throughout validation and credential binding. Only
	// the actual TCP connection is redirected to the isolated test server.
	const host = "192.168.3.127:3425"
	srv := newFakeAIServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || r.Header.Get("Authorization") != "Bearer "+aiTestSyntheticKey {
			t.Error("wrong credential or target")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/models":
			_, _ = w.Write([]byte(`{"data":[{"id":"local-model"}]}`))
		case "POST /v1/chat/completions":
			_, _ = w.Write([]byte(openAIResponseJSON("OK")))
		default:
			t.Error("unexpected request")
			w.WriteHeader(http.StatusNotFound)
		}
	})
	transport := &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", srv.Listener.Addr().String())
	}}
	t.Cleanup(transport.CloseIdleConnections)
	a.aiHTTPClient = &http.Client{Transport: transport}
	d.aiBaseURLSig.Set("http://" + host + "/v1")
	tt.Frame()
	d.aiCredSourceSig.Set(config.AICredentialSourceStore)
	tt.Frame()
	d.aiAPIKeySig.Set(aiTestSyntheticKey)
	tt.Frame()
	waitUntil(t, tt, q, "LAN models", func() bool { return len(d.modelList.items) == 1 || d.modelList.message != "" })
	if len(d.modelList.items) != 1 {
		t.Fatalf("discovery: %s", d.modelList.message)
	}
	d.aiModelSig.Set(d.modelList.items[0].ID)
	d.aiInstructionsSig.Set("accidental paste: " + aiTestSyntheticKey)
	tt.Frame()
	a.rememberAISecret()
	if d.AIBusy || d.AIErrorText == "" || a.applySettings() {
		t.Fatal("accepted key in instructions")
	}
	d.aiInstructionsSig.Set("")
	tt.Frame()
	d.Scroll.ScrollTo(0, 420)
	tt.Frame()
	label := a.tr.Tf("settings.ai.remember_backend", secretBackendLabel(a.tr, d.AISecretState.Backend))
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	waitUntil(t, tt, q, "remember", func() bool { return !d.AIBusy })
	tt.Frame()
	if d.AIStatusMsg != a.tr.T("settings.ai.save_ok") {
		t.Fatalf("remember result was lost: %s", d.AIErrorText)
	}
	if d.aiAPIKeySig.Peek() != "" || a.cfg.AI.EncryptedAPIKey == "" {
		t.Fatalf("remember failed: %s", d.AIErrorText)
	}
	a.startAITestConnection()
	waitUntil(t, tt, q, "test saved LAN credential", func() bool { return !d.AITestBusy })
	if !d.AITestOK {
		t.Fatal(d.AITestResultMsg)
	}
	d.aiInstructionsSig.Set(aiTestSyntheticKey)
	tt.Frame()
	if a.applySettings() {
		t.Fatal("accepted plaintext after remember")
	}
	d.aiInstructionsSig.Set("")
	tt.Frame()
	if !a.applySettings() {
		t.Fatal(d.AIErrorText)
	}
	a.closeSettingsDialog()
	tt.Frame()
	data, err := os.ReadFile(a.cfgPath)
	if err != nil || strings.Contains(string(data), aiTestSyntheticKey) {
		t.Fatal("unsafe config")
	}
	open()
	a.clearAISecret()
	a.closeSettingsDialog()
	tt.Frame()
	child := exec.Command(os.Args[0], "-test.run=^TestAIWindowsCredentialRestartAndClear$")
	child.Env = append(os.Environ(), childPath+"="+a.cfgPath)
	if output, err := child.CombinedOutput(); err != nil {
		t.Fatalf("restart: %v %s", err, output)
	}
	legacy, err := config.Load(a.cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	migrationPath := filepath.Join(t.TempDir(), "config.json")
	if err := config.Save(migrationPath, legacy); err != nil {
		t.Fatal(err)
	}
	migrated, err := config.MigrateSavedAIProfiles(migrationPath, legacy)
	if err != nil || !migrated.AIProfilesMigrated || migrated.AI.EncryptedAPIKey != "" || migrated.EffectiveAI().EncryptedAPIKey != legacy.AI.EncryptedAPIKey {
		t.Fatalf("migration did not preserve the original DPAPI ciphertext: %v", err)
	}
	child = exec.Command(os.Args[0], "-test.run=^TestAIWindowsCredentialRestartAndClear$")
	child.Env = append(os.Environ(), childPath+"="+migrationPath)
	if output, err := child.CombinedOutput(); err != nil {
		t.Fatalf("restart after migration: %v %s", err, output)
	}
	open()
	a.clearAISecret()
	tt.Frame()
	if !a.applySettings() {
		t.Fatal(d.AIErrorText)
	}
	saved, err := config.Load(a.cfgPath)
	if err != nil || saved.AI.EncryptedAPIKey != "" || saved.AI.CredentialSource != "" {
		t.Fatal("saved clear did not remove credential")
	}
}
