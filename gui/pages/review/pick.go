package review

import (
	"slices"
	"strings"
	"time"

	"dixi/gui/app"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 月份與範圍選擇 Popover ----------

func monthPickPopover(a *app.App, p ui.Element, open *ui.Signal[bool]) {
	b := a.Annual
	yms := b.Yms.Peek()
	curYM := b.WantYM.Peek()
	if curYM == 0 && len(yms) > 0 {
		curYM = yms[0]
	}
	curY, _ := tone.SplitYM(curYM)
	var years []int
	for _, ym := range yms {
		y, _ := tone.SplitYM(ym)
		if !slices.Contains(years, y) {
			years = append(years, y)
		}
	}
	if curY == 0 && len(years) > 0 {
		curY = years[0]
	}
	viewYear := ui.NewSignal(curY)
	p.Label(locales.ReviewPickWhichMonth()).Style(s.Width(288), s.Padding(14), s.Gap(12), s.Radius(12), s.Background(s.Palette.Background), look.Low)

	hasYear := func(y int) bool { return slices.Contains(years, y) }
	nextYear := func(d int) (int, bool) {
		i := slices.Index(years, viewYear.Get()) - d
		if i < 0 || i >= len(years) {
			return 0, false
		}
		return years[i], true
	}

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
		look.Tool(locales.ReviewPrevYear(), "arrow-left").Disabled(func() bool { _, ok := nextYear(-1); return !ok }).Style(s.Disabled(s.Opacity(0.3))).OnClick(func() {
			if y, ok := nextYear(-1); ok {
				viewYear.Set(y)
			}
		})
		ui.Text(func() string {
			y := viewYear.Get()
			if y == 0 || !hasYear(y) {
				return locales.ReviewNoRecord()
			}
			return say.YearText(y)
		}).Style(look.Bold, s.FontSize(15), s.FontFeatures("tnum"))
		look.Tool(locales.ReviewNextYear(), "arrow-right").Disabled(func() bool { _, ok := nextYear(1); return !ok }).Style(s.Disabled(s.Opacity(0.3))).OnClick(func() {
			if y, ok := nextYear(1); ok {
				viewYear.Set(y)
			}
		})
	})

	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		for row := range 3 {
			ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				for col := range 4 {
					m := row*4 + col + 1
					ym := func() int { return tone.YM(viewYear.Get(), m) }
					has := func() bool { return slices.Contains(b.Yms.Get(), ym()) }
					picked := func() bool { return has() && ym() == b.WantYM.Get() }
					month := func(y int) time.Time { return time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.Local) }
					ui.ButtonBase().Label(say.MonthYear(month(viewYear.Peek()))).
						Disabled(func() bool { return !has() }).
						Style(look.Rest, s.Basis(0), s.Height(34), s.Radius(8), s.Align(s.Center), s.Justify(s.Center),
							s.FontSize(13), s.FontFeatures("tnum"), s.Background(look.Them), s.TextColor(s.Palette.Text), look.Press,
							s.Hover(s.Background(look.OnC)),
							s.Disabled(s.Of(s.Background(s.Transparent), look.Muted, s.Opacity(0.32))),
							s.When(picked, s.Of(s.Background(s.Palette.Text), s.TextColor(s.Palette.Background), look.Bold, s.Hover(s.Background(s.Palette.Text))))).
						OnClick(func() {
							v := ym()
							open.Set(false)
							goMonth(a, v)
						}).Children(func() {
						ui.Text(say.MonthName(month(2000))).Style(s.NoWrap(true))
					})
				}
			})
		}
	})
}

func scopePickPopover(a *app.App, p ui.Element, open *ui.Signal[bool]) {
	b := a.Annual
	p.Label(locales.ReviewScopeLabel()).Style(s.Width(340), s.Height(420), s.MaxHeight(s.Percent(72)), s.Padding(0), s.Radius(12), s.Background(s.Palette.Background), s.Gap(0), look.Low)
	q := ui.NewSignal("")
	kind := ui.NewSignal("") // "", "source", "room", "solo"

	ui.Column().Style(s.Padding(12, 12, 10, 12), s.Gap(10), s.NoShrink(true), s.BorderWidth(0, 0, 1, 0), look.Line).Children(func() {
		ui.SearchField(q).Placeholder(locales.ReviewSearchPlaceholder()).Label(locales.ReviewSearchLabel()).Style(s.Width(s.Fill), s.Background(look.Them), s.BorderWidth(0), s.Radius(8)).Focus()
		ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
			for _, tab := range []struct {
				id, label string
			}{
				{"", locales.ReviewTabAll()},
				{"source", locales.ReviewTabApps()},
				{"room", locales.ReviewTabRooms()},
				{"solo", locales.ReviewTabSolo()},
			} {
				has := func() bool {
					if tab.id == "" {
						return true
					}
					opts := b.Scopes.Get()
					switch tab.id {
					case "source":
						n := 0
						for _, o := range opts {
							if o.Kind == "source" {
								n++
							}
						}
						return n > 1
					case "room":
						return slices.ContainsFunc(opts, func(o tone.ScopeOption) bool {
							return o.Kind == "group" || o.Kind == "server" || o.Kind == "channel"
						})
					case "solo":
						return slices.ContainsFunc(opts, func(o tone.ScopeOption) bool { return o.Kind == "solo" })
					}
					return false
				}
				ui.Show(has, func() {
					look.PickChip(tab.label, func() bool { return kind.Get() == tab.id }, func() { kind.Set(tab.id) })
				})
			}
		})
	})

	type scopeRow struct {
		key string
		tone.ScopeOption
	}
	list := func() []scopeRow {
		opts := b.Scopes.Get()
		query := strings.ToLower(strings.TrimSpace(q.Get()))
		k := kind.Get()
		var out []scopeRow
		if k == "" && (query == "" || strings.Contains("全部所有對話", query) || strings.Contains(strings.ToLower(locales.ReviewAllChats()), query)) {
			out = append(out, scopeRow{
				key:         "all",
				ScopeOption: tone.ScopeOption{Name: locales.ReviewAllChats(), Sub: locales.ReviewEverything()},
			})
		}
		srcCount := 0
		for _, o := range opts {
			if o.Kind == "source" {
				srcCount++
			}
		}
		for _, o := range opts {
			if o.Kind == "source" && srcCount <= 1 {
				continue
			}
			switch k {
			case "source":
				if o.Kind != "source" {
					continue
				}
			case "room":
				if o.Kind != "group" && o.Kind != "server" && o.Kind != "channel" {
					continue
				}
			case "solo":
				if o.Kind != "solo" {
					continue
				}
			}
			if query != "" {
				hay := strings.ToLower(o.Name + " " + o.Sub + " " + o.Channel + " " + o.Folder + " " + scopeTitle(o.Scope, o.Name, o.Kind) + " " + scopeSub(o))
				if !strings.Contains(hay, query) {
					continue
				}
			}
			out = append(out, scopeRow{key: o.Scope.Key(), ScopeOption: o})
		}
		return out
	}

	ui.List(list, func(r scopeRow) string { return r.key }, func(r scopeRow, _ ui.ListRow) {
		picked := func() bool { return b.Scope.Get() == r.Scope }
		ui.Row().Role(ui.RoleButton).Focusable().Label(scopeTitle(r.Scope, r.Name, r.Kind)).
			Style(s.Width(s.Fill), s.Height(50), s.Padding(0, 10), s.Gap(11), s.Align(s.Center), s.Radius(9),
				s.Hover(s.Background(look.Hover)), look.Press, s.When(picked, s.Background(look.OnC))).
			OnClick(func() {
				open.Set(false)
				setScope(a, r.Scope)
			}).Children(func() {
			title := scopeTitle(r.Scope, r.Name, r.Kind)
			switch r.Kind {
			case "":
				ui.Box().Style(s.Width(32), s.Height(32), s.Radius(16), s.Background(look.Them), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					look.Icon("calendar", 16).Style(look.Muted)
				})
			case "source":
				ui.Box().Style(s.Width(32), s.Height(32), s.Radius(10), s.Background(look.Them), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					look.Icon("message-circle", 16).Style(look.Muted)
				})
			case "channel":
				title = "#" + r.Channel
				ui.Box().Style(s.Width(32), s.NoShrink(true), s.Align(s.End)).Children(func() {
					look.Icon(say.ChanIcon(r.Type), 16).Style(look.Muted)
				})
			default:
				look.Avatar(r.Kind != "solo", r.Scope.Person, r.Name, 32)
			}
			ui.Column().Style(look.Rest, s.Gap(0)).Children(func() {
				ui.Text(title).Style(look.One, s.FontWeight(s.Medium))
				sub := scopeSub(r.ScopeOption)
				if r.Mine > 0 {
					sub = locales.ReviewScopeMine(sub, say.Msgs(r.Mine))
				}
				ui.Text(sub).Style(look.One, look.Muted, look.Tiny)
			})
		})
	}).EstimatedRowHeight(50).RowStyle(s.Padding(0, 6)).Style(look.Rest, s.Padding(6, 0)).Children(func() {
		ui.Text(locales.ReviewNoMatch()).Style(look.Muted, s.Padding(16, 12))
	})
}

// scopeSub 是範圍底下那行說明。internal/ 給的是中文，這裡照種類和平台重寫成介面語言。
func scopeSub(o tone.ScopeOption) string {
	var kind string
	switch o.Kind {
	case "source":
		return say.NameOf("整個平台")
	case "server":
		return say.NameOf("Discord 伺服器")
	case "solo":
		kind = say.NameOf("一對一")
	case "group":
		kind = say.NameOf("群組")
	case "channel":
		if o.Folder != "" {
			return o.Folder
		}
		return say.NameOf("頻道")
	default:
		return o.Sub
	}
	if len(o.Sources) == 0 {
		return kind
	}
	apps := make([]string, len(o.Sources))
	for i, x := range o.Sources {
		apps[i] = say.SourceName(x)
	}
	return kind + " · " + joinAll(apps, locales.ReviewList)
}
