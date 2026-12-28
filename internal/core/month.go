package core

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"

	"dixi/internal/chat"
	"dixi/internal/tone"
)

// months 是算過的月份回顧、範圍選單與帶範圍的年度回顧。紀錄或條件一變就整個丟掉。
type months struct {
	sync.Mutex
	gen     int
	key     string
	scopes  []tone.ScopeOption
	byScope map[string]*scopeCache
}

type scopeCache struct {
	ymsReady, yearsReady bool
	yms, mCounts         []int
	years, yCounts       []int
	gotMonths            map[int]*tone.MonthReview
	gotYears             map[int]*tone.Year
}

func (c *Core) skipOf(s *State, hide map[string]bool) (map[string]bool, string) {
	now := *s
	c.Carry(&now)
	skip := maps.Clone(now.SkipPeople)
	if skip == nil {
		skip = map[string]bool{}
	}
	maps.Copy(skip, hide)
	return skip, fmt.Sprint(skip)
}

func (k *months) resetIfNeeded(gen int, key string) {
	if k.byScope == nil || k.gen != gen || k.key != key {
		k.gen, k.key = gen, key
		k.scopes = nil
		k.byScope = map[string]*scopeCache{}
	}
}

func (k *months) scope(scope tone.ReviewScope) *scopeCache {
	sk := scope.Key()
	sc := k.byScope[sk]
	if sc == nil {
		sc = &scopeCache{
			gotMonths: map[int]*tone.MonthReview{},
			gotYears:  map[int]*tone.Year{},
		}
		k.byScope[sk] = sc
	}
	return sc
}

// ReviewScopes 回傳這個資料庫目前所有可選的回顧範圍（平台、一對一、群組、Discord 伺服器與頻道）。
func (c *Core) ReviewScopes(ctx context.Context, s *State, hide map[string]bool) ([]tone.ScopeOption, error) {
	skip, key := c.skipOf(s, hide)
	k := &c.months
	k.Lock()
	defer k.Unlock()
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		c.mu.Lock()
		gen := c.gen
		c.mu.Unlock()
		k.resetIfNeeded(gen, key)
		if k.scopes != nil {
			return k.scopes, nil
		}
		lib, snapGen, err := c.snapshot()
		if err != nil {
			return nil, err
		}
		if snapGen != gen {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		scopes := tone.ReviewScopes(lib, skip)
		c.mu.Lock()
		same := c.gen == snapGen
		c.mu.Unlock()
		if same {
			k.resetIfNeeded(snapGen, key)
			k.scopes = scopes
			return scopes, nil
		}
	}
}

// Month 是指定年月與範圍的月份回顧；ym 是 0 時挑最近一個話夠多的月份。
// yms 是這個範圍裡所有有你說話的月份（YYYYMM，新的在前面）。若指定的 ym 在此範圍沒有資料，回傳 nil, yms, nil。
func (c *Core) Month(ctx context.Context, s *State, hide map[string]bool, ym int, scope tone.ReviewScope) (r *tone.MonthReview, yms []int, err error) {
	skip, key := c.skipOf(s, hide)
	k := &c.months
	k.Lock()
	defer k.Unlock()
	for {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		c.mu.Lock()
		gen := c.gen
		c.mu.Unlock()
		k.resetIfNeeded(gen, key)
		sc := k.scope(scope)
		var lib *chat.Library
		if !sc.ymsReady {
			var snapGen int
			if lib, snapGen, err = c.snapshot(); err != nil {
				return nil, nil, err
			}
			if snapGen != gen {
				continue
			}
			sc.yms, sc.mCounts = tone.MyMonths(lib, skip, scope)
			sc.ymsReady = true
		}
		if len(sc.yms) == 0 {
			return nil, nil, nil
		}
		want := ym
		if want == 0 {
			want = sc.yms[0]
			for i, n := range sc.mCounts {
				if n >= tone.MinMonthEnough {
					want = sc.yms[i]
					break
				}
			}
		} else if !slices.Contains(sc.yms, want) {
			return nil, sc.yms, nil
		}
		if r := sc.gotMonths[want]; r != nil {
			return r, sc.yms, nil
		}
		if lib == nil {
			var snapGen int
			if lib, snapGen, err = c.snapshot(); err != nil {
				return nil, nil, err
			}
			if snapGen != k.gen {
				continue
			}
		}
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		y, mo := tone.SplitYM(want)
		r := tone.ReviewMonth(lib, y, mo, skip, scope)
		c.mu.Lock()
		same := c.gen == k.gen
		c.mu.Unlock()
		if same {
			sc.gotMonths[want] = r
			return r, sc.yms, nil
		}
	}
}

// YearScoped 是指定範圍某一年的回顧；scope 為空時沿用原本 c.Year 的快取。
func (c *Core) YearScoped(ctx context.Context, s *State, hide map[string]bool, y int, scope tone.ReviewScope) (r *tone.Year, list []int, err error) {
	if scope.Empty() {
		return c.Year(ctx, s, hide, y)
	}
	skip, key := c.skipOf(s, hide)
	k := &c.months
	k.Lock()
	defer k.Unlock()
	for {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		c.mu.Lock()
		gen := c.gen
		c.mu.Unlock()
		k.resetIfNeeded(gen, key)
		sc := k.scope(scope)
		var lib *chat.Library
		if !sc.yearsReady {
			var snapGen int
			if lib, snapGen, err = c.snapshot(); err != nil {
				return nil, nil, err
			}
			if snapGen != gen {
				continue
			}
			sc.years, sc.yCounts = tone.MyYearsScoped(lib, skip, scope)
			sc.yearsReady = true
		}
		if len(sc.years) == 0 {
			return nil, nil, nil
		}
		want := y
		if want == 0 {
			want = sc.years[0]
			for i, n := range sc.yCounts {
				if n >= tone.Enough {
					want = sc.years[i]
					break
				}
			}
		} else if !slices.Contains(sc.years, want) {
			return nil, sc.years, nil
		}
		if r := sc.gotYears[want]; r != nil {
			return r, sc.years, nil
		}
		if lib == nil {
			var snapGen int
			if lib, snapGen, err = c.snapshot(); err != nil {
				return nil, nil, err
			}
			if snapGen != k.gen {
				continue
			}
		}
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		r := tone.ReviewScoped(lib, want, skip, scope)
		c.mu.Lock()
		same := c.gen == k.gen
		c.mu.Unlock()
		if same {
			sc.gotYears[want] = r
			return r, sc.years, nil
		}
	}
}
