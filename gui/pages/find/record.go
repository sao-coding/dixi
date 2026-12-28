package find

import (
	"dixi/locales"
	"slices"
	"time"

	"dixi/gui/app"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/tone"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 整段對話 ----------

// jump 捲到第 i 則並標出來。
func (r *findRecord) jump(i int) {
	r.at.Set(i)
	if r.list != nil && r.list.Valid() {
		r.list.ScrollTo(i, s.Center)
	}
}

// step 是跳到上一個（舊的）或下一個（新的）符合的。
func (r *findRecord) step(d int) (to int, ok bool) {
	at, in := r.at.Get(), r.marks.Get().at
	k, on := slices.BinarySearch(in, at)
	switch {
	case at < 0 && d < 0: // 還沒停在哪一則，從最新的開始
		k = len(in) - 1
	case d < 0:
		k--
	case on:
		k++
	}
	if k < 0 || k >= len(in) {
		return 0, false
	}
	return in[k], true
}

func (f *finding) record(r *findRecord) {
	a, n := f.a, r.N
	ui.Row().Style(s.Height(56), s.NoShrink(true), s.Padding(0, 12, 0, 20), s.Gap(8), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), look.Line).Children(func() {
		ui.Show(func() bool { return r.From != "" || !f.blankNow() && !f.wide() }, func() {
			label := locales.FindBack()
			if r.From != "" {
				label = locales.FindBackWhere()
			}
			look.Tool(label, "arrow-left").Style(s.Margin(0, 0, 0, -8)).OnClick(func() {
				if r.From != "" {
					a.Page.Set(r.From)
					return
				}
				f.rec.Set(nil)
			})
		})
		look.Avatar(r.Kind != tone.InSolo, r.Person, r.Name, 32)
		sub := locales.UiJoin(listOf(say.SourceNames(r.Sources)), say.MsgsRound(n))
		if r.Kind == tone.InGroup && r.Alone < r.N {
			sub = locales.UiJoin(say.Headcount(r.Members), sub)
		}
		if r.Alone == r.N {
			sub = locales.UiJoin(sub, locales.FindOnlyYou())
		}
		switch {
		case r.Private:
			sub = locales.UiJoin(locales.UiJoin(sub, locales.FindPrivate()), locales.FindNotCounted())
		case r.Off:
			sub = locales.UiJoin(sub, locales.FindNotCounted())
		}
		look.Heading(say.ThreadName(r.Thread), func() string { return sub })
		ui.Show(func() bool { return len(r.marks.Get().at) > 0 }, func() {
			ui.Text(func() string {
				in := r.marks.Get().at
				if k, ok := slices.BinarySearch(in, r.at.Get()); ok {
					return say.Commas(float64(k+1)) + " / " + say.Commas(float64(len(in)))
				}
				return locales.FindMatches(len(in), say.Commas(float64(len(in))))
			}).Style(look.Muted, s.FontSize(13), s.NoShrink(true), s.FontFeatures("tnum"), s.Margin(0, 2, 0, 0))
			go1 := func(d int) func() {
				return func() {
					if i, ok := r.step(d); ok {
						r.jump(i)
					}
				}
			}
			end := func(d int) func() bool { return func() bool { _, ok := r.step(d); return !ok } }
			look.Tool(locales.FindPrev(), "chevron-up").Disabled(end(-1)).Style(s.Disabled(s.Opacity(0.35))).OnClick(go1(-1))
			look.Tool(locales.FindNext(), "chevron-down").Disabled(end(1)).Style(s.Disabled(s.Opacity(0.35)), s.Margin(0, 0, 0, -6)).OnClick(go1(1))
			ui.Shortcut(ui.Shift, ui.KeyF3, go1(-1))
			ui.Shortcut(0, ui.KeyF3, go1(1))
		})
		open := ui.NewSignal(false)
		ui.Popover(look.Tool(locales.FindJump(), "calendar").OnClick(func() { open.Set(!open.Peek()) }), open, func(p ui.Element) {
			p.Label(locales.FindJump()).Style(s.Width(324), s.Padding(14), s.Gap(12), s.Radius(12), s.Background(s.Palette.Background))
			ui.Row().Style(s.Gap(6)).Children(func() {
				look.PickChip(locales.FindOldest(), func() bool { return false }, func() { open.Set(false); r.list.ScrollTo(0, s.Start) })
				look.PickChip(locales.FindLatest(), func() bool { return false }, func() { open.Set(false); r.list.ScrollToEnd() })
			})
			seen := 0
			if r.list.Valid() {
				seen, _ = r.list.Visible()
			}
			at := ui.NewSignal(time.UnixMilli(r.Thread.Hit(min(max(seen, 0), n-1)).T))
			f.a.Neutral(func() {
				ui.Calendar(at).Browse().OnChoose(func(d time.Time) {
					open.Set(false)
					r.list.ScrollTo(r.Near(app.NextDay(d.AddDate(0, 0, -1)).UnixMilli(), ""), s.Start)
				}).Label(locales.FindWhichDay())
			})
		}, ui.Placement{Align: s.End})
	})
	if r.Alone > 0 {
		ui.Text(aloneTalk(r.Thread)).Style(look.Muted, s.FontSize(13), s.LineHeight(1.5), s.Padding(9, 20), s.Background(look.Side), s.NoShrink(true))
	}
	all := make([]int, n)
	for i := range all {
		all[i] = i
	}
	r.list = ui.List(all, func(i int) int { return i }, func(i int, _ ui.ListRow) { f.line(r, i) }).EstimatedRowHeight(46).Label(locales.FindWholeChat(r.Name))
	r.list.Style(look.Rest)
	a.C.After(30*look.Ms, func() {
		switch {
		case !r.list.Valid():
		case r.Top > 0:
			r.list.ScrollTo(min(r.Top, n-1), s.Start)
		case r.at.Peek() >= 0:
			r.list.ScrollTo(r.at.Peek(), s.Center)
		default:
			r.list.ScrollToEnd()
		}
	})
}

// aloneTalk 說明這段對話為什麼只看得到你。
func aloneTalk(t *tone.Thread) string {
	if t.Alone == t.N {
		return locales.FindAloneAll()
	}
	return locales.FindAlonePart(say.MsgsRound(t.Alone))
}

// line 是整段對話裡的一則。隔了一小時以上，或換了平台，上面會寫時間。
func (f *finding) line(r *findRecord, i int) {
	x, fresh, near := r.Said(i), true, false
	from := ""
	if i == 0 && x.Lone && r.Alone < r.N {
		from = locales.FindOnlyYou()
	}
	if i > 0 {
		p := r.Said(i - 1)
		moved := p.Source != x.Source || p.Lone != x.Lone
		fresh = moved || x.T-p.T > 3600e3
		near = !fresh && p.Me == x.Me && p.Who == x.Who
		switch {
		case p.Source != x.Source:
			from = say.SourceName(x.Source)
		case moved && x.Lone:
			from = locales.FindFromAlone()
		case moved:
			from = locales.FindFromBoth()
		}
	}
	on := func() bool { return r.at.Get() == i }
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		if fresh {
			when := say.When(x.T)
			if from != "" {
				when = locales.UiJoin(when, from)
			}
			ui.Text(when).Style(s.Width(s.Fill), s.TextAlign(s.Center), look.Muted, look.Tiny, s.Padding(20, 12, 10, 12))
		}
		if !near && !x.Me && r.Kind != tone.InSolo {
			ui.Text(x.Who).Style(s.Width(s.Fill), look.One, look.Muted, look.Tiny, s.Padding(6, 32, 2, 32))
		}
		gap := float32(3)
		if near {
			gap = 1
		}
		row := ui.Row().Group().Style(s.Width(s.Fill), s.Padding(gap, 20), s.Gap(8), s.Align(s.Center), s.When(x.Me, s.Reverse(true)), s.When(on, s.Of(s.Background(look.OnC), s.Padding(8, 20))))
		row.ContextMenu(func(m *ui.Menu) { f.menu(m, x) })
		row.Children(func() {
			attr, hit := s.Of(look.Bub, s.MinWidth(0)), hitText
			if x.Me {
				attr, hit = s.Of(look.BubMe, s.MinWidth(0)), s.Of(s.Background(s.RGBA(255, 255, 255, 0.32)), s.Radius(3), look.Bold)
			} else {
				attr = s.Of(attr, s.When(on, s.Background(s.Palette.Background)))
			}
			ui.Column().Style(s.MinWidth(0), s.Gap(1), s.When(x.Me, s.Align(s.End))).Children(func() {
				ui.RichText(func() {
					if x.What != "" {
						t := locales.FindTag(say.NameOf(x.What))
						if x.Text != "" {
							t += " "
						}
						ui.Text(t).Style(s.Opacity(0.75))
					}
					ui.Spans(func() []ui.Span { return spansOf(r.marks.Get().find.Mark(x.Text), hit) })
				}).Style(attr, s.When(x.Skipped, s.Opacity(0.6)))
				if x.Skipped {
					ui.Text(locales.FindNotCounted()).Style(look.Muted, look.Tiny, s.Padding(0, 13))
				}
			})
			// 滑過去或標出來的才看得到，位置先留著，版面不會跳
			ui.Row().Style(s.Gap(0), s.Align(s.Center), s.NoShrink(true), s.Opacity(0), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)), s.When(on, s.Opacity(1)), s.When(x.Me, s.Reverse(true))).Children(func() {
				ui.Text(say.Clock(time.UnixMilli(x.T))).Style(look.Muted, look.Tiny, s.FontFeatures("tnum"), s.Margin(0, 4))
				if x.Text != "" {
					look.Tool(locales.UiCopy(), "copy").Label(locales.FindCopyText(x.Text)).Style(s.Width(28), s.Height(28)).OnClick(func() { f.copy(x) })
				}
				if f.canMute(x) {
					look.Tool(locales.FindSkip(), "ban").Label(locales.FindSkipText(x.Text)).Style(s.Width(28), s.Height(28)).OnClick(func() { f.a.OpenMute(x.Gist()) })
				}
			})
		})
		if i == r.N-1 {
			ui.Box().Style(s.Height(20))
		}
	})
}
