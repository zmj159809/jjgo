package command

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"jjgo/internal/uikit"
)

// Item 描述命令面板或嵌入式选择器中的一个条目。
type Item struct {
	ID          string
	Title       string
	Description string
	Group       string
	Shortcut    string
	Icon        *ui.SVG
	Keywords    []string
	Disabled    bool
}

// State 保存命令面板或选择器的查询信号与聚焦请求信号。
// 必须使用 NewState() 构造。
type State struct {
	Query    *ui.Signal[string]
	focusReq *ui.Signal[uint64]
}

// NewState 创建初始为空查询的命令面板状态。
func NewState() *State {
	return &State{
		Query:    ui.NewSignal(""),
		focusReq: ui.NewSignal[uint64](0),
	}
}

func (st *State) querySignal() *ui.Signal[string] {
	if st.Query == nil {
		panic("uikit/command: zero State; construct with command.NewState()")
	}
	return st.Query
}

func (st *State) focusSignal() *ui.Signal[uint64] {
	if st.focusReq == nil {
		panic("uikit/command: zero State; construct with command.NewState()")
	}
	return st.focusReq
}

// Focus 请求聚焦搜索输入框（若尚未挂载则在下次挂载时生效）。
func (st *State) Focus() {
	if st == nil {
		return
	}
	sig := st.focusSignal()
	sig.Set(sig.Peek() + 1)
}

// Options 配置命令面板的文案、加载/错误态与激活回调。
// 静态字段适用于固定配置；*Func 字段可在保留式视图中直接绑定信号读取器。
type Options struct {
	SearchLabel     string
	Placeholder     string
	LoadingText     string
	LoadingTextFunc func() string
	EmptyText       string
	EmptyTextFunc   func() string
	Error           string
	ErrorFunc       func() string
	Loading         bool
	LoadingFunc     func() bool
	OnActivate      func(id string)
}

func (o Options) currentError() string {
	if o.ErrorFunc != nil {
		return o.ErrorFunc()
	}
	return o.Error
}

func (o Options) currentLoading() bool {
	if o.LoadingFunc != nil {
		return o.LoadingFunc()
	}
	return o.Loading
}

func (o Options) currentLoadingText() string {
	msg := o.LoadingText
	if o.LoadingTextFunc != nil {
		msg = o.LoadingTextFunc()
	}
	if msg == "" {
		return "Loading…"
	}
	return msg
}

func (o Options) currentEmptyText() string {
	msg := o.EmptyText
	if o.EmptyTextFunc != nil {
		msg = o.EmptyTextFunc()
	}
	if msg == "" {
		return "No results"
	}
	return msg
}

type scoredItem struct {
	item  Item
	index int
	score int
}

type displayRow struct {
	isHeader  bool
	group     string
	headerSeq int
	itemIdx   int
	item      Item
}

type listViewKind uint8

const (
	viewResults listViewKind = iota
	viewError
	viewLoading
	viewEmpty
)

var cmdSearchSVG = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/></svg>`))

func itemsReader[V ui.ListValue[Item]](v V) func() []Item {
	switch x := any(v).(type) {
	case []Item:
		return func() []Item { return x }
	case func() []Item:
		return x
	case *ui.Signal[[]Item]:
		return x.Get
	case *ui.Memo[[]Item]:
		return x.Get
	case *ui.Async[[]Item]:
		return x.Get
	default:
		return func() []Item { return nil }
	}
}

// CommandDialog 渲染带顶部锚定模态对话框外壳的全局命令面板。
func CommandDialog[V ui.ListValue[Item]](open *ui.Signal[bool], state *State, items V, opts Options, dialogOpts uikit.DialogOptions) {
	if open == nil || state == nil {
		return
	}
	c := ui.Current()
	readItems := itemsReader(items)
	dialogOpts.TopAnchored = true
	uikit.Dialog(open, dialogOpts, func(panel ui.Element) {
		panel.Style(
			s.Width(620),
			s.Height(460),
			s.MaxWidth(s.Percent(96)),
			s.MaxHeight(s.Percent(80)),
			s.Padding(0),
			s.Gap(0),
			s.Overflow(s.Clip),
			s.Background(s.Palette.Background),
			s.BorderWidth(1),
			s.Radius(14),
			s.Shadow(s.BoxShadow{Y: 22, Blur: 60, Color: s.RGBA(0, 0, 0, 0.38)}),
			s.Dynamic(func() s.Attr {
				t := c.Theme()
				outerBorder := t.Border.Alpha(0.75)
				if !t.Dark {
					outerBorder = s.RGBA(0, 0, 0, 0.12)
				}
				return s.BorderColor(outerBorder)
			}),
		)
		commandView(state, readItems, opts)
	})
}

// CommandView 渲染可搜索、支持分组与键盘导航的嵌入式命令列表。
func CommandView[V ui.ListValue[Item]](state *State, items V, opts Options) {
	if state == nil {
		return
	}
	commandView(state, itemsReader(items), opts)
}

func commandView(state *State, readItems func() []Item, opts Options) {
	c := ui.Current()
	querySig := state.querySignal()
	focusSig := state.focusSignal()

	matched := ui.NewMemoFunc(func() []Item {
		return filterAndRank(readItems(), querySig.Get())
	}, nil)
	displayRows := ui.NewMemoFunc(func() []displayRow {
		return buildDisplayRows(matched.Get())
	}, nil)

	selected := ui.NewSignal(firstEnabled(matched.Peek()))
	isSelected := ui.NewSelector(selected)
	scroll := ui.NewScrollState()

	lastQuery := querySig.Peek()
	keyboardScroll := false

	type watchKey struct {
		query string
		sig   string
	}
	ui.Watch(func() watchKey {
		q := querySig.Get()
		cur := matched.Get()
		var b strings.Builder
		b.Grow(len(cur) * 8)
		for _, it := range cur {
			b.WriteString(it.ID)
			if it.Disabled {
				b.WriteByte('!')
			}
			b.WriteByte('\x00')
		}
		return watchKey{query: q, sig: b.String()}
	}, func(_, _ watchKey) {
		q := querySig.Peek()
		curItems := matched.Peek()
		if q != lastQuery {
			lastQuery = q
			keyboardScroll = false
			selected.Set(firstEnabled(curItems))
			scroll.ScrollTo(0, 0)
			return
		}
		selected.Set(clampEnabled(curItems, selected.Peek()))
	})

	activate := func(id string) {
		if id != "" && opts.OnActivate != nil {
			opts.OnActivate(id)
		}
	}
	step := func(delta int) {
		curItems := matched.Peek()
		if next := stepEnabled(curItems, selected.Peek(), delta); next >= 0 {
			keyboardScroll = true
			selected.Set(next)
		}
	}

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0)).Children(func() {
		// 1. 顶部无边框搜索栏（前置搜索图标 + 大字号输入 + 键盘导航）。
		var inp *ui.TextInputElement
		searchBar := ui.Row().Key("cmd-search-bar").Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Background(s.Palette.Background),
			s.Dynamic(func() s.Attr {
				t := c.Theme()
				return s.Of(
					s.Padding(t.Space(1), t.Space(4)),
					s.Gap(t.Space(2.5)),
				)
			}),
		)
		searchBar.OnKey(func(ev ui.KeyEvent) bool {
			if ev.Mods != 0 {
				return false
			}
			switch ev.Key {
			case ui.KeyDown:
				step(1)
			case ui.KeyUp:
				step(-1)
			case ui.KeyPageDown:
				step(8)
			case ui.KeyPageUp:
				step(-8)
			default:
				return false
			}
			return true
		})
		searchBar.Children(func() {
			uikit.Icon(cmdSearchSVG).Style(s.Width(17), s.Height(17), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			inp = ui.TextInputBase(querySig).
				Placeholder(opts.Placeholder).
				OnSubmit(func() {
					if opts.currentLoading() || opts.currentError() != "" {
						return
					}
					curItems := matched.Peek()
					idx := selected.Peek()
					if idx >= 0 && idx < len(curItems) && !curItems[idx].Disabled {
						activate(curItems[idx].ID)
					}
				})
			inp.Key("cmd-search-input").
				Role(ui.RoleComboBox).
				FocusRing(false).
				Style(
					s.Grow(1),
					s.MinWidth(0),
					s.FontSize(16),
					s.Dynamic(func() s.Attr {
						return s.Padding(c.Theme().Space(3.25), 0)
					}),
				)
			if opts.SearchLabel != "" {
				inp.Label(opts.SearchLabel)
			}
			ui.Effect(func() {
				if focusSig.Get() > 0 {
					inp.Focus()
				}
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))

		// 2. 错误、加载、空态与分组结果列表。
		viewKind := func() listViewKind {
			switch {
			case opts.currentError() != "":
				return viewError
			case opts.currentLoading():
				return viewLoading
			case len(matched.Get()) == 0:
				return viewEmpty
			default:
				return viewResults
			}
		}

		ui.DynamicOn(viewKind, func(kind listViewKind) {
			switch kind {
			case viewError:
				ui.Column().Style(
					s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
					s.Align(s.Center), s.Justify(s.Center),
					s.Dynamic(func() s.Attr { return s.Padding(c.Theme().Space(4)) }),
				).Children(func() {
					uikit.Text(opts.currentError).Style(s.FontSize(12.5), s.TextColor(s.Palette.Danger))
				})
			case viewLoading:
				ui.Column().Style(
					s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
					s.Align(s.Center), s.Justify(s.Center),
					s.Dynamic(func() s.Attr { return s.Padding(c.Theme().Space(4)) }),
				).Children(func() {
					uikit.Text(opts.currentLoadingText).Style(s.FontSize(12.5), s.TextColor(s.Palette.TextMuted))
				})
			case viewEmpty:
				ui.Column().Style(
					s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
					s.Align(s.Center), s.Justify(s.Center),
					s.Dynamic(func() s.Attr { return s.Padding(c.Theme().Space(4)) }),
				).Children(func() {
					uikit.Text(opts.currentEmptyText).Style(s.FontSize(12.5), s.TextColor(s.Palette.TextMuted))
				})
			default:
				ui.ScrollView().Key("cmd-results").TrackScroll(scroll).Style(
					s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
				).Children(func() {
					ui.Column().Style(
						s.Width(s.Fill), s.Gap(1),
						s.Dynamic(func() s.Attr {
							t := c.Theme()
							return s.Padding(t.Space(1.5), t.Space(2))
						}),
					).Children(func() {
						ui.For(displayRows, func(r displayRow) string {
							if r.isHeader {
								return "cmd-grp-" + r.group + "#" + strconv.Itoa(r.headerSeq)
							}
							return "cmd-item-" + r.item.ID
						}, func(r displayRow) {
							if r.isHeader {
								ui.Row().Style(
									s.Width(s.Fill),
									s.Dynamic(func() s.Attr {
										t := c.Theme()
										return s.Padding(t.Space(2), t.Space(2), t.Space(1), t.Space(2))
									}),
								).Children(func() {
									uikit.Text(r.group).Style(
										s.FontSize(11),
										s.FontWeight(s.Bold),
										s.TextColor(s.Palette.TextMuted),
										s.SingleLine(true),
									)
								})
								return
							}
							item := r.item
							idx := r.itemIdx
							active := func() bool {
								return !item.Disabled && isSelected.Is(idx)
							}
							row := ui.Row().
								Role(ui.RoleOption).
								AccessSelected(active).
								Disabled(item.Disabled).
								Style(
									s.Width(s.Fill),
									s.MinHeight(40),
									s.Align(s.Center),
									s.Radius(8),
									s.Dynamic(func() s.Attr {
										t := c.Theme()
										selBg := t.SurfaceHover
										if !t.Dark {
											selBg = s.RGBA(0, 0, 0, 0.06)
										}
										attrs := []s.Attr{
											s.Padding(t.Space(2), t.Space(2.75)),
											s.Gap(t.Space(2.5)),
										}
										if !item.Disabled {
											if active() {
												attrs = append(attrs, s.Background(selBg))
											} else {
												attrs = append(attrs, s.Hover(s.Background(selBg.Alpha(0.65))))
											}
										}
										return s.Of(attrs...)
									}),
								)
							if !item.Disabled {
								row.OnClick(func() {
									selected.Set(idx)
									activate(item.ID)
								})
								ui.Effect(func() {
									if isSelected.Is(idx) && keyboardScroll {
										keyboardScroll = false
										row.ScrollIntoView(ui.ScrollIntoViewOptions{})
									}
								})
							}
							row.Children(func() {
								if item.Icon != nil {
									uikit.Icon(item.Icon).Style(
										s.Width(15), s.Height(15), s.NoShrink(true),
										s.TextColor(func() s.Color {
											if active() {
												return s.Palette.Text
											}
											return s.Palette.TextMuted
										}),
									)
								}
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
									uikit.Text(item.Title).Style(
										s.FontSize(13.5),
										s.TextColor(s.Palette.Text),
										s.SingleLine(true),
										s.Ellipsis("…"),
									)
									if item.Description != "" {
										uikit.Text(item.Description).Style(
											s.FontSize(11.5),
											s.TextColor(s.Palette.TextMuted),
											s.SingleLine(true),
											s.Ellipsis("…"),
										)
									}
								})
								if item.Shortcut != "" {
									uikit.Text(item.Shortcut).Style(
										s.FontSize(11.5),
										s.SingleLine(true),
										s.NoShrink(true),
										s.Dynamic(func() s.Attr {
											t := c.Theme()
											return s.TextColor(t.TextMuted.Mix(t.Text, 0.18))
										}),
									)
								}
							})
						})
					})
				})
			}
		})
	})
}

func buildDisplayRows(items []Item) []displayRow {
	rows := make([]displayRow, 0, len(items)+8)
	lastGroup := ""
	headerCounts := make(map[string]int, 8)
	for i, it := range items {
		if it.Group != "" && it.Group != lastGroup {
			seq := headerCounts[it.Group]
			headerCounts[it.Group] = seq + 1
			rows = append(rows, displayRow{isHeader: true, group: it.Group, headerSeq: seq})
			lastGroup = it.Group
		}
		rows = append(rows, displayRow{itemIdx: i, item: it})
	}
	return rows
}

func filterAndRank(items []Item, query string) []Item {
	trimmed := strings.ToLower(strings.TrimSpace(query))
	if trimmed == "" {
		return items
	}
	terms := strings.Fields(trimmed)
	scored := make([]scoredItem, 0, len(items))
	for i, it := range items {
		score, ok := scoreItem(it, terms)
		if !ok {
			continue
		}
		scored = append(scored, scoredItem{item: it, index: i, score: score})
	}
	slices.SortStableFunc(scored, func(a, b scoredItem) int {
		if c := cmp.Compare(b.score, a.score); c != 0 {
			return c
		}
		return cmp.Compare(a.index, b.index)
	})
	groupOrder := make([]string, 0, 8)
	byGroup := make(map[string][]Item, 8)
	for _, sc := range scored {
		g := sc.item.Group
		if _, ok := byGroup[g]; !ok {
			groupOrder = append(groupOrder, g)
		}
		byGroup[g] = append(byGroup[g], sc.item)
	}
	out := make([]Item, 0, len(scored))
	for _, g := range groupOrder {
		out = append(out, byGroup[g]...)
	}
	return out
}

func scoreItem(it Item, terms []string) (int, bool) {
	title := strings.ToLower(it.Title)
	desc := strings.ToLower(it.Description)
	group := strings.ToLower(it.Group)
	id := strings.ToLower(it.ID)
	keywords := make([]string, len(it.Keywords))
	for i, kw := range it.Keywords {
		keywords[i] = strings.ToLower(kw)
	}

	total := 0
	for _, term := range terms {
		best := -1
		if title == term {
			best = max(best, 1000)
		} else if strings.HasPrefix(title, term) {
			best = max(best, 700)
		} else if idx := strings.Index(title, term); idx >= 0 {
			score := 450 - min(idx, 100)
			if idx > 0 {
				prev, _ := utf8.DecodeLastRuneInString(title[:idx])
				if prev == ' ' || prev == '-' || prev == '_' || prev == '/' || prev == ':' {
					score += 100
				}
			}
			best = max(best, score)
		} else if score, ok := subseqScore(title, term); ok {
			best = max(best, 180+score)
		}

		for _, kw := range keywords {
			if kw == term {
				best = max(best, 520)
			} else if strings.HasPrefix(kw, term) {
				best = max(best, 380)
			} else if strings.Contains(kw, term) {
				best = max(best, 260)
			}
		}
		if strings.Contains(group, term) {
			best = max(best, 220)
		}
		if strings.Contains(desc, term) {
			best = max(best, 160)
		}
		if strings.Contains(id, term) {
			best = max(best, 120)
		}
		if best < 0 {
			return 0, false
		}
		total += best
	}
	return total, true
}

func subseqScore(text, needle string) (int, bool) {
	if needle == "" {
		return 0, true
	}
	score := 0
	ti := 0
	lastMatch := -2
	for _, nr := range needle {
		found := false
		for ti < len(text) {
			tr, sz := utf8.DecodeRuneInString(text[ti:])
			if tr == nr {
				if ti == lastMatch+sz {
					score += 8
				}
				lastMatch = ti
				ti += sz
				found = true
				break
			}
			ti += sz
		}
		if !found {
			return 0, false
		}
	}
	return score, true
}

func firstEnabled(items []Item) int {
	for i, it := range items {
		if !it.Disabled {
			return i
		}
	}
	return -1
}

func clampEnabled(items []Item, idx int) int {
	if idx >= 0 && idx < len(items) && !items[idx].Disabled {
		return idx
	}
	return firstEnabled(items)
}

func stepEnabled(items []Item, current, delta int) int {
	if len(items) == 0 {
		return -1
	}
	if current < 0 || current >= len(items) {
		return firstEnabled(items)
	}
	step := 1
	if delta < 0 {
		step = -1
		delta = -delta
	}
	pos := current
	for moved := 0; moved < delta; moved++ {
		next := pos + step
		for next >= 0 && next < len(items) && items[next].Disabled {
			next += step
		}
		if next < 0 || next >= len(items) {
			break
		}
		pos = next
	}
	return pos
}
