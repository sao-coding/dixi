package people

import (
	"fmt"
	"math"

	"dixi/gui/app"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 群組「誰開話題、有沒有人接」 ----------

// topicsSection 畫出誰開話題、有沒有人接、成員排行和沒人接的例子。
func topicsSection(a *app.App, r *tone.Ranks, where string) {
	if r == nil || r.Topics == nil || r.Topics.Total == 0 {
		return
	}
	t := r.Topics
	ui.Column().Children(func() {
		ui.Row().Style(s.Gap(16), s.Align(s.Start), s.Padding(0, 0, 6, 0)).Children(func() {
			ui.Column().Style(look.Rest).Children(func() {
				charts.Section(say.TopicConclusion(t, where), say.TopicRuleText(t))
			})
			if t.Others.People > 0 {
				charts.Legend(locales.NameYou(), locales.TopicAvg(say.WhereCode(where)))
			}
		})
		if t.Mine.N > 0 && t.Mine.N < tone.MinTopicRank {
			ui.Text(locales.TopicFewMine(fmt.Sprint(tone.MinTopicRank))).Style(look.Muted, s.FontSize(13), s.Margin(0, 0, 8, 0))
		}
		topicCompare(a, t)
	})
	if len(t.ByCount) > 0 {
		ui.Column().Children(func() { topicCountRank(t) })
	}
	if len(t.ByCount) > 0 {
		ui.Column().Children(func() { topicRateRank(t) })
	}
	if t.Mine.N > 0 {
		ui.Column().Children(func() { coldTopics(a, t) })
	}
}

func topicCompare(a *app.App, t *tone.Topics) {
	otherOpen := -1.0
	if t.Others.People > 0 {
		otherOpen = t.Others.Opens
	}
	charts.Metric(locales.TopicOpens(), locales.TopicOpensWhat(), func(k *ui.Animated) {
		top, ticks := charts.Scale(max(float64(t.Mine.N), otherOpen), math.Inf(1))
		charts.Versus(k, float64(t.Mine.N), otherOpen, top, func(v float64) string { return topicTimes(v) })
		charts.Ruler(ticks, locales.TopicAxisTimes())
	})

	myRate, othRate := -1.0, -1.0
	if t.Mine.N > 0 {
		myRate = t.Mine.Rate()
	}
	if t.Others.N > 0 {
		othRate = t.Others.Rate()
	}
	if myRate >= 0 || othRate >= 0 {
		charts.Metric(locales.TopicRate(), locales.TopicRateWhat(fmt.Sprint(t.ReplyMax)), func(k *ui.Animated) {
			charts.Versus(k, myRate, othRate, 100, say.Pct)
			charts.Ruler([]charts.Mark{{At: 0, Text: "0"}, {At: 0.5, Text: "50%"}, {At: 1, Text: "100%"}}, "")
		})
	}

	if t.Mine.WaitSec >= 0 || t.Others.WaitSec >= 0 {
		maxWait := float64(max(t.Mine.WaitSec, t.Others.WaitSec, 1))
		charts.Metric(locales.TopicWait(), locales.TopicWaitWhat(), func(k *ui.Animated) {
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

	if t.Mine.Answered > 0 || t.Others.Answered > 0 {
		note := ""
		switch {
		case t.Mine.Answered > 0 && t.Others.Answered > 0:
			note = locales.TopicRepliesBoth(say.Num(t.Mine.Replies), say.Num(t.Others.Replies))
		case t.Mine.Answered > 0:
			note = locales.TopicRepliesMine(say.Num(t.Mine.Replies))
		default:
			note = locales.TopicRepliesAll(say.Num(t.Others.Replies))
		}
		ui.Text(note).Style(look.Muted, s.FontSize(13), s.Padding(10, 0, 0, 0), s.BorderWidth(1, 0, 0, 0), look.Line)
	}
}

// topicTimes 是「3 次」。平均值剛好是 1 的時候英文是單數。
func topicTimes(v float64) string {
	n := 2
	if v == 1 {
		n = 1
	}
	return locales.TopicTimes(n, say.Commas(v))
}

func topicCountRank(t *tone.Topics) {
	first := t.ByCount[0]
	c := charts.TopList{
		Title: locales.TopicCountTitle(say.YouOr(first.Me), say.Brief(say.MemberName(first.Name, first.Me)), say.TimesOf(first.N)),
		What:  locales.TopicCountWhat(),
		Show:  topicTimes,
		Top:   5,
	}
	for _, w := range t.ByCount[:min(len(t.ByCount), manyRows)] {
		note := locales.TopicNobody()
		if w.Answered > 0 {
			// 英文的小字放不下「times」「messages」兩次，只寫數字
			times, got := say.TimesOf(w.Answered), msgsN(w.Replies)
			if say.English() {
				times, got = say.Commas(float64(w.Answered)), say.Num(w.Replies)
			}
			note = locales.TopicNote(times, got)
		}
		c.Rows = append(c.Rows, charts.TopRow{ID: w.Name, Name: say.MemberName(w.Name, w.Me), V: float64(w.N), Mine: w.Me, Note: note})
	}
	if len(t.ByCount) > manyRows {
		c.More = locales.TopicCountMore(fmt.Sprint(manyRows))
	}
	c.Draw()
}

func topicRateRank(t *tone.Topics) {
	if len(t.ByRate) == 0 {
		charts.Section(locales.TopicRateNone(), locales.TopicRateNoneWhat(fmt.Sprint(tone.MinTopicRank)))
		return
	}
	first := t.ByRate[0]
	c := charts.TopList{
		Title: locales.TopicRateTitle(say.YouOr(first.Me), say.Brief(say.MemberName(first.Name, first.Me)), say.Pct(first.Rate())),
		Sub:   locales.TopicRateSub(fmt.Sprint(tone.MinTopicRank)),
		What:  locales.TopicRateWhat2(),
		Show:  say.Pct,
		Top:   5,
	}
	for _, w := range t.ByRate[:min(len(t.ByRate), manyRows)] {
		note := locales.TopicRatio(say.Commas(float64(w.Answered)), say.Commas(float64(w.N)))
		if w.WaitSec >= 0 {
			note += "・" + locales.TopicAfter(say.Span(w.WaitSec))
		}
		c.Rows = append(c.Rows, charts.TopRow{ID: w.Name, Name: say.MemberName(w.Name, w.Me), V: w.Rate(), Mine: w.Me, Note: note})
	}
	if len(t.ByRate) > manyRows {
		c.More = locales.TopicRateMore(fmt.Sprint(manyRows))
	}
	c.Draw()
}

func coldTopics(a *app.App, t *tone.Topics) {
	if len(t.Cold) == 0 {
		ui.Text(locales.TopicAllAnswered()).Style(look.Muted, s.FontSize(13))
		return
	}
	charts.Section(locales.TopicCold(), locales.TopicColdWhat())
	ui.Column().Children(func() {
		for _, x := range t.Cold {
			meta := say.Stamp(x.T)
			if x.Channel != "" {
				meta += " · #" + x.Channel
			}
			ui.ButtonBase().Label(locales.TopicColdLabel(meta, x.Text)).
				OnClick(func() { a.OpenRecord(x.ConvID, x.T, x.Start) }).
				Style(s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center), s.Padding(10, 8), s.Margin(0, -8), s.Radius(8), s.BorderWidth(1, 0, 0, 0), look.Line, s.Hover(s.Background(look.Hover)), look.Press, look.Focus).Children(func() {
				ui.Column().Style(look.Rest, s.Gap(2)).Children(func() {
					ui.Text(meta).Style(look.Muted, look.Tiny, look.One, s.FontFeatures("tnum"))
					ui.Text(x.Text).TooltipTruncated().Style(look.One, s.FontSize(14))
				})
				ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true), look.Muted, s.FontSize(13)).Children(func() {
					ui.Text(locales.JourneySee())
					look.Icon("chevron-right", 15)
				})
			})
		}
	})
}
