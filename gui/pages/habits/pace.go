package habits

import (
	"fmt"
	"strings"

	"dixi/gui/app"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/pages/people"
	"dixi/gui/say"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 節奏頁：跟大家或跟某個人比 ----------

const paceMost = 40 // 選單最多列幾個人

// paceBlock 是「說話習慣」裡的對照。選「所有人」是跟你一對一的人各算一次再平均。
func paceBlock(a *app.App, r *tone.Result) {
	st := r.Stats
	if st.Friends == 0 || a.Kind.Peek() == tone.Rooms {
		return
	}
	people := map[string]tone.Person{}
	ids := []string{""}
	for _, p := range st.People { // 已經照你傳的則數排好
		if !p.Room && !p.OnlyMe() && p.Theirs >= charts.MinTheirs && len(ids) <= paceMost {
			people[p.ID] = p
			ids = append(ids, p.ID)
		}
	}
	at := ui.NewSignal("")
	ui.DynamicOn(at.Get, func(id string) {
		me, them, other, title, sub := st.Rhythm[0], st.Rhythm[1], locales.PaceAll(), "", ""
		if p, ok := people[id]; ok {
			me, them = charts.PacePair(&p)
			other = locales.NameThem()
			sub = locales.PaceOnlyBetween(say.Brief(p.Name))
		} else {
			sub = locales.PaceDotsAll(strings.TrimSpace(say.Thousands(st.Friends)))
		}
		rows := charts.PaceRows(me, them)
		title = charts.ClueText(charts.PaceClues(rows), other, locales.PaceSame(say.NameIn(other)))
		ui.Column().Children(func() {
			ui.Row().Style(s.Gap(16), s.Align(s.Start)).Children(func() {
				ui.Box().Style(look.Rest).Children(func() { charts.Section(title, sub) })
				if len(ids) > 1 {
					ui.SelectNamed(at, ids, func(id string) string {
						if id == "" {
							return locales.PaceVsAll()
						}
						return locales.PaceVsOne(say.Brief(people[id].Name))
					}).Label(locales.PaceVsPick()).Style(s.Width(190), s.NoShrink(true))
				}
			})
			ui.Row().Style(s.Padding(0, 0, 8, 0), s.Justify(s.End)).Children(func() { charts.Legend(locales.NameYou(), other) })
			charts.PaceChart(rows, other)
		})
	})
}

// ---------- 你講長一點的事時怎麼寫 ----------

func longBlock(a *app.App, r *tone.Result) {
	l := r.Stats.Long
	if l.Texts == 0 {
		return
	}
	var w *tone.Writing
	if a.Kind.Peek() == "" {
		w = &r.Writing
	}
	ui.Column().Children(func() {
		charts.Section(say.LongTitle(l, w), locales.ToneLongSub(fmt.Sprint(tone.LongChars), l.N, say.Thousands(l.N)))
		// 比例的尺固定到 100%，6% 才不會畫成滿的
		bar := func(name, what string, v float64) {
			charts.Metric(name, what, func(k *ui.Animated) {
				charts.Lane(true, say.Num(v)+"%", func() {
					ui.Box().Style(s.Width(s.Fill), s.Height(10), s.Radius(3), s.Background(look.Them)).Children(func() {
						ui.Box().Style(s.Width(s.Percent(charts.BarAt(v, 100))), s.Height(10), s.Radius(3), s.Background(look.Me), look.Reach(k, 0, 1, 0))
					})
				})
				charts.Ruler([]charts.Mark{{At: 0, Text: "0"}, {At: 0.5, Text: "50%"}, {At: 1, Text: "100%"}}, "")
			})
		}
		fact := func(name, what, answer, text string) {
			people.FactRow(name, what, nil, func() {
				ui.Text(answer).Style(look.Bold, s.FontSize(15), s.TextColor(look.MeText), s.FontFeatures("tnum"))
				if text != "" {
					ui.Text(text).Style(look.Muted, s.FontSize(13), s.LineHeight(1.5))
				}
			})
		}
		of := func(n, all int) float64 { return float64(n) / float64(max(1, all)) * 100 }
		bar(locales.ToneLongShare(), locales.ToneLongShareWhat(), of(l.N, l.Texts))
		if l.N > 0 {
			bar(locales.ToneLongLines(), locales.ToneLongLinesWhat(), of(l.Lines, l.N))
			bar(locales.ToneLongItems(), locales.ToneLongItemsWhat(), of(l.Items, l.N))
			fact(locales.ToneLongAvg(), locales.ToneLongAvgWhat(), locales.ToneLongAvgValue(say.Num(l.Len)), "")
		}
		if w == nil {
			return
		}
		if w.Found > 0 {
			fact(locales.ToneStretch(), locales.ToneStretchWhat(), locales.ToneStretchValue(say.Commas(float64(w.Found))), locales.ToneStretchRuns(say.Commas(float64(w.Runs))))
		}
		if x := w.Style; x.Sents >= tone.RhythmSents {
			how := locales.ToneEven()
			if x.CV >= tone.UnevenCV {
				how = locales.ToneUneven()
			}
			fact(locales.ToneSentences(), locales.ToneSentencesWhat(), how, locales.ToneSentencesSum(say.Num(x.Mean), say.Num(x.Short)+"%", fmt.Sprint(tone.ShortChars)))
		}
		ghostWrites(a, w)
	})
}

// ghostWrites 接到代筆：寫長一點的東西時照的就是這些。
func ghostWrites(a *app.App, w *tone.Writing) {
	if a.State.Peek().Target != "" || w.Found == 0 {
		return
	}
	ready := a.State.Peek().Skill != ""
	ui.Row().Style(s.Gap(16), s.Align(s.Center), s.Padding(12, 0, 0, 0), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
		text := locales.ToneGhostReady()
		if !ready {
			text = locales.ToneGhostLater()
		}
		ui.Text(text).Style(look.Rest, look.Muted, s.FontSize(13), s.LineHeight(1.5))
		if ready {
			look.Act(look.Small(look.Plain), locales.ToneGhostGo(), "").OnClick(func() { a.Pen.Mode.Set(1); a.Page.Set("chat") })
		}
	})
}
