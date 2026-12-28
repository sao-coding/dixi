package tone

import (
	"cmp"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"dixi/internal/chat"
	"dixi/internal/lang"
)

// Twin 是可能是同一個人的兩個對象。Why 是給使用者看的理由。
type Twin struct {
	A, B  string // Conv.Person
	Score float64
	Why   []string
}

// 每種線索值幾分，滿 twinPass 才問使用者。分數是拿真實資料量的：
// 兩個平台同名的人當答案、把名字遮掉，再把同一個人的對話切兩半看找不找得回來。
// 「你怎麼叫對方」單獨看九成是在講別人，所以只能加分。
const (
	twinPass = 3

	ptSame   = 5.0
	ptFull   = 4.0 // 整個名字對得起來，只是寫法不同
	ptGiven  = 3.0 // 差在有沒有姓
	ptNick   = 1.5 // 小名、只有英文名一樣
	ptStyle  = 4.0
	ptStyle2 = 3.0
	ptHint   = 1.5
)

const (
	minVoice  = 30   // 對方至少幾則字，才看打字習慣
	fullVoice = 60   // 這麼多則才算看得準
	maxVoice  = 2000 // 話再多也只看這麼多則
	minBroad  = 20   // 至少要靠幾個詞像
	minCrowd  = 20   // 兩邊各要有幾個人，才知道「特別像」是多像
)

type twin struct {
	id, name string
	private  bool
	src      map[string]bool
	n        int      // 對方打的字有幾則
	texts    []string // 對方打的字，太多就平均抽
	called   map[string]bool
	nameKey
	gram map[uint32]float32
}

// Twins 猜哪些對象是同一個人的不同帳號，有把握的在前面，每個人最多配一次。
// 群組和 Discord 伺服器不算；同一個平台上的兩個帳號不猜。apart 是使用者說過不是的。
func Twins(lib *chat.Library, apart func(a, b string) bool) []Twin {
	lp, ps := langOf(lib), twinsOf(lib)
	near := closeness(ps)
	type pair struct {
		i, j        int
		name, style float64
		why         []string
	}
	var all []pair
	best := make([][2]float64, len(ps)) // 每個人名字最像和第二像的分數
	for i, a := range ps {
		for j, b := range ps[:i] {
			if a.shares(b) {
				continue
			}
			p := pair{i: j, j: i}
			var why string
			if p.name, why = nameAlike(b.nameKey, a.nameKey); why != "" {
				p.why = append(p.why, why)
				for _, k := range []int{i, j} {
					if b := &best[k]; p.name > b[0] {
						b[0], b[1] = p.name, b[0]
					} else if p.name > b[1] {
						b[1] = p.name
					}
				}
			}
			if v, ok := near[[2]int{j, i}]; ok {
				if p.style = v; v >= ptStyle2 {
					p.why = append(p.why, "")
				}
			}
			if p.name > 0 || p.style >= ptStyle2 {
				all = append(all, p)
			}
		}
	}
	var out []Twin
	for _, p := range all {
		a, b := ps[p.i], ps[p.j]
		score := p.name + p.style
		if p.name > 0 && (best[p.i][1] >= p.name || best[p.j][1] >= p.name) {
			score -= 2.5 // 還有別人名字也這麼像，光看名字分不出來
		}
		for _, x := range [][2]*twin{{a, b}, {b, a}} {
			if w := x[0].calls(x[1]); w != "" {
				score += ptHint
				p.why = append(p.why, "你在"+x[0].where()+"叫過「"+w+"」")
				break
			}
		}
		if score < twinPass || apart != nil && apart(a.id, b.id) {
			continue
		}
		if i := slices.Index(p.why, ""); i >= 0 {
			p.why[i] = habits(lp, a, b)
		}
		out = append(out, Twin{a.id, b.id, score, p.why})
	}
	slices.SortStableFunc(out, func(a, b Twin) int { return cmp.Compare(b.Score, a.Score) })
	used := map[string]bool{}
	return slices.DeleteFunc(out, func(t Twin) bool {
		if used[t.A] || used[t.B] {
			return true
		}
		used[t.A], used[t.B] = true, true
		return false
	})
}

func twinsOf(lib *chat.Library) []*twin {
	at := map[string]*twin{}
	var ps []*twin
	convs := map[*twin][]*chat.Conv{}
	for _, c := range lib.Convs {
		if c.Group || c.Server() {
			continue
		}
		p := at[c.Person]
		if p == nil {
			p = &twin{id: c.Person, name: c.Name, private: c.Relation == chat.Private, src: map[string]bool{}, called: map[string]bool{}}
			at[c.Person] = p
			ps = append(ps, p)
		}
		if c.ID0() == c.Person || p.slug == "" {
			p.nameKey = newNameKey(c.Name, folder(c.ID))
		}
		p.src[c.Source] = true
		convs[p] = append(convs[p], c)
	}
	mx := chat.NewMentionIndex(lib)
	parallel(len(ps), func(i int) {
		p := ps[i]
		for _, c := range convs[p] {
			for idx := range c.Msgs {
				m := &c.Msgs[idx]
				if m.Kind != chat.Text {
					continue
				}
				if !m.Me {
					p.texts = append(p.texts, mx.Strip(c, m))
				} else if len(m.Text) <= 40 { // 整句就是在叫人
					p.called[nameForm(plainName(strings.TrimRight(m.Text, "啊阿欸ㄟ喔呀诶哦啦 !！?？~～.。")))] = true
				}
			}
		}
		if p.n = len(p.texts); p.n > maxVoice {
			few := make([]string, maxVoice)
			for i := range few {
				few[i] = p.texts[i*p.n/maxVoice]
			}
			p.texts = few
		}
	})
	return ps
}

func (p *twin) shares(o *twin) bool {
	for s := range p.src {
		if o.src[s] {
			return true
		}
	}
	return false
}

func (p *twin) where() string {
	for _, x := range []string{"instagram", chat.DiscordSource, chat.LineSource} {
		if p.src[x] {
			return " " + chat.SourceName(x) + " "
		}
	}
	for _, x := range slices.Sorted(maps.Keys(p.src)) {
		return " " + chat.AppName(x) + " "
	}
	return ""
}

// calls 是使用者在 p 的對話裡，用 o 的名字叫過人。
func (p *twin) calls(o *twin) string {
	for _, w := range append([]string{o.given}, o.words...) {
		if w != "" && nameForm(w) != nameForm(p.given) && !slices.Contains(p.words, w) && p.called[nameForm(w)] {
			return w
		}
	}
	return ""
}

// ---------- 名字 ----------

// nameKey 是一個名字拆開的樣子。
type nameKey struct {
	raw, plain string
	han        string   // 中文字的部分
	given      string   // 去掉姓的中文名
	words      []string // 英文字
	slug       string   // 匯出資料夾的名字，Meta 會把中文名寫成拼音
	sound      []string // 中文名一個字一個拼音
}

var goneRE = regexp.MustCompile(`使用者|用戶|用户|已注销|已註銷|(?i)\buser$`)

// Nameless 是刪掉的帳號，平台只給一個「使用者」之類的名字。
func Nameless(name string) bool { return goneRE.MatchString(name) }

func plainName(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// folder 是對話 ID 裡的資料夾名稱，去掉後面的編號。
func folder(id string) string {
	if strings.HasPrefix(id, chat.SealedSource) || strings.HasPrefix(id, chat.DiscordSource) || strings.HasPrefix(id, chat.LineSource+":") {
		return ""
	}
	return plainName(chat.ThreadNo.ReplaceAllString(id[strings.LastIndex(id, "/")+1:], ""))
}

func newNameKey(name, slug string) nameKey {
	k := nameKey{raw: name, plain: plainName(name), slug: slug}
	if Nameless(name) || len([]rune(k.plain)) < 2 {
		return nameKey{raw: name, slug: slug}
	}
	k.han = strings.Join(chat.HanRE.FindAllString(name, -1), "")
	r := []rune(k.han)
	if len(r) == 3 || len(r) == 4 {
		k.given = string(r[len(r)-2:])
	}
	for _, w := range chat.LatinRE.FindAllString(name, -1) {
		k.words = append(k.words, plainName(w))
	}
	if k.plain == k.han && len(r) <= 3 {
		k.sound = syllables(slug, len(r))
	}
	return k
}

// nameAlike 比兩個名字有多像，順便說為什麼。
func nameAlike(a, b nameKey) (float64, string) {
	if a.plain == "" || b.plain == "" {
		return 0, ""
	}
	if nameForm(a.plain) == nameForm(b.plain) {
		return ptSame, "兩邊的名字一樣"
	}
	if len([]rune(a.han)) >= 3 && nameForm(a.han) == nameForm(b.han) {
		return ptFull, "中文名字一樣"
	}
	if len(a.words) >= 2 && len(a.words) == len(b.words) && (a.han == "" || b.han == "") {
		if slices.Equal(a.words, b.words) {
			return ptGiven, "英文名字一樣"
		}
		if x, y := slices.Sorted(slices.Values(a.words)), slices.Sorted(slices.Values(b.words)); slices.Equal(x, y) {
			return ptFull, "名字只是前後順序不同"
		}
	}
	for _, x := range [][2]nameKey{{a, b}, {b, a}} {
		s, l := x[0], x[1] // l 是比較完整的那個
		if g := l.given; g != "" {
			if nameForm(s.han) == nameForm(g) {
				return ptGiven, "「" + l.raw + "」去掉姓就是「" + g + "」"
			}
			if r := []rune(nameForm(s.han)); len(r) == 2 {
				in := func(c rune) bool { return strings.ContainsRune(nameForm(g), c) }
				if strings.ContainsRune("小阿", r[0]) && in(r[1]) || r[0] == r[1] && in(r[0]) || strings.ContainsRune("哥姐姊弟妹仔寶", r[1]) && in(r[0]) {
					return ptNick, "「" + s.han + "」可能是「" + l.raw + "」的小名"
				}
			}
		}
		if s.han == "" {
			if v := sounds(s.plain, l.sound); v > 0 {
				return v, "「" + s.raw + "」唸起來就是「" + l.raw + "」"
			}
		}
	}
	for _, w := range a.words {
		if len(w) >= 4 && slices.Contains(b.words, w) {
			return ptNick, "名字裡都有「" + strings.ToUpper(w[:1]) + w[1:] + "」"
		}
	}
	return 0, ""
}

var syllableRE = regexp.MustCompile(`^(zh|ch|sh|[bpmfdtnlgkhjqxrzcsyw])?(iang|iong|uang|ang|eng|ing|ong|ian|iao|uai|uan|ai|ei|ao|ou|an|en|in|un|ia|ie|iu|ua|uo|ui|ue|er|[aoeiuv])$`)

// syllables 把連在一起的拼音切成 n 個字，切不開就是 nil。
func syllables(s string, n int) []string {
	if n == 0 || s == "" {
		return nil
	}
	for l := min(6, len(s)); l > 0; l-- {
		if !syllableRE.MatchString(s[:l]) {
			continue
		}
		if n == 1 && l == len(s) {
			return []string{s}
		}
		if more := syllables(s[l:], n-1); more != nil {
			return append([]string{s[:l]}, more...)
		}
	}
	return nil
}

// sounds 看英文名是不是中文名的拼音。台灣人的護照大多用威妥瑪拼音，兩種都試。
func sounds(latin string, sound []string) float64 {
	if len(sound) < 2 {
		return 0
	}
	for _, spell := range []func(string) string{func(s string) string { return s }, wade} {
		g := spell(sound[len(sound)-2]) + spell(sound[len(sound)-1])
		if len(sound) == 3 {
			if f := spell(sound[0]); latin == f+g || latin == g+f {
				return ptFull
			}
		}
		if len(g) >= 6 && (strings.HasPrefix(latin, g) || strings.HasSuffix(latin, g)) {
			return ptGiven
		}
	}
	return 0
}

var wadeWhole = map[string]string{"zhi": "chih", "chi": "chih", "shi": "shih", "ri": "jih", "zi": "tzu", "ci": "tzu", "si": "ssu", "ge": "ko", "ke": "ko", "he": "ho", "e": "o", "you": "yu", "yan": "yen", "yi": "yi", "gui": "kuei", "kui": "kuei", "guo": "kuo", "kuo": "kuo", "shuo": "shuo"}

// wade 把一個字的漢語拼音換成威妥瑪，省略撇號，護照上也是這樣寫。
func wade(p string) string {
	if w := wadeWhole[p]; w != "" {
		return w
	}
	head, rest := "", p
	for _, x := range [][2]string{{"zh", "ch"}, {"ch", "ch"}, {"sh", "sh"}, {"x", "hs"}, {"q", "ch"}, {"j", "ch"}, {"z", "ts"}, {"c", "ts"}, {"b", "p"}, {"d", "t"}, {"g", "k"}, {"r", "j"}} {
		if s, ok := strings.CutPrefix(p, x[0]); ok {
			head, rest = x[1], s
			break
		}
	}
	switch {
	case strings.HasSuffix(rest, "ong"):
		rest = strings.TrimSuffix(rest, "ong") + "ung"
	case strings.HasSuffix(rest, "ian"):
		rest = strings.TrimSuffix(rest, "ian") + "ien"
	case strings.HasSuffix(rest, "ie"), strings.HasSuffix(rest, "ue"), rest == "ye":
		rest += "h"
	case strings.HasSuffix(rest, "uo"):
		rest = strings.TrimSuffix(rest, "uo") + "o"
	}
	return head + rest
}

// ---------- 打字習慣 ----------

func classOf(r rune) int {
	switch {
	case r >= 0x4e00 && r <= 0x9fff || r >= 'ㄅ' && r <= 'ㄩ':
		return 1
	case unicode.IsLetter(r):
		return 2
	case unicode.IsDigit(r) || unicode.IsSpace(r):
		return 0
	}
	return 3
}

// pieces 是一句話裡的一到三個字、英文字、標點和表情，還有每一段的最後一個字。
func pieces(s string, add func([]rune, bool)) {
	r := []rune(strings.ToLower(s))
	for i := 0; i < len(r); {
		c, j := classOf(r[i]), i+1
		for j < len(r) && classOf(r[j]) == c {
			j++
		}
		h := r[i:j]
		if c == 1 {
			for n := 1; n <= 3; n++ {
				for k := 0; k+n <= len(h); k++ {
					add(h[k:k+n], false)
				}
			}
			add(h[len(h)-1:], true)
		} else if c > 1 {
			add(h, false)
		}
		i = j
	}
}

func hashOf(r []rune, end bool) uint32 {
	h := uint32(2166136261)
	if end {
		h ^= 97
	}
	for _, c := range r {
		h = (h ^ uint32(c)) * 16777619
		h ^= h >> 15
	}
	return h
}

// voice 把對方的用字變成一組比重：少人用、他常用的最重。
func voice(ps []*twin) {
	parallel(len(ps), func(i int) {
		ps[i].gram = map[uint32]float32{}
		seen := map[uint32]bool{}
		for _, t := range ps[i].texts {
			clear(seen)
			pieces(t, func(r []rune, end bool) { seen[hashOf(r, end)] = true })
			for g := range seen {
				ps[i].gram[g]++
			}
		}
	})
	df := map[uint32]int{}
	for _, p := range ps {
		for g := range p.gram {
			df[g]++
		}
	}
	parallel(len(ps), func(i int) {
		p, sum := ps[i], 0.0
		for g, n := range p.gram {
			if df[g] < 2 || df[g] == len(ps) {
				delete(p.gram, g)
				continue
			}
			w := (1 + math.Log(float64(n))) * math.Log(float64(len(ps))/float64(df[g]))
			p.gram[g] = float32(w)
			sum += w * w
		}
		for g := range p.gram {
			p.gram[g] /= float32(math.Sqrt(sum))
		}
	})
}

// closeness 找出打字特別像的兩個對象，回傳加幾分；很不像的是負的。
// 每個人跟大家的相似度高低不一，所以看的是比他跟其他人像多少（幾個標準差）。
func closeness(ps []*twin) map[[2]int]float64 {
	var at []int
	var vs []*twin
	for i, p := range ps {
		if p.n >= minVoice {
			at, vs = append(at, i), append(vs, p)
		}
	}
	voice(vs)
	n := len(vs)
	x := make([][]float64, n)
	mean, dev, crowd := make([]float64, n), make([]float64, n), make([]int, n)
	parallel(n, func(i int) {
		x[i] = make([]float64, n)
		for j := range i { // 只算一次再抄過去：加的順序不同，小數會差一點點
			if vs[i].shares(vs[j]) {
				x[i][j] = math.NaN()
				continue
			}
			a, b := vs[i].gram, vs[j].gram
			if len(b) < len(a) {
				a, b = b, a
			}
			var sum float32
			for g, w := range a {
				sum += w * b[g]
			}
			x[i][j] = float64(sum)
		}
	})
	parallel(n, func(i int) {
		for j := range n {
			v := x[max(i, j)][min(i, j)]
			if i == j || math.IsNaN(v) {
				continue
			}
			mean[i] += v
			dev[i] += v * v
			crowd[i]++
		}
		if c := float64(crowd[i]); c > 0 {
			mean[i] /= c
			dev[i] = math.Sqrt(max(dev[i]/c-mean[i]*mean[i], 1e-12))
		}
	})
	z := func(i, j int) float64 {
		i, j = max(i, j), min(i, j)
		if i == j || crowd[i] < minCrowd || crowd[j] < minCrowd || math.IsNaN(x[i][j]) {
			return math.Inf(-1)
		}
		return ((x[i][j]-mean[i])/dev[i] + (x[i][j]-mean[j])/dev[j]) / 2
	}
	top := make([][2]float64, n) // 最像和第二像
	parallel(n, func(i int) {
		top[i] = [2]float64{math.Inf(-1), math.Inf(-1)}
		for j := range n {
			if v := z(i, j); v > top[i][0] {
				top[i] = [2]float64{v, top[i][0]}
			} else if v > top[i][1] {
				top[i][1] = v
			}
		}
	})
	out := map[[2]int]float64{}
	for i := range n {
		for j := i + 1; j < n; j++ {
			v := z(i, j)
			if math.IsInf(v, -1) {
				continue
			}
			full := vs[i].n >= fullVoice && vs[j].n >= fullVoice
			gap := -1.0
			if v == top[i][0] && v == top[j][0] {
				gap = v - max(top[i][1], top[j][1])
			}
			k := [2]int{at[i], at[j]}
			switch {
			case full && gap >= 1.5 && v >= 3.5 && broad(vs[i], vs[j]):
				out[k] = ptStyle
			case gap >= 2 && v >= 4 && broad(vs[i], vs[j]):
				out[k] = ptStyle2
			case v >= 2:
				out[k] = ptHint
			case full && v < 0:
				out[k] = -ptGiven
			}
		}
	}
	return out
}

// broad 是兩邊像在很多地方，不是剛好都轉過同一句話、或愛用同一個怪字。
func broad(a, b *twin) bool {
	var sum, square float64
	for g, w := range a.gram {
		c := float64(w * b.gram[g])
		sum += c
		square += c * c
	}
	return sum*sum >= minBroad*square // 相當於平均靠幾個詞撐起來的
}

// habits 說兩邊哪裡像。私密的人只說像，不寫出用了什麼詞。
func habits(lp *lang.Pack, a, b *twin) string {
	const like = "對方打字的習慣很像"
	if a.private || b.private {
		return like
	}
	count := func(p *twin) map[string]int {
		m := map[string]int{}
		for _, t := range p.texts {
			seen := map[string]bool{}
			pieces(t, func(r []rune, end bool) {
				if !end && len(r) >= 2 && len(r) <= 8 {
					seen[string(r)] = true
				}
			})
			for w := range seen {
				m[w]++
			}
		}
		return m
	}
	x, y := count(a), count(b)
	ps := pickPhrases(lp, func(add func(string, int, float64, Phrase)) {
		for w, n := range x {
			if k := min(n, y[w]); k >= 3 {
				h := hashOf([]rune(w), false)
				add(w, n+y[w], float64(a.gram[h])*float64(b.gram[h]), Phrase{Word: w})
			}
		}
	}, 3)
	var ws []string
	for _, p := range ps {
		ws = append(ws, "「"+p.Word+"」")
	}
	if len(ws) < 2 {
		return like
	}
	return like + "，都常打" + strings.Join(ws, "")
}
