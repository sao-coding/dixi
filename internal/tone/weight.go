package tone

// 做人格時每一年算多少。人會變，舊的對話輕一點，但不整年砍掉：
// 每一年有四個檔位，再看那年資料夠不夠，算出它占幾成；一年裡面不讓某一個平台或某一個人蓋過全部。

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"time"

	"dixi/internal/chat"
	"dixi/internal/lang"
)

// Level 是某一年算多少。
type Level int

const (
	LevelNone   Level = iota // 不採用
	LevelLittle              // 少
	LevelMid                 // 中
	LevelCore                // 核心
)

var levelFactor = [...]float64{0, 0.25, 0.6, 1}
var levelName = [...]string{"不採用", "少", "中", "核心"}

func (l Level) Factor() float64 { return levelFactor[min(max(l, 0), LevelCore)] }
func (l Level) String() string  { return levelName[min(max(l, 0), LevelCore)] }

// ParseLevel 讀「核心、中、少、不採用」（「不用」也算）。
func ParseLevel(s string) (Level, bool) {
	if s == "不用" {
		return LevelNone, true
	}
	i := slices.Index(levelName[:], s)
	return Level(i), i >= 0
}

const (
	CapPersonYear = 150  // 一年裡每個對象最多幾輪
	CapPerson     = 400  // 同一個對象全部年份加起來最多幾輪，超過時留近的
	FullYear      = 400  // 一年有這麼多輪，資料就算夠
	MinYear       = 30   // 一年不到這麼多輪，不算
	FullPlatform  = 300  // 一年裡每個平台最多用這麼多輪的份量
	MinTurns      = 1500 // 因為年紀而不採用之後，至少要剩這麼多輪
	FewTurns      = 1000 // 用到的輪數比這少，畫面提醒
)

// YearPart 是某一年的樣子。
type YearPart struct {
	Year      int      `json:"year"`
	Turns     int      `json:"turns"` // 抽樣後有幾輪；不採用的年份是「要用的話會有幾輪」
	Level     Level    `json:"level"`
	Suggested Level    `json:"suggested"`       // 使用者什麼都沒改時的檔位
	Share     float64  `json:"share"`           // 占幾成，0 到 1
	Age       int      `json:"age"`             // 那年幾歲，沒填出生年是 -1
	Top       []string `json:"top,omitempty"`   // 那年最常用的 emoji、顏文字、笑法
	Trait     string   `json:"trait,omitempty"` // 字數，加上跟最近一年差最多的一點
}

// Thin 是這年資料太少，不算。
func (y YearPart) Thin() bool { return y.Turns < MinYear }

// Shares 算每一年占幾成，加起來是 1。畫面改檔位時也用它先把長條調好。
func Shares(years []YearPart) []float64 {
	out, sum := make([]float64, len(years)), 0.0
	for i, y := range years {
		if !y.Thin() {
			out[i] = y.Level.Factor() * min(1, float64(y.Turns)/FullYear)
			sum += out[i]
		}
	}
	if sum == 0 { // 每一年都太少：有多少算多少，不然什麼都沒有
		for i, y := range years {
			out[i] = y.Level.Factor() * float64(y.Turns)
			sum += out[i]
		}
	}
	for i := range out {
		if sum > 0 {
			out[i] /= sum
		}
	}
	return out
}

func yearOf(t int64) int { return time.UnixMilli(t).Year() }

// spoke 收集你說過話的輪次，一個對象一組，照時間排。猜題用的對話不算。
func spoke(convs [][]*chat.Conv, groups []*chat.Conv) (out [][]turn) {
	at := map[string]int{}
	add := func(c *chat.Conv) {
		i, ok := at[c.Person]
		if !ok {
			i = len(out)
			at[c.Person] = i
			out = append(out, nil)
		}
		for _, t := range turnsOf(c) {
			if t.me && !isTest(t.session) && slices.ContainsFunc(t.msgs, func(m chat.Msg) bool { return m.Kind == chat.Text }) {
				out[i] = append(out[i], t)
			}
		}
	}
	for _, cs := range convs {
		for _, c := range cs {
			add(c)
		}
	}
	for _, c := range groups {
		add(c)
	}
	for _, ts := range out {
		slices.SortStableFunc(ts, byTime)
	}
	return out
}

func byTime(a, b turn) int { return cmp.Compare(a.msgs[0].T, b.msgs[0].T) }

// even 在照時間排好的裡面均勻取 n 個。
func even(ts []turn, n int) []turn {
	if len(ts) <= n {
		return ts
	}
	out := make([]turn, n)
	for i := range out {
		out[i] = ts[(2*i+1)*len(ts)/(2*n)]
	}
	return out
}

// sampled 是一個對象抽樣後的輪次：每年最多 CapPersonYear，全部加起來最多 CapPerson，近的年份先拿。
// ts 要照時間排好。levels 是 nil 就每一年都要，也沒有總上限。
func sampled(ts []turn, levels map[int]Level) (out []turn) {
	left := CapPerson
	for end := len(ts); end > 0; {
		y := yearOf(ts[end-1].msgs[0].T)
		from := end - 1
		for from > 0 && yearOf(ts[from-1].msgs[0].T) == y {
			from--
		}
		if levels == nil {
			out = append(out, even(ts[from:end], CapPersonYear)...)
		} else if levels[y] > LevelNone && left > 0 {
			got := even(ts[from:end], min(CapPersonYear, left))
			out, left = append(out, got...), left-len(got)
		}
		end = from
	}
	return out
}

// weigh 算每一輪的份量：先分給年份，年份裡分給平台（每個平台最多算 FullPlatform 輪），平台裡平分。全部加起來是 1。
func weigh(ts []turn, levels map[int]Level) []float64 {
	type at struct {
		y int
		p string
	}
	keys := make([]at, len(ts))
	n, total := map[at]int{}, map[int]int{}
	for i, t := range ts {
		keys[i] = at{yearOf(t.msgs[0].T), appOf(t.conv.Source)}
		n[keys[i]]++
		total[keys[i].y]++
	}
	var years []YearPart
	for y, k := range total {
		years = append(years, YearPart{Year: y, Turns: k, Level: levels[y]})
	}
	slices.SortFunc(years, func(a, b YearPart) int { return a.Year - b.Year })
	share, full := map[int]float64{}, map[int]float64{}
	for i, s := range Shares(years) {
		share[years[i].Year] = s
	}
	for k, c := range n {
		full[k.y] += float64(min(c, FullPlatform))
	}
	out := make([]float64, len(ts))
	for i, k := range keys {
		out[i] = share[k.y] * float64(min(n[k], FullPlatform)) / full[k.y] / float64(n[k])
	}
	return out
}

func appOf(source string) string { return cmp.Or(chat.InfoOf(source).App, source) }

// voiced 是拿來算你平常口氣的對話：不平常的對象和訊息都先拿掉，見 Skip。
func voiced(lib *chat.Library, o Options) ([][]*chat.Conv, []*chat.Conv) {
	var groups []*chat.Conv
	for _, c := range lib.Convs {
		if c.Aside {
			groups = append(groups, c)
		}
	}
	skip := NewSkip(lib, o)
	return byPerson(skip.voice("", usable(lib, o))), skip.Clean(groups)
}

// plan 是這次每一年怎麼算。
type plan struct {
	years  []YearPart
	levels map[int]Level
	note   string
	since  int64 // 最早採用的那一年從哪天起
	lp     *lang.Pack
}

// planOf 決定每一年的檔位。最近的兩年是核心，第三、四年是中，更早是少；
// 填了出生年，學生時期再往下調；使用者自己改過的年份照使用者的。
func planOf(lib *chat.Library, o Options) *plan {
	convs, groups := voiced(lib, o)
	people := spoke(convs, groups)
	end := until(lib)
	oldest := int64(0)
	for _, c := range lib.Convs {
		if len(c.Msgs) > 0 && (oldest == 0 || c.Msgs[0].T < oldest) {
			oldest = c.Msgs[0].T
		}
	}
	raw := map[int]int{}
	for _, ts := range people {
		for _, t := range ts {
			raw[yearOf(t.msgs[0].T)]++
		}
	}
	// 你有說過話的年份。只有猜題用的對話、或全是跟特別對象的年份也要算在內，只是沒有輪數。
	seen := map[int]bool{}
	for _, c := range lib.Convs {
		if c.Aside || c.Relation != chat.Private && !c.Off && !o.SkipPeople[c.Person] && lib.Me[c.Source] != "" {
			for _, m := range c.Msgs {
				if m.Me && m.Kind == chat.Text {
					seen[yearOf(m.T)] = true
				}
			}
		}
	}
	ys := slices.Sorted(maps.Keys(seen))

	now := o.Now
	if now.IsZero() {
		now = time.Now()
	}
	age := -1
	if o.Birth > 0 {
		age = now.Year() - o.Birth
	}
	teen := func(y int) bool { return age >= 20 && y-o.Birth <= 18 }
	// back 是那一年的年中離匯出日幾年
	back := func(y int) float64 {
		return float64(end-time.Date(y, 7, 1, 0, 0, 0, 0, time.Local).UnixMilli()) / float64(year)
	}
	base := func(y int) Level {
		l := LevelLittle
		if b := back(y); b < 2 {
			l = LevelCore
		} else if b < 4 {
			l = LevelMid
		}
		if age >= 23 && y-o.Birth >= 19 && y-o.Birth <= 22 && l > LevelLittle {
			l--
		}
		if teen(y) {
			l = LevelNone
		}
		return l
	}

	// count 是照這組檔位，每一年會用到幾輪。
	count := func(levels map[int]Level) (map[int]int, int) {
		n, sum := map[int]int{}, 0
		for _, ts := range people {
			for _, t := range sampled(ts, levels) {
				n[yearOf(t.msgs[0].T)]++
				sum++
			}
		}
		return n, sum
	}
	// settle 套上使用者改過的，不夠時從最近的年份往回補回「少」。
	settle := func(cut int, manual map[int]Level) (map[int]Level, bool) {
		levels, held := map[int]Level{}, []int{}
		for _, y := range ys {
			l, cutOff := base(y), cut > 0 && cut < AllYears && back(y) >= float64(cut)
			if cutOff {
				l = LevelNone
			}
			if m, ok := manual[y]; ok {
				l = m
			} else if l == LevelNone {
				held = append(held, y)
			}
			levels[y] = l
		}
		// enough 是採用的年份夠不夠用。選過「最近幾年」的照他的意思，真的太少才往前拿。
		enough := func() bool {
			if cut > 0 && cut < AllYears && age < 20 {
				n := 0
				for y, l := range levels {
					if l > LevelNone {
						n += raw[y]
					}
				}
				return n >= Enough
			}
			_, sum := count(levels)
			return sum >= MinTurns
		}
		added := false
		for i := len(held) - 1; i >= 0; i-- {
			if enough() {
				break
			}
			levels[held[i]], added = LevelLittle, true
		}
		return levels, added
	}

	// 紀錄大多是 18 歲以前的話，最近有資料的兩年還是要當主力
	young, all := 0, 0
	var from, to int
	for _, y := range ys {
		all += raw[y]
		if teen(y) {
			if young == 0 {
				from = y
			}
			young, to = young+raw[y], y
		}
	}
	mostly := all > 0 && young*10 > all*7
	lift := func(levels map[int]Level, manual map[int]Level) {
		for i, want := range []Level{LevelCore, LevelMid} {
			if j := len(ys) - 1 - i; mostly && j >= 0 {
				if _, ok := manual[ys[j]]; !ok {
					levels[ys[j]] = max(levels[ys[j]], want)
				}
			}
		}
	}
	suggested, _ := settle(0, nil)
	lift(suggested, nil)
	levels, _ := settle(o.Years, o.Levels)
	lift(levels, o.Levels)

	p := &plan{levels: levels, since: oldest, lp: langOf(lib)}
	if mostly {
		span := fmt.Sprintf("%d 年", to)
		if from != to {
			span = fmt.Sprintf("%d 到 %d 年", from, to)
		}
		p.note = "你的紀錄大多是 " + span + "的，做出來的口吻會比較像那時候的你。"
	}
	used, _ := count(levels)
	every, _ := count(nil)
	first := 0
	for _, y := range ys {
		x := YearPart{Year: y, Level: levels[y], Suggested: suggested[y], Turns: used[y], Age: -1}
		if x.Level == LevelNone {
			x.Turns = every[y]
		} else if first == 0 {
			first = y
		}
		if o.Birth > 0 {
			x.Age = y - o.Birth
		}
		p.years = append(p.years, x)
	}
	for i, s := range Shares(p.years) {
		p.years[i].Share = s
	}
	if first > 0 {
		p.since = max(oldest, time.Date(first, 1, 1, 0, 0, 0, 0, time.Local).UnixMilli())
	}
	if first == 0 && len(ys) > 0 { // 全部不採用
		p.since = math.MaxInt64
	}
	portraits(p.lp, p.years, people)
	return p
}

// ---------- 加權的統計 ----------

type weighted struct {
	v int
	w float64
}

// middle 是加權的分位數：從小排到大累加份量，超過 q 成的那一個。
func middle(a []weighted, q float64) int {
	if len(a) == 0 {
		return 0
	}
	slices.SortFunc(a, func(x, y weighted) int { return x.v - y.v })
	sum := 0.0
	for _, x := range a {
		sum += x.w
	}
	run := 0.0
	for _, x := range a {
		if run += x.w; run > q*sum*(1+1e-9) {
			return x.v
		}
	}
	return a[len(a)-1].v
}

// wrates 是加權版的 rates。
func wrates(lp *lang.Pack, ms []string, ws []float64) []float64 {
	out, sum := make([]float64, len(lp.Features)), 0.0
	const part = 2000
	parts := make([][]float64, (len(ms)+part-1)/part)
	parallel(len(parts), func(k int) {
		n := make([]float64, len(out))
		for j := k * part; j < min(len(ms), (k+1)*part); j++ {
			end := lp.Tail(ms[j])
			for i, f := range lp.Features {
				if f.End != "" && f.End == end || f.End == "" && f.Hit(ms[j]) {
					n[i] += ws[j]
				}
			}
		}
		parts[k] = n
	})
	for _, n := range parts { // 照順序加，結果每次一樣
		for i := range n {
			out[i] += n[i]
		}
	}
	for _, w := range ws {
		sum += w
	}
	for i := range out {
		if sum > 0 {
			out[i] = out[i] / sum * 100
		}
	}
	return out
}
