// Package cards 是存成圖片的長圖：一個人、一個群組、你的語氣。年度和月份的在 pages/review。
package cards

import (
	"bytes"
	"dixi/locales"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"slices"
	"strings"
	"time"

	"dixi/gui/app"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/internal/tone"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// CardShareStats 畫出「你」與另一個對象／群組的總則數比例長條、刻度與三欄統計。
// otherLabel 空字串時只顯示「你傳的」與「總共」（用於只有自己發言的紀錄）。
func CardShareStats(mine, theirs int, otherLabel, totalSub string) {
	total := mine + theirs
	if total <= 0 {
		return
	}
	myPct := float64(mine) / float64(total) * 100
	theirPct := 100 - myPct
	barW := float32(myPct)
	if mine > 0 && theirs > 0 {
		barW = min(max(barW, 1), 99)
	}
	ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
		ui.Text(locales.CardUnitIncl()).Style(look.Muted, look.Tiny)
		if otherLabel != "" {
			charts.Legend(locales.NameYou(), otherLabel)
		} else {
			charts.Legend(locales.NameYou())
		}
	})
	ui.Column().Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(12), s.Gap(2)).Children(func() {
			if mine > 0 {
				ui.Box().Style(s.Width(s.Percent(barW)), s.Height(12), s.Radius(3), s.Background(look.Me))
			}
			if theirs > 0 {
				ui.Box().Style(look.Rest, s.Height(12), s.Radius(3), s.Background(s.Palette.TextMuted))
			}
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(18), s.Margin(4, 0, 0, 0), look.Muted, look.Tiny).Children(func() {
			charts.RulerMarks([]charts.Mark{{At: 0, Text: "0"}, {At: 0.5, Text: "50%"}, {At: 1, Text: "100%"}}, "")
		})
	})
	ui.Row().Style(s.Gap(14), s.Padding(10, 0), s.BorderWidth(1, 0, 1, 0), look.Line, s.FontFeatures("tnum")).Children(func() {
		stat := func(label, val string, c s.Attr) {
			ui.Column().Style(look.Rest, s.Gap(2)).Children(func() {
				ui.Text(label).Style(look.Muted, look.Tiny)
				ui.Text(val).Style(look.Bold, s.FontSize(14), c)
			})
		}
		stat(locales.CardYours(), locales.CardMsgsPct(say.Msgs(mine), say.Pct(myPct)), s.TextColor(look.MeText))
		if otherLabel != "" {
			stat(locales.CardSentBy(otherLabel), locales.CardMsgsPct(say.Msgs(theirs), say.Pct(theirPct)), s.Of())
		}
		totalLabel := locales.CardTotal()
		if totalSub != "" {
			totalLabel = locales.CardTotalOf(totalSub)
		}
		stat(totalLabel, say.Msgs(total), s.Of())
	})
}

type barSlot struct {
	label        string
	mine, theirs int
}

func (s barSlot) total() int { return s.mine + s.theirs }

// otherName 是另一邊在圖上的叫法。who 是 them（對方）、others（其他人）或空的（只有你）。
func otherName(who string) string {
	switch who {
	case "them":
		return locales.NameThem()
	case "others":
		return locales.NameTheRest()
	}
	return ""
}

// peakWhen 是句子裡的「晚上 21 點」，英文只寫 9 PM。
func peakWhen(h int) string {
	if say.English() {
		return say.Hour12(h)
	}
	return say.HourPeriod(h) + " " + say.HourMark(h)
}

// timelineCard 畫出每年（或單年內每月）你和對方／其他人的訊息則數小長條。
func timelineCard(first int64, mineMonths, theirMonths []int, who string) {
	n := min(len(mineMonths), len(theirMonths))
	if n == 0 {
		return
	}
	start := time.UnixMilli(first)
	type yearSum struct {
		year, mine, theirs int
	}
	var years []yearSum
	for i := range n {
		y := time.Date(start.Year(), start.Month()+time.Month(i), 1, 0, 0, 0, 0, time.Local).Year()
		if len(years) == 0 || years[len(years)-1].year != y {
			years = append(years, yearSum{year: y})
		}
		years[len(years)-1].mine += mineMonths[i]
		years[len(years)-1].theirs += theirMonths[i]
	}
	var slots []barSlot
	title := ""
	sub := locales.CardBarsSub(who)
	if len(years) >= 2 {
		best := 0
		for i, y := range years {
			if y.mine+y.theirs > years[best].mine+years[best].theirs {
				best = i
			}
			lbl := fmt.Sprint(y.year)
			if len(years) > 9 {
				lbl = fmt.Sprintf("’%02d", y.year%100)
			}
			slots = append(slots, barSlot{label: lbl, mine: y.mine, theirs: y.theirs})
		}
		b := years[best]
		title = locales.CardBestYear(fmt.Sprint(b.year), say.Msgs(b.mine+b.theirs))
	} else {
		best := 0
		for i := range n {
			m := time.Date(start.Year(), start.Month()+time.Month(i), 1, 0, 0, 0, 0, time.Local)
			if mineMonths[i]+theirMonths[i] > mineMonths[best]+theirMonths[best] {
				best = i
			}
			slots = append(slots, barSlot{label: say.MonthName(m), mine: mineMonths[i], theirs: theirMonths[i]})
		}
		bestM := time.Date(start.Year(), start.Month()+time.Month(best), 1, 0, 0, 0, 0, time.Local)
		title = locales.CardBestMonth(say.MonthYear(bestM), say.Msgs(mineMonths[best]+theirMonths[best]))
		sub = locales.CardMonthsSub(who)
	}
	top, best := 0, 0
	for i, b := range slots {
		if b.total() > top {
			top, best = b.total(), i
		}
	}
	if top == 0 {
		return
	}
	charts.Section(title, sub)
	const high = float32(108)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(4)).Children(func() {
		for i, b := range slots {
			tot := b.total()
			ui.Column().Label(locales.CardBarTell(b.label, say.Msgs(tot))).Style(look.Rest, s.Basis(0), s.Align(s.Center)).Children(func() {
				if tot > 0 {
					ui.Text(say.ShortCount(tot)).Style(look.Tiny, s.NoWrap(true), s.FontFeatures("tnum"), s.When(i == best, look.Bold), s.When(i != best, look.Muted))
					h := max(high*float32(tot)/float32(top), 2)
					mineH := h * float32(b.mine) / float32(tot)
					theirH := h - mineH
					ui.Column().Style(s.Width(s.Percent(58)), s.MaxWidth(34), s.Margin(4, 0, 0, 0)).Children(func() {
						if b.theirs > 0 {
							r := float32(3)
							ui.Box().Style(s.Width(s.Fill), s.Height(max(theirH, 1.5)), s.Radius(r, r, 0, 0), s.Background(s.Palette.BorderStrong))
						}
						if b.mine > 0 {
							topR := float32(0)
							if b.theirs == 0 {
								topR = 3
							}
							ui.Box().Style(s.Width(s.Fill), s.Height(max(mineH, 1.5)), s.Radius(topR, topR, 0, 0), s.Background(look.Me))
						}
					})
				}
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.BorderStrong))
				ui.Text(b.label).Style(look.Tiny, s.NoWrap(true), s.Margin(6, 0, 0, 0), look.Muted, s.FontFeatures("tnum"))
			})
		}
	})
}

// HoursCard 畫出 24 小時（清晨 5 點到隔天凌晨 4 點）各時段的訊息分佈。
func HoursCard(mineHours, theirHours [24]int, otherLabel string) {
	peakH, peakN := 0, 0
	for h := range 24 {
		if n := mineHours[h] + theirHours[h]; n > peakN {
			peakH, peakN = h, n
		}
	}
	if peakN == 0 {
		return
	}
	charts.Section(locales.CardHoursTitle(peakWhen(peakH), say.Msgs(peakN)), locales.CardHoursUnit())
	ui.Row().Style(s.Justify(s.End), s.Margin(-6, 0, 8, 0)).Children(func() {
		if otherLabel != "" {
			charts.Legend(locales.NameYou(), otherLabel)
		} else {
			charts.Legend(locales.NameYou())
		}
	})
	const high, foot = float32(94), float32(22)
	ui.Box().Label(locales.CardHoursTell(peakWhen(peakH), say.Msgs(peakN))).Style(s.Width(s.Fill), s.Height(high+foot)).Draw(func(p *ui.Painter, r ui.Rect) {
		w := r.W / 24
		bar := max(w*0.66, 4)
		base := r.Y + high
		p.Line(r.X, base, r.X+r.W, base, 1, s.Palette.BorderStrong)
		for j := range 24 {
			h := (j + charts.DayStart) % 24
			m, o := mineHours[h], theirHours[h]
			tot := m + o
			if h%3 == 0 {
				cx := r.X + (float32(j)+0.5)*w
				p.Line(cx, base, cx, base+3, 1, s.Palette.BorderStrong)
				l := p.ShapeText(say.HourMark(h), s.Of(s.Font(look.Sans()), s.FontSize(11)), 0)
				p.Text(l, min(max(cx-l.Width/2, r.X), r.X+r.W-l.Width), base+6, s.Palette.TextMuted)
			}
			if tot == 0 {
				continue
			}
			full := max(high*float32(tot)/float32(peakN), 2)
			mineH := full * float32(m) / float32(tot)
			left := r.X + (float32(j)+0.5)*w - bar/2
			round := min(bar/4, 3)
			if o > 0 {
				p.FillRadii(ui.Rect{X: left, Y: base - full, W: bar, H: full - mineH}, [4]float32{round, round, 0, 0}, s.Palette.BorderStrong)
				round = 0
			}
			if m > 0 {
				p.FillRadii(ui.Rect{X: left, Y: base - mineH, W: bar, H: mineH}, [4]float32{round, round, 0, 0}, look.Me)
			}
		}
	})
}

// spreeCard 畫出最長一次連續暢聊，沒有暢聊時退回訊息最多的一天。
func spreeCard(sp *tone.Spree, bestDay int64, bestDayN, bestDayMe int, who string) {
	if sp != nil {
		theirs := sp.N - sp.Mine
		charts.Section(locales.CardSpreeTitle(say.SpreeDuration(sp.Lasted()), say.Msgs(sp.N)), locales.CardSpreeRule())
		highlightCardBox(say.SpreeRange(sp.From, sp.To), sp.Mine, theirs, who)
		return
	}
	if bestDayN > 0 {
		theirs := bestDayN - bestDayMe
		charts.Section(locales.CardBusyDay(say.ShortDay(bestDay), say.Msgs(bestDayN)), locales.CardBusyDayNote())
		highlightCardBox(say.ShortDay(bestDay), bestDayMe, theirs, who)
	}
}

// highlightCardBox 畫出一條高亮摘要方塊（時間範圍、你與對方／其他人的則數比例）。
func highlightCardBox(when string, mine, theirs int, who string) {
	total := mine + theirs
	if total <= 0 {
		return
	}
	barW := min(max(float32(mine)/float32(total)*100, 1), 99)
	ui.Column().Style(s.Background(look.Side), s.Radius(10), s.Padding(14, 16), s.BorderWidth(1), look.Line, s.Gap(8)).Children(func() {
		ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center), s.FontFeatures("tnum")).Children(func() {
			ui.Text(when).Style(look.Bold, s.FontSize(14))
			ui.Text(say.Msgs(total)).Style(look.Bold, s.FontSize(14))
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(8), s.Gap(2)).Children(func() {
			if mine > 0 {
				ui.Box().Style(s.Width(s.Percent(barW)), s.Height(8), s.Radius(3), s.Background(look.Me))
			}
			if theirs > 0 {
				ui.Box().Style(look.Rest, s.Height(8), s.Radius(3), s.Background(s.Palette.TextMuted))
			}
		})
		ui.Row().Style(s.Gap(16), s.FontSize(13), s.FontFeatures("tnum")).Children(func() {
			ui.Text(locales.CardYouSent(say.Msgs(mine))).Style(look.Bold, s.TextColor(look.MeText))
			if theirs > 0 && who != "" {
				ui.Text(locales.CardTheySent(who, say.Msgs(theirs))).Style(look.Muted)
			}
		})
	})
}

// filterCardWords 過濾排除詞、手動遮字詞、敏感詞；遮名字時一併過濾含名單名稱的詞。
func filterCardWords(st *app.Saved, ws []string, hasName func(string) bool) []string {
	var out []string
	for _, w := range ws {
		if st.SkipWords[w] || chat.ApplyMasks(w, st.Masks) != w || tone.IsSensitive(w) {
			continue
		}
		if hasName != nil && hasName(w) {
			continue
		}
		out = append(out, w)
	}
	return out
}

type cardWordGroup struct {
	name string
	ws   []string
	mine bool
}

// wordsCard 畫出分享長圖上的統計短詞標籤區，不放任何整句原話。
func wordsCard(title string, groups []cardWordGroup) {
	hasAny := false
	for _, g := range groups {
		if len(g.ws) > 0 {
			hasAny = true
			break
		}
	}
	if !hasAny {
		return
	}
	charts.Section(title, locales.CardWordsNote())
	ui.Column().Style(s.Gap(16)).Children(func() {
		for _, g := range groups {
			if len(g.ws) == 0 {
				continue
			}
			ui.Column().Style(s.Gap(8)).Children(func() {
				ui.Text(g.name).Style(s.FontWeight(s.Medium), s.FontSize(14))
				ui.Row().Style(look.Wrap).Children(func() {
					for _, w := range g.ws {
						if g.mine {
							ui.Text(w).Style(s.Padding(5, 11), s.Radius(8), s.Background(look.Seen), s.TextColor(look.MeText), look.Bold)
						} else {
							ui.Text(w).Style(s.Padding(5, 11), s.Radius(8), s.Background(look.Them))
						}
					}
				})
			})
		}
	})
}

// RenderLongCard 把直式分享長圖畫成高解析 PNG 用的 RGBA 影像，並裁掉底部空白背景。
func RenderLongCard(dark bool, gap float32, draw func()) *image.RGBA {
	const pad, scale = 36, 2
	theme, night := look.Themes()
	if dark {
		theme = night
	}
	// 先畫 3200 高；底下還有東西就是畫不下，加高再畫，不截掉內容
	var img *image.RGBA
	var b image.Rectangle
	var bg color.RGBA
	low := 0
	for tall := 3200; ; tall *= 2 {
		img = ui.Render(func() {
			ui.Themed(theme).Style(s.Width(YearW), s.Height(float32(tall)), s.Padding(pad+8, pad, 0, pad), s.Gap(gap), s.Background(s.Palette.Background)).Children(draw)
		}, YearW, tall, scale)
		b = img.Bounds()
		bg = img.RGBAAt(2, b.Max.Y-2)
		low = b.Max.Y
		for low > 1 && !slices.ContainsFunc(rowOf(img, low-1), func(c color.RGBA) bool { return c != bg }) {
			low--
		}
		if b.Max.Y-low >= pad*scale || tall >= maxTall {
			break
		}
	}
	return img.SubImage(image.Rect(0, 0, b.Max.X, min(low+pad*scale, b.Max.Y))).(*image.RGBA)
}

const MaxLongCardHeight = 6200

// maxTall 是畫布最高畫到多高（邏輯像素），存出來是兩倍。再長就是真的太長了。
const maxTall = 25600

// RenderFitLongCard 把分享長圖壓在 6200px 高度上限內，超過就縮小間距與時段變化區再重畫。
func RenderFitLongCard(dark bool, draw func(compact int)) *image.RGBA {
	img := RenderLongCard(dark, 34, func() { draw(0) })
	if img.Rect.Dy() <= MaxLongCardHeight {
		return img
	}
	img = RenderLongCard(dark, 24, func() { draw(1) })
	if img.Rect.Dy() <= MaxLongCardHeight {
		return img
	}
	return RenderLongCard(dark, 18, func() { draw(2) })
}

// LongCardFooter 畫出長圖最底下的隱私註記與 Dixi 字標。
func LongCardFooter(note string) {
	ui.Row().Style(s.Align(s.Center), s.Gap(16), s.BorderWidth(1, 0, 0, 0), look.Line, s.Padding(18, 0, 0, 0)).Children(func() {
		ui.Text(note).Style(look.Muted, look.Tiny, look.Rest)
		charts.Wordmark(24)
	})
}

type LongShotDialogOpts struct {
	PreviewLabel string
	Bmp          *ui.Signal[*ui.Bitmap]
	Controls     func()
	Note         func() string
	OnClose      func()
	OnSave       func()
}

// LongShotDialog 畫出左邊可捲動預覽、右邊設定與存檔按鈕的分享長圖彈窗。
func LongShotDialog(panel ui.Element, o LongShotDialogOpts) {
	panel.Label(locales.CardShare()).Style(look.Pop, s.Width(700), s.MaxWidth(700), s.Height(660), look.Low, s.Radius(16), s.Padding(0), s.Direction(s.Horizontal), s.Align(s.Stretch))
	ui.ScrollView().Label(locales.CardPreview()).Style(look.Rest, s.Height(s.Fill), s.Background(look.Side), s.Radius(16, 0, 0, 16)).Children(func() {
		ui.Column().Style(s.Padding(22), s.Align(s.Center)).Children(func() {
			ui.DynamicOn(o.Bmp.Get, func(b *ui.Bitmap) {
				w, h := ui.ImageSize(b)
				ui.Image(b).Label(o.PreviewLabel).Style(s.Width(360), s.Height(360*h/w), s.Radius(8), s.BorderWidth(1), look.Line)
			})
		})
	})
	ui.Column().Style(s.Width(272), s.NoShrink(true), s.Height(s.Fill), s.Padding(22), s.Gap(16), s.BorderWidth(0, 0, 0, 1), look.Line).Children(func() {
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text(locales.CardSaveTitle()).Style(look.H1, s.FontSize(18))
			look.Para(locales.CardSaveHint()).Style(look.Muted, s.FontSize(13))
		})
		ui.Column().Style(s.Gap(14), s.Margin(4, 0, 0, 0)).Children(o.Controls)
		ui.Text(o.Note).Style(look.Muted, s.FontSize(13), s.LineHeight(1.6))
		ui.Box().Style(look.Rest)
		ui.Row().Style(s.Gap(8), s.Justify(s.End), s.NoShrink(true)).Children(func() {
			look.Act(look.Plain, locales.UiCancel(), "").OnClick(o.OnClose)
			look.Act(look.Solid, locales.CardSaveDisk(), "").OnClick(o.OnSave)
		})
	})
}

func SafeFileName(s string) string {
	return strings.NewReplacer("/", " ", "\\", " ", ":", " ", "*", " ", "?", " ", "\"", " ", "<", " ", ">", " ", "|", " ").Replace(strings.TrimSpace(s))
}

// SaveLongCard 跳出存檔位置並把長圖寫成 PNG 檔。
func SaveLongCard(a *app.App, img *image.RGBA, defaultName string, onSaved func()) {
	go func() {
		p, err := PickPairSave(defaultName)
		if err == nil && p != "" {
			var b bytes.Buffer
			if err = png.Encode(&b, img); err == nil {
				err = os.WriteFile(p, b.Bytes(), 0o644)
			}
		}
		a.Post(func() {
			if err != nil {
				a.Err.Set(locales.CardSaveFailed(say.Err(err)))
			} else if p != "" {
				if onSaved != nil {
					onSaved()
				}
				a.Say(locales.CardSavedTo(p))
			}
		})
	}()
}

const YearW = 540

func rowOf(img *image.RGBA, y int) []color.RGBA {
	out := make([]color.RGBA, 0, img.Rect.Dx()/2)
	for x := img.Rect.Min.X; x < img.Rect.Max.X; x += 2 {
		out = append(out, img.RGBAAt(x, y))
	}
	return out
}
