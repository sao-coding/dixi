// Package say 是把數字、日期、名稱和 internal/ 說的話，寫成介面語言的字。
package say

import (
	"fmt"
	"math"
	"strings"
	"time"

	"dixi/internal/tone"
	"dixi/locales"

	"github.com/egoist/mygo/i18n"
)

// 數字、日期、時間怎麼寫都在這裡，會跟著介面的語言變。
// 日期的順序每種語言差太多，直接在這裡分；其他有字的都在 locales/（unit 開頭）。

// Lang 是畫面現在的語言：zh-Hant、zh-Hans 或 en。綁定的函式讀到它，換語言時會重跑。
func Lang() string {
	switch tag := i18n.Locale(); {
	case strings.HasPrefix(tag, "en"):
		return "en"
	case i18n.Match([]string{tag}, []string{"zh-Hant", "zh-Hans"}) == "zh-Hans":
		return "zh-Hans"
	}
	return "zh-Hant"
}

func English() bool { return Lang() == "en" }

// ---------- 幾則、幾次 ----------

// Msgs 是「1,234 則」。整句話都是這個時直接用，句子裡有別的數字也可以當成字串傳進去。
func Msgs(n int) string { return locales.UnitMsgs(n, Commas(float64(n))) }

// MsgsRound 是大概幾則，上萬的寫「1.2 萬則」。
func MsgsRound(n int) string { return locales.UnitMsgsRound(n, Thousands(n)) }

func TimesOf(n int) string { return locales.UnitTimes(n, Commas(float64(n))) }

func DaysOf(n int) string { return locales.UnitDays(n, Commas(float64(n))) }

func Headcount(n int) string { return locales.UnitPeople(n, Commas(float64(n))) }

// big 把很大的數字縮短：中文一萬以上寫「1.2 萬」，英文寫「12.3K」。沒有縮就是 false。
func big(n int) (string, bool) {
	switch {
	case n < 10000:
		return "", false
	case !English():
		return Num(float64(n) / 10000), true
	case n >= 999950:
		return Num(float64(n)/1e6) + "M", true
	}
	return Num(float64(n)/1000) + "K", true
}

// Thousands 後面要接「則」「個」：中文寫 {n}則，中間不用空白，這裡會看情況帶一個；英文寫 {n} messages，這裡不帶。
func Thousands(n int) string {
	if t, ok := big(n); ok {
		return locales.UnitWan(t)
	}
	if English() {
		return Commas(float64(n))
	}
	return Commas(float64(n)) + " "
}

// ShortCount 是放在條子上的數字，太長就寫幾萬。
func ShortCount(n int) string {
	if t, ok := big(n); ok {
		return locales.UnitWanTight(t)
	}
	return Commas(float64(n))
}

func Num(v float64) string { return strings.TrimSuffix(fmt.Sprintf("%.1f", v), ".0") }

// Commas 寫出完整的數字：10,342。排行要比大小，不寫成「1 萬」。
func Commas(v float64) string {
	if v < 1000 {
		return Num(v)
	}
	t := fmt.Sprintf("%.0f", v)
	for i := len(t) - 3; i > 0; i -= 3 {
		t = t[:i] + "," + t[i:]
	}
	return t
}

func Count(v float64) string {
	if v >= 1000 {
		return strings.TrimSpace(Thousands(int(v)))
	}
	return Num(v)
}

// ---------- 百分比 ----------

func WholePct(n, total int) string {
	if n <= 0 || total <= 0 {
		return "0%"
	}
	p := float64(n) / float64(total) * 100
	if math.Round(p) == 0 {
		return locales.UnitUnderOne()
	}
	return Pct(p)
}

func Pct(v float64) string { return fmt.Sprintf("%.0f%%", v) }

func ShareText(v float64) string {
	if v > 0 && v < 1 {
		return locales.UnitUnderOne()
	}
	return Pct(v)
}

// Pct1 多寫一位小數，放在說明裡：12.5%。
func Pct1(v float64) string { return fmt.Sprintf("%.1f%%", v) }

// ---------- 日期 ----------

// Dated 照語言挑日期的寫法。
func Dated(t time.Time, zh, en string) string {
	if English() {
		return t.Format(en)
	}
	return t.Format(zh)
}

// Clock 是幾點幾分：21:05，英文是 9:05 PM。
func Clock(t time.Time) string { return Dated(t, "15:04", "3:04 PM") }

// When 是完整的時間：2025年3月2日（日）21:05。
func When(ms int64) string {
	t := time.UnixMilli(ms)
	if English() {
		return t.Format("Mon, Jan 2, 2006, 3:04 PM")
	}
	return t.Format("2006年1月2日") + "（" + WeekNames[t.Weekday()] + "）" + Clock(t)
}

// Day 是列表上的短日期，今年的不寫年份。
func Day(ms int64) string {
	t := time.UnixMilli(ms)
	if t.Year() == time.Now().Year() {
		return Md(t)
	}
	return Ymd(t)
}

func Md(t time.Time) string { return Dated(t, "1/2", "Jan 2") }

func Ymd(t time.Time) string { return Dated(t, "2006/1/2", "Jan 2, 2006") }

func ShortDay(t int64) string { return Ymd(time.UnixMilli(t)) }

func Stamp(ms int64) string {
	t := time.UnixMilli(ms)
	return Dated(t, "2006/1/2 15:04", "Jan 2, 2006, 3:04 PM")
}

func MonthDay(ms int64) string {
	return Dated(time.UnixMilli(ms), "2006年1月2日", "January 2, 2006")
}

// FullDay 是 2025/3/2（日）。
func FullDay(t time.Time) string {
	if English() {
		return t.Format("Mon, Jan 2, 2006")
	}
	return Ymd(t) + "（" + WeekNames[t.Weekday()] + "）"
}

// MdWeek 是 3/2（日）。
func MdWeek(t time.Time) string {
	if English() {
		return t.Format("Mon, Jan 2")
	}
	return Md(t) + "（" + WeekNames[t.Weekday()] + "）"
}

// MonthYear 是哪一年哪一個月，MonthName 只有月份，MonthTick 是圖表刻度上比較短的寫法。
func MonthYear(t time.Time) string { return Dated(t, "2006 年 1 月", "Jan 2006") }

func MonthName(t time.Time) string { return Dated(t, "1 月", "Jan") }

func MonthTick(t time.Time) string { return Dated(t, "2006/1", "Jan 2006") }

// YearText 是「2025 年」，英文只有數字。
func YearText(y int) string { return locales.UnitYear(fmt.Sprint(y)) }

// WeekNames 接在「週」「星期」後面。直接寫到畫面上的請用 WeekShort、WeekLong，英文才對。
var WeekNames = []string{"日", "一", "二", "三", "四", "五", "六"}

// WeekShort 是「週日」「Sun」，WeekLong 是「星期日」「Sunday」。d 是 0 到 6，0 是星期日。
func WeekShort(d int) string {
	if English() {
		return time.Weekday(d).String()[:3]
	}
	return locales.UnitWeekShort(WeekNames[d])
}

func WeekLong(d int) string {
	if English() {
		return time.Weekday(d).String()
	}
	return locales.UnitWeekLong(WeekNames[d])
}

// WeekMark 是圖表邊邊的一個字：「日」「Sun」。
func WeekMark(d int) string {
	if English() {
		return WeekShort(d)
	}
	return WeekNames[d]
}

// ---------- 幾點 ----------

// Hour12 是英文的整點：3 PM。
func Hour12(h int) string {
	return time.Date(2000, 1, 1, (h%24+24)%24, 0, 0, 0, time.UTC).Format("3 PM")
}

// HourMark 是圖表上的整點：「21 點」「9 PM」。
func HourMark(h int) string {
	if English() {
		return Hour12(h)
	}
	return locales.UnitHour(fmt.Sprint(h))
}

// HourTick 是「21 時」，刻度和比較窄的地方用。
func HourTick(h int) string {
	if English() {
		return Hour12(h)
	}
	return locales.UnitHourTick(fmt.Sprint(h))
}

// HourSpan 是一整個小時：「21:00–22:00（晚上 9 點）」「9–10 PM」。
func HourSpan(h int) string {
	if English() {
		a, b := Hour12(h), Hour12(h+1)
		if a[len(a)-2:] == b[len(b)-2:] {
			a = a[:len(a)-3]
		}
		return a + "–" + b
	}
	return locales.HoursSpan(fmt.Sprint(h), fmt.Sprint(h+1), ClockHour(h))
}

func HourPeriod(h int) string {
	switch {
	case h < 5:
		return locales.UnitDawn()
	case h < 9:
		return locales.UnitEarly()
	case h < 12:
		return locales.UnitMorning()
	case h == 12:
		return locales.UnitNoon()
	case h < 18:
		return locales.UnitAfternoon()
	case h < 22:
		return locales.UnitEvening()
	default:
		return locales.UnitLateNight()
	}
}

// periodHour 是「晚上 21 點」，英文只要 9 PM。
func periodHour(h int) string {
	if English() {
		return Hour12(h)
	}
	return HourPeriod(h) + " " + HourMark(h)
}

// LateClock 把傍晚 6 點之後第幾分鐘寫成時間。
func LateClock(after int) string {
	m := (18*60 + after) % (24 * 60)
	h, t := m/60, fmt.Sprintf("%d:%02d", m/60, m%60)
	switch {
	case English():
		return Clock(time.Date(2000, 1, 1, h, m%60, 0, 0, time.UTC))
	case h < 5:
		return locales.UnitDawn() + " " + t
	case h < 12:
		return locales.UnitEarly() + " " + t
	default:
		return locales.UnitEvening() + " " + fmt.Sprintf("%d:%02d", h-12, m%60)
	}
}

// ---------- 多久 ----------

// Span 是回訊息要多久，最多只寫到小時。
func Span(sec int) string {
	switch {
	case sec < 60:
		return locales.UnitSec(fmt.Sprint(sec))
	case sec < 3600:
		return locales.UnitMin(fmt.Sprint((sec + 30) / 60))
	}
	return locales.UnitHr(Num(math.Round(float64(sec)/360) / 10))
}

// Lasted 是從一天到另一天有多久。
func Lasted(from, to int64) string {
	a, b := time.UnixMilli(from), time.UnixMilli(to)
	n := (b.Year()-a.Year())*12 + int(b.Month()-a.Month())
	if b.Day() < a.Day() {
		n--
	}
	switch {
	case n < 2:
		return DaysOf(tone.DaysBetween(from, to) + 1)
	case n < 12:
		return locales.UnitMonths(n)
	case n%12 == 0:
		return locales.UnitYears(n / 12)
	}
	return locales.UnitYearsMonths(n/12, n%12)
}

// SpreeWhen 是「21:04 到 23:40」，跨過半夜的說是隔天。
func SpreeWhen(p *tone.Spree) string {
	a, b := time.UnixMilli(p.From), time.UnixMilli(p.To)
	switch tone.DaysBetween(p.From, p.To) {
	case 0:
		return locales.UnitFromTo(Clock(a), Clock(b))
	case 1:
		return locales.UnitFromToNext(Clock(a), Clock(b))
	}
	return locales.UnitFromTo(Clock(a), Dated(b, "1/2 15:04", "Jan 2, 3:04 PM"))
}

func SpreeLasted(p *tone.Spree) string {
	n := p.Lasted()
	switch {
	case n < 60:
		return locales.UnitMinutes(n)
	case n%60 == 0:
		return locales.UnitHours(n / 60)
	}
	return locales.UnitHoursMin(n/60, n%60)
}

func SpreeDuration(mins int) string {
	if h, m := mins/60, mins%60; h > 0 && m > 0 {
		return locales.UnitHoursMinutes(h, m)
	} else if h > 0 {
		return locales.UnitHours(h)
	}
	return locales.UnitMinutes(mins)
}

func SpreeRange(fromMs, toMs int64) string {
	a, b := time.UnixMilli(fromMs), time.UnixMilli(toMs)
	if a.Year() == b.Year() && a.YearDay() == b.YearDay() {
		return Stamp(fromMs) + " – " + Clock(b)
	}
	return Stamp(fromMs) + " – " + Dated(b, "1/2 15:04", "Jan 2, 3:04 PM")
}
