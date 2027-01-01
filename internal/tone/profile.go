// Package tone 從聊天紀錄算出一個人怎麼說話：語氣、習慣、時段、年度和月份回顧，再挑出對話範例。
// 全部在本機計算，不連網，也不碰 AI（給 AI 的文字在 voice）。
package tone

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"dixi/internal/chat"
	"dixi/internal/lang"
)

// Rate 是「每 100 則訊息有幾則這樣」，Me 是你，Others 是你的聊天對象平均。
type Rate struct {
	ID     string  `json:"id,omitempty"` // 固定代號，比對認它
	Name   string  `json:"name"`
	Me     float64 `json:"me"`
	Others float64 `json:"others"`
}

type Phrase struct {
	Word   string  `json:"word"`
	Me     float64 `json:"me"` // 每 1000 則
	Others float64 `json:"others"`
}

type Profile struct {
	Mine        int         `json:"mine"`   // 統計了我的幾則訊息
	People      int         `json:"people"` // 和幾個人比較
	Len, LenOth int         // 一則訊息字數的中位數
	Len90       int         // 九成訊息不超過幾個字
	Burst       float64     `json:"burst"` // 一次連發兩則以上的百分比
	Laugh       int         `json:"laugh"` // 「哈」通常幾個
	Rates       []Rate      `json:"rates"`
	Emoji       []string    `json:"emoji"`
	Phrases     []Phrase    `json:"phrases"`
	Openers     []Phrase    `json:"openers"`         // 回話時的開頭，每 100 次幾次
	AskBack     float64     `json:"askBack"`         // 被問問題時先反問的百分比
	Pics        []Rate      `json:"pics"`            // 每 100 則有幾則是貼圖、照片這些
	Group       int         `json:"group"`           // Mine 裡有幾則是在群組說的
	ByLen       []LenRate   `json:"byLen,omitempty"` // 標點和語助詞按字數分三檔
	Avoid       []Phrase    `json:"avoid,omitempty"` // AI 愛用、我幾乎不用的詞，每 1000 則
	Ends        []HabitStat `json:"ends,omitempty"`  // 每項習慣的次數、信賴區間和兩端判定
}

// parallel 把 n 件不相干的事分給幾個核心同時做。
func parallel(n int, do func(i int)) {
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(n, runtime.NumCPU(), 8) {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
				do(i)
			}
		})
	}
	wg.Wait()
}

func rates(lp *lang.Pack, ms []string) []float64 {
	out := make([]float64, len(lp.Features))
	const part = 2000
	var mu sync.Mutex
	parallel((len(ms)+part-1)/part, func(k int) {
		n := make([]float64, len(out))
		for _, m := range ms[k*part : min(len(ms), (k+1)*part)] {
			end := lp.Tail(m)
			for i, f := range lp.Features {
				if f.End != "" && f.End == end || f.End == "" && f.Hit(m) {
					n[i]++
				}
			}
		}
		mu.Lock()
		defer mu.Unlock()
		for i := range out {
			out[i] += n[i]
		}
	})
	for i := range out {
		out[i] = out[i] / float64(max(1, len(ms))) * 100
	}
	return out
}

func quantile(a []int, q float64) int {
	if len(a) == 0 {
		return 0
	}
	a = slices.Clone(a)
	sort.Ints(a)
	return a[min(len(a)-1, int(q*float64(len(a))))]
}

func round1(f float64) float64 { return math.Round(f*10) / 10 }

type phraseCount struct {
	me, others   int     // 幾則
	wme, wothers float64 // 照份量算
	who          audience
}

// audience 是一個詞對哪些人說過。大部分的詞只對一個人說過，不用每個詞都開一張名單。
type audience struct {
	n    int
	one  string
	few  []string        // 第二個人起，十幾個人以內直接找比較省
	many map[string]bool // 再多就換成表
}

func (a *audience) add(who string) {
	switch {
	case a.n == 0:
		a.n, a.one = 1, who
	case a.many != nil:
		a.many[who] = true
		a.n = len(a.many)
	case a.one == who || slices.Contains(a.few, who):
	case len(a.few) < 15:
		a.few = append(a.few, who)
		a.n++
	default:
		a.many = map[string]bool{a.one: true, who: true}
		for _, x := range a.few {
			a.many[x] = true
		}
		a.few, a.n = nil, len(a.many)
	}
}

// byPerson 把同一個人的對話放在一起，照第一次出現的順序。
func byPerson(convs []*chat.Conv) (out [][]*chat.Conv) {
	at := map[string]int{}
	for _, c := range convs {
		i, ok := at[c.Person]
		if !ok {
			i = len(out)
			at[c.Person] = i
			out = append(out, nil)
		}
		out[i] = append(out[i], c)
	}
	return out
}

func turnsAll(cs []*chat.Conv) (out []turn) {
	if len(cs) == 1 {
		return turnsOf(cs[0])
	}
	for _, c := range cs {
		out = append(out, turnsOf(c)...)
	}
	return out
}

func buildProfileWith(lp *lang.Pack, convs [][]*chat.Conv, groups []*chat.Conv, names *chat.Names, levels map[int]Level, mx *chat.MentionIndex) Profile {
	if mx == nil {
		var flat []*chat.Conv
		for _, cs := range convs {
			flat = append(flat, cs...)
		}
		mx = chat.NewMentionIndexWith(flat, groups, nil, nil)
	}
	phrases, said := map[string]*phraseCount{}, map[string]bool{}
	var seen gramSet
	// 一樣的長句只算一次：轉貼、公告、沒認出來的自動回覆，重複再多次也不是口頭禪
	count := func(c *chat.Conv, s string, me bool, who string, w float64) {
		if chat.RuneLen(s) >= chat.LongLine {
			k := "|" + chat.SameLine(c, s)
			if !me {
				k = who + k
			}
			if said[k] {
				return
			}
			said[k] = true
		}
		// 你的都在別人的前面算完，所以輪到別人時，你沒說過的詞不用記：不會是你的口頭禪
		countPhrases(phrases, &seen, s, me, !me, who, w)
	}
	// 每個對象每一年最多 CapPersonYear 輪、總共 CapPerson 輪，免得只學到你對某一個人的語氣。
	var picked []turn
	for _, ts := range spoke(convs, groups) {
		picked = append(picked, sampled(ts, levels)...)
	}
	each, order, unit := map[string][]turn{}, []string{}, speakers(convs) // 每個跟你聊天的人各算一份
	mates := 0
	for _, cs := range convs {
		theirsHere := 0
		for _, t := range turnsAll(cs) {
			if t.me || levels[yearOf(t.msgs[0].T)] == LevelNone || isTest(t.session) {
				continue
			}
			theirsHere += len(t.msgs)
			if k := unit(t.conv, t.who); k != "" {
				if each[k] == nil {
					order = append(order, k)
				}
				each[k] = append(each[k], t)
			}
		}
		if theirsHere >= minPerson {
			mates++
		}
	}

	var mine, theirs, mineClean, theirsClean []string
	var wm, wt []float64 // 每一則的份量
	var ml, tl []weighted
	var laughs []weighted
	emoji := map[string]float64{}
	inRooms, mineSum, theirSum, burst, turns := 0, 0.0, 0.0, 0.0, 0.0
	for i, w := range weigh(picked, levels) {
		t := picked[i]
		n := 0
		for j := range t.msgs {
			m := &t.msgs[j]
			if m.Kind != chat.Text || w == 0 {
				continue
			}
			n++
			clean := mx.Strip(t.conv, m)
			mine, mineClean, wm, mineSum = append(mine, m.Text), append(mineClean, clean), append(wm, w), mineSum+w
			ml = append(ml, weighted{chat.RuneLen(m.Text), w})
			lang.Emojis(m.Text, func(e string) { emoji[e] += w })
			for _, h := range lp.LaughRun.FindAllString(m.Text, -1) {
				laughs = append(laughs, weighted{chat.RuneLen(h), w})
			}
			who := t.conv.Person
			if t.conv.Aside {
				who = t.conv.ID
			}
			count(t.conv, clean, true, who, w)
		}
		if t.conv.Aside || t.conv.Room() {
			inRooms += n
		}
		if n > 0 && !t.conv.OnlyMe && !t.conv.Aside {
			turns += w
			if n > 1 {
				burst += w
			}
		}
	}

	var others []struct {
		from, to int
	}
	var all []turn
	var spans []int
	for _, k := range order {
		ts := each[k]
		slices.SortStableFunc(ts, byTime)
		all = append(all, sampled(ts, levels)...)
		spans = append(spans, len(all))
	}
	ws := weigh(all, levels)
	at := 0
	for j, k := range order {
		from := len(theirs)
		for ; at < spans[j]; at++ {
			for idx := range all[at].msgs {
				m := &all[at].msgs[idx]
				if w := ws[at]; m.Kind == chat.Text && w > 0 {
					clean := mx.Strip(all[at].conv, m)
					theirs, theirsClean, wt, theirSum = append(theirs, m.Text), append(theirsClean, clean), append(wt, w), theirSum+w
					tl = append(tl, weighted{chat.RuneLen(m.Text), w})
					count(all[at].conv, clean, false, k, w)
				}
			}
		}
		if len(theirs)-from >= minPerson {
			others = append(others, struct{ from, to int }{from, len(theirs)})
		}
	}

	p := Profile{Mine: len(mine), People: len(others), Group: inRooms}
	p.Len, p.Len90, p.LenOth = middle(ml, .5), middle(ml, .9), middle(tl, .5)
	if turns > 0 {
		p.Burst = round1(burst / turns * 100)
	}
	me := wrates(lp, mine, wm)
	sum := make([]float64, len(lp.Features))
	for _, o := range others {
		for i, v := range wrates(lp, theirs[o.from:o.to], wt[o.from:o.to]) {
			sum[i] += v
		}
	}
	for i, f := range lp.Features {
		p.Rates = append(p.Rates, Rate{f.ID, f.Name, round1(me[i]), round1(sum[i] / float64(max(1, len(others))))})
	}
	p.ByLen = byLength(lp, mine, wm)
	p.Ends = buildEnds(lp, mine)
	p.Avoid = avoidOf(lp, mineClean, wm, theirsClean, wt, names)
	p.Laugh = middle(laughs, .5)
	for e := range emoji {
		p.Emoji = append(p.Emoji, e)
	}
	sort.Slice(p.Emoji, func(a, b int) bool {
		if x, y := emoji[p.Emoji[a]], emoji[p.Emoji[b]]; x != y {
			return x > y
		}
		return p.Emoji[a] < p.Emoji[b]
	})
	p.Emoji = p.Emoji[:min(len(p.Emoji), 10)]
	p.Phrases = topPhrases(lp, phrases, names, mineSum, theirSum, min(8, max(min(3, len(convs)), mates/4)))
	return p
}

var PhraseRun = regexp.MustCompile(`[\p{Han}ㄅ-ㄩ]+`)

// countPhrases 把一則訊息的詞算進 all。w 是這則訊息的份量，known 是只算已經在 all 裡的詞。
func countPhrases(all map[string]*phraseCount, seen *gramSet, s string, me, known bool, who string, w float64) {
	for g := range seen.of(s) {
		e := all[g]
		if e == nil {
			if known {
				continue
			}
			e = &phraseCount{}
			all[g] = e
		}
		if me {
			e.me++
			e.wme += w
			e.who.add(who)
		} else {
			e.others++
			e.wothers += w
		}
	}
}

// topPhrases 找口頭禪：比別人常說、而且對很多不同的人都說過（避免洩漏只跟某個人講的事）。
// mine、theirs 是兩邊訊息的份量總和。
func topPhrases(lp *lang.Pack, all map[string]*phraseCount, names *chat.Names, mine, theirs float64, minPeople int) []Phrase {
	return pickPhrases(lp, func(add func(string, int, float64, Phrase)) {
		for g, e := range all {
			p := Phrase{g, 0, 0}
			if mine > 0 {
				p.Me = round1(e.wme / mine * 1000)
			}
			if theirs > 0 {
				p.Others = round1(e.wothers / theirs * 1000)
			}
			ratio := (p.Me + 1) / (p.Others + 1)
			if e.who.n < minPeople || p.Me < 2 || ratio < 1.5 || names.Private(g) {
				continue
			}
			add(g, e.me, ratio*math.Log(float64(e.who.n)), p)
		}
	}, 24)
}

// Fact 是一句看得懂的觀察。
type Fact struct{ Title, Detail string }

// Facts 把統計翻成白話，只留和別人差很多的。
func (p Profile) Facts() []Fact {
	fs := []Fact{{fmt.Sprintf("一則訊息大約 %d 個字", p.Len), fmt.Sprintf("九成不超過 %d 個字。跟你聊天的人大約 %d 個字。", p.Len90, p.LenOth)}}
	if p.Burst >= 25 {
		fs = append(fs, Fact{fmt.Sprintf("每 10 次回話，約 %.0f 次會連發好幾則", p.Burst/10), "你習慣把一句話拆開送，不是打成一大段。"})
	} else {
		fs = append(fs, Fact{"通常一次只回一則", fmt.Sprintf("連發好幾則的情況只有 %.0f%%。", p.Burst)})
	}
	for _, r := range p.Distinct(4) {
		per := fmt.Sprintf("每 100 則，你有 %s 則，別人平均 %s 則。", Num(r.Me), Num(r.Others))
		switch {
		case r.Me < 0.5:
			fs = append(fs, Fact{"你幾乎不用" + r.Name, per})
		case r.Others < 0.5:
			fs = append(fs, Fact{"你會用" + strings.TrimRight(r.Name, " ") + "，別人幾乎不用", per})
		case r.Me < r.Others:
			fs = append(fs, Fact{"你比別人少用" + r.Name, per})
		default:
			fs = append(fs, Fact{fmt.Sprintf("你用%s的次數是別人的 %.1f 倍", r.Name, r.Me/r.Others), per})
		}
	}
	return fs
}

func Num(f float64) string { return strings.TrimSuffix(fmt.Sprintf("%.1f", f), ".0") }

// Distinct 回傳和別人差最多的 n 項。
func (p Profile) Distinct(n int) []Rate {
	gap := func(r Rate) float64 { return math.Abs(math.Log((r.Me + 0.5) / (r.Others + 0.5))) }
	var rs []Rate
	for _, r := range p.Rates {
		if math.Abs(r.Me-r.Others) >= 1 && gap(r) >= 0.35 {
			rs = append(rs, r)
		}
	}
	sort.SliceStable(rs, func(a, b int) bool { return gap(rs[a]) > gap(rs[b]) })
	return rs[:min(n, len(rs))]
}

// Result 是一次分析的成果，會存在本機。
type Result struct {
	Sources    []Source            `json:"sources"`
	Me         map[string]string   `json:"me"`
	Candidates map[string][]string `json:"candidates"`
	Since      int64               `json:"since"`
	Profile    Profile             `json:"profile"`
	Examples   []Pair              `json:"examples"`
	Questions  []Pair              `json:"questions"`
	More       bool                `json:"more,omitempty"` // 這批之外，沒出過的還湊得出一整批
	Usable     int                 `json:"usable"`
	Dropped    Dropped             `json:"dropped"`
	Stats      Stats               `json:"stats"`
	Rel        map[string]*Slice   `json:"rel,omitempty"` // 只看某一種：Relations、Solo、Rooms
	DotNames   []string            `json:"dotNames"`
	DotIDs     []string            `json:"dotIds"`
	Dots       []Dot               `json:"-"`                // 很多，另外存
	Years      []YearPart          `json:"years,omitempty"`  // 每一年算多少
	Note       string              `json:"note,omitempty"`   // 要跟使用者說的一句
	Habits     Habits              `json:"habits,omitempty"` // 最近才常用的、已經不用的
	Persona    Persona             `json:"persona"`
	Writing    Writing             `json:"writing"`        // 寫文章用的：講一件事的段落和寫作基準
	Lang       string              `json:"lang,omitempty"` // 本人用哪一包語言規則分析的；舊資料沒有，當 zh-Hant
}

// Slice 是只看朋友、家人、同事，或只看一對一、群組的分析。
type Slice struct {
	People   int      `json:"people"` // 幾個對象，包含群組
	Profile  Profile  `json:"profile"`
	Stats    Stats    `json:"stats"`
	DotNames []string `json:"dotNames"`
	DotIDs   []string `json:"dotIds"`
}

type Source struct {
	Name     string `json:"name"`
	Convs    int    `json:"convs"`
	Msgs     int    `json:"msgs"`
	Alone    int    `json:"alone,omitempty"` // 其中幾則只有你說的話
	Used     int    `json:"used"`            // 這次分析用到你說的幾則
	From, To int64
}

const (
	NumExamples  = 60
	NumQuestions = 20
	Enough       = 200 // 少於這麼多則，統計只能參考
)

// Options 是使用者對分析的選擇。
type Options struct {
	SkipPeople map[string]bool // 不想用的對象（Pair.PartnerID）
	SkipPairs  map[string]bool // 丟掉的對話
	Pins       []string        // 使用者自己加進來的對話，一定要用
	Examples   []string        // 上次挑到的，還在就繼續用
	Questions  []string
	Tellings   []string // 上次挑到的「講一件事的段落」，還在就繼續用
	Asked      []string // 出過的題目：那幾段對話永遠不當範例，挑新題目也避開
	Years      int      // 以前選過只看最近幾年：2、5；0 或 AllYears 是照建議

	SkipWeeks    map[string]bool // 做人格時不要用的週，鍵是星期一的日期
	Typed        map[string]bool // 被當成貼上、但使用者說是自己打的
	PartnerVoice bool            // 把對另一半的口氣寫進檔案

	Birth  int           // 出生年，0 是沒填。只在本機用
	Levels map[int]Level // 使用者自己改過的年份
	Now    time.Time     // 算年紀用，空的是現在
	levels map[int]Level // 這次每一年的檔位
}

// AllYears 是全部都算。
const AllYears = 100

const year = int64(365 * 24 * time.Hour / time.Millisecond)

// until 是「最近幾年」從哪一天往回算。每個平台匯出的日子不一樣，用一年內最早匯出的那一份。
// 用最新一則的話，後來多加一份比較新的紀錄，其他平台幾年前的訊息就會整批被切掉。
func until(lib *chat.Library) int64 {
	last, newest := map[string]int64{}, int64(0)
	for _, c := range lib.Convs {
		if n := len(c.Msgs); n > 0 && lib.Me[c.Source] != "" {
			last[c.Source] = max(last[c.Source], c.Msgs[n-1].T)
			newest = max(newest, c.Msgs[n-1].T)
		}
	}
	at := newest
	for src, t := range last {
		// 更舊的是早就沒在用的平台，不跟著它往回拉。LINE 是一個一個聊天匯出，最後一則不代表是哪天匯出的
		if newest-t <= year && !chat.InfoOf(src).Single {
			at = min(at, t)
		}
	}
	return at
}

// Split 是把所有能用的對話以整段對話為單位切成的三份：
// Train 給 AI 學，Valid 留作驗證（不給 AI 當範例，也不進考試），Test 只給猜題。
type Split struct {
	Train []Pair
	Valid []Pair
	Test  []Pair
	Since int64
	Drop  Dropped
}

// isValid：一整段對話固定歸在驗證這一邊，跟考題（isTest）不重疊。
// isTest 佔 n%10 < 2（約兩成），這裡取 n%20 的 2、3、4（約一成五），學習用約六成五。
func isValid(session string) bool {
	n, _ := strconv.ParseInt(chat.Hash("split|" + session)[:6], 16, 64)
	r := n % 20
	return r >= 2 && r < 5
}

// Pairs 找出所有能用的對話，分成學習用、驗證用和拿來出題的三份。
func Pairs(lib *chat.Library, o Options) Split {
	p := planOf(lib, o)
	sp := pairs(lib, o, p)
	sp.Since = p.since
	return sp
}

// pairs 只拿有採用的年份，每一組記著是哪一檔，挑範例時偏向核心。
func pairs(lib *chat.Library, o Options, pl *plan) Split {
	var train, valid, test []Pair
	var thin []Pair // 前文比較少的題目，不夠時才用
	var drop Dropped
	cs := usable(lib, o)
	got, lost := make([][]Pair, len(cs)), make([]Dropped, len(cs))
	skip := NewSkip(lib, o)
	parallel(len(cs), func(i int) { got[i] = pairsOf(pl.lp, cs[i], lib.Names, pl.since, &lost[i]) })
	// 出過題的對話整段固定在考題這一邊。重新匯入後對話切的段落可能不一樣，不能只靠 isTest
	// 使用者釘選或上次選中的範例，若剛好落在驗證邊，整段留在學習邊（不蓋過考題或出過題的）。
	ids, asked := map[string]bool{}, map[string]bool{}
	for _, id := range o.Asked {
		ids[id] = true
	}
	keepIDs, kept := map[string]bool{}, map[string]bool{}
	for _, id := range o.Pins {
		keepIDs[id] = true
	}
	for _, id := range o.Examples {
		keepIDs[id] = true
	}
	for _, ps := range got {
		for _, p := range ps {
			if ids[p.ID] {
				asked[p.session] = true
			}
			if keepIDs[p.ID] && !o.SkipPairs[p.ID] {
				kept[p.session] = true
			}
		}
	}
	for i := range cs {
		drop.Media, drop.Long, drop.Private, drop.Short = drop.Media+lost[i].Media, drop.Long+lost[i].Long, drop.Private+lost[i].Private, drop.Short+lost[i].Short
		for k := range drop.MediaBy {
			drop.MediaBy[k] += lost[i].MediaBy[k]
		}
		for _, p := range got[i] {
			p.tier = pl.levels[yearOf(p.T)]
			p.asked = asked[p.session]
			switch {
			case o.SkipPairs[p.ID] || p.tier == LevelNone || !skip.Example(&p):
			case p.asked || isTest(p.session):
				if len(p.Context) >= 3 {
					test = append(test, p)
				} else {
					thin = append(thin, p)
				}
			case isValid(p.session) && !kept[p.session]:
				valid = append(valid, p)
			default:
				train = append(train, p)
			}
		}
	}
	if len(test) < NumQuestions {
		test = append(test, thin...)
	}
	return Split{Train: train, Valid: valid, Test: test, Drop: drop}
}

// allowed 是使用者沒有說不要的對話，包含關掉的頻道。
func allowed(lib *chat.Library, o Options) (out []*chat.Conv) {
	for _, c := range lib.Convs {
		if !c.Aside && c.Relation != chat.Private && !o.SkipPeople[c.Person] && lib.Me[c.Source] != "" {
			out = append(out, c)
		}
	}
	return out
}

// usable 是可以拿來學的對話，一對一和群組都有。
func usable(lib *chat.Library, o Options) []*chat.Conv {
	return slices.DeleteFunc(allowed(lib, o), func(c *chat.Conv) bool { return c.Off })
}

// NeedMe 是還不知道哪個是你，所以一則都不能算。要先問使用者。
type NeedMe struct {
	Source string
	Names  []string
}

func (e *NeedMe) Error() string { return "還不知道哪個是你，先選一個" }

// Analyze 算出語氣並挑出範例。
func Analyze(lib *chat.Library, o Options) (*Result, error) {
	res := &Result{Me: lib.Me, Candidates: lib.Candidates}
	src := map[string]*Source{}
	seen := map[string]bool{} // 同一個對話可能拆成有對方和只有你的兩段，只算一個
	for _, c := range lib.Convs {
		s := src[c.Source]
		if s == nil {
			s = &Source{Name: c.Source}
			src[c.Source] = s
		}
		if !seen[c.ID] {
			seen[c.ID] = true
			s.Convs++
		}
		if s.Msgs += len(c.Msgs); c.OnlyMe {
			s.Alone += len(c.Msgs)
		}
		if n := len(c.Msgs); n > 0 {
			if a := c.Msgs[0].T; s.From == 0 || a < s.From {
				s.From = a
			}
			s.To = max(s.To, c.Msgs[n-1].T)
		}
	}
	for _, n := range chat.Sources() {
		if src[n.ID] != nil {
			res.Sources = append(res.Sources, *src[n.ID])
			delete(src, n.ID)
		}
	}
	for _, n := range slices.Sorted(maps.Keys(src)) { // 從別的地方來、沒登記過的平台
		res.Sources = append(res.Sources, *src[n])
	}
	pl := planOf(lib, o)
	if pl.since == math.MaxInt64 {
		return nil, errors.New("每一年都設成不採用了，至少留一年才能做")
	}
	sp := pairs(lib, o, pl)
	train, test, drop := sp.Train, sp.Test, sp.Drop
	since := pl.since
	res.Since, res.Dropped, res.Usable = since, drop, len(train)+len(sp.Valid)+len(test)
	res.Lang = pl.lp.ID
	res.Years, res.Note = pl.years, pl.note
	o.levels = pl.levels
	if len(train) < 10 {
		mine, both := 0, false
		for _, c := range usable(lib, o) {
			if c.OnlyMe {
				mine += len(c.Msgs)
			} else {
				both = true
			}
		}
		if mine > 0 && !both {
			return nil, &chat.OnlyMine{N: mine}
		}
		for _, s := range res.Sources { // 只有 Discord 的人，還沒說哪個是自己
			if ns := lib.Candidates[s.Name]; lib.Me[s.Name] == "" && len(ns) > 0 {
				return nil, &NeedMe{s.Name, ns}
			}
		}
		return nil, fmt.Errorf("可以用的對話太少（只有 %d 組），還學不出語氣。請多加一些聊天紀錄，或確認「你」選對了人。", len(train))
	}
	var groups []*chat.Conv
	for _, c := range lib.Convs {
		if c.Aside {
			groups = append(groups, c)
		}
	}
	convs := usable(lib, o)
	for i := range res.Sources {
		for _, c := range convs {
			if c.Source != res.Sources[i].Name {
				continue
			}
			for _, m := range c.Msgs {
				if m.Me && m.Kind == chat.Text && m.T >= since && pl.levels[yearOf(m.T)] > LevelNone {
					res.Sources[i].Used++
				}
			}
		}
	}
	var wg sync.WaitGroup
	skip := NewSkip(lib, o)
	wordNames := lib.WordFilter()
	mx := chat.NewMentionIndex(lib)
	build := func(rel string, convs []*chat.Conv, groups []*chat.Conv, p *Profile, st *Stats, names, ids *[]string, dots *[]Dot) {
		people, voice := byPerson(convs), skip.voice(rel, convs) // 統計頁面算全部，給 AI 的只算平常的口氣
		var ds []Dot
		var said *Stats
		var both sync.WaitGroup // 三份各算各的，一起跑
		both.Go(func() { *p = buildProfileWith(pl.lp, byPerson(voice), skip.Clean(groups), wordNames, pl.levels, mx) })
		both.Go(func() { said = skip.spoken(convs, voice, wordNames, mx, since) })
		*st, ds, *names, *ids = buildStatsWith(pl.lp, people, wordNames, since, dots != nil, mx)
		both.Wait()
		skip.sent(p, st, said)
		if dots != nil {
			*dots = ds
		}
	}
	mixed := slices.ContainsFunc(convs, (*chat.Conv).Room) && slices.ContainsFunc(convs, func(c *chat.Conv) bool { return !c.Room() })
	for _, rel := range append([]string{Solo, Rooms}, chat.Relations...) {
		var cs []*chat.Conv
		for _, c := range convs {
			if c.Relation == rel || mixed && rel == Rooms && c.Room() || mixed && rel == Solo && !c.Room() {
				cs = append(cs, c)
			}
		}
		if len(cs) == 0 {
			continue
		}
		if res.Rel == nil {
			res.Rel = map[string]*Slice{}
		}
		x := &Slice{People: len(byPerson(cs))}
		res.Rel[rel] = x
		wg.Go(func() { build(rel, cs, nil, &x.Profile, &x.Stats, &x.DotNames, &x.DotIDs, nil) })
	}
	build("", convs, groups, &res.Profile, &res.Stats, &res.DotNames, &res.DotIDs, &res.Dots)
	wg.Go(func() { res.Habits = habitsOfWith(pl.lp, lib, o, res.Profile.Phrases, mx) }) // 跟其他幾份一起算
	wg.Go(func() { res.Writing = writing(skip.voice("", convs), skip.Clean(groups), lib.Names, wordNames, o, pl) })
	wg.Wait()
	skip.finish(res, convs, o, wordNames, mx, since)
	if lib.LineOld {
		res.Stats.LineOld = true
		for _, x := range res.Rel {
			x.Stats.LineOld = true
		}
	}
	res.Stats.fillRooms(pl.lp, byPerson(allowed(lib, o)), lib.Me, since, res.Rel[Solo])
	res.Examples = pick(pl.lp, train, max(NumExamples, len(o.Pins)), 11, &res.Profile, append(append([]string(nil), o.Pins...), o.Examples...))
	res.Questions, res.More = questions(pl.lp, test, &res.Profile, o.Questions)
	return res, nil
}

// questions 挑考題：上次的照舊，要補的從沒出過的對話挑；不夠一整批才用出過的。
// more 是這批之外，沒出過的還湊不湊得出下一批。
//
// 一段對話出過一題，整段都算出過：同一段的其他回覆看得到那一題。
func questions(lp *lang.Pack, test []Pair, pr *Profile, keep []string) (out []Pair, more bool) {
	kept := map[string]bool{}
	for _, id := range keep {
		kept[id] = true
	}
	unused := slices.DeleteFunc(slices.Clone(test), func(p Pair) bool { return p.asked && !kept[p.ID] })
	if out = pick(lp, unused, NumQuestions, 23, pr, keep); len(out) < NumQuestions {
		out = pick(lp, test, NumQuestions, 23, pr, keep)
	}
	used := map[string]bool{}
	for _, p := range out {
		used[p.session] = true
	}
	rest := slices.DeleteFunc(unused, func(p Pair) bool { return p.asked || used[p.session] })
	return out, len(rest) >= NumQuestions && len(pick(lp, rest, NumQuestions, 23, pr, nil)) >= NumQuestions
}

// Only 換成只看某一種關係的結果；沒有這種關係的人就是 nil。
func (r *Result) Only(rel string) *Result {
	x := r.Rel[rel]
	if x == nil {
		return nil
	}
	n := *r
	n.Profile, n.Stats, n.DotNames, n.DotIDs = x.Profile, x.Stats, x.DotNames, x.DotIDs
	return &n
}

// Hits 看一則訊息有沒有某個習慣（Rate.ID），用來找例句。id 是 Result.Lang。
func Hits(id, habit, text string) bool { return hits(lang.Get(id), habit, text) }

func hits(lp *lang.Pack, id, text string) bool {
	for _, f := range lp.Features {
		if f.ID == id {
			return f.Hit(text)
		}
	}
	return false
}
