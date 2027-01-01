package uiapp

import (
	"context"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/config"
	"jjgo/internal/secret"
	"jjgo/internal/uikit"
)

type aiProfileConnectionTest struct {
	open     *ui.Signal[bool]
	model    *ui.Signal[string]
	revision *ui.Signal[uint64]
	profile  config.AIProfile
	list     aiModelList
	cancel   context.CancelFunc
	message  string
	ok       bool
}

func (a *App) openAIProfileTest() {
	d := &a.aiProfileDlg
	if !d.open.Peek() || !d.exists || d.busy || d.test.open.Peek() || d.dirty(a.aiProfileName(d.base)) {
		return
	}
	if a.isConfigUnknown() {
		a.profileSettingsError(a.tr.T("secret.status.config_unknown"))
		return
	}
	test := &d.test
	test.profile = d.base
	test.model.Set(strings.TrimSpace(d.base.Model))
	test.open.Set(true)
}

func (a *App) closeAIProfileTest() {
	test := &a.aiProfileDlg.test
	test.list.reset()
	if test.cancel != nil {
		test.cancel()
		test.cancel = nil
	}
	test.profile = config.AIProfile{}
	test.message, test.ok = "", false
	if test.open != nil {
		test.open.Set(false)
		test.model.Set("")
		bumpSignal(&test.revision)
	}
}

func (a *App) loadAIProfileTestModels() {
	d := &a.aiProfileDlg
	test := &d.test
	if !test.open.Peek() || test.cancel != nil {
		return
	}
	if a.isConfigUnknown() {
		test.list.reset()
		test.list.message = a.tr.T("secret.status.config_unknown")
		bumpSignal(&test.revision)
		return
	}
	session := a.sessionForAIProfile(d.id)
	a.requestAIModels(&test.list, &test.revision, test.profile.WithPreferences(a.cfg.AI), &session, true)
}

func (a *App) runAIProfileTest() {
	d := &a.aiProfileDlg
	test := &d.test
	model := strings.TrimSpace(test.model.Peek())
	if !test.open.Peek() || test.cancel != nil || model == "" {
		return
	}
	if a.isConfigUnknown() {
		test.message, test.ok = a.tr.T("secret.status.config_unknown"), false
		bumpSignal(&test.revision)
		return
	}
	cfg := test.profile.WithPreferences(a.cfg.AI)
	cfg.Model = model
	session := a.sessionForAIProfile(d.id)
	store, httpClient := a.configStore(), a.aiHTTPClient
	ctx, cancel := context.WithCancel(context.Background())
	if test.list.cancel != nil {
		test.list.reset()
	}
	test.cancel, test.message, test.ok = cancel, "", false
	bumpSignal(&test.revision)
	a.goBG(func() {
		start := time.Now()
		cred, err := resolveAICredential(ctx, cfg, &session, store, aiCredentialResolveOptions{Policy: secret.InteractionAllow})
		if err == nil {
			_, err = runAITestConnection(ctx, cfg, cred, httpClient)
		}
		elapsed := time.Since(start).Milliseconds()
		a.postUI(func() {
			defer cancel()
			if ctx.Err() != nil || !test.open.Peek() {
				return
			}
			test.cancel, test.ok = nil, err == nil
			if err == nil {
				test.message = a.tr.Tf("settings.ai.test_ok_ms", elapsed)
			} else {
				test.message = a.tr.Tf("settings.ai.test_failed", aiErrorMessage(a.tr, err))
			}
			bumpSignal(&test.revision)
		})
	})
}

func (a *App) renderAIProfileTestDialog() {
	test := &a.aiProfileDlg.test
	ensureSignal(&test.open, false)
	ensureSignal(&test.model, "")
	ensureSignal(&test.revision, 0)
	title := a.tr.T("settings.ai.test_btn")
	busy := func() bool { _ = test.revision.Get(); return test.cancel != nil }
	ui.Watch(test.open.Get, func(open, wasOpen bool) {
		if wasOpen && !open {
			a.closeAIProfileTest()
		}
	})
	ui.Watch(test.model.Get, func(model, previous string) {
		if model != previous && test.message != "" {
			test.message, test.ok = "", false
			bumpSignal(&test.revision)
		}
	})
	uikit.Dialog(test.open, uikit.DialogOptions{Label: title, DisableBackdropClose: true}, func(panel ui.Element) {
		panel.Key("ai-profile-connection-test").Style(s.Width(474), s.MaxWidth(s.Percent(94)), s.MinHeight(354), s.Padding(0), s.Gap(0))
		ui.Column().Style(s.Width(s.Fill), s.Padding(18, 22, 14), s.Gap(6)).Children(func() {
			uikit.Text(title).Style(s.FontSize(18), s.FontWeight(s.Bold))
			uikit.Text(a.aiProfileName(test.profile)).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		ui.Column().Style(s.Width(s.Fill), s.Padding(16, 22), s.Gap(9)).Children(func() {
			a.renderAIModelSelector(aiModelSelector{
				key: "ai-profile-test", label: a.tr.T("settings.ai.profile_test_model"),
				inputLabel: a.tr.T("settings.ai.profile_test_model_input"),
				listHeight: 150, model: test.model,
				list: &test.list, revision: test.revision, disabled: busy,
				placeholder: func() string { return a.tr.T("settings.ai.model_placeholder") },
				reload:      a.loadAIProfileTestModels,
			})
			uikit.Text(a.tr.T("settings.ai.profile_test_model_hint")).Style(s.Width(s.Fill), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			uikit.Text(a.tr.T("settings.ai.test_billing_hint")).Style(s.Width(s.Fill), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.DynamicOn(test.revision.Get, func(uint64) {
				if test.cancel != nil {
					uikit.Text(a.tr.T("settings.ai.testing")).Style(s.TextColor(s.Palette.TextMuted))
				} else if test.message != "" {
					tone := uikit.BadgeDanger
					if test.ok {
						tone = uikit.BadgeSuccess
					}
					uikit.Badge(test.message, uikit.BadgeOptions{Tone: tone})
				}
			})
		})
		ui.Spacer()
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Padding(12, 22), s.Gap(8)).Children(func() {
			uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).Key("ai-profile-test-close").OnClick(a.closeAIProfileTest)
			ui.DynamicOn(func() bool { _ = test.revision.Get(); return test.message != "" }, func(hasResult bool) {
				label := "settings.ai.profile_test_start"
				if hasResult {
					label = "settings.ai.profile_test_again"
				}
				uikit.Button(a.tr.T(label), uikit.ButtonPrimary).Key("ai-profile-test-run").Disabled(func() bool {
					return busy() || strings.TrimSpace(test.model.Get()) == ""
				}).OnClick(a.runAIProfileTest)
			})
		})
	})
}
