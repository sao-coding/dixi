package say

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"dixi/internal/tone"
	"dixi/locales"
)

// ClockHour 把 0–23 時寫成平常的講法，放在句子中間用。
func ClockHour(h int) string {
	h = ((h % 24) + 24) % 24
	n := fmt.Sprint((h+11)%12 + 1)
	switch {
	case h == 0:
		return locales.HoursMidnight()
	case h == 12:
		return locales.HoursNoon()
	case English():
		return Hour12(h)
	case h < 5:
		return locales.HoursSmall(n)
	case h < 9:
		return locales.HoursEarly(n)
	case h < 12:
		return locales.HoursMorning(n)
	case h < 18:
		return locales.HoursAfternoon(n)
	default:
		return locales.HoursEvening(n)
	}
}

func hourDist(a, b int) int {
	d := (a - b + 24) % 24
	return min(d, 24-d)
}

// 句子裡挑說法用的代號：上升還是下降、哪一段時間、講的是誰。
func ShiftDir(diff float64) string {
	if diff >= 0 {
		return "up"
	}
	return "down"
}

const (
	bandNight   = "night"   // 0–5 點
	bandDay     = "day"     // 9–18 點
	bandEvening = "evening" // 18–24 點
)

// 句子的主詞是誰。值是原本就在用的中文，只拿來判斷，不直接寫到畫面上。
const (
	AtUs     = "你們"
	AtRoom   = "這個群組"
	AtServer = "這個伺服器"
)

// whereCode 把主詞換成句子裡挑說法用的代號。空的是只算你。
func whereCode(where string) string {
	switch where {
	case "":
		return "you"
	case AtRoom:
		return "room"
	case AtServer:
		return "server"
	}
	return "us"
}

// HoursConclusion 用一句白話總結這幾年一天裡聊天時段的變化。不到兩年回傳空字串。
func HoursConclusion(ys []tone.YearHours) string {
	return hoursConclusion(ys, "")
}

// RoomHoursConclusion 用一句白話總結這幾年在某處（例如「這個群組」「這個伺服器」「你們」）一天裡聊天時段的變化。
// where 為空字串時等同 HoursConclusion。不到兩年回傳空字串。
func RoomHoursConclusion(ys []tone.YearHours, where string) string {
	return hoursConclusion(ys, where)
}

func hoursConclusion(ys []tone.YearHours, where string) string {
	ys = tone.ComparableYearHours(ys, tone.MinYearHourMsgs)
	if len(ys) < 2 {
		return ""
	}
	a, b := ys[0], ys[len(ys)-1]
	peakA, _ := a.PeakHour()
	peakB, _ := b.PeakHour()

	nightA, nightB := a.NightPct(), b.NightPct()
	dayA, dayB := a.DayPct(), b.DayPct()
	eveA, eveB := a.EveningPct(), b.EveningPct()

	who, from, to := whereCode(where), fmt.Sprint(a.Year), fmt.Sprint(b.Year)
	// 先看深夜（0–5 點）有沒有大挪移
	if d := nightB - nightA; math.Abs(d) >= 10 {
		return locales.HoursShift(who, bandNight, from, Pct(nightA), ShiftDir(d), to, Pct(nightB))
	}
	// 再看最常聊的鐘點有沒有明顯移動（至少差 2 小時）
	if hourDist(peakA, peakB) >= 2 {
		since := "last"
		if len(ys) >= 3 {
			prevPeak, _ := ys[len(ys)-2].PeakHour()
			if hourDist(prevPeak, peakB) <= 1 && hourDist(peakA, prevPeak) >= 2 {
				since = "two"
			}
		}
		return locales.HoursMoved(who, from, ClockHour(peakA), since, to, ClockHour(peakB))
	}
	// 否則看早／晚／深夜哪一段占比變化最明顯
	type band struct {
		name string
		a, b float64
	}
	best := band{}
	for _, x := range []band{{bandNight, nightA, nightB}, {bandDay, dayA, dayB}, {bandEvening, eveA, eveB}} {
		if math.Abs(x.b-x.a) > math.Abs(best.b-best.a) {
			best = x
		}
	}
	if d := best.b - best.a; math.Abs(d) >= 6 {
		return locales.HoursShift(who, best.name, from, Pct(best.a), ShiftDir(d), to, Pct(best.b))
	}
	if len(ys) == 2 {
		return locales.HoursSameTwo(from, to, who, ClockHour(peakB))
	}
	return locales.HoursSameAll(who, ClockHour(peakB))
}

// HoursCompareNote 比較「你」跨所有年份合計與整體聊天時段的差異；只有在差異明顯時才回傳白話對照一句。
func HoursCompareNote(ys []tone.YearHours, mine tone.YearHours, where string) string {
	ys = tone.ComparableYearHours(ys, tone.MinYearHourMsgs)
	if len(ys) < 2 || mine.N < tone.MinYearHourMsgs || where == "" {
		return ""
	}
	all := tone.SumYearHours(ys)
	if all.N == 0 {
		return ""
	}
	who := whereCode(where)
	myPeak, myPct := mine.PeakHour()
	allPeak, _ := all.PeakHour()
	if hourDist(myPeak, allPeak) >= 2 && myPct >= 6 {
		later := (myPeak - allPeak + 24) % 24
		switch {
		case later <= 11:
			return locales.HoursYouLater(ClockHour(myPeak), who, later)
		case later == 12:
			return locales.HoursYouOpposite(ClockHour(myPeak), who)
		}
		return locales.HoursYouEarlier(ClockHour(myPeak), who, 24-later)
	}
	type band struct {
		name      string
		mine, all float64
	}
	best := band{}
	for _, b := range []band{
		{bandNight, mine.NightPct(), all.NightPct()},
		{bandDay, mine.DayPct(), all.DayPct()},
		{bandEvening, mine.EveningPct(), all.EveningPct()},
	} {
		if math.Abs(b.mine-b.all) > math.Abs(best.mine-best.all) {
			best = b
		}
	}
	if math.Abs(best.mine-best.all) >= 10 {
		return locales.HoursYouBand(best.name, Pct(best.mine), who, moreOrLess(best.mine > best.all), Pct(best.all))
	}
	return ""
}

func moreOrLess(more bool) string {
	if more {
		return "more"
	}
	return "less"
}

// WeekdayConclusion 用一句白話總結你這幾年星期幾傳訊息的變化。不到兩年回傳空字串。
func WeekdayConclusion(ys []tone.YearHours) string {
	return RoomWeekdayConclusion(ys, "")
}

// RoomWeekdayConclusion 用一句白話總結整體（或 where 空字串時只算你）星期幾聊天比例的變化。不到兩年回傳空字串。
func RoomWeekdayConclusion(ys []tone.YearHours, where string) string {
	ys = tone.ComparableYearHours(ys, tone.MinYearHourMsgs)
	if len(ys) < 2 {
		return ""
	}
	a, b := ys[0], ys[len(ys)-1]
	who, from, to := whereCode(where), fmt.Sprint(a.Year), fmt.Sprint(b.Year)
	wkndA, wkndB := a.WeekendPct(), b.WeekendPct()
	if d := wkndB - wkndA; math.Abs(d) >= 6 {
		return locales.HoursWeekend(who, from, Pct(wkndA), ShiftDir(d), to, Pct(wkndB))
	}
	dayA, _ := a.PeakWeekday()
	dayB, pctB := b.PeakWeekday()
	if dayA != dayB && pctB-b.WeekPct(dayA) >= 2.0 {
		return locales.HoursDayMoved(who, from, weekIn(dayA), to, weekIn(dayB), Pct(pctB))
	}
	if len(ys) == 2 {
		return locales.HoursDaySameTwo(from, to, who, weekIn(dayB), Pct(pctB))
	}
	return locales.HoursDaySameAll(who, weekIn(dayB), Pct(pctB))
}

// weekIn 是放在句子裡的星期：「週五」「Friday」。
func weekIn(d int) string {
	if English() {
		return WeekLong(d)
	}
	return WeekShort(d)
}

// WeekdayCompareNote 比較「你」與整體的星期幾聊天比例，只有差異明顯時才回傳一句對照。
func WeekdayCompareNote(ys []tone.YearHours, mine tone.YearHours, where string) string {
	ys = tone.ComparableYearHours(ys, tone.MinYearHourMsgs)
	if len(ys) < 2 || mine.N < tone.MinYearHourMsgs || where == "" {
		return ""
	}
	all := tone.SumYearHours(ys)
	if all.N == 0 {
		return ""
	}
	who := whereCode(where)
	if d := mine.WeekendPct() - all.WeekendPct(); math.Abs(d) >= 8 {
		return locales.HoursYouWeekend(Pct(mine.WeekendPct()), who, moreOrLess(d > 0), Pct(all.WeekendPct()))
	}
	myPeak, myPct := mine.PeakWeekday()
	allPeak, _ := all.PeakWeekday()
	if myPeak != allPeak && myPct-mine.WeekPct(allPeak) >= 3.0 {
		return locales.HoursYouDay(weekIn(myPeak), Pct(myPct), who, weekIn(allPeak))
	}
	return ""
}

// MemberHoursConclusion 用一句白話總結群組成員各自聊天時段的差異（例如誰最夜貓）。
// 至少需要兩位訊息數足夠的成員才產生結論。
func MemberHoursConclusion(members []tone.MemberHours) string {
	type stat struct {
		name     string
		me       bool
		nightPct float64
		peakH    int
		peakPct  float64
	}
	var ms []stat
	for _, m := range members {
		if m.N < 15 {
			continue
		}
		yh := tone.YearHours{N: m.N, Hours: m.Hours}
		ph, pp := yh.PeakHour()
		ms = append(ms, stat{name: m.Name, me: m.Me, nightPct: yh.NightPct(), peakH: ph, peakPct: pp})
	}
	if len(ms) < 2 {
		return ""
	}
	byNight := slices.Clone(ms)
	slices.SortStableFunc(byNight, func(a, b stat) int { return cmp.Compare(b.nightPct, a.nightPct) })
	if byNight[0].nightPct >= 18 && byNight[0].nightPct-byNight[1].nightPct >= 6 {
		return locales.HoursNightOwl(MemberName(byNight[0].name, byNight[0].me), YouOr(byNight[0].me), Pct(byNight[0].nightPct))
	}
	var bestA, bestB stat
	bestDist := 0
	for i := range ms {
		for j := i + 1; j < len(ms); j++ {
			if ms[i].peakPct < 8 || ms[j].peakPct < 8 {
				continue
			}
			if d := hourDist(ms[i].peakH, ms[j].peakH); d > bestDist {
				bestDist, bestA, bestB = d, ms[i], ms[j]
			}
		}
	}
	if bestDist >= 3 {
		if bestA.peakH > bestB.peakH {
			bestA, bestB = bestB, bestA
		}
		return locales.HoursTwoPeople(MemberName(bestA.name, bestA.me), YouOr(bestA.me), ClockHour(bestA.peakH), MemberName(bestB.name, bestB.me), YouOr(bestB.me), ClockHour(bestB.peakH))
	}
	return locales.HoursAllAlike(ClockHour(ms[0].peakH))
}

// MonthHoursConclusion 用一句白話總結上個月到這個月聊天時段的變化。
func MonthHoursConclusion(prev, cur tone.YearHours, prevLabel, curLabel string) string {
	if prev.N < tone.MinMonthHourMsgs || cur.N < tone.MinMonthHourMsgs {
		return ""
	}
	peakA, _ := prev.PeakHour()
	peakB, _ := cur.PeakHour()
	nightA, nightB := prev.NightPct(), cur.NightPct()
	dayA, dayB := prev.DayPct(), cur.DayPct()
	eveA, eveB := prev.EveningPct(), cur.EveningPct()

	if d := nightB - nightA; math.Abs(d) >= 10 {
		return locales.HoursMonthShift(bandNight, prevLabel, Pct(nightA), ShiftDir(d), curLabel, Pct(nightB))
	}
	if hourDist(peakA, peakB) >= 2 {
		return locales.HoursMonthMoved(prevLabel, ClockHour(peakA), curLabel, ClockHour(peakB))
	}
	type band struct {
		name string
		a, b float64
	}
	best := band{}
	for _, x := range []band{{bandNight, nightA, nightB}, {bandDay, dayA, dayB}, {bandEvening, eveA, eveB}} {
		if math.Abs(x.b-x.a) > math.Abs(best.b-best.a) {
			best = x
		}
	}
	if d := best.b - best.a; math.Abs(d) >= 6 {
		return locales.HoursMonthShift(best.name, prevLabel, Pct(best.a), ShiftDir(d), curLabel, Pct(best.b))
	}
	return locales.HoursMonthSame(prevLabel, curLabel, ClockHour(peakB))
}

// MonthWeekdayConclusion 用一句白話總結上個月到這個月星期幾聊天比例的變化。
func MonthWeekdayConclusion(prev, cur tone.YearHours, prevLabel, curLabel string) string {
	if prev.N < tone.MinMonthHourMsgs || cur.N < tone.MinMonthHourMsgs {
		return ""
	}
	wkndA, wkndB := prev.WeekendPct(), cur.WeekendPct()
	if d := wkndB - wkndA; math.Abs(d) >= 6 {
		return locales.HoursMonthWeekend(prevLabel, Pct(wkndA), ShiftDir(d), curLabel, Pct(wkndB))
	}
	dayA, _ := prev.PeakWeekday()
	dayB, pctB := cur.PeakWeekday()
	if dayA != dayB && pctB-cur.WeekPct(dayA) >= 2.0 {
		return locales.HoursMonthDayMoved(prevLabel, weekIn(dayA), curLabel, weekIn(dayB), Pct(pctB))
	}
	return locales.HoursMonthDaySame(prevLabel, curLabel, weekIn(dayB), Pct(pctB))
}

// MemberName 是群組裡的一個人，你自己寫「你」。YouOr 是句子裡動詞要看是不是你。
func MemberName(name string, mine bool) string {
	if mine {
		return locales.NameYou()
	}
	return name
}

func YouOr(mine bool) string {
	if mine {
		return "you"
	}
	return "they"
}
