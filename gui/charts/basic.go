package charts

import (
	"math"
	"strings"
	"time"

	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/lang"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
)

// Brand 是左上角的標誌和名字，對齊下面選單的圖示欄和文字欄。滑鼠移到任何一個上面，標誌都會歪頭偷看、眨一隻眼。
// 名字用一般的介面字，大字標留給開場和歡迎頁。
func Brand() {
	hover := ui.NewSignal(false)
	ui.Row().Style(s.Gap(11), s.Align(s.Center), s.NoShrink(true)).OnHover(hover.Set).Children(func() {
		ui.Box().Style(s.Width(40), s.Align(s.Center)).Children(func() { LogoMark(BrandMark, hover, false) })
		ui.Text("Dixi").Style(look.Bold, s.FontSize(15))
	})
}

// BrandMark 是左上角標誌的寬度，開場動畫最後會縮到這麼大。
const BrandMark = 28

// LogoMark 是 resources/icon.svg 去掉黑框的兩個氣泡，size 是寬度，座標跟圖檔一樣是 128 格的。
// 沒有框，所以前面那顆用文字的顏色，切口和眼睛用視窗的底色，深淺色都看得清楚。只能放在 look.Base 上。
// hover 是歪頭眨眼的樣子。
// intro 是要不要播開場：回聲、氣泡、兩隻眼睛依序彈出來。
// 滑過去的姿勢寫在樣式裡，開場用 LivePose 疊上去，兩個可以同時動。
func LogoMark(size float32, hover *ui.Signal[bool], intro bool) {
	k := size / 80 // 兩個氣泡在圖檔裡佔 80×74，從 (22, 28) 開始
	ink, paper, echo := s.Background(look.Base), s.Background(s.Palette.Text), s.Background(s.Hex("#FF7849"))
	spring := ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 380 * look.Ms, Bounce: 0.4}}, Pose: true})
	pill := func(x, y, w, h float32, c s.Attr) s.Attr {
		return s.Of(s.Position(s.Absolute), s.Left(x*k), s.Top(y*k), s.Width(w*k), s.Height(h*k), s.Radius(h/2*k), c)
	}
	// 從 at 開始彈出來，先超過一點再回到原本大小。大小 0 會被當成沒設定，所以從 0.01 開始。
	pop := func(at time.Duration) s.Attr {
		if !intro {
			return s.Of()
		}
		return ui.LivePose(ui.AnimatedPose{Scale: ui.Keyframes([]ui.Keyframe{
			{At: 0, Value: 0.01},
			{At: 220 * look.Ms, Value: 1.18, Ease: ui.EaseOut},
			{At: 380 * look.Ms, Value: 1, Ease: ui.EaseInOut},
		}, ui.KeyframeOptions{Delay: at})})
	}
	const start = 250 * look.Ms // 等視窗出現
	ui.Box().Label("dixi icon").Style(s.Width(size), s.Height(74*k), s.NoShrink(true),
		spring, s.When(hover, s.Scale(1.1))).Children(func() {
		ui.Box().Style(pill(22, 0, 58, 44, echo), spring, s.When(hover, s.X(9*k), s.Y(-9*k), s.Rotate(14))).Style(pop(start))
		ui.Box().Style(pill(0, 22, 68, 52, ink), spring, s.When(hover, s.X(-4*k), s.Y(5*k), s.Rotate(-10))).Style(pop(start + 180*look.Ms)).Children(func() {
			ui.Box().Style(pill(4, 4, 60, 44, paper)).Children(func() {
				ui.Box().Style(pill(15, 17, 10, 10, ink), spring, s.When(hover, s.X(6*k), s.Y(-6*k), s.Scale(1.25))).Style(pop(start + 420*look.Ms))
				// 右眼外層負責位置和彈出，裡面那層負責眨眼
				ui.Box().Style(s.Position(s.Absolute), s.Left(35*k), s.Top(17*k), s.Width(10*k), s.Height(10*k),
					spring, s.When(hover, s.X(6*k), s.Y(-6*k), s.Scale(1.25))).Style(pop(start + 540*look.Ms)).Children(func() {
					ui.Box().Style(pill(0, 0, 10, 10, ink), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 140 * look.Ms, Delay: 120 * look.Ms}, Pose: true}),
						s.When(hover, s.ScaleX(1.3), s.ScaleY(0.3)))
				})
			})
		})
	})
}

// Wordmark 是 dixi 的字標。兩個 i 一個是你、一個是 AI 版的你，所以最後那個是橘色。
func Wordmark(height float32) {
	size := s.Of(s.Height(height), s.Width(height*140/76))
	ui.Box().Label("dixi").Style(size, s.NoShrink(true)).Children(func() {
		ui.Icon(look.Icons["word-a"]).Style(size, s.Position(s.Absolute), s.Left(0), s.Top(0))
		ui.Icon(look.Icons["word-b"]).Style(size, s.Position(s.Absolute), s.Left(0), s.Top(0), s.TextColor(look.MeText))
	})
}

func Section(name, sub string) {
	ui.Column().Style(s.Gap(1), s.Padding(0, 0, 14, 0)).Children(func() {
		ui.Text(name).Style(look.H2)
		if sub != "" {
			ui.Text(sub).Style(look.Muted, s.FontSize(13), s.LineHeight(1.5))
		}
	})
}

func Dot(mine bool) ui.Element {
	return ui.Box().Style(s.Width(10), s.Height(10), s.Radius(5), s.NoShrink(true), s.Background(s.Palette.TextMuted), s.When(mine, s.Of(s.Background(look.MeText))))
}

func Legend(names ...string) {
	ui.Row().Style(s.Gap(16), s.Align(s.Center), look.Muted, look.Tiny).Children(func() {
		for i, n := range names {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() { Dot(i == 0).Style(s.Width(8), s.Height(8)); ui.Text(n) })
		}
	})
}

// PairOf 把兩張圖並排。
func PairOf(a, b func()) {
	ui.Row().Style(s.Gap(48), s.Align(s.Start)).Children(func() {
		for _, f := range []func(){a, b} {
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(f)
		}
	})
}

// axis 是縱軸：從 0 到剛好放得下的整數。unit 是刻度的單位。最上面多留一點，放得下寫在條子上的數字。
func axis(top float64, unit string) (chart.Linear, []chart.Tick) {
	nice := chart.NewLinear(0, max(top, 1)).Nice(4)
	ts := nice.Ticks(4)
	y := chart.NewLinear(0, max(ts[len(ts)-1].Value, top)*1.13)
	for i := range ts {
		ts[i].At = y.At(ts[i].Value)
		ts[i].Label = say.Count(ts[i].Value) + unit
	}
	return y, ts
}

func axisLabel(side chart.Side, t chart.Tick) {
	ui.Text(t.Label).Style(s.NoWrap(true), look.Muted, look.Tiny, s.FontFeatures("tnum"))
}

func gridLines(ts []chart.Tick) func(*ui.Painter, ui.Rect) {
	return func(p *ui.Painter, r ui.Rect) {
		for _, t := range ts {
			y := chart.Y(r, t.At)
			p.Line(r.X, y, r.X+r.W, y, 1, s.Palette.Border)
		}
	}
}

// Bars 是直條圖的設定。what 說明縱軸是什麼。
type Bars struct {
	What, Unit string
	Height     float32
	Names      func(int) string // 橫軸，空字串就不寫
	Tip        func(int) string
	Values     bool // 條子少的時候，把數字直接寫在上面
}

// Columns 是直條圖：橘色是你，灰色是別人。
func Columns(c tone.Compared, o Bars) {
	top := 0.0
	for i := range c.Me {
		top = max(top, c.Me[i])
		if c.Others != nil {
			top = max(top, c.Others[i])
		}
	}
	y, ticks := axis(top, o.Unit)
	names := make([]string, len(c.Me))
	for i := range names {
		names[i] = o.Names(i)
	}
	inner := float32(0.3)
	if c.Others == nil {
		inner = 0.45
	}
	x := chart.NewBand(names...).Padding(inner, inner/2)
	k := look.Grow()
	ui.Text(o.What).Style(look.Muted, look.Tiny, s.Margin(0, 0, 8, 0))
	look.WhenSeen(chart.Plot(chart.Axes{Left: ticks, Bottom: x.Ticks(), Gap: 8, Label: axisLabel}, func(area ui.Element) {
		area.Draw(gridLines(ticks))
		bar := func(i int, at chart.Span, v float64, col s.Color) {
			chart.Rect(at, y.Span(0, v)).Style(s.Radius(3, 3, 0, 0), s.Background(col), look.Rise(k, i, len(c.Me)))
			if o.Values && math.Round(v) > 0 {
				chart.Anchor((at.Lo+at.Hi)/2, y.At(v), s.Center, s.End, func() {
					ui.Text(say.Count(math.Round(v))).Style(s.NoWrap(true), look.Tiny, s.Padding(0, 0, 3, 0), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.When(col == look.Me, s.Of(s.TextColor(look.MeText), look.Bold)), look.Appear(k, i, len(c.Me)))
				})
			}
		}
		for i := range c.Me {
			b := x.Band(i)
			if c.Others == nil {
				bar(i, b, c.Me[i], look.Me)
			} else {
				mid := (b.Lo + b.Hi) / 2
				bar(i, chart.Span{Lo: b.Lo, Hi: mid}, c.Me[i], look.Me)
				bar(i, chart.Span{Lo: mid, Hi: b.Hi}, c.Others[i], s.Palette.BorderStrong)
			}
			// 整欄都可以滑，不用對準細細的條子
			chart.Rect(chart.Span{Lo: float32(i) / float32(len(c.Me)), Hi: float32(i+1) / float32(len(c.Me))}, chart.Span{Lo: 0, Hi: 1}).
				Tooltip(o.Tip(i)).Label(o.Tip(i)).Style(s.Hover(s.Background(s.RGBA(128, 128, 140, 0.1))))
		}
	}), k).Style(s.Height(o.Height), s.Width(s.Fill))
}

// Both 是滑過直條時的說明。
func Both(name string, a, b float64) string {
	return locales.ChartBoth(name, say.Num(a), say.Num(b))
}

type Rank struct {
	Name       string
	Me, Others float64
}

// Ranks 是橫條排行，每一欄上面都寫著那是什麼。line 是那條直線代表誰，空的就不畫。
func Ranks(what, mine, line string, unit string, rows []Rank) {
	top := 0.1
	for _, r := range rows {
		top = max(top, r.Me)
		if line != "" {
			top = max(top, r.Others)
		}
	}
	name, val := s.Of(s.Width(76), s.NoShrink(true), look.One), s.Of(s.Width(56), s.NoShrink(true), s.TextAlign(s.End), s.FontFeatures("tnum"), look.One)
	k := look.Grow()
	look.WhenSeen(ui.Column().Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Height(28), s.BorderWidth(0, 0, 1, 0), look.Hair, s.Margin(0, 0, 6, 0), look.Muted, look.Tiny).Children(func() {
			ui.Text(what).Style(look.Rest, look.One)
			ui.Row().Style(val, s.Gap(6), s.Align(s.Center), s.Justify(s.End)).Children(func() { Dot(true).Style(s.Width(8), s.Height(8)); ui.Text(mine) })
			if line != "" {
				ui.Row().Style(val, s.Gap(6), s.Align(s.Center), s.Justify(s.End)).Children(func() {
					ui.Box().Style(s.Width(2), s.Height(12), s.Radius(1), s.Background(s.Palette.Text))
					ui.Text(line)
				})
			}
		})
		for i, r := range rows {
			label := locales.ChartRankLine(r.Name, mine, say.Num(r.Me)+unit)
			if line != "" {
				label = locales.ChartRankLineTwo(r.Name, mine, say.Num(r.Me)+unit, line, say.Num(r.Others)+unit)
			}
			ui.Row().Label(label).Style(s.Gap(10), s.Align(s.Center), s.Height(32)).Children(func() {
				ui.Text(r.Name).Style(name, s.FontSize(15))
				ui.Box().Style(look.Rest, s.Height(14)).Children(func() {
					ui.Box().Style(s.Width(s.Percent(float32(max(r.Me/top*100, 0.8)))), s.Height(14), s.Radius(3), s.Background(look.Me), look.Reach(k, i, len(rows), 0))
					if line != "" {
						ui.Box().Style(s.Position(s.Absolute), s.Left(s.Percent(float32(r.Others/top*99))), s.Top(-3), s.Width(2), s.Height(20), s.Radius(1), s.Background(s.Palette.Text), look.Appear(k, i, len(rows)))
					}
				})
				ui.Text(say.Count(r.Me)+unit).Style(val, look.Bold)
				if line != "" {
					ui.Text(say.Count(r.Others)+unit).Style(val, look.Muted)
				}
			})
		}
	}), k)
}

// Peak 是話最多的那個小時。
func Peak(week [7][24]int) (day, hour int) {
	for d := range week {
		for h, n := range week[d] {
			if n > week[day][hour] {
				day, hour = d, h
			}
		}
	}
	return day, hour
}

// Punch 是一週的作息：點越大，那個時段講越多話。
func Punch(week [7][24]int) {
	day, hour := Peak(week)
	top := max(1, week[day][hour])
	size := func(n int) float32 { return max(3, 24*float32(math.Sqrt(float64(n)/float64(top)))) }
	k := look.Grow()
	look.WhenSeen(ui.Column().Style(s.Gap(2)).Children(func() {
		for row, d := range []int{1, 2, 3, 4, 5, 6, 0} {
			ui.Row().Style(s.Height(28), s.Align(s.Center)).Children(func() {
				ui.Text(say.WeekShort(d)).Style(s.Width(40), s.NoShrink(true), look.Muted, s.FontSize(13))
				for j := range 24 {
					h := (j + DayStart) % 24
					n := week[d][h]
					r := size(n)
					c := look.Me
					if n == 0 {
						c = look.Them
					}
					tip := locales.ChartPunchTip(say.WeekLong(d), say.HourMark(h), say.Msgs(n))
					ui.Box().Tooltip(tip).Style(s.Grow(1), s.Basis(0), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Box().Style(s.Width(r), s.Height(r), s.Radius(r/2), s.Background(c), ui.LivePose(func() s.Transform {
							return s.Transform{Scale: max(look.Part(k.Get(), j+row, 30), 0.001)}
						}))
					})
				}
			})
		}
		ui.Row().Style(s.Padding(4, 0, 0, 40), look.Muted, look.Tiny).Children(func() {
			for k := range 24 {
				t := ""
				if h := (k + DayStart) % 24; h%3 == 0 {
					t = say.HourMark(h)
				}
				ui.Text(t).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.TextAlign(s.Center), s.SingleLine(true), s.Overflow(s.Visible))
			}
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Justify(s.End), s.Margin(12, 0, 0, 0), look.Muted, look.Tiny).Children(func() {
			ui.Text(locales.ChartPunchKey())
			for _, n := range []int{max(1, top/10), max(1, top/3), top} {
				ui.Box().Style(s.Width(size(n)), s.Height(size(n)), s.Radius(size(n)/2), s.Background(look.Me), s.Margin(0, 0, 0, 10))
				ui.Text(locales.UnitMsgs(n, say.Count(float64(n))))
			}
		})
	}), k)
}

// trendTitle 把一個習慣的變化說成一句話。
func trendTitle(t tone.Trend, up bool) string {
	dir := say.ShiftDir(-1)
	if up {
		dir = say.ShiftDir(1)
	}
	name := strings.TrimSpace(t.Name)
	if strings.HasPrefix(t.ID, lang.EndPrefix) {
		return locales.ChartTrendEnding(dir, strings.Trim(strings.TrimPrefix(name, "句尾"), "「」"))
	}
	switch t.ID {
	case lang.Len:
		return locales.ChartTrendLength(dir)
	case lang.MixLatin:
		return locales.ChartTrendMix(dir)
	case lang.Haha, lang.Xiaosi, lang.LaughXD, lang.LaughWWW, lang.LaughHHH:
		return locales.ChartTrendType(dir, name)
	}
	return locales.ChartTrendUse(dir, say.NameIn(name))
}

// TrendLine 是一個習慣隨時間的變化。標題先講結論，縱軸寫清楚是什麼、多少，橫軸是日期。
func TrendLine(t tone.Trend, starts []int64) {
	first, last := t.Ends()
	long := t.ID == lang.Len
	what, unit, sum := locales.ChartPer100(), locales.UnitMsgsAxis(), locales.ChartTrendSum(say.Num(first), say.Num(last))
	if long {
		what, unit, sum = locales.ChartAvgLength(), locales.UnitCharsAxis(), locales.ChartLengthSum(say.Num(first), say.Num(last))
	}
	top := 0.0
	for _, v := range t.V {
		top = max(top, v)
	}
	y, ticks := axis(top, unit)
	n := len(t.V)
	at := func(i int) float32 { return (float32(i) + 0.5) / float32(n) }
	var bottom []chart.Tick
	for i, ms := range starts {
		if n <= 5 || i%2 == 0 {
			label := say.MonthTick(time.UnixMilli(ms))
			if starts[n-1]-starts[0] < 120*86400e3 {
				label = say.Md(time.UnixMilli(ms))
			}
			bottom = append(bottom, chart.Tick{At: at(i), Label: label})
		}
	}
	from, to := -1, -1
	for i, v := range t.V {
		if v >= 0 {
			if to = i; from < 0 {
				from = i
			}
		}
	}
	k := look.Grow()
	look.WhenSeen(ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
		ui.Text(trendTitle(t, last > first)).Style(look.H2, look.One)
		ui.Text(sum).Style(look.Muted, s.FontSize(13))
		ui.Text(what).Style(look.Muted, look.Tiny, s.Margin(14, 0, 8, 0))
		chart.Plot(chart.Axes{Left: ticks, Bottom: bottom, Gap: 8, Label: axisLabel}, func(area ui.Element) {
			area.Draw(gridLines(ticks)).Label(locales.UiJoin(trendTitle(t, last > first), sum))
			var ink ui.Element
			ink = ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), look.Fill).Draw(func(p *ui.Painter, r ui.Rect) {
				path, draw := new(ui.Path), ui.EaseInOut(k.Peek())
				for i, v := range t.V {
					if v < 0 {
						continue
					}
					if i == 0 || t.V[i-1] < 0 {
						path.MoveTo(chart.X(r, at(i)), chart.Y(r, y.At(v)))
					} else {
						path.LineTo(chart.X(r, at(i)), chart.Y(r, y.At(v)))
					}
				}
				p.StrokePath(path.Trim(0, draw), 2, look.Me)
				for i, v := range t.V { // 線走到哪，點就冒到哪
					size := 9 * min(max((draw*float32(n)-float32(i))*1.5, 0), 1)
					if v >= 0 && size > 0 {
						p.Fill(ui.Rect{X: chart.X(r, at(i)) - size/2, Y: chart.Y(r, y.At(v)) - size/2, W: size, H: size}, look.MeText, size/2)
					}
				}
			})
			ui.Watch(k.Get, func(_, _ float32) { ink.Repaint() })
			for i, v := range t.V {
				if i == from || i == to {
					chart.Anchor(at(i), y.At(v), s.Center, s.End, func() {
						ui.Text(say.Num(v)).Style(s.NoWrap(true), look.Tiny, look.Bold, s.TextColor(look.MeText), s.Padding(0, 0, 8, 0), s.FontFeatures("tnum"), look.Appear(k, i, n))
					})
				}
				tip := locales.ChartSince(say.ShortDay(starts[i]))
				if i+1 < n {
					tip = locales.UnitFromTo(say.ShortDay(starts[i]), say.ShortDay(starts[i+1]))
				}
				switch {
				case v < 0:
					tip = locales.UiJoin(tip, locales.ChartTooFew())
				case long:
					tip = locales.UiJoin(tip, locales.UnitChars(say.Num(v)))
				default:
					tip = locales.UiJoin(tip, locales.UnitMsgsText(say.Num(v)))
				}
				chart.Rect(chart.Span{Lo: float32(i) / float32(n), Hi: float32(i+1) / float32(n)}, chart.Span{Lo: 0, Hi: 1}).Tooltip(tip).Label(tip).Style(s.Hover(s.Background(s.RGBA(128, 128, 140, 0.1))))
			}
		}).Style(s.Height(168), s.Width(s.Fill))
	}), k)
}
