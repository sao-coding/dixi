package charts

import (
	"math"

	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
)

const MinTheirs = 20 // 對方至少傳過幾則，平均才有意義

// PacePair 是一個對象的節奏：你對他講話時，和他自己的。
func PacePair(p *tone.Person) (me, them tone.Rhythm) {
	m := p.Mate
	me = tone.Rhythm{Len: p.Len, Burst: p.Burst, Wait: p.Wait, Beat: p.Beat}
	me.Emoji = p.Emoji
	return me, tone.Rhythm{Len: m.TheirLen, Burst: m.TheirBurst, Wait: m.TheirWait, Beat: m.TheirBeat}
}

const MateLeft = 204

// MateHead 是一段的標題、單位，和哪個顏色是誰。
func MateHead(name, unit, other string) {
	ui.Row().Style(s.Gap(16), s.Align(s.End), s.Padding(0, 0, 10, 0)).Children(func() {
		ui.Column().Style(look.Rest).Children(func() {
			ui.Text(name).Style(look.H2)
			if unit != "" {
				ui.Text(unit).Style(look.Muted, look.Tiny)
			}
		})
		Legend(locales.NameYou(), other)
	})
}

// Metric 是一項比較：左邊說這是什麼，右邊是圖。
func Metric(name, what string, draw func(*ui.Animated)) { MetricAt(0, name, what, draw) }

// MetricAt 同 Metric；print 大於 0 是畫進長圖，不等捲到才長出來。
func MetricAt(print float32, name, what string, draw func(*ui.Animated)) {
	k := GrowIn(print)
	look.WhenSeen(ui.Row().Style(s.Gap(24), s.Align(s.Center), s.Padding(13, 0), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
		ui.Column().Style(s.Width(MateLeft), s.NoShrink(true), s.Gap(1)).Children(func() {
			ui.Text(name).Style(s.FontWeight(s.Medium), look.One)
			ui.Text(what).Style(look.Muted, look.Tiny, look.One)
		})
		ui.Column().Style(look.Rest).Children(func() { draw(k) })
	}), k)
}

var mateNum = s.Of(s.Width(64), s.NoShrink(true), s.TextAlign(s.End), s.FontSize(13), s.LineHeight(1.2), s.FontFeatures("tnum"), look.One)

// Lane 是一個人的一條，後面的底色就是整把尺的長度。
func Lane(mine bool, text string, draw func()) {
	ui.Row().Style(s.Gap(12), s.Height(18), s.Align(s.Center)).Children(func() {
		ui.Box().Style(look.Rest, s.Height(18), s.Justify(s.Center)).Children(draw)
		ui.Text(text).Style(mateNum, look.Muted, s.When(mine, s.Of(s.TextColor(look.MeText), look.Bold)))
	})
}

// Versus 上面是你，下面是對方。top 是尺的最右邊，兩條用同一把尺；小於 0 是不知道。
func Versus(k *ui.Animated, mine, theirs, top float64, show func(float64) string) {
	for i, v := range []float64{mine, theirs} {
		if v < 0 {
			continue
		}
		c := look.Me
		if i == 1 {
			c = s.Palette.TextMuted
		}
		Lane(i == 0, show(v), func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(10), s.Radius(3), s.Background(look.Them)).Children(func() {
				ui.Box().Style(s.Width(s.Percent(BarAt(v, top))), s.Height(10), s.Radius(3), s.Background(c), look.Reach(k, 0, 1, 0))
			})
		})
	}
}

// BarAt 是條子佔整把尺的百分之幾。
func BarAt(v, top float64) float32 { return float32(min(max(v/top, 0), 1) * 100) }

type Mark struct {
	At   float32 // 0 到 1
	Text string
}

// Scale 挑一個剛好放得下的整數當尺的盡頭。limit 是不可能超過的數字。
func Scale(v, limit float64) (float64, []Mark) {
	ts := chart.NewLinear(0, max(v, 1)).Nice(4).Ticks(4)
	top := ts[len(ts)-1].Value
	if v <= limit && top > limit {
		top = limit
	}
	var ms []Mark
	for _, t := range ts {
		if t.Value <= top {
			ms = append(ms, Mark{float32(t.Value / top), say.Count(t.Value)})
		}
	}
	return top, ms
}

// RulerMarks 畫出一排刻度，單位只寫在最後一格。
func RulerMarks(ms []Mark, unit string) {
	for i, m := range ms {
		at := s.Of(s.Position(s.Absolute), s.Top(0), s.Width(80), s.NoWrap(true), s.FontFeatures("tnum"))
		switch {
		case m.At == 0:
			at = s.Of(at, s.Left(0))
		case m.At == 1:
			at = s.Of(at, s.Right(0), s.TextAlign(s.End))
		default:
			at = s.Of(at, s.Left(s.Percent(m.At*100)), s.Margin(0, 0, 0, -40), s.TextAlign(s.Center))
		}
		if i == len(ms)-1 {
			m.Text += unit
		} else if i == len(ms)-2 && m.At > 0.79 && unit != "" {
			continue // 加了單位的最後一格比較寬，倒數第二格太靠右會疊在一起；長圖比較窄，中文也會
		}
		ui.Text(m.Text).Style(at)
	}
}

// Ruler 是條子下面的刻度，單位只寫在最後一格。
func Ruler(ms []Mark, unit string) {
	ui.Row().Style(s.Gap(12), s.Height(18), s.Margin(1, 0, 0, 0), look.Muted, look.Tiny).Children(func() {
		ui.Box().Style(look.Rest, s.Height(18)).Children(func() { RulerMarks(ms, unit) })
		ui.Box().Style(mateNum)
	})
}

// WaitAt 是回覆時間在尺上的位置。從 5 秒到 6 小時差太多，所以每一格都是前一格的好幾倍。
func WaitAt(sec float64) float32 {
	const lo, hi = 5, 6 * 3600
	return float32(math.Log(min(max(sec, lo), hi)/lo) / math.Log(hi/lo))
}

// Strip 是一條橫條，後面的底色是整把尺的長度。
func Strip(k *ui.Animated, v, top float64, c s.Color) {
	ui.Box().Style(s.Width(s.Fill), s.Height(10), s.Radius(3), s.Background(look.Them)).Children(func() {
		ui.Box().Style(s.Width(s.Percent(BarAt(v, top))), s.Height(10), s.Radius(3), s.Background(c), look.Reach(k, 0, 1, 0))
	})
}
