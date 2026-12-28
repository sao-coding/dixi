package tone

import (
	"cmp"
	"context"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"dixi/internal/chat"

	"golang.org/x/text/unicode/norm"
	"golang.org/x/text/width"
)

// 在原始紀錄裡找訊息，和翻整段對話。每次都直接掃記憶體裡的紀錄，不另外存索引，也不留搜尋紀錄。

// 誰說的。
const (
	ByAll = iota
	ByMe
	ByThem
)

// 在哪種對話裡。空的是全部。
const (
	InSolo   = "solo"
	InGroup  = "group"
	InServer = "server" // Discord 伺服器的頻道
)

// Query 是要找什麼。除了 Text，空的都是不限。
type Query struct {
	Text     string
	By       int
	Kind     string
	Where    string // 只找一段對話（Thread.ID），或 Discord 的整個伺服器（Conv.Person）
	Source   string
	From, To int64 // 毫秒，包含 From，不包含 To
	Private  bool  // 標成私密的也找
}

// Hit 是找到的一則，記的是位置。同一秒的好幾則照紀錄裡的順序排。
type Hit struct {
	T       int64
	conv, i int32
}

func (a Hit) compare(b Hit) int {
	if a.T != b.T {
		return cmp.Compare(a.T, b.T)
	}
	return cmp.Or(cmp.Compare(a.conv, b.conv), cmp.Compare(a.i, b.i))
}

// Found 是找到的全部，由舊到新。
type Found struct {
	Hits    []Hit
	Private int // 標成私密、所以沒有找的對象有幾個
	lib     *chat.Library
}

// Said 是紀錄裡的一則，要顯示時才組出來。
type Said struct {
	Me      bool
	T       int64
	Who     string // 誰說的
	Text    string
	What    string // 不是文字的是什麼，例如「照片」
	Skipped bool   // 這一則沒有算進統計。整段都不算的看 Thread 的 Private 和 Off
	Source  string
	Lone    bool // 這一則不知道別人說了什麼，見 Msg.Lone
	conv    *chat.Conv
}

// Gist 是拿這一則去找同一種訊息時要用的字。
func (m Said) Gist() string { return chat.Gist(m.conv, m.Text) }

// Thread 是一段對話：一個人或群組所有帳號的紀錄接在一起，或 Discord 的一個頻道。
type Thread struct {
	ID, Person, Name string
	Kind             string
	Channel, Folder  string
	Type             string // Discord 的頻道類型
	Sources          []string
	Members          int
	Private, Off     bool // 整段都沒有算進統計的原因
	N                int  // 幾則
	Mine, Theirs     int  // 總則數（你／對方）
	Alone            int  // 其中幾則只有你說的話，不知道對方說了什麼
	Last             int64
	LastBy           map[string][2]int64 // 每個平台最新一則的時間：[0] 是你說的，[1] 是別人說的
	lib              *chat.Library
	refs             []Hit // Open 才有
}

// threadOf 是這個紀錄屬於哪段對話。
func threadOf(c *chat.Conv) string {
	if c.Server() {
		return c.ID
	}
	return c.Person
}

func kindOf(c *chat.Conv) string {
	switch {
	case c.Server():
		return InServer
	case c.Group:
		return InGroup
	}
	return InSolo
}

// ---------- 比對 ----------

// fold 把一個字換成比對用的樣子：不管大小寫和全形半形。-1 是不用比的，像空白、換行和看不見的字。
func fold(r rune) rune {
	switch {
	case r < utf8.RuneSelf:
		if r <= ' ' {
			return -1
		}
		if 'A' <= r && r <= 'Z' {
			r += 'a' - 'A'
		}
		return r
	case r >= 0x3040 && r < 0xa000: // 中文、假名，佔大多數，不用再查表
		return r
	case r == 0x200b || r == 0x200d || r == 0xfe0e || r == 0xfe0f || r == 0xfeff || unicode.IsSpace(r):
		return -1
	case r >= 0xff00 && r <= 0xffef:
		if f := width.LookupRune(r).Folded(); f != 0 {
			r = f
		}
		if r == ' ' {
			return -1
		}
	}
	return unicode.ToLower(r)
}

func foldAll(buf []rune, s string) []rune {
	buf = buf[:0]
	for _, r := range s {
		if r = fold(r); r >= 0 {
			buf = append(buf, r)
		}
	}
	return buf
}

func index(s, q []rune) int {
	for i := 0; i+len(q) <= len(s); i++ {
		if s[i] == q[0] && slices.Equal(s[i:i+len(q)], q) {
			return i
		}
	}
	return -1
}

// Finder 是準備好的搜尋字，拿來標出符合的地方。
type Finder struct{ q []rune }

func NewFinder(text string) Finder { return Finder{foldAll(nil, norm.NFC.String(text))} }

// Empty 是沒有打字，或只打了空白。
func (f Finder) Empty() bool { return len(f.q) == 0 }

// Span 是一段字，On 是符合的。
type Span struct {
	Text string
	On   bool
}

// ranges 是每個符合的地方在 s 的哪裡，用位元組算。
func (f Finder) ranges(s string) (out [][2]int) {
	if f.Empty() {
		return nil
	}
	var rs []rune
	var at []int // 每個字在 s 的哪裡
	for i, r := range s {
		if r = fold(r); r >= 0 {
			rs, at = append(rs, r), append(at, i)
		}
	}
	for from := 0; ; {
		k := index(rs[from:], f.q)
		if k < 0 {
			return out
		}
		a, last := at[from+k], at[from+k+len(f.q)-1]
		_, n := utf8.DecodeRuneInString(s[last:])
		b := last + n
		for joined := false; b < len(s); { // 一個表情可能是好幾個字組成的，不要從中間切開
			r, n := utf8.DecodeRuneInString(s[b:])
			if !joined && r != 0xfe0f && r != 0x200d && (r < 0x1f3fb || r > 0x1f3ff) && !unicode.Is(unicode.Mn, r) {
				break
			}
			joined = r == 0x200d
			b += n
		}
		if n := len(out); n > 0 && a <= out[n-1][1] {
			out[n-1][1] = max(b, out[n-1][1])
		} else {
			out = append(out, [2]int{a, b})
		}
		from += k + len(f.q)
	}
}

// Mark 把整段話切成符合和不符合的。
func (f Finder) Mark(s string) []Span { return cut(s, f.ranges(s), 0, len(s)) }

func cut(s string, on [][2]int, from, to int) (out []Span) {
	for _, r := range on {
		a, b := max(r[0], from), min(r[1], to)
		if a >= b {
			continue
		}
		if a > from {
			out = append(out, Span{Text: s[from:a]})
		}
		out = append(out, Span{Text: s[a:b], On: true})
		from = b
	}
	if from < to {
		out = append(out, Span{Text: s[from:to]})
	}
	return out
}

func runeWidth(r rune) int {
	if r < 0x1100 {
		return 1
	}
	return 2
}

func wide(s string) (n int) {
	for _, r := range s {
		n += runeWidth(r)
	}
	return n
}

// Snippet 是列表上的樣子：換行變成空白，太長就以第一個符合的地方為中心切短。room 是放得下多寬，中文一個字算 2。
func (f Finder) Snippet(s string, room int) []Span {
	s = strings.Join(strings.Fields(s), " ")
	on := f.ranges(s)
	if wide(s) <= room {
		return cut(s, on, 0, len(s))
	}
	a, b := 0, 0
	if len(on) > 0 {
		a, b = on[0][0], on[0][1]
	}
	left := max(0, room-wide(s[a:b])-4) // 留給兩邊的 …
	before, after := wide(s[:a]), wide(s[b:])
	pre := min(before, max(left/2, left-after))
	post := left - pre
	from, to := a, b
	for from > 0 {
		r, n := utf8.DecodeLastRuneInString(s[:from])
		if pre -= runeWidth(r); pre < 0 {
			break
		}
		from -= n
	}
	for to < len(s) {
		r, n := utf8.DecodeRuneInString(s[to:])
		if post -= runeWidth(r); post < 0 {
			break
		}
		to += n
	}
	out := cut(s, on, from, to)
	if from > 0 {
		out = append([]Span{{Text: "…"}}, out...)
	}
	if to < len(s) {
		out = append(out, Span{Text: "…"})
	}
	return out
}

// ---------- 找 ----------

// allows 是這份紀錄要不要找。
func (q *Query) allows(c *chat.Conv) bool {
	return (q.Private || c.Relation != chat.Private) && (q.Kind == "" || q.Kind == kindOf(c)) && (q.Source == "" || q.Source == c.Source) &&
		(q.Where == "" || q.Where == threadOf(c) || q.Where == c.Person)
}

// scan 找一份紀錄，符合的位置加到 out。
func (q *Query) scan(c *chat.Conv, conv int32, key []rune, buf *[]rune, out []Hit) []Hit {
	lo, hi := 0, len(c.Msgs)
	if q.From != 0 {
		lo, _ = slices.BinarySearchFunc(c.Msgs, q.From, func(m chat.Msg, t int64) int { return cmp.Compare(m.T, t) })
	}
	if q.To != 0 {
		hi, _ = slices.BinarySearchFunc(c.Msgs, q.To, func(m chat.Msg, t int64) int { return cmp.Compare(m.T, t) })
	}
	for i := lo; i < hi; i++ {
		m := &c.Msgs[i]
		if m.Text == "" || q.By == ByMe && !m.Me || q.By == ByThem && m.Me {
			continue
		}
		if *buf = foldAll(*buf, m.Text); index(*buf, key) >= 0 {
			out = append(out, Hit{m.T, conv, int32(i)})
		}
	}
	return out
}

// Hunt 找出所有符合的訊息，連不算進統計的都找。ctx 取消就馬上停。
func Hunt(lib *chat.Library, ctx context.Context, q Query) (Found, error) {
	f := Found{lib: lib}
	hidden := map[string]bool{}
	var todo []int
	for i, c := range lib.Convs {
		if !q.Private && c.Relation == chat.Private {
			hidden[c.Person] = true
		} else if q.allows(c) {
			todo = append(todo, i)
		}
	}
	f.Private = len(hidden)
	key := NewFinder(q.Text).q
	if len(key) == 0 {
		return f, ctx.Err()
	}
	slices.SortFunc(todo, func(a, b int) int { return cmp.Compare(len(lib.Convs[b].Msgs), len(lib.Convs[a].Msgs)) }) // 長的先做，才會一起做完
	parts := make([][]Hit, min(max(runtime.NumCPU()-1, 1), 8))
	var next atomic.Int32
	var wg sync.WaitGroup
	for w := range parts {
		wg.Go(func() {
			var buf []rune
			for ctx.Err() == nil {
				n := int(next.Add(1)) - 1
				if n >= len(todo) {
					break
				}
				parts[w] = q.scan(lib.Convs[todo[n]], int32(todo[n]), key, &buf, parts[w])
			}
			if ctx.Err() == nil {
				slices.SortFunc(parts[w], Hit.compare)
			}
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return Found{}, err
	}
	f.Hits = merge(parts)
	return f, nil
}

// merge 把排好的幾份合成一份。
func merge(parts [][]Hit) []Hit {
	for len(parts) > 1 {
		next := make([][]Hit, (len(parts)+1)/2)
		var wg sync.WaitGroup
		for i := range next {
			if i*2+1 == len(parts) {
				next[i] = parts[i*2]
				continue
			}
			wg.Go(func() {
				a, b := parts[i*2], parts[i*2+1]
				out := make([]Hit, 0, len(a)+len(b))
				for len(a) > 0 && len(b) > 0 {
					if a[0].compare(b[0]) <= 0 {
						out, a = append(out, a[0]), a[1:]
					} else {
						out, b = append(out, b[0]), b[1:]
					}
				}
				next[i] = append(append(out, a...), b...)
			})
		}
		wg.Wait()
		parts = next
	}
	return parts[0]
}

// ---------- 顯示 ----------

func saidOf(lib *chat.Library, h Hit) Said {
	c := lib.Convs[h.conv]
	m := c.Msgs[h.i]
	s := Said{Me: m.Me, T: m.T, Who: c.Nick(m.Who), Text: m.Text, Source: c.Source, conv: c, Skipped: m.Kind == chat.System, Lone: c.OnlyMe}
	if m.Kind == chat.Media || m.Pic != chat.NoPic {
		s.What = map[chat.Pic]string{chat.Sticker: "貼圖", chat.Photo: "照片", chat.Video: "影片", chat.Gif: "GIF", chat.Audio: "語音訊息", chat.Link: "連結", chat.Call: "通話", chat.File: "檔案"}[m.Pic]
		if s.What == "" {
			s.What = "圖片、貼圖或連結"
		}
	}
	return s
}

// Said 是第 i 個結果的內容。
func (f *Found) Said(i int) Said { return saidOf(f.lib, f.Hits[i]) }

// Place 是一則訊息排在結果的第幾個。找不到是 -1。
func (f *Found) Place(h Hit) int {
	if i, ok := slices.BinarySearchFunc(f.Hits, h, Hit.compare); ok {
		return i
	}
	return -1
}

// At 是第 i 個結果在哪段對話裡。
func (f *Found) At(i int) Thread { return asThread(f.lib.Convs[f.Hits[i].conv]) }

func asThread(c *chat.Conv) Thread {
	return Thread{ID: threadOf(c), Person: c.Person, Name: c.Name, Kind: kindOf(c), Channel: c.Channel, Folder: c.Folder, Type: c.Type, Sources: []string{c.Source},
		Members: len(c.People), Private: c.Relation == chat.Private, Off: c.Off}
}

// Threads 列出所有對話，話多的在前面。
func Threads(lib *chat.Library) []Thread {
	at := map[string]int{}
	var out []Thread
	for _, c := range lib.Convs {
		id := threadOf(c)
		i, ok := at[id]
		if !ok {
			i = len(out)
			at[id] = i
			out = append(out, asThread(c))
		}
		t := &out[i]
		t.Private = t.Private || c.Relation == chat.Private
		if t.N += len(c.Msgs); c.OnlyMe {
			t.Alone += len(c.Msgs)
		}
		for _, m := range c.Msgs {
			if m.Me {
				t.Mine++
			} else {
				t.Theirs++
			}
		}
		t.Members = max(t.Members, len(c.People))
		if len(c.Msgs) > 0 {
			t.Last = max(t.Last, c.Msgs[len(c.Msgs)-1].T)
		}
		if t.LastBy == nil {
			t.LastBy = map[string][2]int64{}
		}
		last := t.LastBy[c.Source]
		for _, m := range c.Msgs {
			k := 1
			if m.Me {
				k = 0
			}
			last[k] = max(last[k], m.T)
		}
		t.LastBy[c.Source] = last
		if !slices.Contains(t.Sources, c.Source) {
			t.Sources = append(t.Sources, c.Source)
		}
	}
	slices.SortStableFunc(out, func(a, b Thread) int { return cmp.Compare(b.N, a.N) })
	return out
}

// OpenThread 打開一整段對話。id 是 Thread.ID、Conv.ID 或 Conv.Person；給的是 Discord 整個伺服器時，挑 t 那時候在講話的頻道。找不到就是 nil。
func OpenThread(lib *chat.Library, id string, t int64) *Thread {
	var in []int
	for i, c := range lib.Convs {
		if len(c.Msgs) > 0 && (threadOf(c) == id || c.ID == id || c.Person == id) {
			in = append(in, i)
		}
	}
	if len(in) == 0 {
		return nil
	}
	if t == 0 {
		t = math.MaxInt64
	}
	best, near := in[0], int64(math.MaxInt64)
	for _, i := range in {
		ms := lib.Convs[i].Msgs
		k, _ := slices.BinarySearchFunc(ms, t, func(m chat.Msg, t int64) int { return cmp.Compare(m.T, t) })
		for _, m := range ms[max(0, k-1):min(len(ms), k+1)] {
			if d := max(m.T-t, t-m.T); d < near {
				best, near = i, d
			}
		}
	}
	key := threadOf(lib.Convs[best]) // 合併過的人，所有帳號接在一起
	var th *Thread
	for i, c := range lib.Convs {
		if threadOf(c) != key {
			continue
		}
		if th == nil {
			x := asThread(c)
			th = &x
			th.lib = lib
		}
		th.Members = max(th.Members, len(c.People))
		if len(c.Msgs) > 0 && !slices.Contains(th.Sources, c.Source) {
			th.Sources = append(th.Sources, c.Source)
		}
		if c.OnlyMe {
			th.Alone += len(c.Msgs)
		}
		th.refs = slices.Grow(th.refs, len(c.Msgs))
		for j := range c.Msgs {
			th.refs = append(th.refs, Hit{c.Msgs[j].T, int32(i), int32(j)})
		}
	}
	if !slices.IsSortedFunc(th.refs, Hit.compare) {
		slices.SortFunc(th.refs, Hit.compare)
	}
	th.N, th.Last = len(th.refs), th.refs[len(th.refs)-1].T
	return th
}

// Said 是這段對話的第 i 則。
func (th *Thread) Said(i int) Said { return saidOf(th.lib, th.refs[i]) }

// Hit 是這段對話第 i 則的位置，拿來跟搜尋結果對照。
func (th *Thread) Hit(i int) Hit { return th.refs[i] }

// Place 是一個結果在這段對話的第幾則。找不到是 -1。
func (th *Thread) Place(h Hit) int {
	if i, ok := slices.BinarySearchFunc(th.refs, h, Hit.compare); ok {
		return i
	}
	return -1
}

// Near 是最接近那個時間的一則，一樣近就選先說的。0 是最後一則。
// 同一秒常常有好幾則，LINE 還只記到分鐘，所以可以再給那一則開頭的字，分得出是哪一則。
func (th *Thread) Near(t int64, start string) int {
	if t == 0 {
		return len(th.refs) - 1
	}
	i, _ := slices.BinarySearchFunc(th.refs, t, func(h Hit, t int64) int { return cmp.Compare(h.T, t) })
	if i == len(th.refs) || i > 0 && t-th.refs[i-1].T <= th.refs[i].T-t {
		i--
		for i > 0 && th.refs[i-1].T == th.refs[i].T {
			i--
		}
	}
	for j := i; start != "" && j < len(th.refs) && th.refs[j].T == th.refs[i].T; j++ {
		if strings.HasPrefix(th.Said(j).Text, start) {
			return j
		}
	}
	return i
}

// Marks 是這段對話裡符合的是第幾則，由舊到新。條件跟搜尋時一樣，但一定只找這一段。
func (th *Thread) Marks(ctx context.Context, q Query) ([]int, error) {
	q.Where, q.Private = th.ID, true
	f, err := Hunt(th.lib, ctx, q)
	if err != nil {
		return nil, err
	}
	out := make([]int, 0, len(f.Hits))
	for _, h := range f.Hits {
		if i := th.Place(h); i >= 0 {
			out = append(out, i)
		}
	}
	return out, nil
}

// SpanOf 是紀錄從什麼時候到什麼時候。
func SpanOf(lib *chat.Library) (from, to int64) {
	for _, c := range lib.Convs {
		if n := len(c.Msgs); n > 0 {
			if a := c.Msgs[0].T; from == 0 || a < from {
				from = a
			}
			to = max(to, c.Msgs[n-1].T)
		}
	}
	return from, to
}

// Years 是哪幾年有紀錄，新的在前面。
func Years(lib *chat.Library) (out []int) {
	from, to := SpanOf(lib)
	if to == 0 {
		return nil
	}
	for y := time.UnixMilli(to).Year(); y >= time.UnixMilli(from).Year(); y-- {
		out = append(out, y)
	}
	return out
}
