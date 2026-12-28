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

func DrawMonthHoursHeatmap(prev, cur tone.YearHours, prevLbl, curLbl string, print float32) {
	rows := []struct {
		label string
		data  tone.YearHours
	}{
		{prevLbl, prev},
		{curLbl, cur},
	}
	maxPct := 0.0
	for _, r := range rows {
		for h := range 24 {
			maxPct = max(maxPct, r.data.HourPct(h))
		}
	}
	top := niceTop4(maxPct)
	leftW, rightW, rowH := float32(72), float32(106), float32(26)
	if print > 0 {
		leftW, rightW, rowH = 62, 82, 20
	}
	k := GrowIn(print)
	type cell struct{ row, col int }
	at := ui.NewSignal(cell{-1, -1})

	look.WhenSeen(ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		step := top / 4
		ui.Row().Style(s.Wrap(true), s.GapX(10), s.GapY(4), s.Align(s.Center), look.Muted, look.Tiny).Children(func() {
			ui.Text(locales.ReviewShareOfMonth())
			item := func(lv int, text string) {
				ui.Row().Style(s.Gap(5), s.Align(s.Center), s.NoWrap(true)).Children(func() {
					ui.Box().Style(s.Width(11), s.Height(11), s.Radius(2.5), s.NoShrink(true), s.Background(heatColor(true, lv)))
					ui.Text(text).Style(s.FontFeatures("tnum"))
				})
			}
			item(0, "0%")
			item(1, fmt.Sprintf("≤%s%%", say.Num(step)))
			item(2, fmt.Sprintf("≤%s%%", say.Num(step*2)))
			item(3, fmt.Sprintf("≤%s%%", say.Num(step*3)))
			item(4, locales.ReviewOver(say.Num(step*3)))
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
			for i, hr := range rows {
				peakH, peakP := hr.data.PeakHour()
				peakTxt := locales.ReviewPeakHour(say.HourTick(peakH), fmt.Sprintf("%.0f", peakP))
				if print > 0 {
					peakTxt = fmt.Sprintf("%s · %.0f%%", say.HourTick(peakH), peakP)
				}
				rowLabel := locales.ReviewHourRow(hr.label, say.HourMark(peakH), fmt.Sprintf("%.1f", peakP), say.Msgs(hr.data.N))
				ui.Row().Label(rowLabel).Style(s.Width(s.Fill), s.Height(rowH), s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Text(hr.label).Style(s.Width(leftW), s.NoShrink(true), s.FontSize(13), s.LineHeight(1), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.NoWrap(true))
					var box ui.Element
					box = ui.Box().Style(look.Rest, s.Height(rowH)).Children(func() {
						ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), look.Fill, look.Reach(k, i, len(rows), 0)).Draw(func(p *ui.Painter, r ui.Rect) {
							pitch := r.W / 24
							cg := max(float32(1), pitch*0.08)
							w := pitch - cg
							rad := min(w*0.2, 3)
							for h := range 24 {
								lv := heatLevel(hr.data.Hours[h], hr.data.HourPct(h), top)
								p.Fill(ui.Rect{X: r.X + float32(h)*pitch + cg/2, Y: r.Y, W: w, H: r.H}, heatColor(true, lv), rad)
							}
						})
						if print == 0 {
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
								head := hr.label + " " + say.HourSpan(h)
								body := locales.ReviewHourBody(fmt.Sprintf("%.1f", hr.data.HourPct(h)), say.Commas(float64(hr.data.Hours[h])), say.Commas(float64(hr.data.N)))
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
							})
						}
					})
					ui.Text(peakTxt).Style(s.Width(rightW), s.NoShrink(true), s.TextAlign(s.End), look.Muted, look.Tiny, s.FontFeatures("tnum"), s.NoWrap(true))
				})
			}
			draw24hTicks(leftW, rightW, 10)
		})
	}), k)
}

func DrawMonthWeekdayHeatmap(prev, cur tone.YearHours, prevLbl, curLbl string, print float32) {
	title := say.MonthWeekdayConclusion(prev, cur, prevLbl, curLbl)
	if title == "" {
		return
	}
	rows := []struct {
		label string
		data  tone.YearHours
	}{
		{prevLbl, prev},
		{curLbl, cur},
	}
	maxPct := 0.0
	for _, r := range rows {
		for _, d := range WeekOrder {
			maxPct = max(maxPct, r.data.WeekPct(d))
		}
	}
	top := niceTop4(maxPct)
	leftW, rightW, rowH := float32(72), float32(106), float32(26)
	k := GrowIn(print)
	type cell struct{ row, col int }
	at := ui.NewSignal(cell{-1, -1})

	look.WhenSeen(ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Column().Style(s.Gap(1)).Children(func() {
			ui.Text(title).Style(s.FontSize(15), s.FontWeight(s.Bold), s.LineHeight(1.4))
			ui.Text(locales.ReviewWeekTitle()).Style(look.Muted, look.Tiny)
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
			for i, hr := range rows {
				peakD, peakP := hr.data.PeakWeekday()
				peakTxt := locales.ReviewPeakDay(say.WeekShort(int(peakD)), fmt.Sprintf("%.0f", peakP))
				rowLabel := locales.ReviewDayRow(hr.label, say.WeekLong(int(peakD)), fmt.Sprintf("%.1f", peakP))
				ui.Row().Label(rowLabel).Style(s.Width(s.Fill), s.Height(rowH), s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Text(hr.label).Style(s.Width(leftW), s.NoShrink(true), s.FontSize(13), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.NoWrap(true))
					var box ui.Element
					box = ui.Box().Style(look.Rest, s.Height(rowH)).Children(func() {
						ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), look.Fill, look.Reach(k, i, len(rows), 0)).Draw(func(p *ui.Painter, r ui.Rect) {
							pitch := r.W / 7
							cg := float32(3)
							w := pitch - cg
							for j, d := range WeekOrder {
								cnt := hr.data.Week[d]
								pct := hr.data.WeekPct(d)
								lv := heatLevel(cnt, pct, top)
								cr := ui.Rect{X: r.X + float32(j)*pitch + cg/2, Y: r.Y, W: w, H: r.H}
								p.Fill(cr, heatColor(true, lv), 4)
								label := "0%"
								if cnt > 0 && math.Round(pct) == 0 {
									label = "<1%"
								} else if cnt > 0 {
									label = fmt.Sprintf("%.0f%%", pct)
								}
								l := p.ShapeText(label, s.Of(s.Font(look.Sans()), s.FontSize(11), s.FontFeatures("tnum")), 0)
								if l.Width <= w-4 && l.Height <= cr.H-1 {
									p.Text(l, cr.X+(cr.W-l.Width)/2, cr.Y+(cr.H-l.Height)/2, HeatTextColor(true, lv))
								}
							}
						})
						if print == 0 {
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
								head := hr.label + " " + say.WeekLong(int(d))
								body := locales.ReviewHourBody(fmt.Sprintf("%.1f", hr.data.WeekPct(d)), say.Commas(float64(hr.data.Week[d])), say.Commas(float64(hr.data.N)))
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
					ui.Text(peakTxt).Style(s.Width(rightW), s.NoShrink(true), s.TextAlign(s.End), look.Muted, look.Tiny, s.FontFeatures("tnum"), s.NoWrap(true))
				})
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Height(18), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(leftW), s.NoShrink(true))
				ui.Row().Style(look.Rest).Children(func() {
					for _, d := range WeekOrder {
						ui.Text(say.WeekShort(int(d))).Style(look.Rest, s.Basis(0), s.TextAlign(s.Center), look.Muted, look.Tiny, s.NoWrap(true))
					}
				})
				ui.Box().Style(s.Width(rightW), s.NoShrink(true))
			})
		})
	}), k)
}
