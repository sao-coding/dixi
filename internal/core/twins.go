package core

import (
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"

	"dixi/internal/chat"
	"dixi/internal/store"
	"dixi/internal/tone"
)

// Twin 是可能是同一個人的兩個帳號。A 的名字比較像本名，或比較常聊。
type Twin struct {
	A, B store.Person
	Why  []string
}

// Glance 是認人用的：最近一次聊天，和對方最近說的一兩句。
type Glance struct {
	Last int64
	Says []string // 私密的人是空的
}

type Twins struct {
	Pairs  []Twin
	Glance map[string]Glance // 用人物編號查
}

// Twins 猜哪些帳號是同一個人，有把握的在前面。只是猜，不會動到資料。
func (c *Core) Twins() (*Twins, error) {
	c.work.Lock()
	defer c.work.Unlock()
	defer thrifty()()
	lib, _, err := c.snapshot() // 讀好之後不會再改，後面不用鎖著
	if errors.Is(err, chat.ErrNoChats) {
		return &Twins{}, nil
	}
	if err != nil {
		return nil, err
	}
	ps, err := c.People() // 讀紀錄時可能自動合併了，要在後面
	if err != nil {
		return nil, err
	}
	no := c.Settings().Apart
	at := map[string]store.Person{}
	for _, p := range ps {
		at[p.ID] = p
	}
	out := &Twins{Glance: glances(lib)}
	for _, t := range tone.Twins(lib, func(a, b string) bool { return apart(no, ids(at[a]), ids(at[b])) }) {
		a, b := at[t.A], at[t.B]
		if a.ID == "" || b.ID == "" {
			continue
		}
		if Better(b, a) {
			a, b = b, a
		}
		out.Pairs = append(out.Pairs, Twin{a, b, t.Why})
	}
	for _, t := range c.asked(lib, at, no) {
		out.Pairs = slices.DeleteFunc(out.Pairs, func(p Twin) bool { return p.A.ID == t.A.ID && p.B.ID == t.B.ID || p.A.ID == t.B.ID && p.B.ID == t.A.ID })
		out.Pairs = append(out.Pairs, t)
	}
	// 加密前後都有這個名字，但有一邊不只一個，要使用者自己認
	alone, rooms := bothSides(lib)
	for _, m := range []map[string]*twinned{alone, rooms} {
		for _, n := range slices.Sorted(maps.Keys(m)) {
			t := m[n]
			if t.only() {
				continue
			}
			for _, x := range t.plain {
				for _, y := range t.sealed {
					a, b := at[x], at[y]
					if slices.Contains(t.sealed, x) || slices.Contains(t.plain, y) || a.ID == "" || b.ID == "" || apart(no, ids(a), ids(b)) ||
						slices.ContainsFunc(out.Pairs, func(p Twin) bool { return p.A.ID == x && p.B.ID == y || p.A.ID == y && p.B.ID == x }) {
						continue
					}
					if Better(b, a) {
						a, b = b, a
					}
					out.Pairs = append(out.Pairs, Twin{a, b, []string{t.why()}})
				}
			}
		}
	}
	return out, nil
}

// ids 是一個人合併前的所有編號。
func ids(p store.Person) []string {
	out := []string{p.ID}
	for _, a := range p.Accounts {
		if id := (&chat.Conv{ID: a.Conv}).ID0(); !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// apart 是使用者說過這兩個不是同一個人，之後各自又跟別的帳號合併也算。a、b 是合併前的所有編號。
func apart(no, a, b []string) bool {
	if len(no) == 0 {
		return false
	}
	for _, x := range a {
		for _, y := range b {
			if slices.Contains(no, x+"|"+y) || slices.Contains(no, y+"|"+x) {
				return true
			}
		}
	}
	return false
}

func glances(lib *chat.Library) map[string]Glance {
	type line struct {
		t int64
		s string
	}
	last, says := map[string]int64{}, map[string][]line{}
	for _, c := range lib.Convs {
		if c.Server() || len(c.Msgs) == 0 {
			continue
		}
		last[c.Person] = max(last[c.Person], c.Msgs[len(c.Msgs)-1].T)
		if c.Relation == chat.Private {
			continue
		}
		var long, short []line // 「好」「嗯」認不出是誰，先找長一點的
		for i := len(c.Msgs) - 1; i >= max(0, len(c.Msgs)-400) && len(long) < 2; i-- {
			m := c.Msgs[i]
			if m.Me || m.Kind != chat.Text {
				continue
			}
			l := line{m.T, strings.Join(strings.Fields(m.Text), " ")}
			if len([]rune(l.s)) >= 5 {
				long = append(long, l)
			} else {
				short = append(short, l)
			}
		}
		says[c.Person] = append(says[c.Person], append(long, short[:min(len(short), 2-len(long))]...)...)
	}
	out := map[string]Glance{}
	for id, t := range last {
		ls := says[id]
		slices.SortStableFunc(ls, func(a, b line) int { return int(min(max(b.t-a.t, -1), 1)) })
		g := Glance{Last: t}
		for _, l := range ls[:min(len(ls), 2)] {
			g.Says = append([]string{l.s}, g.Says...) // 舊的在上面
		}
		out[id] = g
	}
	return out
}

var (
	hanName  = regexp.MustCompile(`^\p{Han}{3,4}$`)
	fullName = regexp.MustCompile(`^\p{Lu}[\p{L}'’-]+( \p{Lu}[\p{L}'’.-]*)+$`)
)

// realName 是名字有多像本名：中文全名最像，再來是有名有姓的英文名，刪掉的帳號最不像。
func realName(n string) int {
	switch n = strings.TrimSpace(n); {
	case tone.Nameless(n) || n == "":
		return 0
	case hanName.MatchString(n):
		return 3
	case fullName.MatchString(n):
		return 2
	}
	return 1
}

// Better 是合併後比較適合用 a 的名字：先看誰像本名，一樣像就看誰比較常聊。
func Better(a, b store.Person) bool {
	if x, y := realName(a.Name), realName(b.Name); x != y {
		return x > y
	}
	return a.Msgs > b.Msgs
}

// Merge 把 from 併進 into，名字用 into 的。undo 可以還原。
func (c *Core) Merge(into, from string) (undo func() error, err error) {
	var j store.Joined
	err = c.change(func(db *store.DB) error {
		if j, err = db.Merge(into, from); err != nil {
			return err
		}
		if err = c.rehome(db); err != nil {
			return errors.Join(err, db.Undo(j))
		}
		return nil
	})
	return func() error {
		return c.change(func(db *store.DB) error { return errors.Join(db.Undo(j), c.rehome(db)) })
	}, err
}

// Split 拆開合併過的人。會拆就是合錯了，之後不要再猜他們是同一個人。
func (c *Core) Split(person string) error {
	ps, err := c.People()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(ps, func(p store.Person) bool { return p.ID == person })
	if i < 0 {
		return errors.New("找不到這個人")
	}
	all := ids(ps[i])
	// 先記住再拆，自動合併才不會又合回去
	if err := c.SetSettings(func(s *Settings) {
		s.Apart = slices.Clone(s.Apart)
		for k, a := range all {
			for _, b := range all[k+1:] {
				s.Apart = append(s.Apart, a+"|"+b)
			}
		}
		s.Auto = slices.DeleteFunc(slices.Clone(s.Auto), func(x string) bool {
			a, _, _ := strings.Cut(x, "|")
			return slices.Contains(all, a)
		})
	}); err != nil {
		return err
	}
	return c.change(func(db *store.DB) error { return errors.Join(db.Split(person), c.rehome(db)) })
}

// NotSame 記住這兩個不是同一個人，之後不再問。
func (c *Core) NotSame(a, b string) error {
	return c.SetSettings(func(s *Settings) { s.Apart = append(slices.Clone(s.Apart), a+"|"+b) })
}

// Unsure 收回「不是」。
func (c *Core) Unsure(a, b string) error {
	return c.SetSettings(func(s *Settings) {
		s.Apart = slices.DeleteFunc(slices.Clone(s.Apart), func(x string) bool { return x == a+"|"+b || x == b+"|"+a })
	})
}
