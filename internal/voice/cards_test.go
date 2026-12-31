package voice_test

import (
	"strings"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/voice"
)

func TestBuildNotesAndIdempotency(t *testing.T) {
	base := "---\nname: my-tone\ndescription: 用我的口吻回訊息\n---\n\n# 說話方式\n- 不打句號\n\n## 本人糾正過的回覆\n\n情境：對方說「在嗎」\n> 在\n"
	contrast := "- 別人常先附和再回答，我會直接講重點"
	hypos := []string{"被問近況時常反問對方"}
	cards := []voice.Card{
		{They: []string{"在嗎"}, Guess: []string{"我在的，請問有什麼事嗎？"}, Real: []string{"在"}, Why: "本人只回一個字"},
		{They: []string{"吃啥"}, Guess: []string{"你想吃什麼都可以喔！"}, Real: []string{"隨便", "你選"}, Why: "本人兩則短句"},
		{They: []string{"好累"}, Guess: []string{"辛苦你了，記得多休息"}, Real: []string{"幹嘛了"}, Why: "本人會直接反問"},
		{They: []string{"出門嗎"}, Guess: []string{"好啊，我們一起去吧"}, Real: []string{"幾點"}, Why: "本人先問條件"},
		{They: []string{"睡了沒"}, Guess: []string{"還沒喔，你呢？"}, Real: []string{"沒"}, Why: "本人極短"},
		{They: []string{"第6張"}, Guess: []string{"好的"}, Real: []string{"喔"}, Why: "不該放第 6 張"},
	}

	got := voice.ApplyNotes(base, contrast, hypos, cards, nil)
	got2 := voice.ApplyNotes(got, contrast, hypos, cards, nil)
	if got != got2 {
		t.Fatalf("ApplyNotes 重複套用結果不一樣：\n%s\n---\n%s", got, got2)
	}
	if strings.Contains(got, "先分析風格") {
		t.Error("不該要求 AI 先分析風格再寫")
	}
	for _, want := range []string{"## 別人會這樣，我不會", contrast, "## 遇到這些情況時", hypos[0], "## 容易寫錯的例子", "本人只回一個字", "本人極短"} {
		if !strings.Contains(got, want) {
			t.Errorf("少了 %q：\n%s", want, got)
		}
	}
	if strings.Contains(got, "第6張") {
		t.Error("SKILL.md 裡最多只放 5 張錯誤卡")
	}
	if strings.Index(got, "## 容易寫錯的例子") > strings.Index(got, "## 本人糾正過的回覆") {
		t.Error("本人糾正過的回覆應該留在最後")
	}

	sp := voice.SystemPrompt(got)
	cp := voice.ChatPrompt(got, chat.Friend, nil, "嗨", "")
	for _, s := range []string{sp, cp} {
		if !strings.Contains(s, contrast) || !strings.Contains(s, hypos[0]) || !strings.Contains(s, "本人只回一個字") {
			t.Errorf("SystemPrompt/ChatPrompt 漏掉第 3 層內容：\n%s", s)
		}
	}

	masked := voice.ApplyNotes(base, "- 別人常約火鍋", nil, cards[:1], []chat.Mask{{Word: "火鍋", Label: "［食物］"}})
	if strings.Contains(masked, "火鍋") || !strings.Contains(masked, "［食物］") {
		t.Errorf("遮字沒套用到第 3 層內容：%s", masked)
	}
}

func TestCleanContrastDropsFriendQuotesAndLabels(t *testing.T) {
	raw := "```markdown\n- 別人會寫「我明天晚上要去吃超好吃的拉麵」這種長句，我只會短回\n- 別人常客套附和，我會直接講重點\n- 我是典型的 INFP 外向型\n```"
	got := voice.CleanContrast(raw, []string{"我明天晚上要去吃超好吃的拉麵"})
	if strings.Contains(got, "超好吃的拉麵") {
		t.Errorf("朋友原話沒有擋掉：%s", got)
	}
	if strings.Contains(got, "INFP") {
		t.Errorf("個性標籤沒有擋掉：%s", got)
	}
	if !strings.Contains(got, "別人常客套附和，我會直接講重點") {
		t.Errorf("合法的對比條目被誤刪：%s", got)
	}
}

func TestParseHyposAndJudge(t *testing.T) {
	raw := "{\"rule\":\"被問近況時常反問對方\"}\n{\"rule\":\"我是 ENFP 很外向的人\"}\n{\"rule\":\"被問近況時常反問對方\"}\n"
	hs := voice.ParseHypos(raw, 4)
	if len(hs) != 1 || hs[0] != "被問近況時常反問對方" {
		t.Fatalf("ParseHypos 結果不對：%#v", hs)
	}

	js := voice.ParseJudge("{\"n\":1,\"like\":false,\"score\":3,\"why\":\"太長\"}\n{\"n\":2,\"like\":true,\"score\":15,\"why\":\"\"}\n{\"n\":9,\"like\":false,\"score\":1,\"why\":\"越界\"}\n", 2)
	if len(js) != 2 || js[0].Like || js[0].Score != 3 || js[0].Why != "太長" || !js[1].Like || js[1].Score != 10 {
		t.Fatalf("ParseJudge 結果不對：%#v", js)
	}
}
