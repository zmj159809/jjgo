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
		return
	}
	if res.beforeErr != nil {
		p.Preview.Err = res.beforeErr.Error()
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
	}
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
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.diffPopout.open && !inPopout {
		// TODO(mygo 1.0): .Border(a.theme.SubtleBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("diff-pane").Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(a.theme.SubtleBorder), s.Radius(panelRadius), s.Overflow(s.Clip)).Children(func() {
			a.renderDockedOutPlaceholder()
		})
		return
	}
	mode := PreviewDiff
	canRender := afterRev != "" && canRenderPreview(selectedFile)
	if canRender && p.Preview.matches(beforeRev, afterRev, selectedFile) {
		mode = p.Preview.Mode
	}
	pane := ui.Column().Key("diff-pane").Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Surface))
	if !inPopout {
		// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		pane = pane.Border(1, a.theme.SubtleBorder).Radius(panelRadius).Clip()
	}
	pane.Children(func() {
		a.renderPreviewHeaderEx(p, beforeRev, afterRev, selectedFile, isRange, mode, canRender, inPopout, readOnly)
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			a.renderPreviewBody(p, beforeRev, afterRev, selectedFile, isRange, mode, readOnly)
		})
	})
}

func (a *App) renderPreviewHeader(p *ProjectUIState, beforeRev, afterRev, selectedFile string, mode PreviewMode, canRender bool) {
	a.renderPreviewHeaderEx(p, beforeRev, afterRev, selectedFile, false, mode, canRender, false, false)
}

func (a *App) renderPreviewHeaderEx(p *ProjectUIState, beforeRev, afterRev, selectedFile string, isRange bool, mode PreviewMode, canRender, inPopout, readOnly bool) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("diff-header").Style(s.Width(s.Fill), s.Padding(t.Space(1.5), t.Space(2.5)), s.Gap(t.Space(1.5)), s.Align(s.Center), s.Wrap(true), s.Background(s.Palette.Background)).Children(func() {
		// 1. 渲染文件标题、只读徽章与“在工作副本中打开”入口。
		a.renderPreviewHeaderTitle(p, afterRev, selectedFile, readOnly)

		// 2. 支持渲染预览的文件显示 Diff/渲染/并排切换按钮。
		if canRender {
			a.renderPreviewModeToggle(p, beforeRev, afterRev, selectedFile, mode)
		}

		// 3. Diff 模式下渲染增删统计、块导航、归属开关、折叠开关与部分暂存入口。
		if mode == PreviewDiff && p.DiffResult != nil && selectedFile != "" && !p.DiffResult.Truncated && !p.DiffResult.Binary && p.DiffResult.Patch != "" {
			a.renderPreviewDiffMetaControls(p, afterRev, selectedFile, isRange, readOnly)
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
	t := c.Theme()
	uikit.Icon(icons.FileText()).Size(14, 14).TextColor(s.Palette.TextMuted)
	title := a.tr.T("diff.select_file")
	if selectedFile != "" {
		title = selectedFile
	}
	uikit.Text(title).SingleLine().Ellipsis("…").Grow(1).MinWidth(116)

	if readOnly && selectedFile != "" {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		uikit.Badge(c.Key("diff-readonly-badge"), a.tr.T("diff.readonly_badge"), uikit.BadgeOptions{})
		if p.WorkingCopy != nil && afterRev == p.WorkingCopy.CommitID {
			if uikit.Button(c.Key("diff-open-in-wc"), a.tr.T("diff.open_in_wc"), uikit.ButtonOutline).
				Padding(t.Space(0.75), t.Space(1.75)).Clicked() {
				p.WCSelectedFile = selectedFile
				a.selectOutlinePath(&p.WCFileTree, &p.WCFileSelectedRow, selectedFile)
				a.setActiveView(p, ViewWorkingCopy)
			}
		}
	}
}

func (a *App) renderPreviewModeToggle(p *ProjectUIState, beforeRev, afterRev, selectedFile string, mode PreviewMode) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("preview-mode-toggle").Style(s.Gap(t.Space(1)), s.Align(s.Center)).Children(func() {
		modeBtn := func(key string, m PreviewMode, label string) {
			variant := uikit.ButtonOutline
			if mode == m {
				variant = uikit.ButtonSecondary
			}
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			if uikit.Button(c.Key(key), label, variant).Padding(t.Space(0.75), t.Space(1.75)).Clicked() {
				a.setPreviewMode(p, m, beforeRev, afterRev, selectedFile)
			}
		}
		modeBtn("pv-mode-diff", PreviewDiff, a.tr.T("preview.mode.diff"))
		modeBtn("pv-mode-render", PreviewRender, a.tr.T("preview.mode.render"))
		modeBtn("pv-mode-side", PreviewSideBySide, a.tr.T("preview.mode.side_by_side"))
	})
}

func (a *App) renderPreviewDiffMetaControls(p *ProjectUIState, afterRev, selectedFile string, isRange, readOnly bool) {
	c := ui.Current()
	t := c.Theme()
	added, deleted := p.DiffState.Stats()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if added > 0 || deleted > 0 {
		// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Gap(t.Space(1)), s.Align(s.Center)).Children(func() {
			if added > 0 {
				uikit.Text(fmt.Sprintf("+%d", added)).Font(a.theme.MonoFont.Family).TextColor(a.theme.Added).SingleLine()
			}
			if deleted > 0 {
				uikit.Text(fmt.Sprintf("-%d", deleted)).Font(a.theme.MonoFont.Family).TextColor(a.theme.Deleted).SingleLine()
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
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		uikit.Badge(c.Key("diff-hunk-badge"), a.tr.Tf(badgeKey, chunkCount))
		if uikit.Button(a.tr.T("diff.prev_hunk"), uikit.ButtonGhost).Padding(t.Space(0.75), t.Space(1.5)).Clicked() {
			a.stepDiffHunk(p, -1)
		}
		if uikit.Button(a.tr.T("diff.next_hunk"), uikit.ButtonGhost).Padding(t.Space(0.75), t.Space(1.5)).Clicked() {
			a.stepDiffHunk(p, 1)
		}
	}

	// 归属（Blame）切换按钮：放在 Diff 标题栏，支持右键配置字段，不占用编辑区行高。
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(p.DiffAnnotations.source.patch.Hunks) > 0 {
		blameVar := uikit.ButtonOutline
		blameTip := a.tr.T("diff.annotate.show")
		if p.DiffAnnotations.shown {
			blameVar = uikit.ButtonSecondary
			blameTip = a.tr.T("diff.annotate.hide")
		}
		blameBtn := uikit.Button(c.Key("diff-blame-toggle"), "", blameVar).
			Padding(t.Space(0.75), t.Space(1.5)).
			Label(a.tr.T("diff.blame")).
			Tooltip(blameTip).
			Children(func() {
				// TODO(mygo 1.0): .Gap(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Gap(t.Space(0.75)), s.Align(s.Center)).Children(func() {
					uikit.Icon(icons.Clock3()).Size(13, 13)
					uikit.Text(a.tr.T("diff.blame")).FontSize(12)
				})
			})
		a.attachDiffAnnotationsMenu(blameBtn, p)
		if blameBtn.Clicked() {
			a.toggleDiffAnnotations(p)
		}
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p.DiffLayout == editor.DiffSplit && p.SplitDiff.hasCollapsibleGaps() {
		allExp := p.SplitDiff.allGapsExpanded()
		foldLabel := a.tr.T("diff.expand_all")
		foldIcon := icons.UnfoldVertical()
		if allExp {
			foldLabel = a.tr.T("diff.collapse_all")
			foldIcon = icons.FoldVertical()
		}
		if uikit.Button(c.Key("diff-fold-toggle"), "", uikit.ButtonGhost).
			Padding(t.Space(0.75), t.Space(1.5)).
			Label(foldLabel).
			Tooltip(foldLabel).
			Children(func() {
				// TODO(mygo 1.0): .Gap(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Gap(t.Space(0.75)), s.Align(s.Center)).Children(func() {
					uikit.Icon(foldIcon).Size(13, 13)
					uikit.Text(foldLabel).FontSize(12)
				})
			}).Clicked() {
			p.SplitDiff.setAllGapsExpanded(!allExp)
		}
	}

	if !readOnly && !isRange && partialRevision(p, afterRev, selectedFile) != nil {
		uikit.Button(c.Key("select-diff-hunks"), a.tr.T("partial.open"), uikit.ButtonOutline).
			Padding(t.Space(0.75), t.Space(1.5)).
			Disabled(p.Loading).
			OnClick(func() { a.openPartialDialog(p, afterRev, selectedFile) })
	}
	if !readOnly {
		if count := a.partialSelectionCount(p.ID); count > 0 {
			uikit.Button(c.Key("apply-multifile-hunks"), a.tr.Tf("partial.actions_short", count), uikit.ButtonPrimary).
				Padding(t.Space(0.75), t.Space(1.5)).
				Disabled(p.Loading).
				OnClick(func() { a.openPartialBatchDialog(p) })
		}
	}
}

func (a *App) renderPreviewDiffViewControls(p *ProjectUIState, beforeRev, afterRev, selectedFile string, isRange bool) {
	c := ui.Current()
	t := c.Theme()
	wsVar := uikit.ButtonOutline
	if p.DiffIgnoreWhitespace {
		wsVar = uikit.ButtonSecondary
	}
	// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
	if uikit.Button(c.Key("diff-ignore-ws"), a.tr.T("diff.ignore_whitespace"), wsVar).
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
	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("diff-layout-toggle").Style(s.Gap(t.Space(1)), s.Align(s.Center)).Children(func() {
		splitVar := uikit.ButtonOutline
		unifiedVar := uikit.ButtonOutline
		if p.DiffLayout == editor.DiffSplit {
			splitVar = uikit.ButtonSecondary
		} else {
			unifiedVar = uikit.ButtonSecondary
		}
		if uikit.Button(a.tr.T("diff.layout.split"), splitVar).Padding(t.Space(0.75), t.Space(1.5)).Clicked() {
			a.setDiffLayout(p, editor.DiffSplit)
		}
		if uikit.Button(a.tr.T("diff.layout.unified"), unifiedVar).Padding(t.Space(0.75), t.Space(1.5)).Clicked() {
			a.setDiffLayout(p, editor.DiffUnified)
		}
	})
}

func (a *App) renderPreviewExternalControls(p *ProjectUIState, beforeRev, afterRev, selectedFile string, isRange, inPopout bool) {
	c := ui.Current()
	t := c.Theme()
	if selectedFile != "" {
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		if uikit.Button(c.Key("pv-open-ext-diff"), a.tr.T("diff.open_external"), uikit.ButtonGhost).
			Tooltip(a.tr.T("diff.open_external_tip")).
			Padding(t.Space(0.75), t.Space(1.5)).Clicked() {
			a.openExternalDiffTool(p, beforeRev, afterRev, selectedFile, isRange)
		}
		if uikit.Button(c.Key("pv-open-ext"), a.tr.T("preview.open_external"), uikit.ButtonGhost).
			Padding(t.Space(0.75), t.Space(1.5)).Clicked() {
			a.openPreviewFileExternal(p, selectedFile)
		}
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !a.diffPopout.open && !inPopout {
		popLabel := a.tr.T("diff.popout")
		if uikit.Button(c.Key("diff-popout"), "", uikit.ButtonGhost).
			Padding(t.Space(0.75), t.Space(1.5)).
			Label(popLabel).
			Tooltip(popLabel).
			Children(func() {
				// TODO(mygo 1.0): .Gap(t.Space(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Gap(t.Space(0.75)), s.Align(s.Center)).Children(func() {
					uikit.Icon(icons.PictureInPicture2()).Size(13, 13)
					uikit.Text(popLabel).FontSize(12)
				})
			}).Clicked() {
			a.openDiffPopout()
		}
	}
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
				if p.Path != root || (p.Project != nil && a.projects[id] != p) {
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
	t := c.Theme()
	if selectedFile == "" {
		// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(t.Space(4))).Children(func() {
			uikit.Text(a.tr.T("diff.select_file")).TextColor(s.Palette.TextMuted)
		})
		return
	}

	if mode == PreviewDiff {
		a.renderDiffBodyEx(p, beforeRev, afterRev, selectedFile, isRange, readOnly)
		return
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p.Preview.Loading {
		// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(t.Space(4))).Children(func() {
			uikit.Text(a.tr.T("preview.loading")).TextColor(s.Palette.TextMuted)
		})
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p.Preview.Err != "" {
		// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(t.Space(4))).Children(func() {
			uikit.Text(p.Preview.Err).TextColor(s.Palette.Danger)
		})
		return
	}

	if mode == PreviewRender {
		a.renderSingleFormatSide(p, false, selectedFile)
		return
	}

	// 并排预览（Before | After）
	// TODO(mygo 1.0): ui.SplitPercent takes a signal in 1.0, not a pointer: keep p.Preview.SideSplitRatio in a *ui.Signal and pass it
	// TODO(mygo 1.0): SplitReset is a split's .Reset in 1.0, called before Style
	ui.SplitPercent(&p.Preview.SideSplitRatio, func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(1), t.Space(2)), s.Gap(t.Space(1.5)), s.Align(s.Center), s.Background(s.Palette.Background)).Children(func() {
				uikit.Text(a.tr.T("preview.before")).Bold().FontSize(12).TextColor(s.Palette.TextMuted)
				if id := p.displayChangeIDForRev(beforeRev); id != "" {
					uikit.Text(id).Font(a.theme.MonoFont.Family).FontSize(11.5).TextColor(s.Palette.TextMuted).SingleLine()
				}
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				a.renderSingleFormatSide(p, true, selectedFile)
			})
		})
	}, func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(1), t.Space(2)), s.Gap(t.Space(1.5)), s.Align(s.Center), s.Background(s.Palette.Background)).Children(func() {
				uikit.Text(a.tr.T("preview.after")).Bold().FontSize(12).TextColor(a.theme.SelectedAccent)
				if id := p.displayChangeIDForRev(afterRev); id != "" {
					uikit.Text(id).Font(a.theme.MonoFont.Family).FontSize(11.5).TextColor(a.theme.SelectedAccent).SingleLine()
				}
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				a.renderSingleFormatSide(p, false, selectedFile)
			})
		})
	}).Key("pv-side-split").
		SplitReset(50).Style(s.Width(s.Fill), s.Height(s.Fill))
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
	t := c.Theme()
	// 1. 选取当前侧（Before/After）的内容、图像与编辑器状态。
	side := pickPreviewSide(p, isBefore)

	// 2. 处理缺失与截断占位状态。
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if side.content == nil || side.content.Missing {
		msgKey := "preview.missing_after"
		if isBefore {
			msgKey = "preview.missing_before"
		}
		// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(t.Space(4))).Children(func() {
			uikit.Text(a.tr.T(msgKey)).TextColor(s.Palette.TextMuted)
		})
		return
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if side.content.Truncated {
		// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(t.Space(3)), s.Padding(t.Space(4))).Children(func() {
			limitMB := fmt.Sprintf("%.1f MB", float64(a.cfg.MaxPreviewBytes)/(1024*1024))
			uikit.Text(a.tr.Tf("diff.truncated_notice", limitMB)).TextColor(s.Palette.TextMuted)
			if uikit.Button(a.tr.T("diff.force_load"), uikit.ButtonPrimary).Clicked() {
				a.loadPreviewContent(p, p.Preview.BeforeRev, p.Preview.AfterRev, selectedFile, true)
			}
		})
		return
	}

	// 3. 按文件类型渲染 Markdown、位图（维护 0->1->2 像素释放状态机）、SVG、源码或二进制占位。
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch p.Preview.Kind {
	case preview.KindMarkdown:
		// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(t.Space(3))).Children(func() {
			markdown.View(side.mdText, side.mdOpts).FillWidth()
		})
	case preview.KindImage:
		a.renderPreviewBitmapSide(p, isBefore, side)
	case preview.KindSVG:
		// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(t.Space(3)), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
			uikit.Text(a.tr.Tf("preview.svg_vector", preview.FormatByteSize(side.content.SizeBytes))).
				FontSize(12).TextColor(s.Palette.TextMuted)
			if side.img != nil {
				ui.Image(side.img).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(120))
			} else {
				uikit.Text(a.tr.T("preview.unsupported")).TextColor(s.Palette.TextMuted)
			}
		})
	case preview.KindBinary:
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(t.Space(2)), s.Padding(t.Space(4))).Children(func() {
			uikit.Badge("BINARY", uikit.BadgeOptions{Tone: uikit.BadgeWarning})
			uikit.Text(a.tr.Tf("preview.binary_meta", preview.FormatByteSize(side.content.SizeBytes))).TextColor(s.Palette.TextMuted)
		})
	default:
		// 结构化文件与纯代码文件：显示只读高亮源码视图。
		side.edState.Theme = a.theme.Editor
		side.edState.Font = a.theme.MonoFont
		side.edState.ReadOnly = true
		editor.View(side.edState).Fill()
	}
}

func (a *App) renderPreviewBitmapSide(p *ProjectUIState, isBefore bool, side previewSideView) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(t.Space(3)), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
		uikit.Text(a.tr.Tf("preview.image_dims", side.imgW, side.imgH, preview.FormatByteSize(side.content.SizeBytes))).
			FontSize(12).TextColor(s.Palette.TextMuted)
		if side.img == nil {
			uikit.Text(a.tr.T("preview.unsupported")).TextColor(s.Palette.TextMuted)
			return
		}
		if bmp, ok := side.img.(*ui.Bitmap); ok {
			state := &p.Preview.AfterBitmapState
			if isBefore {
				state = &p.Preview.BeforeBitmapState
			}
			// 首帧上传纹理后再于次帧释放 CPU 像素缓冲（0 -> 1 -> 2）。
			switch *state {
			case 0:
				*state = 1
			case 1:
				bmp.ReleasePixels()
				*state = 2
			}
		}
		ui.Image(side.img).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(120))
	})
}

func (a *App) renderDiffBody(p *ProjectUIState, beforeRev, afterRev, selectedFile string, isRange bool) {
	a.renderDiffBodyEx(p, beforeRev, afterRev, selectedFile, isRange, false)
}

func (a *App) renderDiffBodyEx(p *ProjectUIState, beforeRev, afterRev, selectedFile string, isRange, readOnly bool) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p.DiffLoading {
		// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(t.Space(4))).Children(func() {
			uikit.Text(a.tr.T("diff.loading")).TextColor(s.Palette.TextMuted)
		})
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p.DiffErr != "" {
		// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(t.Space(4))).Children(func() {
			uikit.Text(p.DiffErr).TextColor(s.Palette.Danger)
		})
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p.DiffResult == nil {
		// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(t.Space(4))).Children(func() {
			uikit.Text(a.tr.T("diff.empty_patch")).TextColor(s.Palette.TextMuted)
		})
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p.DiffResult.Binary {
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(t.Space(2)), s.Padding(t.Space(4))).Children(func() {
			uikit.Badge("BINARY", uikit.BadgeOptions{Tone: uikit.BadgeWarning})
			uikit.Text(a.tr.T("diff.binary_notice")).TextColor(s.Palette.TextMuted)
		})
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p.DiffResult.Truncated {
		// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(t.Space(3)), s.Padding(t.Space(4))).Children(func() {
			limitMB := fmt.Sprintf("%.1f MB", float64(a.cfg.MaxPreviewBytes)/(1024*1024))
			uikit.Text(a.tr.Tf("diff.truncated_notice", limitMB)).TextColor(s.Palette.TextMuted)
			if uikit.Button(a.tr.T("diff.force_load"), uikit.ButtonPrimary).Clicked() {
				if isRange {
					a.loadRangeSingleFileDiff(p, beforeRev, afterRev, selectedFile, true)
				} else {
					a.loadSingleFileDiff(p, afterRev, selectedFile, true)
				}
			}
		})
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p.DiffResult.Patch == "" {
		// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(t.Space(4))).Children(func() {
			uikit.Text(a.tr.T("diff.empty_patch")).TextColor(s.Palette.TextMuted)
		})
		return
	}

	p.DiffState.Layout = p.DiffLayout
	p.DiffState.Theme = a.theme.Editor
	p.DiffState.Font = a.theme.MonoFont
	partialEnabled := !readOnly && !isRange && partialRevision(p, afterRev, selectedFile) != nil
	p.DiffState.LineSelection = partialEnabled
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
