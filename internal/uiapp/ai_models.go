package uiapp

import (
	"context"
	"errors"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/ai"
	"jjgo/internal/config"
	"jjgo/internal/icons"
	"jjgo/internal/secret"
	"jjgo/internal/uikit"
	"jjgo/internal/uikit/command"
)

type aiModelList struct {
	cancel  context.CancelFunc
	items   []command.Item
	message string
}

func (list *aiModelList) reset() {
	if list.cancel != nil {
		list.cancel()
	}
	*list = aiModelList{}
}

func (a *App) loadAIModels(manual bool) {
	d := &a.settingsDlg
	d.modelList.reset()
	defer bumpSignal(&d.revSig)
	if !d.Open || (!manual && !d.aiEnabledSig.Peek()) {
		return
	}
	if a.isConfigUnknown() {
		d.modelList.message = a.tr.T("secret.status.config_unknown")
		return
	}
	cfg, session, err := a.aiFormClientConfig()
	if err != nil || cfg.CredentialSource == "" {
		if manual {
			d.modelList.message = a.tr.T("settings.ai.err_cred_source_required")
			if err != nil {
				d.modelList.message = aiErrorMessage(a.tr, err)
			}
		}
		return
	}
	if !manual {
		switch cfg.CredentialSource {
		case config.AICredentialSourceSession:
			if session == nil || session.APIKey == "" {
				return
			}
		case config.AICredentialSourceEnv:
			if !aiEnvVarNameRe.MatchString(cfg.APIKeyEnvVar) {
				return
			}
		case config.AICredentialSourceStore:
			if cfg.EncryptedAPIKey == "" && cfg.CredentialRef == nil {
				return
			}
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.modelList.cancel = cancel
	store, httpClient := a.configStore(), a.aiHTTPClient
	a.goBG(func() {
		policy := secret.InteractionAllow
		if !manual {
			policy = secret.InteractionNone
			select {
			case <-ctx.Done():
				return
			case <-time.After(450 * time.Millisecond):
			}
		}
		cred, err := resolveAICredential(ctx, cfg, session, store, aiCredentialResolveOptions{Policy: policy})
		var models []string
		if err == nil {
			models, err = ai.ListModels(ctx, ai.ClientConfig{Protocol: cfg.Protocol, BaseURL: cfg.BaseURL, APIKey: cred.APIKey, AllowKeyless: cred.AllowKeyless, TimeoutSec: cfg.TimeoutSec, HTTPClient: httpClient})
		}
		a.postUI(func() {
			defer cancel()
			if ctx.Err() != nil || !d.Open {
				return
			}
			d.modelList.cancel = nil
			switch {
			case errors.Is(err, ai.ErrNotFound), errors.Is(err, ai.ErrIncompatibleProtocol):
				d.modelList.message = a.tr.T("settings.ai.models_unsupported")
			case errors.Is(err, ai.ErrEmptyResponse):
				d.modelList.message = a.tr.T("settings.ai.models_empty")
			case err != nil:
				d.modelList.message = a.tr.Tf("settings.ai.models_failed", aiErrorMessage(a.tr, err))
			default:
				for _, id := range models {
					d.modelList.items = append(d.modelList.items, command.Item{ID: id, Title: id})
				}
			}
			bumpSignal(&d.revSig)
		})
	})
}

func (a *App) renderAIModelPicker(placeholder func(string) string) {
	d := &a.settingsDlg
	open := ui.NewSignal(false)
	state := command.NewState()
	ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
		uikit.Text(a.tr.T("settings.ai.model")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			wrap := ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6), s.Background(s.Palette.Background), s.FocusWithin(s.BorderColor(s.Palette.Focus)))
			wrap.Children(func() {
				ui.DynamicOn(d.aiPresetSig.Get, func(id string) {
					ui.TextInputBase(d.aiModelSig).Key("settings-ai-model").Placeholder(placeholder(id)).FocusRing(false).Style(s.Grow(1), s.MinWidth(0), s.Padding(6, 9))
				})
				uikit.Button("", uikit.ButtonGhost).Key("settings-ai-pick-model").Label(a.tr.T("settings.ai.models_pick")).Tooltip(a.tr.T("settings.ai.models_pick")).Children(func() {
					uikit.Icon(icons.ChevronDown()).Style(s.Width(14), s.Height(14))
				}).OnClick(func() {
					open.Set(!open.Peek())
					if open.Peek() {
						if len(d.modelList.items) == 0 && d.modelList.cancel == nil {
							a.loadAIModels(true)
						}
						state.Query.Set("")
						state.Focus()
					}
				})
			})
			uikit.Popover(wrap, open, func(panel ui.Element) {
				panel.Key("settings-ai-model-list").Style(s.Width(370), s.Height(256), s.Padding(0), s.Gap(0), s.Overflow(s.Clip))
				command.CommandView(state, func() []command.Item { _ = d.revSig.Get(); return d.modelList.items }, command.Options{
					SearchLabel: a.tr.T("settings.ai.models_search"), Placeholder: a.tr.T("settings.ai.models_search"),
					LoadingFunc: func() bool { _ = d.revSig.Get(); return d.modelList.cancel != nil }, LoadingText: a.tr.T("settings.ai.models_loading"),
					ErrorFunc: func() string { _ = d.revSig.Get(); return d.modelList.message }, EmptyText: a.tr.T("settings.ai.models_empty"),
					OnActivate: func(id string) { open.Set(false); d.aiModelSig.Set(id) },
				})
			})
			uikit.Button(a.tr.T("settings.ai.models_refresh"), uikit.ButtonSecondary).Key("settings-ai-refresh-models").OnClick(func() { a.loadAIModels(true) })
		})
		ui.DynamicOn(d.revSig.Get, func(_ uint64) {
			msg := a.tr.T("settings.ai.models_hint")
			if a.cfg.AIProfilesMigrated {
				msg = a.tr.T("settings.ai.profile_models_hint")
			}
			if d.modelList.cancel != nil {
				msg = a.tr.T("settings.ai.models_loading")
			} else if d.modelList.message != "" {
				uikit.Text(d.modelList.message).Style(s.Width(s.Fill), s.FontSize(11), s.TextColor(s.Palette.Warning))
				return
			} else if len(d.modelList.items) > 0 {
				msg = a.tr.Tf("settings.ai.models_ready", len(d.modelList.items))
			}
			uikit.Text(msg).Style(s.Width(s.Fill), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})
	})
}
