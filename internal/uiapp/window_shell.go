package uiapp

import (
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"jjgo/internal/i18n"
)

// WindowShellOptions 配置支持系统级背景透传材质的无边框标题栏窗口。
type WindowShellOptions struct {
	Title         string
	Width, Height int
	MinWidth      int
	MinHeight     int
	StateKey      string
	Translator    *i18n.Translator
	Theme         func(*ui.Context) *ui.Theme
	UseBackdrop   func(*ui.Context) bool
	InWindowGlass func(*ui.Context) bool
	HeaderLeading func(*ui.Context)
	HeaderActions func(*ui.Context)
	Content       func(*ui.Context)
	Toasts        components.ToastOptions
	ToastInset    func(*ui.Context) float32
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
	window  *mygo.Window
	host    windowShellHost
	options WindowShellOptions
}

// NewWindowShell 创建支持背景透传的原生窗口并绑定标题栏视图。
func NewWindowShell(options WindowShellOptions) *WindowShell {
	s := newWindowShell(options)
	s.window = mygo.NewWindow(s.nativeOptions())
	s.host = s.window
	if runtime.GOOS == "windows" {
		s.window.OnMaximize(s.refresh)
		s.window.OnUnmaximize(s.refresh)
	}
	return s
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
	return &WindowShell{options: o}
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

func (s *WindowShell) nativeOptions() mygo.WindowOptions {
	o := s.options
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
		Content:              ui.View(s.View),
	}
}

// Window 返回底层的 MyGo 原生窗口实例。
func (s *WindowShell) Window() *mygo.Window { return s.window }

func (s *WindowShell) refresh() {
	if s.host != nil {
		s.host.Invalidate()
	}
}

func (s *WindowShell) currentTitle() string {
	if s.host != nil {
		return s.host.Title()
	}
	return s.options.Title
}

func (s *WindowShell) headerTitle(c *ui.Context) {
	title := s.currentTitle()
	if title == "" {
		ui.Spacer(c)
		return
	}
	ui.Row(c).Key("header-title").Grow(1).MinWidth(0).FillHeight().AlignItems(ui.Center).Clip().Children(func() {
		components.Text(c, title).Bold().SingleLine().Ellipsis("…")
	})
}

func windowShellHeaderHeight(c *ui.Context) float32 {
	return max(48, c.TitleBar().Height, c.Theme().Rem(3))
}

// View 渲染窗口根背景、自定义可拖拽头部、主内容区与 Toast 通知层。
func (s *WindowShell) View(c *ui.Context) {
	if s.options.Theme != nil {
		c.SetTheme(s.options.Theme(c))
	}
	vibrant := c.Vibrancy() && !c.Preferences().ReduceTransparency
	if s.options.UseBackdrop != nil {
		vibrant = !c.Preferences().ReduceTransparency && s.options.UseBackdrop(c)
	}
	inWindow := !vibrant && s.options.InWindowGlass != nil && s.options.InWindowGlass(c)
	bg := c.Theme().Background.Alpha(1)
	switch {
	case vibrant:
		c.Root().Background(windowBackdropTint(c))
	case inWindow:
		c.Root().Background(ui.Transparent)
		paintInWindowGlassWallpaper(c)
	default:
		c.Root().Background(bg)
	}
	height := windowShellHeaderHeight(c)
	components.WithDialogWindowDrag(c, height, func() {
		root := ui.Column(c).Fill().Clip()
		if !vibrant && !inWindow {
			root.Background(bg)
		}
		root.Children(func() {
			ui.Column(c).Key("content").Fill().Padding(height, 0, 0, 0).Children(func() {
				if s.options.Content != nil {
					s.options.Content(c)
				}
			})
			bar := c.TitleBar()
			leftInset := max(8, bar.Left)
			if runtime.GOOS == "darwin" && bar.Left > 0 {
				leftInset += 16
			}
			ui.Row(c).Key("header").Absolute().Top(0).Left(0).Right(0).Height(height).
				Padding(6, max(8, bar.Right), 6, leftInset).AlignItems(ui.Center).DragWindow().Children(func() {
				if s.options.HeaderLeading != nil {
					ui.Row(c).Key("header-leading").Grow(1).MinWidth(0).FillHeight().AlignItems(ui.Center).Clip().Children(func() {
						s.options.HeaderLeading(c)
					})
				} else {
					s.headerTitle(c)
				}
				if s.options.HeaderActions != nil {
					ui.Row(c).Key("header-actions").Shrink(0).Gap(4).AlignItems(ui.Center).Children(func() {
						s.options.HeaderActions(c)
					})
				}
				if runtime.GOOS == "windows" {
					s.captionButtons(c)
				}
			})
		})
	})
	toasts := s.options.Toasts
	if toasts.Placement.Top() {
		inset := toasts.Inset
		if s.options.ToastInset != nil {
			inset = s.options.ToastInset(c)
		}
		toasts.Inset = inset + height
	}
	components.Toasts(c, toasts)
}

func (s *WindowShell) captionLabel(key, fallback string) string {
	if s.options.Translator != nil {
		if text := s.options.Translator.T(key); text != "" && text != key {
			return text
		}
	}
	return fallback
}

func windowCaptionButton(c *ui.Context, key string, icon *ui.SVG, name string) ui.Element {
	size := max(32, c.Theme().Rem(2))
	return components.Button(c.Key(key), "", components.ButtonGhost).Label(name).Size(size, size).Padding(0).Children(func() {
		components.Icon(c, icon).Size(c.Theme().Rem(.875), c.Theme().Rem(.875))
	})
}

func (s *WindowShell) captionButtons(c *ui.Context) {
	w := s.host
	ui.Row(c).Key("window-controls").Shrink(0).Gap(4).Children(func() {
		if windowCaptionButton(c, "window-minimize", lucide.Minus(), s.captionLabel("window.minimize", "Minimize")).Clicked() && w != nil {
			w.Minimize()
		}
		icon, name := lucide.Square(), s.captionLabel("window.maximize", "Maximize")
		if w != nil && w.IsMaximized() {
			icon, name = lucide.Copy(), s.captionLabel("window.restore", "Restore")
		}
		if windowCaptionButton(c, "window-maximize", icon, name).MaximizeButton().Clicked() && w != nil {
			w.ToggleMaximize()
		}
		if windowCaptionButton(c, "window-close", lucide.X(), s.captionLabel("window.close", "Close")).Clicked() && w != nil {
			w.Close()
		}
	})
}
