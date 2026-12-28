package people

import (
	"fmt"
	"strings"
	"time"

	"dixi/gui/app"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 你和某人從頭到現在，和群組的排行 ----------

// pastOf 在背景翻紀錄，翻好之前是 nil。重算過就再翻一次。
func pastOf(a *app.App, p *tone.Person) *ui.Signal[*app.Past] {
	got := ui.NewSignal[*app.Past](nil)
	gone, run := false, 0
	ui.OnCleanup(func() { gone = true })
	load := func() {
		st := a.State.Peek()
		if st.Result == nil {
			return
		}
		run++
		at, target, since := run, st.Target, st.Result.Since
		go func() {
			var x app.Past
			var err error
			if p.Room {
				x.Ranks, err = a.Core.Ranks(target, p.ID, since)
			} else {
				x.Journey, err = a.Core.Journey(target, p.ID)
			}
			if err != nil {
				x.Err = locales.JourneyFailed(say.Err(err))
			}
			a.Post(func() {
				if !gone && at == run {
					got.Set(&x)
				}
			})
		}()
	}
	load()
	ui.Watch(func() *tone.Result { return a.State.Get().Result }, func(_, _ *tone.Result) { load() })
	return got
}

// waiting 在紀錄還沒翻好的時候先佔住位置，出錯就說原因。翻好了回傳 true。
func waiting(x *app.Past, height float32) bool {
	if x != nil && x.Err == "" {
		return true
	}
	text := locales.JourneyLoading()
	if x != nil {
		text, height = x.Err, 0
	}
	ui.Column().Style(s.MinHeight(height), s.Align(s.Center), s.Justify(s.Center), s.Radius(10), s.Background(look.Side), s.Padding(14)).Children(func() {
		ui.Text(text).Style(look.Muted, s.FontSize(13))
	})
	return false
}

func opener(mine bool) string {
	return locales.JourneyOpener(say.YouOr(mine))
}

func broke(q *tone.Quiet) string {
	how := "say"
	if q.Call {
		how = "call"
	}
	return locales.JourneyBroke(say.YouOr(q.Me), how)
}

// journey 是你和一個人從第一則到最後一則。
func journey(a *app.App, p *tone.Person, got *ui.Signal[*app.Past]) {
	ui.DynamicOn(got.Get, func(x *app.Past) {
		if !waiting(x, 330) || x.Journey == nil {
			return
		}
		j := x.Journey
		jump := func(t int64, start string) { a.OpenRecord(p.ID, t, start) }
		all := locales.JourneyAll()
		few := j.N < tone.FewSaid
		title := locales.JourneyTitle(say.Lasted(j.First.T, j.Last))
		if few {
			title = locales.JourneyFew(j.N)
		} else if j.Best >= 0 {
			title = locales.JourneyTitleBest(say.Lasted(j.First.T, j.Last), say.MonthYear(time.UnixMilli(j.At[j.Best])))
		}
		ui.Column().Children(func() {
			if !few && len(j.At) >= 3 {
				journeyLine(a, j, title, all, jump)
				ui.Box().Style(s.Height(14))
			} else {
				charts.Section(title, all)
			}
			firstSaid(j, jump)
			if x := j.Spree; x != nil {
				fact(locales.JourneySpree(), say.SpreeRule(), locales.JourneySpreeAnswer(say.SpreeLasted(x), say.ShortDay(x.From)), locales.JourneySpreeText(say.SpreeWhen(x), say.Msgs(x.N), say.Msgs(x.Mine)), func() { jump(x.From, "") })
			}
			if q := j.Quiet; q != nil {
				fact(locales.JourneyGap(), locales.JourneyGapWhat(), say.DaysOf(q.Days), locales.JourneyGapText(say.ShortDay(q.From), say.ShortDay(q.To), broke(q)), func() { jump(q.To, "") })
			}
			if q := j.Unsure; q != nil {
				fact(locales.JourneyNoRecord(), locales.JourneyNoRecordWhat(), locales.UnitFromTo(say.ShortDay(q.From), say.ShortDay(q.To)), locales.JourneyNoRecordText(), func() { jump(q.To, "") })
			}
			if j.Opens > 0 {
				me := float64(j.My) / float64(j.Opens) * 100
				who := "even"
				if me >= 55 {
					who = "you"
				} else if me <= 45 {
					who = "they"
				}
				fact(locales.JourneyWhoOpens(), locales.JourneyWhoOpensWhat(), locales.JourneyOpenerWho(who), locales.JourneyOpens(say.Commas(float64(j.Opens)), say.Commas(float64(j.My)), say.Commas(float64(j.Opens-j.My))), nil)
			}
			text := locales.JourneyTotal(say.Msgs(j.N))
			if !few {
				text = locales.JourneyTotalDays(say.DaysOf(j.Days), say.Msgs(j.N))
			}
			fact(locales.JourneyLast(), locales.JourneyLastWhat(), say.ShortDay(j.Last), text, func() { jump(j.Last, "") })
		})
	})
}

// journeyLine 是每個月幾則，插上旗子。
func journeyLine(a *app.App, j *tone.Journey, title, sub string, jump func(int64, string)) {
	at := func(t int64) time.Time { return time.UnixMilli(t) }
	c := charts.MonthLine{Title: title, Sub: sub, From: at(j.First.T), Mine: j.Mine, Others: j.Theirs, Other: locales.NameThem(), Height: 150,
		Flags: []charts.MonthFlag{{At: at(j.First.T), Name: locales.JourneyFirst(), Text: locales.UiJoin(say.ShortDay(j.First.T), opener(j.First.Me))}}}
	if j.Best >= 0 {
		c.Flags = append(c.Flags, charts.MonthFlag{At: at(j.At[j.Best]), Name: locales.JourneyBusiest(), Text: locales.UiJoin(say.MonthYear(at(j.At[j.Best])), say.Msgs(j.Mine[j.Best]+j.Theirs[j.Best]))})
	}
	if q := j.Quiet; q != nil && q.Days >= 30 { // 太短的在圖上看不出來
		c.Flags = append(c.Flags, charts.MonthFlag{At: at(q.From), To: at(q.To), Name: locales.JourneyGap(), Text: say.DaysOf(q.Days)})
	}
	if q := j.Unsure; q != nil && q.Days >= 30 {
		c.Flags = append(c.Flags, charts.MonthFlag{At: at(q.From), To: at(q.To), Name: locales.JourneyNoRecord(), Text: locales.JourneyUnknown()})
	}
	c.Pick = func(t time.Time) {
		ms := t.UnixMilli()
		switch {
		case ms == j.First.T:
			jump(ms, firstText(j))
			return
		case j.Quiet != nil && ms == j.Quiet.From:
			jump(j.Quiet.To, "")
			return
		case j.Unsure != nil && ms == j.Unsure.From:
			jump(j.Unsure.To, "")
			return
		}
		jump(nearMonth(j, t), "")
	}
	c.Draw()
}

// nearMonth 是那個月的第一則。那個月沒有說話，就找最近的一個有說話的月份。
func nearMonth(j *tone.Journey, t time.Time) int64 {
	from := time.UnixMilli(j.First.T)
	k := min(max((t.Year()-from.Year())*12+int(t.Month()-from.Month()), 0), len(j.At)-1)
	for d := range len(j.At) {
		for _, i := range []int{k - d, k + d} {
			if i >= 0 && i < len(j.At) && j.At[i] > 0 {
				return j.At[i]
			}
		}
	}
	return j.First.T
}

func firstText(j *tone.Journey) string {
	if j.First.What != "" {
		return ""
	}
	return j.First.Text
}

// FactRow 是一件事：左邊說這是什麼，右邊是答案，點了看當時的對話。
func FactRow(name, what string, open func(), body func()) {
	ui.Row().Style(s.Gap(24), s.Align(s.Center), s.Padding(12, 0), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
		ui.Column().Style(s.Width(charts.MateLeft), s.NoShrink(true), s.Gap(1)).Children(func() {
			ui.Text(name).Style(s.FontWeight(s.Medium), look.One)
			ui.Text(what).Style(look.Muted, look.Tiny, look.One)
		})
		ui.Column().Style(look.Rest, s.Gap(1)).Children(body)
		if open != nil {
			look.Act(look.Small(look.Ghost), locales.JourneySee(), "").Label(locales.JourneySeeLabel(name)).OnClick(open)
		}
	})
}

func fact(name, what, answer, text string, open func()) {
	FactRow(name, what, open, func() {
		ui.Text(answer).Style(look.Bold, s.FontSize(15), s.FontFeatures("tnum"))
		ui.Text(text).Style(look.Muted, s.FontSize(13), s.LineHeight(1.5), s.FontFeatures("tnum"))
	})
}

// firstSaid 是第一則，照說的人放左邊或右邊的樣子不適合列表，所以只用泡泡的顏色分。
func firstSaid(j *tone.Journey, jump func(int64, string)) {
	what := locales.JourneyEarliest()
	if j.Early {
		what = locales.JourneyEarlier()
	}
	FactRow(locales.JourneyFirst(), what, func() { jump(j.First.T, firstText(j)) }, func() {
		ui.Text(locales.UiJoin(say.FullDay(time.UnixMilli(j.First.T)), opener(j.First.Me))).Style(look.Muted, s.FontSize(13), s.FontFeatures("tnum"))
		text, style := strings.Join(strings.Fields(j.First.Text), " "), look.Bub
		if j.First.What != "" {
			text = locales.JourneyWhat(say.NameOf(j.First.What))
		}
		if j.First.Me {
			style = look.BubMe
		}
		ui.Box().Style(style, s.AlignSelf(s.Start), s.MaxWidth(s.Percent(100)), s.Margin(5, 0, 0, 0), s.Padding(7, 12), s.Radius(14)).Children(func() {
			ui.Text(text).TooltipTruncated().Style(s.MaxLines(3), s.FontSize(14))
		})
	})
}

// ---------- 群組排行 ----------

const manyRows = 50 // 展開最多列幾個

// roomRankings 是誰最常熬夜、誰潛水最久、誰特別常接誰的話、誰開話題。話最多的在 talkers。
func roomRankings(a *app.App, got *ui.Signal[*app.Past]) {
	ui.DynamicOn(got.Get, func(x *app.Past) {
		if !waiting(x, 200) || x.Ranks == nil {
			return
		}
		ui.Column().Style(s.Gap(30)).Children(func() { rankings(a, x.Ranks, "group") })
	})
}

// rankings 是群組排行。where 是代號 group、server 或 channel。
func rankings(a *app.App, r *tone.Ranks, where string) {
	if r == nil { // 只有你說的話，沒得排
		return
	}
	topicsSection(a, r, where)
	ui.Column().Children(func() { nightOwls(r) })
	ui.Column().Children(func() { lurkers(r, where) })
	ui.Column().Children(func() { answers(r) })
}

func nightOwls(r *tone.Ranks) {
	nights := func(v float64) string {
		n := 2
		if v == 1 {
			n = 1
		}
		return locales.JourneyNights(n, say.Num(v))
	}
	c := charts.TopList{Sub: locales.JourneyNightSub(fmt.Sprint(tone.NightEnd)), What: locales.JourneyNightWhat(), Top: 5, Show: nights}
	for _, n := range r.Night {
		if n.N > 0 {
			c.Rows = append(c.Rows, charts.TopRow{ID: n.Name, Name: say.MemberName(n.Name, n.Me), V: n.Share(), Mine: n.Me, Note: locales.JourneyNightNote(say.DaysOf(n.Days), locales.JourneyNights(n.N, say.Commas(float64(n.N))))})
		}
	}
	switch {
	case len(r.Night) == 0:
		charts.Section(locales.JourneyNightUnknown(), locales.JourneyNightUnknownWhat())
		return
	case len(c.Rows) == 0:
		charts.Section(locales.JourneyNightNobody(), c.Sub)
		return
	}
	c.Title = locales.JourneyNightTitle(say.YouOr(c.Rows[0].Mine), say.Brief(c.Rows[0].Name), nights(c.Rows[0].V))
	c.Draw()
}

func lurkers(r *tone.Ranks, where string) {
	left := locales.JourneyLeftMaybe()
	if r.Left > 0 {
		left = locales.JourneyLeft(fmt.Sprint(r.Left))
	}
	if len(r.Quiet) == 0 {
		charts.Section(locales.JourneyNoLurkers(), locales.JourneyNoLurkersWhat(fmt.Sprint(tone.LurkDays)))
		return
	}
	days := func(v float64) string { return say.DaysOf(int(v)) }
	c := charts.TopList{Sub: locales.UiThen(locales.JourneyLurkSub(say.WhereCode(where), say.ShortDay(r.End)), left),
		What: locales.JourneyLurkWhat(fmt.Sprint(tone.LurkDays)), Show: days, Top: 5}
	for _, q := range r.Quiet[:min(len(r.Quiet), manyRows)] {
		c.Rows = append(c.Rows, charts.TopRow{ID: q.Name, Name: say.MemberName(q.Name, q.Me), V: float64(q.N), Mine: q.Me, Note: locales.JourneyLurkNote(say.ShortDay(q.Last))})
	}
	if len(r.Quiet) > manyRows {
		c.More = locales.JourneyLurkMore(fmt.Sprint(manyRows))
	}
	c.Title = locales.JourneyLurkTitle(say.YouOr(c.Rows[0].Mine), say.Brief(c.Rows[0].Name), days(c.Rows[0].V))
	c.Draw()
}

func answers(r *tone.Ranks) {
	sub := locales.JourneyReplySub()
	if r.Linked > 0 {
		sub = locales.JourneyReplyLinked()
	}
	c := charts.ReplyList{Sub: sub, Top: 5}
	for _, x := range r.Pairs[:min(len(r.Pairs), manyRows)] {
		c.Rows = append(c.Rows, charts.ReplyRow{Who: charts.TopRow{ID: x.Name, Name: x.Name, Mine: x.Me}, To: charts.TopRow{ID: x.To.Name, Name: x.To.Name, Mine: x.To.Me}, N: x.To.N, All: x.N, Usual: x.Usual})
	}
	if len(c.Rows) == 0 {
		if r.Even > 0 {
			charts.Section(locales.JourneyReplyEvenNone(), locales.UiThen(sub, locales.JourneyReplyEvenWhat()))
		} else {
			charts.Section(locales.JourneyReplyUnknown(), locales.JourneyReplyUnknownWhat())
		}
		return
	}
	best := c.Rows[0]
	for _, x := range c.Rows {
		if x.Who.Mine {
			best = x
			break
		}
		if float64(x.N)/x.Usual > float64(best.N)/best.Usual {
			best = x
		}
	}
	c.Title = locales.JourneyReplyTitle(say.Brief(say.MemberName(best.Who.Name, best.Who.Mine)), say.Brief(say.MemberName(best.To.Name, best.To.Mine)), say.YouOr(best.Who.Mine), say.YouOr(best.To.Mine))
	c.Draw()
	if r.Even > 0 {
		ui.Text(locales.JourneyReplyRest(r.Even)).Style(look.Muted, s.FontSize(13), s.Margin(8, 0, 0, 0))
	}
}
