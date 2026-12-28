package habits

import (
	"fmt"
	"slices"
	"time"

	"dixi/gui/app"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 做人格時略過了什麼，還有哪幾週可以選擇不用。都不強迫看，沒東西就整塊不出現。

// 差很多的那幾週，internal/tone 說的原因。
var _ = say.Hear(
	say.As("訊息量是平常的 %s 倍", func(v []string) string { return locales.WeeksVolume(v[0]) }),
	say.As("驚嘆號多 %s 倍", func(v []string) string { return locales.WeeksMore(say.NameIn("驚嘆號"), v[0]) }),
	say.As("問號多 %s 倍", func(v []string) string { return locales.WeeksMore(say.NameIn("問號"), v[0]) }),
	say.As("驚嘆號比平常多很多", func([]string) string { return locales.WeeksFarMore(say.NameIn("驚嘆號")) }),
	say.As("問號比平常多很多", func([]string) string { return locales.WeeksFarMore(say.NameIn("問號")) }),
	say.As("驚嘆號比平常少很多", func([]string) string { return locales.WeeksFarFewer(say.NameIn("驚嘆號")) }),
	say.As("問號比平常少很多", func([]string) string { return locales.WeeksFarFewer(say.NameIn("問號")) }),
	say.As("比平常常連發", say.Just(locales.WeeksBurstMore)),
	say.As("比平常少連發", say.Just(locales.WeeksBurstLess)),
	say.As("句子變長（%.0f 字，平常 %.0f 字）", func(v []string) string { return locales.WeeksLonger(v[0], v[1]) }),
	say.As("句子變短（%.0f 字，平常 %.0f 字）", func(v []string) string { return locales.WeeksShorter(v[0], v[1]) }),
)

func listOf(parts []string) (out string) {
	for i, p := range parts {
		if i == 0 {
			out = p
		} else {
			out = locales.WeeksList(out, p)
		}
	}
	return out
}

func moodNote(m tone.Mood) string {
	var parts []string
	for _, h := range m.How {
		parts = append(parts, say.Ours(h))
	}
	return listOf(parts)
}

func personaBlock(a *app.App, r *tone.Result) {
	if r == nil {
		return
	}
	p := r.Persona
	var left, back []string
	for _, x := range p.Back { // 紀錄太少、算回來的就不能再說沒算
		back = append(back, map[string]func() string{chat.Partner: locales.WeeksPartner, chat.Work: locales.WeeksWork, tone.ForeignTalk: locales.WeeksForeign}[x]())
	}
	if p.Partner > 0 && !slices.Contains(p.Back, chat.Partner) {
		if a.Settings.Peek().PartnerVoice {
			left = append(left, locales.WeeksPartnerVoice())
		} else {
			left = append(left, locales.WeeksPartnerCount(p.Partner, fmt.Sprint(p.Partner)))
		}
	}
	if p.Foreign > 0 && !slices.Contains(p.Back, tone.ForeignTalk) {
		left = append(left, locales.WeeksForeignCount(p.Foreign, fmt.Sprint(p.Foreign)))
	}
	if p.Pasted == 0 && len(p.Moods) == 0 && len(left) == 0 && len(back) == 0 {
		return
	}
	ui.Column().Style(s.Gap(24), s.Width(s.Fill)).Children(func() {
		if len(back) > 0 {
			look.Para(locales.WeeksBack(listOf(back))).Style(look.Muted)
		}
		if p.Pasted > 0 || len(left) > 0 {
			ui.Column().Children(func() {
				charts.Section(locales.WeeksLeftOut(), locales.WeeksStillSeen())
				for _, x := range left {
					ui.Row().Style(s.Height(40), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() { ui.Text(x) })
				}
				if p.Pasted > 0 {
					ui.Row().Style(s.Height(46), s.Gap(12), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
						ui.Text(locales.WeeksSkipped(p.Pasted, say.Thousands(p.Pasted))).Style(look.Rest, look.One)
						look.Act(look.Small(look.Plain), locales.WeeksView(), "").Label(locales.WeeksViewSkipped()).OnClick(func() { openPasted(a) })
					})
				}
			})
		}
		if len(p.Moods) > 0 {
			moodRows(a, p.Moods)
		}
	})
}

// weekSpan 是「2025/3/3 到 3/9」。
func weekSpan(from int64) string {
	a := time.UnixMilli(from)
	b := a.AddDate(0, 0, 6)
	end := say.Md(b)
	if a.Year() != b.Year() {
		end = say.Ymd(b)
	}
	return locales.WeeksSpan(say.Ymd(a), end)
}

func moodRows(a *app.App, ms []tone.Mood) {
	ui.Column().Children(func() {
		charts.Section(locales.WeeksOddTitle(), locales.WeeksOddSub())
		for _, m := range ms {
			on := ui.NewSignal(a.Settings.Peek().SkipWeeks[m.Week])
			name := weekSpan(m.From)
			ui.Row().Style(s.Padding(10, 0), s.Gap(16), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
				ui.Column().Style(look.Rest, s.Gap(1)).Children(func() {
					ui.Text(name).Style(s.FontFeatures("tnum"), s.FontWeight(s.Medium), look.One)
					ui.Text(moodNote(m)).Style(look.Muted, s.FontSize(13), s.LineHeight(1.5))
				})
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					ui.Text(locales.WeeksSkip()).Style(look.Muted, look.Tiny)
					ui.Switch(on, "").Label(locales.WeeksSkipLabel(name)).OnChange(func() {
						skip := on.Peek()
						a.Recount(func() error { return a.Core.SetSkipWeek(m.Week, skip) })
					})
				})
			})
		}
	})
}

// ---------- 被當成貼上的訊息 ----------

func openPasted(a *app.App) {
	x := &app.Pasting{List: ui.NewSignalFunc[[]tone.PastedMsg](nil, nil), Loading: ui.NewSignal(true)}
	a.Pasted.Set(x)
	st := a.State.Peek()
	go func() {
		list, err := a.Core.Pasted(st)
		a.Post(func() {
			x.Loading.Set(false)
			x.List.Set(list)
			if err != nil {
				a.Err.Set(say.Err(err))
				a.Pasted.Set(nil)
			}
		})
	}()
}

// setTyped 把一則放回去，或改回略過。
func setTyped(a *app.App, x *app.Pasting, key string, typed bool) {
	x.List.Update(func(ms []tone.PastedMsg) []tone.PastedMsg {
		ms = slices.Clone(ms)
		for i := range ms {
			if ms[i].Key == key {
				ms[i].Typed = typed
			}
		}
		return ms
	})
	a.Recount(func() error { return a.Core.SetTyped(key, typed) })
}

func PastedDialog(a *app.App) {
	ui.DialogFor(a.Pasted, func(x *app.Pasting, panel ui.Element) {
		panel.Label(locales.WeeksLong()).Style(look.Pop, s.Padding(22), s.Gap(14), s.Radius(16), s.Width(640), s.MaxWidth(640), s.Height(620), look.Low)
		ui.Row().Style(s.Align(s.Start), s.Gap(10), s.NoShrink(true)).Children(func() {
			ui.Column().Style(look.Rest, s.Gap(2)).Children(func() {
				ui.Text(locales.WeeksLong()).Style(look.H1, s.FontSize(18))
				ui.Text(locales.WeeksLongSub()).Style(look.Muted, s.FontSize(13))
			})
			look.Tool(locales.WeeksClose(), "x").OnClick(func() { a.Pasted.Set(nil) })
		})
		ui.Show(func() bool { return len(x.List.Get()) == 0 }, func() {
			ui.Column().Style(look.Rest, s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(func() string {
					if x.Loading.Get() {
						return locales.WeeksFinding()
					}
					return locales.WeeksNone()
				}).Style(look.Muted)
			})
		}, func() {
			key := func(m tone.PastedMsg) string { return fmt.Sprint(m.Key, m.Typed) }
			ui.List(x.List, key, func(m tone.PastedMsg, _ ui.ListRow) {
				ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(14, 4), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
					ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
						line := locales.WeeksWith
						switch {
						case m.Fwd && m.Typed:
							line = locales.WeeksForwardedBack
						case m.Fwd:
							line = locales.WeeksForwarded
						case m.Typed:
							line = locales.WeeksPutBack
						}
						what := line(m.With, say.Day(m.T))
						ui.Text(what).Style(look.Rest, look.Muted, look.Tiny, look.One)
						label := locales.WeeksMine()
						if m.Typed {
							label = locales.WeeksSkipAgain()
						}
						look.Act(look.Small(look.Plain), label, "").OnClick(func() { setTyped(a, x, m.Key, !m.Typed) })
					})
					ui.Text(m.Text).Style(s.MaxLines(4), s.LineHeight(1.6), s.When(!m.Typed, look.Muted))
				})
			}).EstimatedRowHeight(150).Style(look.Rest)
		})
	})
}
