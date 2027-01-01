package people

import (
	"fmt"
	"math"

	"dixi/gui/app"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/parts"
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
		ui.Column().Children(func() { parts.TopicCountRank(t, parts.Opts{}) })
	}
	if len(t.ByCount) > 0 {
		ui.Column().Children(func() { parts.TopicRateRank(t, parts.Opts{}) })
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
		charts.Versus(k, float64(t.Mine.N), otherOpen, top, func(v float64) string { return parts.TopicTimes(v) })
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

	parts.TopicWait(t, 0)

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
