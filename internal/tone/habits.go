package tone

// 只看封閉類別：emoji、顏文字、笑法、句尾語助詞，和已經通過「好幾個人」門檻的口頭禪。
// 一般的詞會抓到人名、地名、課名，不拿來講「你最近怎樣」。

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"dixi/internal/chat"
	"dixi/internal/lang"
)

// Habit 是一個最近才常用、或已經不用的習慣。
type Habit struct {
	Key  string `json:"key"`            // 哪一類和哪一個，取消勾選時記這個
	Show string `json:"show"`           // 畫面和 SKILL.md 上的寫法
	Word string `json:"word,omitempty"` // emoji 或口頭禪本身
}

// Habits 是新舊習慣。
type Habits struct {
	New  []Habit `json:"new,omitempty"`  // 最近越來越常用
	Gone []Habit `json:"gone,omitempty"` // 以前常用，現在幾乎沒有
}

// marks 是一則訊息裡出現的封閉類別習慣。particles 要不要把句尾語助詞也算進來。
func marks(lp *lang.Pack, s string, particles bool) (out []string) {
	lang.Emojis(s, func(e string) {
		if k := "e:" + e; !slices.Contains(out, k) {
			out = append(out, k)
		}
	})
	for _, x := range lp.Closed {
		if strings.ContainsAny(s, x.Need) && x.RE.MatchString(s) {
			out = append(out, "k:"+x.ID)
		}
	}
	if particles {
		if end := lp.Tail(s); end != "" {
			for _, f := range lp.Features {
				if f.End == end {
					out = append(out, "p:"+end)
					break
				}
			}
		}
	}
	return out
}

func habitOf(lp *lang.Pack, key string) Habit {
	kind, w, _ := strings.Cut(key, ":")
	switch kind {
	case "k":
		return Habit{Key: key, Show: lp.MarkName(w)}
	case "p":
		return Habit{Key: key, Show: "句尾的「" + w + "」"}
	case "w":
		return Habit{Key: key, Show: "「" + w + "」", Word: w}
	case "e":
		return Habit{Key: key, Show: w, Word: w}
	}
	return Habit{Key: key, Show: w}
}

// orderKey 是次數一樣時排先後用的：照寫法排，不照代號。
func orderKey(lp *lang.Pack, key string) string {
	if id, ok := strings.CutPrefix(key, "k:"); ok {
		return "k:" + lp.MarkName(id)
	}
	return key
}

const (
	inRecent1 = iota // 最近一年
	inBefore1        // 一年以前
	inRecent2        // 最近兩年
	inBefore2        // 兩年以前
	windows
)

type use struct {
	n     [windows]int
	w     [windows]float64
	where map[string]int // 兩年以前是在哪些平台用的
}

func habitsOfWith(lp *lang.Pack, lib *chat.Library, o Options, now []Phrase, mx *chat.MentionIndex) (h Habits) {
	convs, groups := voiced(lib, o)
	end := until(lib)
	var mine []turn
	for _, ts := range spoke(convs, groups) {
		mine = append(mine, sampled(ts, nil)...)
	}
	per := map[int]int{}
	for _, t := range mine {
		per[yearOf(t.msgs[0].T)]++
	}
	in := func(t int64) (a, b int) {
		a, b = inBefore1, inBefore2
		if t >= end-year {
			a = inRecent1
		}
		if t >= end-2*year {
			b = inRecent2
		}
		return a, b
	}
	uses := map[string]*use{}
	var total [windows]float64
	var count [windows]int
	alive := map[string]bool{} // 最近兩年還有資料的平台
	for _, t := range mine {
		n := per[yearOf(t.msgs[0].T)]
		a, b := in(t.msgs[0].T)
		if b == inRecent2 {
			alive[appOf(t.conv.Source)] = true
		}
		w := min(1, float64(n)/FullYear) / float64(n)
		for idx := range t.msgs {
			m := &t.msgs[idx]
			if m.Kind != chat.Text {
				continue
			}
			keys := marks(lp, m.Text, true)
			clean := mx.Strip(t.conv, m)
			for _, p := range now { // 現在的口頭禪是不是最近才有的
				if strings.Contains(clean, p.Word) {
					keys = append(keys, "w:"+p.Word)
				}
			}
			for _, x := range []int{a, b} {
				total[x] += w
				count[x]++
			}
			for _, k := range keys {
				u := uses[k]
				if u == nil {
					u = &use{where: map[string]int{}}
					uses[k] = u
				}
				for _, x := range []int{a, b} {
					u.w[x] += w
					u.n[x]++
				}
				if b == inBefore2 {
					u.where[appOf(t.conv.Source)]++
				}
			}
		}
	}
	// 以前的口頭禪：只看兩年以前的對話，一樣要比別人常說、對好幾個人說過
	old := oldPhrases(lp, lib, o, convs, groups, end-2*year, mx)
	for _, p := range old {
		u := &use{where: map[string]int{}}
		for _, t := range mine {
			n := per[yearOf(t.msgs[0].T)]
			_, b := in(t.msgs[0].T)
			for idx := range t.msgs {
				m := &t.msgs[idx]
				if m.Kind == chat.Text && strings.Contains(mx.Strip(t.conv, m), p.Word) {
					u.w[b] += min(1, float64(n)/FullYear) / float64(n)
					u.n[b]++
					if b == inBefore2 {
						u.where[appOf(t.conv.Source)]++
					}
				}
			}
		}
		if x := uses["w:"+p.Word]; x != nil {
			x.n[inRecent2], x.w[inRecent2], x.n[inBefore2], x.w[inBefore2], x.where = u.n[inRecent2], u.w[inRecent2], u.n[inBefore2], u.w[inBefore2], u.where
		} else {
			uses["w:"+p.Word] = u
		}
	}

	freq := func(u *use, x int) float64 {
		if total[x] == 0 {
			return 0
		}
		return u.w[x] / total[x]
	}
	type found struct {
		key string
		f   float64
	}
	var rising, gone []found
	for k, u := range uses {
		word := strings.HasPrefix(k, "w:")
		if count[inBefore1] >= Enough {
			if f := freq(u, inRecent1); u.n[inRecent1] >= 10 && f >= 0.005 && f >= 2*freq(u, inBefore1) {
				rising = append(rising, found{k, f})
			}
		}
		if count[inRecent2] >= Enough {
			f, least := freq(u, inBefore2), 0.01
			if word {
				least = 0.003
			}
			if u.n[inBefore2] < 20 || f < least || freq(u, inRecent2) > f/10 {
				continue
			}
			// 幾乎只在某個平台用、而那個平台最近沒匯出，不能說是戒掉了
			absent := false
			for app, n := range u.where {
				absent = absent || n*5 >= u.n[inBefore2]*4 && !alive[app]
			}
			if !absent {
				gone = append(gone, found{k, f})
			}
		}
	}
	top := func(a []found, n int) (out []Habit) {
		slices.SortFunc(a, func(x, y found) int {
			return cmp.Or(cmp.Compare(y.f, x.f), cmp.Compare(orderKey(lp, x.key), orderKey(lp, y.key)))
		})
		for _, x := range a[:min(n, len(a))] {
			out = append(out, habitOf(lp, x.key))
		}
		return out
	}
	h.New, h.Gone = top(rising, 5), top(gone, 8)
	return h
}

// oldPhrases 是某天以前的口頭禪。
func oldPhrases(lp *lang.Pack, lib *chat.Library, o Options, convs [][]*chat.Conv, groups []*chat.Conv, before int64, mx *chat.MentionIndex) []Phrase {
	all, said := map[string]*phraseCount{}, map[string]bool{}
	var seen gramSet
	mine, theirs := 0, 0
	each := func(c *chat.Conv) {
		n := map[bool]int{}
		for _, t := range turnsOf(c) {
			if t.msgs[0].T >= before || isTest(t.session) || n[t.me] >= CapPerson || !t.me && c.Aside {
				continue
			}
			n[t.me]++
			for idx := range t.msgs {
				m := &t.msgs[idx]
				if m.Kind != chat.Text {
					continue
				}
				if chat.RuneLen(m.Text) >= chat.LongLine {
					k := chat.SameLine(c, m.Text)
					if said[k] {
						continue
					}
					said[k] = true
				}
				w := 0.0
				if t.me {
					mine, w = mine+1, 1
				} else {
					theirs, w = theirs+1, 1
				}
				countPhrases(all, &seen, mx.Strip(c, m), t.me, false, c.Person, w)
			}
		}
	}
	for _, cs := range convs {
		for _, c := range cs {
			each(c)
		}
	}
	for _, c := range groups {
		each(c)
	}
	if mine < Enough {
		return nil
	}
	return topPhrases(lp, all, lib.WordFilter(), float64(mine), float64(theirs), min(8, max(min(3, len(convs)), len(convs)/4)))
}

// ---------- 每一年長什麼樣 ----------

var traitMarks = []string{lang.Period, lang.Comma, lang.Question, lang.Exclaim, lang.Tilde}

// portraits 替每一年寫兩行：最常用的 emoji 和笑法，加上一句話。只用數字和封閉類別。
func portraits(lp *lang.Pack, years []YearPart, people [][]turn) {
	type shape struct {
		len   int
		rates []float64
	}
	by := map[int][]string{}
	for _, ts := range people {
		for _, t := range sampled(ts, nil) {
			for _, m := range t.msgs {
				if m.Kind == chat.Text {
					by[yearOf(t.msgs[0].T)] = append(by[yearOf(t.msgs[0].T)], m.Text)
				}
			}
		}
	}
	shapes := map[int]shape{}
	for y, ms := range by {
		lens := make([]int, len(ms))
		for i, m := range ms {
			lens[i] = chat.RuneLen(m)
		}
		shapes[y] = shape{quantile(lens, .5), rates(lp, ms)}
	}
	latest := 0
	for y, ms := range by {
		if len(ms) >= MinYear {
			latest = max(latest, y)
		}
	}
	for i := range years {
		y := years[i].Year
		n := map[string]int{}
		for _, m := range by[y] {
			for _, k := range marks(lp, m, false) {
				n[k]++
			}
		}
		var keys []string
		for k, c := range n {
			if c >= 3 {
				keys = append(keys, k)
			}
		}
		slices.SortFunc(keys, func(a, b string) int { return cmp.Or(n[b]-n[a], cmp.Compare(orderKey(lp, a), orderKey(lp, b))) })
		for _, k := range keys[:min(3, len(keys))] {
			years[i].Top = append(years[i].Top, habitOf(lp, k).Show)
		}
		if len(by[y]) == 0 {
			continue
		}
		x := shapes[y]
		years[i].Trait = fmt.Sprintf("一則 %d 字", x.len)
		if y == latest || latest == 0 || len(by[y]) < MinYear {
			continue
		}
		base := shapes[latest]
		far, say := 0.45, ""
		for j, f := range lp.Features {
			a, b := x.rates[j], base.rates[j]
			particle := f.End != ""
			if !particle && !slices.Contains(traitMarks, f.ID) || math.Abs(a-b) < 3 {
				continue
			}
			if d := math.Abs(math.Log((a + 1) / (b + 1))); d > far {
				name := f.Name
				if particle {
					name = strings.TrimPrefix(name, "句尾")
				}
				far = d
				switch {
				case a > b && particle:
					say = "常用" + name + "結尾"
				case a > b:
					say = "常打" + name
				case particle:
					say = "少用" + name + "結尾"
				default:
					say = "很少打" + name
				}
			}
		}
		if say != "" {
			years[i].Trait += "・" + say
		}
	}
}

// ---------- 按字數分檔 ----------

// LenRate 是某個習慣在短、中、長的訊息裡，每 100 則各有幾則。
type LenRate struct {
	ID   string     `json:"id,omitempty"`
	Name string     `json:"name"`
	Rate [3]float64 `json:"rate"`
	N    [3]int     `json:"n"` // 那一檔統計了幾則
}

var LenBands = [3]string{"10 字以內", "11 到 20 字", "超過 20 字"}

func band(n int) int {
	switch {
	case n <= 10:
		return 0
	case n <= 20:
		return 1
	}
	return 2
}

func byLength(lp *lang.Pack, ms []string, ws []float64) []LenRate {
	var texts [3][]string
	var weights [3][]float64
	for i, m := range ms {
		b := band(chat.RuneLen(m))
		texts[b], weights[b] = append(texts[b], m), append(weights[b], ws[i])
	}
	var rs [3][]float64
	for b := range rs {
		rs[b] = wrates(lp, texts[b], weights[b])
	}
	var out []LenRate
	for i, f := range lp.Features {
		if f.End == "" && !slices.Contains(traitMarks, f.ID) && f.ID != lang.Dots && f.ID != lang.Spaces {
			continue
		}
		r := LenRate{ID: f.ID, Name: f.Name}
		for b := range rs {
			r.Rate[b], r.N[b] = round1(rs[b][i]), len(texts[b])
		}
		out = append(out, r)
	}
	return out
}
