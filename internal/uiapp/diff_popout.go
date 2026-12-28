package uiapp

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

const (
	diffPopoutMinW       float32 = 420
	diffPopoutMinH       float32 = 300
	diffPopoutMaxInset   float32 = 12
	diffPopoutHandleDim  float32 = 8
	diffPopoutHandleHalf float32 = diffPopoutHandleDim / 2
)

type diffPopoutState struct {
	open        bool
	initialized bool
	maximized   bool
	x, y        float32
	w, h        float32
	restoreX    float32
	restoreY    float32
	restoreW    float32
	restoreH    float32
}

type previewTarget struct {
	beforeRev    string
	afterRev     string
	selectedFile string
	isRange      bool
	ok           bool
}

func (p *ProjectUIState) activePreviewTarget() previewTarget {
	if p == nil {
		return previewTarget{}
	}
	switch p.ActiveView {
	case ViewLog:
		rev := p.selectedRevision()
		if rev == nil {
			return previewTarget{}
		}
		return previewTarget{
			beforeRev:    p.parentCommitOf(rev.CommitID),
			afterRev:     rev.CommitID,
			selectedFile: p.SelectedFile,
			ok:           true,
		}
	case ViewWorkingCopy:
		if p.WorkingCopy == nil {
			return previewTarget{}
		}
		wc := *p.WorkingCopy
		return previewTarget{
			beforeRev:    p.parentCommitOf(wc.CommitID),
			afterRev:     wc.CommitID,
			selectedFile: p.WCSelectedFile,
			ok:           true,
		}
	case ViewCompare:
		return previewTarget{
			beforeRev:    p.CompareFromRev,
			afterRev:     p.CompareToRev,
			selectedFile: p.CompareSelectedFile,
			isRange:      true,
			ok:           true,
		}
	default:
		return previewTarget{}
	}
}

func (a *App) openDiffPopout() {
	if a.diffPopout.open {
		return
	}
	a.diffPopout.open = true
}

func (a *App) closeDiffPopout() {
	if !a.diffPopout.open {
		return
	}
	a.diffPopout.open = false
}

func (a *App) diffPopoutTopMin(c *ui.Context) float32 {
	if a.inShell {
		return windowShellHeaderHeight(c)
	}
	return 0
}

func (a *App) toggleDiffPopoutMaximize(topMin, vw, vh float32) {
	if !a.diffPopout.maximized {
		a.diffPopout.restoreX = a.diffPopout.x
		a.diffPopout.restoreY = a.diffPopout.y
		a.diffPopout.restoreW = a.diffPopout.w
		a.diffPopout.restoreH = a.diffPopout.h
		a.diffPopout.maximized = true
		return
	}
	a.diffPopout.maximized = false
	a.diffPopout.x = a.diffPopout.restoreX
	a.diffPopout.y = a.diffPopout.restoreY
	a.diffPopout.w = a.diffPopout.restoreW
	a.diffPopout.h = a.diffPopout.restoreH
	a.clampDiffPopout(topMin, vw, vh)
}

func (a *App) clampedDiffPopoutRect(topMin, vw, vh float32) (x, y, w, h float32) {
	if vw <= 0 || vh <= 0 {
		return a.diffPopout.x, a.diffPopout.y, a.diffPopout.w, a.diffPopout.h
	}
	availH := max(0, vh-topMin)
	minW := min(diffPopoutMinW, vw)
	minH := min(diffPopoutMinH, availH)
	w = clampFloat32(a.diffPopout.w, minW, vw)
	h = clampFloat32(a.diffPopout.h, minH, availH)
	x = clampFloat32(a.diffPopout.x, 0, max(0, vw-w))
	y = clampFloat32(a.diffPopout.y, topMin, topMin+max(0, availH-h))
	return x, y, w, h
}

func (a *App) clampDiffPopout(topMin, vw, vh float32) {
	if vw < diffPopoutMinW || vh < topMin+diffPopoutMinH {
		return
	}
	a.diffPopout.x, a.diffPopout.y, a.diffPopout.w, a.diffPopout.h = a.clampedDiffPopoutRect(topMin, vw, vh)
}

func clampFloat32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (a *App) diffPopoutTitle(p *ProjectUIState, target previewTarget) string {
	base := a.tr.T("diff.popout_title")
	if target.selectedFile != "" {
		if p != nil && p.Name != "" {
			return fmt.Sprintf("%s — %s (%s)", target.selectedFile, p.Name, base)
		}
		return fmt.Sprintf("%s — %s", target.selectedFile, base)
	}
	if p != nil && p.Name != "" {
		return fmt.Sprintf("%s — %s", p.Name, base)
	}
	return base
}

func (a *App) renderDockedOutPlaceholder(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Key("diff-popped-out-placeholder").Fill().Center().Gap(t.Space(3)).Padding(t.Space(4)).Children(func() {
		components.Icon(c, lucide.PictureInPicture2()).Size(28, 28).TextColor(t.TextMuted)
		components.Text(c, a.tr.T("diff.popped_out_notice")).TextColor(t.TextMuted)
		if components.Button(c.Key("diff-dock-back"), a.tr.T("diff.dock_back"), components.ButtonPrimary).Clicked() {
			a.closeDiffPopout()
		}
	})
}

func (a *App) renderDiffPopoutOverlay(c *ui.Context) {
	ui.Overlay(c, func() {
		if !a.diffPopout.open {
			return
		}
		// 1. 初始化浮窗默认居中尺寸并计算本帧绘制矩形。
		vw, vh := c.Size()
		topMin := a.diffPopoutTopMin(c)
		drawX, drawY, drawW, drawH := a.resolveDiffPopoutRect(topMin, vw, vh)

		t := c.Theme()
		p := a.activeProject()
		target := p.activePreviewTarget()
		title := a.diffPopoutTitle(p, target)

		panel := ui.Column(c).Key("diff-popout-panel").
			Absolute().
			Left(drawX).
			Top(drawY).
			Width(drawW).
			Height(drawH).
			Background(t.Surface).
			Border(1, t.Border).
			Radius(panelRadius).
			Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.28)).
			Clip()

		panel.Children(func() {
			// 2. 渲染浮窗标题栏（拖拽移动、最大化/还原、停靠回主窗口）。
			a.renderDiffPopoutTitleBar(c, title, topMin, vw, vh)

			ui.Box(c).FillWidth().Height(1).Background(t.Border)

			// 3. 渲染 Diff 预览内容区。
			ui.Column(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
				if p == nil || !target.ok {
					ui.Column(c).Key("diff-popout-empty").Fill().Center().Padding(t.Space(4)).Children(func() {
						components.Text(c, a.tr.T("diff.select_file")).TextColor(t.TextMuted)
					})
					return
				}
				a.renderPreviewPaneEx(c, p, target.beforeRev, target.afterRev, target.selectedFile, target.isRange, true, p.ActiveView == ViewLog)
			})
		})
		// 消费浮动面板内的点击事件，防止穿透到后方元素。
		_ = panel.Clicked()
		// 4. 非最大化状态下渲染 8 向边缘缩放手柄。
		if !a.diffPopout.maximized {
			a.renderDiffPopoutResizeHandles(c, topMin, vw, vh, drawX, drawY, drawW, drawH)
		}
	})
}

func (a *App) resolveDiffPopoutRect(topMin, vw, vh float32) (drawX, drawY, drawW, drawH float32) {
	availH := max(0, vh-topMin)
	if !a.diffPopout.initialized {
		w := clampFloat32(vw*0.72, min(diffPopoutMinW, vw), max(min(diffPopoutMinW, vw), vw-32))
		h := clampFloat32(vh*0.72, min(diffPopoutMinH, availH), max(min(diffPopoutMinH, availH), availH-32))
		a.diffPopout.w = w
		a.diffPopout.h = h
		a.diffPopout.x = max(0, (vw-w)/2)
		a.diffPopout.y = topMin + max(0, (availH-h)/2)
		a.diffPopout.initialized = true
	}
	if a.diffPopout.maximized {
		insetX := min(diffPopoutMaxInset, vw/2)
		insetY := min(diffPopoutMaxInset, availH/2)
		return insetX, topMin + insetY, max(0, vw-2*insetX), max(0, availH-2*insetY)
	}
	a.clampDiffPopout(topMin, vw, vh)
	return a.clampedDiffPopoutRect(topMin, vw, vh)
}

func (a *App) renderDiffPopoutTitleBar(c *ui.Context, title string, topMin, vw, vh float32) {
	t := c.Theme()
	titleBar := ui.Row(c).Key("diff-popout-titlebar").
		FillWidth().
		Padding(t.Space(1.5), t.Space(2.5)).
		Gap(t.Space(1.5)).
		AlignItems(ui.Center).
		Background(t.Background)
	if !a.diffPopout.maximized {
		titleBar = titleBar.Cursor(ui.CursorMove)
	}
	titleBar.Children(func() {
		components.Icon(c, lucide.PictureInPicture2()).Size(14, 14).TextColor(t.TextMuted)
		components.Text(c, title).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)

		maxIcon := lucide.Maximize2()
		maxLabel := a.tr.T("diff.popout.maximize")
		if a.diffPopout.maximized {
			maxIcon = lucide.Minimize2()
			maxLabel = a.tr.T("diff.popout.restore")
		}
		if components.Button(c.Key("diff-popout-maximize"), "", components.ButtonGhost).
			Padding(t.Space(0.75), t.Space(1.25)).
			Label(maxLabel).
			Tooltip(maxLabel).
			Children(func() {
				components.Icon(c, maxIcon).Size(13, 13)
			}).Clicked() {
			a.toggleDiffPopoutMaximize(topMin, vw, vh)
		}

		dockLabel := a.tr.T("diff.dock_back")
		if components.Button(c.Key("diff-popout-dock"), "", components.ButtonGhost).
			Padding(t.Space(0.75), t.Space(1.25)).
			Label(dockLabel).
			Tooltip(dockLabel).
			Children(func() {
				components.Icon(c, lucide.X()).Size(13, 13)
			}).Clicked() {
			a.closeDiffPopout()
		}
	})
	if !a.diffPopout.maximized {
		if dx, dy, ok := titleBar.Dragged(); ok {
			a.diffPopout.x += dx
			a.diffPopout.y += dy
			a.clampDiffPopout(topMin, vw, vh)
		}
	}
}

type diffPopoutResizeSpec struct {
	key     string
	left    float32
	top     float32
	width   float32
	height  float32
	cursor  ui.Cursor
	resizeL bool
	resizeR bool
	resizeT bool
	resizeB bool
}

func (a *App) renderDiffPopoutResizeHandles(c *ui.Context, topMin, vw, vh, panelX, panelY, panelW, panelH float32) {
	hs := diffPopoutHandleDim
	half := diffPopoutHandleHalf
	edgeW := max(0, panelW-hs)
	edgeH := max(0, panelH-hs)
	specs := []diffPopoutResizeSpec{
		{key: "left", left: -half, top: half, width: hs, height: edgeH, cursor: ui.CursorResizeEW, resizeL: true},
		{key: "right", left: panelW - half, top: half, width: hs, height: edgeH, cursor: ui.CursorResizeEW, resizeR: true},
		{key: "top", left: half, top: -half, width: edgeW, height: hs, cursor: ui.CursorResizeNS, resizeT: true},
		{key: "bottom", left: half, top: panelH - half, width: edgeW, height: hs, cursor: ui.CursorResizeNS, resizeB: true},
		{key: "top-left", left: -half, top: -half, width: hs, height: hs, cursor: ui.CursorResizeNWSE, resizeL: true, resizeT: true},
		{key: "top-right", left: panelW - half, top: -half, width: hs, height: hs, cursor: ui.CursorResizeNESW, resizeR: true, resizeT: true},
		{key: "bottom-left", left: -half, top: panelH - half, width: hs, height: hs, cursor: ui.CursorResizeNESW, resizeL: true, resizeB: true},
		{key: "bottom-right", left: panelW - half, top: panelH - half, width: hs, height: hs, cursor: ui.CursorResizeNWSE, resizeR: true, resizeB: true},
	}
	for _, spec := range specs {
		handle := ui.Box(c).Key("diff-popout-resize-" + spec.key).
			Absolute().
			Left(panelX + spec.left).
			Top(panelY + spec.top).
			Width(spec.width).
			Height(spec.height).
			Cursor(spec.cursor)
		if dx, dy, ok := handle.Dragged(); ok {
			a.applyDiffPopoutResize(spec, dx, dy, topMin, vw, vh)
		}
	}
}

func (a *App) applyDiffPopoutResize(spec diffPopoutResizeSpec, dx, dy, topMin, vw, vh float32) {
	right := a.diffPopout.x + a.diffPopout.w
	bottom := a.diffPopout.y + a.diffPopout.h

	if spec.resizeL {
		newX := clampFloat32(a.diffPopout.x+dx, 0, max(0, right-diffPopoutMinW))
		a.diffPopout.w = right - newX
		a.diffPopout.x = newX
	}
	if spec.resizeR {
		a.diffPopout.w = clampFloat32(a.diffPopout.w+dx, diffPopoutMinW, max(diffPopoutMinW, vw-a.diffPopout.x))
	}
	if spec.resizeT {
		newY := clampFloat32(a.diffPopout.y+dy, topMin, max(topMin, bottom-diffPopoutMinH))
		a.diffPopout.h = bottom - newY
		a.diffPopout.y = newY
	}
	if spec.resizeB {
		a.diffPopout.h = clampFloat32(a.diffPopout.h+dy, diffPopoutMinH, max(diffPopoutMinH, vh-a.diffPopout.y))
	}
}
