package find

import (
	"dixi/locales"

	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/tone"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 結果 ----------

// idle 是還沒打字的樣子。
func (f *finding) idle() {
	ui.Column().Style(look.Fill, s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Padding(24, 24, 60, 24)).Children(func() {
		look.Icon("search", 30).Style(look.Muted, s.Margin(0, 0, 10, 0))
		ui.Text(locales.FindStart()).Style(look.H1)
		ui.Text(locales.FindStartAll()).Style(look.Muted, s.TextAlign(s.Center))
		ui.Text(locales.FindStartPick()).Style(look.Muted, s.TextAlign(s.Center))
		ui.Text(locales.FindLocal()).Style(look.Muted, look.Tiny, s.Margin(10, 0, 0, 0))
	})
}

func (f *finding) results() {
	ui.Row().Style(s.Height(44), s.NoShrink(true), s.Padding(0, 10, 0, 20), s.Gap(4), s.Align(s.Center)).Children(func() {
		ui.Text(func() string {
			g := f.got.Get()
			switch {
			case f.slow.Get() || g == nil:
				return locales.FindSearching()
			case g.err != "":
				return locales.FindCannot()
			case len(g.Hits) == 0:
				return locales.FindNothing()
			}
			return locales.FindFound(len(g.Hits), say.Commas(float64(len(g.Hits))))
		}).Style(look.Rest, look.One, look.Bold)
		ui.Show(func() bool { return f.Filtered() }, func() { look.Act(look.Small(look.Ghost), locales.FindClear(), "").OnClick(f.Clear) })
		ui.Show(func() bool { g := f.got.Get(); return g != nil && len(g.Hits) > 1 }, func() {
			ui.ButtonBase().Label(locales.FindSort()).Style(look.Small(look.Ghost)).OnClick(func() { f.Old.Set(!f.Old.Peek()) }).Children(func() {
				ui.Text(func() string {
					return map[bool]string{true: locales.FindOldFirst(), false: locales.FindNewFirst()}[f.Old.Get()]
				})
				ui.Show(f.Old.Get, func() { look.Icon("chevron-up", 14) }, func() { look.Icon("chevron-down", 14) })
			})
		})
	})
	f.privateNote()
	ui.DynamicOn(f.got.Get, func(g *findSet) {
		switch {
		case g == nil:
			ui.Show(f.slow.Get, func() {
				look.Para(locales.FindFirstRead()).Style(look.Muted, s.Padding(4, 20))
			})
			return
		case g.err != "":
			look.Para(g.err).Style(s.Padding(4, 20), s.TextColor(s.Palette.Danger))
			return
		case len(g.Hits) == 0:
			ui.Show(func() bool { return f.Filtered() }, func() {
				look.Para(locales.FindNoneFiltered()).Style(look.Muted, s.Padding(4, 20))
			}, func() {
				look.Para(locales.FindNone()).Style(look.Muted, s.Padding(4, 20))
			})
			return
		}
		order := make([]int, len(g.Hits))
		for i := range order {
			if order[i] = i; !g.old {
				order[i] = len(order) - 1 - i
			}
		}
		list := ui.List(order, func(i int) int { return i }, func(i int, _ ui.ListRow) { f.row(g, i) }).EstimatedRowHeight(84).RowStyle(s.Padding(0, 8)).Label(locales.FindResults())
		list.Style(look.Rest)
		if r := f.last; r != nil { // 從對話回來，停在剛剛點的那一則
			if i := g.Place(*r); i >= 0 {
				f.a.C.After(30*look.Ms, func() {
					if list.Valid() {
						list.ScrollTo(order[i], s.Center)
					}
				})
			}
		}
	})
}

func (f *finding) privateNote() {
	ui.Show(func() bool { g := f.got.Get(); return g != nil && g.err == "" && (g.Private > 0 || f.private.Get()) }, func() {
		ui.Row().Style(s.Padding(0, 10, 6, 20), s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.Text(func() string {
				if g := f.got.Get(); g != nil && !f.private.Get() {
					return locales.FindPrivateSkipped(g.Private)
				}
				return locales.FindPrivateIn()
			}).Style(look.Rest, look.One, look.Muted, look.Tiny)
			ui.ButtonBase().Style(look.Small(look.Ghost), s.Height(26)).OnClick(func() {
				on := !f.private.Peek()
				if r := f.rec.Peek(); r != nil && r.Private && !on {
					f.rec.Set(nil)
				}
				f.private.Set(on)
			}).Children(func() {
				ui.Text(func() string {
					return map[bool]string{true: locales.FindLeaveOut(), false: locales.FindInclude()}[f.private.Get()]
				})
			})
		})
	})
}

var hitText = s.Of(s.Background(s.LightDark(s.RGBA(23, 23, 26, 0.13), s.RGBA(236, 236, 239, 0.24))), s.Radius(3), look.Bold)

func spansOf(ss []tone.Span, on s.Attr) []ui.Span {
	out := make([]ui.Span, len(ss))
	for i, x := range ss {
		if out[i].Text = x.Text; x.On {
			out[i].Style = on
		}
	}
	return out
}

// row 是找到的一則。
func (f *finding) row(g *findSet, i int) {
	x, t, h := g.Said(i), g.At(i), g.Hits[i]
	name := say.ThreadName(&t)
	who := x.Who
	if x.Me {
		who = locales.NameYou()
	} else if rs := []rune(who); len(rs) > 8 {
		who = string(rs[:8]) + "…"
	}
	open := func() bool {
		r := f.rec.Get()
		if r == nil {
			return false
		}
		k := r.at.Get()
		return k >= 0 && r.Thread.Hit(k) == h
	}
	el := ui.Row().Role(ui.RoleButton).Focusable().Label(locales.UiJoin(locales.UiJoin(name, who), say.Stamp(x.T))).Style(s.Width(s.Fill), s.Padding(11, 12), s.Gap(11), s.Align(s.Start), s.Radius(10), s.Hover(s.Background(look.Hover)), look.Press, s.When(open, s.Background(look.Pick), s.Hover(s.Background(look.Pick)))).
		OnClick(func() { f.last = &h; f.openHit(g, i) })
	el.ContextMenu(func(m *ui.Menu) { f.menu(m, x) })
	el.Children(func() {
		look.Avatar(t.Kind != tone.InSolo, t.Person, t.Name, 36)
		ui.Column().Style(look.Rest, s.Gap(1)).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(name).Style(look.Rest, look.One, s.FontWeight(s.Medium))
				ui.Text(say.Stamp(x.T)).Style(look.Muted, look.Tiny, s.NoShrink(true), s.FontFeatures("tnum"))
			})
			ui.RichText(func() {
				ui.Text(locales.FindWhoSaid(who)).Style(look.Muted, s.When(x.Me, s.Of(s.TextColor(look.MeText), s.FontWeight(s.Medium))))
				if x.What != "" {
					ui.Text(locales.FindTag(say.NameOf(x.What))).Style(look.Muted)
				}
				ui.Spans(spansOf(g.mark.Snippet(x.Text, 58), hitText))
			}).Style(s.Width(s.Fill), s.FontSize(14), s.LineHeight(1.55), s.MaxLines(3))
			if x.Skipped || t.Off || t.Private {
				ui.Text(locales.FindNotCounted()).Style(look.Muted, look.Tiny)
			}
		})
	})
}

// menu 是在一則訊息上按右鍵。
func (f *finding) menu(m *ui.Menu, x tone.Said) {
	if x.Text != "" {
		m.Item(locales.UiCopy()).OnClick(func() { f.copy(x) })
	}
	if f.canMute(x) {
		m.Item(locales.FindSkip()).OnClick(func() { f.a.OpenMute(x.Gist()) })
	}
}

func (f *finding) copy(x tone.Said) {
	f.a.C.WriteClipboard(x.Text)
	f.a.Say(locales.FindCopiedOne())
}

func (f *finding) canMute(x tone.Said) bool { return x.Text != "" && x.What == "" && !x.Skipped }
