package uiapp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/secret"
	"jjgo/internal/theme"
	"jjgo/internal/uikit/command"
)

func TestAIProfilesEndToEnd_Slow(t *testing.T) {
	markSlowTest(t)
	const teamKey = "test-team-placeholder-82"
	const personalKey = "test-personal-placeholder-61"
	const instructions = "Use a concise Chinese subject."
	const sensitiveFileMarker = "PROFILE_TEST_ENV_VALUE"
	const patchToken = "sk-profile-test-placeholder-01234567890123456789"
	const listedTestModel = "test-from-list"
	const typedTestModel = "test-typed-manually"
	var listCalls, generationCalls, probeCalls atomic.Int32
	srv := newFakeAIServer(t, func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		model := ""
		switch auth {
		case "Bearer " + teamKey:
			model = "team-model"
		case "Bearer " + personalKey:
			model = "personal-model"
		default:
			t.Error("unexpected credential")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/models":
			listCalls.Add(1)
			if r.ContentLength != 0 {
				t.Error("model discovery sent a body")
			}
			_, _ = io.WriteString(w, `{"data":[{"id":"`+model+`"},{"id":"`+listedTestModel+`"}]}`)
		case "POST /v1/chat/completions":
			body, err := io.ReadAll(r.Body)
			if strings.Contains(string(body), "Reply with OK.") {
				wantModel := listedTestModel
				if probeCalls.Add(1) == 2 {
					wantModel = typedTestModel
				}
				var payload struct{ Model string }
				if err != nil || json.Unmarshal(body, &payload) != nil || payload.Model != wantModel || auth != "Bearer "+personalKey || strings.Contains(string(body), instructions) {
					t.Error("connection probe did not use only the selected account and model")
				}
				_, _ = io.WriteString(w, openAIResponseJSON("OK"))
				return
			}
			generationCalls.Add(1)
			if err != nil || !strings.Contains(string(body), model) || !strings.Contains(string(body), instructions) {
				t.Error("generation did not use selected profile and shared instructions")
			}
			if !strings.Contains(string(body), "PROFILE_SELECTED") || !strings.Contains(string(body), "PROFILE_WHOLE_FILE") || !strings.Contains(string(body), "[REDACTED_SECRET]") {
				t.Error("generation omitted selected changes or expected redaction")
			}
			assertTextFreeOfSecrets(t, "profile generation", string(body), teamKey, personalKey, patchToken, sensitiveFileMarker, "PROFILE_UNSELECTED", ".env")
			_, _ = io.WriteString(w, openAIResponseJSON("fix: update hello line"))
		default:
			t.Error("unexpected model endpoint")
		}
	})
	store := newFakeSecretStore(secret.BackendKeychain)
	a, tt, q := newTestAppWithOptions(t, i18n.LocaleEn, func(opts *Options) {
		opts.Config.AIProfilesMigrated = true
		opts.Config.AI.Instructions = instructions
		opts.SecretStore = store
	})
	a.openSettingsDialog(SettingsTabIntegrations)
	d := &a.settingsDlg
	mgr := &a.aiProfileDlg
	a.openAIProfileDialog()
	tt.Frame()
	fillNew := func(name, key string) {
		t.Helper()
		mgr.name.Set(name)
		mgr.address.Set(srv.URL + "/v1")
		mgr.key.Set(key)
		tt.Frame()
		if err := tt.Click(a.tr.T("dialog.save")); err != nil {
			t.Fatal(err)
		}
		waitUntil(t, tt, q, "profile saved", func() bool { return !mgr.busy })
		if mgr.message != "" || mgr.open.Peek() {
			t.Fatalf("profile save failed: %q", mgr.message)
		}
	}
	fillNew("Team", teamKey)
	a.openAIProfileDialog()
	tt.Frame()
	if err := tt.Click(a.tr.T("settings.ai.profile_add")); err != nil {
		t.Fatal(err)
	}
	fillNew("Personal", personalKey)
	d.aiInstructionsSig.Set(instructions + " " + teamKey)
	tt.Frame()
	if a.applySettings() {
		t.Fatal("settings accepted a previously saved key in the shared instructions")
	}
	d.aiInstructionsSig.Set(instructions)
	tt.Frame()
	ids := make(map[string]string)
	for id, p := range a.cfg.AIProfiles {
		ids[p.Name] = id
	}
	team, personal := ids["Team"], ids["Personal"]
	if team == "" || personal == "" || store.count() != 2 {
		t.Fatal("profiles should own independent entries")
	}

	selectModel := func(id, want string) {
		t.Helper()
		d.aiProfileIDSig.Set(id)
		tt.Frame()
		if d.aiProfileID != id {
			t.Fatal("profile selector did not change the form")
		}
		waitUntil(t, tt, q, "model discovery", func() bool { return d.modelList.cancel == nil })
		if len(d.modelList.items) != 2 || d.modelList.items[0].ID != want {
			t.Fatalf("wrong model list for profile: %s", d.modelList.message)
		}
		d.aiModelSig.Set(want)
		tt.Frame()
	}
	selectModel(team, "team-model")
	selectModel(personal, "personal-model")
	d.aiProfileIDSig.Set(team)
	tt.Frame()
	if d.aiModelSig.Peek() != "team-model" || d.aiInstructionsSig.Peek() != instructions {
		t.Fatal("selection did not restore model or preserve global instruction")
	}
	a.openAIProfileDialog()
	tt.Frame()
	mgr.name.Set("Team draft name")
	tt.Frame()
	if err := tt.Click(a.tr.T("dialog.cancel")); err != nil {
		t.Fatal(err)
	}
	if a.cfg.AIProfiles[team].Name != "Team" {
		t.Fatal("cancel published a profile edit")
	}
	a.openAIProfileDialog()
	mgr.name.Set("Team Gateway")
	tt.Frame()
	if err := tt.Click(a.tr.T("dialog.save")); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "profile renamed", func() bool { return !mgr.busy })
	if a.cfg.AIProfiles[team].Name != "Team Gateway" || store.count() != 2 {
		t.Fatal("renaming a profile should keep its system credential")
	}
	if !a.applySettings() {
		t.Fatal(d.AIErrorText)
	}
	a.closeSettingsDialog()

	saved, err := config.Load(a.cfgPath)
	if err != nil || saved.AIProfileID != team || saved.AIProfiles[team].Model != "team-model" || saved.AIProfiles[personal].Model != "personal-model" {
		t.Fatalf("failed to reload models: %v", err)
	}
	raw, err := os.ReadFile(a.cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	assertTextFreeOfSecrets(t, "profile config", string(raw), teamKey, personalKey)
	reloaded, tt2, q2 := newTestAppWithOptions(t, i18n.LocaleEn, func(opts *Options) { opts.Config = saved; opts.SecretStore = store })
	click := func(label string) {
		t.Helper()
		if err := tt2.Click(label); err != nil {
			t.Fatal(err)
		}
		tt2.Frame()
	}
	reloaded.openSettingsDialog(SettingsTabIntegrations)
	reloaded.openAIProfileDialog()
	reloaded.editAIProfile(personal)
	tt2.Frame()
	click(reloaded.tr.T("settings.ai.test_btn"))
	connection := &reloaded.aiProfileDlg.test
	if !connection.open.Peek() || connection.model.Peek() != "personal-model" || probeCalls.Load() != 0 {
		t.Fatal("test dialog must prefill the saved model without starting a probe")
	}
	click(reloaded.tr.T("settings.ai.models_pick"))
	waitUntil(t, tt2, q2, "test model discovery", func() bool { return len(connection.list.items) == 2 })
	tt2.Type("from-list")
	tt2.Frame()
	click(listedTestModel)
	click(reloaded.tr.T("settings.ai.profile_test_start"))
	waitUntil(t, tt2, q2, "listed model probe", func() bool { return connection.cancel == nil })
	if !connection.ok || probeCalls.Load() != 1 {
		t.Fatalf("listed model test failed: %s", connection.message)
	}
	if err := tt2.Focus(reloaded.tr.T("settings.ai.profile_test_model_input")); err != nil {
		t.Fatal(err)
	}
	tt2.Key(0, ui.KeyEnd)
	for range len(listedTestModel) {
		tt2.Key(0, ui.KeyBackspace)
	}
	tt2.Type(typedTestModel)
	tt2.Frame()
	if connection.model.Peek() != typedTestModel {
		t.Fatalf("test model field did not accept manual input: %q", connection.model.Peek())
	}
	click(reloaded.tr.T("settings.ai.profile_test_start"))
	waitUntil(t, tt2, q2, "manually entered model probe", func() bool { return connection.cancel == nil })
	if !connection.ok || probeCalls.Load() != 2 {
		t.Fatalf("manual model test failed: %s", connection.message)
	}
	click(reloaded.tr.T("dialog.cancel"))
	if connection.open.Peek() || !reloaded.aiProfileDlg.open.Peek() {
		t.Fatal("closing the test should return to profile management")
	}
	click(reloaded.tr.T("settings.ai.test_btn"))
	if connection.model.Peek() != "personal-model" {
		t.Fatal("the temporary test model survived reopening the dialog")
	}
	reloaded.closeSettingsDialog()
	afterProbe, err := config.Load(reloaded.cfgPath)
	if err != nil || afterProbe.AIProfileID != team || afterProbe.AIProfiles[personal].Model != "personal-model" || afterProbe.AIProfiles[team].Model != "team-model" {
		t.Fatalf("test changed the stored profile or model: %v", err)
	}
	repo := filepath.Join(t.TempDir(), "repo")
	copyTestDir(t, createRealTestRepo(t), repo)
	for name, content := range map[string]string{
		"hello.txt": "PROFILE_SELECTED\nPROFILE_UNSELECTED\n",
		"whole.txt": "PROFILE_WHOLE_FILE\nTOKEN=" + patchToken + "\n",
		".env":      "TOKEN=" + sensitiveFileMarker + "\n",
	} {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	reloaded.OpenDirectory(repo)
	waitUntil(t, tt2, q2, "reopened test repo", func() bool { p := reloaded.activeProject(); return p != nil && !p.Loading && p.WorkingCopy != nil })
	p := reloaded.activeProject()
	reloaded.openWCAIPreview(p)
	waitUntil(t, tt2, q2, "team preview", func() bool { return reloaded.aiPreview.Open })
	reloaded.openSettingsDialog(SettingsTabIntegrations)
	reloaded.settingsDlg.aiProfileIDSig.Set(personal)
	tt2.Frame()
	if !reloaded.applySettings() {
		t.Fatal(reloaded.settingsDlg.AIErrorText)
	}
	reloaded.closeSettingsDialog()
	if !reloaded.aiPreview.Stale {
		t.Fatal("switching same-endpoint accounts must invalidate preview")
	}
	reloaded.confirmAIPreviewSend()
	if generationCalls.Load() != 0 {
		t.Fatal("stale preview sent a request")
	}
	reloaded.closeAIPreview()
	diff, err := p.Project.Client.DiffSingleFileGit(context.Background(), p.OpID, p.WorkingCopy.CommitID, "hello.txt", 65536)
	if err != nil {
		t.Fatal(err)
	}
	patches, err := editor.ParsePatch(diff.Patch)
	if err != nil || len(patches) != 1 || len(patches[0].Hunks) != 1 || len(patches[0].Hunks[0].Lines) < 2 {
		t.Fatalf("could not prepare partial selection: %v", err)
	}
	mask := make([]bool, len(patches[0].Hunks[0].Lines))
	mask[len(mask)-2] = true
	reloaded.rememberPartialChange(p, jj.PartialChange{OpID: p.OpID, CommitID: p.WorkingCopy.CommitID, Path: "hello.txt", Patch: patches[0], SelectedLines: [][]bool{mask}})
	reloaded.setWCFileChecked(p, "whole.txt", true)
	reloaded.setWCFileChecked(p, ".env", true)
	reloaded.startWCAIGenerate(p)
	waitUntil(t, tt2, q2, "generate using personal profile", func() bool { return !p.WCAIDraft.isBusy() })
	if generationCalls.Load() != 1 || p.currentWCDescText() != "fix: update hello line" {
		t.Fatalf("generation failed: %v", p.WCAIDraft.ErrorKind)
	}
	reloaded.setWCFileChecked(p, ".env", false)
	reloaded.execCommit(p, p.currentWCDescText())
	tt2.Frame()
	if err := tt2.Click(reloaded.tr.T("ai.review.commit")); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt2, q2, "commit", func() bool { return !p.writing && !p.Loading })
	cmd := exec.Command("jj", "show", "-r", "@-", "--git")
	cmd.Dir = repo
	body, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(body), "fix: update hello line") || !strings.Contains(string(body), "PROFILE_SELECTED") || !strings.Contains(string(body), "PROFILE_WHOLE_FILE") || strings.Contains(string(body), "PROFILE_UNSELECTED") || strings.Contains(string(body), ".env") {
		t.Fatalf("commit not applied: %v", err)
	}

	reloaded.openSettingsDialog(SettingsTabIntegrations)
	reloaded.openAIProfileDialog()
	reloaded.editAIProfile(personal)
	tt2.Frame()
	if err := tt2.Click(reloaded.tr.T("settings.ai.profile_delete")); err != nil {
		t.Fatal(err)
	}
	tt2.Frame()
	if err := tt2.Click(reloaded.tr.T("settings.ai.profile_delete_action")); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt2, q2, "profile delete", func() bool { return !reloaded.aiProfileDlg.busy })
	if _, exists := reloaded.cfg.AIProfiles[personal]; exists || reloaded.cfg.AIProfileID != "" || store.count() != 1 {
		t.Fatal("deleting active profile must disable AI and remove only its credential")
	}
	teamProfile := reloaded.cfg.AIProfiles[team]
	cred, err := resolveAICredential(context.Background(), teamProfile.WithPreferences(reloaded.cfg.AI), nil, store, aiCredentialResolveOptions{})
	if err != nil || cred.APIKey != teamKey || listCalls.Load() < 2 {
		t.Fatal("remaining account is not usable")
	}
}

func TestRenderAIProfilePNGs(t *testing.T) {
	if os.Getenv(aiRenderEnv) != "1" {
		t.Skip("profile PNG rendering not requested")
	}
	out := os.Getenv(aiRenderOutEnv)
	if out == "" {
		out = os.TempDir()
	}
	for _, variant := range []struct {
		name, locale, themeID string
		dark                  bool
	}{
		{"zh-dark", i18n.LocaleZhHans, theme.ThemeJetBrainsDark, true},
		{"en-light", i18n.LocaleEn, theme.ThemeJetBrainsLight, false},
		{"zh-light", i18n.LocaleZhHans, theme.ThemeJetBrainsLight, false},
		{"en-dark", i18n.LocaleEn, theme.ThemeJetBrainsDark, true},
	} {
		t.Run(variant.name, func(t *testing.T) {
			const base = "https://example.test/v1"
			team := "Gateway · Team"
			personal := "Gateway · Personal"
			if variant.locale == i18n.LocaleZhHans {
				team = "网关 · 团队账号"
				personal = "网关 · 个人账号"
			}
			a, tt, q := newTestAppWithOptions(t, variant.locale, func(opts *Options) {
				opts.Config.AIProfilesMigrated = true
				opts.Config.AIProfileID = "team"
				opts.Config.AIProfiles = map[string]config.AIProfile{
					"team":     {Name: team, Protocol: config.AIProtocolOpenAICompat, BaseURL: base, Model: "local-fast", CredentialSource: config.AICredentialSourceStore, CredentialTarget: config.AIProtocolOpenAICompat + "\n" + base + "/chat/completions", CredentialRef: &config.SecretRef{Version: config.SecretRefVersionV1, Backend: config.SecretBackendKeychain, ID: "0123456789abcdef0123456789abcdef"}},
					"personal": {Name: personal, Protocol: config.AIProtocolOpenAICompat, BaseURL: base, Model: "local-quality"},
				}
				opts.Config.ThemeID = variant.themeID
				opts.SecretStore = newFakeSecretStore(secret.BackendKeychain)
			})
			tt.SetDark(variant.dark)
			tt.Resize(1280, 850)
			a.openSettingsDialog(SettingsTabIntegrations)
			waitUntil(t, tt, q, "settings", func() bool { return a.settingsDlg.GHSecretLoaded })
			a.settingsDlg.Scroll.ScrollTo(0, 145)
			tt.Frame()
			saveAIRenderPNG(t, out, "ai-profile-settings-"+variant.name+".png", tt)
			a.settingsDlg.Scroll.ScrollTo(0, 410)
			tt.Frame()
			saveAIRenderPNG(t, out, "ai-profile-preferences-"+variant.name+".png", tt)
			a.settingsDlg.Scroll.ScrollTo(0, 145)
			tt.Frame()
			a.openAIProfileDialog()
			waitUntil(t, tt, q, "credential badge", func() bool { return a.aiProfileDlg.statusLoaded })
			saveAIRenderPNG(t, out, "ai-profile-manager-"+variant.name+".png", tt)
			a.openAIProfileTest()
			connection := &a.aiProfileDlg.test
			connection.list.items = []command.Item{{ID: "local-fast", Title: "local-fast"}, {ID: "local-quality", Title: "local-quality"}}
			bumpSignal(&connection.revision)
			tt.Frame()
			if err := tt.Click(a.tr.T("settings.ai.models_pick")); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			saveAIRenderPNG(t, out, "ai-profile-test-models-"+variant.name+".png", tt)
			if err := tt.Click("local-quality"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			connection.message = a.tr.Tf("settings.ai.test_ok_ms", 428)
			connection.ok = true
			bumpSignal(&connection.revision)
			tt.Frame()
			saveAIRenderPNG(t, out, "ai-profile-test-result-"+variant.name+".png", tt)
			a.closeAIProfileTest()
			a.confirmDeleteAIProfile()
			tt.Frame()
			saveAIRenderPNG(t, out, "ai-profile-delete-"+variant.name+".png", tt)
		})
	}
}
