package uiapp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/jj"
	"jjgo/internal/preview"
)

// PreviewMode 在原始 diff、渲染预览与前后并排预览之间选择。
type PreviewMode uint8

const (
	PreviewDiff PreviewMode = iota
	PreviewRender
	PreviewSideBySide
)

// PreviewState 持有在 DiffView 旁渲染富文件预览所需的非元素状态。
type PreviewState struct {
	Mode           PreviewMode
	FilePath       string
	Kind           preview.Kind
	BeforeRev      string
	AfterRev       string
	Loading        bool
	Err            string
	Gen            uint64
	SideSplitRatio float32

	BeforeContent *jj.FileContentResult
	AfterContent  *jj.FileContentResult
	BeforeImage       ui.ImageSource
	AfterImage        ui.ImageSource
	BeforeBitmapW     int
	BeforeBitmapH     int
	AfterBitmapW      int
	AfterBitmapH      int
	BeforeBitmapState uint8
	AfterBitmapState  uint8

	BeforeText   string
	AfterText    string
	BeforeEditor editor.State
	AfterEditor  editor.State
	BeforeMD     markdown.Options
	AfterMD      markdown.Options
}

func (ps *PreviewState) resetContent() {
	ps.Gen++
	ps.FilePath, ps.BeforeRev, ps.AfterRev = "", "", ""
	ps.Loading = false
	ps.Err = ""
	ps.BeforeContent = nil
	ps.AfterContent = nil
	ps.BeforeImage = nil
	ps.AfterImage = nil
	ps.BeforeBitmapW = 0
	ps.BeforeBitmapH = 0
	ps.AfterBitmapW = 0
	ps.AfterBitmapH = 0
	ps.BeforeBitmapState = 0
	ps.AfterBitmapState = 0
	ps.BeforeText = ""
	ps.AfterText = ""
	ps.BeforeEditor = editor.State{}
	ps.AfterEditor = editor.State{}
	ps.BeforeMD = markdown.Options{}
	ps.AfterMD = markdown.Options{}
}

func canRenderPreview(filePath string) bool {
	return filePath != "" && preview.SupportsRenderPreview(preview.DetectKind(filePath, nil))
}

func (ps *PreviewState) matches(beforeRev, afterRev, filePath string) bool {
	return ps.FilePath == filePath && ps.BeforeRev == beforeRev && ps.AfterRev == afterRev
}

func (a *App) updatePreviewTarget(p *ProjectUIState, beforeRev, afterRev, filePath string, force bool) {
	if !canRenderPreview(filePath) {
		p.Preview.Mode = PreviewDiff
	}
	if p.Preview.Mode == PreviewDiff {
		p.Preview.resetContent()
		return
	}
	a.loadPreviewContent(p, beforeRev, afterRev, filePath, force)
}

func (a *App) setPreviewMode(p *ProjectUIState, mode PreviewMode, beforeRev, afterRev, filePath string) {
	if p == nil {
		return
	}
	if mode != PreviewDiff && (!canRenderPreview(filePath) || afterRev == "") {
		mode = PreviewDiff
	}
	p.Preview.Mode = mode
	if mode != PreviewDiff {
		needsLoad := !p.Preview.matches(beforeRev, afterRev, filePath) ||
			(p.Preview.AfterContent == nil && !p.Preview.Loading && p.Preview.Err == "")
		if needsLoad {
			a.loadPreviewContent(p, beforeRev, afterRev, filePath, false)
		}
	}
}

func (a *App) loadPreviewContent(p *ProjectUIState, beforeRev, afterRev, filePath string, force bool) {
	if p == nil || p.Project == nil || p.OpID == "" || afterRev == "" || !canRenderPreview(filePath) {
		return
	}
	p.Preview.resetContent()
	gen := p.Preview.Gen
	p.Preview.FilePath = filePath
	p.Preview.BeforeRev = beforeRev
	p.Preview.AfterRev = afterRev
	p.Preview.Kind = preview.DetectKind(filePath, nil)
	p.Preview.Loading = true
	p.Preview.Err = ""

	maxBytes := a.cfg.MaxPreviewBytes
	if force {
		maxBytes = 0
	}
	client := p.Project.Client
	opID := p.OpID
	ctx := p.bgContext()

	a.goBG(func() {
		afterRes, afterErr := client.FileShowBytes(ctx, opID, afterRev, filePath, maxBytes)
		var beforeRes jj.FileContentResult
		var beforeErr error
		if beforeRev != "" {
			beforeRes, beforeErr = client.FileShowBytes(ctx, opID, beforeRev, filePath, maxBytes)
		} else {
			beforeRes = jj.FileContentResult{Path: filePath, Missing: true}
		}

		kind := preview.DetectKind(filePath, afterRes.Data)
		if len(afterRes.Data) == 0 && len(beforeRes.Data) > 0 {
			kind = preview.DetectKind(filePath, beforeRes.Data)
		}

		var (
			beforeImg, afterImg ui.ImageSource
			bw, bh, aw, ah      int
			beforeTxt, afterTxt string
			langName            string
		)

		switch kind {
		case preview.KindImage:
			if !afterRes.Missing && !afterRes.Truncated && len(afterRes.Data) > 0 {
				if bmp, err := ui.DecodeBitmap(afterRes.Data); err == nil {
					afterImg = bmp
					aw, ah = bmp.Size()
				}
			}
			if !beforeRes.Missing && !beforeRes.Truncated && len(beforeRes.Data) > 0 {
				if bmp, err := ui.DecodeBitmap(beforeRes.Data); err == nil {
					beforeImg = bmp
					bw, bh = bmp.Size()
				}
			}
		case preview.KindSVG:
			if !afterRes.Missing && !afterRes.Truncated && len(afterRes.Data) > 0 {
				if svgDoc, err := ui.ParseSVG(afterRes.Data); err == nil {
					afterImg = svgDoc
				}
			}
			if !beforeRes.Missing && !beforeRes.Truncated && len(beforeRes.Data) > 0 {
				if svgDoc, err := ui.ParseSVG(beforeRes.Data); err == nil {
					beforeImg = svgDoc
				}
			}
		case preview.KindStructured:
			if !afterRes.Missing && !afterRes.Truncated {
				afterTxt, langName = preview.FormatStructured(filePath, afterRes.Data)
			}
			if !beforeRes.Missing && !beforeRes.Truncated {
				beforeTxt, langName = preview.FormatStructured(filePath, beforeRes.Data)
			}
		case preview.KindMarkdown:
			if !afterRes.Missing && !afterRes.Truncated {
				afterTxt = strings.ReplaceAll(string(afterRes.Data), "\r\n", "\n")
			}
			if !beforeRes.Missing && !beforeRes.Truncated {
				beforeTxt = strings.ReplaceAll(string(beforeRes.Data), "\r\n", "\n")
			}
		case preview.KindCode:
			if !afterRes.Missing && !afterRes.Truncated {
				afterTxt = strings.ReplaceAll(string(afterRes.Data), "\r\n", "\n")
			}
			if !beforeRes.Missing && !beforeRes.Truncated {
				beforeTxt = strings.ReplaceAll(string(beforeRes.Data), "\r\n", "\n")
			}
		}

		a.postUI(func() {
			if a.isProjectClosed(p) || gen != p.Preview.Gen || opID != p.OpID {
				return
			}
			p.Preview.Loading = false
			if afterErr != nil {
				p.Preview.Err = afterErr.Error()
				return
			}
			if beforeErr != nil {
				p.Preview.Err = beforeErr.Error()
				return
			}

			beforeRes.Data = nil
			afterRes.Data = nil
			p.Preview.Kind = kind
			p.Preview.BeforeContent = &beforeRes
			p.Preview.AfterContent = &afterRes
			p.Preview.BeforeImage = beforeImg
			p.Preview.AfterImage = afterImg
			p.Preview.BeforeBitmapW, p.Preview.BeforeBitmapH = bw, bh
			p.Preview.AfterBitmapW, p.Preview.AfterBitmapH = aw, ah
			if kind == preview.KindMarkdown {
				p.Preview.BeforeText = beforeTxt
				p.Preview.AfterText = afterTxt
			} else {
				p.Preview.BeforeText = ""
				p.Preview.AfterText = ""
			}

			if kind == preview.KindStructured || kind == preview.KindCode {
				lang := editor.LanguageFor(filePath)
				if lang == nil && langName != "" {
					lang = editor.LanguageNamed(langName)
				}
				p.Preview.AfterEditor.ReadOnly = true
				p.Preview.AfterEditor.Buffer = editor.NewBuffer(afterTxt)
				if lang != nil {
					p.Preview.AfterEditor.Buffer.SetLanguage(lang)
				}
				p.Preview.BeforeEditor.ReadOnly = true
				p.Preview.BeforeEditor.Buffer = editor.NewBuffer(beforeTxt)
				if lang != nil {
					p.Preview.BeforeEditor.Buffer.SetLanguage(lang)
				}
			}

			if kind == preview.KindMarkdown {
				p.Preview.BeforeMD = markdown.Options{
					WrapCode:  true,
					LoadImage: newRepoMarkdownImageLoader(client, opID, beforeRev, filePath, maxBytes),
				}
				p.Preview.AfterMD = markdown.Options{
					WrapCode:  true,
					LoadImage: newRepoMarkdownImageLoader(client, opID, afterRev, filePath, maxBytes),
				}
			}
		})
	})
}

func newRepoMarkdownImageLoader(client *jj.Client, opID, rev, mdFilePath string, maxBytes int64) func(string) (ui.ImageSource, error) {
	if client == nil || opID == "" || rev == "" {
		return nil
	}
	return func(rawURL string) (ui.ImageSource, error) {
		assetPath, ok := preview.ResolveMarkdownAssetPath(mdFilePath, rawURL)
		if !ok {
			return nil, fmt.Errorf("unsupported markdown asset url %q", rawURL)
		}
		res, err := client.FileShowBytes(context.Background(), opID, rev, assetPath, maxBytes)
		if err != nil {
			return nil, err
		}
		if res.Missing || res.Truncated || len(res.Data) == 0 {
			return nil, fmt.Errorf("asset %q unavailable", assetPath)
		}
		if strings.HasSuffix(strings.ToLower(assetPath), ".svg") {
			return ui.ParseSVG(res.Data)
		}
		return ui.DecodeBitmap(res.Data)
	}
}

func (a *App) renderPreviewPane(c *ui.Context, p *ProjectUIState, beforeRev, afterRev, selectedFile string, isRange bool) {
	a.renderPreviewPaneEx(c, p, beforeRev, afterRev, selectedFile, isRange, false, false)
}

func (a *App) renderPreviewPaneEx(c *ui.Context, p *ProjectUIState, beforeRev, afterRev, selectedFile string, isRange, inPopout, readOnly bool) {
	t := c.Theme()
	if a.diffPopout.open && !inPopout {
		ui.Column(c).Key("diff-pane").Fill().Background(t.Surface).Border(1, a.theme.SubtleBorder).Radius(panelRadius).Clip().Children(func() {
			a.renderDockedOutPlaceholder(c)
		})
		return
	}
	mode := PreviewDiff
	canRender := afterRev != "" && canRenderPreview(selectedFile)
	if canRender && p.Preview.matches(beforeRev, afterRev, selectedFile) {
		mode = p.Preview.Mode
	}
	pane := ui.Column(c).Key("diff-pane").Fill().Background(t.Surface)
	if !inPopout {
		pane = pane.Border(1, a.theme.SubtleBorder).Radius(panelRadius).Clip()
	}
	pane.Children(func() {
		a.renderPreviewHeaderEx(c, p, beforeRev, afterRev, selectedFile, isRange, mode, canRender, inPopout, readOnly)
		ui.Box(c).FillWidth().Height(1).Background(t.Border)
		ui.Column(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
			a.renderPreviewBody(c, p, beforeRev, afterRev, selectedFile, isRange, mode, readOnly)
		})
	})
}

func (a *App) renderPreviewHeader(c *ui.Context, p *ProjectUIState, beforeRev, afterRev, selectedFile string, mode PreviewMode, canRender bool) {
	a.renderPreviewHeaderEx(c, p, beforeRev, afterRev, selectedFile, false, mode, canRender, false, false)
}

func (a *App) renderPreviewHeaderEx(c *ui.Context, p *ProjectUIState, beforeRev, afterRev, selectedFile string, isRange bool, mode PreviewMode, canRender, inPopout, readOnly bool) {
	t := c.Theme()
	ui.Row(c).Key("diff-header").FillWidth().Padding(t.Space(1.5), t.Space(2.5)).Gap(t.Space(1.5)).AlignItems(ui.Center).Wrap().Background(t.Background).Children(func() {
		components.Icon(c, lucide.FileText()).Size(14, 14).TextColor(t.TextMuted)
		title := a.tr.T("diff.select_file")
		if selectedFile != "" {
			title = selectedFile
		}
		components.Text(c, title).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)

		if readOnly && selectedFile != "" {
			components.Badge(c.Key("diff-readonly-badge"), a.tr.T("diff.readonly_badge"), components.BadgeOptions{})
			if p.WorkingCopy != nil && afterRev == p.WorkingCopy.CommitID {
				if components.Button(c.Key("diff-open-in-wc"), a.tr.T("diff.open_in_wc"), components.ButtonOutline).
					Padding(t.Space(0.75), t.Space(1.75)).Clicked() {
					p.WCSelectedFile = selectedFile
					a.selectOutlinePath(&p.WCFileTree, &p.WCFileSelectedRow, selectedFile)
					a.setActiveView(p, ViewWorkingCopy)
				}
			}
		}

		if canRender {
			ui.Row(c).Key("preview-mode-toggle").Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
				modeBtn := func(key string, m PreviewMode, label string) {
					variant := components.ButtonOutline
					if mode == m {
						variant = components.ButtonSecondary
					}
					if components.Button(c.Key(key), label, variant).Padding(t.Space(0.75), t.Space(1.75)).Clicked() {
						a.setPreviewMode(p, m, beforeRev, afterRev, selectedFile)
					}
				}
				modeBtn("pv-mode-diff", PreviewDiff, a.tr.T("preview.mode.diff"))
				modeBtn("pv-mode-render", PreviewRender, a.tr.T("preview.mode.render"))
				modeBtn("pv-mode-side", PreviewSideBySide, a.tr.T("preview.mode.side_by_side"))
			})
		}

		if mode == PreviewDiff && p.DiffResult != nil && selectedFile != "" && !p.DiffResult.Truncated && !p.DiffResult.Binary && p.DiffResult.Patch != "" {
			added, deleted := p.DiffState.Stats()
			if added > 0 || deleted > 0 {
				ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
					if added > 0 {
						components.Text(c, fmt.Sprintf("+%d", added)).Font(a.theme.MonoFont.Family).TextColor(a.theme.Added).SingleLine()
					}
					if deleted > 0 {
						components.Text(c, fmt.Sprintf("-%d", deleted)).Font(a.theme.MonoFont.Family).TextColor(a.theme.Deleted).SingleLine()
					}
				})
			}

			hunks := p.DiffState.Hunks()
			chunkCount := len(hunks)
			badgeKey := "diff.hunk_count"
			if p.DiffLayout == editor.DiffSplit && p.SplitDiff.ready() {
				chunkCount = len(p.SplitDiff.model.chunks)
				badgeKey = "diff.chunk_count"
			}
			if chunkCount > 0 {
				components.Badge(c.Key("diff-hunk-badge"), a.tr.Tf(badgeKey, chunkCount))
				if components.Button(c, a.tr.T("diff.prev_hunk"), components.ButtonGhost).Padding(t.Space(0.75), t.Space(1.5)).Clicked() {
					a.stepDiffHunk(p, -1)
				}
				if components.Button(c, a.tr.T("diff.next_hunk"), components.ButtonGhost).Padding(t.Space(0.75), t.Space(1.5)).Clicked() {
					a.stepDiffHunk(p, 1)
				}
			}

			// 归属（Blame）切换按钮：放在 Diff 标题栏，支持右键配置字段，不占用编辑区行高。
			if len(p.DiffAnnotations.source.patch.Hunks) > 0 {
				blameVar := components.ButtonOutline
				blameTip := a.tr.T("diff.annotate.show")
				if p.DiffAnnotations.shown {
					blameVar = components.ButtonSecondary
					blameTip = a.tr.T("diff.annotate.hide")
				}
				blameBtn := components.Button(c.Key("diff-blame-toggle"), "", blameVar).
					Padding(t.Space(0.75), t.Space(1.5)).
					Label(a.tr.T("diff.blame")).
					Tooltip(blameTip).
					Children(func() {
						ui.Row(c).Gap(t.Space(0.75)).AlignItems(ui.Center).Children(func() {
							components.Icon(c, lucide.Clock3()).Size(13, 13)
							components.Text(c, a.tr.T("diff.blame")).FontSize(12)
						})
					})
				a.attachDiffAnnotationsMenu(blameBtn, p)
				if blameBtn.Clicked() {
					a.toggleDiffAnnotations(p)
				}
			}

			if p.DiffLayout == editor.DiffSplit && p.SplitDiff.hasCollapsibleGaps() {
				allExp := p.SplitDiff.allGapsExpanded()
				foldLabel := a.tr.T("diff.expand_all")
				foldIcon := lucide.UnfoldVertical()
				if allExp {
					foldLabel = a.tr.T("diff.collapse_all")
					foldIcon = lucide.FoldVertical()
				}
				if components.Button(c.Key("diff-fold-toggle"), "", components.ButtonGhost).
					Padding(t.Space(0.75), t.Space(1.5)).
					Label(foldLabel).
					Tooltip(foldLabel).
					Children(func() {
						ui.Row(c).Gap(t.Space(0.75)).AlignItems(ui.Center).Children(func() {
							components.Icon(c, foldIcon).Size(13, 13)
							components.Text(c, foldLabel).FontSize(12)
						})
					}).Clicked() {
					p.SplitDiff.setAllGapsExpanded(!allExp)
				}
			}

			partialEnabled := !readOnly && !isRange && partialRevision(p, afterRev, selectedFile) != nil
			if partialEnabled {
				components.Button(c.Key("select-diff-hunks"), a.tr.T("partial.open"), components.ButtonOutline).
					Padding(t.Space(0.75), t.Space(1.5)).
					Disabled(p.Loading).
					OnClick(func() { a.openPartialDialog(p, afterRev, selectedFile) })
			}
			if !readOnly {
				if count := a.partialSelectionCount(p.ID); count > 0 {
					components.Button(c.Key("apply-multifile-hunks"), a.tr.Tf("partial.actions_short", count), components.ButtonPrimary).
						Padding(t.Space(0.75), t.Space(1.5)).
						Disabled(p.Loading).
						OnClick(func() { a.openPartialBatchDialog(p) })
				}
			}
		}

		if mode == PreviewDiff {
			wsVar := components.ButtonOutline
			if p.DiffIgnoreWhitespace {
				wsVar = components.ButtonSecondary
			}
			if components.Button(c.Key("diff-ignore-ws"), a.tr.T("diff.ignore_whitespace"), wsVar).
				Tooltip(a.tr.T("diff.ignore_whitespace_tip")).
				Padding(t.Space(0.75), t.Space(1.5)).Clicked() {
				p.DiffIgnoreWhitespace = !p.DiffIgnoreWhitespace
				if selectedFile != "" {
					if isRange {
						a.loadRangeSingleFileDiff(p, beforeRev, afterRev, selectedFile, false)
					} else {
						a.loadSingleFileDiff(p, afterRev, selectedFile, false)
					}
				}
			}
			ui.Row(c).Key("diff-layout-toggle").Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
				splitVar := components.ButtonOutline
				unifiedVar := components.ButtonOutline
				if p.DiffLayout == editor.DiffSplit {
					splitVar = components.ButtonSecondary
				} else {
					unifiedVar = components.ButtonSecondary
				}
				if components.Button(c, a.tr.T("diff.layout.split"), splitVar).Padding(t.Space(0.75), t.Space(1.5)).Clicked() {
					a.setDiffLayout(p, editor.DiffSplit)
				}
				if components.Button(c, a.tr.T("diff.layout.unified"), unifiedVar).Padding(t.Space(0.75), t.Space(1.5)).Clicked() {
					a.setDiffLayout(p, editor.DiffUnified)
				}
			})
		}

		if selectedFile != "" {
			if components.Button(c.Key("pv-open-ext-diff"), a.tr.T("diff.open_external"), components.ButtonGhost).
				Tooltip(a.tr.T("diff.open_external_tip")).
				Padding(t.Space(0.75), t.Space(1.5)).Clicked() {
				a.openExternalDiffTool(p, beforeRev, afterRev, selectedFile, isRange)
			}
			if components.Button(c.Key("pv-open-ext"), a.tr.T("preview.open_external"), components.ButtonGhost).
				Padding(t.Space(0.75), t.Space(1.5)).Clicked() {
				a.openPreviewFileExternal(p, selectedFile)
			}
		}

		if !a.diffPopout.open && !inPopout {
			popLabel := a.tr.T("diff.popout")
			if components.Button(c.Key("diff-popout"), "", components.ButtonGhost).
				Padding(t.Space(0.75), t.Space(1.5)).
				Label(popLabel).
				Tooltip(popLabel).
				Children(func() {
					ui.Row(c).Gap(t.Space(0.75)).AlignItems(ui.Center).Children(func() {
						components.Icon(c, lucide.PictureInPicture2()).Size(13, 13)
						components.Text(c, popLabel).FontSize(12)
					})
				}).Clicked() {
				a.openDiffPopout()
			}
		}
	})
}

func (a *App) openExternalDiffTool(p *ProjectUIState, beforeRev, afterRev, rel string, isRange bool) {
	if p == nil || p.Project == nil || p.OpID == "" || rel == "" {
		return
	}
	client := p.Project.Client
	opID := p.OpID
	ignoreWS := p.DiffIgnoreWhitespace
	var fromRev, toRev, commitID string
	if isRange {
		fromRev, toRev = beforeRev, afterRev
	} else {
		commitID = afterRev
	}
	ctx := p.bgContext()
	a.goBG(func() {
		err := client.OpenExternalDiff(ctx, opID, fromRev, toRev, commitID, rel, ignoreWS)
		if err == nil {
			return
		}
		a.postUI(func() {
			if a.isProjectClosed(p) {
				return
			}
			msg := err.Error()
			if errors.Is(err, jj.ErrNoDiffEditorConfigured) {
				msg = a.tr.T("diff.external_unconfigured")
			}
			p.StatusErr = msg
			a.pushToast(components.ToastError, msg)
		})
	})
}

func (a *App) openPreviewFileExternal(p *ProjectUIState, rel string) {
	if p == nil || p.Path == "" || rel == "" {
		return
	}
	root, id := p.Path, p.ID
	a.goBG(func() {
		absolute, directory, err := workspaceActionPath(root, rel)
		if err == nil && directory {
			err = errors.New("cannot edit a directory")
		}
		if err == nil {
			err = a.execLaunchPath(absolute, false, true)
		}
		if err != nil {
			a.postUI(func() {
				if p.Path != root || (p.Project != nil && a.projects[id] != p) {
					return
				}
				p.StatusErr = err.Error()
				a.pushToast(components.ToastError, err.Error())
			})
		}
	})
}

func (a *App) renderPreviewBody(c *ui.Context, p *ProjectUIState, beforeRev, afterRev, selectedFile string, isRange bool, mode PreviewMode, readOnly bool) {
	t := c.Theme()
	if selectedFile == "" {
		ui.Column(c).Fill().Center().Padding(t.Space(4)).Children(func() {
			components.Text(c, a.tr.T("diff.select_file")).TextColor(t.TextMuted)
		})
		return
	}

	if mode == PreviewDiff {
		a.renderDiffBodyEx(c, p, beforeRev, afterRev, selectedFile, isRange, readOnly)
		return
	}

	if p.Preview.Loading {
		ui.Column(c).Fill().Center().Padding(t.Space(4)).Children(func() {
			components.Text(c, a.tr.T("preview.loading")).TextColor(t.TextMuted)
		})
		return
	}
	if p.Preview.Err != "" {
		ui.Column(c).Fill().Center().Padding(t.Space(4)).Children(func() {
			components.Text(c, p.Preview.Err).TextColor(t.Danger)
		})
		return
	}

	if mode == PreviewRender {
		a.renderSingleFormatSide(c, p, false, selectedFile)
		return
	}

	// 并排预览（Before | After）
	ui.SplitPercent(c.Key("pv-side-split"), &p.Preview.SideSplitRatio, func() {
		ui.Column(c).Fill().Children(func() {
			ui.Row(c).FillWidth().Padding(t.Space(1), t.Space(2)).Gap(t.Space(1.5)).AlignItems(ui.Center).Background(t.Background).Children(func() {
				components.Text(c, a.tr.T("preview.before")).Bold().FontSize(12).TextColor(t.TextMuted)
				if id := p.displayChangeIDForRev(beforeRev); id != "" {
					components.Text(c, id).Font(a.theme.MonoFont.Family).FontSize(11.5).TextColor(t.TextMuted).SingleLine()
				}
			})
			ui.Box(c).FillWidth().Height(1).Background(t.Border)
			ui.Column(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
				a.renderSingleFormatSide(c, p, true, selectedFile)
			})
		})
	}, func() {
		ui.Column(c).Fill().Children(func() {
			ui.Row(c).FillWidth().Padding(t.Space(1), t.Space(2)).Gap(t.Space(1.5)).AlignItems(ui.Center).Background(t.Background).Children(func() {
				components.Text(c, a.tr.T("preview.after")).Bold().FontSize(12).TextColor(a.theme.SelectedAccent)
				if id := p.displayChangeIDForRev(afterRev); id != "" {
					components.Text(c, id).Font(a.theme.MonoFont.Family).FontSize(11.5).TextColor(a.theme.SelectedAccent).SingleLine()
				}
			})
			ui.Box(c).FillWidth().Height(1).Background(t.Border)
			ui.Column(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
				a.renderSingleFormatSide(c, p, false, selectedFile)
			})
		})
	}).SplitReset(50).Fill()
}

func (a *App) renderSingleFormatSide(c *ui.Context, p *ProjectUIState, isBefore bool, selectedFile string) {
	t := c.Theme()
	var content *jj.FileContentResult
	var img ui.ImageSource
	var imgW, imgH int
	var mdText string
	var mdOpts *markdown.Options
	var edState *editor.State

	if isBefore {
		content = p.Preview.BeforeContent
		img = p.Preview.BeforeImage
		imgW, imgH = p.Preview.BeforeBitmapW, p.Preview.BeforeBitmapH
		mdText = p.Preview.BeforeText
		mdOpts = &p.Preview.BeforeMD
		edState = &p.Preview.BeforeEditor
	} else {
		content = p.Preview.AfterContent
		img = p.Preview.AfterImage
		imgW, imgH = p.Preview.AfterBitmapW, p.Preview.AfterBitmapH
		mdText = p.Preview.AfterText
		mdOpts = &p.Preview.AfterMD
		edState = &p.Preview.AfterEditor
	}

	if content == nil || content.Missing {
		msgKey := "preview.missing_after"
		if isBefore {
			msgKey = "preview.missing_before"
		}
		ui.Column(c).Fill().Center().Padding(t.Space(4)).Children(func() {
			components.Text(c, a.tr.T(msgKey)).TextColor(t.TextMuted)
		})
		return
	}

	if content.Truncated {
		ui.Column(c).Fill().Center().Gap(t.Space(3)).Padding(t.Space(4)).Children(func() {
			limitMB := fmt.Sprintf("%.1f MB", float64(a.cfg.MaxPreviewBytes)/(1024*1024))
			components.Text(c, a.tr.Tf("diff.truncated_notice", limitMB)).TextColor(t.TextMuted)
			if components.Button(c, a.tr.T("diff.force_load"), components.ButtonPrimary).Clicked() {
				a.loadPreviewContent(p, p.Preview.BeforeRev, p.Preview.AfterRev, selectedFile, true)
			}
		})
		return
	}

	switch p.Preview.Kind {
	case preview.KindMarkdown:
		ui.Scroll(c).Fill().Padding(t.Space(3)).Children(func() {
			markdown.View(c, mdText, mdOpts).FillWidth()
		})
	case preview.KindImage:
		ui.Column(c).Fill().Padding(t.Space(3)).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			components.Text(c, a.tr.Tf("preview.image_dims", imgW, imgH, preview.FormatByteSize(content.SizeBytes))).
				FontSize(12).TextColor(t.TextMuted)
			if img != nil {
				if bmp, ok := img.(*ui.Bitmap); ok {
					state := &p.Preview.AfterBitmapState
					if isBefore {
						state = &p.Preview.BeforeBitmapState
					}
					switch *state {
					case 0:
						*state = 1
					case 1:
						bmp.ReleasePixels()
						*state = 2
					}
				}
				ui.Image(c, img).Fit(ui.Contain).Fill().MinHeight(120)
			} else {
				components.Text(c, a.tr.T("preview.unsupported")).TextColor(t.TextMuted)
			}
		})
	case preview.KindSVG:
		ui.Column(c).Fill().Padding(t.Space(3)).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			components.Text(c, a.tr.Tf("preview.svg_vector", preview.FormatByteSize(content.SizeBytes))).
				FontSize(12).TextColor(t.TextMuted)
			if img != nil {
				ui.Image(c, img).Fit(ui.Contain).Fill().MinHeight(120)
			} else {
				components.Text(c, a.tr.T("preview.unsupported")).TextColor(t.TextMuted)
			}
		})
	case preview.KindStructured:
		edState.Theme = a.theme.Editor
		edState.Font = a.theme.MonoFont
		edState.ReadOnly = true
		editor.View(c, edState).Fill()
	case preview.KindBinary:
		ui.Column(c).Fill().Center().Gap(t.Space(2)).Padding(t.Space(4)).Children(func() {
			components.Badge(c, "BINARY", components.BadgeOptions{Tone: components.BadgeWarning})
			components.Text(c, a.tr.Tf("preview.binary_meta", preview.FormatByteSize(content.SizeBytes))).TextColor(t.TextMuted)
		})
	default:
		// 纯代码文件：若用户选择了渲染/并排模式，则显示只读高亮源码视图
		edState.Theme = a.theme.Editor
		edState.Font = a.theme.MonoFont
		edState.ReadOnly = true
		editor.View(c, edState).Fill()
	}
}
