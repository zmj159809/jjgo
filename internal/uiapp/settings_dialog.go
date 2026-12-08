package uiapp

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/config"
	gh "jjgo/internal/github"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"jjgo/internal/theme"
)

// SettingsTab selects the active section in the 6-tab Preferences dialog.
type SettingsTab uint8

const (
	SettingsTabAppearance SettingsTab = iota
	SettingsTabFonts
	SettingsTabJujutsu
	SettingsTabIntegrations
	SettingsTabShortcuts
	SettingsTabAbout
)

// SettingsDialogState holds editable preferences, live-preview rollback snapshots, and async JJ diagnostics.
type SettingsDialogState struct {
	Open    bool
	WasOpen bool
	Saved   bool
	Tab     SettingsTab
	Scroll  ui.ScrollState

	ThemeID           string
	Locale            string
	UIFontFamily      string
	UIFontSize        float32
	MonoFontFamily    string
	MonoFontSize      float32
	UIZoom            float32
	RowDensity        string
	DefaultDiffLayout string

	BookmarkMode         string
	HideGitTrackingRefs  bool
	AnnotateShowChangeID bool
	AnnotateShowAuthor   bool
	AnnotateShowTime     bool
	JJBinary             string
	DefaultCloneDir      string
	LogLimitText         string
	RemoteTimeoutTxt     string
	MaxPreviewMBText     string

	ReviewGuardEnabled bool
	SelfAliasesText    string

	ShortcutQuery string

	// Rollback snapshot taken when opening Settings for Cancel/Escape reversion.
	OrigThemeID              string
	OrigUIFontFamily         string
	OrigUIFontSize           float32
	OrigMonoFontFamily       string
	OrigMonoFontSize         float32
	OrigUIZoom               float32
	OrigRowDensity           string
	OrigHideGitTrackingRefs  bool
	OrigAnnotateShowChangeID bool
	OrigAnnotateShowAuthor   bool
	OrigAnnotateShowTime     bool

	// Async JJ / GitHub environment diagnostics.
	LoadGen          uint64
	JJVersion        string
	JJConfigScope    string // "user" or "repo"
	JJUserName       string
	JJUserEmail      string
	JJDiffEditor     string
	JJMergeEditor    string
	JJLoaded         jj.JJConfigSnapshot
	JJConfigRows     []JJConfigRow
	JJConfigFilter   string
	JJConfigQuery    string
	JJConfigPage     int
	JJNewConfigKey   string
	JJNewConfigValue string
	JJNewConfigNote  string
	JJConfigPath     string
	JJLoading        bool
	JJStatusMsg      string
	JJErr            string

	GHChecking bool
	GHLogin    string
	GHErr      string
	ClearPAT   bool
}

// JJConfigRow binds one effective jj configuration entry to its editable value and note.
type JJConfigRow struct {
	Name        string
	LoadedValue string
	EditValue   string
	LoadedNote  string
	Note        string
	Source      string
	Path        string
	Overridden  bool
	OtherScope  string
	OtherValue  string
	OtherNote   string
	Pending     bool
}

const (
	jjConfigFilterAll      = "all"
	jjConfigFilterRevsets  = "revsets"
	jjConfigFilterAliases  = "aliases"
	jjConfigFilterModified = "modified"
	jjConfigPageSize       = 8
)

func (a *App) openSettingsDialog(tabs ...SettingsTab) {
	tab := SettingsTabAppearance
	if len(tabs) > 0 {
		tab = tabs[0]
	}
	loc := a.cfg.Locale
	if loc != i18n.LocaleZhHans && loc != i18n.LocaleEn {
		loc = ""
	}
	maxMB := float64(a.cfg.MaxPreviewBytes) / (1024 * 1024)
	if maxMB <= 0 {
		maxMB = 2
	}
	scope := "user"
	if a.activeProject() != nil {
		scope = "repo"
	}
	nextGen := a.settingsDlg.LoadGen + 1
	a.settingsDlg = SettingsDialogState{
		Open:                     true,
		WasOpen:                  true,
		Saved:                    false,
		Tab:                      tab,
		ThemeID:                  a.cfg.ThemeID,
		Locale:                   loc,
		UIFontFamily:             a.cfg.UIFontFamily,
		UIFontSize:               a.cfg.UIFontSize,
		MonoFontFamily:           a.cfg.MonoFontFamily,
		MonoFontSize:             a.cfg.MonoFontSize,
		UIZoom:                   a.cfg.UIZoom,
		RowDensity:               a.cfg.RowDensity,
		DefaultDiffLayout:        a.cfg.DefaultDiffLayout,
		BookmarkMode:             a.cfg.BookmarkSwitchMode,
		HideGitTrackingRefs:      a.cfg.HideGitTrackingRefs,
		AnnotateShowChangeID:     a.cfg.AnnotateShowChangeID,
		AnnotateShowAuthor:       a.cfg.AnnotateShowAuthor,
		AnnotateShowTime:         a.cfg.AnnotateShowTime,
		JJBinary:                 a.cfg.JJBinary,
		DefaultCloneDir:          a.cfg.DefaultCloneDir,
		LogLimitText:             strconv.Itoa(a.cfg.LogLimit),
		RemoteTimeoutTxt:         strconv.Itoa(a.cfg.RemoteTimeoutSec),
		MaxPreviewMBText:         strconv.FormatFloat(maxMB, 'f', 1, 64),
		ReviewGuardEnabled:       a.cfg.ReviewGuardEnabled,
		SelfAliasesText:          formatAliasesCSV(a.cfg.SelfEmailAliases),
		OrigThemeID:              a.cfg.ThemeID,
		OrigUIFontFamily:         a.cfg.UIFontFamily,
		OrigUIFontSize:           a.cfg.UIFontSize,
		OrigMonoFontFamily:       a.cfg.MonoFontFamily,
		OrigMonoFontSize:         a.cfg.MonoFontSize,
		OrigUIZoom:               a.cfg.UIZoom,
		OrigRowDensity:           a.cfg.RowDensity,
		OrigHideGitTrackingRefs:  a.cfg.HideGitTrackingRefs,
		OrigAnnotateShowChangeID: a.cfg.AnnotateShowChangeID,
		OrigAnnotateShowAuthor:   a.cfg.AnnotateShowAuthor,
		OrigAnnotateShowTime:     a.cfg.AnnotateShowTime,
		LoadGen:                  nextGen,
		JJConfigScope:            scope,
		JJConfigFilter:           jjConfigFilterAll,
	}
	a.loadSettingsDiagnostics()
}

func (a *App) loadSettingsDiagnostics() {
	gen := a.settingsDlg.LoadGen
	bin := strings.TrimSpace(a.settingsDlg.JJBinary)
	if bin == "" {
		bin = a.cfg.JJBinary
	}
	repoDir := ""
	if p := a.activeProject(); p != nil {
		repoDir = p.Path
	}
	a.settingsDlg.JJLoading = true
	a.settingsDlg.JJErr = ""
	a.settingsDlg.GHChecking = true
	a.settingsDlg.GHLogin = ""
	a.settingsDlg.GHErr = ""

	runner := jj.NewExecRunner(bin)
	a.goBG(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		ver, verErr := jj.Version(ctx, runner)
		snap, cfgErr := jj.ReadJJConfig(ctx, runner, repoDir, a.settingsDlg.JJConfigScope)
		a.postUI(func() {
			if a.settingsDlg.LoadGen != gen {
				return
			}
			a.settingsDlg.JJLoading = false
			if verErr != nil {
				a.settingsDlg.JJErr = verErr.Error()
			} else {
				a.settingsDlg.JJVersion = ver
			}
			if cfgErr == nil {
				a.settingsDlg.JJLoaded = snap
				a.settingsDlg.JJUserName = snap.UserName
				a.settingsDlg.JJUserEmail = snap.UserEmail
				a.settingsDlg.JJDiffEditor = snap.DiffEditor
				a.settingsDlg.JJMergeEditor = snap.MergeEditor
				a.settingsDlg.JJConfigPath = snap.ConfigPath
				a.settingsDlg.JJConfigRows = jjConfigRowsFromSnapshot(snap)
				a.clampJJConfigPage()
			} else if verErr == nil {
				a.settingsDlg.JJErr = cfgErr.Error()
			}
		})
	})

	sealed := a.cfg.EncryptedGitHubPAT
	a.goBG(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		auth, err := gh.Service{JJ: bin}.Authenticate(ctx, "", sealed, true)
		a.postUI(func() {
			if a.settingsDlg.LoadGen != gen {
				return
			}
			a.settingsDlg.GHChecking = false
			if err != nil {
				a.settingsDlg.GHErr = err.Error()
				return
			}
			a.settingsDlg.GHLogin = auth.Login()
		})
	})
}

func jjConfigRowsFromSnapshot(snap jj.JJConfigSnapshot) []JJConfigRow {
	rows := make([]JJConfigRow, 0, len(snap.Entries))
	for _, entry := range snap.Entries {
		if isDedicatedJJConfigKey(entry.Name) {
			continue
		}
		note := snap.Notes[entry.Name]
		row := JJConfigRow{
			Name:        entry.Name,
			LoadedValue: entry.Value,
			EditValue:   entry.Value,
			LoadedNote:  note,
			Note:        note,
			Source:      entry.Source,
			Path:        entry.Path,
			Overridden:  entry.Overridden,
			OtherScope:  entry.OtherScope,
			OtherValue:  entry.OtherValue,
			OtherNote:   snap.OtherNotes[entry.Name],
		}
		rows = append(rows, row)
	}
	return rows
}

func isDedicatedJJConfigKey(key string) bool {
	return key == "user.name" || key == "user.email" || key == "ui.diff-editor" || key == "ui.merge-editor"
}

func filteredJJConfigRows(rows []JJConfigRow, filter, query string) []int {
	query = strings.ToLower(strings.TrimSpace(query))
	indices := make([]int, 0, len(rows))
	for index, row := range rows {
		switch filter {
		case jjConfigFilterRevsets:
			if !strings.HasPrefix(row.Name, "revset-aliases.") {
				continue
			}
		case jjConfigFilterAliases:
			if !strings.HasPrefix(row.Name, "aliases.") {
				continue
			}
		case jjConfigFilterModified:
			if !jjConfigRowModified(row) {
				continue
			}
		}
		if query == "" {
			indices = append(indices, index)
			continue
		}
		haystack := strings.ToLower(row.Name + " " + row.EditValue + " " + row.Note + " " + row.Source + " " + row.Path + " " + row.OtherScope + " " + row.OtherValue + " " + row.OtherNote)
		if strings.Contains(haystack, query) {
			indices = append(indices, index)
		}
	}
	return indices
}

func jjConfigRowModified(row JJConfigRow) bool {
	return row.Pending || row.EditValue != row.LoadedValue ||
		strings.TrimSpace(row.Note) != strings.TrimSpace(row.LoadedNote)
}

func (a *App) clampJJConfigPage() {
	indices := filteredJJConfigRows(a.settingsDlg.JJConfigRows, a.settingsDlg.JJConfigFilter, a.settingsDlg.JJConfigQuery)
	pageCount := (len(indices) + jjConfigPageSize - 1) / jjConfigPageSize
	if pageCount == 0 {
		pageCount = 1
	}
	a.settingsDlg.JJConfigPage = min(max(a.settingsDlg.JJConfigPage, 0), pageCount-1)
}

func (a *App) addJJConfigRow() {
	key := strings.TrimSpace(a.settingsDlg.JJNewConfigKey)
	value := strings.TrimSpace(a.settingsDlg.JJNewConfigValue)
	if key == "" || value == "" {
		a.settingsDlg.JJErr = a.tr.T("settings.jj.config_add_required")
		return
	}
	if !json.Valid([]byte(value)) {
		a.settingsDlg.JJErr = a.tr.T("settings.jj.config_invalid_json")
		return
	}
	note := strings.TrimSpace(a.settingsDlg.JJNewConfigNote)
	for index := range a.settingsDlg.JJConfigRows {
		if a.settingsDlg.JJConfigRows[index].Name == key {
			a.settingsDlg.JJConfigRows[index].EditValue = value
			a.settingsDlg.JJConfigRows[index].Note = note
			a.settingsDlg.JJConfigRows[index].Pending = true
			a.resetJJConfigAddForm()
			a.settingsDlg.JJConfigFilter = jjConfigFilterModified
			a.clampJJConfigPage()
			return
		}
	}
	a.settingsDlg.JJConfigRows = append(a.settingsDlg.JJConfigRows, JJConfigRow{
		Name:      key,
		EditValue: value,
		Note:      note,
		Pending:   true,
	})
	a.resetJJConfigAddForm()
	a.settingsDlg.JJConfigFilter = jjConfigFilterModified
	indices := filteredJJConfigRows(a.settingsDlg.JJConfigRows, a.settingsDlg.JJConfigFilter, a.settingsDlg.JJConfigQuery)
	a.settingsDlg.JJConfigPage = max((len(indices)-1)/jjConfigPageSize, 0)
}

func (a *App) resetJJConfigAddForm() {
	a.settingsDlg.JJNewConfigKey = ""
	a.settingsDlg.JJNewConfigValue = ""
	a.settingsDlg.JJNewConfigNote = ""
	a.settingsDlg.JJErr = ""
	a.settingsDlg.JJStatusMsg = ""
}

func (a *App) setJJConfigSnapshot(snap jj.JJConfigSnapshot) {
	a.settingsDlg.JJLoaded = snap
	a.settingsDlg.JJUserName = snap.UserName
	a.settingsDlg.JJUserEmail = snap.UserEmail
	a.settingsDlg.JJDiffEditor = snap.DiffEditor
	a.settingsDlg.JJMergeEditor = snap.MergeEditor
	a.settingsDlg.JJConfigPath = snap.ConfigPath
	a.settingsDlg.JJConfigRows = jjConfigRowsFromSnapshot(snap)
	a.clampJJConfigPage()
}

func jjConfigLoadedValue(snap jj.JJConfigSnapshot, key string) string {
	switch key {
	case "user.name":
		return snap.UserName
	case "user.email":
		return snap.UserEmail
	case "ui.diff-editor":
		return snap.DiffEditor
	case "ui.merge-editor":
		return snap.MergeEditor
	default:
		for _, entry := range snap.Entries {
			if entry.Name == key {
				return entry.Value
			}
		}
		return ""
	}
}

func (a *App) previewSettings() {
	if a.settingsDlg.ThemeID != "" {
		a.cfg.ThemeID = a.settingsDlg.ThemeID
	}
	a.cfg.UIFontFamily = strings.TrimSpace(a.settingsDlg.UIFontFamily)
	if a.settingsDlg.UIFontSize > 0 {
		a.cfg.UIFontSize = a.settingsDlg.UIFontSize
	}
	a.cfg.MonoFontFamily = strings.TrimSpace(a.settingsDlg.MonoFontFamily)
	if a.settingsDlg.MonoFontSize > 0 {
		a.cfg.MonoFontSize = a.settingsDlg.MonoFontSize
	}
	if a.settingsDlg.UIZoom > 0 {
		a.cfg.UIZoom = a.settingsDlg.UIZoom
	}
	if a.settingsDlg.RowDensity != "" {
		a.cfg.RowDensity = a.settingsDlg.RowDensity
	}
	a.cfg.HideGitTrackingRefs = a.settingsDlg.HideGitTrackingRefs
	if a.settingsDlg.AnnotateShowChangeID || a.settingsDlg.AnnotateShowAuthor || a.settingsDlg.AnnotateShowTime {
		a.cfg.AnnotateShowChangeID = a.settingsDlg.AnnotateShowChangeID
		a.cfg.AnnotateShowAuthor = a.settingsDlg.AnnotateShowAuthor
		a.cfg.AnnotateShowTime = a.settingsDlg.AnnotateShowTime
	}
	a.syncNativeTheme()
}

func (a *App) revertSettingsPreview() {
	a.cfg.ThemeID = a.settingsDlg.OrigThemeID
	a.cfg.UIFontFamily = a.settingsDlg.OrigUIFontFamily
	a.cfg.UIFontSize = a.settingsDlg.OrigUIFontSize
	a.cfg.MonoFontFamily = a.settingsDlg.OrigMonoFontFamily
	a.cfg.MonoFontSize = a.settingsDlg.OrigMonoFontSize
	a.cfg.UIZoom = a.settingsDlg.OrigUIZoom
	a.cfg.RowDensity = a.settingsDlg.OrigRowDensity
	a.cfg.HideGitTrackingRefs = a.settingsDlg.OrigHideGitTrackingRefs
	a.cfg.AnnotateShowChangeID = a.settingsDlg.OrigAnnotateShowChangeID
	a.cfg.AnnotateShowAuthor = a.settingsDlg.OrigAnnotateShowAuthor
	a.cfg.AnnotateShowTime = a.settingsDlg.OrigAnnotateShowTime
	a.syncNativeTheme()
}

func (a *App) applySettings() {
	a.settingsDlg.Saved = true
	a.previewSettings()

	if a.settingsDlg.DefaultDiffLayout == "unified" {
		a.cfg.DefaultDiffLayout = "unified"
	} else {
		a.cfg.DefaultDiffLayout = "split"
	}
	if a.settingsDlg.BookmarkMode == "edit" {
		a.cfg.BookmarkSwitchMode = "edit"
	} else {
		a.cfg.BookmarkSwitchMode = "new"
	}
	if bin := strings.TrimSpace(a.settingsDlg.JJBinary); bin != "" {
		a.cfg.JJBinary = bin
	}
	a.cfg.DefaultCloneDir = strings.TrimSpace(a.settingsDlg.DefaultCloneDir)
	prevLogLimit := a.cfg.LogLimit
	if n, err := strconv.Atoi(strings.TrimSpace(a.settingsDlg.LogLimitText)); err == nil && n > 0 {
		a.cfg.LogLimit = min(n, config.MaxAllowedLogLimit)
	}
	if sec, err := strconv.Atoi(strings.TrimSpace(a.settingsDlg.RemoteTimeoutTxt)); err == nil && sec > 0 {
		a.cfg.RemoteTimeoutSec = sec
	}
	if mb, err := strconv.ParseFloat(strings.TrimSpace(a.settingsDlg.MaxPreviewMBText), 64); err == nil && mb > 0 {
		a.cfg.MaxPreviewBytes = int64(mb * 1024 * 1024)
	}
	a.cfg.ReviewGuardEnabled = a.settingsDlg.ReviewGuardEnabled
	a.cfg.SelfEmailAliases = parseAliasesCSV(a.settingsDlg.SelfAliasesText)

	a.setLocale(a.settingsDlg.Locale)

	a.runner.SetConfig(a.cfg.JJBinary, time.Duration(a.cfg.RemoteTimeoutSec)*time.Second)
	if a.configLoadError != "" {
		a.pushToast(components.ToastError, a.tr.Tf("status.config_load_failed", a.configLoadError))
		return
	}
	saved := a.cfg
	if a.settingsDlg.ClearPAT {
		saved.EncryptedGitHubPAT = ""
	}
	if a.cfgPath != "" {
		if err := config.Save(a.cfgPath, saved); err != nil {
			a.pushToast(components.ToastError, err.Error())
			return
		}
	}
	a.cfg.EncryptedGitHubPAT = saved.EncryptedGitHubPAT

	if a.cfg.LogLimit != prevLogLimit {
		for _, proj := range a.projects {
			proj.LogLimitOverride = 0
		}
		if p := a.activeProject(); p != nil && p.Project != nil {
			a.RefreshLogOnly(p)
		}
	}

	msg := a.tr.T("toast.settings_saved")
	if p := a.activeProject(); p != nil {
		p.ToastMsg = msg
	} else {
		a.globalToast = msg
	}
	a.pushToast(components.ToastSuccess, msg)
}

func (a *App) applyJJConfigFromSettings() {
	gen := a.settingsDlg.LoadGen
	scope := a.settingsDlg.JJConfigScope
	if scope != "repo" {
		scope = "user"
	}
	repoDir := ""
	if p := a.activeProject(); p != nil {
		repoDir = p.Path
	}
	if scope == "repo" && repoDir == "" {
		scope = "user"
	}
	bin := strings.TrimSpace(a.settingsDlg.JJBinary)
	if bin == "" {
		bin = a.cfg.JJBinary
	}
	type jjConfigChange struct {
		key       string
		value     string
		jsonValue bool
	}
	type jjConfigNoteChange struct {
		key  string
		note string
	}
	loaded := a.settingsDlg.JJLoaded
	changes := []jjConfigChange{
		{key: "user.name", value: a.settingsDlg.JJUserName},
		{key: "user.email", value: a.settingsDlg.JJUserEmail},
		{key: "ui.diff-editor", value: a.settingsDlg.JJDiffEditor},
		{key: "ui.merge-editor", value: a.settingsDlg.JJMergeEditor},
	}
	noteChanges := []jjConfigNoteChange{}
	for _, row := range a.settingsDlg.JJConfigRows {
		if !jjConfigRowModified(row) {
			continue
		}
		if row.Pending || row.EditValue != row.LoadedValue {
			changes = append(changes, jjConfigChange{key: row.Name, value: row.EditValue, jsonValue: true})
		}
		if note := strings.TrimSpace(row.Note); note != strings.TrimSpace(row.LoadedNote) {
			noteChanges = append(noteChanges, jjConfigNoteChange{key: row.Name, note: note})
		}
	}
	a.settingsDlg.JJLoading = true
	a.settingsDlg.JJErr = ""
	a.settingsDlg.JJStatusMsg = ""
	runner := jj.NewExecRunner(bin)
	a.goBG(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var err error
		wroteAny := false
		for _, change := range changes {
			if !change.jsonValue && change.value == jjConfigLoadedValue(loaded, change.key) {
				continue
			}
			if change.jsonValue {
				err = jj.SetJJConfigJSON(ctx, runner, repoDir, scope, change.key, change.value)
			} else {
				err = jj.SetJJConfig(ctx, runner, repoDir, scope, change.key, change.value)
			}
			if err != nil {
				break
			}
			wroteAny = true
		}
		for _, noteChange := range noteChanges {
			if e := jj.SetJJConfigNote(ctx, runner, repoDir, scope, noteChange.key, noteChange.note); e != nil {
				err = e
				break
			}
			wroteAny = true
		}
		snap := loaded
		if wroteAny {
			refreshed, refreshErr := jj.ReadJJConfig(ctx, runner, repoDir, scope)
			if refreshErr != nil {
				if err != nil {
					err = fmt.Errorf("%v; refresh: %w", err, refreshErr)
				} else {
					err = refreshErr
				}
			} else {
				snap = refreshed
			}
		}
		a.postUI(func() {
			if a.settingsDlg.LoadGen != gen {
				return
			}
			a.settingsDlg.JJLoading = false
			if wroteAny {
				a.setJJConfigSnapshot(snap)
			}
			if err != nil {
				a.settingsDlg.JJErr = err.Error()
				return
			}
			msg := a.tr.T("toast.jj_config_saved")
			a.settingsDlg.JJStatusMsg = msg
			a.pushToast(components.ToastSuccess, msg)
			if p := a.activeProject(); p != nil {
				a.checkDoctor(p)
			}
		})
	})
}

func (a *App) renderSettingsDialog(c *ui.Context) {
	t := c.Theme()
	title := a.tr.T("dialog.settings.title")
	components.Dialog(c.Key("settings-dialog"), &a.settingsDlg.Open, components.DialogOptions{
		Label: title,
	}, func(panel ui.Element) {
		panel.Width(820).Height(560).Padding(0).Gap(0).Radius(t.Radius * 1.5).Clip()

		ui.Row(c).Fill().Children(func() {
			// Left navigation rail
			ui.Column(c.Key("settings-nav-rail")).Width(198).FillHeight().Background(a.theme.SidebarBg).Padding(t.Space(3), t.Space(2)).Gap(t.Space(2)).Children(func() {
				ui.Row(c).Padding(t.Space(0.5), t.Space(1.5)).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
					a.renderAppLogo(c, 22)
					ui.Column(c).Gap(0).Children(func() {
						components.Text(c, title).Bold().FontSize(14).SingleLine()
						components.Text(c, "jjgo v"+a.appVersion).FontSize(11).TextColor(t.TextMuted).SingleLine()
					})
				})
				ui.Box(c).FillWidth().Height(1).Background(a.theme.PanelDivider)

				navItem := func(tab SettingsTab, key string, icon *ui.SVG) {
					active := a.settingsDlg.Tab == tab
					variant := components.ButtonGhost
					if active {
						variant = components.ButtonToolbar
					}
					btn := components.Button(c.Key("settings-nav-"+key), "", variant).
						FillWidth().Height(34).Padding(0, t.Space(2)).Radius(t.Radius).
						Label(a.tr.T("settings.tab." + key)).
						Children(func() {
							ui.Row(c).FillWidth().Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
								clr := t.TextMuted
								if active {
									clr = t.Accent
								}
								components.Icon(c, icon).Size(15, 15).TextColor(clr)
								el := components.Text(c, a.tr.T("settings.tab."+key)).FontSize(13).SingleLine()
								if active {
									el.Bold()
								} else {
									el.TextColor(t.TextMuted)
								}
							})
						})
					btn.OnClick(func() {
						a.settingsDlg.Tab = tab
						a.settingsDlg.Scroll.Y = 0
					})
				}

				ui.Column(c).FillWidth().Gap(t.Space(0.75)).Children(func() {
					navItem(SettingsTabAppearance, "appearance", lucide.Palette())
					navItem(SettingsTabFonts, "fonts", lucide.Type())
					navItem(SettingsTabJujutsu, "jujutsu", lucide.GitBranch())
					navItem(SettingsTabIntegrations, "integrations", lucide.ShieldCheck())
					navItem(SettingsTabShortcuts, "shortcuts", lucide.Keyboard())
					navItem(SettingsTabAbout, "about", lucide.Info())
				})
			})

			ui.Box(c).Width(1).FillHeight().Background(a.theme.PanelDivider)

			// Right content column
			ui.Column(c.Key("settings-body-col")).Grow(1).MinWidth(0).FillHeight().Background(t.Background).Children(func() {
				a.renderSettingsTabHeader(c)
				ui.Box(c).FillWidth().Height(1).Background(a.theme.PanelDivider)

				ui.Scroll(c.Key("settings-scroll-body")).TrackScroll(&a.settingsDlg.Scroll).Grow(1).Basis(0).MinHeight(0).FillWidth().Padding(t.Space(3)).Gap(t.Space(2.5)).Children(func() {
					switch a.settingsDlg.Tab {
					case SettingsTabFonts:
						a.renderSettingsFontsTab(c)
					case SettingsTabJujutsu:
						a.renderSettingsJujutsuTab(c)
					case SettingsTabIntegrations:
						a.renderSettingsIntegrationsTab(c)
					case SettingsTabShortcuts:
						a.renderSettingsShortcutsTab(c)
					case SettingsTabAbout:
						a.renderSettingsAboutTab(c)
					default:
						a.renderSettingsAppearanceTab(c)
					}
				})

				ui.Box(c).FillWidth().Height(1).Background(a.theme.PanelDivider)
				ui.Row(c.Key("settings-footer")).FillWidth().Padding(t.Space(2), t.Space(3)).Gap(t.Space(2)).AlignItems(ui.Center).Background(t.Surface).Children(func() {
					ui.Spacer(c)
					if components.Button(c.Key("settings-cancel-btn"), a.tr.T("dialog.cancel"), components.ButtonSecondary).Clicked() {
						a.revertSettingsPreview()
						a.settingsDlg.Open = false
					}
					if components.Button(c.Key("settings-save-btn"), a.tr.T("dialog.save"), components.ButtonPrimary).Clicked() {
						a.applyJJConfigFromSettings()
						a.applySettings()
						a.settingsDlg.Open = false
					}
				})
			})
		})
	})

	if a.settingsDlg.WasOpen && !a.settingsDlg.Open && !a.settingsDlg.Saved {
		a.revertSettingsPreview()
	}
	a.settingsDlg.WasOpen = a.settingsDlg.Open
}

func (a *App) renderSettingsTabHeader(c *ui.Context) {
	t := c.Theme()
	key := "appearance"
	icon := lucide.Palette()
	switch a.settingsDlg.Tab {
	case SettingsTabFonts:
		key, icon = "fonts", lucide.Type()
	case SettingsTabJujutsu:
		key, icon = "jujutsu", lucide.GitBranch()
	case SettingsTabIntegrations:
		key, icon = "integrations", lucide.ShieldCheck()
	case SettingsTabShortcuts:
		key, icon = "shortcuts", lucide.Keyboard()
	case SettingsTabAbout:
		key, icon = "about", lucide.Info()
	}
	ui.Row(c).FillWidth().Padding(t.Space(2.5), t.Space(3)).Gap(t.Space(2)).AlignItems(ui.Center).Background(t.Surface).Children(func() {
		components.Icon(c, icon).Size(17, 17).TextColor(t.Accent)
		ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(0.25)).Children(func() {
			components.Text(c, a.tr.T("settings.tab."+key)).Bold().FontSize(15).SingleLine()
			components.Text(c, a.tr.T("settings.tab."+key+"_desc")).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
		})
	})
}

func (a *App) settingsSectionCard(c *ui.Context, key, title string, body func()) {
	t := c.Theme()
	ui.Column(c.Key(key)).FillWidth().Shrink(0).Padding(t.Space(2.5)).Gap(t.Space(2)).
		Background(t.Surface).Border(1, a.theme.SubtleBorder).Radius(t.Radius).Children(func() {
		if title != "" {
			components.Text(c, title).Bold().FontSize(13)
		}
		body()
	})
}

func (a *App) renderSettingsAppearanceTab(c *ui.Context) {
	t := c.Theme()
	systemDark := c.Theme().Dark

	a.settingsSectionCard(c, "sec-theme", a.tr.T("dialog.settings.theme"), func() {
		presets := theme.Presets()
		for row := 0; row < len(presets); row += 2 {
			ui.Row(c).FillWidth().Gap(t.Space(1.5)).Children(func() {
				for col := 0; col < 2; col++ {
					idx := row + col
					if idx >= len(presets) {
						ui.Box(c).Grow(1).Basis(0)
						continue
					}
					pr := presets[idx]
					selected := a.settingsDlg.ThemeID == pr.ID
					bg, surf, acc, txt := theme.PresetPreview(pr.ID, systemDark)
					cardBorder := a.theme.SubtleBorder
					if selected {
						cardBorder = t.Accent
					}
					btn := components.Button(c.Key("theme-card-"+pr.ID), "", components.ButtonGhost).
						Grow(1).Basis(0).Padding(t.Space(1.5), t.Space(2)).Radius(t.Radius).
						Background(t.Background).Border(1, cardBorder).
						Children(func() {
							ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
								// Mini palette swatch preview
								ui.Row(c).Padding(3).Gap(2).Background(bg).Border(1, a.theme.SubtleBorder).Radius(4).AlignItems(ui.Center).Children(func() {
									ui.Box(c).Size(10, 14).Radius(2).Background(surf)
									ui.Box(c).Size(10, 14).Radius(2).Background(acc)
									ui.Box(c).Size(4, 14).Radius(2).Background(txt)
								})
								el := components.Text(c, a.tr.T(pr.LabelKey)).FontSize(12.5).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
								if selected {
									el.Bold()
									components.Icon(c, lucide.Check()).Size(13, 13).TextColor(t.Accent)
								}
							})
						})
					if btn.Clicked() {
						a.settingsDlg.ThemeID = pr.ID
						a.previewSettings()
					}
				}
			})
		}
	})

	a.settingsSectionCard(c, "sec-locale-scale", a.tr.T("dialog.settings.locale"), func() {
		locSel := components.Select(c.Key("settings-locale-select"), &a.settingsDlg.Locale)
		locLabel := func(v string) string {
			switch v {
			case i18n.LocaleZhHans:
				return a.tr.T("lang.zh-Hans")
			case i18n.LocaleEn:
				return a.tr.T("lang.en")
			default:
				return a.tr.T("dialog.settings.locale_system")
			}
		}
		locSel.Trigger.FillWidth().Children(func() {
			components.Text(c, locLabel(a.settingsDlg.Locale)).SingleLine()
		})
		locSel.Popup(func(_ ui.Element) {
			for _, v := range []string{"", i18n.LocaleZhHans, i18n.LocaleEn} {
				item := locSel.Item(v)
				item.Children(func() { components.Text(c, locLabel(v)).SingleLine() })
			}
		})

		ui.Box(c).FillWidth().Height(1).Background(a.theme.PanelDivider)

		// Interface Zoom
		components.Text(c, a.tr.T("settings.appearance.zoom")).FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).FillWidth().Gap(t.Space(1)).Wrap().Children(func() {
			for _, z := range []float32{0.85, 0.90, 1.00, 1.10, 1.25} {
				zoom := z
				active := a.settingsDlg.UIZoom >= zoom-0.02 && a.settingsDlg.UIZoom <= zoom+0.02
				variant := components.ButtonOutline
				if active {
					variant = components.ButtonPrimary
				}
				label := fmt.Sprintf("%d%%", int(zoom*100+0.5))
				if components.Button(c.Key("zoom-"+label), label, variant).Padding(t.Space(0.75), t.Space(1.75)).Clicked() {
					a.settingsDlg.UIZoom = zoom
					a.previewSettings()
				}
			}
		})

		// Row Density
		components.Text(c, a.tr.T("settings.appearance.density")).FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).FillWidth().Gap(t.Space(1)).Children(func() {
			for _, d := range []struct{ id, key string }{
				{"compact", "settings.appearance.density_compact"},
				{"comfortable", "settings.appearance.density_comfortable"},
				{"spacious", "settings.appearance.density_spacious"},
			} {
				variant := components.ButtonOutline
				if a.settingsDlg.RowDensity == d.id {
					variant = components.ButtonPrimary
				}
				if components.Button(c.Key("density-"+d.id), a.tr.T(d.key), variant).Padding(t.Space(0.75), t.Space(1.75)).Clicked() {
					a.settingsDlg.RowDensity = d.id
					a.previewSettings()
				}
			}
		})

		// Default Diff Layout
		components.Text(c, a.tr.T("settings.appearance.diff_layout")).FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).FillWidth().Gap(t.Space(1)).Children(func() {
			for _, l := range []struct{ id, key string }{
				{"split", "diff.layout.split"},
				{"unified", "diff.layout.unified"},
			} {
				variant := components.ButtonOutline
				if a.settingsDlg.DefaultDiffLayout == l.id {
					variant = components.ButtonPrimary
				}
				if components.Button(c.Key("diff-def-"+l.id), a.tr.T(l.key), variant).Padding(t.Space(0.75), t.Space(1.75)).Clicked() {
					a.settingsDlg.DefaultDiffLayout = l.id
				}
			}
		})
	})
}

func (a *App) renderSettingsFontsTab(c *ui.Context) {
	t := c.Theme()

	a.settingsSectionCard(c, "sec-ui-font", a.tr.T("settings.fonts.ui_section"), func() {
		components.Text(c, a.tr.T("settings.fonts.family")).FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).FillWidth().Gap(t.Space(1)).Wrap().Children(func() {
			for _, preset := range []struct{ label, val string }{
				{"Default Stack", theme.UIFontFamily},
				{"Segoe UI", "Segoe UI"},
				{"Microsoft YaHei UI", "Microsoft YaHei UI"},
			} {
				current := a.settingsDlg.UIFontFamily
				if current == "" {
					current = theme.UIFontFamily
				}
				variant := components.ButtonOutline
				if current == preset.val {
					variant = components.ButtonPrimary
				}
				if components.Button(c.Key("uifont-"+preset.label), preset.label, variant).Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
					a.settingsDlg.UIFontFamily = preset.val
					a.previewSettings()
				}
			}
		})
		ui.Row(c).FillWidth().Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				inp := components.TextBox(c.Key("ui-font-input"), &a.settingsDlg.UIFontFamily, components.TextBoxOptions{}).
					Placeholder(theme.UIFontFamily).FillWidth()
				if inp.Changed() {
					a.previewSettings()
				}
			})
			ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
				components.Text(c, a.tr.T("settings.fonts.size")).FontSize(12).TextColor(t.TextMuted)
				if components.Button(c.Key("ui-font-dec"), "-", components.ButtonOutline).Size(26, 26).Padding(0).Center().
					Disabled(a.settingsDlg.UIFontSize <= 11).Clicked() {
					a.settingsDlg.UIFontSize = max(11, a.settingsDlg.UIFontSize-0.5)
					a.previewSettings()
				}
				components.Text(c, fmt.Sprintf("%.1f", a.settingsDlg.UIFontSize)).Font(a.theme.MonoFont.Family).Width(36)
				if components.Button(c.Key("ui-font-inc"), "+", components.ButtonOutline).Size(26, 26).Padding(0).Center().
					Disabled(a.settingsDlg.UIFontSize >= 18).Clicked() {
					a.settingsDlg.UIFontSize = min(18, a.settingsDlg.UIFontSize+0.5)
					a.previewSettings()
				}
			})
		})
	})

	a.settingsSectionCard(c, "sec-mono-font", a.tr.T("settings.fonts.mono_section"), func() {
		components.Text(c, a.tr.T("settings.fonts.family")).FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).FillWidth().Gap(t.Space(1)).Wrap().Children(func() {
			for _, preset := range []struct{ label, val string }{
				{"Default Stack", theme.MonoFontFamily},
				{"JetBrains Mono", "JetBrains Mono, Microsoft YaHei UI"},
				{"Cascadia Mono", "Cascadia Mono, Microsoft YaHei UI"},
				{"Consolas", "Consolas, Microsoft YaHei UI"},
			} {
				current := a.settingsDlg.MonoFontFamily
				if current == "" {
					current = theme.MonoFontFamily
				}
				variant := components.ButtonOutline
				if current == preset.val {
					variant = components.ButtonPrimary
				}
				if components.Button(c.Key("monofont-"+preset.label), preset.label, variant).Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
					a.settingsDlg.MonoFontFamily = preset.val
					a.previewSettings()
				}
			}
		})
		ui.Row(c).FillWidth().Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				inp := components.TextBox(c.Key("mono-font-input"), &a.settingsDlg.MonoFontFamily, components.TextBoxOptions{}).
					Placeholder(theme.MonoFontFamily).FillWidth()
				if inp.Changed() {
					a.previewSettings()
				}
			})
			ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
				components.Text(c, a.tr.T("settings.fonts.size")).FontSize(12).TextColor(t.TextMuted)
				if components.Button(c.Key("mono-font-dec"), "-", components.ButtonOutline).Size(26, 26).Padding(0).Center().
					Disabled(a.settingsDlg.MonoFontSize <= 10).Clicked() {
					a.settingsDlg.MonoFontSize = max(10, a.settingsDlg.MonoFontSize-0.5)
					a.previewSettings()
				}
				components.Text(c, fmt.Sprintf("%.1f", a.settingsDlg.MonoFontSize)).Font(a.theme.MonoFont.Family).Width(36)
				if components.Button(c.Key("mono-font-inc"), "+", components.ButtonOutline).Size(26, 26).Padding(0).Center().
					Disabled(a.settingsDlg.MonoFontSize >= 20).Clicked() {
					a.settingsDlg.MonoFontSize = min(20, a.settingsDlg.MonoFontSize+0.5)
					a.previewSettings()
				}
			})
		})
	})

	a.settingsSectionCard(c, "sec-font-preview", a.tr.T("settings.fonts.preview_title"), func() {
		uiFamily := strings.TrimSpace(a.settingsDlg.UIFontFamily)
		if uiFamily == "" {
			uiFamily = theme.UIFontFamily
		}
		monoFamily := strings.TrimSpace(a.settingsDlg.MonoFontFamily)
		if monoFamily == "" {
			monoFamily = theme.MonoFontFamily
		}
		components.Text(c, a.tr.T("settings.fonts.preview_ui")).Font(uiFamily).FontSize(a.settingsDlg.UIFontSize)
		ui.Column(c).FillWidth().Padding(t.Space(2)).Gap(t.Space(0.75)).Background(a.theme.ConsoleBg).Border(1, a.theme.SubtleBorder).Radius(t.Radius).Children(func() {
			components.Text(c, "qpvuntsm  @  feat: refine desktop typography & layout").Font(monoFamily).FontSize(a.settingsDlg.MonoFontSize).Bold().TextColor(t.Accent)
			components.Text(c, "- base.FontSize = 13").Font(monoFamily).FontSize(a.settingsDlg.MonoFontSize).TextColor(a.theme.Deleted)
			components.Text(c, "+ base.FontSize = cfg.UIFontSize // 0123456789").Font(monoFamily).FontSize(a.settingsDlg.MonoFontSize).TextColor(a.theme.Added)
		})
		ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
			if components.Button(c.Key("fonts-reset-btn"), a.tr.T("settings.fonts.reset"), components.ButtonOutline).Clicked() {
				a.settingsDlg.UIFontFamily = ""
				a.settingsDlg.UIFontSize = config.DefaultUIFontSize
				a.settingsDlg.MonoFontFamily = ""
				a.settingsDlg.MonoFontSize = config.DefaultMonoFontSize
				a.previewSettings()
			}
		})
	})
}

func (a *App) renderSettingsJujutsuTab(c *ui.Context) {
	t := c.Theme()

	a.settingsSectionCard(c, "sec-jj-env", a.tr.T("settings.jj.env_section"), func() {
		components.Text(c, a.tr.T("dialog.settings.jj_binary")).FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				components.TextBox(c.Key("settings-jj-bin"), &a.settingsDlg.JJBinary, components.TextBoxOptions{}).FillWidth()
			})
			if components.Button(c.Key("settings-jj-detect"), a.tr.T("settings.jj.detect"), components.ButtonSecondary).
				Disabled(a.settingsDlg.JJLoading).Clicked() {
				a.settingsDlg.LoadGen++
				a.loadSettingsDiagnostics()
			}
		})
		if a.settingsDlg.JJVersion != "" {
			components.Badge(c, a.settingsDlg.JJVersion, components.BadgeOptions{Tone: components.BadgeSuccess})
		} else if a.settingsDlg.JJErr != "" {
			components.Text(c, a.settingsDlg.JJErr).FontSize(12).TextColor(t.Danger)
		} else {
			components.Text(c, a.tr.T("settings.jj.version_unknown")).FontSize(12).TextColor(t.TextMuted)
		}
	})

	a.settingsSectionCard(c, "sec-jj-cfg", a.tr.T("settings.jj.config_section"), func() {
		ui.Row(c).FillWidth().Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
			components.Text(c, a.tr.T("settings.jj.scope")).FontSize(12).TextColor(t.TextMuted)
			for _, sc := range []struct {
				id, key string
				dis     bool
			}{
				{"user", "settings.jj.scope_user", false},
				{"repo", "settings.jj.scope_repo", a.activeProject() == nil},
			} {
				variant := components.ButtonOutline
				if a.settingsDlg.JJConfigScope == sc.id {
					variant = components.ButtonPrimary
				}
				if components.Button(c.Key("jj-scope-"+sc.id), a.tr.T(sc.key), variant).
					Disabled(sc.dis).Padding(t.Space(0.5), t.Space(1.5)).Clicked() {
					if a.settingsDlg.JJConfigScope != sc.id {
						a.settingsDlg.JJConfigScope = sc.id
						a.settingsDlg.JJConfigPage = 0
						a.settingsDlg.LoadGen++
						a.loadSettingsDiagnostics()
					}
				}
			}
		})

		ui.Row(c).FillWidth().Gap(t.Space(2)).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				components.Text(c, a.tr.T("settings.jj.user_name")).FontSize(12).TextColor(t.TextMuted)
				components.TextBox(c.Key("jj-cfg-name"), &a.settingsDlg.JJUserName, components.TextBoxOptions{}).FillWidth()
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				components.Text(c, a.tr.T("settings.jj.user_email")).FontSize(12).TextColor(t.TextMuted)
				components.TextBox(c.Key("jj-cfg-email"), &a.settingsDlg.JJUserEmail, components.TextBoxOptions{}).FillWidth()
			})
		})

		ui.Row(c).FillWidth().Gap(t.Space(2)).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				components.Text(c, a.tr.T("settings.jj.diff_editor")).FontSize(12).TextColor(t.TextMuted)
				components.TextBox(c.Key("jj-cfg-diff-ed"), &a.settingsDlg.JJDiffEditor, components.TextBoxOptions{}).FillWidth()
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				components.Text(c, a.tr.T("settings.jj.merge_editor")).FontSize(12).TextColor(t.TextMuted)
				components.TextBox(c.Key("jj-cfg-merge-ed"), &a.settingsDlg.JJMergeEditor, components.TextBoxOptions{}).FillWidth()
			})
		})

		if a.settingsDlg.JJStatusMsg != "" {
			components.Text(c, a.settingsDlg.JJStatusMsg).FontSize(12).TextColor(t.Success)
		}

		ui.Row(c).FillWidth().Gap(t.Space(1.5)).Wrap().Children(func() {
			if components.Button(c.Key("jj-cfg-apply"), a.tr.T("settings.jj.apply_config"), components.ButtonPrimary).
				Disabled(a.settingsDlg.JJLoading).Clicked() {
				a.applyJJConfigFromSettings()
			}
			if a.settingsDlg.JJConfigPath != "" {
				if components.Button(c.Key("jj-cfg-open"), a.tr.T("settings.jj.open_config"), components.ButtonOutline).Clicked() {
					_ = mygo.Shell.OpenPath(a.settingsDlg.JJConfigPath)
				}
			}
			if p := a.activeProject(); p != nil {
				if components.Button(c.Key("jj-cfg-doctor"), a.tr.T("settings.jj.open_doctor"), components.ButtonOutline).Clicked() {
					a.settingsDlg.Open = false
					p.DoctorUI.Open = true
					a.checkDoctor(p)
				}
			}
		})
	})

	a.settingsSectionCard(c, "sec-jj-behavior", a.tr.T("settings.jj.behavior_section"), func() {
		chk := components.Checkbox(c.Key("settings-hide-git-refs"), &a.settingsDlg.HideGitTrackingRefs, a.tr.T("settings.jj.hide_git_refs"))
		if chk.Changed() {
			a.previewSettings()
		}

		components.Text(c, a.tr.T("settings.jj.annotate_fields")).FontSize(12).TextColor(t.TextMuted)
		annEnabled := 0
		for _, on := range []bool{a.settingsDlg.AnnotateShowChangeID, a.settingsDlg.AnnotateShowAuthor, a.settingsDlg.AnnotateShowTime} {
			if on {
				annEnabled++
			}
		}
		ui.Row(c).FillWidth().Gap(t.Space(2)).Wrap().Children(func() {
			annCheck := func(key, labelKey string, val *bool) {
				cb := components.Checkbox(c.Key(key), val, a.tr.T(labelKey)).Disabled(*val && annEnabled <= 1)
				if cb.Changed() {
					a.previewSettings()
				}
			}
			annCheck("settings-ann-change-id", "diff.annotate.field_change_id", &a.settingsDlg.AnnotateShowChangeID)
			annCheck("settings-ann-author", "diff.annotate.field_author", &a.settingsDlg.AnnotateShowAuthor)
			annCheck("settings-ann-time", "diff.annotate.field_time", &a.settingsDlg.AnnotateShowTime)
		})

		components.Text(c, a.tr.T("dialog.settings.bm_mode")).FontSize(12).TextColor(t.TextMuted)
		bmSel := components.Select(c.Key("settings-bm-mode-select"), &a.settingsDlg.BookmarkMode)
		bmLabel := func(v string) string {
			if v == "edit" {
				return a.tr.T("dialog.settings.bm_mode_edit")
			}
			return a.tr.T("dialog.settings.bm_mode_new")
		}
		bmSel.Trigger.FillWidth().Children(func() {
			components.Text(c, bmLabel(a.settingsDlg.BookmarkMode)).SingleLine()
		})
		bmSel.Popup(func(_ ui.Element) {
			for _, v := range []string{"new", "edit"} {
				item := bmSel.Item(v)
				item.Children(func() { components.Text(c, bmLabel(v)).SingleLine() })
			}
		})

		components.Text(c, a.tr.T("settings.jj.clone_dir")).FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).FillWidth().Gap(t.Space(1.5)).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				components.TextBox(c.Key("settings-clone-dir"), &a.settingsDlg.DefaultCloneDir, components.TextBoxOptions{}).FillWidth()
			})
			if components.Button(c.Key("settings-clone-browse"), a.tr.T("settings.jj.browse"), components.ButtonOutline).Clicked() {
				a.goBG(func() {
					dir, err := a.openDirDialog()
					a.postUI(func() {
						if err == nil && strings.TrimSpace(dir) != "" {
							a.settingsDlg.DefaultCloneDir = filepath.Clean(dir)
						}
					})
				})
			}
		})

		ui.Row(c).FillWidth().Gap(t.Space(2)).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				components.Text(c, a.tr.T("dialog.settings.log_limit")).FontSize(12).TextColor(t.TextMuted)
				components.TextBox(c.Key("settings-log-limit"), &a.settingsDlg.LogLimitText, components.TextBoxOptions{}).FillWidth()
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				components.Text(c, a.tr.T("dialog.settings.remote_timeout")).FontSize(12).TextColor(t.TextMuted)
				components.TextBox(c.Key("settings-remote-timeout"), &a.settingsDlg.RemoteTimeoutTxt, components.TextBoxOptions{}).FillWidth()
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				components.Text(c, a.tr.T("settings.jj.max_preview_mb")).FontSize(12).TextColor(t.TextMuted)
				components.TextBox(c.Key("settings-max-preview"), &a.settingsDlg.MaxPreviewMBText, components.TextBoxOptions{}).FillWidth()
			})
		})
	})

	a.settingsSectionCard(c, "sec-jj-all-cfg", a.tr.T("settings.jj.config_all_section"), func() {
		a.renderJJConfigEntries(c)
	})
}

func (a *App) renderJJConfigEntries(c *ui.Context) {
	t := c.Theme()

	components.Text(c, a.tr.T("settings.jj.config_all_hint")).FontSize(12).TextColor(t.TextMuted)

	ui.Row(c).FillWidth().Gap(t.Space(1)).Wrap().Children(func() {
		for _, filter := range []struct {
			id, key string
		}{
			{jjConfigFilterAll, "settings.jj.config_filter_all"},
			{jjConfigFilterRevsets, "settings.jj.config_filter_revsets"},
			{jjConfigFilterAliases, "settings.jj.config_filter_aliases"},
			{jjConfigFilterModified, "settings.jj.config_filter_modified"},
		} {
			variant := components.ButtonOutline
			if a.settingsDlg.JJConfigFilter == filter.id {
				variant = components.ButtonPrimary
			}
			if components.Button(c.Key("jj-config-filter-"+filter.id), a.tr.T(filter.key), variant).
				Padding(t.Space(0.5), t.Space(1.25)).Clicked() {
				a.settingsDlg.JJConfigFilter = filter.id
				a.settingsDlg.JJConfigPage = 0
			}
		}
	})

	components.TextBox(c.Key("jj-config-search"), &a.settingsDlg.JJConfigQuery, components.TextBoxOptions{
		LeadingIcon: lucide.Search(),
	}).Placeholder(a.tr.T("settings.jj.config_search")).FillWidth()

	ui.Column(c.Key("jj-config-add")).FillWidth().Gap(t.Space(1)).Children(func() {
		components.Text(c, a.tr.T("settings.jj.config_add_title")).Bold().FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).FillWidth().Gap(t.Space(2)).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(0.5)).Children(func() {
				components.Text(c, a.tr.T("settings.jj.config_key")).FontSize(11.5).TextColor(t.TextMuted)
				components.TextBox(c.Key("jj-config-new-key"), &a.settingsDlg.JJNewConfigKey, components.TextBoxOptions{}).
					Placeholder(a.tr.T("settings.jj.config_key_placeholder")).FillWidth()
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(0.5)).Children(func() {
				components.Text(c, a.tr.T("settings.jj.config_note")).FontSize(11.5).TextColor(t.TextMuted)
				components.TextBox(c.Key("jj-config-new-note"), &a.settingsDlg.JJNewConfigNote, components.TextBoxOptions{}).
					Placeholder(a.tr.T("settings.jj.config_note_placeholder")).FillWidth()
			})
		})
		components.Text(c, a.tr.T("settings.jj.config_value")).FontSize(11.5).TextColor(t.TextMuted)
		components.TextBox(c.Key("jj-config-new-value"), &a.settingsDlg.JJNewConfigValue, components.TextBoxOptions{Multiline: true}).
			Placeholder(a.tr.T("settings.jj.config_value_placeholder")).Lines(2, 4).FillWidth()
		ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
			if components.Button(c.Key("jj-config-add-btn"), a.tr.T("settings.jj.config_add"), components.ButtonSecondary).Clicked() {
				a.addJJConfigRow()
			}
		})
	})

	indices := filteredJJConfigRows(a.settingsDlg.JJConfigRows, a.settingsDlg.JJConfigFilter, a.settingsDlg.JJConfigQuery)
	a.clampJJConfigPage()
	pageCount := (len(indices) + jjConfigPageSize - 1) / jjConfigPageSize
	if pageCount == 0 {
		pageCount = 1
	}
	start := a.settingsDlg.JJConfigPage * jjConfigPageSize
	end := min(start+jjConfigPageSize, len(indices))
	components.Text(c, a.tr.Tf("settings.jj.config_count", len(indices))).
		FontSize(12).TextColor(t.TextMuted)

	ui.Scroll(c.Key("jj-config-list")).FillWidth().MaxHeight(360).
		Padding(t.Space(1)).Gap(t.Space(1)).
		Background(t.Background).Border(1, a.theme.SubtleBorder).Radius(t.Radius).Children(func() {
		if len(indices) == 0 {
			components.Text(c, a.tr.T("settings.jj.config_empty")).FontSize(12).TextColor(t.TextMuted)
			return
		}
		for _, index := range indices[start:end] {
			row := &a.settingsDlg.JJConfigRows[index]
			modified := jjConfigRowModified(*row)
			border := a.theme.SubtleBorder
			if modified {
				border = t.Accent
			}
			ui.Column(c.Key("jj-config-row-"+strconv.Itoa(index))).FillWidth().
				Padding(t.Space(1)).Gap(t.Space(0.75)).
				Background(t.Surface).Border(1, border).Radius(t.Radius).Children(func() {
				ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
					components.Text(c, row.Name).Font(a.theme.MonoFont.Family).FontSize(12).
						Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
					source := row.Source
					if row.Pending {
						source = a.tr.T("settings.jj.config_source_pending")
					}
					components.Badge(c, source, components.BadgeOptions{Tone: components.BadgeNeutral})
					if row.Overridden {
						components.Badge(c, a.tr.T("settings.jj.config_overridden"), components.BadgeOptions{Tone: components.BadgeWarning})
					}
					if row.OtherValue != "" || row.OtherNote != "" {
						components.Badge(c, a.tr.T("settings.jj.config_conflict"), components.BadgeOptions{Tone: components.BadgeWarning})
					}
					if modified {
						components.Badge(c, a.tr.T("settings.jj.config_modified"), components.BadgeOptions{Tone: components.BadgeAccent})
					}
				})
				if row.Path != "" {
					components.Text(c, row.Path).Font(a.theme.MonoFont.Family).FontSize(11).
						TextColor(t.TextMuted).SingleLine().Ellipsis("…")
				}
				if row.OtherValue != "" {
					components.Text(c, a.tr.Tf("settings.jj.config_other_value", row.OtherScope, row.OtherValue)).
						Font(a.theme.MonoFont.Family).FontSize(11).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
				}
				if row.OtherNote != "" {
					components.Text(c, a.tr.Tf("settings.jj.config_other_note", row.OtherScope, row.OtherNote)).
						FontSize(11).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
				}
				components.Text(c, a.tr.T("settings.jj.config_value")).FontSize(11.5).TextColor(t.TextMuted)
				components.TextBox(c.Key("jj-config-value-"+strconv.Itoa(index)), &row.EditValue, components.TextBoxOptions{Multiline: true}).
					Lines(2, 4).FillWidth()
				components.Text(c, a.tr.T("settings.jj.config_note")).FontSize(11.5).TextColor(t.TextMuted)
				components.TextBox(c.Key("jj-config-note-"+strconv.Itoa(index)), &row.Note, components.TextBoxOptions{}).
					Placeholder(a.tr.T("settings.jj.config_note_placeholder")).FillWidth()
			})
		}
	})

	if pageCount > 1 {
		ui.Row(c).FillWidth().Gap(t.Space(1)).Justify(ui.End).Children(func() {
			if components.Button(c.Key("jj-config-prev"), a.tr.T("settings.jj.config_prev"), components.ButtonOutline).
				Disabled(a.settingsDlg.JJConfigPage == 0).Clicked() {
				a.settingsDlg.JJConfigPage--
			}
			components.Text(c, a.tr.Tf("settings.jj.config_range", start+1, end, len(indices))).
				FontSize(12).TextColor(t.TextMuted)
			if components.Button(c.Key("jj-config-next"), a.tr.T("settings.jj.config_next"), components.ButtonOutline).
				Disabled(a.settingsDlg.JJConfigPage >= pageCount-1).Clicked() {
				a.settingsDlg.JJConfigPage++
			}
		})
	}
}

func (a *App) renderSettingsIntegrationsTab(c *ui.Context) {
	t := c.Theme()

	a.settingsSectionCard(c, "sec-int-gh", a.tr.T("settings.int.github_title"), func() {
		if a.settingsDlg.GHChecking {
			components.Text(c, a.tr.T("settings.int.gh_checking")).FontSize(12).TextColor(t.TextMuted)
		} else if a.settingsDlg.GHLogin != "" {
			components.Badge(c, a.tr.Tf("settings.int.gh_connected", a.settingsDlg.GHLogin), components.BadgeOptions{Tone: components.BadgeSuccess})
		} else {
			components.Text(c, a.tr.T("settings.int.gh_unavailable")).FontSize(12).TextColor(t.TextMuted)
		}
		if a.cfg.EncryptedGitHubPAT != "" && !a.settingsDlg.ClearPAT {
			components.Text(c, a.tr.T("settings.int.pat_saved")).FontSize(12).TextColor(t.Success)
		} else {
			components.Text(c, a.tr.T("settings.int.pat_empty")).FontSize(12).TextColor(t.TextMuted)
		}
		ui.Row(c).FillWidth().Gap(t.Space(1.5)).Children(func() {
			if components.Button(c.Key("settings-open-gh"), a.tr.T("settings.int.open_import"), components.ButtonOutline).Clicked() {
				a.settingsDlg.Open = false
				a.importUI.open = true
			}
			if a.cfg.EncryptedGitHubPAT != "" && !a.settingsDlg.ClearPAT {
				if components.Button(c.Key("settings-clear-pat"), a.tr.T("settings.int.clear_pat"), components.ButtonOutline).TextColor(t.Danger).Clicked() {
					a.settingsDlg.ClearPAT = true
				}
			}
		})
	})

	a.settingsSectionCard(c, "sec-int-safety", a.tr.T("settings.int.safety_title"), func() {
		components.Checkbox(c.Key("settings-review-guard"), &a.settingsDlg.ReviewGuardEnabled, a.tr.T("dialog.settings.review_guard"))
		components.Text(c, a.tr.T("review.git_store_help")).FontSize(12).TextColor(t.TextMuted).FillWidth()
		components.Text(c, a.tr.T("dialog.settings.self_aliases")).FontSize(12).TextColor(t.TextMuted)
		components.TextBox(c.Key("settings-self-aliases"), &a.settingsDlg.SelfAliasesText, components.TextBoxOptions{}).
			Placeholder(a.tr.T("dialog.settings.self_aliases_placeholder")).FillWidth()
		components.Text(c, a.tr.T("settings.int.safety_hint")).FontSize(12).TextColor(t.TextMuted)
	})
}

func (a *App) renderSettingsShortcutsTab(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Key("sec-shortcuts-wrap").FillWidth().Shrink(0).Gap(t.Space(2)).Children(func() {
		components.TextBox(c.Key("settings-shortcut-search"), &a.settingsDlg.ShortcutQuery, components.TextBoxOptions{
			LeadingIcon: lucide.Search(),
		}).Placeholder(a.tr.T("settings.shortcuts.search")).FillWidth()

		type scGroup struct {
			titleKey string
			items    [][2]string
		}
		groups := []scGroup{
			{"settings.shortcuts.grp.nav", [][2]string{
				{"sc.view_log", "Alt + 1"},
				{"sc.view_wc", "Alt + 2"},
				{"sc.view_cmp", "Alt + 3"},
				{"sc.view_ops", "Alt + 4"},
				{"sc.view_files", "Alt + 5"},
				{"sc.palette", "Ctrl + Shift + A / Ctrl + P"},
				{"sc.settings", "Ctrl + ,"},
			}},
			{"settings.shortcuts.grp.log", [][2]string{
				{"sc.log_search", "Ctrl + F"},
				{"sc.compare_sel", "Ctrl + D"},
				{"sc.merge_sel", "Ctrl + M"},
			}},
			{"settings.shortcuts.grp.jj", [][2]string{
				{"sc.focus_wc", "Ctrl + K"},
				{"sc.new_change", "Ctrl + N"},
				{"sc.undo", "Ctrl + Z"},
				{"sc.redo", "Ctrl + Y / Ctrl + Shift + Z"},
			}},
			{"settings.shortcuts.grp.remote", [][2]string{
				{"sc.fetch", "Ctrl + T"},
				{"sc.push", "Ctrl + Shift + K"},
			}},
			{"settings.shortcuts.grp.files", [][2]string{
				{"sc.save_file", "Ctrl + S"},
				{"sc.refresh", "F5"},
			}},
		}

		query := strings.ToLower(strings.TrimSpace(a.settingsDlg.ShortcutQuery))
		matchedAny := false
		for _, grp := range groups {
			var filtered [][2]string
			for _, it := range grp.items {
				label := a.tr.T(it[0])
				if query == "" || strings.Contains(strings.ToLower(label), query) || strings.Contains(strings.ToLower(it[1]), query) {
					filtered = append(filtered, it)
				}
			}
			if len(filtered) == 0 {
				continue
			}
			matchedAny = true
			a.settingsSectionCard(c, "sc-grp-"+grp.titleKey, a.tr.T(grp.titleKey), func() {
				for _, it := range filtered {
					ui.Row(c).FillWidth().Padding(t.Space(0.5), 0).AlignItems(ui.Center).Children(func() {
						components.Text(c, a.tr.T(it[0])).FontSize(12.5).Grow(1).MinWidth(0)
						ui.Row(c).Padding(2, 8).Background(t.Background).Border(1, a.theme.SubtleBorder).Radius(5).Children(func() {
							components.Text(c, it[1]).Font(a.theme.MonoFont.Family).FontSize(11.5).TextColor(t.Accent).SingleLine()
						})
					})
				}
			})
		}
		if !matchedAny {
			components.Text(c, a.tr.T("settings.shortcuts.empty")).TextColor(t.TextMuted)
		}
	})
}

func (a *App) renderSettingsAboutTab(c *ui.Context) {
	t := c.Theme()
	services := c.Services()

	a.settingsSectionCard(c, "sec-about-hero", "", func() {
		ui.Row(c).FillWidth().Gap(t.Space(3)).AlignItems(ui.Center).Children(func() {
			a.renderAppLogo(c, 56)
			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(0.5)).Children(func() {
				components.Text(c, "jjgo").Bold().FontSize(18)
				components.Text(c, a.tr.T("app.tagline")).TextColor(t.TextMuted).FontSize(12.5)
				components.Badge(c, "v"+a.appVersion, components.BadgeOptions{Tone: components.BadgeAccent})
			})
		})
	})

	dataDir := a.dataDir
	jjVer := a.settingsDlg.JJVersion
	if jjVer == "" {
		jjVer = a.cfg.JJBinary
	}

	a.settingsSectionCard(c, "sec-about-diag", a.tr.T("settings.about.diag_title"), func() {
		row := func(label, val string) {
			ui.Row(c).FillWidth().Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
				components.Text(c, label).FontSize(12).TextColor(t.TextMuted).Width(150)
				components.Text(c, val).Font(a.theme.MonoFont.Family).FontSize(12).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
			})
		}
		row(a.tr.T("settings.about.app_version"), a.appVersion)
		row(a.tr.T("settings.about.go_version"), runtime.Version())
		row(a.tr.T("settings.about.jj_version"), jjVer)
		if dataDir != "" {
			row(a.tr.T("settings.about.data_dir"), dataDir)
		}

		ui.Row(c).FillWidth().Gap(t.Space(1.5)).Children(func() {
			if dataDir != "" {
				if components.Button(c.Key("about-open-data"), a.tr.T("settings.about.open_data"), components.ButtonOutline).Clicked() {
					_ = mygo.Shell.OpenPath(dataDir)
				}
			}
			if components.Button(c.Key("about-copy-diag"), a.tr.T("settings.about.copy_diag"), components.ButtonSecondary).Clicked() {
				diag := fmt.Sprintf("jjgo: %s\nGo: %s\nOS/Arch: %s/%s\njj: %s\nDataDir: %s",
					a.appVersion, runtime.Version(), runtime.GOOS, runtime.GOARCH, jjVer, dataDir)
				services.WriteClipboard(diag)
				a.pushToast(components.ToastSuccess, a.tr.T("toast.copied"))
			}
		})
	})

	a.settingsSectionCard(c, "sec-about-credits", a.tr.T("settings.about.credits_title"), func() {
		components.Text(c, a.tr.T("settings.about.credits_body")).FontSize(12.5).TextColor(t.TextMuted)
	})
}
