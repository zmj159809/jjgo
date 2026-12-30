package uikit

import "github.com/egoist/mygo/ui"

// SelectMenu 提供下拉选择器弹层与选项的构造函数，不持有任何瞬态 UI 结构体字段，
// 以满足 go tool mygo vet 的生命周期检查。
type SelectMenu[T comparable] struct {
	popup func(fn func(panel ui.Element)) ui.Element
	item  func(value T) ui.Element
}

// Popup 渲染下拉选项面板并套用当前主题弹层样式。
func (s SelectMenu[T]) Popup(fn func(panel ui.Element)) ui.Element {
	if s.popup == nil {
		return ui.Element{}
	}
	return s.popup(fn)
}

// Item 在 Popup 内创建一个可选条目。
func (s SelectMenu[T]) Item(value T) ui.Element {
	if s.item == nil {
		return ui.Element{}
	}
	return s.item(value)
}

// Select 创建基于 ui.SelectBase 的泛型下拉选择器，返回 (触发器元素, 弹层构造器)。
func Select[T comparable](c *ui.Context, selected *T) (ui.Element, SelectMenu[T]) {
	t := *c.Theme()
	parts := ui.SelectBase[T](c, selected)
	tr := parts.Trigger
	tr.Row().AlignItems(ui.Center).Gap(t.Space(1.5)).
		Padding(t.Space(1.25), t.Space(6), t.Space(1.25), t.Space(2.5)).
		Radius(t.Radius).Border(1, t.Border).TextColor(t.Text)

	bg := t.Surface
	if tr.Pressed() {
		bg = t.SurfacePressed
	} else if tr.Hovered() {
		bg = t.SurfaceHover
	}
	tr.Background(bg)

	chevron := t.TextMuted
	tr.DrawOver(func(p *ui.Painter, r ui.Rect) {
		cx := r.X + r.W - 12
		cy := r.Y + r.H*0.5
		var path ui.Path
		path.MoveTo(cx-4, cy-2).LineTo(cx, cy+2).LineTo(cx+4, cy-2)
		p.StrokePath(&path, 1.4, chevron)
	})

	menu := SelectMenu[T]{
		popup: func(fn func(panel ui.Element)) ui.Element {
			return parts.Popup(func(panel ui.Element) {
				panel.Background(t.Surface).Border(1, t.Border).Radius(t.Radius).
					Padding(t.Space(1)).Gap(t.Space(0.5)).
					Shadow(0, 10, 28, 0, ui.RGBA(0, 0, 0, 0.30))
				if fn != nil {
					fn(panel)
				}
			})
		},
		item: func(value T) ui.Element {
			item := parts.Item(value)
			item.Padding(t.Space(1.25), t.Space(2)).
				Radius(max(t.Radius-2, 4)).
				Gap(t.Space(1.5)).AlignItems(ui.Center).TextColor(t.Text)
			if item.Highlighted() {
				item.Background(t.Selection)
			}
			return item
		},
	}
	return tr, menu
}
