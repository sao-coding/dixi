package tone

import (
	"math/rand/v2"
	"regexp"
	"regexp/syntax"
	"slices"
	"strings"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/lang"
)

// 自己看字的那些判斷，要跟它取代的正規表示式一模一樣。
func TestFastSameAsRegexp(t *testing.T) {
	alpha := []rune("abwWxXdDsSkKſK 　。，,?？!！~～…..哈笑死好啊我ㄅㄆㄩㄪ⺀々〇é×'’蛤嗎呢寶貝老公哈哈哈囉^=＝>＞<:DP3()/_TQqOorzuU0bByhH😂🥺❤⭐⭕✨🏽🇹🇼\u20e3\ufe0f#1０@:\n\t-_路街")
	r := rand.New(rand.NewPCG(1, 2))
	same := map[string]struct {
		re *regexp.Regexp
		f  func(string) bool
	}{
		"emoji": {regexp.MustCompile(`[\x{1F300}-\x{1F3FA}\x{1F400}-\x{1FAFF}\x{2600}-\x{27BF}\x{2B50}\x{2B55}]|[\x{1F1E6}-\x{1F1FF}]{2}|[0-9#*]\x{fe0f}?\x{20e3}`), lang.HasEmoji},
		"xd":    {regexp.MustCompile(`(?i)xd`), lang.XD},
		"www":   {regexp.MustCompile(`(?i)w{2,}`), lang.WW},
		"英文":    {regexp.MustCompile(`(?i)[a-z]{2,}`), lang.TwoLatin},
		"空白":    {regexp.MustCompile(`\p{Han} +\p{Han}`), lang.Spaced},
		"刪節":    {regexp.MustCompile(`…|\.\.\.`), func(s string) bool { return Hits("", "punct.ellipsis", s) }},
		"注音":    {regexp.MustCompile(`[ㄅ-ㄩ]`), func(s string) bool { return Hits("", "zhuyin", s) }},
	}
	runs := regexp.MustCompile(`[\p{Han}ㄅ-ㄩ]+`)
	for range 200000 {
		var b strings.Builder
		for range r.IntN(12) {
			b.WriteRune(alpha[r.IntN(len(alpha))])
		}
		s := b.String()
		for name, x := range same {
			if x.re.MatchString(s) != x.f(s) {
				t.Fatalf("%s 不一樣：%q", name, s)
			}
		}
		var got []string
		phraseRuns(s, func(x string) { got = append(got, x) })
		if !slices.Equal(got, runs.FindAllString(s, -1)) {
			t.Fatalf("詞段不一樣：%q %q", s, got)
		}
		if defaultLang().Asks(s) != askRE.MatchString(s) {
			t.Fatalf("反問不一樣：%q", s)
		}
		var ws []string
		wordsIn(s, func(x string) { ws = append(ws, x) })
		if !slices.Equal(ws, wordRE.FindAllString(s, -1)) {
			t.Fatalf("英文字不一樣：%q %q", s, ws)
		}
		for _, x := range defaultLang().Closed {
			if x.RE.MatchString(s) && !strings.ContainsAny(s, x.Need) {
				t.Fatalf("%s 先看的字漏了：%q", x.Name, s)
			}
		}
		for _, p := range lang.All() {
			if p.Pet.MatchString(s) && !strings.ContainsAny(s, p.PetFirst) {
				t.Fatalf("%s 暱稱先看的字漏了：%q", p.ID, s)
			}
		}
		if chat.SensitiveRE.MatchString(s) && !strings.ContainsAny(s, chat.SensitiveFirst) {
			t.Fatalf("敏感詞先看的字漏了：%q", s)
		}
	}
}

// SensitiveRE 每一種寫法開頭的字都要在 SensitiveFirst 裡，不然會漏掉敏感話題。
func TestSensitiveFirst(t *testing.T) {
	re, err := syntax.Parse(chat.SensitiveRE.String(), syntax.Perl)
	if err != nil {
		t.Fatal(err)
	}
	var first func(*syntax.Regexp) []rune
	first = func(x *syntax.Regexp) []rune {
		switch x.Op {
		case syntax.OpLiteral:
			return x.Rune[:1]
		case syntax.OpCharClass:
			var out []rune
			for i := 0; i < len(x.Rune); i += 2 {
				if x.Rune[i+1]-x.Rune[i] > 50 {
					t.Fatal("字的範圍太大，看不出開頭")
				}
				for r := x.Rune[i]; r <= x.Rune[i+1]; r++ {
					out = append(out, r)
				}
			}
			return out
		case syntax.OpConcat, syntax.OpCapture:
			return first(x.Sub[0])
		case syntax.OpAlternate:
			var out []rune
			for _, s := range x.Sub {
				out = append(out, first(s)...)
			}
			return out
		}
		t.Fatalf("看不懂的寫法 %v：%v", x.Op, x)
		return nil
	}
	for _, r := range first(re) {
		if !strings.ContainsRune(chat.SensitiveFirst, r) {
			t.Errorf("少了 %q", r)
		}
	}
}

var wordRE = regexp.MustCompile(`[A-Za-zÀ-ÿ]+(['’][A-Za-z]+)?`)

var askRE = regexp.MustCompile(`[?？]|[嗎呢蛤]\s*$|^蛤`)
