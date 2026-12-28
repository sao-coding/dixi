package tone

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"dixi/internal/chat"
	"dixi/internal/lang"
)

// 寫文章要的人味來源：你連傳好幾則、在講一件事的段落，和從聊天算出來的寫作基準。
// 以前寫過的文章不拿來用，很少，也可能本來就是 AI 寫的。

const (
	NumTellings = 24  // 最多挑幾段
	tellMsgs    = 3   // 連傳幾則才算在講一件事
	tellLen     = 45  // 加起來至少幾個字
	tellOne     = 80  // 只傳一兩則的，要這麼長才算
	tellMax     = 360 // 一段最多留幾個字
	tellAside   = 6   // 對方中間插一句「嗯嗯」「真假」不算打斷
	tellPerson  = 3   // 同一個對象最多幾段
)

// Telling 是你自己講一件事的一段。只有你說的話，對方說的一個字都不放。
type Telling struct {
	ID        string   `json:"id"`
	PartnerID string   `json:"partnerId"`
	T         int64    `json:"t"`
	Kind      string   `json:"kind"`
	Msgs      []string `json:"msgs"`

	score float64
	tier  Level
}

// Writing 是寫文章用的那一份材料。
type Writing struct {
	Tellings []Telling `json:"tellings,omitempty"`
	Found    int       `json:"found,omitempty"` // 一共找到幾段，Tellings 是挑出來的
	Runs     int       `json:"runs,omitempty"`  // 其中幾段是連傳 tellMsgs 則以上講完的
	Style    Style     `json:"style"`
}

// Style 是從聊天算出來的寫作基準。檢查文章有沒有 AI 味時跟它比，不是跟固定的標準比。
type Style struct {
	Msgs     int                `json:"msgs"`     // 看了你幾則訊息
	Passages int                `json:"passages"` // 其中幾段是在講一件事
	Sents    int                `json:"sents"`    // 那些段落裡有幾句，下面四個只看這些
	Mean     float64            `json:"mean"`     // 一句平均幾個字
	CV       float64            `json:"cv"`       // 長短落差：標準差除以平均
	Short    float64            `json:"short"`    // 六個字以內的短句占百分之幾
	Repeat   float64            `json:"repeat"`   // 每 200 字裡，有百分之幾是重複講過的詞
	Marks    map[string]float64 `json:"marks,omitempty"`
	Half     float64            `json:"half"` // 逗號、問號這些有百分之幾打半形
	Links    []Phrase           `json:"links,omitempty"`
	Own      map[string]int     `json:"own,omitempty"` // 檢查器會看的寫法，你自己用過幾次
}

// 常拿來看習慣的標點，次數記成每 1000 字幾個。
var styleMarks = []string{"—", "：", "；", "、", "，", "。", "！", "？", "…", "～"}

// tellings 找出所有講一件事的段落。convs 要先拿掉不是平常口氣的，見 Skip.voice。
func tellings(convs []*chat.Conv, names *chat.Names, o Options, pl *plan) []Telling {
	asked := map[string]bool{}
	for _, id := range o.Asked {
		asked[id] = true
	}
	got := make([][]Telling, len(convs))
	parallel(len(convs), func(i int) { got[i] = tellingsOf(convs[i], names, asked, pl) })
	var out []Telling
	seen := map[string]bool{}
	for i, ts := range got {
		for _, t := range ts {
			k := chat.SameLine(convs[i], strings.Join(t.Msgs, "\n"))
			if !seen[k] && !o.SkipPairs[t.ID] {
				seen[k] = true
				out = append(out, t)
			}
		}
	}
	return out
}

func tellingsOf(c *chat.Conv, names *chat.Names, asked map[string]bool, pl *plan) (out []Telling) {
	lp := pl.lp
	ts := turnsOf(c)
	quiz := map[string]bool{} // 出過題的那幾段對話，AI 不能先看到
	if len(asked) > 0 {
		for _, t := range ts {
			if t.me && asked[chat.Hash(c.ID+"|"+strconv.FormatInt(t.msgs[0].T, 10)+"|"+t.msgs[0].Text)] {
				quiz[t.session] = true
			}
		}
	}
	size := func(ms []chat.Msg) (n int) {
		for _, m := range ms {
			if m.Kind == chat.Text {
				n += chat.RuneLen(m.Text)
			}
		}
		return n
	}
	for i := 0; i < len(ts); i++ {
		t := ts[i]
		if !t.me {
			continue
		}
		ms := slices.Clone(t.msgs)
		for i+2 < len(ts) && ts[i+2].me && ts[i+2].session == t.session && size(ts[i+1].msgs) <= tellAside &&
			!strings.ContainsAny(strings.Join(texts(ts[i+1].msgs), ""), lp.AsideAsk) && ts[i+2].msgs[0].T-ms[len(ms)-1].T < turnGap.Milliseconds() {
			i += 2
			ms = append(ms, ts[i].msgs...)
		}
		tier := pl.levels[yearOf(ms[0].T)]
		if tier == LevelNone || ms[0].T < pl.since || isTest(t.session) || quiz[t.session] {
			continue
		}
		run, sick := []string{}, false
		var best []string
		done := func() {
			if len(strings.Join(run, "")) > len(strings.Join(best, "")) {
				best = run
			}
			run = nil
		}
		for _, m := range ms {
			switch {
			case m.Kind != chat.Text:
			case chat.SensitiveRE.MatchString(m.Text): // 整段都跟敏感的事有關，不能只拿掉那一句
				sick = true
			case names.Private(m.Text): // 有名字、電話、網址的那一則不要，從那裡斷開
				done()
			default:
				run = append(run, m.Text)
			}
		}
		if done(); sick || len(best) == 0 {
			continue
		}
		n, keep := 0, 0
		for _, m := range best {
			if n += chat.RuneLen(m); n > tellMax && keep > 0 {
				break
			}
			keep++
		}
		best = best[:keep]
		all := strings.Join(best, "\n")
		han := 0
		for _, r := range all {
			if unicode.Is(unicode.Han, r) {
				han++
			}
		}
		links := len(lp.Link.FindAllString(all, -1))
		if han < tellLen || len(best) < tellMsgs && han < tellOne || links < 2 {
			continue
		}
		x := Telling{ID: chat.Hash("tell|" + c.ID + "|" + strconv.FormatInt(ms[0].T, 10)), PartnerID: c.Person, T: ms[0].T, Msgs: best, Kind: lp.DefaultKind, tier: tier}
		most := 0
		for _, k := range lp.Kinds {
			if hits := len(k.RE.FindAllString(all, -1)); hits > most {
				most, x.Kind = hits, k.ID
			}
		}
		x.score = float64(min(links, 8)) + float64(min(most, 5)) + float64(min(han, 200))/40 - 2*float64(len(lp.LaughRun.FindAllString(all, -1)))
		out = append(out, x)
	}
	return out
}

// pickTellings 每一種輪流挑，近年的先，同一個對象不要太多。keep 是上次挑過的，還在就留著。
func pickTellings(lp *lang.Pack, all []Telling, keep []string) (out []Telling) {
	all = slices.Clone(all)
	slices.SortStableFunc(all, func(a, b Telling) int {
		return cmp.Or(int(b.tier-a.tier), cmp.Compare(b.score, a.score), cmp.Compare(b.T, a.T), strings.Compare(a.ID, b.ID))
	})
	per, have := map[string]int{}, map[string]bool{}
	take := func(t Telling) {
		have[t.ID] = true
		per[t.PartnerID]++
		out = append(out, t)
	}
	for _, id := range keep {
		if i := slices.IndexFunc(all, func(t Telling) bool { return t.ID == id }); i >= 0 && !have[id] && len(out) < NumTellings {
			take(all[i])
		}
	}
	for _, limit := range []int{tellPerson, NumTellings} { // 對象很少的時候才放寬
		for moved := true; moved && len(out) < NumTellings; {
			moved = false
			for _, k := range lp.Kinds {
				i := slices.IndexFunc(all, func(t Telling) bool { return t.Kind == k.ID && !have[t.ID] && per[t.PartnerID] < limit })
				if i >= 0 && len(out) < NumTellings {
					take(all[i])
					moved = true
				}
			}
		}
	}
	return out
}

// writing 算寫作基準、挑段落。voice 是平常口氣的對話，groups 是只取你自己說的話的。
func writing(voice, groups []*chat.Conv, names, wordNames *chat.Names, o Options, pl *plan) Writing {
	found := tellings(voice, names, o, pl)
	w := Writing{Found: len(found), Tellings: pickTellings(pl.lp, found, o.Tellings), Style: styleOf(append(slices.Clone(voice), groups...), found, wordNames, pl)}
	for _, t := range found {
		if len(t.Msgs) >= tellMsgs {
			w.Runs++
		}
	}
	return w
}

func styleOf(convs []*chat.Conv, found []Telling, names *chat.Names, pl *plan) Style {
	lp := pl.lp
	probes, probeWords := lp.Slop.Probes, lp.Slop.Words
	st := Style{Passages: len(found), Marks: map[string]float64{}, Own: map[string]int{}}
	type part struct {
		msgs, chars, half, full int
		marks                   []int
		own                     []int
	}
	parts := make([]part, len(convs))
	parallel(len(convs), func(i int) {
		p := &parts[i]
		p.marks, p.own = make([]int, len(styleMarks)), make([]int, len(probes)+len(probeWords))
		for _, t := range turnsOf(convs[i]) {
			if !t.me || pl.levels[yearOf(t.msgs[0].T)] == LevelNone {
				continue
			}
			var said []string
			for _, m := range t.msgs {
				if m.Kind == chat.Text {
					said = append(said, m.Text)
				}
			}
			if len(said) == 0 {
				continue
			}
			p.msgs += len(said)
			for _, m := range said {
				p.chars += chat.RuneLen(m)
				for j, x := range styleMarks {
					p.marks[j] += strings.Count(m, x)
				}
				h, f := halfFull(m)
				p.half, p.full = p.half+h, p.full+f
			}
			// 一句話常常拆成好幾則，合起來看才看得出句型
			whole := strings.Join(said, "，")
			for j, x := range probes {
				p.own[j] += x.Count(whole)
			}
			for j, w := range probeWords {
				if strings.Contains(whole, w) {
					p.own[len(probes)+j]++
				}
			}
		}
	})
	chars, half, full := 0, 0, 0
	for _, p := range parts {
		st.Msgs, chars, half, full = st.Msgs+p.msgs, chars+p.chars, half+p.half, full+p.full
		for j, n := range p.marks {
			st.Marks[styleMarks[j]] += float64(n)
		}
		for j, n := range p.own {
			k := ""
			if j < len(probes) {
				k = probes[j].Key
			} else {
				k = probeWords[j-len(probes)]
			}
			if n > 0 {
				st.Own[k] += n
			}
		}
	}
	for k, n := range st.Marks {
		st.Marks[k] = round1(n / float64(max(1, chars)) * 1000)
	}
	st.Half = percent(half, half+full)

	var lens []int
	var all strings.Builder
	links := make([]int, len(lp.Links))
	for _, t := range found {
		text := strings.Join(t.Msgs, "\n")
		for _, s := range sentences(lp, text) {
			lens = append(lens, s.size)
		}
		all.WriteString(text + "\n")
		for j, w := range lp.Links {
			if strings.Contains(text, w) {
				links[j]++
			}
		}
	}
	st.Sents = len(lens)
	st.Mean, st.CV = spread(lens)
	st.Mean, st.CV = round1(st.Mean), math.Round(st.CV*100)/100
	short := 0
	for _, n := range lens {
		if n <= 6 {
			short++
		}
	}
	st.Short, st.Repeat = percent(short, len(lens)), repeats(all.String())
	for j, n := range links {
		if p := percent(n, len(found)); n >= 3 && p >= 12 && !names.Private(lp.Links[j]) {
			st.Links = append(st.Links, Phrase{Word: lp.Links[j], Me: p})
		}
	}
	slices.SortStableFunc(st.Links, func(a, b Phrase) int { return cmp.Compare(b.Me, a.Me) })
	st.Links = st.Links[:min(len(st.Links), 8)]
	return st
}

// spread 是平均和長短落差。
func spread(ns []int) (mean, cv float64) {
	if len(ns) == 0 {
		return 0, 0
	}
	for _, n := range ns {
		mean += float64(n)
	}
	mean /= float64(len(ns))
	v := 0.0
	for _, n := range ns {
		v += (float64(n) - mean) * (float64(n) - mean)
	}
	return mean, math.Sqrt(v/float64(len(ns))) / max(mean, 0.1)
}

// repeats 是每 200 個字裡，有百分之幾的兩字詞前面已經出現過。
func repeats(s string) float64 {
	var hs []rune
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			hs = append(hs, r)
		}
	}
	again, all := 0, 0
	for i := 0; i+200 <= len(hs); i += 200 {
		seen := map[[2]rune]bool{}
		for j := i; j+1 < i+200; j++ {
			k := [2]rune{hs[j], hs[j+1]}
			if all++; seen[k] {
				again++
			}
			seen[k] = true
		}
	}
	return percent(again, all)
}

// halfFull 數接在中文後面的逗號、問號這些，各打了幾個半形、幾個全形。
func halfFull(s string) (half, full int) {
	han := false
	for _, r := range s {
		if han && strings.ContainsRune(",;:!?", r) {
			half++
		} else if strings.ContainsRune("，；：！？", r) {
			full++
		}
		han = unicode.Is(unicode.Han, r)
	}
	return half, full
}

// ownLeast 次以上，而且每 1000 則有 ownRate 次，才算你自己真的會用。只用過一兩次的不算。
const (
	ownLeast = 3
	ownRate  = 0.3
)

// Uses 是你自己真的會用這種寫法。key 是檢查器裡的代號或詞。
func (st *Style) Uses(key string) bool {
	return st != nil && st.Own[key] >= ownLeast && float64(st.Own[key]) >= ownRate*float64(st.Msgs)/1000
}

// Known 是資料夠不夠當基準。
func (st *Style) Known() bool { return st != nil && st.Msgs >= Enough }

const (
	RhythmSents = 40  // 句子夠多，長短落差才算得準
	UnevenCV    = 0.5 // 長短落差到這裡算差很多
)

// Rhythmic 是句子夠多，長短落差才算得準。
func (st *Style) Rhythmic() bool { return st != nil && st.Sents >= RhythmSents }

// Summary 是基準的一行數字，只有數字，沒有任何字句。
func (st *Style) Summary() string {
	if !st.Known() {
		return fmt.Sprintf("只有 %d 則，太少，先用一般的標準", st.Msgs)
	}
	s := fmt.Sprintf("看了 %d 則", st.Msgs)
	if st.Rhythmic() {
		s += fmt.Sprintf("，講長一點的事時 %d 句，一句平均 %.1f 個字、長短落差 %.2f、短句 %.0f%%、重複用詞 %.0f%%", st.Sents, st.Mean, st.CV, st.Short, st.Repeat)
	}
	return s + fmt.Sprintf("；標點半形 %.0f%%", st.Half)
}
