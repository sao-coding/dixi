package tone

import (
	"cmp"
	"math"
	"slices"

	"dixi/internal/chat"
)

// VoiceCard 是「你的語氣」分享長圖需要的整體暢聊統計（不含任何對象名字）。
type VoiceCard struct {
	Spree *Spree
}

// VoiceCardOf 找出分析期間內一對一雙向對話裡最長的一次暢聊。
// 只看有採用的對話並略過 SkipPeople，回傳值不含任何對象名字。
func VoiceCardOf(lib *chat.Library, since int64, skip map[string]bool) VoiceCard {
	var out VoiceCard
	run, order := map[string][]saidAt{}, []string{}
	for _, c := range usable(lib, Options{SkipPeople: skip}) {
		if c.Room() || c.OnlyMe {
			continue
		}
		a, b := withinRange(c, since, math.MaxInt64)
		for i := a; i < b; i++ {
			if m := &c.Msgs[i]; chatted(m) {
				if _, ok := run[c.Person]; !ok {
					order = append(order, c.Person)
				}
				run[c.Person] = append(run[c.Person], saidAt{m.T, m.Me})
			}
		}
	}
	for _, id := range order {
		ms := run[id]
		slices.SortStableFunc(ms, func(a, b saidAt) int { return cmp.Compare(a.t, b.t) })
		if p := longestSpree(ms); p != nil && (out.Spree == nil || cmp.Or(cmp.Compare(p.To-p.From, out.Spree.To-out.Spree.From), cmp.Compare(p.N, out.Spree.N)) > 0) {
			out.Spree = p
		}
	}
	return out
}
