package tone

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"dixi/internal/chat"
	"dixi/internal/lang"
)

// 檢查一篇文章哪裡像 AI 寫的。只用程式數，不問 AI，也不送出任何內容。
// 跟寫的人自己的習慣比（Style）：他本來就會這樣寫的不算，不會的才算。沒有基準時才用預設值。

// Smell 是一處 AI 味。From、To 是它在文章裡的位置。
type Smell struct {
	Rule     string `json:"rule"`
	Text     string `json:"text"`
	Hint     string `json:"hint"` // 怎麼改，給 AI 看
	Weight   int    `json:"weight"`
	Drop     bool   `json:"drop,omitempty"` // 整句拿掉也可以
	From, To int    `json:"-"`
}

// 每一項的代號，畫面上的名稱用 lang.Name 查。
const (
	RuleContrast = lang.RuleContrast
	RuleFlat     = lang.RuleFlat
	RuleHeads    = lang.RuleHeads
	RuleList     = lang.RuleList
	RuleEmoji    = lang.RuleEmoji
	RuleBold     = lang.RuleBold
	RuleDash     = lang.RuleDash
	RuleReveal   = lang.RuleReveal
	RulePile     = lang.RulePile
	RuleChina    = lang.RuleChina
	RuleMarks    = lang.RuleMarks
	RuleOpen     = lang.RuleOpen
	RuleClose    = lang.RuleClose
	RuleBuddy    = lang.RuleBuddy
	RuleBot      = lang.RuleBot
	RuleGlue     = lang.RuleGlue
	RuleSwap     = lang.RuleSwap
	RuleStack    = lang.RuleStack
	RuleHollow   = lang.RuleHollow

	RuleTaiwan      = lang.RuleTaiwan
	RuleTraditional = lang.RuleTraditional
	RuleMarksCN     = lang.RuleMarksCN
)

// Mine 是檢查器會抓、但你自己本來就會講的。
func (st *Style) Mine(id string) (out []string) {
	slop := &lang.Get(id).Slop
	for _, w := range slices.Concat(slop.Buddy, slop.Hollow) {
		if st.Uses(w) {
			out = append(out, w)
		}
	}
	return out[:min(len(out), 8)]
}

// Never 是 AI 很愛用、你不會用的寫法，寫初稿之前就先講。
func (st *Style) Never(id string) (out []string) {
	slop := &lang.Get(id).Slop
	for _, p := range slop.Probes {
		if p.Say != "" && !st.Uses(p.Key) {
			out = append(out, p.Say)
		}
	}
	var ws []string
	for _, w := range slop.Buddy {
		if !st.Uses(w) && len(ws) < 6 {
			ws = append(ws, w)
		}
	}
	if len(ws) > 0 {
		out = append(out, slop.NeverBuddy(ws))
	}
	return out
}

// Look 是檢查時要知道的事。
type Look struct {
	Style *Style // 寫的人的基準，nil 是沒有
	Place Place
	Given string // 他自己給的話和素材。原本就是他講的，不算 AI 味
	Lang  string // 寫的人用哪一包（Result.Lang），看的是人不是文章的字形
}

// ---------- 把文章切開 ----------

type lineKind int

const (
	textLine lineKind = iota
	headLine
	itemLine
	codeLine
	blankLine
)

type row struct {
	from, to int
	kind     lineKind
}

// sent 是一句。size 是幾個字，不含標點。
type sent struct {
	from, to, size int
	para           int // 第幾段
}

var (
	itemRE = regexp.MustCompile(`^\s*([-*•‧●▪◆–]\s+|\d{1,2}[.、)）]\s*|[①-⑳])`)
	boldRE = regexp.MustCompile(`\*\*[^*\n]+\*\*`)
)

func rows(lp *lang.Pack, s string) (out []row) {
	code := false
	for at := 0; at <= len(s); {
		end := strings.IndexByte(s[at:], '\n')
		if end < 0 {
			end = len(s)
		} else {
			end += at
		}
		l, k := s[at:end], textLine
		switch t := strings.TrimSpace(l); {
		case strings.HasPrefix(t, "```"):
			k, code = codeLine, !code
		case code:
			k = codeLine
		case t == "":
			k = blankLine
		case strings.HasPrefix(t, "|") || strings.HasPrefix(t, "<") || strings.HasPrefix(t, "!["):
			k = codeLine // 表格、HTML、圖片都不是在講話
		case lp.Slop.Head.MatchString(l):
			k = headLine
		case itemRE.MatchString(l) || leadEmoji(t):
			k = itemLine
		}
		out = append(out, row{at, end, k})
		at = end + 1
	}
	return out
}

// leadEmoji 是這一行開頭就是 emoji，後面還有字。
func leadEmoji(l string) bool {
	n := lang.EmojiLen(l)
	return n > 0 && !lang.KeyBase(rune(l[0])) && chat.RuneLen(strings.TrimSpace(l[n:])) >= 2
}

// shield 把程式碼、網址、引號裡的字換成一樣長的方塊，樣式比不到，位置也不會跑掉。
func shield(lp *lang.Pack, s string, rs []row) string {
	b := []byte(s)
	cover := func(from, to int) {
		for i := from; i < to; {
			_, n := utf8.DecodeRuneInString(s[i:])
			if n == 3 {
				copy(b[i:], "■")
			} else {
				for j := range n {
					b[i+j] = 'x'
				}
			}
			i += n
		}
	}
	for _, r := range rs {
		if r.kind == codeLine {
			cover(r.from, r.to)
			continue
		}
		for _, m := range lp.Slop.Shield.FindAllStringIndex(s[r.from:r.to], -1) {
			from, to := r.from+m[0], r.from+m[1]
			if r, n := utf8.DecodeRuneInString(s[from:]); strings.ContainsRune("「『“‘", r) { // 引號本身留著
				from, to = from+n, to-n
			}
			cover(from, to)
		}
	}
	return string(b)
}

func Size(s string) (n int) {
	word := false
	for _, r := range s {
		latin := r < 0x2E80 && (unicode.IsLetter(r) || unicode.IsDigit(r))
		if latin && !word || !latin && (unicode.IsLetter(r) || r == '■') {
			n++
		}
		word = latin
	}
	return n
}

func split(lp *lang.Pack, s string, rs []row) (out []sent) {
	para := 0
	for _, r := range rs {
		if r.kind != textLine {
			continue
		}
		para++
		at := r.from
		put := func(end int) {
			for at < end && (s[at] == ' ' || s[at] == '\t') {
				at++
			}
			if n := Size(s[at:end]); n > 0 {
				out = append(out, sent{at, end, n, para})
			}
			at = end
		}
		for _, m := range lp.Slop.Stop.FindAllStringIndex(s[r.from:r.to], -1) {
			if end := r.from + m[1]; end > at {
				put(end)
			}
		}
		if at < r.to {
			put(r.to)
		}
	}
	return out
}

func sentences(lp *lang.Pack, s string) []sent {
	rs := rows(lp, s)
	return split(lp, shield(lp, s, rs), rs)
}

// bareText 只留字，用來比「這句是不是他自己講過的」。
func bareText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// ---------- 檢查 ----------

// Sniff 找出文章裡像 AI 寫的地方，照位置排。
func Sniff(text string, k Look) []Smell {
	lp := lang.Get(k.Lang)
	slop := &lp.Slop
	hints := slop.Hints
	st := k.Style
	if !st.Known() {
		st = nil
	}
	rs := rows(lp, text)
	s := shield(lp, text, rs)
	ss := split(lp, s, rs)
	given := bareText(k.Given)
	his := func(from, to int) bool { // 他自己給的原話
		x := bareText(text[from:to])
		return chat.RuneLen(x) >= 2 && strings.Contains(given, x)
	}
	var out []Smell
	add := func(rule string, weight, from, to int, hint string, drop bool) {
		for i := range out { // 同一句同一種只算一次，重的留下
			if o := &out[i]; o.Rule == rule && o.From == from && o.To == to {
				if weight > o.Weight {
					o.Weight, o.Hint = weight, hint
				}
				o.Drop = o.Drop || drop
				return
			}
		}
		out = append(out, Smell{Rule: rule, Text: strings.TrimSpace(text[from:to]), Hint: hint, Weight: weight, Drop: drop, From: from, To: to})
	}
	chars := 0
	for _, x := range ss {
		chars += x.size
	}
	for _, r := range rs {
		if r.kind == itemLine {
			chars += Size(s[r.from:r.to])
		}
	}
	// 條列裡的句子也要看句型和用詞，只是不拿來算長短
	all := slices.Clone(ss)
	for _, r := range rs {
		if r.kind == itemLine || r.kind == headLine {
			all = append(all, sent{from: r.from, to: r.to, para: -1})
		}
	}
	paras := 0
	if len(ss) > 0 {
		paras = ss[len(ss)-1].para
	}

	// 句型
	end := len(ss) // 最後整行都是主題標籤的不算結尾
	for end > 0 && strings.HasPrefix(strings.TrimSpace(s[ss[end-1].from:ss[end-1].to]), "#") {
		end--
	}
	weak := []sent{}
	for i, x := range all {
		line := s[x.from:x.to]
		first, last := i < 2 && x.para == 1, x.para > 0 && end >= 3 && i >= end-2 && i < end
		for _, p := range slop.Probes {
			if !strings.ContainsAny(line, p.First) || st.Uses(p.Key) {
				continue
			}
			m := p.RE.FindStringIndex(line)
			if m == nil || his(x.from+m[0], x.from+m[1]) || p.RE.MatchString(k.Given) { // 他交代的話裡就這樣寫，或就是要這個
				continue
			}
			switch p.Rule {
			case RuleOpen:
				if !first {
					continue
				}
			case RuleClose:
				if !last && !(p.Key == "cta" && end >= 5 && i >= end-4 && i < end) { // 叫人留言常常放在倒數第三、四句
					continue
				}
			case RulePile:
				if st != nil && st.Marks[slop.ListMark] >= 6 { // 他聊天就很愛用頓號
					continue
				}
			}
			if p.Key == "contrast2" {
				weak = append(weak, x)
				continue
			}
			add(p.Rule, p.Weight, x.from, x.to, p.Hint, p.Rule == RuleClose || p.Rule == RuleBot || p.Rule == RuleOpen)
		}
	}
	// 一句話拆成兩句寫的對比也算
	for i := 0; i+1 < len(ss); i++ {
		a, b := s[ss[i].from:ss[i].to], strings.TrimSpace(s[ss[i+1].from:ss[i+1].to])
		if ss[i].para != ss[i+1].para {
			continue
		}
		if split, sure := slop.SplitContrast(a, ss[i].size, b); split && !st.Uses("contrast") && !st.Uses("contrast2") && !his(ss[i].from, ss[i].to) {
			if x := (sent{from: ss[i].from, to: ss[i+1].to}); sure {
				add(RuleContrast, 3, x.from, x.to, hints.Contrast, false)
			} else {
				weak = append(weak, x)
			}
		}
	}
	if len(weak) >= 2 { // 真人也會講「不是我不想去，是真的沒空」，一次不算
		for _, x := range weak {
			add(RuleContrast, 2, x.from, x.to, hints.Contrast, false)
		}
	}

	// 結尾問大家
	if n := end; n >= 4 && !st.Uses("cta") {
		x := ss[n-1]
		if slop.AsksReader(s[x.from:x.to]) && !his(x.from, x.to) {
			add(RuleClose, 2, x.from, x.to, hints.AskReader, true)
		}
	}
	// 開頭把題目再講一次
	if len(ss) > 0 {
		x := ss[0]
		l := s[x.from:x.to]
		if slop.Restate.FindString(l) != "" && shared(l, k.Given) >= 0.5 {
			add(RuleOpen, 2, x.from, x.to, hints.Restate, true)
		}
	}

	// 用詞
	words := func(ws []string, rule string, weight int, excuse *regexp.Regexp, hint func(string) string) {
		for _, x := range all {
			line := s[x.from:x.to]
			if excuse != nil {
				line = excuse.ReplaceAllString(line, " ")
			}
			for _, w := range ws {
				if strings.Contains(line, w) && !st.Uses(w) && !strings.Contains(given, bareText(w)) {
					add(rule, weight, x.from, x.to, hint(w), false)
					line = strings.ReplaceAll(line, w, "")
				}
			}
		}
	}
	words(slop.Hollow, RuleHollow, 1, nil, slop.HollowHint)
	words(slop.Buddy, RuleBuddy, slop.BuddyWeight, nil, slop.BuddyHint)
	words(slop.RegionalKeys, slop.RegionalRule, 2, slop.Excuse, slop.RegionalHint)
	for _, x := range all {
		if i := strings.IndexAny(s[x.from:x.to], slop.Foreign); i >= 0 {
			r, _ := utf8.DecodeRuneInString(s[x.from+i:])
			add(slop.ForeignRule, 2, x.from, x.to, slop.ForeignHint(r), false)
		}
	}

	// 標點
	if st == nil || st.Half < 50 {
		for _, x := range all {
			if _, n := FixMarks(text[x.from:x.to], nil, k.Lang); n > 0 {
				add(slop.MarksRule, 1, x.from, x.to, hints.Marks, false)
			}
		}
	}
	over := func(rule, mark string, usual float64, free int, hint string) {
		var hit []sent
		for _, x := range all {
			if strings.Contains(s[x.from:x.to], mark) && !his(x.from, x.to) {
				hit = append(hit, x)
			}
		}
		allow := usual * float64(chars) / 1000
		if st != nil {
			if allow = st.Marks[mark] * float64(chars) / 1000; st.Marks[mark] >= 0.3 { // 平常就會用的，短文裡出現一次不奇怪
				allow = max(allow, 1)
			}
		}
		if float64(len(hit)) > max(allow, float64(free)) {
			for _, x := range hit {
				add(rule, 2, x.from, x.to, hint, false)
			}
		}
	}
	over(RuleDash, "—", 0.5, slop.DashFree, hints.Dash)

	// 版面
	var heads, items, bolds []row
	lines, emojis := 0, 0
	for _, r := range rs {
		switch r.kind {
		case headLine:
			heads = append(heads, r)
		case itemLine:
			items = append(items, r)
			l := strings.TrimSpace(text[r.from:r.to])
			if l = strings.TrimSpace(itemRE.ReplaceAllString(l, "")); leadEmoji(l) {
				emojis++
			}
		}
		if r.kind != blankLine && r.kind != codeLine {
			lines++
		}
		if r.kind == textLine || r.kind == itemLine {
			for range boldRE.FindAllString(text[r.from:r.to], -1) {
				bolds = append(bolds, r)
			}
		}
	}
	title := 0
	if len(heads) > 0 && !k.Place.Social && strings.TrimSpace(text[:heads[0].from]) == "" {
		title = 1 // 文章的標題不算小標題
	}
	if n, allow := len(heads)-title, int(k.Place.Heads*float64(chars)/1000+0.5); n > max(allow, map[bool]int{true: 0, false: 1}[k.Place.Social]) {
		for _, r := range heads[title:] {
			add(RuleHeads, 1, r.from, r.to, hints.Heads(max(allow, 0)), true)
		}
	}
	block := func(rs []row) (from, to int) { return rs[0].from, rs[len(rs)-1].to }
	runs := func(hits []row) (out [][]row) { // 中間只隔空行的算同一塊
		for _, r := range hits {
			if n := len(out) - 1; n >= 0 && strings.TrimSpace(text[out[n][len(out[n])-1].to:r.from]) == "" {
				out[n] = append(out[n], r)
			} else {
				out = append(out, []row{r})
			}
		}
		return out
	}
	if emojis >= 2 && emojis*2 >= len(items) {
		for _, b := range runs(items) {
			from, to := block(b)
			add(RuleEmoji, 3, from, to, hints.Emoji, false)
		}
	}
	if len(items) >= 3 && float64(len(items)) > k.Place.List*float64(lines) {
		for _, b := range runs(items) {
			if from, to := block(b); len(b) >= 2 && !his(from, to) {
				add(RuleList, 2, from, to, hints.List, false)
			}
		}
	}
	if float64(len(bolds)) > max(k.Place.Bold*float64(chars)/1000, map[bool]float64{true: 0, false: 2}[k.Place.Social]) {
		for _, r := range bolds {
			add(RuleBold, 1, r.from, r.to, hints.Bold, false)
		}
	}

	// 節奏
	if from, to, ok := tooFlat(ss, st); ok {
		add(RuleFlat, 2, from, to, hints.Flat, false)
	}
	// 每段都用接話開頭
	var glued []sent
	for i, x := range ss {
		if i > 0 && x.para == ss[i-1].para || x.para == 1 {
			continue
		}
		m := slop.Glue.FindString(s[x.from:x.to])
		if m != "" && !st.Uses(m) {
			glued = append(glued, x)
		}
	}
	if len(glued) >= 2 && len(glued)*4 >= paras {
		for _, x := range glued {
			add(RuleGlue, 1, x.from, x.to, hints.Glue, false)
		}
	}
	// 硬換詞
	for _, g := range slop.SwapGroups {
		var used []string
		var where []sent
		own := 0
		for _, w := range g {
			if st.Uses(w) {
				own++
			}
			for _, x := range all {
				if strings.Contains(s[x.from:x.to], w) && !strings.Contains(given, w) {
					used, where = append(used, w), append(where, x)
					break
				}
			}
		}
		if len(used) >= 3 && own < 3 {
			for i, x := range where[1:] {
				add(RuleSwap, 1, x.from, x.to, slop.SwapHint(used[0], used[i+1]), false)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b Smell) int { return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(b.Weight, a.Weight)) })
	return out
}

const (
	usualCV  = 0.4 // 沒有基準時，長短落差比這小就算太平均。研究裡 AI 是 0.41 到 0.55、真人 0.54 到 0.67
	flatLine = 8   // 少於這麼多句，看不出節奏
)

// tooFlat 看句子是不是都差不多長，回傳最平的那幾句。
func tooFlat(ss []sent, st *Style) (from, to int, ok bool) {
	if len(ss) < flatLine {
		return 0, 0, false
	}
	limit := usualCV
	if st.Rhythmic() { // 他自己講話落差大，就要求大一點；本來就很平均的不強求
		limit = min(max(st.CV*0.65, 0.25), 0.48)
	}
	var lens []int
	for _, x := range ss {
		lens = append(lens, x.size)
	}
	if _, cv := spread(lens); cv >= limit {
		return 0, 0, false
	}
	best, at := 9.0, 0
	for i := 0; i+3 <= len(ss); i++ {
		if ss[i].para != ss[i+2].para {
			continue
		}
		if _, cv := spread(lens[i : i+3]); cv < best {
			best, at = cv, i
		}
	}
	if best > 8 { // 一句一段的，就拿最平的相鄰三句
		for i := 0; i+3 <= len(ss); i++ {
			if _, cv := spread(lens[i : i+3]); cv < best {
				best, at = cv, i
			}
		}
	}
	return ss[at].from, ss[at+2].to, true
}

// shared 是 a 的兩字詞有幾成在 b 裡。
func shared(a, b string) float64 {
	n, hit := 0, 0
	for g := range PairsIn(a) {
		if n++; strings.Contains(b, g) {
			hit++
		}
	}
	return float64(hit) / float64(max(1, n))
}

func PairsIn(s string) map[string]bool {
	out := map[string]bool{}
	for _, h := range chat.HanRE.FindAllString(s, -1) {
		r := []rune(h)
		for i := 0; i+1 < len(r); i++ {
			out[string(r[i:i+2])] = true
		}
	}
	return out
}

// Smelly 是這些 AI 味加起來多重。
func Smelly(xs []Smell) (n int) {
	for _, x := range xs {
		n += x.Weight
	}
	return n
}

// FixMarks 把標點換成 id 那一包的打法（繁中是半形改全形、中國式引號改「」；簡中反過來用“”），回傳換了幾個。
// 程式自己改就好，不用問 AI。平常就打半形的人不改。
func FixMarks(s string, st *Style, id string) (string, int) {
	if st.Known() && st.Half >= 50 || !utf8.ValidString(s) {
		return s, 0
	}
	lp := lang.Get(id)
	hid := shield(lp, s, rows(lp, s)) // 每個字的位置跟原文一樣，被蓋住的就是不該動的
	return lp.Slop.Fix(s, hid)
}
