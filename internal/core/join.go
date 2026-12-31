package core

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"dixi/internal/chat"
	"dixi/internal/store"
	"dixi/internal/tone"

	"golang.org/x/text/unicode/norm"
)

// ---------- 帳號合併之後，做過的「像某人的 AI」跟著走 ----------

// ErrMoved 是手上這份進度的帳號剛剛合併或拆開了，要重新讀一次才能存。
var ErrMoved = errors.New("這個人的帳號剛剛合併或拆開了，請再試一次。")

// Stale 是檔案已經因為合併或拆開換過，手上這份是舊的。
func (c *Core) Stale(s *State) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return s.epoch != c.epoch[s.Target]
}

// carry 讓「不給 AI 看」跟著合併走：帳號併給誰，誰就不給看。呼叫的人要先拿著 mu。
func (c *Core) carry(s *State) {
	for id, on := range s.SkipPeople {
		if to := c.into[id]; on && to != "" && !s.SkipPeople[to] {
			s.SkipPeople = maps.Clone(s.SkipPeople)
			s.SkipPeople[to] = true
		}
	}
}

// Carry 把合併之後的「不給 AI 看」補進進度裡。
func (c *Core) Carry(s *State) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.carry(s)
}

// last 是最後做出成品的時間，比哪一份比較新用的。
func (s *State) last() int64 {
	switch {
	case s.Skill != "":
		return max(s.Now, 1)
	case s.Result != nil:
		return 0
	}
	return -1
}

// use 換成某一版的內容。
func (s *State) use(v Version) {
	s.Skill, s.Answers, s.Guesses, s.FriendGuesses, s.Now = v.Skill, v.Answers, v.Guesses, v.FriendGuesses, v.T
}

// parts 把合在一起的進度拆回原本的一份一份，合併之後改過的內容也帶回去。
func (s State) parts() []State {
	s.first()
	s.sync()
	mine := s
	mine.Target, mine.Home, mine.Joined, mine.Versions = or(s.Home, s.Target), "", nil, nil
	type key struct {
		home string
		t    int64
	}
	moved := map[key]Version{}
	for _, v := range s.Versions {
		if v.Of == "" {
			mine.Versions = append(mine.Versions, v)
		} else {
			moved[key{v.Of, v.T}] = v
		}
	}
	if !slices.ContainsFunc(mine.Versions, func(v Version) bool { return v.T == s.Now }) { // 正在用另一份帶來的
		mine.use(Version{})
		if n := len(mine.Versions); n > 0 {
			mine.use(mine.Versions[n-1])
		}
	}
	out := []State{mine}
	for _, j := range s.Joined {
		j.Versions = slices.Clone(j.Versions)
		for i, was := range j.Versions {
			if v, ok := moved[key{j.Target, was.T}]; ok {
				v.Of = ""
				if j.Versions[i] = v; v.T == s.Now {
					j.Now = v.T
				}
			}
			if v := j.Versions[i]; v.T == j.Now {
				j.use(v)
			}
		}
		out = append(out, j)
	}
	return out
}

// combine 把同一個人的幾份進度合成一份。用最後做的那一份，其他的成品都放進版本紀錄，隨時可以換回來。
func combine(to, name string, ps []State) State {
	slices.SortStableFunc(ps, func(a, b State) int {
		return cmp.Or(cmp.Compare(b.last(), a.last()), cmp.Compare(len(b.Versions), len(a.Versions)), strings.Compare(a.Target, b.Target))
	})
	s := ps[0]
	if s.Target != to {
		s.Home = s.Target
	}
	if s.Target = to; name != "" {
		s.Name = name
	}
	s.first()
	s.Versions = slices.Clone(s.Versions)
	used, homes := map[int64]bool{}, map[string]bool{ps[0].Target: true}
	for _, v := range s.Versions {
		used[v.T] = true
	}
	for _, j := range ps[1:] {
		if homes[j.Target] { // 搬到一半斷電，同一份留了兩個檔案
			continue
		}
		homes[j.Target] = true
		j.first()
		j.Versions = slices.Clone(j.Versions)
		for i := range j.Versions {
			v := &j.Versions[i]
			was := v.T
			for used[v.T] {
				v.T++
			}
			if used[v.T] = true; j.Now == was {
				j.Now = v.T
			}
			x := *v
			x.Of = j.Target
			s.Versions = append(s.Versions, x)
		}
		// 不想給 AI 看的，合併後一樣不給
		s.SkipPairs, s.SkipPeople, s.SkipWords = union(s.SkipPairs, j.SkipPairs), union(s.SkipPeople, j.SkipPeople), union(s.SkipWords, j.SkipWords)
		s.Masks = slices.Clone(s.Masks)
		for _, m := range j.Masks {
			if !slices.ContainsFunc(s.Masks, func(x chat.Mask) bool { return x.Word == m.Word }) {
				s.Masks = append(s.Masks, m)
			}
		}
		s.Pins = slices.Clone(s.Pins)
		for _, p := range j.Pins {
			if !slices.Contains(s.Pins, p) {
				s.Pins = append(s.Pins, p)
			}
		}
		s.ask(j.asked()) // 另一個帳號出過的題目，也不再出、不當範例
		s.Joined = append(slices.Clone(s.Joined), j)
	}
	slices.SortStableFunc(s.Versions, func(a, b Version) int { return cmp.Compare(a.T, b.T) })
	return s
}

func union(a, b map[string]bool) map[string]bool {
	if len(b) == 0 {
		return a
	}
	out := maps.Clone(b)
	maps.Copy(out, a)
	return out
}

// rehome 照帳號現在算在誰身上，把每一份進度放到對的人那裡。合併、復原、拆開之後都用這個。
// 呼叫的人要先拿著 data。
func (c *Core) rehome(db *store.DB) error {
	own, err := db.Owners()
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.into = map[string]string{}
	for id, w := range own {
		if id != w.Person {
			c.into[id] = w.Person
		}
	}
	whose := func(id string) string { return or(c.into[id], id) }
	have, move := map[string]State{}, map[string]bool{}
	fs, _ := filepath.Glob(filepath.Join(c.Dir, "state-*.json"))
	for _, f := range fs {
		var s State
		if readJSON(f, &s) != nil || s.Target == "" || f != c.file("state", s.Target) {
			continue
		}
		have[s.Target] = s
		for _, p := range append([]State{{Target: or(s.Home, s.Target)}}, s.Joined...) {
			if to := whose(p.Target); to != s.Target {
				move[s.Target], move[to] = true, true
			}
		}
	}
	at, cur := map[string][]State{}, c.set.Current
	for t := range move {
		if s, ok := have[t]; ok {
			for i, p := range s.parts() {
				to := whose(p.Target)
				at[to] = append(at[to], p)
				if i == 0 && t == c.set.Current {
					cur = to
				}
			}
		}
	}
	// 先寫好新的再刪舊的，中途斷電也不會少一份
	for to, ps := range at {
		if err := writeJSON(c.file("state", to), combine(to, own[to].Name, ps)); err != nil {
			return err
		}
	}
	var bad []error
	if cur != c.set.Current {
		c.set.Current = cur
		bad = append(bad, c.keep())
	}
	for t := range move {
		c.epoch[t]++
		bad = append(bad, gone(c.file("dots", t))) // 對話變了，打開時重算
		if at[t] == nil {
			bad = append(bad, gone(c.file("state", t)))
		}
	}
	return errors.Join(bad...)
}

// ---------- 加密前後同名，自動合併 ----------

func sameName(s string) string { return strings.Join(strings.Fields(norm.NFC.String(s)), " ") }

// twinned 是 Messenger 加密前後的同一個名字，各有哪些人。
type twinned struct{ plain, sealed []string }

func (t twinned) only() bool { return len(t.plain) == 1 && len(t.sealed) == 1 }

// bothSides 找出加密前後都有的名字。群組和一對一分開看，已經是同一個人的只算一次。
func bothSides(lib *chat.Library) (alone, rooms map[string]*twinned) {
	alone, rooms = map[string]*twinned{}, map[string]*twinned{}
	for _, c := range lib.Convs {
		n := sameName(c.Title)
		if chat.InfoOf(c.Source).App != "messenger" || n == "" || tone.Nameless(n) {
			continue
		}
		at := alone
		if c.Group {
			at = rooms
		}
		if at[n] == nil {
			at[n] = &twinned{}
		}
		side := &at[n].plain
		if c.Source == chat.SealedSource {
			side = &at[n].sealed
		}
		if !slices.Contains(*side, c.Person) {
			*side = append(*side, c.Person)
		}
	}
	for _, m := range []map[string]*twinned{alone, rooms} {
		maps.DeleteFunc(m, func(_ string, t *twinned) bool {
			return len(t.plain) == 0 || len(t.sealed) == 0 || t.only() && t.plain[0] == t.sealed[0]
		})
	}
	return alone, rooms
}

// pair 把加密前後各只有一個的同名對象合起來，回傳合了幾組。使用者說過不是的不合。呼叫的人要先拿著 data。
func (c *Core) pair(db *store.DB, lib *chat.Library, set Settings) (int, error) {
	type who struct {
		ids     []string // 合併前的所有編號
		members map[string]bool
	}
	at := map[string]*who{}
	for _, x := range lib.Convs {
		w := at[x.Person]
		if w == nil {
			w = &who{members: map[string]bool{}}
			at[x.Person] = w
		}
		if id := x.ID0(); !slices.Contains(w.ids, id) {
			w.ids = append(w.ids, id)
		}
		for _, p := range x.People {
			if n := sameName(p); p != lib.Me[x.Source] && n != "" && !tone.Nameless(n) {
				w.members[n] = true
			}
		}
	}
	var ps [][2]string
	var marks []string
	busy := map[string]bool{}
	alone, rooms := bothSides(lib)
	for i, m := range []map[string]*twinned{alone, rooms} {
		for _, n := range slices.Sorted(maps.Keys(m)) {
			t := m[n]
			if !t.only() {
				continue
			}
			a, b := t.plain[0], t.sealed[0]
			x, y := at[a], at[b]
			if busy[a] || busy[b] || apart(set.Apart, x.ids, y.ids) || i == 1 && !overlap(x.members, y.members) {
				continue
			}
			if len(y.ids) > len(x.ids) { // 另一邊已經合過別的帳號，名字是使用者選的
				a, b = b, a
			}
			busy[a], busy[b] = true, true
			ps = append(ps, [2]string{a, b})
			marks = append(marks, t.plain[0]+"|"+t.sealed[0])
		}
	}
	if len(ps) > 0 {
		if err := db.MergeAll(ps); err != nil {
			return 0, err
		}
		if err := c.SetSettings(func(s *Settings) { s.Auto = append(slices.Clone(s.Auto), marks...) }); err != nil {
			return len(ps), err
		}
	}
	return len(ps), c.rehome(db) // 沒有合也要看：以前手動合併的，進度還留在舊編號
}

func overlap(a, b map[string]bool) bool {
	for k := range a {
		if b[k] {
			return true
		}
	}
	return false
}

// IsAuto 是這個人有沒有「加密前後同名」自動合併的帳號。
func (s Settings) IsAuto(p store.Person) bool {
	if len(p.Accounts) < 2 || len(s.Auto) == 0 {
		return false
	}
	all := ids(p)
	return slices.ContainsFunc(s.Auto, func(x string) bool {
		a, b, _ := strings.Cut(x, "|")
		return slices.Contains(all, a) && slices.Contains(all, b)
	})
}

// why 說明為什麼要使用者自己認。
func (t twinned) why() string {
	switch {
	case len(t.plain) < 2:
		return fmt.Sprintf("名字一樣，但加密後有 %d 個", len(t.sealed))
	case len(t.sealed) < 2:
		return fmt.Sprintf("名字一樣，但加密前有 %d 個", len(t.plain))
	}
	return fmt.Sprintf("名字一樣，但加密前有 %d 個、加密後有 %d 個", len(t.plain), len(t.sealed))
}
