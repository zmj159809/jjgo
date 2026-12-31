package uiapp

import (
	"runtime"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/i18n"
	"jjgo/internal/icons"
	"jjgo/internal/uikit"
)

// WindowShellOptions 配置支持系统级背景透传材质的无边框标题栏窗口。
type WindowShellOptions struct {
	Title           string
	Width, Height   int
	MinWidth        int
	MinHeight       int
	StateKey        string
	Translator      *i18n.Translator
	Theme           func() *ui.Theme
	PaintBackground func()
	HeaderLeading   func()
	HeaderActions   func()
	Content         func()
	Toasts          uikit.ToastOptions
	ToastInset      func() float32
}

type windowShellHost interface {
	Invalidate()
	Minimize()
	ToggleMaximize()
	IsMaximized() bool
	Close()
	Title() string
}

// WindowShell 负责原生窗口外观、自定义标题栏与 Windows 标题栏按钮渲染。
type WindowShell struct {
	window    *mygo.Window
	host      windowShellHost
	options   WindowShellOptions
	maximized *ui.Signal[bool]
}

// NewWindowShell 创建支持背景透传的原生窗口并绑定标题栏视图。
func NewWindowShell(options WindowShellOptions) *WindowShell {
	sh := newWindowShell(options)
	sh.window = mygo.NewWindow(sh.nativeOptions())
	sh.host = sh.window
	sh.syncMaximized()
	if runtime.GOOS == "windows" {
		sh.window.OnMaximize(sh.refresh)
		sh.window.OnUnmaximize(sh.refresh)
	}
	return sh
}

func newWindowShell(o WindowShellOptions) *WindowShell {
	if o.Width <= 0 {
		o.Width = 760
	}
	if o.Height <= 0 {
		o.Height = 560
	}
	if o.MinWidth <= 0 {
		o.MinWidth = 360
	}
	if o.MinHeight <= 0 {
		o.MinHeight = 300
	}
	o.Width, o.Height = max(o.Width, o.MinWidth), max(o.Height, o.MinHeight)
	return &WindowShell{
		options:   o,
		maximized: ui.NewSignal(false),
	}
}

func initialWindowVibrancy() mygo.Vibrancy {
	switch runtime.GOOS {
	case "windows":
		return mygo.VibrancyTabbed
	case "darwin":
		return mygo.VibrancySidebar
	default:
		return mygo.VibrancyNone
	}
}

func (sh *WindowShell) nativeOptions() mygo.WindowOptions {
	o := sh.options
	return mygo.WindowOptions{
		Title:                o.Title,
		Width:                o.Width,
		Height:               o.Height,
		MinWidth:             o.MinWidth,
		MinHeight:            o.MinHeight,
		StateKey:             o.StateKey,
		TitleBarStyle:        mygo.TitleBarHidden,
		HideWindowButtons:    runtime.GOOS == "windows",
		TrafficLightPosition: &mygo.Point{X: 16, Y: 16},
		Transparent:          runtime.GOOS == "darwin" || runtime.GOOS == "linux",
		Vibrancy:             initialWindowVibrancy(),
		Content:              ui.View(sh.View),
	}
}

// Window 返回底层的 MyGo 原生窗口实例。
func (sh *WindowShell) Window() *mygo.Window { return sh.window }

func (sh *WindowShell) syncMaximized() {
	if sh.host != nil && sh.maximized != nil {
		sh.maximized.Set(sh.host.IsMaximized())
	}
}

func (sh *WindowShell) refresh() {
	sh.syncMaximized()
	if sh.host != nil {
		sh.host.Invalidate()
	}
}

func (sh *WindowShell) currentTitle() string {
	if sh.host != nil {
		return sh.host.Title()
	}
	return sh.options.Title
}

func (sh *WindowShell) headerTitle() {
	title := sh.currentTitle()
	if title == "" {
		ui.Spacer()
		return
	}
	ui.Row().Key("header-title").Style(
		s.Grow(1),
		s.MinWidth(0),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Overflow(s.Clip),
	).Children(func() {
		uikit.Text(title).Style(
			s.FontWeight(s.Bold),
			s.SingleLine(true),
			s.Ellipsis("…"),
		)
	})
}

func windowShellHeaderHeight() float32 {
	c := ui.Current()
	return max(48, c.TitleBar().Get().Height, c.Theme().Rem(3))
}

// View 渲染窗口根背景、自定义可拖拽头部、主内容区与 Toast 通知层。
func (sh *WindowShell) View() {
	c := ui.Current()
	if sh.options.Theme != nil {
		if t := sh.options.Theme(); t != nil {
			c.SetTheme(t)
		}
	}
	if sh.options.PaintBackground != nil {
		sh.options.PaintBackground()
	} else {
		c.Root().Style(s.Dynamic(func() s.Attr {
			if c.Vibrancy().Get() && !c.Preferences().ReduceTransparency {
				return s.Background(s.Transparent)
			}
			return s.Background(s.Palette.Background)
		}))
	}

	uikit.WithDialogWindowDragFunc(windowShellHeaderHeight, func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
			ui.Column().Key("content").Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Dynamic(func() s.Attr {
					return s.Padding(windowShellHeaderHeight(), 0, 0, 0)
				}),
			).Children(func() {
				if sh.options.Content != nil {
					sh.options.Content()
				}
			})

			ui.Row().Key("header").Style(
				s.Position(s.Absolute),
				s.Top(0),
				s.Left(0),
				s.Right(0),
				s.Align(s.Center),
				s.Dynamic(func() s.Attr {
					bar := c.TitleBar().Get()
					leftInset := max(8, bar.Left)
					if runtime.GOOS == "darwin" && bar.Left > 0 {
						leftInset += 16
					}
					return s.Of(
						s.Height(windowShellHeaderHeight()),
						s.Padding(6, max(8, bar.Right), 6, leftInset),
					)
				}),
			).DragWindow().Children(func() {
				if sh.options.HeaderLeading != nil {
					ui.Row().Key("header-leading").Style(
						s.Grow(1),
						s.MinWidth(0),
						s.Height(s.Fill),
						s.Align(s.Center),
						s.Overflow(s.Clip),
					).Children(func() {
						sh.options.HeaderLeading()
					})
				} else {
					sh.headerTitle()
				}
				if sh.options.HeaderActions != nil {
					ui.Row().Key("header-actions").Style(
						s.NoShrink(true),
						s.Gap(4),
						s.Align(s.Center),
					).Children(func() {
						sh.options.HeaderActions()
					})
				}
				if runtime.GOOS == "windows" {
					sh.captionButtons()
				}
			})
		})
	})

	toasts := sh.options.Toasts
	if toasts.CloseLabelFunc == nil {
		toasts.CloseLabelFunc = func() string {
			return sh.captionLabel("window.close", "Close")
		}
	}
	if toasts.Placement.Top() {
		baseInset := toasts.Inset
		insetFn := sh.options.ToastInset
		toasts.InsetFunc = func() float32 {
			inset := baseInset
			if insetFn != nil {
				inset = insetFn()
			}
			return inset + windowShellHeaderHeight()
		}
	}
	uikit.Toasts(toasts)
}

func (sh *WindowShell) captionLabel(key, fallback string) string {
	if sh.options.Translator != nil {
		if text := sh.options.Translator.T(key); text != "" && text != key {
			return text
		}
	}
	return fallback
}

func windowCaptionButton(key string, icon *ui.SVG, name func() string) ui.Element {
	c := ui.Current()
	return uikit.Button("", uikit.ButtonGhost).Key(key).Label(name).Style(
		s.Dynamic(func() s.Attr {
			size := max(32, c.Theme().Rem(2))
			return s.Of(s.Width(size), s.Height(size), s.Padding(0))
		}),
	).Children(func() {
		uikit.Icon(icon).Style(s.Dynamic(func() s.Attr {
			dim := c.Theme().Rem(.875)
			return s.Of(s.Width(dim), s.Height(dim))
		}))
	})
}

func (sh *WindowShell) captionButtons() {
	w := sh.host
	c := ui.Current()
	labelFn := func(key, fallback string) func() string {
		return func() string {
			_ = c.Locale()
			return sh.captionLabel(key, fallback)
		}
	}
	ui.Row().Key("window-controls").Style(s.NoShrink(true), s.Gap(4)).Children(func() {
		windowCaptionButton("window-minimize", icons.Minus(), labelFn("window.minimize", "Minimize")).
			OnClick(func() {
				if w != nil {
					w.Minimize()
				}
			})
		ui.DynamicOn(sh.maximized.Get, func(maxed bool) {
			icon, key, fallback := icons.Square(), "window.maximize", "Maximize"
			if maxed {
				icon, key, fallback = icons.Copy(), "window.restore", "Restore"
			}
			windowCaptionButton("window-maximize", icon, labelFn(key, fallback)).MaximizeButton().
				OnClick(func() {
					if w != nil {
						w.ToggleMaximize()
						sh.syncMaximized()
					}
				})
		})
		windowCaptionButton("window-close", icons.X(), labelFn("window.close", "Close")).
			OnClick(func() {
				if w != nil {
					w.Close()
				}
			})
	})
}
