package tone

import (
	"cmp"
	"slices"
	"time"
)

// MinYearHourMsgs 是一年至少要這麼多則訊息，才拿來做跨年時段比較，免得只有幾則的年份把比例拉歪。
const MinYearHourMsgs = 30

// YearHours 是某一年你在一天 24 小時與星期幾各傳了幾則訊息（以訊息本身的時間、當地時區為準）。
type YearHours struct {
	Year  int     `json:"year"`
	N     int     `json:"n"`     // 那年你傳的訊息總數（含貼圖、照片，不含通話與系統通知）
	Hours [24]int `json:"hours"` // 0–23 時各幾則
	Week  [7]int  `json:"week"`  // 星期日(0)–星期六(6)各幾則
}

// HourPct 是該小時占那年訊息的百分比（0 到 100）。
func (y YearHours) HourPct(h int) float64 {
	if y.N <= 0 || h < 0 || h >= 24 {
		return 0
	}
	return float64(y.Hours[h]) / float64(y.N) * 100
}

// WeekPct 是星期幾占那年訊息的百分比（0 到 100）。d 是 time.Weekday（0 為星期日）。
func (y YearHours) WeekPct(d int) float64 {
	if y.N <= 0 || d < 0 || d >= 7 {
		return 0
	}
	return float64(y.Week[d]) / float64(y.N) * 100
}

// PeakHour 回傳那年訊息最多的小時（0–23）與百分比。
func (y YearHours) PeakHour() (hour int, pct float64) {
	for h := 1; h < 24; h++ {
		if y.Hours[h] > y.Hours[hour] {
			hour = h
		}
	}
	return hour, y.HourPct(hour)
}

// PeakWeekday 回傳那年訊息最多的星期幾（0 為星期日）與百分比。
func (y YearHours) PeakWeekday() (day int, pct float64) {
	for d := 1; d < 7; d++ {
		if y.Week[d] > y.Week[day] {
			day = d
		}
	}
	return day, y.WeekPct(day)
}

// NightPct 是深夜（0–5 點前，即 0 到 4 時）訊息的百分比。
func (y YearHours) NightPct() float64 { return y.hourRangePct(0, 5) }

// DayPct 是白天（9–18 點前，即 9 到 17 時）訊息的百分比。
func (y YearHours) DayPct() float64 { return y.hourRangePct(9, 18) }

// EveningPct 是晚上（18–24 點前，即 18 到 23 時）訊息的百分比。
func (y YearHours) EveningPct() float64 { return y.hourRangePct(18, 24) }

func (y YearHours) hourRangePct(from, to int) float64 {
	if y.N <= 0 {
		return 0
	}
	sum := 0
	for h := from; h < to; h++ {
		sum += y.Hours[h]
	}
	return float64(sum) / float64(y.N) * 100
}

// WeekendPct 是週末（週六與週日）訊息的百分比。
func (y YearHours) WeekendPct() float64 {
	if y.N <= 0 {
		return 0
	}
	return float64(y.Week[0]+y.Week[6]) / float64(y.N) * 100
}

type hourTally map[int]*YearHours

func (ht hourTally) add(t time.Time) {
	y := t.Year()
	h := ht[y]
	if h == nil {
		h = &YearHours{Year: y}
		ht[y] = h
	}
	h.N++
	h.Hours[t.Hour()]++
	h.Week[t.Weekday()]++
}

func (ht hourTally) sorted() []YearHours {
	if len(ht) == 0 {
		return nil
	}
	out := make([]YearHours, 0, len(ht))
	for _, v := range ht {
		out = append(out, *v)
	}
	slices.SortFunc(out, func(a, b YearHours) int { return cmp.Compare(a.Year, b.Year) })
	return out
}

// SumYearHours 把多年份的時段與星期幾統計加總成一筆（Year 為 0）。
func SumYearHours(ys []YearHours) YearHours {
	var sum YearHours
	for _, y := range ys {
		sum.N += y.N
		for h := range 24 {
			sum.Hours[h] += y.Hours[h]
		}
		for d := range 7 {
			sum.Week[d] += y.Week[d]
		}
	}
	return sum
}

// ComparableYearHours 過濾出訊息數足夠、照年份由舊到新排好的列表。
func ComparableYearHours(ys []YearHours, minN int) []YearHours {
	if minN <= 0 {
		minN = MinYearHourMsgs
	}
	var out []YearHours
	for _, y := range ys {
		if y.N >= minN {
			out = append(out, y)
		}
	}
	slices.SortFunc(out, func(a, b YearHours) int { return cmp.Compare(a.Year, b.Year) })
	return out
}
