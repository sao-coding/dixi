package tone

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"unicode"

	"dixi/internal/chat"
	"dixi/internal/lang"
)

// 量用字：標點都對、用詞和口氣完全不像，字數和標點量不出來。
// 這裡量三件事：有沒有用我的口頭禪、開頭像不像我、有沒有 AI 腔。

const (
	rareAI      = 0.5 // 我每 1000 則用不到這麼多次，才算「我幾乎不用」
	MaxAvoid    = 12  // 寫進檔案和畫面上最多幾個詞
	maxCaught   = 24  // 考試抓到的最多記幾個
	minHits     = 3   // 清單以外的詞，AI 至少用在幾題才算
	topPhrasesN = 10  // 量口頭禪時只看前幾個
)

// AIWord 是一個 AI 會講、我幾乎不講的詞。
type AIWord struct {
	Word   string  `json:"word"`
	Me     float64 `json:"me"` // 每 1000 則
	Others float64 `json:"others"`
	Hits   int     `json:"hits"` // 最近一次考試 AI 用在幾題，0 是沒用到
}

// Words 是量用字要的三份清單，空的那一項就不量。
type Words struct{ Phrases, Openers, Avoid []string }

// 量用字那三列的代號。
const (
	GapPhrase = lang.WordPhrase
	GapOpener = lang.WordOpener
	GapAI     = lang.WordAI
)

// IsWordGap 看這一列是不是量用字的。
func IsWordGap(id string) bool { return id == GapPhrase || id == GapOpener || id == GapAI }

// CompareWords 量你和 AI 的用字。mine、ai 是一題一組。三列都是每 100 則幾則。
func CompareWords(mine, ai [][]string, w Words) (out []Gap) {
	w.Phrases = w.Phrases[:min(len(w.Phrases), topPhrasesN)]
	// opening 是只看每一題的第一則
	rate := func(rs [][]string, words []string, opening bool) float64 {
		n, hit := 0, 0
		for _, r := range rs {
			if opening {
				r = r[:min(len(r), 1)]
			}
			for _, m := range r {
				m = lang.Plain(chat.StripWith(chat.NoCodes(m), nil, nil))
				n++
				if slices.ContainsFunc(words, func(x string) bool {
					x = lang.Plain(x)
					return x != "" && (opening && strings.HasPrefix(m, x) || !opening && strings.Contains(m, x))
				}) {
					hit++
				}
			}
		}
		return percent(hit, n)
	}
	row := func(id string, words []string, opening bool) {
		if len(words) == 0 {
			return
		}
		if a, b := rate(mine, words, opening), rate(ai, words, opening); a > 0 || b > 0 {
			out = append(out, Gap{id, lang.Name(id), a, b, true})
		}
	}
	row(GapPhrase, w.Phrases, false)
	row(GapOpener, w.Openers, true)
	row(GapAI, w.Avoid, false)
	return out
}

// Allowed 看這個詞能不能進清單：使用者遮掉的字和代號一律不行。
func Allowed(word string, ms []chat.Mask) bool {
	return word != "" && !strings.ContainsAny(word, "［］") && !slices.ContainsFunc(ms, func(m chat.Mask) bool {
		return m.Word != "" && (strings.Contains(word, m.Word) || strings.Contains(m.Word, word))
	})
}

// avoidOf 是固定候選裡我幾乎不用的。mine、theirs 是訊息，wm、wt 是每一則的份量，和其他統計同一套。
func avoidOf(lp *lang.Pack, mine []string, wm []float64, theirs []string, wt []float64, names *chat.Names) (out []Phrase) {
	if len(mine) == 0 {
		return nil
	}
	me, others := per1000(mine, wm, lp.Candidates), per1000(theirs, wt, lp.Candidates)
	for i, w := range lp.Candidates {
		if me[i] <= rareAI && !names.Private(w) {
			out = append(out, Phrase{w, round1(me[i]), round1(others[i])})
		}
	}
	return out
}

// per1000 是每個詞照份量每 1000 則出現在幾則裡。
func per1000(ms []string, ws []float64, words []string) []float64 {
	out := make([]float64, len(words))
	parallel(len(words), func(i int) {
		hit, sum := 0.0, 0.0
		for j, m := range ms {
			sum += ws[j]
			if strings.Contains(m, words[i]) {
				hit += ws[j]
			}
		}
		if sum > 0 {
			out[i] = hit / sum * 1000
		}
	})
	return out
}

// Catch 從 AI 答的考題裡抓 AI 腔：固定候選裡我幾乎不用、AI 用了的，
// 加上至少 minHits 題都出現、而我全部的訊息裡幾乎沒有的詞和符號。
// lib 要是從本人角度看的紀錄。只在本機數，不送出任何內容。
func Catch(lib *chat.Library, avoid []Phrase, ms []chat.Mask, qs []Pair, ans map[string][]string) []AIWord {
	lp := langOf(lib)
	hits := map[string]int{}
	known := map[string]Phrase{}
	for _, p := range avoid {
		known[p.Word] = p
	}
	for _, q := range qs {
		reply := ans[q.ID]
		if len(reply) == 0 {
			continue
		}
		var said strings.Builder // 對方講過的詞，AI 跟著講不算它的口氣
		for _, t := range q.Context {
			for _, m := range t.Msgs {
				said.WriteString(m + "\n")
			}
		}
		context, seen := said.String(), map[string]bool{}
		for _, m := range reply {
			m = chat.NoCodes(m)
			tokens(lp, URLRE.ReplaceAllString(m, " "), func(w string, long bool) {
				if !long || !strings.Contains(context, w) {
					seen[w] = true
				}
			})
			for w := range known {
				if strings.Contains(m, w) {
					seen[w] = true
				}
			}
		}
		for w := range seen {
			hits[w]++
		}
	}
	var words []string
	wn := lib.WordFilter()
	for _, w := range slices.Sorted(maps.Keys(hits)) {
		_, fixed := known[w]
		if (fixed || hits[w] >= minHits) && Allowed(w, ms) && !wn.Private(w) && !partOfName(wn, w) {
			words = append(words, w)
		}
	}
	me, others := usageOf(lib, words)
	var found []AIWord
	for i, w := range words {
		if p, ok := known[w]; ok {
			found = append(found, AIWord{w, p.Me, p.Others, hits[w]})
		} else if me[i] <= rareAI {
			found = append(found, AIWord{w, round1(me[i]), round1(others[i]), hits[w]})
		}
	}
	// 多的排前面；一樣多的，固定候選先，再來長的先
	rank := func(w string) int {
		if i := slices.Index(lp.Candidates, w); i >= 0 {
			return i
		}
		return len(lp.Candidates)
	}
	slices.SortFunc(found, func(a, b AIWord) int {
		return cmp.Or(b.Hits-a.Hits, rank(a.Word)-rank(b.Word), chat.RuneLen(b.Word)-chat.RuneLen(a.Word), strings.Compare(a.Word, b.Word))
	})
	// 沒有斷詞，同一句話會切出好幾個重疊的片段，只留一個
	var out []AIWord
	for _, x := range found {
		_, fixed := known[x.Word]
		if !fixed && (slices.ContainsFunc(out, func(y AIWord) bool { return sameBits(x.Word, y.Word) && y.Hits*10 >= x.Hits*7 }) ||
			slices.ContainsFunc(avoid, func(p Phrase) bool { return hits[p.Word] > 0 && sameBits(x.Word, p.Word) })) {
			continue
		}
		out = append(out, x)
	}
	return out[:min(len(out), maxCaught)]
}

// sameBits 是兩個詞有包含關係，或有兩個字連著一樣。
func sameBits(a, b string) bool {
	if strings.Contains(a, b) || strings.Contains(b, a) {
		return true
	}
	r := []rune(a)
	for i := 0; i+1 < len(r); i++ {
		if strings.Contains(b, string(r[i:i+2])) {
			return true
		}
	}
	return false
}

// tokens 列出一則訊息裡可能是 AI 腔的東西：單字語助詞、2 到 3 個字的詞、emoji 和符號。
// 數字和英文不看；long 是一句話開頭的 2 到 3 個字。
func tokens(lp *lang.Pack, s string, add func(w string, long bool)) {
	skip := 0 // 已經算進某個 emoji 的
	for i, r := range s {
		if i < skip {
			continue
		}
		if n := lang.EmojiLen(s[i:]); n > 0 {
			add(lang.Canonical(s[i:i+n]), false)
			skip = i + n
			continue
		}
		switch {
		case lang.SkinTone(r) || lang.Regional(r): // 落單的膚色和國旗字母
		case strings.ContainsRune(lp.Particles, r):
			add(string(r), false)
		case (unicode.IsPunct(r) || unicode.IsSymbol(r)) && !strings.ContainsRune(lp.PlainPunct, r):
			add(string(r), false)
		}
	}
	// 只看一句話開頭的詞。沒有斷詞，從中間切會切出一堆「們可以」這種碎片，
	// AI 腔大多就在開頭（聽起來、沒問題、辛苦了），句子中間常見的固定清單裡已經有了。
	for _, run := range PhraseRun.FindAllString(s, -1) {
		r := []rune(run)
		for n := 2; n <= min(3, len(r)); n++ {
			// 頭尾是虛字的多半是切一半的
			if !strings.ContainsRune(lp.CutHead, r[0]) && !strings.ContainsRune(lp.CutTail, r[n-1]) {
				add(string(r[:n]), true)
			}
		}
	}
}

// partOfName 看 w 是不是某個名字的一部分。
func partOfName(n *chat.Names, w string) bool {
	if chat.RuneLen(w) < 2 {
		return false
	}
	w = strings.ToLower(w)
	for name := range n.Set {
		if strings.Contains(name, w) {
			return true
		}
	}
	return false
}

// usageOf 數每個詞在我、在別人全部的文字訊息裡每 1000 則出現在幾則。
func usageOf(lib *chat.Library, words []string) (me, others []float64) {
	me, others = make([]float64, len(words)), make([]float64, len(words))
	if len(words) == 0 {
		return me, others
	}
	bare := make([]string, len(words))
	for j, w := range words {
		bare[j] = lang.Plain(w)
	}
	type count struct {
		n    [2]int
		hits [][2]int
	}
	mx := chat.NewMentionIndex(lib)
	got := make([]count, len(lib.Convs))
	parallel(len(lib.Convs), func(i int) {
		c := &got[i]
		conv := lib.Convs[i]
		c.hits = make([][2]int, len(words))
		for idx := range conv.Msgs {
			m := &conv.Msgs[idx]
			if m.Kind != chat.Text {
				continue
			}
			who := 1
			if m.Me {
				who = 0
			}
			c.n[who]++
			text := lang.Plain(mx.Strip(conv, m))
			for j, w := range bare {
				if strings.Contains(text, w) {
					c.hits[j][who]++
				}
			}
		}
	})
	var n [2]int
	for _, c := range got {
		n[0], n[1] = n[0]+c.n[0], n[1]+c.n[1]
		for j, h := range c.hits {
			me[j], others[j] = me[j]+float64(h[0]), others[j]+float64(h[1])
		}
	}
	for j := range words {
		me[j], others[j] = me[j]/float64(max(1, n[0]))*1000, others[j]/float64(max(1, n[1]))*1000
	}
	return me, others
}
