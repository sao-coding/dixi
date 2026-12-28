package tone

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"dixi/internal/chat"
)

// 年度回顧：一整年你怎麼聊天。算哪些對話跟說話習慣一樣，見 usable，但不受分析範圍限制，哪一年都能看。
// 一則是一則文字，跟說話習慣的「你說了幾則」同一種算法，貼圖和照片不算。日子都是這台電腦的當地時間。

// Year 是一年的回顧。第幾天都是從 0 開始，0 是 1 月 1 日。
type Year struct {
	Year         int
	From, To     time.Time // 紀錄裡這一年的第一天和最後一天，外面的是沒有匯出，不是沒說話
	Short        []Cover   // 沒有涵蓋到同一天的平台
	Mine         int       // 你說了幾則
	InRooms      int       // 其中幾則在群組
	Days         []int     // 你每天幾則
	Active       int       // 有說話的天數
	Streak       [2]int    // 最長連續說話，從第幾天到第幾天
	Talks        [][]YearTalk
	Months       [12]int      // 你每個月幾則
	Tops         [12]int      // 那個月最常聊的是 People 的第幾個，-1 是沒有
	People       []YearPerson // 一對一，兩個人一共說最多的在前面
	Alone        int          // 其中幾則是只有你說的話，沒有算進 People
	Rooms        []YearPerson // 群組，你說最多的在前面
	Busy         int          // 你話最多的一天
	BusyAt       []int64      // 那天你每一則的時間
	Nights       []YearNight
	Latest       int // Nights 裡最晚的，-1 是沒有
	Spree        *YearSpree
	Words        []YearWord
	Before       *Before     // 能公平地跟前一年比才有
	Media        YearMedia   `json:"media,omitempty"`
	Hours        []YearHours `json:"hours,omitempty"` // 前一年和今年各時段比例
	TopicOpens   int         `json:"topicOpens,omitempty"`
	TopicReplied int         `json:"topicReplied,omitempty"`
	Scope        ReviewScope `json:"-"`
	ScopeName    string      `json:"-"`
	ScopeKind    string      `json:"-"`
	All          int         `json:"-"`
	Speakers     int         `json:"-"`
	Rank         int         `json:"-"`
	Talk         []Talker    `json:"-"`
	Channels     []Channel   `json:"-"`
	WordsFair    bool        `json:"-"` // 見 WordsOK
}

// WordsOK 是兩年的話都夠多，可以比較用詞。沒有的話 Words 是空的，不代表沒有新的詞。
func (y *Year) WordsOK() bool { return y.WordsFair }

// Cover 是一個平台的紀錄到哪一天。
type Cover struct {
	Source string
	To     time.Time
}

// YearTalk 是你在某一天跟一個對象說的話。ID、T 和 Start 可以拿去打開那段對話。
type YearTalk struct {
	ID, Person, Name, Channel string
	Room                      bool
	N                         int
	T, End                    int64 // 你那天在這裡的第一則和最後一則
	Start                     string
}

// YearPerson 是這一年的一個對象。
type YearPerson struct {
	ID, Name  string
	Room      bool
	Mine, All int
	T         int64 // 你在這裡話最多那天的第一則
	Start     string
	Months    [12]int // 兩邊一共幾則
}

// YearNight 是一個晚上你最後說的一句。Day 是傍晚那一天，過了半夜也算前一天的晚上。
type YearNight struct {
	Day   int
	After int // 從傍晚 6 點算起第幾分鐘
	Talk  YearTalk
}

type YearWord struct {
	Word string
	N    int // 幾則裡有
	Was  int // 前一年幾則裡有
}

// YearSpree 是這一年最長的一次暢聊。ID 可以拿去打開那段對話。
type YearSpree struct {
	Spree
	ID, Name string
}

// Before 是跟前一年同一段日子比。To 是比到哪一天。
type Before struct {
	To        time.Time
	Now, Then int
}

const (
	lateStart  = 18         // 晚上從幾點算起
	lateEnd    = 6          // 到隔天幾點
	upUntil    = 3          // 幾點以前開始說話算還沒睡，之後才開始的要接著前面的話，不然可能是早起
	upGap      = 2 * 3600e3 // 半夜隔這麼久沒說話，後面的就不算同一個晚上
	chatting   = 3600e3     // 對方在這段時間內說過話，才算「在聊」
	yearSample = 200        // 前一年至少幾則，才拿來比多少
	wordSample = 500        // 兩年都至少幾則，才比用詞
	monthTalk  = 20         // 一個月至少一起說幾則，才說得上最常聊
	seenHead   = 24         // 記下每則開頭幾個字，打開對話時才認得出來
)

func head(s string) string {
	r := []rune(s)
	return strings.Clone(string(r[:min(len(r), seenHead)])) // 複製一份，才不會讓整份紀錄一直留在記憶體
}

// platform 把 Messenger 的三種匯出當成同一個：加密後的對話會換到另一份。
func platform(src string) string { return chat.InfoOf(src).App }

func jan1(y int) time.Time { return time.Date(y, 1, 1, 0, 0, 0, 0, time.Local) }

func yearConvs(lib *chat.Library, skip map[string]bool) []*chat.Conv {
	return usable(lib, Options{SkipPeople: skip})
}

// withinRange 是 [from, to) 在 c.Msgs 的哪一段。
func withinRange(c *chat.Conv, from, to int64) (int, int) {
	at := func(t int64) int {
		i, _ := slices.BinarySearchFunc(c.Msgs, t, func(m chat.Msg, t int64) int { return cmp.Compare(m.T, t) })
		return i
	}
	return at(from), at(to)
}

// MyYears 是你哪幾年說過話和各幾則，新的在前面。skip 是使用者不想用的對象。
func MyYears(lib *chat.Library, skip map[string]bool) (years, counts []int) {
	from, to := SpanOf(lib)
	if to == 0 {
		return nil, nil
	}
	cs := yearConvs(lib, skip)
	for y := time.UnixMilli(to).Year(); y >= time.UnixMilli(from).Year(); y-- {
		n := 0
		for _, c := range cs {
			a, b := withinRange(c, jan1(y).UnixMilli(), jan1(y+1).UnixMilli())
			for i := a; i < b; i++ {
				if c.Msgs[i].Me && c.Msgs[i].Kind == chat.Text {
					n++
				}
			}
		}
		if n > 0 {
			years, counts = append(years, y), append(counts, n)
		}
	}
	return years, counts
}

// mark 是你說的一則。
type mark struct {
	t int64
	c *chat.Conv
	i int
}

func (m mark) talk() YearTalk {
	return YearTalk{ID: threadOf(m.c), Person: m.c.Person, Name: m.c.Name, Channel: m.c.Channel, Room: m.c.Room(), N: 1, T: m.t, End: m.t, Start: head(m.c.Msgs[m.i].Text)}
}

// Review 算出一年的回顧。
func Review(lib *chat.Library, y int, skip map[string]bool) *Year {
	return ReviewScoped(lib, y, skip, ReviewScope{})
}

// ReviewScoped 算出指定範圍一年的回顧。
func ReviewScoped(lib *chat.Library, y int, skip map[string]bool, scope ReviewScope) *Year {
	start, end := jan1(y), jan1(y+1)
	n := end.AddDate(0, 0, -1).YearDay()
	out := &Year{Year: y, Scope: scope, Days: make([]int, n), Talks: make([][]YearTalk, n), Busy: -1, Latest: -1}
	cs := scopeConvs(lib, skip, scope)
	out.ScopeKind, out.ScopeName = describeScope(lib, cs, skip, scope)

	startMs, endMs := start.UnixMilli(), end.UnixMilli()
	w := collectWindow(cs, jan1(y-1).UnixMilli(), startMs, endMs, y-1, y)
	out.Media = w.media
	if w.prevH.N > 0 && w.curH.N > 0 {
		out.Hours = []YearHours{w.prevH, w.curH}
	} else if w.curH.N > 0 {
		out.Hours = []YearHours{w.curH}
	}
	out.Nights, out.Latest = collectNights(w.mine, y, 0)
	mine := w.mine[:w.last]

	month := make([]int, n) // 第幾天是幾月
	for d := range month {
		month[d] = int(start.AddDate(0, 0, d).Month()) - 1
	}
	bounds := make([]int64, n+1) // 每天從哪一刻開始，不能直接除 24 小時，有些地方有日光節約時間
	for d := range bounds {
		bounds[d] = time.Date(y, 1, 1+d, 0, 0, 0, 0, time.Local).UnixMilli()
	}
	dayOf := func(t int64) int {
		d, ok := slices.BinarySearch(bounds, t)
		if !ok {
			d--
		}
		return min(max(d, 0), n-1)
	}
	out.Mine, out.InRooms, out.Alone, out.Active, out.Busy, out.Streak, out.BusyAt = tallyDays(mine, dayOf, out.Days, out.Talks, &out.Months, month)
	out.People, out.Rooms, out.Tops = collectPeople(cs, startMs, endMs, dayOf, out.Talks, month)
	if scope.Person != "" {
		out.All, out.Speakers, out.Rank, out.Talk, out.Channels = collectRoomBreakdown(cs, startMs, endMs, scope)
	}
	out.Spree = collectSpree(cs, startMs, endMs)
	out.TopicOpens, out.TopicReplied = mineTopicsRange(cs, startMs, endMs)
	out.cover(lib, cs, scope, w.before, mine)
	out.words(lib, w.before, mine)
	out.Media.finish(out.Mine)
	return out
}

// cover 看紀錄涵蓋哪幾天，再決定能不能跟前一年比。
func (y *Year) cover(lib *chat.Library, cs []*chat.Conv, scope ReviewScope, before, now []mark) {
	type span struct{ from, to int64 }
	spans := map[string]*span{}
	var all span
	for _, c := range lib.Convs { // 匯出到哪一天是平台的事，跟這段對話算不算無關
		n := len(c.Msgs)
		if n == 0 || lib.Me[c.Source] == "" {
			continue
		}
		if scope.Source != "" && platform(c.Source) != scope.Source {
			continue
		}
		a, b := c.Msgs[0].T, c.Msgs[n-1].T
		s := spans[platform(c.Source)]
		if s == nil {
			s = &span{a, b}
			spans[platform(c.Source)] = s
		}
		s.from, s.to = min(s.from, a), max(s.to, b)
		if scope.Empty() || scope.Source != "" {
			if all.to == 0 || a < all.from {
				all.from = a
			}
			all.to = max(all.to, b)
		}
	}
	if scope.Person != "" {
		for _, c := range cs {
			if len(c.Msgs) == 0 {
				continue
			}
			a, b := c.Msgs[0].T, c.Msgs[len(c.Msgs)-1].T
			if !chat.InfoOf(c.Source).Single {
				if ps := spans[platform(c.Source)]; ps != nil {
					a, b = ps.from, ps.to
				}
			}
			if all.to == 0 || a < all.from {
				all.from = a
			}
			all.to = max(all.to, b)
		}
	}
	start, end := jan1(y.Year), jan1(y.Year+1)
	day := func(ms int64) time.Time { return dayOf(ms) }
	y.From, y.To = start, end.AddDate(0, 0, -1)
	if all.to > 0 {
		if d := day(all.from); d.After(y.From) {
			y.From = d
		}
		if d := day(all.to); d.Before(y.To) {
			y.To = d
		}
	}
	if y.To.Before(y.From) {
		y.From, y.To = start, end.AddDate(0, 0, -1)
	}
	live := map[string]bool{} // 這兩年你說過話的平台
	for _, ms := range [][]mark{before, now} {
		for _, m := range ms {
			live[platform(m.c.Source)] = true
		}
	}
	for _, app := range chat.Apps() {
		src := app.ID
		s := spans[src]
		// 早就沒在用的不用提。LINE 是一個一個聊天匯出，最後一則不代表是哪天匯出的
		if s == nil || !live[src] || app.Single {
			continue
		}
		if to := day(s.to); to.AddDate(0, 0, 7).Before(y.To) {
			y.Short = append(y.Short, Cover{src, to})
		}
	}

	// 每個平台兩年都有同一段日子的紀錄，比起來才公平。最後一天可能只匯出一半，不算
	until := end
	for src := range live {
		s := spans[src]
		if s == nil || chat.InfoOf(src).Single || !day(s.from).AddDate(0, 0, -1).Before(jan1(y.Year-1)) {
			return
		}
		if d := day(s.to); d.Before(until) && d.AddDate(0, 0, 1).Before(end) {
			until = d
		}
	}
	if until.Before(start.AddDate(0, 0, 60)) {
		return
	}
	then := time.Date(y.Year-1, until.Month(), until.Day(), 0, 0, 0, 0, time.Local)
	if until.Equal(end) {
		then = start
	}
	b := &Before{To: until.AddDate(0, 0, -1)}
	for _, m := range before {
		if m.t < then.UnixMilli() {
			b.Then++
		}
	}
	for _, m := range now {
		if m.t < until.UnixMilli() {
			b.Now++
		}
	}
	if b.Then >= yearSample {
		y.Before = b
	}
}

// answered 是說這句話之前，對方不久前也說過話。自己一個人一直傳的不算在聊。
func (m mark) answered() bool {
	for i := m.i - 1; i >= 0 && m.t-m.c.Msgs[i].T <= chatting; i-- {
		if x := &m.c.Msgs[i]; !x.Me && x.Kind != chat.System {
			return true
		}
	}
	return false
}

// words 找出這一年常說、前一年幾乎沒說的詞：照說話的則數算，不到現在的十分之一。
func (y *Year) words(lib *chat.Library, before, now []mark) {
	if len(before) < wordSample || len(now) < wordSample {
		return
	}
	mx := chat.NewMentionIndex(lib)
	names := lib.WordFilter()
	y.WordsFair = true
	type tally struct {
		n, was   int
		who, day map[string]bool
	}
	all, said := map[string]int{}, map[string]bool{}
	fresh := make([]bool, len(now))
	cleanNow := make([]string, len(now))
	for i, m := range now { // 一樣的長句只算一次，見 buildProfile
		s := m.c.Msgs[m.i].Text
		if chat.RuneLen(s) >= chat.LongLine {
			k := chat.SameLine(m.c, s)
			if said[k] {
				continue
			}
			said[k] = true
		}
		fresh[i] = true
		clean := mx.Strip(m.c, &m.c.Msgs[m.i])
		cleanNow[i] = clean
		for g := range grams(clean) {
			all[g]++
		}
	}
	// 夠常說，而且照這個頻率前一年本來應該會出現好幾次，才能說是新的
	least := max(8, len(now)/2000, (5*len(now)+len(before)-1)/len(before))
	maybe := map[string]*tally{}
	for g, n := range all {
		if n >= least {
			maybe[g] = &tally{n: n, who: map[string]bool{}, day: map[string]bool{}}
		}
	}
	all = nil
	for _, m := range before {
		for g := range grams(mx.Strip(m.c, &m.c.Msgs[m.i])) {
			if x := maybe[g]; x != nil {
				x.was++
			}
		}
	}
	for g, x := range maybe {
		if x.was*len(now)*10 > x.n*len(before) {
			delete(maybe, g)
		}
	}
	for i, m := range now {
		if !fresh[i] {
			continue
		}
		var on string
		for g := range grams(cleanNow[i]) {
			if x := maybe[g]; x != nil {
				if on == "" {
					on = time.UnixMilli(m.t).Format(time.DateOnly)
				}
				x.who[m.c.Person], x.day[on] = true, true
			}
		}
	}
	needWho := max(1, min(3, len(y.People)+len(y.Rooms)))
	for _, p := range pickPhrases(langOf(lib), func(add func(string, int, float64, Phrase)) {
		for g, x := range maybe {
			if len(x.who) >= needWho && len(x.day) >= 5 && !names.Private(g) {
				add(g, x.n, float64(x.n), Phrase{Word: g, Me: float64(x.n), Others: float64(x.was)})
			}
		}
	}, 40) {
		if len(y.Words) == 8 || len(y.Words) > 0 && int(p.Me)*10 < y.Words[0].N { // 跟第一名差太多的，稱不上常掛在嘴邊
			break
		}
		if slices.ContainsFunc(y.Words, func(w YearWord) bool { return overlap(w.Word, p.Word) || overlap(p.Word, w.Word) }) {
			continue // 「超級巨」後面常接「開會」，就會多出「級巨開會」
		}
		y.Words = append(y.Words, YearWord{p.Word, int(p.Me), int(p.Others)})
	}
}

// overlap 是 b 的開頭接著 a 的結尾，兩個字以上。這種通常是同一句話切出來的碎片。
func overlap(a, b string) bool {
	x, y := []rune(a), []rune(b)
	for n := 2; n <= min(len(x), len(y)); n++ {
		if slices.Equal(x[len(x)-n:], y[:n]) {
			return true
		}
	}
	return false
}
