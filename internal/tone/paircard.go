package tone

import (
	"strings"
	"time"

	"dixi/internal/chat"
)

// PairCard 是一對一分享長圖需要的額外時間統計（各時段話量、跨年時段變化與最熱鬧的一天）。
type PairCard struct {
	MineHours  [24]int
	TheirHours [24]int
	MineWeek   [7]int
	YearHours  []YearHours
	BestDay    int64 // 沒有暢聊時當作備案：訊息最多的一天（當地 0 點）
	BestDayN   int
	BestDayMe  int
}

// MineSummary 回傳你在這段關係裡跨所有年份合計的 24 小時與星期幾分布。
func (p PairCard) MineSummary() YearHours {
	out := YearHours{Hours: p.MineHours, Week: p.MineWeek}
	for _, n := range p.MineHours {
		out.N += n
	}
	return out
}

// TheirSummary 回傳對方在所有年份合計的 24 小時分布。
func (p PairCard) TheirSummary() YearHours {
	out := YearHours{Hours: p.TheirHours}
	for _, n := range p.TheirHours {
		out.N += n
	}
	return out
}

// PairCardOf 算出你和一個人的 24 小時訊息分佈、跨年時段變化與訊息最多的一天。只看一對一雙向對話。
func PairCardOf(lib *chat.Library, person string) PairCard {
	var out PairCard
	type dayCount struct{ n, me int }
	days := map[int64]*dayCount{}
	yt := hourTally{}
	for _, c := range lib.Convs {
		if c.Person != person || c.Room() || c.Aside || c.OnlyMe {
			continue
		}
		for i := range c.Msgs {
			m := &c.Msgs[i]
			if !chatted(m) {
				continue
			}
			t := time.UnixMilli(m.T)
			yt.add(t)
			h := t.Hour()
			if m.Me {
				out.MineHours[h]++
				out.MineWeek[t.Weekday()]++
			} else {
				out.TheirHours[h]++
			}
			d := dayOf(m.T).UnixMilli()
			dc := days[d]
			if dc == nil {
				dc = &dayCount{}
				days[d] = dc
			}
			dc.n++
			if m.Me {
				dc.me++
			}
		}
	}
	out.YearHours = yt.sorted()
	for d, dc := range days {
		if dc.n > out.BestDayN || dc.n == out.BestDayN && (out.BestDay == 0 || d < out.BestDay) {
			out.BestDay, out.BestDayN, out.BestDayMe = d, dc.n, dc.me
		}
	}
	return out
}

// IsSensitive 回報這段字是否碰到敏感話題詞規則。
func IsSensitive(s string) bool {
	return strings.ContainsAny(s, chat.SensitiveFirst) && chat.SensitiveRE.MatchString(s)
}
