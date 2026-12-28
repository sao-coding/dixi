package cards

import (
	"cmp"
	"dixi/locales"
	"fmt"
	"image"
	"slices"

	"dixi/gui/app"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/lang"
	"dixi/internal/tone"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 一對一「雙人關係」分享長圖 ----------

// PickPairSave 跳出系統存檔視窗。測試會換掉，直接回傳暫存路徑。
var PickPairSave = func(name string) (string, error) {
	return mygo.Dialog.Save(mygo.SaveDialogOptions{
		Title:       locales.CardSaveImage(),
		DefaultPath: name,
		Filters:     []mygo.FileFilter{{Name: locales.CardPng(), Extensions: []string{"png"}}},
	})
}

// pairView 把一對一的關係畫成直式分享長圖。
type pairView struct {
	a       *app.App
	person  *tone.Person
	journey *tone.Journey
	extra   tone.PairCard
	print   float32
	mask    bool
	years   bool
	compact int
}

func (v *pairView) partner() string {
	if v.mask {
		return "A"
	}
	return v.person.Name
}

// totals 是全部紀錄裡你傳的、對方傳的、總共幾則（含貼圖和照片）。
func (v *pairView) totals() (mine, theirs, total int) {
	j := v.journey
	if j == nil {
		return 0, 0, 0
	}
	for _, n := range j.Mine {
		mine += n
	}
	for _, n := range j.Theirs {
		theirs += n
	}
	return mine, theirs, mine + theirs
}

func (v *pairView) hoursTotal() int {
	n := 0
	for h := range 24 {
		n += v.extra.MineHours[h] + v.extra.TheirHours[h]
	}
	return n
}

func (v *pairView) draw() {
	part := func(f func()) { ui.Column().Style(s.Width(s.Fill)).Children(f) }
	part(v.hero)
	part(v.timeline)
	if v.hoursTotal() >= charts.MinCardHourMsgs {
		part(v.hours)
	}
	if v.journey.Spree != nil || v.extra.BestDayN > 0 {
		part(v.spree)
	}
	part(v.diffs)
	if v.journey.Opens > 0 || v.person.Wait >= 0 || v.person.Mate.TheirWait >= 0 {
		part(v.interaction)
	}
	part(v.words)
}

func (v *pairView) hero() {
	p, j := v.person, v.journey
	mine, theirs, total := v.totals()
	if total <= 0 {
		return
	}
	ui.Row().Style(s.Gap(14), s.Align(s.Center), s.Margin(0, 0, 14, 0)).Children(func() {
		look.Avatar(false, p.ID, v.partner(), 44)
		ui.Column().Style(look.Rest, s.Gap(2)).Children(func() {
			ui.Text(locales.CardYouAnd(v.partner())).Style(s.FontSize(26), s.FontWeight(s.Bold), s.LineHeight(1.25))
			ui.Text(locales.CardDateRange(say.ShortDay(j.First.T), say.ShortDay(j.Last))).Style(look.Muted, s.FontSize(13), s.FontFeatures("tnum"))
		})
	})
	hot, darkBold := s.Of(s.TextColor(look.MeText), s.FontWeight(s.Bold)), s.FontWeight(s.Bold)
	rich(func(m []string) string { return locales.CardPairHero(m[0], m[1], m[2], m[3], m[4]) },
		mark{say.Lasted(j.First.T, j.Last), darkBold}, mark{say.DaysOf(j.Days), darkBold}, mark{say.Msgs(total), darkBold},
		mark{locales.CardYouSentIn(say.Msgs(mine)), hot}, mark{say.Msgs(theirs), darkBold}).Style(s.FontSize(18), s.LineHeight(1.6), s.FontWeight(s.Medium), s.Margin(0, 0, 16, 0))
	ui.Column().Style(s.Gap(10)).Children(func() {
		CardShareStats(mine, theirs, otherName("them"), "")
	})
}

// timeline 畫每年聊了多少則；如果都在同一年，就改畫每個月。
func (v *pairView) timeline() {
	j := v.journey
	if len(j.At) == 0 {
		return
	}
	timelineCard(j.First.T, j.Mine, j.Theirs, "them")
}

// hours 畫出一對一長圖的時段區：預設兩條 24 小時分布（你橘色、對方中性色），並可選配加上每年一列的熱度圖。
func (v *pairView) hours() {
	if v.hoursTotal() < charts.MinCardHourMsgs {
		return
	}
	mine := v.extra.MineSummary()
	theirs := v.extra.TheirSummary()
	ys := tone.ComparableYearHours(v.extra.YearHours, tone.MinYearHourMsgs)
	var allSum tone.YearHours
	allSum.N = mine.N + theirs.N
	for h := range 24 {
		allSum.Hours[h] = mine.Hours[h] + theirs.Hours[h]
	}
	allPeakH, _ := allSum.PeakHour()
	title := locales.CardUsBusiest(say.ClockHour(allPeakH))
	if len(ys) >= 2 {
		if c := say.RoomHoursConclusion(ys, say.AtUs); c != "" {
			title = c
		}
	}
	var notes []string
	if mine.N < tone.MinYearHourMsgs {
		if mine.N == 0 {
			notes = append(notes, locales.CardNoneYou())
		} else {
			notes = append(notes, locales.CardFewYou(mine.N, tone.MinYearHourMsgs))
		}
	}
	if theirs.N < tone.MinYearHourMsgs {
		if theirs.N == 0 {
			notes = append(notes, locales.CardNoneThem(v.partner()))
		} else {
			notes = append(notes, locales.CardFewThem(v.partner(), theirs.N, tone.MinYearHourMsgs))
		}
	}
	notes = append(notes, locales.CardHoursAllYears())
	sub := notes[0]
	for _, n := range notes[1:] {
		sub = locales.UiThen(sub, n)
	}
	charts.Section(title, sub)

	var rows []charts.SummaryBarRow
	if mine.N >= tone.MinYearHourMsgs {
		rows = append(rows, charts.SummaryBarRow{Name: locales.NameYou(), Mine: true, Data: mine})
	}
	if theirs.N >= tone.MinYearHourMsgs {
		rows = append(rows, charts.SummaryBarRow{Name: v.partner(), Mine: false, Data: theirs})
	}
	charts.Draw24hSummaryBars(rows, v.partner(), v.print, v.compact)

	if v.years && len(ys) >= 2 {
		onlyMe := theirs.N == 0
		where := say.AtUs
		if onlyMe {
			where = ""
		}
		charts.DrawCardYearHeatmap(ys, mine, where, onlyMe, v.print, v.compact)
	}
}

func (v *pairView) spree() {
	spreeCard(v.journey.Spree, v.extra.BestDay, v.extra.BestDayN, v.extra.BestDayMe, "them")
}

// pickDiffRows 從啞鈴圖資料裡挑出 3～5 條差別最大的項目（不含已在下段單獨呈現的回覆速度）。
func pickDiffRows(p *tone.Person) []charts.PaceRow {
	meR, themR := charts.PacePair(p)
	all := charts.PaceRows(meR, themR)
	var rows []charts.PaceRow
	for _, r := range all {
		if r.ID == charts.PaceWait || r.Me < 0 || r.Them < 0 {
			continue
		}
		rows = append(rows, r)
	}
	slices.SortStableFunc(rows, func(a, b charts.PaceRow) int { return cmp.Compare(b.Off, a.Off) })
	var out []charts.PaceRow
	sawSize := false
	for _, r := range rows {
		if r.ID == lang.Len || r.ID == charts.PaceShort {
			if sawSize && len(rows) > 4 {
				continue // 字數跟短句講的是同一件事，只留差別較大的那一項
			}
			sawSize = true
		}
		out = append(out, r)
		if len(out) == 5 {
			break
		}
	}
	if len(out) > 3 {
		// 保留所有差得夠明顯的（最多 5 條），至少留 3 條
		cut := len(out)
		for cut > 3 && out[cut-1].Off < 0.5 {
			cut--
		}
		out = out[:cut]
	}
	return out
}

func (v *pairView) diffs() {
	p := v.person
	if p.Theirs < charts.MinTheirs {
		charts.Section(locales.CardThemTooFew(), locales.CardThemTooFewWhy())
		return
	}
	picked := pickDiffRows(p)
	if len(picked) == 0 {
		return
	}
	title := charts.ClueText(charts.PaceClues(picked), locales.NameThem(), locales.CardSamePace())
	charts.Section(title, locales.CardPickedSub())
	ui.Row().Style(s.Justify(s.End), s.Margin(-6, 0, 6, 0)).Children(func() { charts.Legend(locales.NameYou(), locales.NameThem()) })
	k, n := charts.GrowIn(v.print), len(picked)
	for i, r := range picked {
		ui.Row().Label(locales.CardPaceTell(r.Title(), r.Show(r.Me), r.Show(r.Them))).Style(s.Gap(12), s.Align(s.Center), s.Padding(8, 0), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
			ui.Column().Style(s.Width(152), s.NoShrink(true), s.Gap(1)).Children(func() {
				ui.Text(r.Title()).Style(s.FontWeight(s.Medium), look.One)
				ui.Text(r.What).Style(look.Muted, look.Tiny) // 別的語言較長，放不下就換行，不切字
			})
			charts.Dumbbell(r, k, i, n)
			ui.Column().Style(s.Width(96), s.NoShrink(true), s.FontSize(12), s.LineHeight(1.45), s.FontFeatures("tnum")).Children(func() {
				ui.Text(locales.CardYouVal(r.Show(r.Me))).Style(look.Bold, s.TextColor(look.MeText), look.One)
				ui.Text(locales.CardThemVal(r.Show(r.Them))).Style(look.Muted, look.One)
			})
		})
	}
}

func (v *pairView) interaction() {
	j, p := v.journey, v.person
	hasOpens := j.Opens > 0
	hasWait := p.Wait >= 0 || p.Mate.TheirWait >= 0
	if !hasOpens && !hasWait {
		return
	}
	title := locales.CardReplyTitle()
	if hasOpens {
		mePct := float64(j.My) / float64(j.Opens) * 100
		switch {
		case mePct >= 55:
			title = locales.CardYouStartMore()
		case mePct <= 45:
			title = locales.CardThemStartMore()
		default:
			title = locales.CardEvenStart()
		}
	}
	charts.Section(title, locales.CardReplySub())
	if hasOpens {
		mePct := float64(j.My) / float64(j.Opens) * 100
		barW := min(max(float32(mePct), 1), 99)
		ui.Column().Style(s.Padding(10, 0, 12, 0), s.BorderWidth(1, 0, 0, 0), look.Line, s.Gap(6)).Children(func() {
			ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
				ui.Text(locales.CardWhoStarts()).Style(s.FontWeight(s.Medium))
				ui.Text(locales.CardTimesAll(say.TimesOf(j.Opens))).Style(look.Muted, look.Tiny, s.FontFeatures("tnum"))
			})
			ui.Row().Label(locales.CardStartTell(say.Pct(mePct), say.Pct(100-mePct))).Style(s.Justify(s.SpaceBetween), s.FontFeatures("tnum"), s.FontSize(13)).Children(func() {
				ui.Text(locales.CardYouFirst(say.Pct(mePct), say.TimesOf(j.My))).Style(look.Bold, s.TextColor(look.MeText))
				ui.Text(locales.CardThemFirst(say.Pct(100-mePct), say.TimesOf(j.Opens-j.My))).Style(look.Muted)
			})
			ui.Row().Style(s.Width(s.Fill), s.Height(10), s.Gap(2)).Children(func() {
				ui.Box().Style(s.Width(s.Percent(barW)), s.Height(10), s.Radius(3), s.Background(look.Me))
				ui.Box().Style(look.Rest, s.Height(10), s.Radius(3), s.Background(s.Palette.TextMuted))
			})
		})
	}
	if hasWait {
		marks := []charts.Mark{{At: 0, Text: say.Span(5)}, {At: charts.WaitAt(60), Text: say.Span(60)}, {At: charts.WaitAt(600), Text: say.Span(600)}, {At: charts.WaitAt(3600), Text: say.Span(3600)}, {At: 1, Text: say.Span(21600)}}
		ui.Column().Style(s.Padding(10, 0, 0, 0), s.BorderWidth(1, 0, 0, 0), look.Line, s.Gap(8)).Children(func() {
			ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
				ui.Text(locales.CardReplySpeed()).Style(s.FontWeight(s.Medium))
				ui.Text(locales.CardSlower()).Style(look.Muted, look.Tiny)
			})
			waitNum := s.Of(s.Width(82), s.NoShrink(true), s.TextAlign(s.End), s.FontSize(13), s.LineHeight(1.2), s.FontFeatures("tnum"), look.One)
			for i, val := range []int{p.Wait, p.Mate.TheirWait} {
				if val < 0 {
					continue
				}
				c, label := look.Me, locales.CardYouVal(say.Span(val))
				if i == 1 {
					c, label = s.Palette.TextMuted, locales.CardThemVal(say.Span(val))
				}
				ui.Row().Style(s.Gap(12), s.Height(18), s.Align(s.Center)).Children(func() {
					ui.Box().Label(label).Style(look.Rest, s.Height(18)).Draw(func(q *ui.Painter, r ui.Rect) {
						y := r.Y + r.H/2
						q.Line(r.X, y, r.X+r.W, y, 2, look.Them)
						for _, m := range marks {
							x := min(max(r.X+r.W*m.At, r.X+1), r.X+r.W-1)
							q.Line(x, y-4, x, y+4, 2, look.Them)
						}
					}).Children(func() {
						ui.Box().Style(s.Position(s.Absolute), s.Left(s.Percent(charts.WaitAt(float64(val))*100)), s.Top(3), s.Margin(0, 0, 0, -6), s.Width(12), s.Height(12), s.Radius(6), s.Background(c))
					})
					ui.Text(label).Style(waitNum, look.Muted, s.When(i == 0, s.Of(s.TextColor(look.MeText), look.Bold)))
				})
			}
			ui.Row().Style(s.Gap(12), s.Height(18), s.Margin(1, 0, 0, 0), look.Muted, look.Tiny).Children(func() {
				ui.Box().Style(look.Rest, s.Height(18)).Children(func() { charts.RulerMarks(marks, "") })
				ui.Box().Style(waitNum)
			})
		})
	}
}

func (v *pairView) words() {
	var hasName func(string) bool
	if v.mask {
		hasName = tone.NewNameFilter([]string{v.person.Name})
	}
	st := v.a.State.Peek()
	m := v.person.Mate
	ours := filterCardWords(st, m.Ours, hasName)
	oursName := locales.CardOurs()
	if len(ours) == 0 && len(m.Both) > 0 {
		var both []string
		for _, b := range m.Both {
			both = append(both, b.Word)
		}
		if ours = filterCardWords(st, both, hasName); len(ours) > 0 {
			oursName = locales.CardBoth()
		}
	}
	wordsCard(locales.CardEachWords(), []cardWordGroup{
		{oursName, ours, false},
		{locales.CardYouToThem(), filterCardWords(st, m.Mine, hasName), true},
		{locales.CardTheySay(), filterCardWords(st, m.Theirs, hasName), false},
	})
}

// pairImage 把一對一關係畫成直式分享長圖，並裁掉底部多餘背景。
func pairImage(a *app.App, p *tone.Person, j *tone.Journey, extra tone.PairCard, mask, years, dark bool) *image.RGBA {
	const pad = 36
	return RenderFitLongCard(dark, func(compact int) {
		(&pairView{a: a, person: p, journey: j, extra: extra, print: YearW - pad*2, mask: mask, years: years, compact: compact}).draw()
		masked := "no"
		if mask {
			masked = "yes"
		}
		LongCardFooter(locales.CardPairNote(masked))
	})
}

// ShootPair 打開一對一分享長圖的預覽。k 是 nil 時用預設選項：顯示真名、不加每年熱度圖、底色跟著現在畫面。
func ShootPair(a *app.App, p *tone.Person, j *tone.Journey, k *app.PairShot) {
	if k == nil {
		if p == nil || j == nil {
			return
		}
		extra, err := a.Core.PairCard(a.State.Peek().Target, p.ID)
		if err != nil {
			a.Err.Set(locales.ServerRecordFail(say.Err(err)))
			return
		}
		k = &app.PairShot{
			Person: p, Journey: j, Extra: extra,
			Mask:  ui.NewSignal(false),
			Years: ui.NewSignal(false),
			Dark:  ui.NewSignal(a.C.Theme().Dark),
			Bmp:   ui.NewSignal[*ui.Bitmap](nil),
		}
	}
	if k.Person == nil || k.Journey == nil {
		return
	}
	a.C.Post(func() {
		k.Img = pairImage(a, k.Person, k.Journey, k.Extra, k.Mask.Peek(), k.Years.Peek(), k.Dark.Peek())
		k.Bmp.Set(ui.NewBitmap(k.Img))
		a.PairShot.Set(k)
	})
}

func PairShotDialog(a *app.App) {
	ui.DialogFor(a.PairShot, func(k *app.PairShot, panel ui.Element) {
		hasYears := len(tone.ComparableYearHours(k.Extra.YearHours, tone.MinYearHourMsgs)) >= 2
		LongShotDialog(panel, LongShotDialogOpts{
			PreviewLabel: locales.CardPairPreview(),
			Bmp:          k.Bmp,
			Controls: func() {
				ui.Checkbox(k.Mask, locales.CardMaskNames())
				if hasYears {
					ui.Checkbox(k.Years, locales.CardAddYears())
				}
				ui.Checkbox(k.Dark, locales.CardDark())
				ui.Watch(func() string { return fmt.Sprint(k.Mask.Get(), k.Years.Get(), k.Dark.Get()) }, func(_, _ string) { ShootPair(a, k.Person, k.Journey, k) })
			},
			Note: func() string {
				if k.Mask.Get() {
					return locales.CardPairMasked()
				}
				return locales.CardPairNamed()
			},
			OnClose: func() { a.PairShot.Set(nil) },
			OnSave:  func() { savePair(a, k) },
		})
	})
}

func savePair(a *app.App, k *app.PairShot) {
	name := locales.CardPairFile(SafeFileName(k.Person.Name))
	if k.Mask.Peek() {
		name = locales.CardPairFileMasked()
	}
	SaveLongCard(a, k.Img, name, func() { a.PairShot.Set(nil) })
}
