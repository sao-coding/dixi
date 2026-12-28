package charts

import (
	"fmt"
	"math"
	"slices"
	"time"

	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
)

// ---------- 每月時間軸 ----------

// MonthFlag 是時間軸上插的一支旗子，例如「第一則」。有 to 的是一段時間，例如「最長一次沉默」。
type MonthFlag struct {
	At, To     time.Time
	Name, Text string // 兩行字，例如「最熱鬧的月份」「2021 年 8 月，2,341 則」
}

// MonthLine 是每個月幾則，可以跨很多年。
type MonthLine struct {
	Title, Sub   string
	What, Unit   string    // 縱軸是什麼、數字後面接什麼。都不給就是「每個月幾則訊息」「則」
	From         time.Time // 第一個月
	Mine, Others []int     // 每個月你和別人各幾則，疊起來就是全部。只有一種就只給一種
	Other        string    // 灰色的是誰，例如「對方」「其他人」
	Flags        []MonthFlag
	Height       float32              // 長條最高多高，不給是 170。旗子另外算
	Pick         func(when time.Time) // 點長條是那個月的 1 號，點旗子是旗子那天
	print        float32
}

func (c MonthLine) n() int { return max(len(c.Mine), len(c.Others)) }

func (c MonthLine) month(i int) time.Time {
	return time.Date(c.From.Year(), c.From.Month()+time.Month(i), 1, 0, 0, 0, 0, time.Local)
}

func (c MonthLine) both(i int) (mine, others int) {
	if i < len(c.Mine) {
		mine = c.Mine[i]
	}
	if i < len(c.Others) {
		others = c.Others[i]
	}
	return mine, others
}

// where 是一個日子在橫軸上的位置，0 到 1。
func (c MonthLine) where(t time.Time) float32 {
	i := (t.Year()-c.From.Year())*12 + int(t.Month()-c.From.Month())
	days := time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.Local).Day()
	return min(max((float32(i)+float32(t.Day()-1)/float32(days))/float32(c.n()), 0), 1)
}

// sum 是「1,234 則」。自己給了 unit 的照它的。
func (c MonthLine) sum(n int) string {
	if c.Unit == "" {
		return say.Msgs(n)
	}
	return say.Commas(float64(n)) + c.Unit
}

func (c MonthLine) tell(i int) (head, text string) {
	m, o := c.both(i)
	head, text = say.MonthYear(c.month(i)), c.sum(m+o)
	if len(c.Mine) > 0 && len(c.Others) > 0 && m+o > 0 {
		text = locales.ChartMonthSplit(text, say.Commas(float64(m)), c.Other, say.Commas(float64(o)))
	}
	return head, text
}

// years 是橫軸。跨好幾年就在每一年的中間寫年份，只有一年多就寫月份。
func (c MonthLine) years(w float32) (ts []chart.Tick, lines []float32) {
	n := c.n()
	pitch := w / float32(n)
	if n <= 18 {
		step := max(1, int(math.Ceil(float64(46/pitch))))
		for i := 0; i < n; i += step {
			label := say.MonthName(c.month(i))
			if i == 0 || c.month(i).Month() < time.Month(step+1) {
				label = say.MonthTick(c.month(i))
			}
			ts = append(ts, chart.Tick{At: (float32(i) + 0.5) / float32(n), Label: label})
		}
		return ts, nil
	}
	step := max(1, int(math.Ceil(float64(40/(pitch*12)))))
	for i := 0; i < n; {
		next := i + 13 - int(c.month(i).Month())
		if i > 0 {
			lines = append(lines, float32(i)/float32(n))
		}
		if y := c.month(i).Year(); float32(min(next, n)-i)*pitch >= 32 || step > 1 && (y-c.From.Year())%step == 0 && i > 0 && float32(n-i)*pitch > 24 {
			ts = append(ts, chart.Tick{At: float32(i+min(next, n)) / 2 / float32(n), Label: fmt.Sprint(y)})
		}
		i = next
	}
	return ts, lines
}

// flagSpot 是一支旗子的字放哪裡。lane 0 最靠近長條。
type flagSpot struct {
	left float32
	lane int
}

// plantFlags 替旗子排位置：字不互相重疊，旗桿也盡量不穿過別人的字。x 是旗桿，w 是字寬，full 是圖寬。
func plantFlags(x, w []float32, full float32) (best []flagSpot, lanes int) {
	n := len(x)
	if n == 0 {
		return nil, 0
	}
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return int(math.Copysign(1, float64(x[b]-x[a]))) })
	score := math.MaxInt
	try := func(order []int, flip int) {
		out, high, cost := make([]flagSpot, n), 0, 0
		for done, i := range order {
			left := x[i] + 2 // 讓開旗桿
			if flip>>i&1 == 1 {
				left, cost = x[i]-w[i]-2, cost+1
			}
			if left < 0 || left+w[i] > full {
				left, cost = min(max(left, 0), max(full-w[i], 0)), cost+3
			}
			lane := 0
			for _, j := range order[:done] { // 從下往上找第一個空位，跟誰重疊就排到它上面
				if left < out[j].left+w[j]+10 && out[j].left < left+w[i]+10 {
					lane = max(lane, out[j].lane+1)
				}
			}
			for _, j := range order[:done] { // 旗桿穿過下面的字
				if out[j].lane < lane && x[i] > out[j].left+1 && x[i] < out[j].left+w[j]-1 {
					cost += 100
				}
				if out[j].lane > lane && x[j] > left+1 && x[j] < left+w[i]-1 {
					cost += 100
				}
			}
			out[i], high = flagSpot{left, lane}, max(high, lane+1)
		}
		if cost += high * 10; cost < score {
			best, lanes, score = out, high, cost
		}
	}
	if n > 5 { // 旗子很多時全部試過太慢，從右邊排過來就好
		try(order, 0)
		return best, lanes
	}
	var all func(k int)
	all = func(k int) {
		if k == n {
			for flip := range 1 << n {
				try(order, flip)
			}
			return
		}
		for i := k; i < n; i++ {
			order[k], order[i] = order[i], order[k]
			all(k + 1)
			order[k], order[i] = order[i], order[k]
		}
	}
	all(0)
	return best, lanes
}

const flagH = 40

func (c MonthLine) Draw() {
	n := c.n()
	if c.What == "" {
		c.What = locales.ChartPerMonth()
	}
	if c.Height == 0 {
		c.Height = 170
	}
	Section(c.Title, c.Sub)
	if n == 0 {
		look.Para(locales.ChartNoMessages()).Style(look.Muted)
		return
	}
	top, sum, best := 0, 0, 0
	for i := range n {
		m, o := c.both(i)
		if m+o > top {
			top, best = m+o, i
		}
		sum += m + o
	}
	unit := c.Unit
	if unit == "" {
		unit = locales.UnitMsgsAxis()
	}
	scaleY, ticks := axis(float64(top), unit)
	side := float32(0)
	for i := range ticks {
		ticks[i].Label = say.Commas(ticks[i].Value) + unit
		side = max(side, textWide(ticks[i].Label, s.Of(look.Tiny, s.FontFeatures("tnum"))))
	}

	// 旗子要排幾層跟圖多寬有關，寬度變了就重排
	x, w := make([]float32, len(c.Flags)), make([]float32, len(c.Flags))
	for i, f := range c.Flags {
		x[i] = c.where(f.At)
		if !f.To.IsZero() {
			x[i] = (x[i] + c.where(f.To)) / 2
		} else {
			x[i] = (float32(int(x[i]*float32(n)+0.001)) + 0.5) / float32(n) // 對準長條的中間
		}
		w[i] = min(max(textWide(f.Name, s.Of(look.Tiny, look.Bold)), textWide(f.Text, s.Of(look.Tiny, s.FontFeatures("tnum"))))+17, 280)
	}
	var area ui.Element
	size := ui.NewSignal(float32(600))
	if c.print > 0 {
		size = ui.NewSignal(c.print - side - 10)
	}
	var was float32
	var spots []flagSpot
	var lanes int
	put := func(full float32) ([]flagSpot, float32) {
		if full != was {
			at := slices.Clone(x)
			for i := range at {
				at[i] *= full
			}
			was = full
			spots, lanes = plantFlags(at, w, full)
		}
		return spots, float32(lanes) * flagH
	}
	const foot = 26 // 橫軸的字和它上面的空隙
	low := func(full float32) float32 { _, h := put(full); return c.Height / (c.Height + h) }

	ui.Row().Style(s.Align(s.Center), s.Gap(16), s.Margin(0, 0, 10, 0)).Children(func() {
		ui.Text(c.What).Style(look.Muted, look.Tiny, look.Rest)
		if len(c.Mine) > 0 && len(c.Others) > 0 {
			ui.Row().Style(s.Gap(16), look.Muted, look.Tiny).Children(func() { // 圖例跟長條同一個顏色
				for i, n := range []string{locales.NameYou(), c.Other} {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Box().Style(s.Width(9), s.Height(9), s.Radius(2), s.Background([]s.Color{look.Me, s.Palette.BorderStrong}[i]))
						ui.Text(n)
					})
				}
			})
		}
	})
	k, at := GrowIn(c.print), ui.NewSignal(-1)
	xs := make([]float32, n)
	for i := range xs {
		xs[i] = (float32(i) + 0.5) / float32(n)
	}
	axes := chart.Axes{Gap: 8, Label: axisLabel, Ticks: func(where chart.Side) []chart.Tick {
		full := size.Get()
		switch where {
		case chart.Left:
			out := slices.Clone(ticks)
			for i := range out {
				out[i].At *= low(full)
			}
			return out
		case chart.Bottom:
			ts, _ := c.years(full)
			return ts
		}
		return nil
	}}
	look.WhenSeen(chart.Plot(axes, func(el ui.Element) {
		area = el
		area.Draw(func(p *ui.Painter, r ui.Rect) {
			_, h := put(size.Peek())
			b := ui.Rect{X: r.X, Y: r.Y + h, W: r.W, H: r.H - h} // 長條的範圍，上面留給旗子
			for _, f := range c.Flags {
				if !f.To.IsZero() {
					x0, x1 := chart.X(b, c.where(f.At)), chart.X(b, c.where(f.To))
					p.Fill(ui.Rect{X: x0, Y: b.Y, W: max(x1-x0, 2), H: b.H}, s.RGBA(128, 128, 140, 0.13), 3)
				}
			}
			for _, t := range ticks {
				y := chart.Y(b, t.At)
				p.Line(r.X, y, r.X+r.W, y, 1, s.Palette.Border)
			}
			_, lines := c.years(r.W)
			for _, f := range lines {
				p.Line(chart.X(b, f), b.Y+b.H, chart.X(b, f), b.Y+b.H+5, 1, s.Palette.BorderStrong)
			}
			pitch := b.W / float32(n)
			bar := min(pitch*0.72, 34)
			if pitch < 5 {
				bar = max(pitch-1, 1)
			}
			for i := range n {
				m, o := c.both(i)
				if m+o == 0 {
					continue
				}
				t := look.Part(k.Peek(), i, n)
				full := scaleY.At(float64(m+o)) * b.H
				full = max(full, 1.5) * t // 再少也看得到有一點
				mine := full * float32(m) / float32(m+o)
				left := b.X + (float32(i)+0.5)*pitch - bar/2
				round := min(bar/4, 3)
				if o > 0 {
					p.FillRadii(ui.Rect{X: left, Y: b.Y + b.H - full, W: bar, H: full - mine}, [4]float32{round, round, 0, 0}, s.Palette.BorderStrong)
					round = 0
				}
				if m > 0 {
					p.FillRadii(ui.Rect{X: left, Y: b.Y + b.H - mine, W: bar, H: mine}, [4]float32{round, round, 0, 0}, look.Me)
				}
			}
			spots, _ := put(size.Peek())
			show := look.Part(k.Peek(), 1, 2)
			for i, f := range c.Flags { // 旗桿
				if i >= len(spots) || show == 0 {
					continue
				}
				px := min(max(r.X+x[i]*r.W, r.X+0.5), r.X+r.W-0.5)
				from, to := b.Y-float32(spots[i].lane+1)*flagH, b.Y+4
				if f.To.IsZero() {
					m, o := c.both(min(int(x[i]*float32(n)), n-1))
					to = b.Y + b.H - max(scaleY.At(float64(m+o))*b.H, 1.5) - 3
				}
				p.Line(px, from+2, px, from+2+(max(to, from+flagH)-from-2)*show, 1, s.Palette.TextMuted)
			}
		})
		ui.Watch(k.Get, func(_, _ float32) { area.Repaint() })
		if c.print == 0 {
			got := area.Size()
			ui.Watch(got.Get, func(now, _ ui.Size) {
				if now.Width > 0 {
					size.Set(now.Width)
				}
			})
		}
		for i, f := range c.Flags {
			name, end := locales.UiJoin(f.Name, f.Text), func() bool { // 旗桿在字的右邊
				at, _ := put(size.Get())
				return x[i]*size.Get() > at[i].left+w[i]/2
			}
			attr := s.Of(s.Position(s.Absolute), s.Width(w[i]), s.Height(flagH-4), s.Direction(s.Vertical), s.Justify(s.Center), s.Padding(0, 8), s.Background(s.Palette.Background), s.ZIndex(1),
				s.Left(func() float32 { at, _ := put(size.Get()); return at[i].left }),
				s.Top(func() float32 { at, h := put(size.Get()); return h - float32(at[i].lane+1)*flagH }),
				s.When(end, s.Of(s.Align(s.End))), look.Appear(k, 1, 2))
			body := func() {
				ui.Text(f.Name).Style(look.Tiny, look.Bold, look.One, s.LineHeight(1.4))
				ui.Text(f.Text).Style(look.Tiny, look.Muted, look.One, s.LineHeight(1.4), s.FontFeatures("tnum"))
			}
			if c.Pick == nil || c.print > 0 {
				ui.Column().Label(name).Style(attr, s.Align(s.Start)).Children(body)
			} else {
				ui.ButtonBase().Label(name).Tooltip(locales.ChartSeeDay()).Style(attr, s.Align(s.Start), s.Radius(6), s.Hover(s.Background(look.Hover)), s.When(end, s.Of(s.Align(s.End)))).OnClick(func() { c.Pick(f.At) }).Children(body)
			}
		}
		head, text := c.tell(best)
		label := locales.ChartMonthsSummary(c.What, say.MonthYear(c.month(0)), say.MonthYear(c.month(n-1)), c.sum(sum), head, text)
		if c.print > 0 {
			area.Label(label)
			return
		}
		chart.Select(area, chart.Selection{Index: at, Label: label, Xs: func() []float32 { return xs }, Describe: func(i int) string { a, b := c.tell(i); return locales.UiJoin(a, b) }})
		if c.Pick != nil {
			area.OnClick(func() {
				if i := at.Peek(); i >= 0 {
					c.Pick(c.month(i))
				}
			}).Style(s.Cursor(s.CursorPointer))
		}
		ui.DynamicOn(at.Get, func(i int) {
			if i < 0 {
				return
			}
			y := low(size.Peek())
			chart.Rect(chart.Span{Lo: float32(i) / float32(n), Hi: float32(i+1) / float32(n)}, chart.Span{Lo: 0, Hi: y}).PassThrough(true).Style(s.Background(s.RGBA(128, 128, 140, 0.16)), s.MinWidth(3))
			head, text := c.tell(i)
			TipBox(xs[i], y, 8, head, text)
		})
	}).Style(s.Width(s.Fill), s.Height(func() float32 { _, h := put(size.Get()); return c.Height + h + foot })), k)
}
