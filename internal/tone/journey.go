package tone

import (
	"cmp"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"dixi/internal/chat"
)

// ---------- 你和一個人從頭到現在 ----------

// Journey 是你和一個人的全部紀錄，不管分析哪幾年。貼圖和照片也算一則，通話不算則數，但算有聯絡。
type Journey struct {
	N         int
	Days      int // 有幾天在聊
	First     Said
	Early     bool // 第一則離匯出檔的開頭很近，更早的可能沒有匯出
	Last      int64
	Mine      []int   // 每個月你幾則，從第一則那個月開始
	Theirs    []int   // 每個月對方幾則
	At        []int64 // 每個月的第一則，沒有就是 0
	Best      int     // 最熱鬧的是第幾個月；看不出來是 -1
	Quiet     *Quiet  // 隔最久才又聊；太短或太少就沒有
	Unsure    *Quiet  // 看起來更久，但匯出檔沒有涵蓋，不知道是不是真的沒聊
	Opens, My int     // 隔 6 小時沒聊之後，一共開口幾次、你先的有幾次
	Spree     *Spree  // 最長一次暢聊；沒有夠格的是 nil
}

// Quiet 是一段沒有聯絡的時間，From 和 To 是前後兩則的時間。
type Quiet struct {
	From, To int64
	Days     int
	Me, Call bool // 最後是你先開口、是用打電話的
}

const (
	FewSaid   = 20 // 少於這麼多則，只說第一則和最後一則
	bestSaid  = 50 // 這麼多則以上，才說哪個月最熱鬧
	quietDays = 7
	earlyDays = 14
)

// 2023 年起 Messenger 的一對一陸續搬進加密聊天，那要另外匯出。
var sealing = time.Date(2023, 6, 1, 0, 0, 0, 0, time.Local).UnixMilli()

func midnight(t int64) time.Time {
	d := time.UnixMilli(t)
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.Local)
}

// DaysBetween 是兩個時間差幾天，照日期算，拿月曆數會一樣。
func DaysBetween(a, b int64) int {
	return int(math.Round(midnight(b).Sub(midnight(a)).Hours() / 24))
}

// JourneyOf 把一個人所有帳號、所有平台的紀錄照時間接起來看。沒有說過話就是 nil。
func JourneyOf(lib *chat.Library, person string) *Journey {
	var refs []Hit
	var cs []*chat.Conv
	var alone []int64 // 只有你說的話是什麼時候說的。不算則數，但那段時間不能說沒聯絡
	for i, c := range lib.Convs {
		if c.Person != person || c.Room() || c.Aside {
			continue
		}
		if c.OnlyMe {
			for _, m := range c.Msgs {
				alone = append(alone, m.T)
			}
			continue
		}
		cs = append(cs, c)
		for k, m := range c.Msgs {
			if m.Kind != chat.System || m.Pic == chat.Call {
				refs = append(refs, Hit{m.T, int32(i), int32(k)})
			}
		}
	}
	slices.SortFunc(refs, Hit.compare)
	msg := func(h Hit) *chat.Msg { return &lib.Convs[h.conv].Msgs[h.i] }
	first := slices.IndexFunc(refs, func(h Hit) bool { return msg(h).Pic != chat.Call })
	if first < 0 {
		return nil
	}
	j := &Journey{First: saidOf(lib, refs[first]), Best: -1}
	var run []saidAt
	for _, h := range refs {
		if m := msg(h); chatted(m) {
			run = append(run, saidAt{h.T, m.Me})
		}
	}
	j.Spree = longestSpree(run)
	j.First.conv = nil // 整段對話不能跟著存
	start := time.UnixMilli(j.First.T)
	slices.Sort(alone)
	both := coveredBy(lib, cs)
	covered := func(a, b int64) bool {
		i, _ := slices.BinarySearch(alone, a)
		return both(a, b) && (i == len(alone) || alone[i] > b)
	}
	last, day := int64(0), time.Time{}
	for _, h := range refs {
		m := msg(h)
		if last == 0 || h.T-last >= sessionGap.Milliseconds() {
			if last == 0 || covered(last, h.T) {
				if j.Opens++; m.Me {
					j.My++
				}
			}
			if last != 0 {
				q := &Quiet{From: last, To: h.T, Days: DaysBetween(last, h.T), Me: m.Me, Call: m.Pic == chat.Call}
				at := &j.Quiet
				if !covered(last, h.T) {
					at = &j.Unsure
				}
				if q.Days >= quietDays && (*at == nil || q.To-q.From > (*at).To-(*at).From) {
					*at = q
				}
			}
		}
		last = h.T
		if m.Pic == chat.Call {
			continue
		}
		t := time.UnixMilli(h.T)
		k := (t.Year()-start.Year())*12 + int(t.Month()-start.Month())
		for len(j.At) <= k {
			j.At, j.Mine, j.Theirs = append(j.At, 0), append(j.Mine, 0), append(j.Theirs, 0)
		}
		if j.At[k] == 0 {
			j.At[k] = h.T
		}
		if m.Me {
			j.Mine[k]++
		} else {
			j.Theirs[k]++
		}
		if d := midnight(h.T); d != day {
			day = d
			j.Days++
		}
		j.N++
		j.Last = h.T
	}
	if j.N < FewSaid {
		j.Quiet, j.Unsure, j.Opens = nil, nil, 0
	}
	if j.Opens < minTimes {
		j.Opens, j.My = 0, 0
	}
	if j.Unsure != nil && j.Quiet != nil && j.Unsure.Days <= j.Quiet.Days {
		j.Unsure = nil
	}
	if months := len(j.At) - countOf(j.At, 0); j.N >= bestSaid && months >= 3 {
		top, tie := 0, false
		for k := range j.At {
			switch n := j.Mine[k] + j.Theirs[k]; {
			case n > top:
				top, tie, j.Best = n, false, k
			case n == top:
				tie = true
			}
		}
		if tie {
			j.Best = -1
		}
	}
	src := j.First.Source
	j.Early = chat.InfoOf(src).Single
	if from := startsOf(lib, src); !chat.InfoOf(src).Single && from > 0 {
		j.Early = DaysBetween(from, j.First.T) <= earlyDays
	}
	return j
}

func countOf[T comparable](xs []T, x T) (n int) {
	for _, y := range xs {
		if y == x {
			n++
		}
	}
	return n
}

// startsOf 是這個來源最早的一則。
func startsOf(lib *chat.Library, source string) (from int64) {
	for _, c := range lib.Convs {
		if c.Source == source && !c.OnlyMe && len(c.Msgs) > 0 && (from == 0 || c.Msgs[0].T < from) {
			from = c.Msgs[0].T
		}
	}
	return from
}

type stretch struct{ from, to int64 }

// coveredBy 回答：從 a 到 b 這段時間，這個人用過的每個平台是不是都有紀錄。
// 匯出檔裡沒有寫範圍，只能用整個平台最早和最晚的一則來看。不確定的一律當成沒有。
func coveredBy(lib *chat.Library, cs []*chat.Conv) func(a, b int64) bool {
	family := func(c *chat.Conv) string {
		switch c.Source {
		case "facebook", "messenger", chat.SealedSource: // 同一個 Messenger，加密之後換一份檔案而已
			return chat.SealedSource
		}
		return c.Source
	}
	all := map[string]*stretch{}
	for _, c := range lib.Convs {
		n := len(c.Msgs)
		if n == 0 || c.OnlyMe {
			continue
		}
		if x := all[c.Source]; x == nil {
			all[c.Source] = &stretch{c.Msgs[0].T, c.Msgs[n-1].T}
		} else {
			x.from, x.to = min(x.from, c.Msgs[0].T), max(x.to, c.Msgs[n-1].T)
		}
	}
	have := map[string][]stretch{}
	for _, c := range cs {
		n := len(c.Msgs)
		if n == 0 {
			continue
		}
		f := family(c)
		own := stretch{c.Msgs[0].T, c.Msgs[n-1].T}
		switch {
		case chat.InfoOf(c.Source).Single: // 一個一個聊天匯出，別的聊天有紀錄不代表這個也有
			have[f] = append(have[f], own)
		case f == chat.SealedSource:
			x := all[c.Source]
			if c.Source != chat.SealedSource && all[chat.SealedSource] == nil { // 沒有匯入加密聊天，後來的可能都在那邊
				x = &stretch{x.from, min(x.to, max(own.to, sealing))}
			}
			have[f] = append(have[f], *x)
			for _, s := range []string{"facebook", "messenger", chat.SealedSource} { // 這個人只有其中一種，另一種也看得到有沒有聊
				if all[s] != nil && s != c.Source {
					have[f] = append(have[f], *all[s])
				}
			}
		default:
			have[f] = append(have[f], *all[c.Source])
		}
	}
	for f, xs := range have { // 重疊的接起來
		slices.SortFunc(xs, func(a, b stretch) int { return cmp.Compare(a.from, b.from) })
		out := xs[:1:1]
		for _, x := range xs[1:] {
			if l := &out[len(out)-1]; x.from <= l.to {
				l.to = max(l.to, x.to)
			} else {
				out = append(out, x)
			}
		}
		have[f] = out
	}
	return func(a, b int64) bool {
		for _, xs := range have {
			if b < xs[0].from { // 還沒開始用這個平台
				continue
			}
			if !slices.ContainsFunc(xs, func(x stretch) bool { return x.from <= a && b <= x.to }) {
				return false
			}
		}
		return true
	}
}

// ---------- 群組排行 ----------

// Ranks 是一個群組裡的排行。機器人、關掉的頻道、認不出是誰的帳號都不算。
type Ranks struct {
	End    int64     // 這個群組最後一則的時間，潛水多久從這裡往回算
	Night  []Owl     // 說話的日子夠多的人，比例高的在前面。只看 since 以後
	Quiet  []Lurker  // 很久沒說話的，久的在前面。看全部時間
	Left   int       // 已經退出，所以沒列進 Quiet 的有幾個
	Pairs  []Replies // 特別常接某個人的話的人
	Even   int       // 接話次數夠多，但沒有特別常接誰的有幾個
	Linked int       // 接話裡有幾次是按了回覆的，其他的是照時間推測
	Topics *Topics   // 誰開話題、有沒有人接
}

// Owl 是一個人熬夜的樣子。一天從早上 5 點開始算，所以同一晚不會因為過了 12 點變成兩天。
type Owl struct {
	Talker     // N 是有幾晚過了 12 點還在說話
	Days   int // 有說話的日子
}

// Lurker 是很久沒說話的人，N 是幾天。
type Lurker struct {
	Talker
	Last int64
}

// Replies 是一個人特別常接誰的話。
type Replies struct {
	Talker        // N 是一共接了幾次話
	To     Talker // N 是接這個人幾次
	Usual  float64
}

const (
	NightEnd  = 5  // 熬夜是半夜 12 點到早上幾點
	nightDays = 10 // 至少幾天有說話，才說得出常不常熬夜
	LurkDays  = 30 // 這麼多天沒說話才叫潛水
	minAnswer = 20 // 至少接過幾次話
	minFond   = 10 // 至少接同一個人幾次
)

var (
	leaveRE = regexp.MustCompile(`(?i)(退出|離開)了?(此|這個)?(群組|聊天)|(退出|离开)了?(此|这个)?(群组|群聊)|\bleft the (group|chat)|が退(出|会)しました`)
	kickRE  = regexp.MustCompile(`(?i)從群組中?移除|移除了?.*群組|(退出|移出)(群組|社群)|从群(组|聊)中?移除|移除了?.*群(组|聊)|移出了?(此|这个)?(群组|群聊|社群)|\bremoved .+ (from|to) the group`)
	enterRE = regexp.MustCompile(`(?i)(加入|新增).*群組|(加入|添加|新增).*群(组|聊)|\badded\b.*\bto the group|\bjoined the (group|chat)|が参加しました`)
)

// RanksOf 算出一個群組的排行。沒有這個群組就是 nil。
func RanksOf(lib *chat.Library, room string, since int64) *Ranks {
	var cs []*chat.Conv
	for _, c := range lib.Convs {
		if c.Person == room && c.Room() && !c.Off && !c.Aside && !c.OnlyMe {
			cs = append(cs, c)
		}
	}
	if len(cs) == 0 {
		return nil
	}
	return ranksIn(lib, cs, since)
}

// ranksIn 只看這幾段對話，例如伺服器的一個頻道。
func ranksIn(lib *chat.Library, cs []*chat.Conv, since int64) *Ranks {
	if cs = chat.Together(cs); len(cs) == 0 {
		return nil
	}
	key := func(c *chat.Conv, m chat.Msg) string { // 空的是認不出是誰
		if m.Me {
			return myself
		}
		if c.Source == chat.DiscordSource { // 暱稱會改，帳號不會
			if strings.HasPrefix(m.Who, "Deleted User") {
				return ""
			}
			if i := strings.LastIndex(m.Who, "（"); i > 0 && strings.HasSuffix(m.Who, "）") {
				return m.Who[i+len("（") : len(m.Who)-len("）")]
			}
		}
		return m.Who
	}
	r := &Ranks{}
	names, last := map[string]string{}, map[string]int64{}
	named := map[string]int64{}
	days, nights := map[string]map[string]bool{}, map[string]map[string]bool{}
	type pair struct{ who, to string }
	n, all, usual := map[pair]int{}, map[string]int{}, map[pair]float64{}
	for _, c := range cs {
		type month struct {
			n     map[pair]int
			all   map[string]int // 一個人接了幾次話
			given map[string]int // 一個人的話被接了幾次
		}
		months := map[string]*month{}
		prev, prevT := "", int64(0)
		told := map[string]bool{} // 這一輪已經算過接了誰
		for i, m := range c.Msgs {
			if m.Kind == chat.System {
				continue
			}
			r.End = max(r.End, m.T)
			if m.Pic == chat.Call {
				continue
			}
			who := key(c, m)
			if who != "" {
				if m.T >= named[who] {
					named[who], names[who] = m.T, c.Nick(m.Who)
				}
				last[who] = max(last[who], m.T)
			}
			was, wasT := prev, prevT
			prev, prevT = who, m.T
			if m.T < since || who == "" {
				continue
			}
			t := time.UnixMilli(m.T)
			day := t.Add(-NightEnd * time.Hour).Format("2006-01-02")
			if days[who] == nil {
				days[who], nights[who] = map[string]bool{}, map[string]bool{}
			}
			days[who][day] = true
			if t.Hour() < NightEnd {
				nights[who][day] = true
			}
			if was != who {
				clear(told)
			}
			if m.To != nil { // 按了回覆，不管隔多久、中間有誰插話
				j := repliedTo(c, &c.Msgs[i])
				if j < 0 || c.Msgs[j].T < since {
					continue
				}
				if was = key(c, c.Msgs[j]); was == "" || was == who || told[was] {
					continue
				}
				r.Linked++
			} else if was == "" || was == who || wasT < since || m.T-wasT > roomGap.Milliseconds() || repliesLater(c, i, who, key) {
				continue
			}
			told[was] = true
			k := t.Format("2006-01")
			x := months[k]
			if x == nil {
				x = &month{map[pair]int{}, map[string]int{}, map[string]int{}}
				months[k] = x
			}
			x.n[pair{who, was}]++
			x.all[who]++
			x.given[was]++
		}
		// 話多的人本來就常被接到，所以要扣掉。同一個頻道、同一個月分開算，免得把「剛好同時在」當成偏心
		for _, k := range slices.Sorted(maps.Keys(months)) { // 照順序加，小數才會每次都一樣
			x := months[k]
			for p, k := range x.n {
				n[p] += k
			}
			for who, k := range x.all {
				all[who] += k
			}
			for p, k := range evenly(x.all, x.given) {
				usual[pair{p[0], p[1]}] += k
			}
		}
	}
	same := map[string]int{}
	for _, v := range names {
		same[v]++
	}
	person := func(k string, n int) Talker {
		if k == myself {
			return Talker{Name: "你", N: n, Me: true}
		}
		name := names[k]
		if same[name] > 1 && name != k {
			name += "（" + k + "）"
		}
		return Talker{Name: name, N: n}
	}
	order := func(a, b Talker) int { return cmp.Compare(a.Name, b.Name) }

	for who, d := range days {
		if len(d) >= nightDays {
			r.Night = append(r.Night, Owl{person(who, len(nights[who])), len(d)})
		}
	}
	slices.SortFunc(r.Night, func(a, b Owl) int {
		return cmp.Or(cmp.Compare(b.Share(), a.Share()), cmp.Compare(b.Days, a.Days), order(a.Talker, b.Talker))
	})

	gone := goneAfter(lib, cs, key, names, last)
	for who, t := range last {
		switch d := DaysBetween(t, r.End); {
		case gone[who]:
			r.Left++
		case d >= LurkDays:
			r.Quiet = append(r.Quiet, Lurker{person(who, d), t})
		}
	}
	slices.SortFunc(r.Quiet, func(a, b Lurker) int { return cmp.Or(cmp.Compare(a.Last, b.Last), order(a.Talker, b.Talker)) })

	best := map[string]pair{}
	score := func(p pair) float64 { return (float64(n[p]) - usual[p]) / math.Sqrt(usual[p]) }
	for p, k := range n {
		if all[p.who] < minAnswer || k < minFond || float64(k) < usual[p]*1.2 || score(p) < 2 {
			continue
		}
		if o, ok := best[p.who]; !ok || score(p) > score(o) || score(p) == score(o) && p.to < o.to {
			best[p.who] = p
		}
	}
	for who, k := range all {
		if k < minAnswer {
			continue
		}
		p, ok := best[who]
		if !ok {
			r.Even++
			continue
		}
		r.Pairs = append(r.Pairs, Replies{person(who, k), person(p.to, n[p]), usual[p]})
	}
	slices.SortFunc(r.Pairs, func(a, b Replies) int { return cmp.Or(cmp.Compare(b.N, a.N), order(a.Talker, b.Talker)) })
	r.Topics = topicsOf(cs, since, key, person)
	return r
}

// repliesLater 是這個人同一輪後面有按回覆，那就照回覆算，前面這句不用再猜。
func repliesLater(c *chat.Conv, i int, who string, key func(*chat.Conv, chat.Msg) string) bool {
	for _, m := range c.Msgs[i+1:] {
		if m.Kind == chat.System || m.Pic == chat.Call {
			continue
		}
		if key(c, m) != who {
			return false
		}
		if m.To != nil {
			return true
		}
	}
	return false
}

// evenly 是大家都不偏心的話，每個人會接到每個人幾次。all 是每個人接了幾次，given 是每個人的話被接了幾次。
// 兩邊的總數都要對得起來，而且沒有人會接自己的話，所以來回調整到兩邊都對。
func evenly(all, given map[string]int) map[[2]string]float64 {
	row, col := map[string]float64{}, map[string]float64{}
	rows, cols := chat.ByCount(all), chat.ByCount(given)
	for _, k := range cols {
		col[k] = float64(given[k])
	}
	fit := func(to, from []string, want map[string]int, set, by map[string]float64) (off float64) {
		sum := 0.0
		for _, k := range from { // 照固定的順序加，小數才會每次都一樣
			sum += by[k]
		}
		for _, k := range to {
			now := float64(want[k]) / max(sum-by[k], 1e-9)
			off = max(off, math.Abs(now-set[k])/max(now, 1e-9))
			set[k] = now
		}
		return off
	}
	for range 200 {
		if off := fit(rows, cols, all, row, col); fit(cols, rows, given, col, row) < 1e-3 && off < 1e-3 {
			break
		}
	}
	out := map[[2]string]float64{}
	for _, a := range rows {
		for _, b := range cols {
			if a != b {
				out[[2]string{a, b}] = row[a] * col[b]
			}
		}
	}
	return out
}

// Share 是有說話的日子裡，百分之幾過了 12 點還在說。
func (n Owl) Share() float64 { return percent(n.N, n.Days) }

// goneAfter 是看得出來已經退出的人。只能靠平台寫進對話裡的句子，後來又說過話或被加回來的就還在。
func goneAfter(lib *chat.Library, cs []*chat.Conv, key func(*chat.Conv, chat.Msg) string, names map[string]string, last map[string]int64) map[string]bool {
	at := map[string]int64{} // 正的是退出的時間，負的是回來的時間
	set := func(who string, t int64, left bool) {
		if old := at[who]; who == "" || max(old, -old) > t {
			return
		}
		if at[who] = -t; left {
			at[who] = t
		}
	}
	for _, c := range cs {
		for _, m := range c.Msgs {
			if m.Kind != chat.System {
				continue
			}
			kick, enter := kickRE.MatchString(m.Text), enterRE.MatchString(m.Text)
			leave := !kick && leaveRE.MatchString(m.Text)
			if !kick && !enter && !leave {
				continue
			}
			who := ""
			if m.Who != "" && (leave || c.Source == chat.DiscordSource && !kick) {
				who = key(c, m)
			}
			if who == "" { // 句子裡提到的那個人，名字最長的才不會認成別人
				rest := strings.TrimPrefix(m.Text, m.Who)
				if m.Who == "" {
					rest = m.Text
				}
				for k, v := range names {
					if chat.RuneLen(v) >= 2 && strings.Contains(rest, v) && len(v) > len(names[who]) {
						who = k
					}
				}
				if who == "" && enter {
					who = key(c, m)
				}
			}
			set(who, m.T, !enter || kick || leave)
		}
	}
	out := map[string]bool{}
	for who, t := range at {
		if t > 0 && t >= last[who] {
			out[who] = true
		}
	}
	return out
}
