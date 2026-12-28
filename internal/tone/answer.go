package tone

import (
	"cmp"
	"slices"
	"sort"

	"dixi/internal/chat"
)

// 平台寫明回覆哪一則的（Discord 按「回覆」），一律照它算；沒有的才看前一個開口的是誰。

// repliedTo 是 m 按了回覆的那一則在 c.Msgs 的第幾個。沒按是 none；按了但那一則不在這裡是 lost，這時候不可以又用猜的。
func repliedTo(c *chat.Conv, m *chat.Msg) int {
	if m.To == nil {
		return none
	}
	if m.To.T == 0 {
		return lost
	}
	i, _ := slices.BinarySearchFunc(c.Msgs, m.To.T, func(x chat.Msg, t int64) int { return cmp.Compare(x.T, t) })
	for ; i < len(c.Msgs) && c.Msgs[i].T == m.To.T; i++ {
		if c.Msgs[i].Who == m.To.Who && &c.Msgs[i] != m {
			return i
		}
	}
	return lost
}

const (
	none = -1
	lost = -2
)

// answering 是第 i 輪在回第幾輪。說明了回誰就照它；沒說的回前一輪。
// 一輪裡回了不同的人、回自己，或那一則不在同一段對話裡，都看不出是哪一組，回傳 lost。
func answering(c *chat.Conv, ts []turn, i int) int {
	at := none
	for k := ts[i].from; k <= ts[i].to; k++ {
		m := &c.Msgs[k]
		if m.Kind == chat.System {
			continue
		}
		to := i - 1
		switch j := repliedTo(c, m); {
		case j == lost:
			return lost
		case j != none:
			to = sort.Search(i, func(k int) bool { return ts[k].to >= j })
			if to == i || ts[to].from > j || ts[to].who == ts[i].who || ts[to].session != ts[i].session {
				return lost
			}
		case at != none: // 按了回覆之後接著說的，還是同一件事
			continue
		}
		if at != none && at != to {
			return lost
		}
		at = to
	}
	return at
}
