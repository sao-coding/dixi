package voice

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/tone"
)

func TestAIPrompts(t *testing.T) {
	ps := []tone.Phrase{}
	for i := range 20 {
		ps = append(ps, tone.Phrase{Word: fmt.Sprint("詞", i), Others: 3})
	}
	s := SkillPrompt(Brief{Profile: tone.Profile{Avoid: ps}})
	_, after, ok := strings.Cut(s, "# AI 常用、但我幾乎不用的詞\n")
	line, _, _ := strings.Cut(after, "\n")
	if !ok || strings.Count(line, "、") != tone.MaxAvoid-1 || strings.Contains(line, "／") || !strings.Contains(s, "寫進「不要這樣」，依據") {
		t.Errorf("SkillPrompt 的清單不對：%q", line)
	}
	if s := SkillPrompt(Brief{}); strings.Contains(s, "幾乎不用的詞") {
		t.Error("沒有清單時不該出現")
	}
	s = RevisePrompt("x", []tone.Gap{{ID: tone.GapPhrase, Name: "口頭禪", Me: 10, AI: 60, Percent: true}}, "", tone.AIWord{Word: "呢", Hits: 7}, tone.AIWord{Word: "哦"})
	if !strings.Contains(s, "- 呢（AI 用在 7 題，我每 1000 則 0 則）") || strings.Contains(s, "- 哦") || !strings.Contains(s, "不要叫 AI 每句都塞") {
		t.Error(s)
	}
	if s := RevisePrompt("x", []tone.Gap{{Name: "句號", AI: 50, Percent: true}}, ""); strings.Contains(s, "幾乎不用的詞") || strings.Contains(s, "每句都塞") {
		t.Error(s)
	}
}

func TestKeepFixesMasked(t *testing.T) {
	ms := []chat.Mask{{Word: "阿土", Label: "［某人］"}}
	fs := []Fix{{They: "在嗎", Mine: "阿土在忙"}}
	if s := KeepFixes("檔案\n> ［某人］在忙\n", fs, ms); s != "檔案\n> ［某人］在忙\n" {
		t.Error("遮過的那一句有了還是又加一次：" + s)
	}
	if got := tone.Allowed("阿土", ms); got {
		t.Error("遮掉的字進了清單")
	}
	if !slices.Contains([]string{chat.ApplyMasks("阿土好", ms)}, "［某人］好") {
		t.Error("沒有遮")
	}
}

func TestHabitText(t *testing.T) {
	text := habitText(tone.Habits{New: []tone.Habit{{Key: "e:🥺", Show: "🥺", Word: "🥺"}}, Gone: []tone.Habit{{Key: "k:XD", Show: "XD", Word: "XD"}}}, nil)
	if !strings.Contains(text, "已經不用的習慣") || !strings.Contains(text, "XD") || !strings.Contains(text, "最近越來越常用") {
		t.Error(text)
	}
}

func TestLengthLines(t *testing.T) {
	lines := lengthLines([]tone.LenRate{{Name: "逗號", N: [3]int{100, 0, 100}, Rate: [3]float64{0, 0, 100}}, {Name: "句號", N: [3]int{100, 0, 100}, Rate: [3]float64{5, 0, 6}}})
	if len(lines) != 1 || lines[0] != "逗號：10 字以內 0，超過 20 字 100" {
		t.Error(lines)
	}
}

func TestWorkWords(t *testing.T) {
	if chat.RelationName(chat.Work) != "長輩／工作" || !strings.Contains(ChatPrompt("", chat.Work, nil, "嗨", ""), "跟長輩或工作上的人聊天") || !strings.Contains(ChatPrompt("", chat.Partner, nil, "嗨", ""), "跟另一半聊天") {
		t.Error("長輩／工作、另一半的句子不通順")
	}
}
