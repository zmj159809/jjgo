package uiapp

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/icons"
	"jjgo/internal/uikit"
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
	openSig     *ui.Signal[bool]
	maxSig      *ui.Signal[bool]
	xSig        *ui.Signal[float32]
	ySig        *ui.Signal[float32]
	wSig        *ui.Signal[float32]
	hSig        *ui.Signal[float32]
}

func (a *App) ensureDiffPopoutSignals() {
	d := &a.diffPopout
	ensureSignal(&d.openSig, d.open)
	ensureSignal(&d.maxSig, d.maximized)
	ensureSignal(&d.xSig, d.x)
	ensureSignal(&d.ySig, d.y)
	ensureSignal(&d.wSig, d.w)
	ensureSignal(&d.hSig, d.h)
}

func (a *App) syncDiffPopoutRectSignals() {
	a.ensureDiffPopoutSignals()
	d := &a.diffPopout
	d.xSig.Set(d.x)
	d.ySig.Set(d.y)
	d.wSig.Set(d.w)
	d.hSig.Set(d.h)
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
	switch p.activeViewValue() {
	case ViewLog:
		rev := p.selectedRevision()
		if rev == nil {
			return previewTarget{}
		}
		selFile := p.SelectedFile
		if p.SelectedFileSig != nil {
			selFile = p.SelectedFileSig.Get()
		}
		return previewTarget{
			beforeRev:    p.parentCommitOf(rev.CommitID),
			afterRev:     rev.CommitID,
			selectedFile: selFile,
			ok:           true,
		}
	case ViewWorkingCopy:
		if p.WorkingCopy == nil {
			return previewTarget{}
		}
		wc := *p.WorkingCopy
		selFile := p.WCSelectedFile
		if p.WCSelectedFileSig != nil {
			selFile = p.WCSelectedFileSig.Get()
		}
		return previewTarget{
			beforeRev:    p.parentCommitOf(wc.CommitID),
			afterRev:     wc.CommitID,
			selectedFile: selFile,
			ok:           true,
		}
	case ViewCompare:
		selFile := p.CompareSelectedFile
		if p.CompareSelectedFileSig != nil {
			selFile = p.CompareSelectedFileSig.Get()
		}
		return previewTarget{
			beforeRev:    p.CompareFromRev,
			afterRev:     p.CompareToRev,
			selectedFile: selFile,
			isRange:      true,
			ok:           true,
		}
	default:
		return previewTarget{}
	}
}

func (a *App) openDiffPopout() {
	a.ensureDiffPopoutSignals()
	if a.diffPopout.open {
		a.diffPopout.openSig.Set(true)
		return
	}
	a.diffPopout.open = true
	a.diffPopout.openSig.Set(true)
}

func (a *App) closeDiffPopout() {
	a.ensureDiffPopoutSignals()
	if !a.diffPopout.open {
		a.diffPopout.openSig.Set(false)
		return
	}
	a.diffPopout.open = false
	a.diffPopout.openSig.Set(false)
}

func (a *App) diffPopoutTopMin() float32 {
	if a.inShell {
		return windowShellHeaderHeight()
	}
	return 0
}

func (a *App) toggleDiffPopoutMaximize(topMin, vw, vh float32) {
	a.ensureDiffPopoutSignals()
	if !a.diffPopout.maximized {
		a.diffPopout.restoreX = a.diffPopout.x
		a.diffPopout.restoreY = a.diffPopout.y
		a.diffPopout.restoreW = a.diffPopout.w
		a.diffPopout.restoreH = a.diffPopout.h
		a.diffPopout.maximized = true
		a.diffPopout.maxSig.Set(true)
		return
	}
	a.diffPopout.maximized = false
	a.diffPopout.x = a.diffPopout.restoreX
	a.diffPopout.y = a.diffPopout.restoreY
	a.diffPopout.w = a.diffPopout.restoreW
	a.diffPopout.h = a.diffPopout.restoreH
	a.clampDiffPopout(topMin, vw, vh)
	a.syncDiffPopoutRectSignals()
	a.diffPopout.maxSig.Set(false)
}

func (a *App) clampedDiffPopoutRect(x, y, w, h, topMin, vw, vh float32) (cx, cy, cw, ch float32) {
	if vw <= 0 || vh <= 0 {
		return x, y, w, h
	}
	availH := max(0, vh-topMin)
	minW := min(diffPopoutMinW, vw)
	minH := min(diffPopoutMinH, availH)
	cw = clampFloat32(w, minW, vw)
	ch = clampFloat32(h, minH, availH)
	cx = clampFloat32(x, 0, max(0, vw-cw))
	cy = clampFloat32(y, topMin, topMin+max(0, availH-ch))
	return cx, cy, cw, ch
}

func (a *App) clampDiffPopout(topMin, vw, vh float32) {
	if vw < diffPopoutMinW || vh < topMin+diffPopoutMinH {
		return
	}
	a.diffPopout.x, a.diffPopout.y, a.diffPopout.w, a.diffPopout.h = a.clampedDiffPopoutRect(
		a.diffPopout.x, a.diffPopout.y, a.diffPopout.w, a.diffPopout.h, topMin, vw, vh,
	)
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

func (a *App) renderDockedOutPlaceholder() {
	c := ui.Current()
	ui.Column().Key("diff-popped-out-placeholder").Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Of(s.Gap(t.Space(3)), s.Padding(t.Space(4)))
		}),
	).Children(func() {
		uikit.Icon(icons.PictureInPicture2()).Style(s.Width(28), s.Height(28), s.TextColor(s.Palette.TextMuted))
		uikit.Text(a.tr.T("diff.popped_out_notice")).Style(s.TextColor(s.Palette.TextMuted))
		uikit.Button(a.tr.T("diff.dock_back"), uikit.ButtonPrimary).
			Key("diff-dock-back").
			OnClick(func() { a.closeDiffPopout() })
	})
}

type diffPopoutContentKey struct {
	projectID    string
	activeView   ViewKind
	beforeRev    string
	afterRev     string
	selectedFile string
	isRange      bool
	ok           bool
	dataRev      uint64
}

func (a *App) renderDiffPopoutOverlay() {
	a.ensureDiffPopoutSignals()
	d := &a.diffPopout
	c := ui.Current()

	ui.Watch(d.openSig.Get, func(open, _ bool) {
		a.diffPopout.open = open
		if open {
			size := c.Size().Peek()
			a.ensureDiffPopoutRectInitialized(ui.Untrack(a.diffPopoutTopMin), size.Width, size.Height)
		}
	})

	ui.Show(d.openSig.Get, func() {
		ui.Overlay(func() {
			computeRect := func() (float32, float32, float32, float32) {
				topMin := a.diffPopoutTopMin()
				sz := c.Size().Get()
				availH := max(0, sz.Height-topMin)
				if d.maxSig.Get() {
					insetX := min(diffPopoutMaxInset, sz.Width/2)
					insetY := min(diffPopoutMaxInset, availH/2)
					return insetX, topMin + insetY, max(0, sz.Width-2*insetX), max(0, availH-2*insetY)
				}
				x, y, w, h := d.xSig.Get(), d.ySig.Get(), d.wSig.Get(), d.hSig.Get()
				if sz.Width < diffPopoutMinW || sz.Height < topMin+diffPopoutMinH {
					return x, y, w, h
				}
				return a.clampedDiffPopoutRect(x, y, w, h, topMin, sz.Width, sz.Height)
			}

			panel := ui.Column().Key("diff-popout-panel").Style(
				s.Position(s.Absolute),
				s.Background(s.Palette.Surface),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Border),
				s.Radius(panelRadius),
				s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: 0, Color: s.RGBA(0, 0, 0, 0.28)}),
				s.Overflow(s.Clip),
				s.Dynamic(func() s.Attr {
					x, y, w, h := computeRect()
					return s.Of(s.Left(x), s.Top(y), s.Width(w), s.Height(h))
				}),
			)

			panel.Children(func() {
				// 1. 渲染浮窗标题栏（拖拽移动、最大化/还原、停靠回主窗口）。
				a.renderDiffPopoutTitleBar(ui.Untrack(a.diffPopoutTopMin))

				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))

				// 2. 渲染 Diff 预览内容区。
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
					ui.DynamicOn(func() diffPopoutContentKey {
						p := a.activeProjectReactive()
						if p == nil {
							return diffPopoutContentKey{}
						}
						var rev uint64
						if p.DataRevSig != nil {
							rev = p.DataRevSig.Get()
						}
						if p.SelectedCommitIDSig != nil {
							_ = p.SelectedCommitIDSig.Get()
						}
						target := p.activePreviewTarget()
						return diffPopoutContentKey{
							projectID:    p.ID,
							activeView:   p.activeViewValue(),
							beforeRev:    target.beforeRev,
							afterRev:     target.afterRev,
							selectedFile: target.selectedFile,
							isRange:      target.isRange,
							ok:           target.ok,
							dataRev:      rev,
						}
					}, func(k diffPopoutContentKey) {
						p := a.projects[k.projectID]
						if p == nil || !k.ok {
							ui.Column().Key("diff-popout-empty").Style(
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
						a.renderPreviewPaneEx(p, k.beforeRev, k.afterRev, k.selectedFile, k.isRange, true, k.activeView == ViewLog)
					})
				})
			})
			// 消费浮动面板内的点击事件，防止穿透到后方元素。
			panel.OnClick(func() {})

			// 3. 非最大化状态下渲染 8 向边缘缩放手柄。
			ui.Show(func() bool { return !d.maxSig.Get() }, func() {
				a.renderDiffPopoutResizeHandles(ui.Untrack(a.diffPopoutTopMin), computeRect)
			})
		})
	})
}

func (a *App) ensureDiffPopoutRectInitialized(topMin, vw, vh float32) {
	a.ensureDiffPopoutSignals()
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
	a.clampDiffPopout(topMin, vw, vh)
	a.syncDiffPopoutRectSignals()
}

func (a *App) renderDiffPopoutTitleBar(topMin float32) {
	c := ui.Current()
	d := &a.diffPopout
	titleBar := ui.Row().Key("diff-popout-titlebar").Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Background(s.Palette.Background),
		s.Dynamic(func() s.Attr {
			t := c.Theme()
			attrs := []s.Attr{s.Padding(t.Space(1.5), t.Space(2.5)), s.Gap(t.Space(1.5))}
			if !d.maxSig.Get() {
				attrs = append(attrs, s.Cursor(s.CursorMove))
			}
			return s.Of(attrs...)
		}),
	)
	titleBar.Children(func() {
		uikit.Icon(icons.PictureInPicture2()).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
		ui.DynamicOn(func() string {
			p := a.activeProjectReactive()
			if p != nil && p.DataRevSig != nil {
				_ = p.DataRevSig.Get()
			}
			return a.diffPopoutTitle(p, p.activePreviewTarget())
		}, func(title string) {
			uikit.Text(title).Style(s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
		})

		ui.DynamicOn(d.maxSig.Get, func(maximized bool) {
			maxIcon := icons.Maximize2()
			maxLabel := a.tr.T("diff.popout.maximize")
			if maximized {
				maxIcon = icons.Minimize2()
				maxLabel = a.tr.T("diff.popout.restore")
			}
			uikit.Button("", uikit.ButtonGhost).
				Key("diff-popout-maximize").
				Style(s.Dynamic(func() s.Attr {
					t := c.Theme()
					return s.Padding(t.Space(0.75), t.Space(1.25))
				})).
				Label(maxLabel).
				Tooltip(maxLabel).
				Children(func() {
					uikit.Icon(maxIcon).Style(s.Width(13), s.Height(13))
				}).
				OnClick(func() {
					sz := c.Size().Peek()
					a.toggleDiffPopoutMaximize(topMin, sz.Width, sz.Height)
				})
		})

		dockLabel := a.tr.T("diff.dock_back")
		uikit.Button("", uikit.ButtonGhost).
			Key("diff-popout-dock").
			Style(s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Padding(t.Space(0.75), t.Space(1.25))
			})).
			Label(dockLabel).
			Tooltip(dockLabel).
			Children(func() {
				uikit.Icon(icons.X()).Style(s.Width(13), s.Height(13))
			}).
			OnClick(func() { a.closeDiffPopout() })
	})

	var dragging bool
	var startX, startY, startWinX, startWinY float32
	titleBar.OnPointer(func(ev ui.PointerEvent) {
		if d.maxSig.Peek() {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			dragging = true
			startX, startY = d.x, d.y
			startWinX, startWinY = ev.Window.X, ev.Window.Y
		case ui.PointerMove:
			if !dragging {
				return
			}
			sz := c.Size().Peek()
			a.diffPopout.x = startX + (ev.Window.X - startWinX)
			a.diffPopout.y = startY + (ev.Window.Y - startWinY)
			a.clampDiffPopout(topMin, sz.Width, sz.Height)
			a.syncDiffPopoutRectSignals()
		case ui.PointerRelease, ui.PointerCancel:
			dragging = false
		}
	})
}

type diffPopoutResizeSpec struct {
	key     string
	cursor  s.CursorShape
	resizeL bool
	resizeR bool
	resizeT bool
	resizeB bool
	rect    func(panelX, panelY, panelW, panelH float32) (left, top, width, height float32)
}

func (a *App) renderDiffPopoutResizeHandles(topMin float32, computeRect func() (float32, float32, float32, float32)) {
	c := ui.Current()
	hs := diffPopoutHandleDim
	half := diffPopoutHandleHalf
	specs := []diffPopoutResizeSpec{
		{key: "left", cursor: s.CursorResizeEW, resizeL: true, rect: func(px, py, pw, ph float32) (float32, float32, float32, float32) {
			return px - half, py + half, hs, max(0, ph-hs)
		}},
		{key: "right", cursor: s.CursorResizeEW, resizeR: true, rect: func(px, py, pw, ph float32) (float32, float32, float32, float32) {
			return px + pw - half, py + half, hs, max(0, ph-hs)
		}},
		{key: "top", cursor: s.CursorResizeNS, resizeT: true, rect: func(px, py, pw, ph float32) (float32, float32, float32, float32) {
			return px + half, py - half, max(0, pw-hs), hs
		}},
		{key: "bottom", cursor: s.CursorResizeNS, resizeB: true, rect: func(px, py, pw, ph float32) (float32, float32, float32, float32) {
			return px + half, py + ph - half, max(0, pw-hs), hs
		}},
		{key: "top-left", cursor: s.CursorResizeNWSE, resizeL: true, resizeT: true, rect: func(px, py, pw, ph float32) (float32, float32, float32, float32) {
			return px - half, py - half, hs, hs
		}},
		{key: "top-right", cursor: s.CursorResizeNESW, resizeR: true, resizeT: true, rect: func(px, py, pw, ph float32) (float32, float32, float32, float32) {
			return px + pw - half, py - half, hs, hs
		}},
		{key: "bottom-left", cursor: s.CursorResizeNESW, resizeL: true, resizeB: true, rect: func(px, py, pw, ph float32) (float32, float32, float32, float32) {
			return px - half, py + ph - half, hs, hs
		}},
		{key: "bottom-right", cursor: s.CursorResizeNWSE, resizeR: true, resizeB: true, rect: func(px, py, pw, ph float32) (float32, float32, float32, float32) {
			return px + pw - half, py + ph - half, hs, hs
		}},
	}
	for _, spec := range specs {
		sp := spec
		handle := ui.Box().Key("diff-popout-resize-"+sp.key).Style(
			s.Position(s.Absolute),
			s.Cursor(sp.cursor),
			s.Dynamic(func() s.Attr {
				px, py, pw, ph := computeRect()
				lx, ty, w, h := sp.rect(px, py, pw, ph)
				return s.Of(s.Left(lx), s.Top(ty), s.Width(w), s.Height(h))
			}),
		)
		var resizing bool
		var startX, startY, startW, startH, startWinX, startWinY float32
		handle.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				resizing = true
				startX, startY = a.diffPopout.x, a.diffPopout.y
				startW, startH = a.diffPopout.w, a.diffPopout.h
				startWinX, startWinY = ev.Window.X, ev.Window.Y
			case ui.PointerMove:
				if !resizing {
					return
				}
				sz := c.Size().Peek()
				a.applyDiffPopoutResize(sp, startX, startY, startW, startH, ev.Window.X-startWinX, ev.Window.Y-startWinY, topMin, sz.Width, sz.Height)
				a.syncDiffPopoutRectSignals()
			case ui.PointerRelease, ui.PointerCancel:
				resizing = false
			}
		})
	}
}

func (a *App) applyDiffPopoutResize(spec diffPopoutResizeSpec, startX, startY, startW, startH, dx, dy, topMin, vw, vh float32) {
	right := startX + startW
	bottom := startY + startH

	if spec.resizeL {
		newX := clampFloat32(startX+dx, 0, max(0, right-diffPopoutMinW))
		a.diffPopout.w = right - newX
		a.diffPopout.x = newX
	}
	if spec.resizeR {
		a.diffPopout.w = clampFloat32(startW+dx, diffPopoutMinW, max(diffPopoutMinW, vw-startX))
	}
	if spec.resizeT {
		newY := clampFloat32(startY+dy, topMin, max(topMin, bottom-diffPopoutMinH))
		a.diffPopout.h = bottom - newY
		a.diffPopout.y = newY
	}
	if spec.resizeB {
		a.diffPopout.h = clampFloat32(startH+dy, diffPopoutMinH, max(diffPopoutMinH, vh-startY))
	}
}
