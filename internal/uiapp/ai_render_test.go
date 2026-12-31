package uiapp

import (
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"jjgo/internal/ai"
	"jjgo/internal/config"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/secret"
	"jjgo/internal/theme"
)

const (
	aiRenderEnv    = "JJGO_RENDER_AI_PREVIEW"
	aiRenderOutEnv = "JJGO_RENDER_OUT_DIR"
)

func saveAIRenderPNG(t *testing.T, outDir, name string, tt *ui.Tester) {
	t.Helper()
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(outDir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestRenderAIPreviewPNGs(t *testing.T) {
	if os.Getenv(aiRenderEnv) != "1" {
		t.Skip("set " + aiRenderEnv + "=1 to export rendered AI preview PNGs")
	}
	outDir := os.Getenv(aiRenderOutEnv)
	if outDir == "" {
		outDir = os.TempDir()
	}

	variants := []struct {
		name    string
		themeID string
		dark    bool
	}{
		{name: "light", themeID: theme.ThemeJetBrainsLight, dark: false},
		{name: "dark", themeID: theme.ThemeJetBrainsDark, dark: true},
		{name: "en-light", themeID: theme.ThemeJetBrainsLight},
		{name: "en-dark", themeID: theme.ThemeJetBrainsDark, dark: true},
	}

	for _, v := range variants {
		t.Run(v.name, func(t *testing.T) {
			locale := i18n.LocaleZhHans
			if v.name == "en-light" || v.name == "en-dark" {
				locale = i18n.LocaleEn
			}
			a, tt, q := newTestApp(t, locale)
			a.cfg.ThemeID = v.themeID
			a.syncThemeConfig()
			a.theme = theme.Resolve(v.themeID, v.dark)
			tt.SetDark(v.dark)
			tt.Resize(1360, 860)

			store := newFakeSecretStore(secret.BackendKeychain)
			a.cfgStateMu.Lock()
			a.secretStore = store
			a.cfgStateMu.Unlock()

			a.cfg.AI.Enabled = true
			a.cfg.AI.Protocol = config.AIProtocolOpenAICompat
			a.cfg.AI.BaseURL = "https://api.openai.com/v1"
			a.cfg.AI.Model = "gpt-4.1-mini"
			a.cfg.AI.CredentialSource = config.AICredentialSourceStore
			target, _ := resolveAITarget(a.cfg.AI.Protocol, a.cfg.AI.BaseURL)
			a.cfg.AI.CredentialTarget = target.Target

			diff := "diff --git a/internal/uiapp/working_view.go b/internal/uiapp/working_view.go\n--- a/internal/uiapp/working_view.go\n+++ b/internal/uiapp/working_view.go\n@@ -1,3 +1,4 @@\n package uiapp\n+// render AI row\n"
			runner := newFakeAIRunner(map[string]string{"internal/uiapp/working_view.go": "package uiapp\n"}, "M internal/uiapp/working_view.go\n", diff)
			p := attachTestWCProject(t, a, "op1", "c1234567890", "kqvwxzpm", "feat(ai): wire draft row", []string{"internal/uiapp/working_view.go"}, runner)
			p.WCAIDraft.Draft = &aiStoredDraft{
				TargetKind:   aiTargetWorkingCopy,
				ProjectID:    p.ID,
				CommitID:     "c1234567890",
				ChangeID:     "kqvwxzpm",
				OpID:         "op1",
				Text:         "feat(ai): wire draft row",
				PreviousText: "",
				Model:        "gpt-4.1-mini",
				EndpointHost: "api.openai.com",
				Elapsed:      1200 * time.Millisecond,
				Stats: ai.PrepStats{
					TotalFiles:            2,
					SkippedSensitiveFiles: 1,
					RedactedCount:         1,
				},
			}
			a.setActiveView(p, ViewWorkingCopy)
			tt.Frame()
			saveAIRenderPNG(t, outDir, "ai-wc-row-"+v.name+".png", tt)
			p.WCAIDraft.Draft.ScopeChanged = true
			p.bumpData()
			a.execCommit(p, p.WCAIDraft.Draft.Text)
			tt.Frame()
			saveAIRenderPNG(t, outDir, "ai-confirm-"+v.name+".png", tt)
			a.closeConfirmDialog()

			// Describe dialog
			a.openDescribeDialog(p, jj.Revision{CommitID: "h1234567890", ChangeID: "yzxwvuts", Description: "fix: align status badge"})
			a.describeAIDraft.Draft = &aiStoredDraft{
				TargetKind:   aiTargetDescribeDialog,
				ProjectID:    p.ID,
				CommitID:     "h1234567890",
				ChangeID:     "yzxwvuts",
				Text:         "fix: align status badge",
				PreviousText: "old desc",
				Elapsed:      850 * time.Millisecond,
			}
			tt.Frame()
			saveAIRenderPNG(t, outDir, "ai-describe-dialog-"+v.name+".png", tt)
			a.closeDescribeDialog()

			// Send Preview dialog
			a.aiPreview.openPreview(aiPreviewState{
				TargetKind:   aiTargetWorkingCopy,
				ProjectID:    p.ID,
				CommitID:     "c1234567890",
				ChangeID:     "kqvwxzpm",
				OpID:         "op1",
				ScopeMode:    jj.ChangeScopeAll,
				Endpoint:     "https://api.openai.com/v1/chat/completions",
				EndpointHost: "api.openai.com",
				Model:        "gpt-4.1-mini",
				MaxDiffBytes: 32 * 1024,
				Request: ai.GenerateRequest{
					System: "You generate concise commit descriptions from the provided diff.",
					User:   diff,
					Stats: ai.PrepStats{
						TotalFiles:            2,
						PromptBytes:           len(diff),
						SkippedSensitiveFiles: 1,
						RedactedCount:         1,
					},
				},
			})
			bumpSignal(&a.statusRevSig)
			p.bumpData()
			tt.Frame()
			saveAIRenderPNG(t, outDir, "ai-preview-dialog-"+v.name+".png", tt)
			a.closeAIPreview()

			// Settings Integrations tab (GitHub & AI cards)
			a.openSettingsDialog(SettingsTabIntegrations)
			waitUntil(t, tt, q, "settings secret state loaded for render", func() bool {
				return a.settingsDlg.GHSecretLoaded && a.settingsDlg.AISecretLoaded && !a.settingsDlg.GHChecking
			})
			tt.Frame()
			saveAIRenderPNG(t, outDir, "ai-settings-cards-"+v.name+".png", tt)
			srv := newFakeAIServer(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"data":[{"id":"gpt-4.1"},{"id":"gpt-4.1-mini"},{"id":"gpt-4o"}]}`))
			})
			d := &a.settingsDlg
			d.aiBaseURLSig.Set(srv.URL + "/v1")
			tt.Frame()
			d.aiCredSourceSig.Set(config.AICredentialSourceSession)
			tt.Frame()
			d.aiAPIKeySig.Set(aiTestSyntheticKey)
			tt.Frame()
			waitUntil(t, tt, q, "model discovery", func() bool { return len(d.modelList.items) > 0 })
			d.Scroll.ScrollTo(0, 310)
			tt.Frame()
			saveAIRenderPNG(t, outDir, "ai-model-"+v.name+".png", tt)
			if err := tt.Click(a.tr.T("settings.ai.models_pick")); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			saveAIRenderPNG(t, outDir, "ai-picker-"+v.name+".png", tt)
			a.closeSettingsDialog()
		})
	}
}
