package charts

import (
	"fmt"
	"math"

	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 跨年聊天時段與星期幾變化 ----------

var WeekOrder = []int{1, 2, 3, 4, 5, 6, 0} // 週一到週日，跟 punch 一樣

func niceTop4(v float64) float64 {
	for _, c := range []float64{4, 8, 12, 16, 20, 24, 28, 32, 40, 48, 60, 80, 100} {
		if v <= c {
			return c
		}
	}
	return 100
}

func heatLevel(cnt int, pct, top float64) int {
	if cnt <= 0 || pct <= 0 {
		return 0
	}
	step := top / 4
	return min(4, max(1, int(math.Ceil(pct/step))))
}

func heatColor(mine bool, lv int) s.Color {
	if lv == 0 {
		return look.Them
	}
	if mine {
		return Tint(true, lv)
	}
	// 中性單色明度階梯：淺色主題用深炭灰透明度階梯、深色主題用暖白 #F4F4F5 透明度階梯。
	i := min(max(lv, 1), 4) - 1
	la := [4]float32{0.22, 0.42, 0.64, 0.86}[i]
	da := [4]float32{0.28, 0.46, 0.66, 0.86}[i]
	return s.LightDark(s.Hex("#18181b").Alpha(la), s.Hex("#f4f4f5").Alpha(da))
}

func HeatTextColor(mine bool, lv int) s.Color {
	if !mine {
		switch lv {
		case 0, 1:
			return s.Palette.Text
		case 2:
			return s.LightDark(s.Hex("#17171a"), s.Hex("#ffffff"))
		default:
			return s.LightDark(s.Hex("#ffffff"), s.Hex("#121214"))
		}
	}
	switch lv {
	case 0, 1, 2:
		return s.Palette.Text
	case 3:
		return s.LightDark(s.Hex("#17171a"), s.Hex("#121214"))
	default:
		return s.LightDark(s.Hex("#ffffff"), s.Hex("#121214"))
	}
}

// heatLegend 畫出占各列訊息百分比的五階色塊圖例。
func heatLegend(top float64, onlyMe, showMineBar bool) {
	step := top / 4
	label := locales.HoursKey()
	if showMineBar {
		label = locales.HoursKeyMain()
	}
	ui.Row().Style(s.Wrap(true), s.GapX(10), s.GapY(4), s.Align(s.Center), look.Muted, look.Tiny).Children(func() {
		ui.Text(label)
		item := func(mine bool, lv int, text string) {
			ui.Row().Style(s.Gap(5), s.Align(s.Center), s.NoWrap(true)).Children(func() {
				ui.Box().Style(s.Width(11), s.Height(11), s.Radius(2.5), s.NoShrink(true), s.Background(heatColor(mine, lv)))
				ui.Text(text).Style(s.FontFeatures("tnum"))
			})
		}
		item(onlyMe, 0, "0%")
		item(onlyMe, 1, fmt.Sprintf("≤%s%%", say.Num(step)))
		item(onlyMe, 2, fmt.Sprintf("≤%s%%", say.Num(step*2)))
		item(onlyMe, 3, fmt.Sprintf("≤%s%%", say.Num(step*3)))
		item(onlyMe, 4, locales.HoursAbove(say.Num(step*3)+"%"))
		if showMineBar {
			item(true, 4, locales.HoursKeyYou())
		}
	})
}

type YearHoursSpec struct {
	Ys      []tone.YearHours
	mine    tone.YearHours
	where   string
	OnlyMe  bool
	Title   string
	Sub     string
	Print   float32
	compact int
}

func hoursMineOmittedNote(mineN int) string {
	if mineN <= 0 {
		return locales.HoursNoneHere()
	}
	return locales.HoursFewHere(mineN, tone.MinYearHourMsgs)
}

func HoursSubtitle(spec YearHoursSpec) string {
	var out string
	if !spec.OnlyMe {
		if spec.mine.N < tone.MinYearHourMsgs {
			out = hoursMineOmittedNote(spec.mine.N)
		} else {
			out = say.HoursCompareNote(spec.Ys, spec.mine, spec.where)
		}
	}
	if out != "" && spec.Sub != "" {
		return locales.UiThen(out, spec.Sub)
	}
	if out != "" {
		return out
	}
	return spec.Sub
}

func PersonHoursSpec(p *tone.Person) (YearHoursSpec, bool) {
	ys := tone.ComparableYearHours(p.YearHours, tone.MinYearHourMsgs)
	if len(ys) < 2 {
		return YearHoursSpec{}, false
	}
	onlyMe := p.OnlyMe() || p.Theirs == 0
	var where, what string
	switch {
	case p.OnlyMe():
		what = "alone"
	case p.Theirs == 0 && p.Room:
		what = "quietRoom"
	case p.Theirs == 0:
		what = "quietPerson"
	case say.HasChannels(p):
		where, what = say.AtServer, "server"
	case p.Room:
		where, what = say.AtRoom, "room"
	default:
		where, what = say.AtUs, "us"
	}
	title := say.RoomHoursConclusion(ys, where)
	if title == "" {
		return YearHoursSpec{}, false
	}
	return YearHoursSpec{Ys: ys, mine: p.MyHourSummary(), where: where, OnlyMe: onlyMe, Title: title, Sub: locales.HoursWhat(what)}, true
}

const MinCardHourMsgs = 50 // 總訊息太少時，長圖不放聊天時段區

// cardYearHeatmap 把多年份熱度圖畫在分享長圖下方（選配「加上每年的熱度圖」打勾時才顯示）。
func DrawCardYearHeatmap(ys []tone.YearHours, mine tone.YearHours, where string, onlyMe bool, print float32, compact int) {
	if len(ys) < 2 {
		return
	}
	spec := YearHoursSpec{
		Ys:      ys,
		mine:    mine,
		where:   where,
		OnlyMe:  onlyMe,
		Sub:     locales.HoursCardSub(),
		Print:   print,
		compact: compact,
	}
	if sub := HoursSubtitle(spec); sub != "" {
		ui.Text(sub).Style(look.Muted, look.Tiny, s.Margin(12, 0, 6, 0))
	}
	if compact >= 2 && len(spec.Ys) > 6 {
		spec.Ys = append([]tone.YearHours{spec.Ys[0]}, spec.Ys[len(spec.Ys)-5:]...)
	}
	DrawYearHoursPrintSpec(spec)
}

type SummaryBarRow struct {
	Name string
	Mine bool
	Data tone.YearHours
}

func summaryBarLegend(hasMine, hasOther bool, otherLabel string) {
	ui.Row().Style(s.Wrap(true), s.GapX(12), s.GapY(4), s.Align(s.Center), look.Muted, look.Tiny).Children(func() {
		ui.Text(locales.HoursBarsKey())
		ui.Row().Style(s.Gap(5), s.Align(s.Center), s.NoWrap(true)).Children(func() {
			ui.Box().Style(s.Width(11), s.Height(11), s.Radius(2.5), s.NoShrink(true), s.Background(look.Them))
			ui.Text("0%")
		})
		steps := func(mine bool, label string) {
			ui.Row().Style(s.Gap(3), s.Align(s.Center), s.NoWrap(true)).Children(func() {
				for lv := 1; lv <= 4; lv++ {
					ui.Box().Style(s.Width(9), s.Height(11), s.Radius(2), s.NoShrink(true), s.Background(heatColor(mine, lv)))
				}
				if label != "" {
					ui.Text(label).Style(s.Margin(0, 0, 0, 3))
				}
			})
		}
		if hasMine {
			steps(true, locales.NameYou())
		}
		if hasOther {
			steps(false, otherLabel)
		}
	})
}

// Draw24hSummaryBars 畫出跨所有年份合計的 24 小時熱度條（每條各自依自己的最高時段算深淺）。
func Draw24hSummaryBars(rows []SummaryBarRow, otherLabel string, print float32, compact int) {
	if len(rows) == 0 {
		return
	}
	leftW, rightW := float32(76), float32(74)
	rowH, gapY := float32(22), float32(4)
	switch {
	case compact >= 2:
		rowH, gapY = 14, 2
	case compact == 1:
		rowH, gapY = 18, 3
	}
	hasMine, hasOther := false, false
	for _, r := range rows {
		if r.Mine {
			hasMine = true
		} else {
			hasOther = true
		}
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		summaryBarLegend(hasMine, hasOther, otherLabel)
		ui.Column().Style(s.Width(s.Fill), s.Gap(gapY)).Children(func() {
			for _, row := range rows {
				maxPct := 0.0
				for h := range 24 {
					maxPct = max(maxPct, row.Data.HourPct(h))
				}
				top := niceTop4(maxPct)
				peakH, peakP := row.Data.PeakHour()
				peakTxt := locales.HoursPeakShort(say.HourTick(peakH), say.Pct(peakP))
				rowLabel := locales.HoursRow(row.Name, say.HourMark(peakH), say.Pct1(peakP), say.Msgs(row.Data.N))
				leftLook := s.Of(s.Width(leftW), s.NoShrink(true), s.FontSize(12), s.LineHeight(1.2), s.FontWeight(s.Semibold), look.One)
				if row.Mine {
					leftLook = s.Of(leftLook, s.TextColor(look.MeText))
				}
				ui.Row().Label(rowLabel).Style(s.Width(s.Fill), s.Height(rowH), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(row.Name).Style(leftLook)
					ui.Box().Style(look.Rest, s.Height(rowH)).Draw(func(p *ui.Painter, r ui.Rect) {
						pitch := r.W / 24
						cg := max(float32(1), pitch*0.08)
						w := pitch - cg
						rad := min(w*0.2, 3)
						for h := range 24 {
							lv := heatLevel(row.Data.Hours[h], row.Data.HourPct(h), top)
							p.Fill(ui.Rect{X: r.X + float32(h)*pitch + cg/2, Y: r.Y, W: w, H: r.H}, heatColor(row.Mine, lv), rad)
						}
					})
					ui.Text(peakTxt).Style(s.Width(rightW), s.NoShrink(true), s.TextAlign(s.End), look.Muted, look.Tiny, s.FontFeatures("tnum"), s.NoWrap(true))
				})
			}
			draw24hTicks(leftW, rightW, 8)
		})
	})
}

func draw24hTicks(leftW, rightW, gap float32) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(gap), s.Height(20), s.Align(s.Start)).Children(func() {
		ui.Box().Style(s.Width(leftW), s.NoShrink(true))
		ui.Box().Label(locales.HoursTicks()).Style(look.Rest, s.Height(20)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Line(r.X, r.Y, r.X+r.W, r.Y, 1, s.Palette.Border)
			for _, h := range []int{0, 6, 12, 18, 24} {
				x := r.X + float32(h)/24*r.W
				p.Line(x, r.Y, x, r.Y+4, 1, s.Palette.BorderStrong)
				txt := fmt.Sprint(h)
				if h == 24 || say.English() {
					txt = say.HourTick(h)
				}
				l := p.ShapeText(txt, s.Of(s.Font(look.Sans()), s.FontSize(11)), 0)
				tx := x - l.Width/2
				if h == 0 {
					tx = x
				} else if h == 24 {
					tx = x - l.Width
				}
				p.Text(l, tx, r.Y+6, s.Palette.TextMuted)
			}
		})
		ui.Box().Style(s.Width(rightW), s.NoShrink(true))
	})
}

func DrawYearHoursSection(spec YearHoursSpec) {
	if spec.Title != "" {
		Section(spec.Title, HoursSubtitle(spec))
	}
	DrawYearHoursPrintSpec(spec)
}

func DrawYearHoursPrintSpec(spec YearHoursSpec) {
	leftW, rightW := float32(46), float32(106)
	rowH, gapY := float32(26), float32(5)
	if spec.Print > 0 {
		leftW, rightW = 42, 82
		rowH, gapY = 20, 3
		if spec.compact > 0 {
			rowH, gapY = 16, 2
		}
	}
	draw24hHeatmap(spec, leftW, rightW, rowH, gapY)
	if spec.Print > 0 {
		if spec.compact == 0 {
			if wt := say.RoomWeekdayConclusion(spec.Ys, spec.where); wt != "" {
				if !spec.OnlyMe {
					if cmp := say.WeekdayCompareNote(spec.Ys, spec.mine, spec.where); cmp != "" {
						wt = locales.UiThen(wt, cmp)
					}
				}
				ui.Text(wt).Style(look.Muted, look.Tiny, s.Margin(10, 0, 0, 0))
			}
		}
		return
	}
	ui.Box().Style(s.Height(22))
	drawWeekdayHeatmap(spec, leftW, rightW, rowH, gapY)
}

type heatRow struct {
	isMine bool
	year   int
	data   tone.YearHours
	top    float64
	left   string
	peak   string
	label  string
	rowH   float32
	gapEnd float32
}

// who 是滑過去時說明的開頭：哪一年，或是你。
func (r heatRow) who() string {
	if r.isMine {
		return locales.HoursYouAllYears()
	}
	return say.YearText(r.year)
}

// peakText 是每一列右邊那句：最多的是哪個時段、占多少。圖片上比較窄，只寫時段。
func peakText(full func(at, share string) string, at string, share float64, short bool) string {
	if short {
		return locales.HoursPeakShort(at, say.Pct(share))
	}
	return full(at, say.Pct(share))
}

func build24hHeatRows(spec YearHoursSpec, top, mineTop, rowH, gapY float32) (rows []heatRow, showMineBar bool) {
	showMineBar = !spec.OnlyMe && spec.mine.N >= tone.MinYearHourMsgs
	if showMineBar {
		myPeakH, myPeakP := spec.mine.PeakHour()
		myPeakTxt := peakText(locales.HoursPeak, say.HourTick(myPeakH), myPeakP, spec.Print > 0)
		mineH := max(float32(math.Round(float64(rowH)*0.6)), 10)
		mineGap := float32(10)
		if spec.Print > 0 {
			mineGap = 8
		}
		rows = append(rows, heatRow{
			isMine: true,
			data:   spec.mine,
			top:    float64(mineTop),
			left:   locales.NameYou(),
			peak:   myPeakTxt,
			label:  locales.HoursRowYou(say.HourMark(myPeakH), say.Pct1(myPeakP), say.Msgs(spec.mine.N)),
			rowH:   mineH,
			gapEnd: mineGap - 4,
		})
	}
	for i, y := range spec.Ys {
		peakH, peakP := y.PeakHour()
		peakTxt := peakText(locales.HoursPeak, say.HourTick(peakH), peakP, spec.Print > 0)
		var gapEnd float32
		if i+1 < len(spec.Ys) && gapY > 2 {
			gapEnd = gapY - 4
		}
		rows = append(rows, heatRow{
			year:   y.Year,
			data:   y,
			top:    float64(top),
			left:   fmt.Sprint(y.Year),
			peak:   peakTxt,
			label:  locales.HoursRow(say.YearText(y.Year), say.HourMark(peakH), say.Pct1(peakP), say.Msgs(y.N)),
			rowH:   rowH,
			gapEnd: gapEnd,
		})
	}
	return rows, showMineBar
}

// draw24hHeatmap 是每年一列的 24 小時小熱度條：年份由上到下、時間由左到右，刻度 0、6、12、18、24 時。
func draw24hHeatmap(spec YearHoursSpec, leftW, rightW, rowH, gapY float32) {
	maxPct := 0.0
	for _, y := range spec.Ys {
		for h := range 24 {
			maxPct = max(maxPct, y.HourPct(h))
		}
	}
	top := niceTop4(maxPct)
	mineMaxPct := 0.0
	for h := range 24 {
		mineMaxPct = max(mineMaxPct, spec.mine.HourPct(h))
	}
	mineTop := niceTop4(mineMaxPct)
	rows, showMineBar := build24hHeatRows(spec, float32(top), float32(mineTop), rowH, gapY)
	k := GrowIn(spec.Print)
	type cell struct{ row, col int }
	at := ui.NewSignal(cell{-1, -1})

	look.WhenSeen(ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		heatLegend(top, spec.OnlyMe, showMineBar)
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			for i, hr := range rows {
				rowMine := spec.OnlyMe || hr.isMine
				peakH, _ := hr.data.PeakHour()
				yearSize := float32(13)
				if hr.rowH < 18 {
					yearSize = 12
				}
				leftLook := s.Of(s.Width(leftW), s.NoShrink(true), s.FontSize(yearSize), s.LineHeight(1), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.NoWrap(true))
				if hr.isMine {
					leftLook = s.Of(leftLook, s.TextColor(look.MeText))
				}
				rowLook := s.Of(s.Width(s.Fill), s.Height(hr.rowH), s.Gap(10), s.Align(s.Center))
				if hr.gapEnd > 0 {
					rowLook = s.Of(rowLook, s.Margin(0, 0, hr.gapEnd, 0))
				}
				ui.Row().Label(hr.label).Style(rowLook).Children(func() {
					ui.Text(hr.left).Style(leftLook)
					var box ui.Element
					box = ui.Box().Style(look.Rest, s.Height(hr.rowH)).Children(func() {
						ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), look.Fill, look.Reach(k, i, len(rows), 0)).Draw(func(p *ui.Painter, r ui.Rect) {
							pitch := r.W / 24
							cg := max(float32(1), pitch*0.08)
							w := pitch - cg
							rad := min(w*0.2, 3)
							for h := range 24 {
								lv := heatLevel(hr.data.Hours[h], hr.data.HourPct(h), hr.top)
								p.Fill(ui.Rect{X: r.X + float32(h)*pitch + cg/2, Y: r.Y, W: w, H: r.H}, heatColor(rowMine, lv), rad)
							}
						})
						if spec.Print == 0 {
							ring := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), look.Fill).Draw(func(p *ui.Painter, r ui.Rect) {
								cur := at.Peek()
								if cur.row != i || cur.col < 0 || cur.col >= 24 {
									return
								}
								pitch := r.W / 24
								cg := max(float32(1), pitch*0.08)
								w := pitch - cg
								p.Border(ui.Rect{X: r.X + float32(cur.col)*pitch + cg/2 - 1, Y: r.Y - 1, W: w + 2, H: r.H + 2}, s.Palette.Text, 1.5, min(w*0.2, 3)+1)
							})
							ui.Watch(at.Get, func(_, _ cell) { ring.Repaint() })
							ui.DynamicOn(at.Get, func(cur cell) {
								if cur.row != i || cur.col < 0 || cur.col >= 24 {
									return
								}
								h := cur.col
								head := locales.HoursTipHour(hr.who(), say.HourSpan(h))
								body := locales.HoursTipShare(say.Pct1(hr.data.HourPct(h)), say.Msgs(hr.data.Hours[h]), say.Msgs(hr.data.N))
								TipBox((float32(h)+0.5)/24, 1, 8, head, body)
							})
							box.OnPointerMove(func(px, _ float32) {
								r := box.LayoutBounds()
								if r.W <= 0 {
									return
								}
								h := min(max(int(px/(r.W/24)), 0), 23)
								at.Set(cell{i, h})
							}).OnHover(func(in bool) {
								if !in {
									at.Set(cell{-1, -1})
								}
							}).Focusable().OnFocus(func(in bool) {
								if !in {
									at.Set(cell{-1, -1})
								}
							}).OnKey(func(e ui.KeyEvent) bool {
								if e.Mods != 0 {
									return false
								}
								cur := at.Peek()
								if cur.row != i {
									if e.Key == ui.KeyEnter || e.Key == ui.KeySpace || e.Key == ui.KeyRight || e.Key == ui.KeyLeft {
										at.Set(cell{i, peakH})
										return true
									}
									return false
								}
								switch e.Key {
								case ui.KeyLeft:
									at.Set(cell{i, max(cur.col-1, 0)})
									return true
								case ui.KeyRight:
									at.Set(cell{i, min(cur.col+1, 23)})
									return true
								case ui.KeyEscape:
									at.Set(cell{-1, -1})
									return true
								}
								return false
							})
						}
					})
					ui.Text(hr.peak).Style(s.Width(rightW), s.NoShrink(true), s.TextAlign(s.End), look.Muted, look.Tiny, s.FontFeatures("tnum"), s.NoWrap(true))
				})
			}
			// 時間刻度：0、6、12、18、24 時
			draw24hTicks(leftW, rightW, 10)
		})
	}), k)
}

func buildWeekdayHeatRows(spec YearHoursSpec, top, mineTop, rowH, gapY float32) []heatRow {
	var rows []heatRow
	if !spec.OnlyMe && spec.mine.N >= tone.MinYearHourMsgs {
		myPeakD, myPeakP := spec.mine.PeakWeekday()
		myPeakTxt := peakText(locales.HoursPeakDay, say.WeekShort(myPeakD), myPeakP, spec.Print > 0)
		mineH := max(float32(math.Round(float64(rowH)*0.65)), 17)
		rows = append(rows, heatRow{
			isMine: true,
			data:   spec.mine,
			top:    float64(mineTop),
			left:   locales.NameYou(),
			peak:   myPeakTxt,
			label:  locales.HoursDayRowYou(say.WeekLong(myPeakD), say.Pct1(myPeakP)),
			rowH:   mineH,
			gapEnd: 6,
		})
	}
	for i, y := range spec.Ys {
		peakD, peakP := y.PeakWeekday()
		peakTxt := peakText(locales.HoursPeakDay, say.WeekShort(peakD), peakP, spec.Print > 0)
		var gapEnd float32
		if i+1 < len(spec.Ys) && gapY > 2 {
			gapEnd = gapY - 4
		}
		rows = append(rows, heatRow{
			year:   y.Year,
			data:   y,
			top:    float64(top),
			left:   fmt.Sprint(y.Year),
			peak:   peakTxt,
			label:  locales.HoursDayRow(say.YearText(y.Year), say.WeekLong(peakD), say.Pct1(peakP)),
			rowH:   rowH,
			gapEnd: gapEnd,
		})
	}
	return rows
}

// drawWeekdayHeatmap 是每年一列的星期幾分布，格子內直接寫出百分比。
func drawWeekdayHeatmap(spec YearHoursSpec, leftW, rightW, rowH, gapY float32) {
	title := say.RoomWeekdayConclusion(spec.Ys, spec.where)
	if title == "" {
		return
	}
	maxPct := 0.0
	for _, y := range spec.Ys {
		for _, d := range WeekOrder {
			maxPct = max(maxPct, y.WeekPct(d))
		}
	}
	top := niceTop4(maxPct)
	mineMaxPct := 0.0
	for _, d := range WeekOrder {
		mineMaxPct = max(mineMaxPct, spec.mine.WeekPct(d))
	}
	mineTop := niceTop4(mineMaxPct)
	rows := buildWeekdayHeatRows(spec, float32(top), float32(mineTop), rowH, gapY)
	sub := locales.HoursDaySub()
	if !spec.OnlyMe {
		if cmp := say.WeekdayCompareNote(spec.Ys, spec.mine, spec.where); cmp != "" {
			sub = locales.UiThen(cmp, sub)
		}
	}
	k := GrowIn(spec.Print)
	type cell struct{ row, col int }
	at := ui.NewSignal(cell{-1, -1})

	look.WhenSeen(ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Column().Style(s.Gap(1)).Children(func() {
			ui.Text(title).Style(s.FontSize(15), s.FontWeight(s.Bold), s.LineHeight(1.4))
			ui.Text(sub).Style(look.Muted, look.Tiny)
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			for i, hr := range rows {
				rowMine := spec.OnlyMe || hr.isMine
				leftLook := s.Of(s.Width(leftW), s.NoShrink(true), s.FontSize(13), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.NoWrap(true))
				if hr.isMine {
					leftLook = s.Of(leftLook, s.FontSize(12), s.TextColor(look.MeText))
				}
				rowLook := s.Of(s.Width(s.Fill), s.Height(hr.rowH), s.Gap(10), s.Align(s.Center))
				if hr.gapEnd > 0 {
					rowLook = s.Of(rowLook, s.Margin(0, 0, hr.gapEnd, 0))
				}
				ui.Row().Label(hr.label).Style(rowLook).Children(func() {
					ui.Text(hr.left).Style(leftLook)
					var box ui.Element
					box = ui.Box().Style(look.Rest, s.Height(hr.rowH)).Children(func() {
						ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), look.Fill, look.Reach(k, i, len(rows), 0)).Draw(func(p *ui.Painter, r ui.Rect) {
							pitch := r.W / 7
							cg := float32(3)
							w := pitch - cg
							fontSize := float32(11)
							if hr.rowH < 20 {
								fontSize = 10
							}
							for j, d := range WeekOrder {
								cnt := hr.data.Week[d]
								pct := hr.data.WeekPct(d)
								lv := heatLevel(cnt, pct, hr.top)
								cr := ui.Rect{X: r.X + float32(j)*pitch + cg/2, Y: r.Y, W: w, H: r.H}
								p.Fill(cr, heatColor(rowMine, lv), 4)
								label := "0%"
								if cnt > 0 && math.Round(pct) == 0 {
									label = "<1%"
								} else if cnt > 0 {
									label = fmt.Sprintf("%.0f%%", pct)
								}
								l := p.ShapeText(label, s.Of(s.Font(look.Sans()), s.FontSize(fontSize), s.FontFeatures("tnum")), 0)
								if l.Width <= w-4 && l.Height <= cr.H-1 {
									p.Text(l, cr.X+(cr.W-l.Width)/2, cr.Y+(cr.H-l.Height)/2, HeatTextColor(rowMine, lv))
								}
							}
						})
						if spec.Print == 0 {
							ring := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), look.Fill).Draw(func(p *ui.Painter, r ui.Rect) {
								cur := at.Peek()
								if cur.row != i || cur.col < 0 || cur.col >= 7 {
									return
								}
								pitch := r.W / 7
								cg := float32(3)
								w := pitch - cg
								p.Border(ui.Rect{X: r.X + float32(cur.col)*pitch + cg/2 - 1, Y: r.Y - 1, W: w + 2, H: r.H + 2}, s.Palette.Text, 1.5, 5)
							})
							ui.Watch(at.Get, func(_, _ cell) { ring.Repaint() })
							ui.DynamicOn(at.Get, func(cur cell) {
								if cur.row != i || cur.col < 0 || cur.col >= 7 {
									return
								}
								d := WeekOrder[cur.col]
								head := locales.HoursTipDay(hr.who(), say.WeekLong(d))
								body := locales.HoursTipShare(say.Pct1(hr.data.WeekPct(d)), say.Msgs(hr.data.Week[d]), say.Msgs(hr.data.N))
								TipBox((float32(cur.col)+0.5)/7, 1, 8, head, body)
							})
							box.OnPointerMove(func(px, _ float32) {
								r := box.LayoutBounds()
								if r.W <= 0 {
									return
								}
								j := min(max(int(px/(r.W/7)), 0), 6)
								at.Set(cell{i, j})
							}).OnHover(func(in bool) {
								if !in {
									at.Set(cell{-1, -1})
								}
							})
						}
					})
					ui.Text(hr.peak).Style(s.Width(rightW), s.NoShrink(true), s.TextAlign(s.End), look.Muted, look.Tiny, s.FontFeatures("tnum"), s.NoWrap(true))
				})
			}
			// 星期標籤
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Height(18), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(leftW), s.NoShrink(true))
				ui.Row().Style(look.Rest).Children(func() {
					for _, d := range WeekOrder {
						ui.Text(say.WeekShort(d)).Style(look.Rest, s.Basis(0), s.TextAlign(s.Center), look.Muted, look.Tiny, s.NoWrap(true))
					}
				})
				ui.Box().Style(s.Width(rightW), s.NoShrink(true))
			})
		})
	}), k)
}
