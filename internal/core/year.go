package core

import (
	"context"
	"fmt"
	"maps"
	"sync"

	"dixi/internal/chat"
	"dixi/internal/tone"
)

// years 是算過的年度回顧。紀錄或條件一變就整個丟掉。
type years struct {
	sync.Mutex // 一次只算一年。只有它要等 data，拿著 data 的人不會來拿它
	gen        int
	key        string
	list, n    []int
	got        map[int]*tone.Year
}

// Year 是自己某一年的回顧，y 是 0 就挑最近一年話夠多的。list 是有哪幾年可以看，新的在前面。
// 不想用的對象在 s.SkipPeople，hide 是剛標成私密、還沒存好的。算過的會記著；ctx 取消後，還沒開始算的就不算了。
func (c *Core) Year(ctx context.Context, s *State, hide map[string]bool, y int) (r *tone.Year, list []int, err error) {
	now := *s
	c.Carry(&now)
	skip := maps.Clone(now.SkipPeople)
	if skip == nil {
		skip = map[string]bool{}
	}
	maps.Copy(skip, hide)
	key := fmt.Sprint(skip)

	k := &c.years
	k.Lock()
	defer k.Unlock()
	for {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		c.mu.Lock()
		gen := c.gen
		c.mu.Unlock()
		var lib *chat.Library
		if k.got == nil || k.gen != gen || k.key != key {
			if lib, gen, err = c.snapshot(); err != nil {
				return nil, nil, err
			}
			k.gen, k.key, k.got = gen, key, map[int]*tone.Year{}
			k.list, k.n = tone.MyYears(lib, skip)
		}
		if len(k.list) == 0 {
			return nil, nil, nil
		}
		want := y
		if want == 0 {
			want = k.list[0]
			for i, n := range k.n { // 一月剛開始，或只有零星幾則的，先看前一年
				if n >= tone.Enough {
					want = k.list[i]
					break
				}
			}
		}
		if r := k.got[want]; r != nil {
			return r, k.list, nil
		}
		if lib == nil {
			if lib, gen, err = c.snapshot(); err != nil {
				return nil, nil, err
			}
			if gen != k.gen {
				continue
			}
		}
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		r := tone.Review(lib, want, skip)
		c.mu.Lock()
		same := c.gen == gen
		c.mu.Unlock()
		if same {
			k.got[want] = r
			return r, k.list, nil
		}
	}
}
