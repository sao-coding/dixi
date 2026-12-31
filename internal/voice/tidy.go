package voice

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"dixi/internal/lang"
	"dixi/internal/tone"
)

// tone.Style 目前只有整體頻率 Marks（兩端判定 Ends 在 tone.Profile 上），這裡對齊 tone.StyleMarkNeverPer1000。

var (
	tidyQuotePairs = [][2]rune{
		{'「', '」'},
		{'『', '』'},
		{'“', '”'},
		{'‘', '’'},
		{'"', '"'},
		{'\'', '\''},
	}
	// 這些區段裡的內容不碰：程式碼、網址、遮字代號、句子裡原本就有的引號。
	tidyShieldRE = regexp.MustCompile("`[^`\n]+`|https?://[^\\s，。！？、）」』”’\"']+|www\\.[^\\s，。！？、）」』”’\"']+|［[^［］]*］|「[^「」\n]*」|『[^『』\n]*』|“[^“”\n]*”|‘[^‘’\n]*’")
	// 連著好幾個驚嘆號壓回一個（只有「！！」列在避開清單時才做）。
	multiBangRE = regexp.MustCompile(`！{2,}`)
	// 行首可以安全拿掉的 AI 腔開頭詞。needSep 為 true 時後面一定要接標點或空白，免得砍壞實詞（例如「了解情況」）。
	safeOpeners = []struct {
		word    string
		needSep bool
	}{
		// 繁體
		{"原來如此", true},
		{"沒問題", true},
		{"聽起來", false},
		{"確實", false},
		{"的確", false},
		{"其實", false},
		{"好的", true},
		{"當然", true},
		{"沒錯", true},
		{"了解", true},
		{"嗯嗯", true},
		{"哎呀", true},
		{"太棒了", true},
		{"老實說", true},
		{"說真的", true},
		{"說實話", true},
		{"坦白說", true},
		{"哇", true},
		// 簡體
		{"原来如此", true},
		{"没问题", true},
		{"听起来", false},
		{"确实", false},
		{"的确", false},
		{"其实", false},
		{"当然", true},
		{"没错", true},
		{"老实说", true},
		{"说真的", true},
		{"说实话", true},
		{"坦白说", true},
	}
)

// Tidy 把 AI 回覆收尾：只做不會改意思的整理。
// chat 為 true 是聊天：一行切成一則、去掉多出來的外層引號、依標點習慣刪句尾「，」「。」、
// 並清掉列在 avoid 裡且不會改意思的 AI 腔詞、語助詞與符號。
// chat 為 false 是文章（代筆）：保留分段不切行、不刪句尾句號逗號，只修正標點、
// 拿掉包住整篇的外層引號，以及清掉 avoid 裡的安全 AI 腔。
func Tidy(text string, st *tone.Style, avoid []string, langID string, chat bool) string {
	s := strings.ReplaceAll(text, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	lp := lang.Get(langID)
	ac := buildAvoidSet(lp, avoid)
	dropPeriod, dropComma := rareEndMarks(st)

	s = stripOuterQuotes(s)
	if !chat {
		return tidyProse(s, st, ac, langID)
	}
	return tidyChat(s, st, ac, langID, dropPeriod, dropComma)
}

func rareEndMarks(st *tone.Style) (period, comma bool) {
	if !st.Known() {
		return false, false
	}
	return st.Marks["。"] < tone.StyleMarkNeverPer1000, st.Marks["，"] < tone.StyleMarkNeverPer1000
}

type avoidSet struct {
	openers   map[string]bool
	particles map[rune]bool
	emojis    map[string]bool
	tilde     bool
	ellipsis  bool
	multiBang bool
}

func buildAvoidSet(lp *lang.Pack, avoid []string) avoidSet {
	a := avoidSet{
		openers:   map[string]bool{},
		particles: map[rune]bool{},
		emojis:    map[string]bool{},
	}
	for _, raw := range avoid {
		w := strings.TrimSpace(raw)
		if w == "" {
			continue
		}
		switch w {
		case "～", "~":
			a.tilde = true
		case "…", "……":
			a.ellipsis = true
		case "！！", "!!":
			a.multiBang = true
		default:
			if n := lang.EmojiLen(w); n > 0 && n == len(w) {
				a.emojis[lang.Canonical(w)] = true
				continue
			}
			if r, n := utf8.DecodeRuneInString(w); n == len(w) && strings.ContainsRune(lp.Particles, r) {
				// 疑問語助詞「嗎」「吗」拿掉會改意思，不碰。
				if r != '嗎' && r != '吗' {
					a.particles[r] = true
				}
				continue
			}
			for _, op := range safeOpeners {
				if op.word == w {
					a.openers[w] = true
					break
				}
			}
		}
	}
	return a
}

func (a avoidSet) empty() bool {
	return len(a.openers) == 0 && len(a.particles) == 0 && len(a.emojis) == 0 && !a.tilde && !a.ellipsis && !a.multiBang
}

func tidyChat(s string, st *tone.Style, ac avoidSet, langID string, dropPeriod, dropComma bool) string {
	var rawLines []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			rawLines = append(rawLines, l)
		}
	}
	if len(rawLines) == 0 {
		return ""
	}
	var out []string
	for _, orig := range rawLines {
		l := stripOuterQuotes(orig)
		l, _ = tone.FixMarks(l, st, langID)
		if !ac.empty() {
			l = cleanLine(l, ac)
		}
		l = strings.TrimSpace(l)
		l = trimEndMarks(l, dropPeriod, dropComma)
		if l == "" {
			// 如果整行只剩被清掉的東西，還有別行就略過，不然留原本那行以免變成空的。
			continue
		}
		out = append(out, l)
	}
	if len(out) == 0 {
		return strings.Join(rawLines, "\n")
	}
	return strings.Join(out, "\n")
}

func tidyProse(s string, st *tone.Style, ac avoidSet, langID string) string {
	s, _ = tone.FixMarks(s, st, langID)
	if ac.empty() {
		return strings.TrimSpace(s)
	}
	lines := strings.Split(s, "\n")
	inCode := false
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "```") {
			inCode = !inCode
			continue
		}
		if inCode || t == "" || strings.HasPrefix(t, "|") || strings.HasPrefix(t, "<") || strings.HasPrefix(t, "![") {
			continue
		}
		lead := l[:len(l)-len(strings.TrimLeft(l, " \t"))]
		body := strings.TrimLeft(l, " \t")
		cleaned := cleanLine(body, ac)
		if strings.TrimSpace(cleaned) != "" {
			lines[i] = lead + cleaned
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// stripOuterQuotes 只拿掉「從頭包到尾」的成對引號；中間提前關掉的（例如「甲」跟「乙」）不動。
func stripOuterQuotes(s string) string {
	s = strings.TrimSpace(s)
	for len(s) > 0 {
		open, ow := utf8.DecodeRuneInString(s)
		closeR, cw := utf8.DecodeLastRuneInString(s)
		if ow+cw >= len(s) {
			break
		}
		matched := false
		for _, p := range tidyQuotePairs {
			if open == p[0] && closeR == p[1] {
				matched = true
				break
			}
		}
		if !matched {
			break
		}
		inner := s[ow : len(s)-cw]
		if !wrapsAll(open, closeR, inner) {
			break
		}
		next := strings.TrimSpace(inner)
		if next == "" {
			break
		}
		s = next
	}
	return s
}

func wrapsAll(open, closeR rune, inner string) bool {
	if open == closeR {
		return !strings.ContainsRune(inner, open)
	}
	depth := 1
	for _, r := range inner {
		if r == open {
			depth++
		} else if r == closeR {
			depth--
			if depth == 0 {
				return false
			}
		}
	}
	return depth == 1
}

// cleanLine 清掉一行裡避開清單上的安全符號、語助詞與開頭填充詞。
// 網址、程式碼、遮字代號和句子裡的引號不會被碰到。
func cleanLine(line string, ac avoidSet) string {
	if strings.TrimSpace(line) == "" {
		return line
	}
	type seg struct {
		text     string
		shielded bool
	}
	var segs []seg
	last := 0
	for _, m := range tidyShieldRE.FindAllStringIndex(line, -1) {
		if m[0] > last {
			segs = append(segs, seg{text: line[last:m[0]]})
		}
		segs = append(segs, seg{text: line[m[0]:m[1]], shielded: true})
		last = m[1]
	}
	if last < len(line) {
		segs = append(segs, seg{text: line[last:]})
	}
	if len(segs) == 0 {
		return line
	}
	var b strings.Builder
	for i, sg := range segs {
		if sg.shielded {
			b.WriteString(sg.text)
			continue
		}
		isEnd := i == len(segs)-1
		b.WriteString(cleanPlain(sg.text, ac, isEnd))
	}
	res := strings.TrimRight(b.String(), " \t")
	if len(ac.openers) > 0 {
		res = stripOpeners(strings.TrimLeft(res, " \t"), ac.openers)
	}
	return res
}

func cleanPlain(s string, ac avoidSet, isEnd bool) string {
	if len(ac.emojis) > 0 {
		s = dropEmojis(s, ac.emojis)
	}
	if ac.multiBang {
		s = multiBangRE.ReplaceAllString(s, "！")
	}
	if ac.tilde {
		s = dropDecorTilde(s)
		if isEnd {
			// 半形 ~ 可能是「大約」的意思（例如 ~10），只刪行尾緊接在非數字後面的。
			s = trimTrailingTilde(s)
		}
	}
	if ac.ellipsis && isEnd {
		s = trimTrailingEllipsis(s)
	}
	if len(ac.particles) > 0 {
		s = dropEndParticles(s, ac.particles, isEnd)
	}
	return s
}

func dropEmojis(s string, set map[string]bool) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if n := lang.EmojiLen(s[i:]); n > 0 {
			if set[lang.Canonical(s[i:i+n])] {
				i += n
				continue
			}
			b.WriteString(s[i : i+n])
			i += n
			continue
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		b.WriteRune(r)
		i += n
	}
	return b.String()
}

func trimTrailingTilde(s string) string {
	trimmed := strings.TrimRight(s, " \t")
	for strings.HasSuffix(trimmed, "~") {
		without := trimmed[:len(trimmed)-1]
		prev, _ := utf8.DecodeLastRuneInString(without)
		if without == "" || unicode.IsSpace(prev) || unicode.IsDigit(prev) {
			break
		}
		trimmed = strings.TrimRight(without, " \t")
	}
	return trimmed
}

func trimTrailingEllipsis(s string) string {
	trimmed := strings.TrimRight(s, " \t")
	for strings.HasSuffix(trimmed, "…") {
		without := strings.TrimSuffix(trimmed, "…")
		if strings.TrimSpace(without) == "" {
			break
		}
		trimmed = strings.TrimRight(without, " \t")
	}
	return trimmed
}

// dropDecorTilde 刪掉當裝飾用的全形「～」，但兩邊都是數字的範圍（例如「3～5點」）保留。
func dropDecorTilde(s string) string {
	rs := []rune(s)
	out := make([]rune, 0, len(rs))
	for i, r := range rs {
		if r != '～' {
			out = append(out, r)
			continue
		}
		prev := prevNonSpace(rs, i-1)
		next := nextNonSpace(rs, i+1)
		if prev >= 0 && next < len(rs) && unicode.IsDigit(rs[prev]) && unicode.IsDigit(rs[next]) {
			out = append(out, r)
		}
	}
	return string(out)
}

func dropEndParticles(s string, set map[rune]bool, isEnd bool) string {
	rs := []rune(s)
	out := make([]rune, 0, len(rs))
	for i, r := range rs {
		if !set[r] {
			out = append(out, r)
			continue
		}
		// 前面沒有實字（整句只剩一個語助詞），或是「哎呀」這類開頭詞的一部分就不刪。
		if !hasContent(out) || endsWithSafeOpener(out, r) {
			out = append(out, r)
			continue
		}
		// 只刪真正的行尾，或後面已經沒有字的「。」「！」「!」前面；句中語助詞一律保留。
		if isEnd && onlyEndStop(rs, nextNonSpace(rs, i+1)) {
			continue
		}
		out = append(out, r)
	}
	return string(out)
}

func onlyEndStop(rs []rune, from int) bool {
	for i := from; i < len(rs); i++ {
		if !unicode.IsSpace(rs[i]) && !strings.ContainsRune("。！!", rs[i]) {
			return false
		}
	}
	return true
}

func endsWithSafeOpener(out []rune, r rune) bool {
	for _, op := range safeOpeners {
		or := []rune(op.word)
		if len(or) < 2 || or[len(or)-1] != r || len(out) < len(or)-1 {
			continue
		}
		match := true
		for j := 0; j < len(or)-1; j++ {
			if out[len(out)-len(or)+1+j] != or[j] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

func prevNonSpace(rs []rune, from int) int {
	for from >= 0 && (rs[from] == ' ' || rs[from] == '\t') {
		from--
	}
	return from
}

func hasContent(rs []rune) bool {
	for _, r := range rs {
		if !unicode.IsSpace(r) && !unicode.IsPunct(r) && !unicode.IsSymbol(r) {
			return true
		}
	}
	return false
}

func nextNonSpace(rs []rune, from int) int {
	for from < len(rs) && (rs[from] == ' ' || rs[from] == '\t') {
		from++
	}
	return from
}

func stripOpeners(line string, set map[string]bool) string {
	for {
		matched := false
		for _, op := range safeOpeners {
			if !set[op.word] || !strings.HasPrefix(line, op.word) {
				continue
			}
			rest := line[len(op.word):]
			if rest == "" {
				continue
			}
			next, nw := utf8.DecodeRuneInString(rest)
			isSep := strings.ContainsRune("，,、！!。：: \t", next)
			if op.needSep && !isSep {
				continue
			}
			if isSep {
				rest = strings.TrimLeft(rest[nw:], "，,、！!。：: \t")
			}
			if !hasContent([]rune(rest)) {
				continue
			}
			line = rest
			matched = true
			break
		}
		if !matched {
			break
		}
	}
	return line
}

// trimEndMarks 刪掉本人幾乎不打的句尾「，」「。」。問號、驚嘆號、網址、小數點都不動。
func trimEndMarks(s string, dropPeriod, dropComma bool) string {
	if !dropPeriod && !dropComma {
		return s
	}
	trimmed := strings.TrimRight(s, " \t")
	for len(trimmed) > 0 {
		r, n := utf8.DecodeLastRuneInString(trimmed)
		if (r == '。' && dropPeriod) || (r == '，' && dropComma) {
			next := strings.TrimRight(trimmed[:len(trimmed)-n], " \t")
			if next == "" {
				break
			}
			trimmed = next
			continue
		}
		break
	}
	return trimmed
}
