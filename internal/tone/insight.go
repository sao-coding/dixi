package tone

import (
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"dixi/internal/chat"
	"dixi/internal/lang"
)

// Record 是一項紀錄。From、To 是發生的時間，Who 是 Result.DotNames 的位置，-1 是跟對象無關。
type Record struct {
	N        int `json:"n"`
	From, To int64
	Who      int `json:"w"`
}

type Records struct {
	Streak  Record `json:"streak"`  // 連續幾天都有傳訊息
	Busiest Record `json:"busiest"` // 話最多的一天
	Burst   Record `json:"burst"`   // 一口氣連發幾則
	Longest Record `json:"longest"` // 最長的一則幾個字
	Silence Record `json:"silence"` // 最久幾天沒開口
	Nights  int    `json:"nights"`  // 幾個晚上過了半夜還在講
}

// Trend 是一個習慣在每一期的樣子，那一期話太少就是 -1。
type Trend struct {
	ID   string    `json:"id,omitempty"`
	Name string    `json:"name"`
	V    []float64 `json:"v"`
}

// Change 是你這段時間的變化。整段時間平分成幾期，Starts 是每一期的開頭。
type Change struct {
	Starts []int64  `json:"starts"`
	Trends []Trend  `json:"trends"`
	Split  int64    `json:"split"`  // 這之後算最近
	Rising []Phrase `json:"rising"` // Me 是最近、Others 是以前，每 1000 則
	Fading []Phrase `json:"fading"`
}

// IsNight 是半夜 12 點到清晨 5 點。
func IsNight(ms int64) bool { return time.UnixMilli(ms).Hour() < 5 }

// dayOf 是那一則算在哪一天（當地時間的 0 點）。
func dayOf(ms int64) time.Time {
	t := time.UnixMilli(ms)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
}

// dayRecords 算跟日子有關的紀錄。dots 要照時間排好。
func dayRecords(dots []Dot, rec *Records) {
	type day struct {
		at      time.Time
		n       int
		from, t int64
	}
	var days []day
	nights := map[string]bool{}
	for _, d := range dots {
		at := dayOf(d.T)
		if IsNight(d.T) {
			nights[at.Format(time.DateOnly)] = true
		}
		if len(days) == 0 || !days[len(days)-1].at.Equal(at) {
			days = append(days, day{at, 0, d.T, d.T})
		}
		x := &days[len(days)-1]
		x.n, x.t = x.n+1, d.T
	}
	rec.Nights = len(nights)
	run := 0
	for i, d := range days {
		if d.n > rec.Busiest.N {
			rec.Busiest = Record{d.n, d.from, d.t, -1}
		}
		if i > 0 && days[i-1].at.AddDate(0, 0, 1).Equal(d.at) {
			run++
		} else {
			run = 1
			if i > 0 {
				if gap := int(math.Round(d.at.Sub(days[i-1].at).Hours()/24)) - 1; gap > rec.Silence.N {
					rec.Silence = Record{gap, days[i-1].t, d.from, -1}
				}
			}
		}
		if run > rec.Streak.N {
			rec.Streak = Record{run, days[i-run+1].from, d.t, -1}
		}
	}
}

const (
	maxPeriods = 8
	minPeriod  = 40 // 一期至少幾則才算得準
)

func changeOf(lp *lang.Pack, dots []Dot, clean []string, names *chat.Names) Change {
	var c Change
	if len(dots) < 2*minPeriod {
		return c
	}
	t0, t1 := dots[0].T, dots[len(dots)-1].T+1
	n := int(min(maxPeriods, (t1-t0)/(7*86400e3)))
	if n < 2 {
		return c
	}
	parts := make([][]string, n)
	for _, d := range dots {
		i := int((d.T - t0) * int64(n) / (t1 - t0))
		parts[i] = append(parts[i], d.Text)
	}
	size, vals := Trend{ID: lang.Len, Name: lang.Name(lang.Len)}, make([][]float64, n)
	for i, p := range parts {
		c.Starts = append(c.Starts, t0+int64(i)*(t1-t0)/int64(n))
		if len(p) < minPeriod {
			size.V = append(size.V, -1)
			continue
		}
		sum := 0
		for _, m := range p {
			sum += chat.RuneLen(m)
		}
		size.V, vals[i] = append(size.V, round1(float64(sum)/float64(len(p)))), rates(lp, p)
	}
	type moved struct {
		Trend
		by float64
	}
	var ms []moved
	for f, x := range lp.Features {
		t := Trend{ID: x.ID, Name: strings.TrimSpace(x.Name)}
		for i := range n {
			if vals[i] == nil {
				t.V = append(t.V, -1)
			} else {
				t.V = append(t.V, round1(vals[i][f]))
			}
		}
		// 差不到三成、或不到 1.5 則的，畫出來也看不出什麼
		if a, b := t.Ends(); math.Abs(a-b) >= 1.5 && math.Abs(math.Log((b+1)/(a+1))) >= 0.26 {
			ms = append(ms, moved{t, math.Abs(math.Log((b + 1) / (a + 1)))})
		}
	}
	sort.SliceStable(ms, func(a, b int) bool { return ms[a].by > ms[b].by })
	if a, b := size.Ends(); math.Abs(a-b) >= 0.1*a {
		c.Trends = append(c.Trends, size)
	}
	for _, m := range ms[:min(len(ms), 6-len(c.Trends))] {
		c.Trends = append(c.Trends, m.Trend)
	}

	// 最近四分之一的時間，跟之前比
	c.Split = t1 - (t1-t0)/4
	// 一個詞只要知道有沒有兩個以上的對象說過，不用每個詞都記一整份名單
	type word struct {
		n     [2]int
		who   int
		other bool // 除了 who 之外還有別人
	}
	all, recent := map[string]*word{}, 0
	said, seen := map[string]bool{}, map[string]bool{}
	for i, d := range dots {
		k := 0
		if d.T >= c.Split {
			k = 1
			recent++
		}
		if chat.RuneLen(d.Text) >= chat.LongLine { // 同口頭禪，一樣的長句只算一次
			if s := chat.NumRE.ReplaceAllString(d.Text, "0"); said[s] {
				continue
			} else {
				said[s] = true
			}
		}
		if len(seen) > 64 { // 清很大的 map 很慢，偶爾一則長訊息之後換一張
			seen = map[string]bool{}
		}
		clear(seen)
		text := d.Text
		if i < len(clean) {
			text = clean[i]
		}
		gramsInto(seen, text)
		for g := range seen {
			e := all[g]
			if e == nil {
				e = &word{who: d.Who}
				all[g] = e
			}
			e.n[k]++
			e.other = e.other || e.who != d.Who
		}
	}
	early := len(dots) - recent
	if recent < 2*minPeriod || early < 2*minPeriod {
		return c
	}
	pick := func(now, before int) []Phrase { // 哪一段多就挑哪一段
		total := [2]int{early, recent}
		per := func(e *[2]int, k int) float64 { return float64(e[k]) / float64(total[k]) * 1000 }
		return pickPhrases(lp, func(add func(string, int, float64, Phrase)) {
			for g, e := range all {
				a, b := per(&e.n, now), per(&e.n, before)
				if e.n[now] < 5 || !e.other || (a+1)/(b+1) < 2 || names.Private(g) {
					continue
				}
				add(g, e.n[now], (a+1)/(b+1)*math.Log(float64(e.n[now])), Phrase{g, round1(per(&e.n, 1)), round1(per(&e.n, 0))})
			}
		}, 8)
	}
	c.Rising, c.Fading = pick(1, 0), pick(0, 1)
	return c
}

// Ends 是最早和最近的樣子，各取兩期平均，免得被剛好特別的那一期帶歪。
func (t Trend) Ends() (first, last float64) {
	var v []float64
	for _, x := range t.V {
		if x >= 0 {
			v = append(v, x)
		}
	}
	switch n := len(v); {
	case n == 0:
		return 0, 0
	case n < 4:
		return v[0], v[n-1]
	default:
		return round1((v[0] + v[1]) / 2), round1((v[n-2] + v[n-1]) / 2)
	}
}

// grams 是一則訊息裡所有二到四個字的詞，重複只算一次。
func grams(s string) map[string]bool {
	seen := map[string]bool{}
	gramsInto(seen, s)
	return seen
}

// gramSet 一則一則算詞時重用同一張表。拿到的表只能用到下一次 of。
type gramSet struct{ seen map[string]bool }

func (g *gramSet) of(s string) map[string]bool {
	if g.seen == nil || len(g.seen) > 64 { // 清很大的 map 很慢，偶爾一則長訊息之後換一張
		g.seen = map[string]bool{}
	}
	clear(g.seen)
	gramsInto(g.seen, s)
	return g.seen
}

// gramsInto 把詞放進 seen。詞直接指著原本的訊息，不另外複製。
func gramsInto(seen map[string]bool, s string) {
	var at []int
	phraseRuns(s, func(h string) {
		at = at[:0]
		for i := range h {
			at = append(at, i)
		}
		at = append(at, len(h))
		for n := 2; n <= 4; n++ {
			for i := 0; i+n < len(at); i++ {
				seen[h[at[i]:at[i+n]]] = true
			}
		}
	})
}

// pickPhrases 照分數挑詞。沒有斷詞，所以要去掉「我覺」（其實是「我覺得」）這種切一半的。
func pickPhrases(lp *lang.Pack, each func(add func(word string, n int, score float64, p Phrase)), limit int) []Phrase {
	type cand struct {
		Phrase
		n     int
		score float64
	}
	var cs []cand
	each(func(w string, n int, score float64, p Phrase) {
		if strings.ContainsRune(lp.PhraseHead, []rune(w)[0]) || slices.ContainsFunc(lp.PhraseTails, func(t string) bool { return strings.HasSuffix(w, t) }) {
			return
		}
		cs = append(cs, cand{p, n, score})
	})
	sort.Slice(cs, func(a, b int) bool {
		if cs[a].score != cs[b].score {
			return cs[a].score > cs[b].score
		}
		return cs[a].Word < cs[b].Word
	})
	var out []Phrase
	for _, c := range cs {
		if len(out) == limit {
			break
		}
		half := slices.ContainsFunc(cs, func(o cand) bool {
			return len(o.Word) > len(c.Word) && strings.Contains(o.Word, c.Word) && o.n*10 >= c.n*7
		})
		if half || slices.ContainsFunc(out, func(o Phrase) bool { return strings.Contains(o.Word, c.Word) || strings.Contains(c.Word, o.Word) }) {
			continue
		}
		out = append(out, c.Phrase)
	}
	return out
}

// Mate 是你和某個人放在一起比。
type Mate struct {
	Alike      float64  `json:"alike"`             // 打字習慣有多像，0 到 100，只拿來跟其他對象排名；話太少或是群組是 -1
	Same       []Rate   `json:"same"`              // 兩邊都常這樣打、次數也接近的習慣，最能說明你們像的在前面
	Both       []Shared `json:"both"`              // 兩邊都常說、其他人比較少說的詞
	Last       int64    `json:"last"`              // 最後一次互相傳訊息的時間
	Stories    int      `json:"stories,omitempty"` // 有幾則是回限時動態，沒有拿來比
	Diffs      []Rate   `json:"diffs"`             // 差最多的習慣，Me 是你對他講話時。群組的 Others 是你平常一對一的樣子
	TheirLen   float64  `json:"theirLen"`
	TheirWait  int      `json:"theirWait"`
	TheirBurst float64  `json:"theirBurst"`
	TheirBeat  Beat     `json:"theirBeat"`
	Ours       []string `json:"ours"`   // 幾乎只有你們之間會講的
	Mine       []string `json:"mine"`   // 你特別常對他講的
	Theirs     []string `json:"theirs"` // 他特別常講的

	rates []float64
}

// Shared 是兩邊都說的詞，各說過幾則。
type Shared struct {
	Word   string `json:"word"`
	Me     int    `json:"me"`
	Others int    `json:"others"`
}

const (
	minMate = 50 // 兩邊都至少幾則，才挑得出特別常說的詞
	// MinAlike 是兩邊都至少幾則，才拿來排誰像你。用真的聊天紀錄切兩半各算一次試出來的，再少名次就會亂跳。
	MinAlike = 300
)

type voices struct {
	mine, theirs   []string
	mineG, theirsG map[string]int
}

func newVoices(mine, theirs, mineClean, theirsClean []string) voices {
	count := func(ts []string) map[string]int {
		m := map[string]int{}
		var seen gramSet
		for _, t := range ts {
			for g := range seen.of(t) {
				m[g]++
			}
		}
		return m
	}
	return voices{mine, theirs, count(mineClean), count(theirsClean)}
}

// differ 挑出兩邊差最多的習慣。a、b 是 rates，n1、n2 是各有幾則。
func differ(lp *lang.Pack, a, b []float64, n1, n2 float64) (top []Rate, all map[string]bool) {
	var p Profile
	for f, x := range lp.Features {
		// 話少的時候，光是碰巧就會差幾則，要超過這個才算真的不一樣
		q := (a[f]*n1 + b[f]*n2) / (n1 + n2) / 100
		if luck := 100 * math.Sqrt(q*(1-q)*(1/n1+1/n2)); math.Abs(a[f]-b[f]) >= 2*luck {
			p.Rates = append(p.Rates, Rate{x.ID, x.Name, round1(a[f]), round1(b[f])})
		}
	}
	// 0 對 1 倍數很大但沒什麼感覺，30 對 40 也是；開根號再比，挑出來的才是真的看得出差別的
	top, all = p.Distinct(len(p.Rates)), map[string]bool{}
	wide := func(r Rate) float64 { return math.Abs(math.Sqrt(r.Me) - math.Sqrt(r.Others)) }
	sort.SliceStable(top, func(a, b int) bool { return wide(top[a]) > wide(top[b]) })
	for _, r := range top {
		all[r.ID] = true
	}
	return top[:min(maxRows, len(top))], all
}

const maxRows = 6

// asOften 是兩個次數有多接近，一樣多是 1。都幾乎不用的是 0，那不算像。
func asOften(a, b float64) float64 {
	if max(a, b) < 1 {
		return 0
	}
	return min(a, b) / max(a, b)
}

// rareness 是每個習慣有多能說明兩個人像：大家都用得跟你差不多的，像了也不稀奇，接近 0。
func rareness(lp *lang.Pack, all [][2][]float64) []float64 {
	const few = 5 // 只比得出一兩個人的時候，看不出什麼是大家都有的
	out := make([]float64, len(lp.Features))
	for f := range out {
		sum := 0.0
		for _, x := range all {
			sum += asOften(x[0][f], x[1][f])
		}
		out[f] = 1 - sum/float64(len(all)+few)
	}
	return out
}

// score 算打字習慣有多像：兩邊都有的份量，佔全部份量的多少。
// 兩邊都不用的一分都沒有。話少的時候看到的次數不準，兩邊都有的先往少算，所以資料少只會變低，不會變高。
func score(lp *lang.Pack, a, b, rare []float64, n1, n2 float64) (alike float64, same []Rate) {
	const doubt = 3 // 整體都很少用的兩個人，沒什麼證據說他們像
	_, apart := differ(lp, a, b, n1, n2)
	type row struct {
		Rate
		by float64
	}
	var rows []row
	shared, gap := 0.0, 0.0
	for f, x := range lp.Features {
		// 開根號之後，不管常用還是少用，碰巧會差的都一樣多
		p, q := math.Sqrt(a[f]), math.Sqrt(b[f])
		luck := 5 * math.Sqrt(1/n1+1/n2)
		by := rare[f] * max(0, min(p, q)-luck)
		shared, gap = shared+by, gap+math.Sqrt(max(0, (p-q)*(p-q)-luck*luck/2)) // 差別裡碰巧的那一半不算
		if min(a[f], b[f]) >= 2 && asOften(a[f], b[f]) >= 0.6 && by > 0 && !apart[x.ID] {
			rows = append(rows, row{Rate{x.ID, x.Name, round1(a[f]), round1(b[f])}, by * asOften(a[f], b[f])})
		}
	}
	sort.SliceStable(rows, func(a, b int) bool { return rows[a].by > rows[b].by })
	for _, r := range rows[:min(maxRows, len(rows))] {
		same = append(same, r.Rate)
	}
	return round1(shared / (shared + gap + doubt) * 100), same
}

// matesOf 把你和每個人比一次。vs 的順序跟 people 一樣。
func matesOf(lp *lang.Pack, vs []voices, people []Person, names *chat.Names) {
	all, total := map[string]int{}, 0
	mine, nMine := map[string]int{}, 0
	for _, v := range vs {
		total += len(v.mine) + len(v.theirs)
		nMine += len(v.mine)
		for g, n := range v.mineG {
			all[g] += n
			mine[g] += n
		}
		for g, n := range v.theirsG {
			all[g] += n
		}
	}
	enough := func(i int) bool {
		return !people[i].Room && min(len(vs[i].mine), len(vs[i].theirs)) >= MinAlike
	}
	pairs := make([][2][]float64, len(vs))
	parallel(len(vs), func(i int) {
		if enough(i) {
			pairs[i] = [2][]float64{rates(lp, vs[i].mine), rates(lp, vs[i].theirs)}
		}
	})
	rare := rareness(lp, slices.DeleteFunc(slices.Clone(pairs), func(x [2][]float64) bool { return x[0] == nil }))
	parallel(len(vs), func(i int) {
		v := vs[i]
		m := &people[i].Mate
		m.Alike = -1
		if x, n1, n2 := pairs[i], float64(len(v.mine)), float64(len(v.theirs)); x[0] != nil {
			m.Alike, m.Same = score(lp, x[0], x[1], rare, n1, n2)
			m.Diffs, _ = differ(lp, x[0], x[1], n1, n2)
		}
		if people[i].Room { // 群組裡是很多人，拿來跟你平常的樣子比，見 fillRooms
			if m.rates = rates(lp, v.mine); len(v.mineG) == 0 {
				return
			}
		} else if len(v.mine) < minMate || len(v.theirs) < minMate {
			return
		}
		// 比起平常，這段對話裡多了幾倍
		words := func(got func(g string) (n, outOf, rest, restOf int), from map[string]int) []string {
			ps := pickPhrases(lp, func(add func(string, int, float64, Phrase)) {
				for g := range from {
					n, of, rest, restOf := got(g)
					if n < 4 {
						continue
					}
					ratio := (float64(n)/float64(max(1, of))*1000 + 0.5) / (float64(rest)/float64(max(1, restOf))*1000 + 0.5)
					if ratio >= 3 && !names.Private(g) {
						add(g, n, ratio*math.Log(float64(n)), Phrase{Word: g})
					}
				}
			}, 6)
			var out []string
			for _, p := range ps {
				out = append(out, p.Word)
			}
			return out
		}
		here := len(v.mine) + len(v.theirs)
		m.Ours = words(func(g string) (int, int, int, int) {
			x, y := v.mineG[g], v.theirsG[g]
			if x < 2 || y < 2 {
				return 0, 1, 0, 1
			}
			return x + y, here, all[g] - x - y, total - here
		}, v.mineG)
		skip := func(ws []string, ours []string) []string {
			return slices.DeleteFunc(ws, func(w string) bool {
				return slices.ContainsFunc(ours, func(o string) bool { return strings.Contains(o, w) || strings.Contains(w, o) })
			})
		}
		told := slices.Clone(m.Ours) // 已經列出來的，下面不再重複
		if !people[i].Room {
			// 兩個人都比其他人常說的。跟只有你們會講的分開，這種是你跟別人也會說
			ps := pickPhrases(lp, func(add func(string, int, float64, Phrase)) {
				rest := float64(max(1, total-nMine-len(v.theirs)))
				per := func(n int, of float64) float64 { return float64(n)/of*1000 + 0.5 }
				for g, x := range v.mineG {
					y := v.theirsG[g]
					if x < 4 || y < 4 || strings.Contains(g, lp.Laugh) { // 笑聲在打字習慣裡已經比過了
						continue
					}
					usual := per(all[g]-mine[g]-y, rest)
					if by := min(per(x, float64(len(v.mine))), per(y, float64(len(v.theirs)))) / usual; by >= 2 && !names.Private(g) {
						add(g, x+y, by*math.Log(float64(min(x, y))), Phrase{Word: g})
					}
				}
			}, maxRows)
			for _, p := range ps {
				if !slices.ContainsFunc(m.Ours, func(o string) bool { return strings.Contains(o, p.Word) || strings.Contains(p.Word, o) }) {
					m.Both = append(m.Both, Shared{p.Word, v.mineG[p.Word], v.theirsG[p.Word]})
					told = append(told, p.Word)
				}
			}
		}
		m.Mine = skip(words(func(g string) (int, int, int, int) {
			return v.mineG[g], len(v.mine), mine[g] - v.mineG[g], nMine - len(v.mine)
		}, v.mineG), told)
		m.Theirs = skip(words(func(g string) (int, int, int, int) {
			return v.theirsG[g], len(v.theirs), all[g] - mine[g] - v.theirsG[g], total - nMine - len(v.theirs)
		}, v.theirsG), told)
	})
}
