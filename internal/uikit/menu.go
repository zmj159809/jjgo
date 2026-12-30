package uikit

import "github.com/egoist/mygo/ui"

// Menu 封装下拉菜单构造过程，暴露 Item、Separator 与 Group。
type Menu struct {
	um    *ui.Menu
	items int
}

// MenuItem 封装单个菜单项的链式配置与点击回调。
type MenuItem struct {
	it *ui.MenuItem
}

// Item 添加一个普通菜单项。
func (m *Menu) Item(label string) *MenuItem {
	m.items++
	return &MenuItem{it: m.um.Item(label)}
}

// Separator 添加一条分割线。
func (m *Menu) Separator() {
	m.um.Separator()
}

// Group 以禁用标题行渲染一个菜单分组。
func (m *Menu) Group(title string, fn func(m *Menu)) {
	if m.items > 0 {
		m.um.Separator()
	}
	if title != "" {
		m.um.Item(title).Disabled(true)
		m.items++
	}
	if fn != nil {
		fn(m)
	}
}

// MenuGroup 为原生 *ui.Menu 添加带可选分割线与禁用标题行的分组辅助。
func MenuGroup(m *ui.Menu, first bool, title string, fn func()) {
	if !first {
		m.Separator()
	}
	if title != "" {
		m.Item(title).Disabled(true)
	}
	if fn != nil {
		fn()
	}
}

// Disabled 设置菜单项是否禁用。
func (mi *MenuItem) Disabled(d bool) *MenuItem {
	mi.it.Disabled(d)
	return mi
}

// Checked 设置菜单项是否显示勾选标记。
func (mi *MenuItem) Checked(on bool) *MenuItem {
	mi.it.Checked(on)
	return mi
}

// OnClick 注册菜单项被选中时触发的回调。
func (mi *MenuItem) OnClick(fn func()) *MenuItem {
	mi.it.OnClick(fn)
	return mi
}

// MenuButton 为既有触发元素挂载窗口内弹出的下拉菜单。
func MenuButton(anchor ui.Element, build func(m *Menu), opts ...ui.PopoverMenuButtonOptions) ui.Element {
	return anchor.PopoverMenuButton(func(um *ui.Menu) {
		if build != nil {
			build(&Menu{um: um})
		}
	}, opts...)
}
