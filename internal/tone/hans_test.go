package tone_test

// 寫簡體的人：分析結果的基準，和查文章的幾個要求。資料全部虛構。

import (
	"slices"
	"strings"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/lang"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

// polishFrom 跟 core 的一樣：AI 味加起來到這麼多才請 AI 改。
const polishFrom = 2

func TestGoldenHans(t *testing.T) {
	fixZone(t)
	dir := t.TempDir()
	if err := tonetest.WriteHans(dir); err != nil {
		t.Fatal(err)
	}
	lib, err := chat.Load([]string{dir}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := tone.Analyze(lib, tone.Options{Now: goldenNow})
	if err != nil {
		t.Fatal(err)
	}
	if r.Lang != lang.ZhHans {
		t.Fatalf("選到 %q", r.Lang)
	}
	golden(t, "hans", map[string]any{
		"result": r,
		"dots":   r.Dots,
		"mine":   r.Writing.Style.Mine(r.Lang),
		"never":  r.Writing.Style.Never(r.Lang),
		"sniff":  sniffAll(tonetest.HansAIPost, tone.Look{Style: &r.Writing.Style, Place: tone.PlaceOf("blog"), Lang: r.Lang}),
	})
	for _, p := range []string{"blog", "fb", "threads"} {
		k := tone.Look{Style: &r.Writing.Style, Place: tone.PlaceOf(p), Lang: r.Lang}
		if got := tone.Sniff(tonetest.HansHumanPost, k); tone.Smelly(got) >= polishFrom {
			t.Errorf("%s：人寫的被抓到 %+v", p, got)
		}
	}
}

func rules(text string, k tone.Look) (out []string) {
	for _, s := range tone.Sniff(text, k) {
		out = append(out, s.Rule)
	}
	return out
}

func TestHansSniff(t *testing.T) {
	k := tone.Look{Place: tone.PlaceOf("blog"), Lang: lang.ZhHans}
	if got := tone.Sniff(tonetest.HansHumanPost, k); tone.Smelly(got) >= polishFrom {
		t.Errorf("人寫的被抓到 %+v", got)
	}
	got := rules(tonetest.HansAIPost, k)
	for _, r := range []string{tone.RuleContrast, tone.RuleOpen, tone.RuleClose, tone.RuleReveal, tone.RuleEmoji, tone.RuleBuddy} {
		if !slices.Contains(got, r) {
			t.Errorf("AI 寫的沒抓到 %s：%v", r, got)
		}
	}
	// 自然的句子不要中
	for _, s := range []string{"他说：“好。”我们就走了。", "当然，也有缺点。", "从家到公司要一个小时。", "这台电脑记忆体验很好，软体动物也看了。", "我在中国中部长大。"} {
		if got := tone.Sniff(s, k); len(got) > 0 {
			t.Errorf("%q 不該抓到 %+v", s, got)
		}
	}
	// 台灣用語和繁體字
	for s, rule := range map[string]string{"上网路上很多人这么说。": tone.RuleTaiwan, "我把档案存到随身碟了。": tone.RuleTaiwan, "我读国中的时候很瘦。": tone.RuleTaiwan, "这個很好用。": tone.RuleTraditional} {
		if got := rules(s, k); !slices.Contains(got, rule) {
			t.Errorf("%q 沒抓到 %s：%v", s, rule, got)
		}
	}
	// 繁中使用者混進簡體字照樣抓
	if got := rules("这個很好用。", tone.Look{Place: tone.PlaceOf("blog"), Lang: lang.Default}); !slices.Contains(got, tone.RuleChina) {
		t.Errorf("繁中沒抓到簡體字：%v", got)
	}
}

func TestHansFixMarks(t *testing.T) {
	for in, want := range map[string]string{
		"他说“不要”，‘好’吧。":  "他说“不要”，‘好’吧。",
		"他说「不要」『好』":     "他说“不要”‘好’",
		"好累,明天再说.":      "好累，明天再说。",
		"他说\"不要\"!":     "他说“不要”！",
		"然后…就没了...真的……": "然后……就没了……真的……",
		"`a,b` 和「c,d」":  "`a,b` 和“c,d”",
	} {
		if got, _ := tone.FixMarks(in, nil, lang.ZhHans); got != want {
			t.Errorf("FixMarks(%q) = %q，應該是 %q", in, got, want)
		}
	}
	for _, s := range []string{tonetest.HansHumanPost, tonetest.HansAIPost} {
		if got, _ := tone.FixMarks(s, nil, lang.ZhHans); strings.ContainsAny(got, "「」") {
			t.Errorf("出現了直角引號：%s", got)
		}
	}
}
