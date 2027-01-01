package voice

import (
	"strings"
	"testing"

	"dixi/internal/lang"
	"dixi/internal/tone"
)

func TestSkillPromptOnlyEndsAndUsed(t *testing.T) {
	p := tone.Profile{
		Mine:    1000,
		People:  5,
		Len:     7,
		LenOth:  12,
		Len90:   19,
		Burst:   47.3,
		Laugh:   3,
		AskBack: 33.3,
		Rates: []tone.Rate{
			{ID: lang.Period, Name: "句號", Me: 0, Others: 18},
			{ID: lang.Comma, Name: "逗號", Me: 95, Others: 40},
			{ID: lang.Question, Name: "問號", Me: 24.5, Others: 20},
		},
		Ends: []tone.HabitStat{
			tone.JudgeHabit(lang.Period, "句號", 0, 1000),
			tone.JudgeHabit(lang.Comma, "逗號", 960, 1000),
			tone.JudgeHabit(lang.Question, "問號", 245, 1000),
			tone.JudgeHabit(lang.Exclaim, "驚嘆號", 16, 1000), // 跨過 2%，不判定
			tone.JudgeHabit(lang.Haha, "哈哈", 120, 1000),
			tone.JudgeHabit(lang.LaughXD, "XD", 2, 1000),
			tone.JudgeHabit(lang.Emoji, " emoji ", 80, 1000),
			tone.JudgeHabit(lang.EndPrefix+"啦", "句尾「啦」", 150, 1000),
			tone.JudgeHabit(lang.EndPrefix+"嗎", "句尾「嗎」", 0, 1000),
		},
		Emoji:   []string{"😂", "🥺"},
		Openers: []tone.Phrase{{Word: "笑死", Me: 14.2, Others: 2}},
		Phrases: []tone.Phrase{{Word: "好喔", Me: 48.5, Others: 1}},
		ByLen:   []tone.LenRate{{Name: "逗號", N: [3]int{100, 0, 100}, Rate: [3]float64{0, 0, 100}}},
		Pics:    []tone.Rate{{ID: "pic.sticker", Name: "貼圖", Me: 12.3, Others: 4.5}},
	}
	s := SkillPrompt(Brief{
		Profile: p,
		Habits: tone.Habits{
			Gone: []tone.Habit{{Key: "e:🥺", Show: "🥺", Word: "🥺"}},
		},
	})

	// 兩端與次數要有
	for _, want := range []string{
		"幾乎總是（寫進「說話方式」）：逗號（960／1000 則）",
		"標點與格式幾乎不用（寫進「不要這樣」）：句號（0／1000 則）",
		"笑法幾乎不用（寫進「不要這樣」）：XD（2／1000 則）",
		"句尾語助詞幾乎不用（寫進「不要這樣」）：「嗎」（0／1000 則）",
		"實際會用的笑法（不寫比例、不要每句都用）：哈哈",
		"實際會用的句尾語助詞（不寫比例、不要每句都用）：「啦」",
		"實際會用的 emoji（由多到少，不寫比例、不要每句都用）：😂",
		"笑死",
		"好喔",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("SkillPrompt 少了「%s」：\n%s", want, s)
		}
	}

	// 已經不用的 emoji 只能出現在「已經不用的習慣」，不能列在「實際會用的 emoji」
	if emojiLine, _, _ := strings.Cut(s[strings.Index(s, "實際會用的 emoji"):], "\n"); strings.Contains(emojiLine, "🥺") {
		t.Errorf("已經不用的 emoji 不該列在常用：%s", emojiLine)
	}
	if !strings.Contains(s, "# 已經不用的習慣") || !strings.Contains(s, "🥺") {
		t.Errorf("已經不用的習慣少了 🥺：\n%s", s)
	}

	// 中間比例、不判定項、平均字數與條數都不能寫進提示
	for _, bad := range []string{
		"問號",
		"驚嘆號",
		"24.5",
		"47.3",
		"33.3",
		"14.2",
		"48.5",
		"12.3",
		"一則訊息字數中位數",
		"一次連發兩則以上",
		"打「哈」時通常連打",
		"按一則的字數分開看",
		"不是文字的有幾則",
		"先用問句回",
		"每 100 則訊息出現在幾則裡",
		"每 1000 則出現幾則",
	} {
		if strings.Contains(s, bad) {
			t.Errorf("SkillPrompt 不該包含「%s」：\n%s", bad, s)
		}
	}
}

func TestSkillPromptSmallSampleUndetermined(t *testing.T) {
	p := tone.Profile{
		Mine:   50,
		People: 2,
		Ends: []tone.HabitStat{
			tone.JudgeHabit(lang.Period, "句號", 0, 50),
			tone.JudgeHabit(lang.Comma, "逗號", 50, 50),
			tone.JudgeHabit(lang.Haha, "哈哈", 10, 50),
		},
		Avoid: []tone.Phrase{{Word: "呢", Others: 10}},
	}
	s := SkillPrompt(Brief{Profile: p})
	for _, bad := range []string{"幾乎不用（", "幾乎總是（", "實際會用的笑法", "AI 常用、但我幾乎不用的詞"} {
		if strings.Contains(s, bad) {
			t.Errorf("樣本太少不該判定「%s」：\n%s", bad, s)
		}
	}
	if !strings.Contains(s, "樣本很少，兩端還不判定") {
		t.Errorf("樣本太少缺少提示：\n%s", s)
	}
}

func TestStyleLinesOnlyEndsAndLinks(t *testing.T) {
	st := &tone.Style{
		Msgs:  500,
		Sents: 100,
		Mean:  10.2,
		CV:    0.62,
		Short: 29.8,
		Marks: map[string]float64{"—": 0, "；": 0, "：": 4.2, "、": 6.7},
		Links: []tone.Phrase{{Word: "結果", Me: 42.9}},
	}
	got := styleLines(st, "")
	if !strings.Contains(got, "幾乎不打破折號、分號") || !strings.Contains(got, "結果") || !strings.Contains(got, "長短差很多") {
		t.Errorf("styleLines 少了該留的：\n%s", got)
	}
	for _, bad := range []string{"10.2", "29.8", "4.2", "6.7", "42.9", "每 1000 字用幾個", "幾成的段落有"} {
		if strings.Contains(got, bad) {
			t.Errorf("styleLines 不該包含「%s」：\n%s", bad, got)
		}
	}
}

func TestRelDiffOnlyEnds(t *testing.T) {
	usual := tone.Profile{
		Mine: 1000,
		Ends: []tone.HabitStat{
			tone.JudgeHabit(lang.Period, "句號", 0, 1000),
			tone.JudgeHabit(lang.Comma, "逗號", 300, 1000),    // middle
			tone.JudgeHabit(lang.Exclaim, "驚嘆號", 950, 1000), // always
			tone.JudgeHabit(lang.Question, "問號", 0, 50),     // unknown
		},
	}
	work := tone.Profile{
		Mine: 500,
		Ends: []tone.HabitStat{
			tone.JudgeHabit(lang.Period, "句號", 490, 500),   // never -> always
			tone.JudgeHabit(lang.Comma, "逗號", 250, 500),    // middle -> middle (省略)
			tone.JudgeHabit(lang.Exclaim, "驚嘆號", 0, 500),   // always -> never
			tone.JudgeHabit(lang.Question, "問號", 500, 500), // unknown -> always (平常不判定，省略)
		},
	}
	got := relDiff(work, usual, "平常", 6)
	joined := strings.Join(got, "；")
	for _, want := range []string{"幾乎總是句號（490／500 則，平常 0／1000 則）", "幾乎不用驚嘆號（0／500 則，平常 950／1000 則）"} {
		if !strings.Contains(joined, want) {
			t.Errorf("relDiff 少了「%s」：%s", want, joined)
		}
	}
	for _, bad := range []string{"逗號", "問號"} {
		if strings.Contains(joined, bad) {
			t.Errorf("relDiff 不該包含「%s」：%s", bad, joined)
		}
	}
}

func TestSkillPromptLangModes(t *testing.T) {
	p := tone.Profile{
		Mine:   500,
		People: 3,
		Ends: []tone.HabitStat{
			tone.JudgeHabit(lang.Period, "句號", 0, 500),
			tone.JudgeHabit(lang.Haha, "哈哈", 60, 500),
		},
	}
	for _, id := range []string{"", "zh-Hant", "zh-Hans"} {
		s := SkillPrompt(Brief{Lang: id, Profile: p})
		if !strings.Contains(s, "標點與格式幾乎不用（寫進「不要這樣」）：句號（0／500 則）") || !strings.Contains(s, "實際會用的笑法（不寫比例、不要每句都用）：哈哈") {
			t.Errorf("Lang=%q 少了兩端或實際寫法：\n%s", id, s)
		}
		if id == "zh-Hans" && (!strings.Contains(s, "簡體中文") || strings.Contains(s, "繁體中文") || strings.Contains(s, "台灣")) {
			t.Errorf("zh-Hans 語言指示不對：\n%s", s)
		}
		if id != "zh-Hans" && strings.Contains(s, "簡體中文") {
			t.Errorf("Lang=%q 不該要求簡體中文：\n%s", id, s)
		}
	}
}
