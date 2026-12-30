package uikit

import (
	"reflect"
	"sync"

	"github.com/egoist/mygo/ui"
)

// DialogOptions 配置模态对话框的可访问标签与关闭行为。
type DialogOptions struct {
	Label                string
	DisableEscapeClose   bool
	DisableBackdropClose bool
}

// dialogDragHeights 仅在 WithDialogWindowDrag 的同步构建回调期间按窗口上下文地址记录顶部避让高度，
// 退出时立即恢复或删除，不保存任何 *ui.Context 引用，且对并发 ui.NewTester 与多窗口安全。
var (
	dialogDragMu      sync.Mutex
	dialogDragHeights = map[uintptr]float32{}
)

func contextKey(c *ui.Context) uintptr {
	if c == nil {
		return 0
	}
	return reflect.ValueOf(c).Pointer()
}

func currentDialogDragHeight(c *ui.Context) float32 {
	key := contextKey(c)
	if key == 0 {
		return 0
	}
	dialogDragMu.Lock()
	h := dialogDragHeights[key]
	dialogDragMu.Unlock()
	return h
}

// WithDialogWindowDrag 在同步执行 fn 期间为内部创建的 Dialog 保留顶部可拖拽标题栏区域。
func WithDialogWindowDrag(c *ui.Context, headerHeight float32, fn func()) {
	if fn == nil {
		return
	}
	key := contextKey(c)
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

// Dialog 在 *open 为 true 时渲染居中的模态对话框，返回面板元素（关闭时返回零值 Element）。
func Dialog(c *ui.Context, open *bool, opts DialogOptions, fn func(panel ui.Element)) ui.Element {
	if open == nil || !*open {
		return ui.Element{}
	}
	t := c.Theme()
	top := currentDialogDragHeight(c)

	// 当两个关闭开关同时启用时，使用临时布尔值拦截 DialogBase 的默认关闭行为。
	targetOpen := open
	innerOpen := true
	bothDisabled := opts.DisableEscapeClose && opts.DisableBackdropClose
	if bothDisabled || opts.DisableBackdropClose || opts.DisableEscapeClose {
		targetOpen = &innerOpen
	}

	return ui.DialogBase(c, targetOpen, func(backdrop, panel ui.Element) {
		backdrop.Top(top).Background(ui.RGBA(0, 0, 0, 0.42)).Padding(t.Space(4))
		panel.Background(t.Background).Border(1, t.Border).
			Radius(min(t.Radius+4, 14)).Padding(t.Space(4)).Gap(t.Space(2.5)).
			MaxWidthPercent(96).MaxHeightPercent(94).
			Shadow(0, 18, 48, 0, ui.RGBA(0, 0, 0, 0.36))
		if opts.Label != "" {
			panel.Label(opts.Label)
		}
		if opts.DisableBackdropClose && !opts.DisableEscapeClose {
			if panel.OverlayShortcut(0, ui.KeyEscape) {
				*open = false
			}
		} else if opts.DisableEscapeClose && !opts.DisableBackdropClose {
			if backdrop.Clicked() {
				*open = false
			}
		}
		if fn != nil {
			fn(panel)
		}
	})
}
