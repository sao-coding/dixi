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

// hours 在「年度回顧」比較今年跟前一年的時段分布（只算你本人），也會畫進分享長圖。
func (v *yearView) hours() {
	ys := tone.ComparableYearHours(v.Hours, tone.MinYearHourMsgs)
	if len(ys) < 2 {
		return
	}
	title := say.HoursConclusion(ys)
	if title == "" {
		return
	}
	sub := locales.HoursVersusYear(fmt.Sprint(ys[0].Year))
	charts.DrawYearHoursSection(charts.YearHoursSpec{Ys: ys, OnlyMe: true, Title: title, Sub: sub, Print: v.print})
}

// yearView 把一年畫出來，畫面和存成圖片都用這一份。
type yearView struct {
	*tone.Year
	a     *app.App
	print float32 // 畫進圖片時的寬度
	mask  bool    // 名字用英文字母代替
	words bool    // 放進這一年才說的詞
	alias map[string]string
}

func (v *yearView) day(i int) time.Time {
	return time.Date(v.Year.Year, 1, 1+i, 0, 0, 0, 0, time.Local)
}

func (v *yearView) whole() bool { // 紀錄涵蓋一整年
	return v.From.YearDay() == 1 && v.To.YearDay() == len(v.Days)
}

func (v *yearView) look() *reviewLook {
	if v.alias == nil {
		v.alias = map[string]string{}
	}
	return &reviewLook{a: v.a, print: v.print, mask: v.mask, words: v.words, alias: v.alias}
}

func (v *yearView) name(id, name string, room bool) string { return v.look().name(id, name, room) }

func (v *yearView) face(id, name string, room bool, size float32) {
	v.look().face(id, name, room, size)
}

func (v *yearView) draw() {
	if v.mask { // 字母照排名給，再輪到其他地方才出現的人
		for _, p := range slices.Concat(v.People[:min(5, len(v.People))], v.Rooms[:min(3, len(v.Rooms))]) {
			v.name(p.ID, p.Name, p.Room)
		}
		for _, t := range v.Talk {
			if !t.Me {
				v.look().memberName(t.Name, false)
			}
		}
	}
	part := func(f func()) { ui.Column().Style(s.Width(s.Fill)).Children(f) }
	part(v.hero)
	if v.Media.Total > 0 {
		part(v.media)
	}
	part(v.calendar)
	part(v.months)
	if len(v.People)+len(v.Rooms) > 0 || len(v.Talk) > 1 || len(v.Channels) > 0 || (v.ScopeKind == "solo" && v.All > v.Mine) {
		part(v.people)
	}
	if (v.ScopeKind == "group" || v.ScopeKind == "server" || v.ScopeKind == "channel" || len(v.Rooms) > 0) && v.TopicOpens > 0 {
		part(v.topics)
	}
	if v.Busy >= 0 && v.Days[v.Busy] >= 10 {
		part(v.busy)
	}
	if v.Spree != nil {
		part(v.spree)
	}
	if len(v.Nights) >= 5 {
		part(v.nights)
	}
	if ys := tone.ComparableYearHours(v.Hours, tone.MinYearHourMsgs); len(ys) >= 2 {
		part(v.hours)
	} else if len(ys) == 1 {
		part(func() { cards.HoursCard(ys[0].Hours, [24]int{}, "") })
	}
	if ws := v.fresh(); v.words && len(ws) > 0 {
		part(func() { v.said(ws) })
	}
}

// shortText 說哪個平台的紀錄比較早停，沒有就是空的。
func (v *yearView) shortText() string {
	var out []string
	for _, c := range v.Short {
		if c.To.Year() < v.Year.Year {
			out = append(out, locales.ReviewLastWas(say.SourceName(c.Source), say.Ymd(c.To)))
		} else {
			out = append(out, locales.ReviewOnlyTo(say.SourceName(c.Source), say.Md(c.To)))
		}
	}
	return joinAll(out, locales.UiJoin)
}

func (v *yearView) hero() {
	big := float32(136)
	if v.print > 0 {
		big = 128
	}
	if lbl := scopeChipLabel(v.Scope, v.ScopeName, v.ScopeKind, v.mask); lbl != "" {
		ui.Text(lbl).Style(s.AlignSelf(s.Start), s.Padding(2, 9), s.Radius(6), s.Background(look.Them), s.FontSize(13), s.FontWeight(s.Medium), s.Margin(0, 0, 6, 0))
	}
	ui.Text(fmt.Sprint(v.Year.Year)).Style(s.FontSize(big), s.LineHeight(1), s.FontWeight(s.Black), s.LetterSpacing(-big*0.045), s.FontFeatures("tnum"), s.Margin(-big*0.16, 0, 2, -big*0.05), s.NoWrap(true))
	hot, name := s.Of(s.TextColor(look.MeText), s.FontWeight(s.Bold)), s.FontWeight(s.Bold)
	ui.RichText(func() {
		switch {
		case !v.whole() && v.From.YearDay() > 1:
			ui.Text(locales.ReviewHeroRange(say.Md(v.From), say.Md(v.To)))
		case !v.whole():
			ui.Text(locales.ReviewHeroUntil(say.Md(v.To)))
		default:
			ui.Text(locales.ReviewHeroYear())
		}
		ui.Text(unbroken(say.Msgs(v.Mine))).Style(hot)
		ui.Text(locales.ReviewHeroOn())
		ui.Text(unbroken(say.DaysOf(v.Active))).Style(hot)
		ui.Text(locales.ReviewHeroSpoke() + "\n") // 換一行，名字才不會從中間斷開
		switch {
		case v.ScopeKind == "group" || v.ScopeKind == "server" || v.ScopeKind == "channel":
			if v.All > v.Mine {
				ui.Text(locales.ReviewHeroHere())
				ui.Text(unbroken(say.Msgs(v.All))).Style(name)
				ui.Text(locales.ReviewHeroShare(fmt.Sprintf("%.0f", float64(v.Mine)/float64(v.All)*100)))
			}
		case v.ScopeKind == "solo":
			if v.All > v.Mine {
				ui.Text(locales.ReviewHeroBoth())
				ui.Text(unbroken(say.Msgs(v.All))).Style(name)
				ui.Text(locales.ReviewStop())
			}
		case len(v.People) > 0:
			ui.Text(locales.ReviewHeroTopPerson())
			ui.Text(v.name(v.People[0].ID, v.People[0].Name, false)).Style(name)
			ui.Text(locales.ReviewStop())
		case len(v.Rooms) > 0:
			ui.Text(locales.ReviewHeroTopRoom())
			ui.Text(v.name(v.Rooms[0].ID, v.Rooms[0].Name, true)).Style(name)
			ui.Text(locales.ReviewStop())
		}
	}).Style(s.FontSize(24), s.LineHeight(1.6), s.FontWeight(s.Medium), s.MaxWidth(700))
	var notes []string
	than := ""
	if b := v.Before; b != nil {
		dir, n := compared(b.Now, b.Then)
		was := say.YearText(v.Year.Year - 1)
		if b.To.YearDay() == len(v.Days) {
			than = locales.ReviewThan(was, dir, n)
		} else {
			than = locales.ReviewThanBothYears(say.Md(v.day(0)), say.Md(b.To), was, dir, n)
		}
	}
	switch now := time.Now(); {
	case v.Year.Year == now.Year():
		notes = append(notes, locales.ReviewOngoing(say.YearText(v.Year.Year), say.Md(v.To)))
	case !v.whole() && v.To.YearDay() < len(v.Days):
		notes = append(notes, locales.ReviewNotExported(say.Md(v.To)))
	}
	if x := v.shortText(); x != "" {
		notes = append(notes, locales.ReviewSentence(x))
	}
	if t := strings.Trim(strings.Join(notes, gap())+"\n"+than, "\n"); t != "" {
		ui.Text(t).Style(look.Muted, s.FontSize(14), s.LineHeight(1.7), s.Margin(10, 0, 0, 0), s.MaxWidth(700))
	}
}

func (v *yearView) calendar() {
	title := locales.ReviewTalkedDays(v.Active)
	if all := int(math.Round(v.To.Sub(v.From).Hours()/24)) + 1; v.Active == all {
		title = locales.ReviewEveryDay()
	} else if all-v.Active <= 30 && v.Active > 60 {
		title = locales.ReviewOnlyQuiet(all - v.Active)
	}
	sub := ""
	if n := v.Streak[1] - v.Streak[0] + 1; n >= 3 {
		sub = locales.ReviewStreak(n, say.Md(v.day(v.Streak[0])), say.Md(v.day(v.Streak[1])))
	}
	c := charts.YearMap{Title: title, Sub: sub, Year: v.Year.Year, Days: v.Days, From: v.From, To: v.To, Mine: true, Print: v.print}
	if v.print == 0 {
		c.Sub = thenSay(sub, locales.ReviewPickDay())
		c.Pick = func(d time.Time) {
			if t := v.Talks[d.YearDay()-1]; len(t) == 1 {
				openTalk(v.a, t[0])
			} else {
				v.a.Annual.Day.Set(&app.YearDay{At: d, Talks: t})
			}
		}
	}
	c.Draw()
}

// months 每個月一條，下面是那個月最常聊的人。
func (v *yearView) months() {
	best, tops := 0, map[int]bool{}
	for i, n := range v.Months {
		if n > v.Months[best] {
			best = i
		}
		if v.Tops[i] >= 0 {
			tops[v.Tops[i]] = true
		}
	}
	first, last := int(v.From.Month())-1, int(v.To.Month())-1
	var sub []string
	if len(tops) > 0 {
		sub = append(sub, locales.ReviewBarsAndPeople())
	} else {
		sub = append(sub, locales.ReviewBars())
	}
	if v.To.AddDate(0, 0, 1).Day() != 1 {
		sub = append(sub, locales.ReviewMonthCut(monthLong(v.Year.Year, last+1), fmt.Sprint(v.To.Day())))
	}
	for _, c := range v.Short {
		if c.To.Year() == v.Year.Year {
			sub = append(sub, locales.ReviewOnlyTo(say.SourceName(c.Source), say.Md(c.To)))
		}
	}
	charts.Section(locales.ReviewTopMonth(monthLong(v.Year.Year, best+1), say.Msgs(v.Months[best])), joinAll(sub, locales.UiThen))
	k := charts.GrowIn(v.print)
	high := float32(150)
	if v.print > 0 {
		high = 120
	}
	look.WhenSeen(ui.Row().Style(s.Width(s.Fill), s.Align(s.End)).Children(func() {
		for i, n := range v.Months {
			in := i >= first && i <= last
			month := time.Date(v.Year.Year, time.Month(i+1), 1, 0, 0, 0, 0, time.Local)
			long := monthLong(v.Year.Year, i+1)
			tell := locales.UiJoin(long, locales.ReviewYouSent(say.Msgs(n)))
			var top *tone.YearPerson
			if t := v.Tops[i]; t >= 0 && t < len(v.People) {
				top = &v.People[t]
				tell = locales.UiJoin(tell, locales.ReviewMonthTop(v.name(top.ID, top.Name, false), say.Msgs(top.Months[i])))
			}
			if !in {
				tell = locales.UiJoin(long, locales.ReviewNoRecord())
			}
			col := ui.Column().Label(tell).Style(look.Rest, s.Basis(0), s.Align(s.Center))
			if v.print == 0 {
				col.Tooltip(tell)
			}
			col.Children(func() {
				if in {
					ui.Text(say.ShortCount(n)).Style(look.Tiny, s.NoWrap(true), s.FontFeatures("tnum"), s.When(i == best, s.Of(look.Bold, s.TextColor(look.MeText))), s.When(i != best, look.Muted), look.Appear(k, i, 12))
					ui.Box().Style(s.Width(s.Percent(62)), s.Height(max(high*float32(n)/float32(max(v.Months[best], 1)), 2)), s.Radius(4, 4, 0, 0), s.Margin(4, 0, 0, 0), s.Background(charts.Tint(true, map[bool]int{true: 4, false: 3}[i == best])), look.Rise(k, i, 12))
				}
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.BorderStrong))
				ui.Text(say.MonthName(month)).Style(look.Tiny, s.NoWrap(true), s.Margin(7, 0, 9, 0), look.Muted, s.When(!in, s.Of(s.Opacity(0.45))))
				ui.Box().Style(s.Height(30), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					switch {
					case top != nil:
						v.face(top.ID, top.Name, false, 30)
					case in && len(tops) > 0:
						ui.Box().Style(s.Width(5), s.Height(5), s.Radius(2.5), s.Background(s.Palette.BorderStrong))
					}
				})
			})
		}
	}), k)
}

func (v *yearView) people() {
	drawReviewPeople(v.look(), "year", v.ScopeKind, scopeTitle(v.Scope, v.ScopeName, v.ScopeKind), v.Mine, v.All, v.InRooms, v.Alone, v.People, v.Rooms, v.Speakers, v.Rank, v.Talk, v.Channels)
}

// busy 是話最多的一天，一點就是你說的一則，照說話的時間排。
func (v *yearView) busy() {
	drawReviewBusy(v.look(), v.day(v.Busy), v.Days[v.Busy], v.BusyAt, v.Talks[v.Busy])
}

// nights 一點是一個晚上，越下面聊得越晚。
func (v *yearView) nights() {
	w0 := float32(max(len(v.Days), 1))
	step := 1
	if v.print > 0 {
		step = 2
	}
	ticks := make([]nightTick, 0, 12)
	for m := 0; m < 12; m += step {
		at := float32(time.Date(v.Year.Year, time.Month(m+1), 1, 0, 0, 0, 0, time.Local).YearDay()-1) / w0
		ticks = append(ticks, nightTick{at: at, label: say.MonthName(time.Date(v.Year.Year, time.Month(m+1), 1, 0, 0, 0, 0, time.Local))})
	}
	drawReviewNights(v.look(), "year", v.Nights, v.Latest, len(v.Days), v.day, ticks)
}

// topics 畫出這一年在群組開話題與幾成有人接。
func (v *yearView) topics() {
	drawReviewTopics("year", v.ScopeKind, v.TopicOpens, v.TopicReplied, v.print)
}

func (v *yearView) hiddenNames() []string {
	return collectHiddenNames(v.a, v.People, v.Rooms, v.Spree, v.Nights, v.Busy, v.Talks, v.Talk, v.ScopeName)
}

func (v *yearView) media() {
	top, ok := v.topSticker()
	drawReviewMedia("year", v.Media, top, ok, v.print)
}

func (v *yearView) topSticker() (tone.Count, bool) {
	return filterReviewStickers(v.a, v.Media, v.print, v.mask, v.hiddenNames())
}

// fresh 是這一年才常說的詞，扣掉使用者不要的；存成圖片時額外過濾遮字、敏感詞，遮名字時也拿掉含人名或群組名的詞。
func (v *yearView) fresh() []tone.YearWord {
	return filterReviewWords(v.a, v.Words, v.print, v.mask, v.hiddenNames())
}

func (v *yearView) said(ws []tone.YearWord) {
	sub := locales.ReviewSaidRare(say.YearText(v.Year.Year - 1))
	if v.print == 0 {
		sub = thenSay(sub, locales.ReviewPickWord())
	}
	before := locales.ReviewYearBefore()
	if say.English() { // 詞底下的欄位很窄，寫年份才放得下
		before = fmt.Sprint(v.Year.Year - 1)
	}
	drawReviewWords(v.a, ws, locales.ReviewSaidNew("year", ws[0].Word), sub, before, true, v.print, func(word string) {
		findWordRange(v.a, word, time.Date(v.Year.Year, 1, 1, 0, 0, 0, 0, time.Local), time.Date(v.Year.Year, 12, 31, 0, 0, 0, 0, time.Local), v.Scope, v.ScopeName, v.ScopeKind)
	})
}

// spree 是年度回顧的「這一年最長的一次暢聊」。名字照整張回顧的規則遮。
func (v *yearView) spree() {
	drawReviewSpree(v.look(), "year", v.Spree)
}
