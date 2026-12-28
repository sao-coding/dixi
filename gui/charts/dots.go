package charts

import (
	"math"
	"time"

	"dixi/gui/say"
	"dixi/internal/tone"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// DayStart 是圖的最上面，凌晨 5 點：熬夜的訊息才會跟前一晚連在一起。
const DayStart = 5

func dotY(ms int64) float32 {
	t := time.UnixMilli(ms)
	return float32(((t.Hour()-DayStart+24)%24)*60+t.Minute()) / (24 * 60)
}

// dotMap 是點圖的座標。
type dotMap struct {
	T0, T1       int64
	Left, bottom float32
}

func MapOf(dots []tone.Dot, left, bottom float32) dotMap {
	return dotMap{dots[0].T, dots[len(dots)-1].T + 1, left, bottom}
}

func (m dotMap) X(ms int64, b ui.Rect) float32 {
	return b.X + m.Left + float32(float64(ms-m.T0)/float64(m.T1-m.T0))*(b.W-m.Left-6)
}

func (m dotMap) Y(ms int64, b ui.Rect) float32 { return b.Y + dotY(ms)*(b.H-m.bottom) }

func (m dotMap) Axes(p *ui.Painter, b ui.Rect) {
	for _, k := range []int{6, 12, 18, 24} {
		yy := b.Y + float32((k-DayStart+24)%24)/24*(b.H-m.bottom)
		p.Line(b.X+m.Left, yy, b.X+b.W, yy, 1, s.Palette.Border)
		p.Text(p.ShapeText(say.HourMark(k), s.Of(s.FontSize(12)), 0), b.X, yy-8, s.Palette.TextMuted)
	}
	// 月份：放得下幾個就寫幾個
	first := time.UnixMilli(m.T0)
	months := int(float64(m.T1-m.T0)/(30.4*86400e3)) + 1
	step := max(1, int(math.Ceil(float64(months)/float64((b.W-m.Left)/76))))
	for t, last := time.Date(first.Year(), first.Month(), 1, 0, 0, 0, 0, time.Local), float32(-99); t.UnixMilli() < m.T1; t = t.AddDate(0, step, 0) {
		xx := max(b.X+m.Left, m.X(t.UnixMilli(), b))
		if xx-last < 60 || xx > b.X+b.W-50 {
			continue
		}
		last = xx
		p.Text(p.ShapeText(say.MonthTick(t), s.Of(s.FontSize(12)), 0), xx, b.Y+b.H-m.bottom+5, s.Palette.TextMuted)
	}
}

func (m dotMap) Paint(p *ui.Painter, b ui.Rect, dots []tone.Dot, size float32, c s.Color) {
	for _, d := range dots {
		p.Fill(ui.Rect{X: m.X(d.T, b) - size/2, Y: m.Y(d.T, b) - size/2, W: size, H: size}, c, size/2)
	}
}

// Grain 是點的大小和濃淡。點很多就畫小、畫淡，疊起來的深淺就是密度。
func Grain(n int) (size, alpha float32) {
	switch {
	case n > 70000:
		return 1.6, 0.25
	case n > 25000:
		return 2, 0.35
	case n > 6000:
		return 2.8, 0.55
	}
	return 3, 0.75
}

// DotBox 是以 (cx, cy) 為中心、直徑 d 的點，邊緣對齊螢幕像素。
// 點和外圈各自對齊的話，寬度一個奇數一個偶數就會差半格，圈看起來是歪的；外圈一律用 Around 從點放大。
func DotBox(scale, cx, cy, d float32) ui.Rect {
	if scale <= 0 {
		scale = 1
	}
	snap := func(v float32) float32 { return float32(math.Round(float64(v*scale))) / scale }
	d = max(snap(d), 1/scale)
	return ui.Rect{X: snap(cx - d/2), Y: snap(cy - d/2), W: d, H: d}
}

// Around 是點往外 gap 的外框，四邊一樣寬。gap 用整數。
func Around(r ui.Rect, gap float32) ui.Rect {
	return ui.Rect{X: r.X - gap, Y: r.Y - gap, W: r.W + 2*gap, H: r.H + 2*gap}
}
