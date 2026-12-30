package command

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"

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

// State 保存命令面板或选择器的查询文本、聚焦请求与键盘高亮状态。
type State struct {
	Query string

	inputHandle  ui.Handle
	focusPending bool
	lastQuery    string
	selected     int
	scroll       ui.ScrollState
	needScroll   bool
}

// Focus 请求在下次构建时聚焦搜索输入框。
func (s *State) Focus() {
	if s == nil {
		return
	}
	s.focusPending = true
}

// Options 配置命令面板的文案、加载/错误态与激活回调。
type Options struct {
	SearchLabel string
	Placeholder string
	LoadingText string
	EmptyText   string
	Error       string
	Loading     bool
	OnActivate  func(id string)
}

type scoredItem struct {
	item  Item
	index int
	score int
}

type displayRow struct {
	isHeader bool
	group    string
	itemIdx  int
	item     Item
}

var cmdSearchSVG = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/></svg>`))

// CommandDialog 渲染带顶部锚定模态对话框外壳的全局命令面板。
func CommandDialog(c *ui.Context, open *bool, state *State, items []Item, opts Options, dialogOpts uikit.DialogOptions) {
	if open == nil || !*open {
		return
	}
	t := c.Theme()
	outerBorder := t.Border.Alpha(0.75)
	if !t.Dark {
		outerBorder = ui.RGBA(0, 0, 0, 0.12)
	}
	ui.DialogBase(c, open, func(backdrop, panel ui.Element) {
		backdrop.Justify(ui.Start).Padding(108, t.Space(4), t.Space(4), t.Space(4)).
			Background(ui.RGBA(0, 0, 0, 0.42))
		panel.Width(620).Height(460).MaxWidthPercent(96).MaxHeightPercent(80).
			Padding(0).Gap(0).Clip().
			Background(t.Background).Border(1, outerBorder).Radius(14).
			Shadow(0, 22, 60, 0, ui.RGBA(0, 0, 0, 0.38))
		if dialogOpts.Label != "" {
			panel.Label(dialogOpts.Label)
		}
		CommandView(c.Key("dialog-command-view"), state, items, opts)
	})
}

// CommandView 渲染可搜索、支持分组与键盘导航的嵌入式命令列表。
func CommandView(c *ui.Context, state *State, items []Item, opts Options) {
	if state == nil {
		return
	}
	t := c.Theme()

	matched := filterAndRank(items, state.Query)
	if state.lastQuery != state.Query {
		state.lastQuery = state.Query
		state.selected = firstEnabled(matched)
		state.scroll.Y = 0
		state.needScroll = false
	} else {
		state.selected = clampEnabled(matched, state.selected)
	}

	var activateID string
	ui.Column(c).Fill().Gap(0).Children(func() {
		// 1. 顶部无边框搜索栏（前置搜索图标 + 大字号输入 + 键盘导航）。
		ui.Row(c.Key("cmd-search-bar")).FillWidth().Padding(t.Space(1), t.Space(4)).Gap(t.Space(2.5)).
			AlignItems(ui.Center).Background(t.Background).Children(func() {
			uikit.Icon(c, cmdSearchSVG).Size(17, 17).TextColor(t.TextMuted).Shrink(0)
			inp := ui.TextInputBase(c.Key("cmd-search-input"), &state.Query).
				Bind(&state.inputHandle).Grow(1).MinWidth(0).
				Padding(t.Space(3.25), 0).FontSize(16).FocusRing(false).
				Role(ui.RoleComboBox).Placeholder(opts.Placeholder)
			if opts.SearchLabel != "" {
				inp.Label(opts.SearchLabel)
			}
			if state.focusPending {
				state.focusPending = false
				state.inputHandle.Focus(c)
			}
			switch {
			case inp.Shortcut(0, ui.KeyDown):
				if next := stepEnabled(matched, state.selected, 1); next >= 0 {
					state.selected = next
					state.needScroll = true
				}
			case inp.Shortcut(0, ui.KeyUp):
				if prev := stepEnabled(matched, state.selected, -1); prev >= 0 {
					state.selected = prev
					state.needScroll = true
				}
			case inp.Shortcut(0, ui.KeyPageDown):
				if next := stepEnabled(matched, state.selected, 8); next >= 0 {
					state.selected = next
					state.needScroll = true
				}
			case inp.Shortcut(0, ui.KeyPageUp):
				if prev := stepEnabled(matched, state.selected, -8); prev >= 0 {
					state.selected = prev
					state.needScroll = true
				}
			case inp.Submitted():
				if state.selected >= 0 && state.selected < len(matched) && !matched[state.selected].Disabled {
					activateID = matched[state.selected].ID
				}
			}
		})
		ui.Box(c).FillWidth().Height(1).Background(t.Border)

		// 2. 错误、加载、空结果状态。
		switch {
		case opts.Error != "":
			ui.Column(c).FillWidth().Grow(1).MinHeight(0).Center().Padding(t.Space(4)).Children(func() {
				uikit.Text(c, opts.Error).FontSize(12.5).TextColor(t.Danger)
			})
			return
		case opts.Loading:
			msg := opts.LoadingText
			if msg == "" {
				msg = "Loading…"
			}
			ui.Column(c).FillWidth().Grow(1).MinHeight(0).Center().Padding(t.Space(4)).Children(func() {
				uikit.Text(c, msg).FontSize(12.5).TextColor(t.TextMuted)
			})
			return
		case len(matched) == 0:
			msg := opts.EmptyText
			if msg == "" {
				msg = "No results"
			}
			ui.Column(c).FillWidth().Grow(1).MinHeight(0).Center().Padding(t.Space(4)).Children(func() {
				uikit.Text(c, msg).FontSize(12.5).TextColor(t.TextMuted)
			})
			return
		}

		// 3. 分组结果列表（仅向选中项同步滚动）。
		rows := buildDisplayRows(matched)
		scroll := ui.Scroll(c.Key("cmd-results")).FillWidth().Grow(1).MinHeight(0).
			TrackScroll(&state.scroll)
		scroll.Children(func() {
			ui.Column(c).FillWidth().Padding(t.Space(1.5), t.Space(2)).Gap(1).Children(func() {
				for _, r := range rows {
					if r.isHeader {
						ui.Row(c.Key("cmd-grp-"+r.group)).FillWidth().
							Padding(t.Space(2), t.Space(2), t.Space(1), t.Space(2)).Children(func() {
							uikit.Text(c, r.group).FontSize(11).Bold().TextColor(t.TextMuted).SingleLine()
						})
						continue
					}
					item := r.item
					idx := r.itemIdx
					active := idx == state.selected && !item.Disabled
					row := ui.Row(c.Key("cmd-item-"+item.ID)).FillWidth().MinHeight(40).
						Padding(t.Space(2), t.Space(2.75)).Gap(t.Space(2.5)).
						AlignItems(ui.Center).Radius(8).
						Role(ui.RoleOption).AccessSelected(active)
					selBg := t.SurfaceHover
					if !t.Dark {
						selBg = ui.RGBA(0, 0, 0, 0.06)
					}
					if item.Disabled {
						row.Disabled(true)
					} else if active {
						row.Background(selBg)
					} else if row.Hovered() {
						row.Background(selBg.Alpha(0.65))
					}
					if active && state.needScroll {
						row.ScrollIntoView()
						state.needScroll = false
					}
					row.Children(func() {
						if item.Icon != nil {
							clr := t.TextMuted
							if active {
								clr = t.Text
							}
							uikit.Icon(c, item.Icon).Size(15, 15).TextColor(clr).Shrink(0)
						}
						ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
							uikit.Text(c, item.Title).FontSize(13.5).TextColor(t.Text).
								SingleLine().Ellipsis("…")
							if item.Description != "" {
								uikit.Text(c, item.Description).FontSize(11.5).TextColor(t.TextMuted).
									SingleLine().Ellipsis("…")
							}
						})
						if item.Shortcut != "" {
							uikit.Text(c, item.Shortcut).FontSize(11.5).
								TextColor(t.TextMuted.Mix(t.Text, 0.18)).
								SingleLine().Shrink(0)
						}
					})
					if !item.Disabled && row.Clicked() {
						state.selected = idx
						activateID = item.ID
					}
				}
			})
		})
	})

	if activateID != "" && opts.OnActivate != nil {
		opts.OnActivate(activateID)
	}
}

func buildDisplayRows(items []Item) []displayRow {
	rows := make([]displayRow, 0, len(items)+8)
	lastGroup := ""
	for i, it := range items {
		if it.Group != "" && it.Group != lastGroup {
			rows = append(rows, displayRow{isHeader: true, group: it.Group})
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
	out := make([]Item, len(scored))
	for i, s := range scored {
		out[i] = s.item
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
			s := 450 - min(idx, 100)
			if idx > 0 {
				prev, _ := utf8.DecodeLastRuneInString(title[:idx])
				if prev == ' ' || prev == '-' || prev == '_' || prev == '/' || prev == ':' {
					s += 100
				}
			}
			best = max(best, s)
		} else if s, ok := subseqScore(title, term); ok {
			best = max(best, 180+s)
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
