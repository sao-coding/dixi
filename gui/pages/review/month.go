package review

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"dixi/gui/app"
	"dixi/gui/cards"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 月份回顧畫面 ----------

type monthView struct {
	*tone.MonthReview
	reviewLook
}

func (v *monthView) day(i int) time.Time {
	return time.Date(v.Year, time.Month(v.Month), 1+i, 0, 0, 0, 0, time.Local)
}

func (v *monthView) whole() bool {
	return v.From.Day() == 1 && v.To.Day() == len(v.Days)
}

func (v *monthView) hiddenNames() []string {
	return collectHiddenNames(v.a, v.People, v.Rooms, v.Spree, v.Nights, v.Busy, v.Talks, v.Talk, v.ScopeName)
}

func (v *monthView) topSticker() (tone.Count, bool) {
	return filterReviewStickers(v.a, v.Media, v.print, v.mask, v.hiddenNames())
}

func (v *monthView) fresh() []tone.YearWord {
	return filterReviewWords(v.a, v.Words, v.print, v.mask, v.hiddenNames())
}

func (v *monthView) draw() {
	if v.mask {
		for _, p := range slices.Concat(v.People[:min(5, len(v.People))], v.Rooms[:min(3, len(v.Rooms))]) {
			v.name(p.ID, p.Name, p.Room)
		}
		for _, t := range v.Talk {
			if !t.Me {
				v.memberName(t.Name, false)
			}
		}
	}
	part := func(f func()) { ui.Column().Style(s.Width(s.Fill)).Children(f) }
	part(v.hero)
	if v.Mine == 0 {
		part(func() {
			look.Para(locales.ReviewNoneThisMonth()).Style(look.Muted)
		})
		return
	}
	if v.Media.Total > 0 {
		part(func() { v.drawMedia() })
	}
	part(v.calendar)
	part(v.people)
	if (v.ScopeKind == "group" || v.ScopeKind == "server" || v.ScopeKind == "channel" || len(v.Rooms) > 0) && v.TopicOpens > 0 {
		part(v.topics)
	}
	if v.Busy >= 0 && v.Days[v.Busy] >= 5 {
		part(v.busy)
	}
	if v.Spree != nil {
		part(v.spree)
	}
	if len(v.Nights) >= 3 {
		part(v.nights)
	}
	if len(v.Hours) >= 2 {
		part(v.hours)
	} else if len(v.Hours) == 1 {
		part(func() { cards.HoursCard(v.Hours[0].Hours, [24]int{}, "") })
	}
	if ws := v.fresh(); v.words && len(ws) > 0 {
		part(func() { v.said(ws) })
	}
}

func (v *monthView) shortText() string {
	var out []string
	for _, c := range v.Short {
		out = append(out, locales.ReviewOnlyTo(say.SourceName(c.Source), say.Md(c.To)))
	}
	return joinAll(out, locales.UiJoin)
}

func (v *monthView) hero() {
	big := float32(116)
	if v.print > 0 {
		big = 108
	}
	ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Wrap(true)).Children(func() {
		ui.Text(say.YearText(v.Year)).Style(look.Muted, s.FontSize(16), s.FontWeight(s.Semibold), s.FontFeatures("tnum"))
		if lbl := scopeChipLabel(v.Scope, v.ScopeName, v.ScopeKind, v.mask); lbl != "" {
			ui.Text("·").Style(look.Muted, s.FontSize(16))
			ui.Text(lbl).Style(s.Padding(2, 9), s.Radius(6), s.Background(look.Them), s.FontSize(13), s.FontWeight(s.Medium))
		}
	})
	ui.Text(monthLong(v.Year, v.Month)).Style(s.FontSize(big), s.LineHeight(1.05), s.FontWeight(s.Black), s.LetterSpacing(-big*0.04), s.FontFeatures("tnum"), s.Margin(-2, 0, 6, -big*0.04), s.NoWrap(true))

	hot, name := s.Of(s.TextColor(look.MeText), s.FontWeight(s.Bold)), s.FontWeight(s.Bold)
	ui.RichText(func() {
		switch {
		case !v.whole() && v.From.Day() > 1:
			ui.Text(locales.ReviewHeroRange(say.Md(v.From), say.Md(v.To)))
		case !v.whole():
			ui.Text(locales.ReviewHeroUntil(say.Md(v.To)))
		default:
			ui.Text(locales.ReviewHeroMonth())
		}
		ui.Text(unbroken(say.Msgs(v.Mine))).Style(hot)
		ui.Text(locales.ReviewHeroOn())
		ui.Text(unbroken(say.DaysOf(v.Active))).Style(hot)
		ui.Text(locales.ReviewHeroSpoke())
		switch {
		case v.ScopeKind == "group" || v.ScopeKind == "server" || v.ScopeKind == "channel":
			if v.All > v.Mine {
				ui.Text("\n" + locales.ReviewHeroHere())
				ui.Text(unbroken(say.Msgs(v.All))).Style(name)
				ui.Text(locales.ReviewHeroShare(fmt.Sprintf("%.0f", float64(v.Mine)/float64(v.All)*100)))
			}
		case v.ScopeKind == "solo":
			if v.All > v.Mine {
				ui.Text("\n" + locales.ReviewHeroBoth())
				ui.Text(unbroken(say.Msgs(v.All))).Style(name)
				ui.Text(locales.ReviewStop())
			}
		case len(v.People) > 0:
			ui.Text("\n" + locales.ReviewHeroTopPerson())
			ui.Text(v.name(v.People[0].ID, v.People[0].Name, false)).Style(name)
			ui.Text(locales.ReviewStop())
		case len(v.Rooms) > 0:
			ui.Text("\n" + locales.ReviewHeroTopRoom())
			ui.Text(v.name(v.Rooms[0].ID, v.Rooms[0].Name, true)).Style(name)
			ui.Text(locales.ReviewStop())
		}
	}).Style(s.FontSize(22), s.LineHeight(1.6), s.FontWeight(s.Medium), s.MaxWidth(700))

	var notes []string
	if v.Mine > 0 && v.Mine < 15 {
		notes = append(notes, locales.ReviewFewMessages())
	}
	now := time.Now()
	if v.Year == now.Year() && v.Month == int(now.Month()) {
		notes = append(notes, locales.ReviewOngoing(monthLong(v.Year, v.Month), say.Md(v.To)))
	} else if !v.whole() && v.To.Day() < len(v.Days) {
		notes = append(notes, locales.ReviewNotExported(say.Md(v.To)))
	}
	if x := v.shortText(); x != "" {
		notes = append(notes, locales.ReviewSentence(x))
	}
	than := ""
	if b := v.Before; b != nil {
		dir, n := compared(b.Now, b.Then)
		was := say.MonthLabel(v.PrevYear, v.PrevMonth, v.PrevYear != v.Year)
		if b.To.Day() == len(v.Days) {
			than = locales.ReviewThan(was, dir, n)
		} else {
			than = locales.ReviewThanBothMonths(say.Md(v.day(0)), say.Md(b.To), was, dir, n)
		}
	}
	if t := strings.Trim(strings.Join(notes, gap())+"\n"+than, "\n"); t != "" {
		ui.Text(t).Style(look.Muted, s.FontSize(14), s.LineHeight(1.7), s.Margin(10, 0, 0, 0), s.MaxWidth(700))
	}
}

func (v *monthView) drawMedia() {
	top, ok := v.topSticker()
	drawReviewMedia("month", v.Media, top, ok, v.print)
}

func (v *monthView) calendar() {
	title := locales.ReviewTalkedDays(v.Active)
	if all := int(math.Round(v.To.Sub(v.From).Hours()/24)) + 1; v.Active == all {
		title = locales.ReviewEveryDay()
	} else if all-v.Active <= 5 && v.Active > 15 {
		title = locales.ReviewOnlyQuiet(all - v.Active)
	}
	sub := ""
	if n := v.Streak[1] - v.Streak[0] + 1; n >= 3 {
		sub = locales.ReviewStreak(n, say.Md(v.day(v.Streak[0])), say.Md(v.day(v.Streak[1])))
	}
	if v.print == 0 {
		sub = thenSay(sub, locales.ReviewPickDay())
	}
	charts.Section(title, sub)

	first := v.day(0)
	lead := (int(first.Weekday()) + 6) % 7
	total := len(v.Days)
	rows := (lead + total + 6) / 7
	today := time.Now()
	keyOf := func(t time.Time) int { return t.Year()*1000 + t.YearDay() }
	todayKey, fromKey, toKey := keyOf(today), keyOf(v.From), keyOf(v.To)

	counts := make([]int, total)
	kinds := map[int]bool{}
	for i, n := range v.Days {
		k := keyOf(v.day(i))
		switch {
		case k > todayKey:
			counts[i] = charts.NotYet
		case k < fromKey || k > toKey:
			counts[i] = charts.NoData
		default:
			counts[i] = n
		}
		kinds[min(counts[i], 1)] = true
	}
	steps := charts.Shades(counts)

	cellH := float32(42)
	if v.print > 0 {
		cellH = 34
	}
	k := charts.GrowIn(v.print)
	look.WhenSeen(ui.Column().Style(s.Width(s.Fill), s.MaxWidth(440), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			for _, d := range charts.WeekOrder {
				ui.Text(say.WeekShort(int(d))).Style(look.Rest, s.Basis(0), s.TextAlign(s.Center), look.Muted, look.Tiny, s.NoWrap(true))
			}
		})
		for r := range rows {
			ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				for col := range 7 {
					idx := r*7 + col - lead
					if idx < 0 || idx >= total {
						ui.Box().Style(look.Rest, s.Basis(0), s.Height(cellH))
						continue
					}
					n := counts[idx]
					dt := v.day(idx)
					tell := ""
					switch n {
					case charts.NotYet:
						tell = locales.ReviewNotYet()
					case charts.NoData:
						tell = locales.ReviewNotInExport()
					case 0:
						tell = locales.ReviewSaidNothing()
					default:
						tell = locales.ReviewYouSent(say.Msgs(n))
					}
					label := locales.UiJoin(say.FullDay(dt), tell)
					dayText := fmt.Sprint(idx + 1)

					var cellLook s.Attr
					textLook := s.Of(look.Tiny, look.Bold, s.FontFeatures("tnum"))
					switch n {
					case charts.NotYet:
						cellLook = s.Of(s.Background(s.Transparent), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
						textLook = s.Of(textLook, look.Muted, s.Opacity(0.4))
					case charts.NoData:
						cellLook = s.Of(s.Background(s.Transparent), s.BorderWidth(1), s.BorderColor(look.OnC))
						textLook = s.Of(textLook, look.Muted, s.Opacity(0.45))
					case 0:
						cellLook = s.Background(look.Them)
						textLook = s.Of(textLook, look.Muted)
					default:
						lv := charts.Shade(steps, n)
						cellLook = s.Background(charts.Tint(true, lv))
						textLook = s.Of(textLook, s.TextColor(charts.HeatTextColor(true, lv)))
					}
					base := s.Of(look.Rest, s.Basis(0), s.Height(cellH), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), cellLook, look.Appear(k, idx, total))
					if v.print == 0 && n > 0 {
						talks := v.Talks[idx]
						ui.ButtonBase().Label(label).Tooltip(label).Style(base, look.Press, s.Hover(s.Opacity(0.86))).OnClick(func() {
							if len(talks) == 1 {
								openTalk(v.a, talks[0])
							} else {
								v.a.Annual.Day.Set(&app.YearDay{At: dt, Talks: talks})
							}
						}).Children(func() {
							ui.Text(dayText).Style(textLook)
						})
					} else {
						el := ui.Box().Label(label).Style(base).Children(func() {
							ui.Text(dayText).Style(textLook)
						})
						if v.print == 0 {
							el.Tooltip(label)
						}
					}
				}
			})
		}
		ui.Row().Style(s.Wrap(true), s.GapX(14), s.GapY(4), s.Align(s.Center), s.Margin(8, 0, 0, 0), look.Muted, look.Tiny).Children(func() {
			key := func(n int, text string) {
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoWrap(true)).Children(func() {
					ui.Box().Style(s.Width(12), s.Height(12), s.Radius(3), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
						switch n {
						case charts.NotYet:
							p.Border(r, s.Palette.Border, 1, 3)
						case charts.NoData:
							p.Border(r, look.OnC, 1, 3)
						case 0:
							p.Fill(r, look.Them, 3)
						default:
							p.Fill(r, charts.Tint(true, charts.Shade(steps, n)), 3)
						}
					})
					ui.Text(text).Style(s.FontFeatures("tnum"))
				})
			}
			ui.Text(locales.ReviewThatDay())
			if kinds[0] {
				key(0, locales.ReviewKeyOne("0"))
			}
			for i, n := range steps {
				switch {
				case i == len(steps)-1:
					key(n, locales.ReviewKeyMore(say.Commas(float64(n))))
				case steps[i+1] == n+1:
					key(n, locales.ReviewKeyOne(fmt.Sprint(n)))
				default:
					key(n, locales.ReviewKeyRange(say.Commas(float64(n)), say.Commas(float64(steps[i+1]-1))))
				}
			}
			if kinds[charts.NoData] {
				key(charts.NoData, locales.ReviewKeyNotInExport())
			}
			if kinds[charts.NotYet] {
				key(charts.NotYet, locales.ReviewNotYet())
			}
		})
	}), k)
}

func (v *monthView) people() {
	drawReviewPeople(&v.reviewLook, "month", v.ScopeKind, scopeTitle(v.Scope, v.ScopeName, v.ScopeKind), v.Mine, v.All, v.InRooms, v.Alone, v.People, v.Rooms, v.Speakers, v.Rank, v.Talk, v.Channels)
}

func (v *monthView) topics() {
	drawReviewTopics("month", v.ScopeKind, v.TopicOpens, v.TopicReplied, v.print)
}

func (v *monthView) busy() {
	drawReviewBusy(&v.reviewLook, v.day(v.Busy), v.Days[v.Busy], v.BusyAt, v.Talks[v.Busy])
}

func (v *monthView) spree() {
	drawReviewSpree(&v.reviewLook, "month", v.Spree)
}

func (v *monthView) nights() {
	ticks := make([]nightTick, 0, 5)
	nDays := len(v.Days)
	for d := 1; d <= nDays; d += 7 {
		label := locales.ReviewDayTick(fmt.Sprint(d))
		if say.English() {
			label = say.Md(v.day(d - 1))
		}
		ticks = append(ticks, nightTick{at: float32(d-1) / float32(max(nDays, 1)), label: label})
	}
	drawReviewNights(&v.reviewLook, "month", v.Nights, v.Latest, nDays, v.day, ticks)
}

func (v *monthView) hours() {
	prev, cur := v.Hours[0], v.Hours[1]
	cross := v.PrevYear != v.Year
	prevLbl := say.MonthLabel(v.PrevYear, v.PrevMonth, cross)
	curLbl := say.MonthLabel(v.Year, v.Month, cross)
	if title := say.MonthHoursConclusion(prev, cur, prevLbl, curLbl); title != "" {
		sub := locales.ReviewMonthHoursSub(prevLbl)
		charts.Section(title, sub)
	}
	charts.DrawMonthHoursHeatmap(prev, cur, prevLbl, curLbl, v.print)
	if v.print == 0 {
		ui.Box().Style(s.Height(22))
		charts.DrawMonthWeekdayHeatmap(prev, cur, prevLbl, curLbl, v.print)
	}
}

func (v *monthView) said(ws []tone.YearWord) {
	prevLbl := say.MonthLabel(v.PrevYear, v.PrevMonth, v.PrevYear != v.Year)
	title := locales.ReviewSaidOften(ws[0].Word)
	sub := locales.ReviewSaidNoCompare()
	if v.WordsCompared {
		title = locales.ReviewSaidNew("month", ws[0].Word)
		sub = locales.ReviewSaidRare(prevLbl)
	}
	if v.print == 0 {
		sub = thenSay(sub, locales.ReviewPickWord())
	}
	from := time.Date(v.Year, time.Month(v.Month), 1, 0, 0, 0, 0, time.Local)
	to := from.AddDate(0, 1, -1)
	drawReviewWords(v.a, ws, title, sub, prevLbl, v.WordsCompared, v.print, func(word string) {
		findWordRange(v.a, word, from, to, v.Scope, v.ScopeName, v.ScopeKind)
	})
}
