package charts

import (
	"fmt"
	"slices"
	"time"

	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 活躍日曆 ----------

// YearMap 是一整年，一格一天，直的是星期，橫的是月份。
type YearMap struct {
	Title, Sub string
	Year       int
	Days       []int     // 第 0 個是 1 月 1 日，那天幾則
	From, To   time.Time // 匯出檔裡的第一天和最後一天，外面的格子是「沒有資料」，不是沒說話
	today      time.Time // 之後的格子是「還沒到」。不給就是今天
	Mine       bool      // 只算你說的話，用橘色
	Pick       func(day time.Time)
	Print      float32
}

func (c YearMap) len() int { return c.day(0).AddDate(1, 0, -1).YearDay() }

func (c YearMap) day(i int) time.Time { return time.Date(c.Year, 1, 1+i, 0, 0, 0, 0, time.Local) }

// Cell 是第 i 天在第幾欄、第幾列。星期一在最上面。
func (c YearMap) Cell(i int) (col, row int) {
	k := (int(c.day(0).Weekday())+6)%7 + i
	return k / 7, k % 7
}

func (c YearMap) at(col, row int) int {
	i := col*7 + row - (int(c.day(0).Weekday())+6)%7
	if row < 0 || row > 6 || i < 0 || i >= c.len() {
		return -1
	}
	return i
}

const (
	NoData = -1
	NotYet = -2
)

// count 是第 i 天幾則，或是沒有資料、還沒到。
func (c YearMap) count(i int) int {
	key := func(t time.Time) int { return t.Year()*1000 + t.YearDay() }
	today := c.today
	if today.IsZero() {
		today = time.Now()
	}
	switch d := key(c.day(i)); {
	case d > key(today):
		return NotYet
	case i >= len(c.Days), !c.From.IsZero() && d < key(c.From), !c.To.IsZero() && d > key(c.To):
		return NoData
	}
	return c.Days[i]
}

// whose 是句子裡挑說法用的：只算你，還是所有人。
func (c YearMap) whose() string {
	if c.Mine {
		return "you"
	}
	return "all"
}

func (c YearMap) tell(i int) string {
	switch n := c.count(i); n {
	case NotYet:
		return locales.ChartNotYet()
	case NoData:
		return locales.ChartNoData()
	case 0:
		return locales.ChartQuietDay(c.whose())
	default:
		return locales.ChartDayCount(c.whose(), n, say.Commas(float64(n)))
	}
}

// Shades 把每天的則數分成最多四階，傳回每一階從幾則開始。門檻都是整齊的數字，最深的只留給特別多話的日子。
func Shades(days []int) []int {
	var some []int
	for _, n := range days {
		if n > 0 {
			some = append(some, n)
		}
	}
	if len(some) == 0 {
		return nil
	}
	slices.Sort(some)
	out := []int{1}
	for _, q := range []float64{0.35, 0.68, 0.92} {
		v, neat := some[int(q*float64(len(some)-1))], 1
		for unit := 1; unit <= v; unit *= 10 {
			for _, k := range []int{1, 2, 3, 5, 8} {
				if k*unit <= v {
					neat = k * unit
				}
			}
		}
		if neat > out[len(out)-1] {
			out = append(out, neat)
		}
	}
	return out
}

// Shade 是 n 則在第幾階，沒說話是 0。階數少的時候挑隔開一點的顏色，才分得出來。
func Shade(steps []int, n int) int {
	k := 0
	for k < len(steps) && n >= steps[k] {
		k++
	}
	if k == 0 {
		return 0
	}
	return 4 - (len(steps)-k)*max(1, 3/max(len(steps)-1, 1))
}

func (c YearMap) Draw() {
	const top = 20
	left := float32(26)
	if say.English() { // Mon、Wed 比一個字寬
		left = 34
	}
	total := c.len()
	lastCol, _ := c.Cell(total - 1)
	cols := float32(lastCol + 1)
	counts := make([]int, total)
	spoke, best := 0, 0
	kinds := map[int]bool{}
	for i := range counts {
		counts[i] = c.count(i)
		kinds[min(counts[i], 1)] = true
		if counts[i] > 0 {
			spoke++
		}
		if counts[i] > counts[best] {
			best = i
		}
	}
	steps := Shades(counts)
	box := func(r ui.Rect, i int, size float32) ui.Rect {
		col, row := c.Cell(i)
		pitch := r.W / cols
		w := (pitch - max(1.5, pitch*0.16)) * size
		return ui.Rect{X: r.X + (float32(col)+0.5)*pitch - w/2, Y: r.Y + (float32(row)+0.5)*pitch - w/2, W: w, H: w}
	}
	paint := func(p *ui.Painter, b ui.Rect, n int) {
		switch n {
		case NotYet: // 還沒到的只留一個小點
			d := max(b.W*0.2, 2)
			p.Fill(ui.Rect{X: b.X + (b.W-d)/2, Y: b.Y + (b.H-d)/2, W: d, H: d}, s.Palette.BorderStrong, d/2)
		case NoData: // 沒有資料的是空心的
			p.Border(b, look.OnC, 1, b.W*0.22)
		case 0:
			p.Fill(b, look.Them, b.W*0.22)
		default:
			p.Fill(b, Tint(c.Mine, Shade(steps, n)), b.W*0.22)
		}
	}

	Section(c.Title, c.Sub)
	k, at := GrowIn(c.Print), ui.NewSignal(-1)
	summary := locales.ChartYearSummary(fmt.Sprint(c.Year), spoke)
	if spoke > 0 {
		summary = locales.ChartYearSummaryBest(fmt.Sprint(c.Year), spoke, say.FullDay(c.day(best)), c.tell(best))
	}
	look.WhenSeen(ui.Column().Style(s.Width(s.Fill), s.MaxWidth(left+cols*18)).Children(func() {
		ui.Row().Style(s.Align(s.Stretch)).Children(func() {
			ui.Box().Style(s.Width(left), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
				pitch := (r.H - top) / 7
				for row := 0; row < 7; row += 2 { // 一三五日，寫滿會擠在一起
					l := p.ShapeText(say.WeekMark((row+1)%7), s.FontSize(12), 0)
					p.Text(l, r.X, r.Y+top+(float32(row)+0.5)*pitch-l.Height/2, s.Palette.TextMuted)
				}
			})
			ui.Column().Style(look.Rest).Children(func() {
				ui.Box().Style(s.Height(top)).Draw(func(p *ui.Painter, r ui.Rect) {
					for m := time.January; m <= time.December; m++ {
						col, _ := c.Cell(time.Date(c.Year, m, 1, 0, 0, 0, 0, time.Local).YearDay() - 1)
						p.Text(p.ShapeText(say.MonthName(time.Date(c.Year, m, 1, 0, 0, 0, 0, time.Local)), s.FontSize(12), 0), r.X+float32(col)*r.W/cols, r.Y, s.Palette.TextMuted)
					}
				})
				var grid, ring, ink ui.Element
				grid = ui.Box().Style(s.Width(s.Fill), s.AspectRatio(cols/7)).Children(func() {
					layer := s.Of(s.Position(s.Absolute), s.Left(0), s.Top(0), look.Fill)
					ink = ui.Box().Style(layer).Draw(func(p *ui.Painter, r ui.Rect) {
						for i, n := range counts {
							col, _ := c.Cell(i)
							t := look.Part(k.Peek(), col, int(cols))
							if n > 0 && t < 1 { // 有說話的格子一欄一欄冒出來
								paint(p, box(r, i, 1), 0)
							}
							if n <= 0 {
								paint(p, box(r, i, 1), n)
							} else if t > 0 {
								paint(p, box(r, i, t), n)
							}
						}
					})
					ui.Watch(k.Get, func(_, _ float32) { ink.Repaint() })
					if c.Print > 0 {
						return
					}
					ring = ui.Box().Style(layer).Draw(func(p *ui.Painter, r ui.Rect) {
						if i := at.Peek(); i >= 0 {
							b := box(r, i, 1)
							p.Border(ui.Rect{X: b.X - 2, Y: b.Y - 2, W: b.W + 4, H: b.H + 4}, s.Palette.Text, 2, b.W*0.22+2)
						}
					})
					ui.Watch(at.Get, func(_, _ int) { ring.Repaint() })
					ui.DynamicOn(at.Get, func(i int) {
						if i < 0 {
							return
						}
						col, row := c.Cell(i)
						TipBox((float32(col)+0.5)/cols, 1-(float32(row)+0.5)/7, 12, say.FullDay(c.day(i)), c.tell(i))
					})
				})
				if c.Print > 0 {
					grid.Label(summary)
					return
				}
				ctx := ui.Current()
				grid.Label(func() string {
					if i := at.Get(); i >= 0 {
						return locales.UiJoin(say.FullDay(c.day(i)), c.tell(i))
					}
					return summary
				}).OnPointerMove(func(x, y float32) {
					pitch := grid.LayoutBounds().W / cols
					if pitch > 0 {
						at.Set(c.at(int(x/pitch), int(y/pitch)))
					}
				}).OnHover(func(in bool) {
					if !in {
						at.Set(-1)
					}
				})
				open := func() bool {
					i := at.Peek()
					if c.Pick == nil || i < 0 || counts[i] <= 0 {
						return false
					}
					c.Pick(c.day(i))
					return true
				}
				// 上下是前一天、後一天，左右是前一週、後一週
				grid.Focusable().OnFocus(func(in bool) {
					if !in {
						at.Set(-1)
					}
				}).OnKey(func(e ui.KeyEvent) bool {
					step, ok := map[ui.Key]int{ui.KeyLeft: -7, ui.KeyRight: 7, ui.KeyUp: -1, ui.KeyDown: 1, ui.KeyHome: -total, ui.KeyEnd: total}[e.Key]
					switch i := at.Peek(); {
					case e.Mods != 0:
						return false
					case e.Key == ui.KeyEnter || e.Key == ui.KeySpace:
						return open()
					case e.Key == ui.KeyEscape && i >= 0:
						at.Set(-1)
						return true
					case !ok:
						return false
					case i < 0:
						at.Set(best)
					default:
						at.Set(min(max(i+step, 0), total-1))
					}
					ctx.Announce(locales.UiJoin(say.FullDay(c.day(at.Peek())), c.tell(at.Peek())))
					return true
				})
				if c.Pick != nil {
					grid.OnClick(func() { open() }).Style(s.Cursor(func() s.CursorShape {
						if i := at.Get(); i >= 0 && counts[i] > 0 {
							return s.CursorPointer
						}
						return s.CursorDefault
					}))
				}
			})
		})
		// 圖例：每個顏色代表幾則，都寫出來
		ui.Row().Style(s.Wrap(true), s.GapX(14), s.GapY(4), s.Align(s.Center), s.Margin(12, 0, 0, left), look.Muted, look.Tiny).Children(func() {
			key := func(n int, text string) {
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoWrap(true)).Children(func() {
					ui.Box().Style(s.Width(12), s.Height(12), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) { paint(p, r, n) })
					ui.Text(text).Style(s.FontFeatures("tnum"))
				})
			}
			ui.Text(locales.ChartDayKey(c.whose()))
			if kinds[0] {
				key(0, say.Msgs(0))
			}
			for i, n := range steps {
				switch {
				case i == len(steps)-1:
					key(n, locales.ChartOrMore(say.Commas(float64(n))))
				case steps[i+1] == n+1:
					key(n, say.Msgs(n))
				default:
					key(n, locales.UnitMsgsText(say.Commas(float64(n))+"–"+say.Commas(float64(steps[i+1]-1))))
				}
			}
			if kinds[NoData] {
				key(NoData, locales.ChartNoDataKey())
			}
			if kinds[NotYet] {
				key(NotYet, locales.ChartNotYet())
			}
		})
	}), k)
}
