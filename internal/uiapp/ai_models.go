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
	a.requestAIModels(&d.modelList, &d.revSig, cfg, session, manual)
}

func (a *App) requestAIModels(list *aiModelList, revision **ui.Signal[uint64], cfg config.AIConfig, session *aiSessionCredential, manual bool) {
	list.reset()
	ctx, cancel := context.WithCancel(context.Background())
	list.cancel = cancel
	bumpSignal(revision)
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
			if ctx.Err() != nil {
				return
			}
			list.cancel = nil
			switch {
			case errors.Is(err, ai.ErrNotFound), errors.Is(err, ai.ErrIncompatibleProtocol):
				list.message = a.tr.T("settings.ai.models_unsupported")
			case errors.Is(err, ai.ErrEmptyResponse):
				list.message = a.tr.T("settings.ai.models_empty")
			case err != nil:
				list.message = a.tr.Tf("settings.ai.models_failed", aiErrorMessage(a.tr, err))
			default:
				for _, id := range models {
					list.items = append(list.items, command.Item{ID: id, Title: id})
				}
			}
			bumpSignal(revision)
		})
	})
}

func (a *App) renderAIModelPicker(placeholder func(string) string) {
	d := &a.settingsDlg
	hint := a.tr.T("settings.ai.models_hint")
	if a.cfg.AIProfilesMigrated {
		hint = a.tr.T("settings.ai.profile_models_hint")
	}
	a.renderAIModelSelector(aiModelSelector{
		key: "settings-ai", label: a.tr.T("settings.ai.model"), hint: hint,
		model: d.aiModelSig, revision: d.revSig, list: &d.modelList,
		placeholder: func() string { return placeholder(d.aiPresetSig.Get()) },
		reload:      func() { a.loadAIModels(true) },
	})
}

type aiModelSelector struct {
	key, label, inputLabel, hint string
	listHeight                   float32
	model                        *ui.Signal[string]
	revision                     *ui.Signal[uint64]
	list                         *aiModelList
	placeholder                  func() string
	reload                       func()
	disabled                     func() bool
}

func (a *App) renderAIModelSelector(field aiModelSelector) {
	open := ui.NewSignal(false)
	state := command.NewState()
	height := field.listHeight
	if height == 0 {
		height = 256
	}
	disabled := field.disabled
	if disabled == nil {
		disabled = func() bool { return false }
	}
	inputLabel := field.inputLabel
	if inputLabel == "" {
		inputLabel = field.label
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
		uikit.Text(field.label).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			wrap := ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6), s.Background(s.Palette.Background), s.FocusWithin(s.BorderColor(s.Palette.Focus)))
			wrap.Children(func() {
				ui.TextInputBase(field.model).Key(field.key+"-model").Label(inputLabel).Placeholder(field.placeholder).Disabled(disabled).FocusRing(false).Style(s.Grow(1), s.MinWidth(0), s.Padding(6, 9))
				uikit.Button("", uikit.ButtonGhost).Key(field.key + "-pick-model").Label(a.tr.T("settings.ai.models_pick")).Tooltip(a.tr.T("settings.ai.models_pick")).Disabled(disabled).Children(func() {
					uikit.Icon(icons.ChevronDown()).Style(s.Width(14), s.Height(14))
				}).OnClick(func() {
					open.Set(!open.Peek())
					if open.Peek() {
						if len(field.list.items) == 0 && field.list.cancel == nil {
							field.reload()
						}
						state.Query.Set("")
						state.Focus()
					}
				})
			})
			uikit.Popover(wrap, open, func(panel ui.Element) {
				panel.Key(field.key+"-model-list").Style(s.Width(370), s.Height(height), s.Padding(0), s.Gap(0), s.Overflow(s.Clip))
				command.CommandView(state, func() []command.Item { _ = field.revision.Get(); return field.list.items }, command.Options{
					SearchLabel: a.tr.T("settings.ai.models_search"), Placeholder: a.tr.T("settings.ai.models_search"),
					LoadingFunc: func() bool { _ = field.revision.Get(); return field.list.cancel != nil }, LoadingText: a.tr.T("settings.ai.models_loading"),
					ErrorFunc: func() string { _ = field.revision.Get(); return field.list.message }, EmptyText: a.tr.T("settings.ai.models_empty"),
					OnActivate: func(id string) { open.Set(false); field.model.Set(id) },
				})
			})
			uikit.Button(a.tr.T("settings.ai.models_refresh"), uikit.ButtonSecondary).Key(field.key + "-refresh-models").Disabled(disabled).OnClick(field.reload)
		})
		ui.DynamicOn(field.revision.Get, func(_ uint64) {
			msg := field.hint
			if field.list.cancel != nil {
				msg = a.tr.T("settings.ai.models_loading")
			} else if field.list.message != "" {
				uikit.Text(field.list.message).Style(s.Width(s.Fill), s.FontSize(11), s.TextColor(s.Palette.Warning))
				return
			} else if len(field.list.items) > 0 {
				msg = a.tr.Tf("settings.ai.models_ready", len(field.list.items))
			}
			if msg != "" {
				uikit.Text(msg).Style(s.Width(s.Fill), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			}
		})
	})
}
