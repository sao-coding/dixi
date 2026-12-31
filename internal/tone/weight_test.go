package tone

import (
	"fmt"
	"math"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/internal/chat"
)

var nowFor = time.Date(2026, 12, 24, 0, 0, 0, 0, time.Local) // 算年紀固定用這一天

// spec 是虛構聊天的一段：哪一年、哪個平台、跟誰、幾輪、你怎麼打字。
type spec struct {
	year   int
	source string
	who    string
	turns  int
	style  func(r *rand.Rand) string
}

func style(lo, hi int, ends ...string) func(r *rand.Rand) string {
	words := []rune("今天晚上等等好啊可以不要吃飯走吧真的累了睡覺開會作業天氣公車咖啡")
	return func(r *rand.Rand) string {
		var b strings.Builder
		for range lo + r.Intn(hi-lo+1) {
			b.WriteRune(words[r.Intn(len(words))])
		}
		return b.String() + ends[r.Intn(len(ends))]
	}
}

// build 把每一段排成對話。一輪一個場次，隔一天多，對方問一句你回一則。
func build(specs []spec) *chat.Library {
	at := map[string]*chat.Conv{}
	var order []*chat.Conv
	r := rand.New(rand.NewSource(3))
	for k, s := range specs {
		id := s.source + ":" + s.who
		c := at[id]
		if c == nil {
			c = &chat.Conv{ID: id, Source: s.source, Title: s.who, People: []string{"me", s.who}}
			at[id], order = c, append(order, c)
		}
		start := time.Date(s.year, 1, 2, 0, 0, 0, 0, time.Local).Add(time.Duration(k) * time.Minute).UnixMilli()
		step := int64(360*24*3600e3) / int64(s.turns)
		for i := range s.turns {
			t := start + int64(i)*step
			c.Msgs = append(c.Msgs, chat.Msg{Who: s.who, T: t, Text: "你覺得呢"}, chat.Msg{Who: "me", T: t + 30e3, Text: s.style(r)})
		}
	}
	for _, c := range order {
		slices.SortStableFunc(c.Msgs, func(a, b chat.Msg) int { return int(min(max(a.T-b.T, -1), 1)) })
	}
	lib := &chat.Library{Convs: order}
	me := map[string]string{}
	for _, c := range order {
		me[c.Source] = "me"
	}
	lib.Settle(me)
	return lib
}

// numbers 是拿來比的主要統計：字數中位數、九成、幾個比例。
type numbers struct {
	len, len90 float64
	rate       map[string]float64
}

var watched = []string{"句號", "逗號", "波浪號", "句尾「啦」", "句尾「喔」", " emoji "}

func ofProfile(p Profile) numbers {
	n := numbers{float64(p.Len), float64(p.Len90), map[string]float64{}}
	for _, r := range p.Rates {
		if slices.Contains(watched, r.Name) {
			n.rate[r.Name] = r.Me
		}
	}
	return n
}

// oldWay 是改版前的算法：硬切最近 5 年、每人全期最多 250 輪、每一則一樣重。
func oldWay(lib *chat.Library) numbers {
	from := until(lib) - 5*year
	var ms []string
	r := rand.New(rand.NewSource(7))
	for _, cs := range byPerson(usable(lib, Options{})) {
		var a []turn
		for _, t := range turnsAll(cs) {
			if t.me && t.msgs[0].T >= from && !isTest(t.session) {
				a = append(a, t)
			}
		}
		r.Shuffle(len(a), func(i, j int) { a[i], a[j] = a[j], a[i] })
		for _, t := range a[:min(len(a), 250)] {
			for _, m := range t.msgs {
				ms = append(ms, m.Text)
			}
		}
	}
	return ofTexts(ms)
}

func ofTexts(ms []string) numbers {
	lens := make([]int, len(ms))
	for i, m := range ms {
		lens[i] = chat.RuneLen(m)
	}
	n := numbers{float64(quantile(lens, .5)), float64(quantile(lens, .9)), map[string]float64{}}
	for i, v := range rates(defaultLang(), ms) {
		if name := defaultLang().Features[i].Name; slices.Contains(watched, name) {
			n.rate[name] = v
		}
	}
	return n
}

func newWay(lib *chat.Library, o Options) numbers {
	o.Now = nowFor
	p := planOf(lib, o)
	convs, groups := voiced(lib, o)
	return ofProfile(buildProfile(convs, groups, lib.Names, p.levels))
}

// apart 是兩組數字差多少：字數差幾個字、比例平均差幾個百分點。
func apart(a, b numbers) (words, points float64) {
	words = math.Abs(a.len-b.len) + math.Abs(a.len90-b.len90)
	for _, k := range watched {
		points += math.Abs(a.rate[k] - b.rate[k])
	}
	return words, points / float64(len(watched))
}

var (
	oldStyle = style(10, 24, "。", "。", "啦", "～")
	midStyle = style(5, 12, "喔", "啦", "", "😂")
	newStyle = style(2, 8, "", "", "喔", "😂")
)

// base 是虛構的六年：兩個平台、每年六個朋友。
func base() (s []spec) {
	for y := 2021; y <= 2026; y++ {
		st := newStyle
		switch {
		case y <= 2022:
			st = oldStyle
		case y <= 2024:
			st = midStyle
		}
		for i, who := range []string{"甲", "乙", "丙", "丁", "戊", "己"} {
			src := "instagram"
			if i%2 == 1 {
				src = "line"
			}
			s = append(s, spec{y, src, fmt.Sprint(who, y/3), 80, st})
		}
	}
	return s
}

// 灌水：某個舊年份的訊息多十倍、或某個平台多五倍，主要統計幾乎不動。
func TestFlood(t *testing.T) {
	calm := build(base())
	more := func(match func(spec) bool, times int) *chat.Library {
		s := base()
		for i := range s {
			if match(s[i]) {
				s[i].turns *= times
			}
		}
		return build(s)
	}
	for _, c := range []struct {
		name string
		lib  *chat.Library
	}{
		{"2022 年灌十倍", more(func(s spec) bool { return s.year == 2022 }, 10)},
		{"舊年份的 LINE 灌五倍", more(func(s spec) bool { return s.year <= 2022 && s.source == "line" }, 5)},
	} {
		ow, op := apart(oldWay(calm), oldWay(c.lib))
		nw, np := apart(newWay(calm, Options{}), newWay(c.lib, Options{}))
		t.Logf("%s：舊算法字數差 %.0f 字、比例差 %.1f 點；新算法 %.0f 字、%.1f 點", c.name, ow, op, nw, np)
		if nw > 1 || np > 2 {
			t.Errorf("%s 之後新算法還是跑掉：%.0f 字、%.1f 點", c.name, nw, np)
		}
		if op <= np {
			t.Errorf("%s：舊算法沒有比較偏，測試沒測到東西", c.name)
		}
	}
}

// 分人檢查：最近半年把一半的聊天對象整組拿出來當考題，看拿剩下的算出來的統計離考題多遠。
func leaveOut(lib *chat.Library) (test numbers, byBand [3]numbers, rest *chat.Library) {
	from := until(lib) - year/2
	people := byPerson(usable(lib, Options{}))
	held := map[string]bool{}
	for _, cs := range people {
		recent := 0
		for _, c := range cs {
			for _, m := range c.Msgs {
				if m.Me && m.T >= from {
					recent++
				}
			}
		}
		if recent >= 20 && chat.Hash("held|" + cs[0].Person)[0]%2 == 0 {
			held[cs[0].Person] = true
		}
	}
	var ms []string
	rest = &chat.Library{Names: lib.Names, Me: lib.Me, Folk: lib.Folk}
	for _, c := range lib.Convs {
		if !held[c.Person] {
			rest.Convs = append(rest.Convs, c)
			continue
		}
		for _, m := range c.Msgs {
			if m.Me && m.Kind == chat.Text && m.T >= from {
				ms = append(ms, m.Text)
			}
		}
	}
	var bands [3][]string
	for _, m := range ms {
		bands[band(chat.RuneLen(m))] = append(bands[band(chat.RuneLen(m))], m)
	}
	for i := range bands {
		byBand[i] = ofTexts(bands[i])
	}
	return ofTexts(ms), byBand, rest
}

func TestLeavePeopleOut(t *testing.T) {
	// 年年在變的人：越近越短。朋友不固定。
	var s []spec
	for y := 2021; y <= 2026; y++ {
		lo := max(2, 14-(y-2021)*2)
		st := style(lo, lo+8, "", "喔", "啦", []string{"。", "。", "。", "～", "😂", "😂"}[y-2021])
		for i := range 8 {
			s = append(s, spec{y, "instagram", fmt.Sprint("友", y/2, "-", i), 90, st})
		}
	}
	test, _, rest := leaveOut(build(s))
	ow, op := apart(test, oldWay(rest))
	nw, np := apart(test, newWay(rest, Options{}))
	t.Logf("跟考題差：舊算法 %.0f 字、%.1f 點；新算法 %.0f 字、%.1f 點", ow, op, nw, np)
	if nw > ow || np > op {
		t.Error("新算法比舊的差")
	}
}

func levelsBy(p *plan) map[int]Level {
	out := map[int]Level{}
	for _, y := range p.years {
		out[y.Year] = y.Level
	}
	return out
}

// years 是每年 n 輪、跟幾個人聊的虛構紀錄。
func yearsOf(from, to, friends, n int) *chat.Library {
	var s []spec
	for y := from; y <= to; y++ {
		for i := range friends {
			s = append(s, spec{y, "instagram", fmt.Sprint("友", y, "-", i), n, newStyle})
		}
	}
	return build(s)
}

func expect(t *testing.T, what string, got map[int]Level, want map[int]Level) {
	t.Helper()
	for y, l := range want {
		if got[y] != l {
			t.Errorf("%s：%d 年是「%s」，要是「%s」（%v）", what, y, got[y], l, got)
		}
	}
}

func TestBirthRules(t *testing.T) {
	lib := yearsOf(2016, 2026, 8, 100) // 一年 800 輪
	plain := levelsBy(planOf(lib, Options{Now: nowFor}))
	expect(t, "沒填", plain, map[int]Level{2026: LevelCore, 2025: LevelCore, 2024: LevelMid, 2023: LevelMid, 2022: LevelLittle, 2016: LevelLittle})
	// 2001 年生，現在 25 歲：19 到 22 歲（2020 到 2023）降一檔，18 歲以前（到 2019）不採用
	p := planOf(lib, Options{Birth: 2001, Now: nowFor})
	expect(t, "25 歲", levelsBy(p), map[int]Level{2026: LevelCore, 2024: LevelMid, 2023: LevelLittle, 2020: LevelLittle, 2019: LevelNone, 2016: LevelNone})
	if p.note != "" {
		t.Error("不該有提示：" + p.note)
	}
	// 現在 21 歲：只有 18 歲以前不採用，不降檔
	expect(t, "21 歲", levelsBy(planOf(lib, Options{Birth: 2005, Now: nowFor})), map[int]Level{2026: LevelCore, 2024: LevelMid, 2023: LevelNone})
	// 19 歲以下完全不套
	expect(t, "19 歲", levelsBy(planOf(lib, Options{Birth: 2007, Now: nowFor})), plain)
}

// 不採用之後資料不夠，從最接近 18 歲那年往回補；大多是學生時期的話，最近兩年還是主力。
func TestBirthFloor(t *testing.T) {
	// 2005 年生：2021 到 2023 是 16 到 18 歲
	var s []spec
	for y, n := range map[int]int{2019: 100, 2020: 100, 2021: 100, 2022: 100, 2023: 100, 2025: 50, 2026: 50} {
		for i := range 8 {
			s = append(s, spec{y, "instagram", fmt.Sprint("友", y, "-", i), n, newStyle})
		}
	}
	lib := build(s)
	p := planOf(lib, Options{Birth: 2005, Now: nowFor})
	got := levelsBy(p)
	used := 0
	for _, y := range p.years {
		if y.Level > LevelNone {
			used += y.Turns
		}
	}
	if used < MinTurns || used > MinTurns+800 {
		t.Errorf("補到 %d 輪", used)
	}
	expect(t, "往回補", got, map[int]Level{2023: LevelLittle, 2022: LevelLittle, 2019: LevelNone})
	if p.note == "" {
		t.Error("七成以上是學生時期，要提示")
	}
	expect(t, "主力", got, map[int]Level{2026: LevelCore, 2025: LevelCore})
}

func TestManualAndRestore(t *testing.T) {
	lib := yearsOf(2021, 2026, 6, 100)
	manual := map[int]Level{2021: LevelCore, 2026: LevelNone}
	p := planOf(lib, Options{Levels: manual, Now: nowFor})
	expect(t, "手動", levelsBy(p), map[int]Level{2021: LevelCore, 2026: LevelNone, 2025: LevelCore})
	for _, y := range p.years {
		if y.Year == 2026 && (y.Suggested != LevelCore || y.Share != 0) {
			t.Errorf("建議和佔比：%+v", y)
		}
	}
	sum := 0.0
	for _, v := range Shares(p.years) {
		sum += v
	}
	if math.Abs(sum-1) > 1e-9 {
		t.Error("加起來不是 100%：", sum)
	}
	// 新多出來的年份用預設
	expect(t, "新年份", levelsBy(planOf(yearsOf(2021, 2027, 6, 100), Options{Levels: manual, Now: nowFor})), map[int]Level{2027: LevelCore, 2021: LevelCore})
	// 這年以前全部不用
	cut := map[int]Level{2021: LevelNone, 2022: LevelNone, 2023: LevelNone}
	p = planOf(lib, Options{Levels: cut, Now: nowFor})
	if got := time.UnixMilli(p.since).Year(); got != 2024 {
		t.Error("從哪年看起：", got)
	}
	sp := Pairs(lib, Options{Levels: cut, Now: nowFor})
	for _, x := range append(slices.Clone(sp.Train), append(slices.Clone(sp.Valid), sp.Test...)...) {
		if yearOf(x.T) < 2024 {
			t.Fatal("不採用的年份還是進了範例：", yearOf(x.T))
		}
	}
	// 恢復建議就是不給手動的
	expect(t, "恢復", levelsBy(planOf(lib, Options{Now: nowFor})), map[int]Level{2021: LevelLittle, 2023: LevelMid, 2026: LevelCore})
}

// 太少的年份不算。
func TestThinYear(t *testing.T) {
	lib := build([]spec{{2025, "instagram", "甲", 300, newStyle}, {2025, "instagram", "乙", 300, newStyle}, {2026, "instagram", "丙", 12, newStyle}})
	for _, y := range planOf(lib, Options{Now: nowFor}).years {
		if y.Year == 2026 && (!y.Thin() || y.Share != 0) || y.Year == 2025 && y.Share != 1 {
			t.Errorf("%+v", y)
		}
	}
}

// 範例八成左右從「核心」挑，不採用的完全不挑。
func TestExamplesLean(t *testing.T) {
	var s []spec
	for y := 2021; y <= 2026; y++ {
		for i := range 30 {
			s = append(s, spec{y, "instagram", fmt.Sprint("友", i), 20, style(2, 14, "", "啦", "喔", "欸", "吧", "嗎")})
		}
	}
	lib := build(s)
	for _, c := range lib.Convs { // 範例要有兩輪以上的上文
		var ms []chat.Msg
		for i, m := range c.Msgs {
			if i%2 == 0 {
				ms = append(ms, chat.Msg{Who: c.People[1], T: m.T - 90e3, Text: "在嗎"}, chat.Msg{Who: "me", Me: true, T: m.T - 60e3, Text: fmt.Sprint("在", i)})
			}
			ms = append(ms, m)
		}
		c.Msgs = ms
	}
	r, err := Analyze(lib, Options{Levels: map[int]Level{2021: LevelNone}, Now: nowFor})
	if err != nil {
		t.Fatal(err)
	}
	n := map[int]int{}
	for _, x := range r.Examples {
		n[yearOf(x.T)]++
	}
	core := float64(n[2025]+n[2026]) / float64(len(r.Examples))
	t.Logf("%d 段：%v", len(r.Examples), n)
	if core < .75 || core > .85 || n[2021] > 0 || n[2022] > 0 {
		t.Errorf("偏向不對：核心 %.0f%%，%v", core*100, n)
	}
}

// 最近常用、已經不用：只看封閉類別；只在一個早就沒匯出的平台用過的不算戒掉。
func TestHabits(t *testing.T) {
	var s []spec
	for y := 2021; y <= 2026; y++ {
		ends := []string{"XD", "啦", ""}
		if y >= 2023 {
			ends = []string{"啦", ""}
		}
		if y == 2026 {
			ends = []string{"啦", "🥺"}
		}
		for i := range 5 {
			s = append(s, spec{y, "instagram", fmt.Sprint("友", i), 60, style(2, 8, ends...)})
		}
	}
	// 只在 LINE 打的「齁」，LINE 最近沒匯出
	for i := range 5 {
		s = append(s, spec{2022, "line", fmt.Sprint("賴", i), 60, style(2, 6, "齁")})
	}
	lib := build(s)
	h := habitsOf(lib, Options{Now: nowFor}, nil)
	has := func(hs []Habit, key string) bool {
		return slices.ContainsFunc(hs, func(x Habit) bool { return x.Key == key })
	}
	if !has(h.Gone, "k:laugh.xd") || has(h.Gone, "p:齁") || has(h.Gone, "p:啦") || !has(h.New, "e:🥺") {
		t.Errorf("%+v", h)
	}
}

func TestLengthBands(t *testing.T) {
	var ms []string
	var ws []float64
	for range 100 {
		ms, ws = append(ms, "好啊走吧", "今天天氣很好我們晚上一起去吃飯，然後看電影好不好"), append(ws, 1, 1)
	}
	rs := byLength(defaultLang(), ms, ws)
	i := slices.IndexFunc(rs, func(r LenRate) bool { return r.Name == "逗號" })
	if i < 0 || rs[i].Rate[0] != 0 || rs[i].Rate[2] != 100 || rs[i].N[0] != 100 || rs[i].N[2] != 100 {
		t.Errorf("%+v", rs)
	}
}

// buildProfile 算出要給 AI 的統計。convs 一組是一個對象；groups 只取你自己說的話，當作用字的參考。
// 每一輪話的份量照 levels：年份的檔位、那年資料夠不夠、平台之間平衡，見 weigh。
func buildProfile(convs [][]*chat.Conv, groups []*chat.Conv, names *chat.Names, levels map[int]Level) Profile {
	var flat []*chat.Conv
	for _, cs := range convs {
		flat = append(flat, cs...)
	}
	return buildProfileWith(defaultLang(), convs, groups, names, levels, chat.NewMentionIndexWith(flat, groups, nil, nil))
}

// habitsOf 比較最近和以前。以前的頻率讓每一年一樣重（資料不夠的年份輕一點），不讓某一年話特別多就蓋過去。
func habitsOf(lib *chat.Library, o Options, now []Phrase) (h Habits) {
	return habitsOfWith(defaultLang(), lib, o, now, chat.NewMentionIndex(lib))
}
