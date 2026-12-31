package uikit

import (
	"reflect"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// DialogOptions 配置模态对话框的可访问标签与关闭行为。
type DialogOptions struct {
	Label                string
	LabelFunc            func() string
	DisableEscapeClose   bool
	DisableBackdropClose bool
	TopAnchored          bool
}

// dialogDragHeights 在 WithDialogWindowDrag* 的同步注册期间按窗口上下文地址记录顶部避让高度获取函数，
// Dialog 在注册期同步捕获该函数，退出作用域时立即恢复或删除，不长期持有任何 *ui.Context 引用。
var (
	dialogDragMu      sync.Mutex
	dialogDragHeights = map[uintptr]func() float32{}
)

func contextKey(c *ui.Context) uintptr {
	if c == nil {
		return 0
	}
	return reflect.ValueOf(c).Pointer()
}

func currentDialogDragHeightFunc(c *ui.Context) func() float32 {
	key := contextKey(c)
	if key == 0 {
		return nil
	}
	dialogDragMu.Lock()
	fn := dialogDragHeights[key]
	dialogDragMu.Unlock()
	return fn
}

func currentDialogDragHeight(c *ui.Context) float32 {
	fn := currentDialogDragHeightFunc(c)
	if fn == nil {
		return 0
	}
	return fn()
}

// WithDialogWindowDrag 在同步执行 fn 期间为内部注册的 Dialog 保留固定高度的顶部可拖拽标题栏区域。
func WithDialogWindowDrag(headerHeight float32, fn func()) {
	WithDialogWindowDragFunc(func() float32 { return headerHeight }, fn)
}

// WithDialogWindowDragFunc 在同步执行 fn 期间为内部注册的 Dialog 保留响应式的顶部可拖拽标题栏区域。
func WithDialogWindowDragFunc(headerHeight func() float32, fn func()) {
	if fn == nil {
		return
	}
	key := contextKey(ui.Current())
	if key == 0 {
		fn()
		return
	}
	dialogDragMu.Lock()
	prev, had := dialogDragHeights[key]
	dialogDragHeights[key] = headerHeight
	dialogDragMu.Unlock()
	defer func() {
		dialogDragMu.Lock()
		if had {
			dialogDragHeights[key] = prev
		} else {
			delete(dialogDragHeights, key)
		}
		dialogDragMu.Unlock()
	}()
	fn()
}

// Dialog 在 open 信号为 true 时渲染居中的模态对话框。
// 基于 ui.Show + ui.Overlay + backdrop.Modal() 实现，以同时支持独立的 Escape/遮罩关闭开关
// 以及与 WithDialogWindowDrag 协作的顶部窗口拖拽条。
func Dialog(open *ui.Signal[bool], opts DialogOptions, fn func(panel ui.Element)) {
	if open == nil {
		return
	}
	c := ui.Current()
	// 在注册期同步捕获顶部避让高度函数，避免对话框延迟打开时作用域已退出。
	dragHeightFn := currentDialogDragHeightFunc(c)

	ui.Show(open.Get, func() {
		ui.Overlay(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				if dragHeightFn != nil {
					ui.Box().Style(
						s.Width(s.Fill),
						s.NoShrink(true),
						s.Dynamic(func() s.Attr {
							h := max(dragHeightFn(), 0)
							return s.Height(h)
						}),
					).DragWindow()
				}
				justify := s.Justify(s.Center)
				if opts.TopAnchored {
					justify = s.Justify(s.Start)
				}
				backdrop := ui.Column().Style(
					s.Width(s.Fill),
					s.Grow(1),
					s.MinHeight(0),
					s.Align(s.Center),
					justify,
					s.Background(s.RGBA(0, 0, 0, 0.42)),
					s.Dynamic(func() s.Attr {
						sp := c.Theme().Space(4)
						if opts.TopAnchored {
							return s.Padding(108, sp, sp, sp)
						}
						return s.Padding(sp)
					}),
				).Modal()
				if !opts.DisableBackdropClose {
					backdrop.OnClick(func() {
						open.Set(false)
					})
				}
				backdrop.Children(func() {
					panel := ui.Column().Role(ui.RoleDialog).Style(
						s.Background(s.Palette.Background),
						s.BorderWidth(1),
						s.BorderColor(s.Palette.Border),
						s.MaxWidth(s.Percent(96)),
						s.MaxHeight(s.Percent(94)),
						s.Shadow(s.BoxShadow{Y: 18, Blur: 48, Color: s.RGBA(0, 0, 0, 0.36)}),
						s.Dynamic(func() s.Attr {
							t := c.Theme()
							return s.Of(
								s.Radius(min(t.Radius+4, 14)),
								s.Padding(t.Space(4)),
								s.Gap(t.Space(2.5)),
							)
						}),
					)
					// 面板本身吞掉指针按下，防止点击面板内静态区域穿透到 backdrop 触发关闭。
					panel.OnPointer(func(ui.PointerEvent) {})
					if opts.LabelFunc != nil {
						panel.Label(opts.LabelFunc)
					} else if opts.Label != "" {
						panel.Label(opts.Label)
					}
					if !opts.DisableEscapeClose {
						panel.OverlayShortcut(0, ui.KeyEscape, func() {
							open.Set(false)
						})
					}
					if fn != nil {
						panel.Children(func() {
							fn(panel)
						})
					}
				})
			})
		})
	})
}
