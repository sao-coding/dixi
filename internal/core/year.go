package core

import (
	"context"

	"dixi/internal/chat"
	"dixi/internal/tone"
)

// Year 是自己某一年的回顧，y 是 0 就挑最近一年話夠多的。list 是有哪幾年可以看，新的在前面。
// 不想用的對象在 s.SkipPeople，hide 是剛標成私密、還沒存好的。算過的會存起來；ctx 取消後，還沒開始算的就不算了。
func (c *Core) Year(ctx context.Context, s *State, hide map[string]bool, y int) (r *tone.Year, list []int, err error) {
	return c.YearScoped(ctx, s, hide, y, tone.ReviewScope{})
}

// YearScoped 是指定範圍某一年的回顧。那一年沒有說過話就是 nil。
func (c *Core) YearScoped(ctx context.Context, s *State, hide map[string]bool, y int, scope tone.ReviewScope) (r *tone.Year, list []int, err error) {
	skip, key := c.skipOf(s, hide)
	return look(ctx, c, "year", scope.Key()+"|"+key, y, tone.Enough,
		func(lib *chat.Library) (a, n []int) { return tone.MyYearsScoped(lib, skip, scope) },
		func(lib *chat.Library, y int) *tone.Year { return tone.ReviewScoped(lib, y, skip, scope) })
}
