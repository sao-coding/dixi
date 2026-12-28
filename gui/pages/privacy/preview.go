package privacy

import (
	"slices"
	"strings"
	"unicode/utf8"

	"dixi/gui/app"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 遮字只換掉送出去的內容（給 AI 的、匯出的）。畫面上一律是原文，
// 「AI 會看到」的地方用淡底標出哪些字送出去會被換掉。

var (
	hitMark = s.Of(s.Background(s.RGBA(128, 128, 128, 0.38)), s.Radius(3))
	// 自己的橘色泡泡上，灰色看不出來，改壓深色
	hitMarkMe = s.Of(s.Background(s.RGBA(0, 0, 0, 0.38)), s.Radius(3))
)

// marks 把 t 裡會被遮掉的字標出來。找法跟 chat.ApplyMasks 一樣：長的先。
func marks(t string, words []string, mark s.Attr) []ui.Span {
	words = slices.Clone(words)
	slices.SortStableFunc(words, func(a, b string) int { return len(b) - len(a) })
	hit := make([]bool, len(t))
	for _, w := range words {
		if w == "" {
			continue
		}
		for i := 0; ; {
			k := strings.Index(t[i:], w)
			if k < 0 {
				break
			}
			for j := i + k; j < i+k+len(w); j++ {
				hit[j] = true
			}
			i += k + len(w)
		}
	}
	var out []ui.Span
	for i := 0; i < len(t); {
		j := i + 1
		for j < len(t) && hit[j] == hit[i] {
			j++
		}
		x := ui.Span{Text: t[i:j]}
		if hit[i] {
			x.Style = mark
		}
		out = append(out, x)
		i = j
	}
	return out
}

func maskWords(ms []chat.Mask) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m.Word
	}
	return out
}

// SentText 是一段 AI 會看到的話：原文，會被換掉的字墊淡底。mine 是自己的泡泡，off 回報這段現在不送。
func SentText(a *app.App, t string, mine bool, off func() bool) ui.Element {
	mark := hitMark
	if mine {
		mark = hitMarkMe
	}
	return ui.Spans(func() []ui.Span {
		ms := a.State.Get().Masks
		if off != nil && off() {
			ms = nil
		}
		return marks(t, maskWords(ms), mark)
	})
}

// 一個字很常出現在普通的話裡的門檻，照真實資料的彙總數字調的：
// 常見詞在打過的訊息裡至少幾百則、超過兩成的對象都收到過，人名和綽號多半集中在少數人身上。
const (
	commonHits   = 50 // 至少幾則訊息用到
	commonSpread = 8  // 而且超過百分之幾的對象收到過
	fewPeople    = 20 // 對象比這少時看不出分散，改看占全部訊息的百分之一
)

type maskHits struct {
	sent     int      // 這次要送的內容裡有幾處
	msgs     int      // 你打過的訊息裡有幾則用到
	common   bool     // 很常出現在普通的話裡
	examples []string // 兩三句短的
}

// hitsOf 數 w 會遮到哪裡。只在本機數。
func hitsOf(a *app.App, w string) (h maskHits) {
	st := a.State.Peek()
	var sent []string
	if st.Result != nil {
		for _, p := range slices.Concat(st.Examples(), st.Questions()) {
			for _, t := range p.Context {
				sent = append(sent, t.Msgs...)
			}
			sent = append(sent, p.Reply...)
		}
	}
	for _, f := range st.Fixes {
		sent = append(sent, f.They, f.Mine)
	}
	var from []string
	for _, m := range sent {
		if n := strings.Count(m, w); n > 0 {
			h.sent += n
			from = append(from, m)
		}
	}
	dots := a.Dots.Peek()
	all, with := map[int]bool{}, map[int]bool{}
	var own []string
	for _, d := range dots {
		all[d.Who] = true
		if strings.Contains(d.Text, w) {
			h.msgs++
			with[d.Who] = true
			own = append(own, d.Text)
		}
	}
	spread := len(all) >= fewPeople && len(with)*100 >= len(all)*commonSpread
	if len(all) < fewPeople {
		spread = h.msgs*100 >= len(dots)
	}
	h.common = h.sent >= commonHits || h.msgs >= commonHits && spread
	if len(from) == 0 {
		from = own
	}
	h.examples = shortest(from, w, 3)
	return h
}

// shortest 挑幾句短的當例子。只有那幾個字的看不出是在說什麼，有別的話的先。
func shortest(ms []string, w string, n int) []string {
	var cut []string
	for _, m := range ms {
		cut = append(cut, around(strings.Join(strings.Fields(m), " "), w))
	}
	bare := func(x string) int {
		if utf8.RuneCountInString(x) < utf8.RuneCountInString(w)+2 {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(cut, func(a, b string) int {
		if d := bare(a) - bare(b); d != 0 {
			return d
		}
		return utf8.RuneCountInString(a) - utf8.RuneCountInString(b)
	})
	cut = slices.Compact(cut)
	return cut[:min(len(cut), n)]
}

// around 只留命中的字前後幾個字。
func around(m, w string) string {
	const side = 8
	i := strings.Index(m, w)
	if i < 0 {
		return m
	}
	before, after := []rune(m[:i]), []rune(m[i+len(w):])
	if len(before) > side {
		before = append([]rune("…"), before[len(before)-side:]...)
	}
	if len(after) > side {
		after = append(after[:side:side], '…')
	}
	return string(before) + w + string(after)
}

// maskPreview 是打字時下面那一塊：會遮幾處、舉幾句。
func maskPreview(a *app.App, w string) {
	h := hitsOf(a, w)
	what := ""
	switch {
	case h.sent > 0:
		what = locales.MaskPreviewSent(h.sent, say.Thousands(h.sent))
	case h.msgs > 0:
		what = locales.MaskPreviewLater(h.msgs, say.Thousands(h.msgs))
	default:
		what = locales.MaskPreviewNone()
	}
	ui.Column().Style(s.Gap(6), look.HintIn).Children(func() {
		look.Para(what).Style(look.Muted, s.FontSize(13))
		for _, e := range h.examples {
			ui.Spans(marks(e, []string{w}, hitMark)).Style(s.FontSize(13), s.LineHeight(1.5), s.Padding(6, 10), s.Radius(8), s.Background(look.Side))
		}
	})
}
