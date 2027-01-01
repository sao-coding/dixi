// Package parts 是頁面和分享長圖共用的段落，兩邊畫同一份，內容才不會對不上。
package parts

import (
	"fmt"
	"math"
	"strings"

	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/lang"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	ManyRows   = 50 // 展開最多列幾個
	MinCompare = 50 // 兩邊都至少幾則才比，跟 tone 一樣
	TopRows    = 5  // 名單預設先列幾名
)

// Opts 是畫在哪裡：頁面上是零值；長圖要給 Print，遮名字時給 Name。
type Opts struct {
	Print float32
	All   bool                              // 長圖上名單全部列出，不只前幾名
	Name  func(name string, me bool) string // 換成代號；不給就是真名
}

func (o Opts) name(n string, me bool) string {
	if o.Name != nil {
		return o.Name(n, me)
	}
	return say.MemberName(n, me)
}

// row 是名單的一列。遮名字時連顏色都照代號給，看不出是誰。
func (o Opts) row(n string, me bool, v float64, note string) charts.TopRow {
	shown := o.name(n, me)
	id := n
	if o.Name != nil {
		id = shown
	}
	return charts.TopRow{ID: id, Name: shown, V: v, Mine: me, Note: note}
}

func (o Opts) top(n int) int {
	if o.All && o.Print > 0 {
		return max(n, 1)
	}
	return TopRows
}

// MsgsN 是「3 則」，1 則時英文是單數。
func MsgsN(v float64) string {
	n := 2
	if v == 1 {
		n = 1
	}
	return locales.UnitMsgs(n, say.Num(v))
}

func CellChars(v float64) string {
	if say.English() {
		return say.Num(v)
	}
	return locales.UnitChars(say.Num(v))
}

func BarMsgs(v float64) string {
	if say.English() {
		return say.Num(v)
	}
	return MsgsN(v)
}

// TopicTimes 是「3 次」。平均值剛好是 1 的時候英文是單數。
func TopicTimes(v float64) string {
	n := 2
	if v == 1 {
		n = 1
	}
	return locales.TopicTimes(n, say.Commas(v))
}

func TopicCountRank(t *tone.Topics, o Opts) {
	first := t.ByCount[0]
	c := charts.TopList{
		Title: locales.TopicCountTitle(say.YouOr(first.Me), say.Brief(o.name(first.Name, first.Me)), say.TimesOf(first.N)),
		What:  locales.TopicCountWhat(),
		Show:  TopicTimes,
		Top:   o.top(len(t.ByCount)),
		Print: o.Print,
	}
	for _, w := range t.ByCount[:min(len(t.ByCount), ManyRows)] {
		note := locales.TopicNobody()
		if w.Answered > 0 {
			// 英文的小字放不下「times」「messages」兩次，只寫數字
			times, got := say.TimesOf(w.Answered), MsgsN(w.Replies)
			if say.English() {
				times, got = say.Commas(float64(w.Answered)), say.Num(w.Replies)
			}
			note = locales.TopicNote(times, got)
		}
		c.Rows = append(c.Rows, o.row(w.Name, w.Me, float64(w.N), note))
	}
	if len(t.ByCount) > ManyRows {
		c.More = locales.TopicCountMore(fmt.Sprint(ManyRows))
	}
	c.Draw()
}

func TopicRateRank(t *tone.Topics, o Opts) {
	if len(t.ByRate) == 0 {
		charts.Section(locales.TopicRateNone(), locales.TopicRateNoneWhat(fmt.Sprint(tone.MinTopicRank)))
		return
	}
	first := t.ByRate[0]
	c := charts.TopList{
		Title: locales.TopicRateTitle(say.YouOr(first.Me), say.Brief(o.name(first.Name, first.Me)), say.Pct(first.Rate())),
		Sub:   locales.TopicRateSub(fmt.Sprint(tone.MinTopicRank)),
		What:  locales.TopicRateWhat2(),
		Show:  say.Pct,
		Top:   o.top(len(t.ByRate)),
		Print: o.Print,
	}
	for _, w := range t.ByRate[:min(len(t.ByRate), ManyRows)] {
		note := locales.TopicRatio(say.Commas(float64(w.Answered)), say.Commas(float64(w.N)))
		if w.WaitSec >= 0 {
			note += "・" + locales.TopicAfter(say.Span(w.WaitSec))
		}
		c.Rows = append(c.Rows, o.row(w.Name, w.Me, w.Rate(), note))
	}
	if len(t.ByRate) > ManyRows {
		c.More = locales.TopicRateMore(fmt.Sprint(ManyRows))
	}
	c.Draw()
}

// TopicWait 是開了話題多久有人接。兩邊都沒有就不畫。
func TopicWait(t *tone.Topics, print float32) {
	if t.Mine.WaitSec < 0 && t.Others.WaitSec < 0 {
		return
	}
	maxWait := float64(max(t.Mine.WaitSec, t.Others.WaitSec, 1))
	charts.MetricAt(print, locales.TopicWait(), locales.TopicWaitWhat(), func(k *ui.Animated) {
		if maxWait >= 120 {
			topMin, ticks := charts.Scale(maxWait/60, float64(max(t.ReplyMax, 1)))
			charts.Versus(k, float64(t.Mine.WaitSec), float64(t.Others.WaitSec), topMin*60, func(v float64) string { return say.Span(int(v)) })
			charts.Ruler(ticks, locales.TopicAxisMin())
		} else {
			top, ticks := charts.Scale(maxWait, 120)
			charts.Versus(k, float64(t.Mine.WaitSec), float64(t.Others.WaitSec), top, func(v float64) string { return say.Span(int(v)) })
			charts.Ruler(ticks, locales.TopicAxisSec())
		}
	})
}

func NightOwls(r *tone.Ranks, o Opts) {
	nights := func(v float64) string {
		n := 2
		if v == 1 {
			n = 1
		}
		return locales.JourneyNights(n, say.Num(v))
	}
	c := charts.TopList{Sub: locales.JourneyNightSub(fmt.Sprint(tone.NightEnd)), What: locales.JourneyNightWhat(), Show: nights, Print: o.Print}
	for _, n := range r.Night {
		if n.N > 0 {
			c.Rows = append(c.Rows, o.row(n.Name, n.Me, n.Share(), locales.JourneyNightNote(say.DaysOf(n.Days), locales.JourneyNights(n.N, say.Commas(float64(n.N))))))
		}
	}
	c.Top = o.top(len(c.Rows))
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

func Lurkers(r *tone.Ranks, where string, o Opts) {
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
		What: locales.JourneyLurkWhat(fmt.Sprint(tone.LurkDays)), Show: days, Top: o.top(len(r.Quiet)), Print: o.Print}
	for _, q := range r.Quiet[:min(len(r.Quiet), ManyRows)] {
		c.Rows = append(c.Rows, o.row(q.Name, q.Me, float64(q.N), locales.JourneyLurkNote(say.ShortDay(q.Last))))
	}
	if len(r.Quiet) > ManyRows {
		c.More = locales.JourneyLurkMore(fmt.Sprint(ManyRows))
	}
	c.Title = locales.JourneyLurkTitle(say.YouOr(c.Rows[0].Mine), say.Brief(c.Rows[0].Name), days(c.Rows[0].V))
	c.Draw()
}

func Answers(r *tone.Ranks, o Opts) {
	sub := locales.JourneyReplySub()
	if r.Linked > 0 {
		sub = locales.JourneyReplyLinked()
	}
	c := charts.ReplyList{Sub: sub, Top: o.top(len(r.Pairs)), Print: o.Print}
	for _, x := range r.Pairs[:min(len(r.Pairs), ManyRows)] {
		who, to := o.row(x.Name, x.Me, 0, ""), o.row(x.To.Name, x.To.Me, 0, "")
		c.Rows = append(c.Rows, charts.ReplyRow{Who: who, To: to, N: x.To.N, All: x.N, Usual: x.Usual})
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

// MeSoft 是平常的你。一樣是你，所以是淡一點的橘色，不是別人的灰色。
var MeSoft = s.LightDark(s.Hex(look.LightC["me"]).Alpha(0.38), s.Hex(look.DarkC["meText"]).Alpha(0.42))

// Versus 是拿你的什麼時候來比：標題，和圖例上的名稱。用到才取字。
type Versus struct {
	Title, Name, Here func() string
	Code              string // them 是跟某個人講話
}

var (
	Solo      = Versus{locales.RoomVsSolo, locales.RoomUsual, locales.RoomHere, "here"}
	Elsewhere = Versus{locales.RoomVsElse, locales.RoomElse, locales.RoomHere, "here"}
	WithThem  = Versus{locales.RoomVsThem, locales.RoomUsual, locales.RoomWithThem, "them"}
)

// Habit 是一個習慣的說法，例如「句尾加『啦』」。
func Habit(r tone.Rate) string {
	how, word := "other", ""
	switch name := strings.TrimSpace(r.Name); {
	case r.ID == lang.Particles:
		how = "particles"
	case strings.HasPrefix(r.ID, lang.EndPrefix):
		how, word = "end", strings.TrimPrefix(name, "句尾")
		if say.Lang() != "zh-Hant" {
			word = strings.NewReplacer("「", "“", "」", "”").Replace(word)
		}
	case r.ID == lang.Spaces:
		how = "spaces"
	case r.ID == lang.MixLatin:
		how = "english"
	case r.ID == lang.Haha:
		how = "haha"
	case r.ID == lang.Xiaosi || r.ID == lang.LaughXD || r.ID == lang.LaughWWW || r.ID == lang.LaughHHH:
		how, word = "type", name
	case r.ID == lang.Emoji:
		how = "emoji"
	default:
		word = say.NameIn(name)
	}
	return locales.MateHabit(how, word)
}

// HabitTitle 是放在開頭的說法，英文第一個字母大寫。
func HabitTitle(r tone.Rate) string {
	h := Habit(r)
	if say.English() && h != "" {
		return strings.ToUpper(h[:1]) + h[1:]
	}
	return h
}

// RoomDiffs 是你在這裡，跟你平常一對一或在其他頻道講話差在哪。
func RoomDiffs(p *tone.Person, usual tone.Usual, than Versus, print float32) {
	if usual.N < MinCompare {
		return // 沒有一對一可以比
	}
	ui.Column().Children(func() {
		ui.Row().Style(s.Gap(16), s.Align(s.End), s.Padding(0, 0, 10, 0)).Children(func() {
			ui.Text(than.Title()).Style(look.Rest, look.H2)
			if p.Mine >= MinCompare {
				ui.Row().Style(s.Gap(16), s.Align(s.Center), look.Muted, look.Tiny).Children(func() {
					for _, x := range []struct {
						name string
						c    s.Color
					}{{than.Here(), look.MeText}, {than.Name(), MeSoft}} {
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(x.c))
							ui.Text(x.name)
						})
					}
				})
			}
		})
		if p.Mine < MinCompare {
			look.Para(locales.RoomTooFewHere(than.Code, fmt.Sprint(p.Mine), fmt.Sprint(MinCompare))).Style(look.Muted)
			return
		}
		row := func(name, what string, here, solo, top float64, ticks []charts.Mark, unit string, show func(float64) string) {
			charts.MetricAt(print, name, what, func(k *ui.Animated) {
				charts.Lane(true, show(here), func() { charts.Strip(k, here, top, look.Me) })
				charts.Lane(false, show(solo), func() { charts.Strip(k, solo, top, MeSoft) })
				charts.Ruler(ticks, unit)
			})
		}
		top, ticks := charts.Scale(max(p.Len, usual.Len), math.Inf(1))
		row(locales.RoomLenName(), locales.RoomLenWhat(), p.Len, usual.Len, top, ticks, locales.UnitCharsAxis(), CellChars)
		if say.WithThem(p) >= MinCompare && usual.Burst > 0 { // 只有你說的話，不知道中間有沒有人插話
			row(locales.RoomBurstName(), locales.RoomBurstWhat(), p.Burst, usual.Burst, 100, []charts.Mark{{At: 0, Text: "0"}, {At: 0.5, Text: "50%"}, {At: 1, Text: "100%"}}, "", say.Pct)
		}
		rows := []tone.Rate{{ID: lang.Emoji, Name: "emoji", Me: p.Emoji, Others: usual.Emoji}}
		for _, d := range p.Mate.Diffs {
			if d.ID != lang.Emoji && len(rows) < 5 {
				rows = append(rows, d)
			}
		}
		most := 0.0
		for _, d := range rows {
			most = max(most, d.Me, d.Others)
		}
		top, ticks = charts.Scale(most, 100)
		for _, d := range rows {
			row(HabitTitle(d), locales.RoomPer100(), d.Me, d.Others, top, ticks, locales.UnitMsgsAxis(), BarMsgs)
		}
	})
}
