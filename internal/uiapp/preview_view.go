package uiapp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
	"jjgo/internal/icons"
	"jjgo/internal/jj"
	"jjgo/internal/preview"
	"jjgo/internal/uikit"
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

	BeforeContent     *jj.FileContentResult
	AfterContent      *jj.FileContentResult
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
		p.bumpData()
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
			return
		}
	}
	p.bumpData()
}

type previewFetchResult struct {
	beforeRes jj.FileContentResult
	afterRes  jj.FileContentResult
	beforeErr error
	afterErr  error
	kind      preview.Kind
	beforeImg ui.ImageSource
	afterImg  ui.ImageSource
	bw, bh    int
	aw, ah    int
	beforeTxt string
	afterTxt  string
	langName  string
}

func (a *App) loadPreviewContent(p *ProjectUIState, beforeRev, afterRev, filePath string, force bool) {
	// 1. 校验目标并重置预览状态，记录本次加载代际与字节上限。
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
	p.bumpData()

	maxBytes := a.cfg.MaxPreviewBytes
	if force {
		maxBytes = 0
	}
	client := p.Project.Client
	opID := p.OpID
	ctx := p.bgContext()

	// 2. 后台读取前后文件内容并按类型解码图片、SVG、结构化文本或源码。
	a.goBG(func() {
		res := fetchAndDecodePreview(ctx, client, opID, beforeRev, afterRev, filePath, maxBytes)
		// 3. 回到主线程校验代际与 opID，释放原始字节并装配预览视图状态。
		a.postUI(func() {
			a.applyPreviewFetchResult(p, gen, opID, client, beforeRev, afterRev, filePath, maxBytes, res)
		})
	})
}

func fetchAndDecodePreview(ctx context.Context, client *jj.Client, opID, beforeRev, afterRev, filePath string, maxBytes int64) *previewFetchResult {
	var res previewFetchResult
	res.afterRes, res.afterErr = client.FileShowBytes(ctx, opID, afterRev, filePath, maxBytes)
	if beforeRev != "" {
		res.beforeRes, res.beforeErr = client.FileShowBytes(ctx, opID, beforeRev, filePath, maxBytes)
	} else {
		res.beforeRes = jj.FileContentResult{Path: filePath, Missing: true}
	}

	res.kind = preview.DetectKind(filePath, res.afterRes.Data)
	if len(res.afterRes.Data) == 0 && len(res.beforeRes.Data) > 0 {
		res.kind = preview.DetectKind(filePath, res.beforeRes.Data)
	}

	switch res.kind {
	case preview.KindImage:
		res.afterImg, res.aw, res.ah = decodePreviewBitmap(res.afterRes)
		res.beforeImg, res.bw, res.bh = decodePreviewBitmap(res.beforeRes)
	case preview.KindSVG:
		res.afterImg = decodePreviewSVG(res.afterRes)
		res.beforeImg = decodePreviewSVG(res.beforeRes)
	case preview.KindStructured:
		if !res.afterRes.Missing && !res.afterRes.Truncated {
			res.afterTxt, res.langName = preview.FormatStructured(filePath, res.afterRes.Data)
		}
		if !res.beforeRes.Missing && !res.beforeRes.Truncated {
			res.beforeTxt, res.langName = preview.FormatStructured(filePath, res.beforeRes.Data)
		}
	case preview.KindMarkdown, preview.KindCode:
		if !res.afterRes.Missing && !res.afterRes.Truncated {
			res.afterTxt = strings.ReplaceAll(string(res.afterRes.Data), "\r\n", "\n")
		}
		if !res.beforeRes.Missing && !res.beforeRes.Truncated {
			res.beforeTxt = strings.ReplaceAll(string(res.beforeRes.Data), "\r\n", "\n")
		}
	}
	return &res
}

func decodePreviewBitmap(file jj.FileContentResult) (ui.ImageSource, int, int) {
	if file.Missing || file.Truncated || len(file.Data) == 0 {
		return nil, 0, 0
	}
	bmp, err := ui.DecodeBitmap(file.Data)
	if err != nil {
		return nil, 0, 0
	}
	w, h := bmp.Size()
	return bmp, w, h
}

func decodePreviewSVG(file jj.FileContentResult) ui.ImageSource {
	if file.Missing || file.Truncated || len(file.Data) == 0 {
		return nil
	}
	svgDoc, err := ui.ParseSVG(file.Data)
	if err != nil {
		return nil
	}
	return svgDoc
}

func (a *App) applyPreviewFetchResult(
	p *ProjectUIState,
	gen uint64,
	opID string,
	client *jj.Client,
	beforeRev, afterRev, filePath string,
	maxBytes int64,
	res *previewFetchResult,
) {
	if a.isProjectClosed(p) || gen != p.Preview.Gen || opID != p.OpID {
		return
	}
	p.Preview.Loading = false
	if res.afterErr != nil {
		p.Preview.Err = res.afterErr.Error()
		p.bumpData()
		return
	}
	if res.beforeErr != nil {
		p.Preview.Err = res.beforeErr.Error()
		p.bumpData()
		return
	}

	// 立即清空原始字节切片，避免大文件数据长期驻留 UI 状态。
	res.beforeRes.Data = nil
	res.afterRes.Data = nil
	p.Preview.Kind = res.kind
	p.Preview.BeforeContent = &res.beforeRes
	p.Preview.AfterContent = &res.afterRes
	p.Preview.BeforeImage = res.beforeImg
	p.Preview.AfterImage = res.afterImg
	p.Preview.BeforeBitmapW, p.Preview.BeforeBitmapH = res.bw, res.bh
	p.Preview.AfterBitmapW, p.Preview.AfterBitmapH = res.aw, res.ah
	if res.kind == preview.KindMarkdown {
		p.Preview.BeforeText = res.beforeTxt
		p.Preview.AfterText = res.afterTxt
		p.Preview.BeforeMD = markdown.Options{
			WrapCode:  true,
			LoadImage: newRepoMarkdownImageLoader(client, opID, beforeRev, filePath, maxBytes),
		}
		p.Preview.AfterMD = markdown.Options{
			WrapCode:  true,
			LoadImage: newRepoMarkdownImageLoader(client, opID, afterRev, filePath, maxBytes),
		}
	} else {
		p.Preview.BeforeText = ""
		p.Preview.AfterText = ""
	}

	if res.kind == preview.KindStructured || res.kind == preview.KindCode {
		lang := editor.LanguageFor(filePath)
		if lang == nil && res.langName != "" {
			lang = editor.LanguageNamed(res.langName)
		}
		p.Preview.AfterEditor.ReadOnly = true
		p.Preview.AfterEditor.Buffer = editor.NewBuffer(res.afterTxt)
		if lang != nil {
			p.Preview.AfterEditor.Buffer.SetLanguage(lang)
		}
		p.Preview.BeforeEditor.ReadOnly = true
		p.Preview.BeforeEditor.Buffer = editor.NewBuffer(res.beforeTxt)
		if lang != nil {
			p.Preview.BeforeEditor.Buffer.SetLanguage(lang)
		}
		p.Preview.AfterEditor.Refresh()
		p.Preview.BeforeEditor.Refresh()
	}
	p.bumpData()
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

func (a *App) renderPreviewPane(p *ProjectUIState, beforeRev, afterRev, selectedFile string, isRange bool) {
	a.renderPreviewPaneEx(p, beforeRev, afterRev, selectedFile, isRange, false, false)
}

func (a *App) renderPreviewPaneEx(p *ProjectUIState, beforeRev, afterRev, selectedFile string, isRange, inPopout, readOnly bool) {
	a.ensureDiffPopoutSignals()
	ui.Show(func() bool {
		return a.diffPopout.openSig.Get() && !inPopout
	}, func() {
		ui.Column().Key("diff-pane").Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1),
			s.Radius(panelRadius),
			s.Overflow(s.Clip),
			s.Dynamic(func() s.Attr { return s.BorderColor(a.currentTheme().SubtleBorder) }),
		).Children(func() {
			a.renderDockedOutPlaceholder()
		})
	}, func() {
		mode := PreviewDiff
		canRender := afterRev != "" && canRenderPreview(selectedFile)
		if canRender && p.Preview.matches(beforeRev, afterRev, selectedFile) {
			mode = p.Preview.Mode
		}
		attrs := []s.Attr{s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Surface)}
		if !inPopout {
			attrs = append(attrs,
				s.BorderWidth(1),
				s.Radius(panelRadius),
				s.Overflow(s.Clip),
				s.Dynamic(func() s.Attr { return s.BorderColor(a.currentTheme().SubtleBorder) }),
			)
		}
		ui.Column().Key("diff-pane").Style(attrs...).Children(func() {
			a.renderPreviewHeaderEx(p, beforeRev, afterRev, selectedFile, isRange, mode, canRender, inPopout, readOnly)
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				a.renderPreviewBody(p, beforeRev, afterRev, selectedFile, isRange, mode, readOnly)
			})
		})
	})
}

func (a *App) renderPreviewHeader(p *ProjectUIState, beforeRev, afterRev, selectedFile string, mode PreviewMode, canRender bool) {
	a.renderPreviewHeaderEx(p, beforeRev, afterRev, selectedFile, false, mode, canRender, false, false)
}

func (a *App) renderPreviewHeaderEx(p *ProjectUIState, beforeRev, afterRev, selectedFile string, isRange bool, mode PreviewMode, canRender, inPopout, readOnly bool) {
	c := ui.Current()
	ui.Row().Key("diff-header").Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Wrap(true),
		s.Background(s.Palette.Background),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Of(s.Padding(t.Space(1.5), t.Space(2)), s.Gap(t.Space(1)))
		}),
	).Children(func() {
		// 1. 渲染文件标题、只读徽章与“在工作副本中打开”入口。
		a.renderPreviewHeaderTitle(p, afterRev, selectedFile, readOnly)

		// 2. 支持渲染预览的文件显示 Diff/渲染/并排切换按钮。
		if canRender {
			a.renderPreviewModeToggle(p, beforeRev, afterRev, selectedFile, mode)
		}

		// 3. Diff 模式下渲染增删统计、块导航、归属开关、折叠开关与部分暂存入口。
		if mode == PreviewDiff && p.DiffResult != nil && selectedFile != "" && !p.DiffResult.Truncated && !p.DiffResult.Binary && p.DiffResult.Patch != "" {
			ensureSignal(&p.DataRevSig, 0)
			ui.Dynamic(func() {
				_ = p.DataRevSig.Get()
				a.renderPreviewDiffMetaControls(p, afterRev, selectedFile, isRange, readOnly)
			})
		}

		// 4. Diff 模式下渲染忽略空白与双栏/统一布局切换。
		if mode == PreviewDiff {
			a.renderPreviewDiffViewControls(p, beforeRev, afterRev, selectedFile, isRange)
		}

		// 5. 渲染外部 Diff、外部打开与浮窗弹出按钮。
		a.renderPreviewExternalControls(p, beforeRev, afterRev, selectedFile, isRange, inPopout)
	})
}

func (a *App) renderPreviewHeaderTitle(p *ProjectUIState, afterRev, selectedFile string, readOnly bool) {
	c := ui.Current()
	uikit.Icon(icons.FileText()).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
	title := a.tr.T("diff.select_file")
	if selectedFile != "" {
		title = selectedFile
	}
	uikit.Text(title).Style(s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(84))

	if readOnly && selectedFile != "" {
		uikit.Badge(a.tr.T("diff.readonly_badge"), uikit.BadgeOptions{}).Key("diff-readonly-badge")
		if p.WorkingCopy != nil && afterRev == p.WorkingCopy.CommitID {
			uikit.Button(a.tr.T("diff.open_in_wc"), uikit.ButtonOutline).
				Key("diff-open-in-wc").
				Style(s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Padding(t.Space(0.75), t.Space(1.75))
				})).
				OnClick(func() {
					p.WCSelectedFile = selectedFile
					if p.WCSelectedFileSig != nil {
						p.WCSelectedFileSig.Set(selectedFile)
					}
					p.bumpData()
					a.setActiveView(p, ViewWorkingCopy)
				})
		}
	}
}

func (a *App) previewSegmentGroup(key string, children func()) {
	c := ui.Current()
	ui.Row().Key(key).Style(
		s.Padding(2, 3),
		s.Gap(2),
		s.Align(s.Center),
		s.Background(s.Palette.Background),
		s.BorderWidth(1),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Of(
				s.BorderColor(a.currentTheme().SubtleBorder),
				s.Radius(t.Radius),
			)
		}),
	).Children(children)
}

func previewSegmentButton(key, label string, active bool, onClick func()) {
	c := ui.Current()
	variant := uikit.ButtonGhost
	if active {
		variant = uikit.ButtonToolbar
	}
	btn := uikit.Button("", variant).
		Label(label).
		Style(s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Of(s.Padding(t.Space(0.4), t.Space(1)), s.Radius(t.Radius))
		})).
		Children(func() {
			attrs := []s.Attr{s.SingleLine(true)}
			if active {
				attrs = append(attrs, s.FontWeight(s.Bold))
			} else {
				attrs = append(attrs, s.TextColor(s.Palette.TextMuted))
			}
			uikit.Text(label).Style(attrs...)
		}).
		OnClick(onClick)
	if key != "" {
		btn.Key(key)
	}
}

func previewHeaderIconButton(key string, icon *ui.SVG, label, tip string, onClick func()) {
	btn := uikit.Button("", uikit.ButtonGhost).
		Style(s.Width(24), s.Height(24), s.Padding(0), s.Align(s.Center), s.Justify(s.Center), s.Radius(4)).
		Label(label).
		Tooltip(tip).
		Children(func() {
			uikit.Icon(icon).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
		}).
		OnClick(onClick)
	if key != "" {
		btn.Key(key)
	}
}

func (a *App) renderPreviewModeToggle(p *ProjectUIState, beforeRev, afterRev, selectedFile string, mode PreviewMode) {
	a.previewSegmentGroup("preview-mode-toggle", func() {
		previewSegmentButton("pv-mode-diff", a.tr.T("preview.mode.diff"), mode == PreviewDiff, func() {
			a.setPreviewMode(p, PreviewDiff, beforeRev, afterRev, selectedFile)
		})
		previewSegmentButton("pv-mode-render", a.tr.T("preview.mode.render"), mode == PreviewRender, func() {
			a.setPreviewMode(p, PreviewRender, beforeRev, afterRev, selectedFile)
		})
		previewSegmentButton("pv-mode-side", a.tr.T("preview.mode.side_by_side"), mode == PreviewSideBySide, func() {
			a.setPreviewMode(p, PreviewSideBySide, beforeRev, afterRev, selectedFile)
		})
	})
}

func (a *App) renderPreviewDiffMetaControls(p *ProjectUIState, afterRev, selectedFile string, isRange, readOnly bool) {
	c := ui.Current()
	added, deleted := p.DiffState.Stats()
	if added > 0 || deleted > 0 {
		ui.Row().Style(
			s.Align(s.Center),
			s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(1)) }),
		).Children(func() {
			if added > 0 {
				uikit.Text(fmt.Sprintf("+%d", added)).Style(
					s.Font(func() string { return a.currentTheme().MonoFont.Family }),
					s.TextColor(func() s.Color { return a.currentTheme().Added }),
					s.SingleLine(true),
				)
			}
			if deleted > 0 {
				uikit.Text(fmt.Sprintf("-%d", deleted)).Style(
					s.Font(func() string { return a.currentTheme().MonoFont.Family }),
					s.TextColor(func() s.Color { return a.currentTheme().Deleted }),
					s.SingleLine(true),
				)
			}
		})
	}

	chunkCount := len(p.DiffState.Hunks())
	badgeKey := "diff.hunk_count"
	if p.DiffLayout == editor.DiffSplit && p.SplitDiff.ready() {
		chunkCount = len(p.SplitDiff.model.Chunks)
		badgeKey = "diff.chunk_count"
	}
	if chunkCount > 0 {
		uikit.Badge(a.tr.TfCount(badgeKey, chunkCount)).Key("diff-hunk-badge")
		prevLabel := a.tr.T("diff.prev_hunk")
		previewHeaderIconButton("", icons.ChevronUp(), prevLabel, prevLabel, func() { a.stepDiffHunk(p, -1) })
		nextLabel := a.tr.T("diff.next_hunk")
		previewHeaderIconButton("", icons.ChevronDown(), nextLabel, nextLabel, func() { a.stepDiffHunk(p, 1) })
	}

	// 归属（Blame）切换按钮：放在 Diff 标题栏，支持右键配置字段，不占用编辑区行高。
	if len(p.DiffAnnotations.source.patch.Hunks) > 0 {
		blameVar := uikit.ButtonOutline
		blameTip := a.tr.T("diff.annotate.show")
		if p.DiffAnnotations.shown {
			blameVar = uikit.ButtonToolbar
			blameTip = a.tr.T("diff.annotate.hide")
		}
		blameBtn := uikit.Button("", blameVar).
			Key("diff-blame-toggle").
			Style(s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Padding(t.Space(0.4), t.Space(1))
			})).
			Label(a.tr.T("diff.blame")).
			Tooltip(blameTip).
			Children(func() {
				ui.Row().Style(
					s.Align(s.Center),
					s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(0.75)) }),
				).Children(func() {
					uikit.Icon(icons.Clock3()).Style(s.Width(13), s.Height(13))
					uikit.Text(a.tr.T("diff.blame")).Style(s.FontSize(12))
				})
			}).
			OnClick(func() { a.toggleDiffAnnotations(p) })
		a.attachDiffAnnotationsMenu(blameBtn, p)
	}

	if p.DiffLayout == editor.DiffSplit && p.SplitDiff.hasCollapsibleGaps() {
		allExp := p.SplitDiff.allGapsExpanded()
		foldLabel := a.tr.T("diff.expand_all")
		foldIcon := icons.UnfoldVertical()
		if allExp {
			foldLabel = a.tr.T("diff.collapse_all")
			foldIcon = icons.FoldVertical()
		}
		uikit.Button("", uikit.ButtonGhost).
			Key("diff-fold-toggle").
			Style(s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Padding(t.Space(0.75), t.Space(1.5))
			})).
			Label(foldLabel).
			Tooltip(foldLabel).
			Children(func() {
				ui.Row().Style(
					s.Align(s.Center),
					s.Dynamic(func() s.Attr { return s.Gap(c.Theme().Space(0.75)) }),
				).Children(func() {
					uikit.Icon(foldIcon).Style(s.Width(13), s.Height(13))
					uikit.Text(foldLabel).Style(s.FontSize(12))
				})
			}).
			OnClick(func() {
				p.SplitDiff.setAllGapsExpanded(!allExp)
				p.bumpData()
			})
	}

	if !readOnly && !isRange && partialRevision(p, afterRev, selectedFile) != nil {
		ui.DynamicOn(p.isLoadingValue, func(loading bool) {
			uikit.Button(a.tr.T("partial.open"), uikit.ButtonOutline).
				Key("select-diff-hunks").
				Tooltip(a.tr.T("partial.open_tip")).
				Style(s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Padding(t.Space(0.5), t.Space(1.25))
				})).
				Disabled(loading).
				OnClick(func() { a.openPartialDialog(p, afterRev, selectedFile) })
		})
	}
	if !readOnly {
		if count := a.partialSelectionCount(p.ID); count > 0 {
			ui.DynamicOn(p.isLoadingValue, func(loading bool) {
				uikit.Button(a.tr.Tf("partial.actions_short", count), uikit.ButtonPrimary).
					Key("apply-multifile-hunks").
					Style(s.Dynamic(func() s.Attr {
						t := c.Theme()
						return s.Padding(t.Space(0.75), t.Space(1.5))
					})).
					Disabled(loading).
					OnClick(func() { a.openPartialBatchDialog(p) })
			})
		}
	}
}

func (a *App) renderPreviewDiffViewControls(p *ProjectUIState, beforeRev, afterRev, selectedFile string, isRange bool) {
	c := ui.Current()
	wsVar := uikit.ButtonOutline
	if p.DiffIgnoreWhitespace {
		wsVar = uikit.ButtonToolbar
	}
	uikit.Button(a.tr.T("diff.ignore_whitespace"), wsVar).
		Key("diff-ignore-ws").
		Tooltip(a.tr.T("diff.ignore_whitespace_tip")).
		Style(s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Padding(t.Space(0.4), t.Space(1))
		})).
		OnClick(func() {
			p.DiffIgnoreWhitespace = !p.DiffIgnoreWhitespace
			p.bumpData()
			if selectedFile != "" {
				if isRange {
					a.loadRangeSingleFileDiff(p, beforeRev, afterRev, selectedFile, false)
				} else {
					a.loadSingleFileDiff(p, afterRev, selectedFile, false)
				}
			}
		})

	a.previewSegmentGroup("diff-layout-toggle", func() {
		previewSegmentButton("", a.tr.T("diff.layout.split"), p.DiffLayout == editor.DiffSplit, func() {
			a.setDiffLayout(p, editor.DiffSplit)
		})
		previewSegmentButton("", a.tr.T("diff.layout.unified"), p.DiffLayout != editor.DiffSplit, func() {
			a.setDiffLayout(p, editor.DiffUnified)
		})
	})
}

func (a *App) renderPreviewExternalControls(p *ProjectUIState, beforeRev, afterRev, selectedFile string, isRange, inPopout bool) {
	if selectedFile != "" {
		previewHeaderIconButton(
			"pv-open-ext-diff",
			icons.ArrowLeftRight(),
			a.tr.T("diff.open_external"),
			a.tr.T("diff.open_external_tip"),
			func() { a.openExternalDiffTool(p, beforeRev, afterRev, selectedFile, isRange) },
		)
		extLabel := a.tr.T("preview.open_external")
		previewHeaderIconButton(
			"pv-open-ext",
			icons.ExternalLink(),
			extLabel,
			extLabel,
			func() { a.openPreviewFileExternal(p, selectedFile) },
		)
	}

	a.ensureDiffPopoutSignals()
	ui.Show(func() bool {
		return !a.diffPopout.openSig.Get() && !inPopout
	}, func() {
		popLabel := a.tr.T("diff.popout")
		previewHeaderIconButton("diff-popout", icons.PictureInPicture2(), popLabel, popLabel, func() {
			a.openDiffPopout()
		})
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
			a.pushToast(uikit.ToastError, msg)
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
				if p.Path != root || (id != "" && p.Project != nil && a.projects[id] != p) {
					return
				}
				p.StatusErr = err.Error()
				a.pushToast(uikit.ToastError, err.Error())
			})
		}
	})
}

func (a *App) renderPreviewBody(p *ProjectUIState, beforeRev, afterRev, selectedFile string, isRange bool, mode PreviewMode, readOnly bool) {
	c := ui.Current()
	if selectedFile == "" {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Dynamic(func() s.Attr { return s.Padding(c.Theme().Space(4)) }),
		).Children(func() {
			uikit.Text(a.tr.T("diff.select_file")).Style(s.TextColor(s.Palette.TextMuted))
		})
		return
	}

	if mode == PreviewDiff {
		a.renderDiffBodyEx(p, beforeRev, afterRev, selectedFile, isRange, readOnly)
		return
	}

	if p.Preview.Loading {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Dynamic(func() s.Attr { return s.Padding(c.Theme().Space(4)) }),
		).Children(func() {
			uikit.Text(a.tr.T("preview.loading")).Style(s.TextColor(s.Palette.TextMuted))
		})
		return
	}
	if p.Preview.Err != "" {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Dynamic(func() s.Attr { return s.Padding(c.Theme().Space(4)) }),
		).Children(func() {
			uikit.Text(p.Preview.Err).Style(s.TextColor(s.Palette.Danger))
		})
		return
	}

	if mode == PreviewRender {
		a.renderSingleFormatSide(p, false, selectedFile)
		return
	}

	// 并排预览（Before | After）
	ui.SplitPercent(p.SplitSignals.PreviewSide, func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Background(s.Palette.Background),
				s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Of(s.Padding(t.Space(1), t.Space(2)), s.Gap(t.Space(1.5)))
				}),
			).Children(func() {
				uikit.Text(a.tr.T("preview.before")).Style(s.FontWeight(s.Bold), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				if id := p.displayChangeIDForRev(beforeRev); id != "" {
					uikit.Text(id).Style(
						s.Font(func() string { return a.currentTheme().MonoFont.Family }),
						s.FontSize(11.5),
						s.TextColor(s.Palette.TextMuted),
						s.SingleLine(true),
					)
				}
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				a.renderSingleFormatSide(p, true, selectedFile)
			})
		})
	}, func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Background(s.Palette.Background),
				s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Of(s.Padding(t.Space(1), t.Space(2)), s.Gap(t.Space(1.5)))
				}),
			).Children(func() {
				uikit.Text(a.tr.T("preview.after")).Style(s.FontWeight(s.Bold), s.FontSize(12), s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }))
				if id := p.displayChangeIDForRev(afterRev); id != "" {
					uikit.Text(id).Style(
						s.Font(func() string { return a.currentTheme().MonoFont.Family }),
						s.FontSize(11.5),
						s.TextColor(func() s.Color { return a.currentTheme().SelectedAccent }),
						s.SingleLine(true),
					)
				}
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				a.renderSingleFormatSide(p, false, selectedFile)
			})
		})
	}).Reset(50).Key("pv-side-split").Style(s.Width(s.Fill), s.Height(s.Fill))
}

type previewSideView struct {
	content *jj.FileContentResult
	img     ui.ImageSource
	imgW    int
	imgH    int
	mdText  string
	mdOpts  *markdown.Options
	edState *editor.State
}

func pickPreviewSide(p *ProjectUIState, isBefore bool) previewSideView {
	if isBefore {
		return previewSideView{
			content: p.Preview.BeforeContent,
			img:     p.Preview.BeforeImage,
			imgW:    p.Preview.BeforeBitmapW,
			imgH:    p.Preview.BeforeBitmapH,
			mdText:  p.Preview.BeforeText,
			mdOpts:  &p.Preview.BeforeMD,
			edState: &p.Preview.BeforeEditor,
		}
	}
	return previewSideView{
		content: p.Preview.AfterContent,
		img:     p.Preview.AfterImage,
		imgW:    p.Preview.AfterBitmapW,
		imgH:    p.Preview.AfterBitmapH,
		mdText:  p.Preview.AfterText,
		mdOpts:  &p.Preview.AfterMD,
		edState: &p.Preview.AfterEditor,
	}
}

func (a *App) renderSingleFormatSide(p *ProjectUIState, isBefore bool, selectedFile string) {
	c := ui.Current()
	// 1. 选取当前侧（Before/After）的内容、图像与编辑器状态。
	side := pickPreviewSide(p, isBefore)

	// 2. 处理缺失与截断占位状态。
	if side.content == nil || side.content.Missing {
		msgKey := "preview.missing_after"
		if isBefore {
			msgKey = "preview.missing_before"
		}
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Dynamic(func() s.Attr { return s.Padding(c.Theme().Space(4)) }),
		).Children(func() {
			uikit.Text(a.tr.T(msgKey)).Style(s.TextColor(s.Palette.TextMuted))
		})
		return
	}

	if side.content.Truncated {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Of(s.Gap(t.Space(3)), s.Padding(t.Space(4)))
			}),
		).Children(func() {
			limitMB := fmt.Sprintf("%.1f MB", float64(a.cfg.MaxPreviewBytes)/(1024*1024))
			uikit.Text(a.tr.Tf("diff.truncated_notice", limitMB)).Style(s.TextColor(s.Palette.TextMuted))
			uikit.Button(a.tr.T("diff.force_load"), uikit.ButtonPrimary).
				OnClick(func() { a.loadPreviewContent(p, p.Preview.BeforeRev, p.Preview.AfterRev, selectedFile, true) })
		})
		return
	}

	// 3. 按文件类型渲染 Markdown、位图（首帧上传后经 ui.AfterFrame 释放像素缓冲）、SVG、源码或二进制占位。
	switch p.Preview.Kind {
	case preview.KindMarkdown:
		ui.ScrollView().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Dynamic(func() s.Attr { return s.Padding(c.Theme().Space(3)) }),
		).Children(func() {
			markdown.View(side.mdText, side.mdOpts).Style(s.Width(s.Fill))
		})
	case preview.KindImage:
		a.renderPreviewBitmapSide(p, isBefore, side)
	case preview.KindSVG:
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Of(s.Padding(t.Space(3)), s.Gap(t.Space(2)))
			}),
		).Children(func() {
			uikit.Text(a.tr.Tf("preview.svg_vector", preview.FormatByteSize(side.content.SizeBytes))).
				Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			if side.img != nil {
				img := side.img
				ui.Image(func() ui.ImageSource { return img }).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(120))
			} else {
				uikit.Text(a.tr.T("preview.unsupported")).Style(s.TextColor(s.Palette.TextMuted))
			}
		})
	case preview.KindBinary:
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Of(s.Gap(t.Space(2)), s.Padding(t.Space(4)))
			}),
		).Children(func() {
			uikit.Badge("BINARY", uikit.BadgeOptions{Tone: uikit.BadgeWarning})
			uikit.Text(a.tr.Tf("preview.binary_meta", preview.FormatByteSize(side.content.SizeBytes))).Style(s.TextColor(s.Palette.TextMuted))
		})
	default:
		// 结构化文件与纯代码文件：显示只读高亮源码视图。
		side.edState.ReadOnly = true
		ui.Watch(c.Theme, func(_, _ *ui.Theme) {
			th := a.currentTheme()
			side.edState.Theme = th.Editor
			side.edState.Font = th.MonoFont
			side.edState.Refresh()
		})
		editor.View(side.edState).Style(s.Width(s.Fill), s.Height(s.Fill))
	}
}

func (a *App) renderPreviewBitmapSide(p *ProjectUIState, isBefore bool, side previewSideView) {
	c := ui.Current()
	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Of(s.Padding(t.Space(3)), s.Gap(t.Space(2)))
		}),
	).Children(func() {
		uikit.Text(a.tr.Tf("preview.image_dims", side.imgW, side.imgH, preview.FormatByteSize(side.content.SizeBytes))).
			Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		if side.img == nil {
			uikit.Text(a.tr.T("preview.unsupported")).Style(s.TextColor(s.Palette.TextMuted))
			return
		}
		img := side.img
		if bmp, ok := img.(*ui.Bitmap); ok {
			state := &p.Preview.AfterBitmapState
			if isBefore {
				state = &p.Preview.BeforeBitmapState
			}
			// 首帧渲染上传纹理后于帧末回调释放 CPU 像素缓冲。
			if *state == 0 {
				*state = 1
				gen := p.Preview.Gen
				ui.AfterFrame(func() {
					if p.Preview.Gen == gen {
						bmp.ReleasePixels()
						*state = 2
					}
				})
			}
		}
		ui.Image(func() ui.ImageSource { return img }).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(120))
	})
}

func (a *App) renderDiffBody(p *ProjectUIState, beforeRev, afterRev, selectedFile string, isRange bool) {
	a.renderDiffBodyEx(p, beforeRev, afterRev, selectedFile, isRange, false)
}

func (a *App) renderDiffBodyEx(p *ProjectUIState, beforeRev, afterRev, selectedFile string, isRange, readOnly bool) {
	c := ui.Current()
	if p.DiffLoading {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Dynamic(func() s.Attr { return s.Padding(c.Theme().Space(4)) }),
		).Children(func() {
			uikit.Text(a.tr.T("diff.loading")).Style(s.TextColor(s.Palette.TextMuted))
		})
		return
	}
	if p.DiffErr != "" {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Dynamic(func() s.Attr { return s.Padding(c.Theme().Space(4)) }),
		).Children(func() {
			uikit.Text(p.DiffErr).Style(s.TextColor(s.Palette.Danger))
		})
		return
	}
	if p.DiffResult == nil {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Dynamic(func() s.Attr { return s.Padding(c.Theme().Space(4)) }),
		).Children(func() {
			uikit.Text(a.tr.T("diff.empty_patch")).Style(s.TextColor(s.Palette.TextMuted))
		})
		return
	}
	if p.DiffResult.Binary {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Of(s.Gap(t.Space(2)), s.Padding(t.Space(4)))
			}),
		).Children(func() {
			uikit.Badge("BINARY", uikit.BadgeOptions{Tone: uikit.BadgeWarning})
			uikit.Text(a.tr.T("diff.binary_notice")).Style(s.TextColor(s.Palette.TextMuted))
		})
		return
	}
	if p.DiffResult.Truncated {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Of(s.Gap(t.Space(3)), s.Padding(t.Space(4)))
			}),
		).Children(func() {
			limitMB := fmt.Sprintf("%.1f MB", float64(a.cfg.MaxPreviewBytes)/(1024*1024))
			uikit.Text(a.tr.Tf("diff.truncated_notice", limitMB)).Style(s.TextColor(s.Palette.TextMuted))
			uikit.Button(a.tr.T("diff.force_load"), uikit.ButtonPrimary).
				OnClick(func() {
					if isRange {
						a.loadRangeSingleFileDiff(p, beforeRev, afterRev, selectedFile, true)
					} else {
						a.loadSingleFileDiff(p, afterRev, selectedFile, true)
					}
				})
		})
		return
	}
	if p.DiffResult.Patch == "" {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Dynamic(func() s.Attr { return s.Padding(c.Theme().Space(4)) }),
		).Children(func() {
			uikit.Text(a.tr.T("diff.empty_patch")).Style(s.TextColor(s.Palette.TextMuted))
		})
		return
	}

	p.DiffState.Layout = p.DiffLayout
	partialEnabled := !readOnly && !isRange && partialRevision(p, afterRev, selectedFile) != nil
	p.DiffState.LineSelection = partialEnabled
	ui.Watch(c.Theme, func(_, _ *ui.Theme) {
		th := a.currentTheme()
		p.DiffState.Theme = th.Editor
		p.DiffState.Font = th.MonoFont
		p.DiffState.Refresh()
	})
	a.renderDiffAnnotations(p)
	a.renderAnnotatedDiffEx(p, afterRev, selectedFile, partialEnabled)
}

func (a *App) stepDiffHunk(p *ProjectUIState, delta int) {
	if p.DiffLayout == editor.DiffSplit && p.SplitDiff.ready() {
		p.SplitDiff.stepChunk(delta)
		return
	}
	hunks := p.DiffState.Hunks()
	if len(hunks) == 0 {
		return
	}
	cur, _ := p.DiffState.CurrentHunk()
	next := cur + delta
	if next < 0 {
		next = len(hunks) - 1
	} else if next >= len(hunks) {
		next = 0
	}
	p.DiffState.GoToHunk(next)
	p.DiffState.Focus()
}
