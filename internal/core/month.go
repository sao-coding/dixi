package core

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"dixi/internal/chat"
	"dixi/internal/tone"
)

func (c *Core) skipOf(s *State, hide map[string]bool) (map[string]bool, string) {
	now := *s
	c.Carry(&now)
	skip := maps.Clone(now.SkipPeople)
	if skip == nil {
		skip = map[string]bool{}
	}
	maps.Copy(skip, hide)
	return skip, fmt.Sprint(skip) // map 印出來會照鍵排序
}

// spans 是有哪幾年或哪幾個月可以看，新的在前面，N 是各說了幾則。
type spans struct{ At, N []int }

// best 是最近一個話夠多的。剛開始的那一段只有零星幾則，先看前一段。
func (x spans) best(enough int) int {
	for i, n := range x.N {
		if n >= enough {
			return x.At[i]
		}
	}
	return x.At[0]
}

// ReviewScopes 回傳這個資料庫目前所有可選的回顧範圍（平台、一對一、群組、Discord 伺服器與頻道）。
func (c *Core) ReviewScopes(ctx context.Context, s *State, hide map[string]bool) ([]tone.ScopeOption, error) {
	skip, key := c.skipOf(s, hide)
	c.review.Lock()
	defer c.review.Unlock()
	out, _, err := made(ctx, c, "", "scopes|"+key, func(lib *chat.Library) []tone.ScopeOption { return tone.ReviewScopes(lib, skip) })
	return out, err
}

// Month 是指定年月與範圍的月份回顧；ym 是 0 時挑最近一個話夠多的月份。
// yms 是這個範圍裡所有有你說話的月份（YYYYMM，新的在前面）。若指定的 ym 在此範圍沒有資料，回傳 nil, yms, nil。
func (c *Core) Month(ctx context.Context, s *State, hide map[string]bool, ym int, scope tone.ReviewScope) (r *tone.MonthReview, yms []int, err error) {
	skip, key := c.skipOf(s, hide)
	key = scope.Key() + "|" + key
	return look(ctx, c, "month", key, ym, tone.MinMonthEnough,
		func(lib *chat.Library) (a, n []int) { return tone.MyMonths(lib, skip, scope) },
		func(lib *chat.Library, ym int) *tone.MonthReview {
			y, mo := tone.SplitYM(ym)
			return tone.ReviewMonth(lib, y, mo, skip, scope)
		})
}

// look 挑出要看哪一段，再拿那一段的回顧。want 是 0 就自己挑。
func look[T any](ctx context.Context, c *Core, kind, key string, want, enough int, list func(*chat.Library) (at, n []int), review func(*chat.Library, int) *T) (r *T, at []int, err error) {
	c.review.Lock()
	defer c.review.Unlock()
	for {
		all, gen, err := made(ctx, c, "", kind+"s|"+key, func(lib *chat.Library) spans {
			a, n := list(lib)
			return spans{a, n}
		})
		if err != nil || len(all.At) == 0 {
			return nil, nil, err
		}
		it := want
		if it == 0 {
			it = all.best(enough)
		} else if !slices.Contains(all.At, it) {
			return nil, all.At, nil
		}
		r, now, err := made(ctx, c, "", fmt.Sprint(kind, it, "|", key), func(lib *chat.Library) *T { return review(lib, it) })
		if err != nil {
			return nil, nil, err
		}
		if now == gen { // 不然清單和回顧會是不同時候的
			return r, all.At, nil
		}
	}
}
