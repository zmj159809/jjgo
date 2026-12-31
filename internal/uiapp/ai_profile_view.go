package uiapp

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/config"
	"jjgo/internal/secret"
	"jjgo/internal/uikit"
)

func (a *App) renderAIProfileSettings() {
	d := &a.settingsDlg
	selected := ensureSignal(&d.aiProfileIDSig, "")
	// Use a binding so the list reflects publications by the management dialog.
	ui.Watch(selected.Get, func(id, _ string) {
		if d.Open && d.aiProfileID != id {
			a.selectAIProfile(id)
			a.loadAIModels(false)
		}
	})
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
		uikit.Button(a.tr.T("settings.ai.profile_manage"), uikit.ButtonSecondary).Key("settings-ai-manage-profiles").OnClick(a.openAIProfileDialog)
	})
	a.settingsSectionCard("sec-int-ai-profile", a.tr.T("settings.ai.title"), func() {
		a.renderAIProfileField(a.tr.T("settings.ai.profile_label"), func() {
			el, menu := uikit.Select(selected)
			el.Key("settings-ai-active-profile").Style(s.Width(s.Fill)).Children(func() {
				uikit.Text(func() string {
					_ = d.revSig.Get()
					if p, ok := a.cfg.AIProfiles[selected.Get()]; ok {
						return a.aiProfileName(p)
					}
					return a.tr.T("settings.ai.profile_off")
				}).Style(s.SingleLine(true), s.Ellipsis("…"))
			})
			menu.Popup(func(_ ui.Element) {
				ui.DynamicOn(d.revSig.Get, func(uint64) {
					menu.Item("").Children(func() { uikit.Text(a.tr.T("settings.ai.profile_off")) })
					for _, id := range a.sortedAIProfileIDs() {
						name := a.aiProfileName(a.cfg.AIProfiles[id])
						menu.Item(id).Children(func() { uikit.Text(name) })
					}
				})
			})
		})
		ui.Show(func() bool { return selected.Get() != "" }, func() {
			a.renderAIModelPicker(func(string) string { return a.tr.T("settings.ai.model_placeholder") })
		})
		ui.Show(func() bool { return selected.Get() == "" }, func() {
			a.renderAIProfileField(a.tr.T("settings.ai.model"), func() {
				uikit.TextInput(ui.NewSignal("")).Label(a.tr.T("settings.ai.model")).Placeholder(a.tr.T("settings.ai.profile_select_required")).Style(s.Width(s.Fill)).Disabled(true)
			})
		})
		ui.Show(func() bool { _ = d.revSig.Get(); return d.AIErrorText != "" }, func() {
			uikit.Text(func() string { _ = d.revSig.Get(); return d.AIErrorText }).Style(s.TextColor(s.Palette.Danger), s.Width(s.Fill))
		})
	})
	a.settingsSectionCard("sec-int-ai-generation", a.tr.T("settings.ai.generation_title"), func() {
		uikit.Text(a.tr.T("settings.ai.generation_shared")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		a.renderAIProfileField(a.tr.T("settings.ai.instructions"), func() {
			uikit.TextArea(d.aiInstructionsSig).Key("settings-ai-instructions").Placeholder(a.tr.T("settings.ai.instructions_placeholder")).Style(s.Width(s.Fill), s.Height(82))
			uikit.Text(a.tr.T("settings.ai.instructions_hint")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})
		uikit.Checkbox(d.aiIncludeSubjectsSig, a.tr.T("settings.ai.include_recent_subjects")).Key("settings-ai-include-subjects")
		uikit.Checkbox(d.aiIncludeExistingSig, a.tr.T("settings.ai.include_existing_desc")).Key("settings-ai-include-existing")
		uikit.Checkbox(d.aiRedactSecretsSig, a.tr.T("settings.ai.redact_secrets")).Key("settings-ai-redact-secrets")
		ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Wrap(true)).Children(func() {
			a.renderAIProfileField(a.tr.T("settings.ai.max_diff_bytes"), func() {
				budget := ui.NewSignal(d.AIMaxDiffBytes)
				ui.Watch(budget.Get, func(v, prev int) {
					if v != prev {
						d.AIMaxDiffBytes = v
					}
				})
				el, menu := uikit.Select(budget)
				el.Style(s.Width(122)).Children(func() { uikit.Text(func() string { return a.tr.Tf("settings.ai.max_diff_kib", budget.Get()/1024) }) })
				menu.Popup(func(_ ui.Element) {
					for _, kib := range []int{16, 32, 64, 128} {
						menu.Item(kib * 1024).Children(func() { uikit.Text(a.tr.Tf("settings.ai.max_diff_kib", kib)) })
					}
				})
			})
			a.renderAIProfileField(a.tr.T("settings.ai.timeout_sec"), func() {
				uikit.TextInput(d.aiTimeoutSecSig).Key("settings-ai-timeout").Style(s.Width(110))
			})
		})
		uikit.Text(a.tr.T("settings.ai.privacy_body")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill))
		ui.Show(d.aiIncludeSubjectsSig.Get, func() {
			uikit.Text(a.tr.T("settings.ai.privacy_recent_subjects")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill))
		})
		ui.Show(d.aiIncludeExistingSig.Get, func() {
			uikit.Text(a.tr.T("settings.ai.privacy_existing_desc")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill))
		})
		uikit.Text(a.tr.T("settings.ai.privacy_limitation")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill))
	})
}

func (a *App) renderAIProfileField(label string, body func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
		uikit.Text(label).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
		body()
	})
}

func (a *App) renderAIProfileDialog() {
	d := &a.aiProfileDlg
	d.ensureSignals()
	busy := func() bool { _ = d.revision.Get(); return d.busy }
	ui.Watch(d.open.Get, func(open, wasOpen bool) {
		if wasOpen && !open {
			a.closeAIProfileDialog()
		}
	})
	dirty := func() bool {
		_ = d.revision.Get()
		d.name.Get()
		d.protocol.Get()
		d.address.Get()
		d.source.Get()
		d.env.Get()
		d.key.Get()
		return d.dirty(a.aiProfileName(d.base))
	}
	ui.Watch(dirty, func(edited, _ bool) {
		if edited && (d.testing || d.testMessage != "") {
			a.cancelAIProfileTest()
		}
	})
	uikit.Dialog(d.open, uikit.DialogOptions{Label: a.tr.T("settings.ai.profile_manage_title"), DisableBackdropClose: true}, func(panel ui.Element) {
		panel.Key("ai-profile-manager").Style(s.Width(700), s.MaxWidth(s.Percent(94)), s.Height(540), s.MaxHeight(s.Percent(94)), s.Padding(0), s.Gap(0), s.Overflow(s.Clip))
		ui.Column().Style(s.Width(s.Fill), s.Gap(14), s.Padding(20, 20, 14)).Children(func() {
			uikit.Text(a.tr.T("settings.ai.profile_manage_title")).Style(s.FontSize(18), s.FontWeight(s.Bold))
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.Basis(0), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(202), s.Height(s.Fill), s.Padding(12), s.Gap(10), s.Background(s.Palette.Surface)).Children(func() {
				uikit.Button(a.tr.T("settings.ai.profile_add"), uikit.ButtonSecondary).Key("ai-profile-add").Style(s.Width(s.Fill), s.MinHeight(30)).Disabled(busy).OnClick(func() { a.requestAIProfileEdit("") })
				ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
					ui.DynamicOn(d.revision.Get, func(uint64) {
						ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
							for _, id := range a.sortedAIProfileIDs() {
								profile := a.cfg.AIProfiles[id]
								name := a.aiProfileName(profile)
								button := uikit.Button("", uikit.ButtonGhost).Key("ai-profile-row-" + id).Label(name).Disabled(busy)
								button.Style(s.Width(s.Fill), s.MinHeight(50), s.Padding(8, 10), s.Justify(s.Start), s.Align(s.Center))
								if id == d.id {
									button.Style(s.Background(s.Palette.Focus.Alpha(0.18)))
								}
								button.Children(func() {
									ui.Column().Style(s.MinWidth(0), s.Gap(2), s.Align(s.Start)).Children(func() {
										uikit.Text(name).Style(s.FontSize(13), s.FontWeight(s.Bold), s.SingleLine(true), s.Ellipsis("…"))
										host := resolveAIProfileHost(profile)
										uikit.Text(host).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
									})
								}).OnClick(func() { a.requestAIProfileEdit(id) })
							}
						})
					})
				})
			})
			ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(s.Palette.Border))
			ui.ScrollView().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(16, 20), s.Gap(14)).Children(func() {
					a.renderAIProfileEditor(busy)
				})
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		ui.Row().Style(s.Width(s.Fill), s.Padding(12, 20), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Show(func() bool { _ = d.revision.Get(); return d.exists }, func() {
				uikit.Button(a.tr.T("settings.ai.profile_delete"), uikit.ButtonSecondary).Key("ai-profile-delete").Style(s.TextColor(s.Palette.Danger)).Disabled(busy).OnClick(a.confirmDeleteAIProfile)
				uikit.Button(a.tr.T("settings.ai.test_btn"), uikit.ButtonSecondary).Key("ai-profile-test").Tooltip(a.tr.T("settings.ai.test_billing_hint")).Disabled(func() bool { return dirty() || busy() || d.testing }).OnClick(a.testSavedAIProfile)
			})
			ui.Show(func() bool {
				_ = d.revision.Get()
				for _, entry := range a.cfg.PendingSecretCleanup {
					if entry.Purpose == string(secret.PurposeAIKey) {
						return true
					}
				}
				return false
			}, func() {
				uikit.Button(a.tr.T("settings.ai.retry_cleanup"), uikit.ButtonSecondary).Key("ai-profile-retry-cleanup").Disabled(busy).OnClick(a.retryAIProfileCleanup)
			})
			ui.Spacer()
			uikit.Button(a.tr.T("dialog.cancel"), uikit.ButtonSecondary).Key("ai-profile-cancel").Disabled(busy).OnClick(a.closeAIProfileDialog)
			uikit.Button(a.tr.T("dialog.save"), uikit.ButtonPrimary).Key("ai-profile-save").Disabled(busy).OnClick(a.saveAIProfile)
		})
	})
}

func resolveAIProfileHost(p config.AIProfile) string {
	if target, err := resolveAITarget(p.Protocol, p.BaseURL); err == nil {
		return target.EndpointHost
	}
	return ""
}

func (a *App) renderAIProfileEditor(busy func() bool) {
	d := &a.aiProfileDlg
	a.renderAIProfileField(a.tr.T("settings.ai.profile_name"), func() {
		uikit.TextInput(d.name).Key("ai-profile-name").Label(a.tr.T("settings.ai.profile_name")).Style(s.Width(s.Fill)).Disabled(busy)
	})
	a.renderAIProfileField(a.tr.T("settings.ai.protocol"), func() {
		el, menu := uikit.Select(d.protocol)
		label := func(p string) string {
			if p == config.AIProtocolAnthropic {
				return a.tr.T("settings.ai.protocol.anthropic")
			}
			return a.tr.T("settings.ai.protocol.openai_compat")
		}
		el.Key("ai-profile-protocol").Style(s.Width(s.Fill)).Disabled(busy).Children(func() { uikit.Text(func() string { return label(d.protocol.Get()) }) })
		menu.Popup(func(_ ui.Element) {
			for _, p := range []string{config.AIProtocolOpenAICompat, config.AIProtocolAnthropic} {
				menu.Item(p).Children(func() { uikit.Text(label(p)) })
			}
		})
	})
	a.renderAIProfileField(a.tr.T("settings.ai.base_url"), func() {
		uikit.TextInput(d.address).Key("ai-profile-address").Label(a.tr.T("settings.ai.base_url")).Placeholder(a.tr.T("settings.ai.base_url_placeholder")).Style(s.Width(s.Fill)).Disabled(busy)
		ui.Show(func() bool {
			target, err := resolveAITarget(d.protocol.Get(), strings.TrimSpace(d.address.Get()))
			return err == nil && !target.Loopback && strings.HasPrefix(target.CanonicalURL, "http://")
		}, func() {
			uikit.Text(a.tr.T("settings.ai.profile_lan_http")).Style(s.Width(s.Fill), s.FontSize(12), s.TextColor(s.Palette.Warning))
		})
	})
	a.renderAIProfileField(a.tr.T("settings.ai.cred_source"), func() {
		sourceLabel := func(src string) string {
			if src == "" {
				src = "unset"
			}
			return a.tr.T("settings.ai.cred_source." + src)
		}
		el, menu := uikit.Select(d.source)
		el.Key("ai-profile-credential-source").Style(s.Width(s.Fill)).Disabled(busy).Children(func() { uikit.Text(func() string { return sourceLabel(d.source.Get()) }) })
		menu.Popup(func(_ ui.Element) {
			for _, src := range []string{config.AICredentialSourceStore, config.AICredentialSourceSession, config.AICredentialSourceEnv, config.AICredentialSourceNone} {
				menu.Item(src).Children(func() { uikit.Text(sourceLabel(src)) })
			}
		})
	})
	ui.Show(func() bool { return d.source.Get() == config.AICredentialSourceEnv }, func() {
		a.renderAIProfileField(a.tr.T("settings.ai.env_var"), func() { uikit.TextInput(d.env).Key("ai-profile-env").Style(s.Width(s.Fill)).Disabled(busy) })
	})
	ui.Show(func() bool {
		_ = d.revision.Get()
		if !d.exists || (d.base.EncryptedAPIKey == "" && d.base.CredentialRef == nil) {
			return false
		}
		target, err := resolveAITarget(d.protocol.Get(), strings.TrimSpace(d.address.Get()))
		return err != nil || d.base.CredentialTarget != target.Target
	}, func() {
		uikit.Text(a.tr.T("settings.ai.target_changed_hint")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill))
	})
	ui.Show(func() bool {
		src := d.source.Get()
		return src == config.AICredentialSourceStore || src == config.AICredentialSourceSession
	}, func() {
		a.renderAIProfileField(a.tr.T("settings.ai.profile_key"), func() {
			inputVisible := func() bool {
				_ = d.revision.Get()
				if d.replacing.Get() {
					return true
				}
				target, err := resolveAITarget(d.protocol.Get(), strings.TrimSpace(d.address.Get()))
				return err != nil || target.Target != d.base.CredentialTarget || d.source.Get() != d.base.CredentialSource
			}
			ui.Show(inputVisible, func() {
				uikit.TextInput(d.key).Password(true).Placeholder(a.tr.T("settings.ai.api_key_placeholder")).Key("ai-profile-key").Label(a.tr.T("settings.ai.profile_key")).Style(s.Width(s.Fill)).Disabled(busy)
			})
			ui.Show(func() bool { return !inputVisible() }, func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					ui.DynamicOn(d.revision.Get, func(uint64) {
						if d.source.Peek() == config.AICredentialSourceSession {
							uikit.Badge(a.tr.T("settings.ai.cred_source.session"), uikit.BadgeOptions{Tone: uikit.BadgeNeutral})
						} else if d.statusLoaded {
							uikit.Badge(d.status.label(a.tr), uikit.BadgeOptions{Tone: secretStateBadgeTone(d.status.Status)})
						}
					})
					ui.Spacer()
					uikit.Button(a.tr.T("settings.ai.profile_replace_key"), uikit.ButtonSecondary).Key("ai-profile-replace-key").Disabled(busy).OnClick(func() { d.replacing.Set(true) })
				})
			})
		})
	})
	ui.Show(func() bool { _ = d.revision.Get(); return d.statusLoaded && d.status.DetailKey != "" }, func() {
		uikit.Text(func() string { _ = d.revision.Get(); return a.tr.T(d.status.DetailKey) }).Style(s.Width(s.Fill), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})
	ui.Show(func() bool { _ = d.revision.Get(); return d.message != "" || d.busy }, func() {
		uikit.Text(func() string {
			_ = d.revision.Get()
			if d.busy {
				return a.tr.T("settings.ai.profile_saving")
			}
			return d.message
		}).Style(s.Width(s.Fill), s.TextColor(func() s.Color {
			if busy() {
				return ui.Current().Theme().TextMuted
			}
			return ui.Current().Theme().Danger
		}))
	})
	ui.DynamicOn(d.revision.Get, func(uint64) {
		if d.testing {
			uikit.Text(a.tr.T("settings.ai.testing")).Style(s.TextColor(s.Palette.TextMuted))
		} else if d.testMessage != "" {
			tone := uikit.BadgeDanger
			if d.testOK {
				tone = uikit.BadgeSuccess
			}
			uikit.Badge(d.testMessage, uikit.BadgeOptions{Tone: tone})
		}
	})
}
