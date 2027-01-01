package core_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/core"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
	"dixi/internal/voice"
)

func setupBuild(t *testing.T) (*core.Core, *core.State, string) {
	t.Helper()
	src, dir := t.TempDir(), t.TempDir()
	if err := tonetest.WriteFixture(src); err != nil {
		t.Fatal(err)
	}
	if err := tonetest.WriteGroups(src); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(dir, "agy.log")
	t.Setenv("TONE_AGY", exe)
	t.Setenv("TONE_FAKE_AGY", logPath)

	c, err := core.Open(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	c.UseAI("agy")
	if _, err := c.Import([]string{filepath.Join(src, "instagram-test")}, nil); err != nil {
		t.Fatal(err)
	}
	s := &core.State{
		Masks: []chat.Mask{{Word: "火鍋", Label: "［食物］"}},
	}
	r, err := c.Analyze(s)
	if err != nil {
		t.Fatal(err)
	}
	s.Take(r)
	s.Skill = "---\nname: my-tone\ndescription: 用我的口吻回聊天訊息。\n---\n\n# 說話方式\n" + strings.Repeat("- 一次回一到三則，不打句號。\n", 10)
	return c, s, logPath
}

func TestBuildLayer3FlowAndIsolation(t *testing.T) {
	c, s, logPath := setupBuild(t)

	// 記下所有只在考試集出現（學習與驗證集都沒有）的回覆
	valid, err := c.Valid(s)
	if err != nil || len(valid) == 0 {
		t.Fatalf("拿不到驗證題：%d %v", len(valid), err)
	}
	inTrainOrValid := map[string]bool{}
	mark := func(p tone.Pair) {
		inTrainOrValid[strings.Join(p.Reply, "／")] = true
		for _, m := range p.Reply {
			inTrainOrValid[m] = true
		}
		for _, t := range p.Context {
			for _, m := range t.Msgs {
				inTrainOrValid[m] = true
			}
		}
	}
	for _, p := range valid {
		mark(p)
	}
	for _, p := range s.Examples() {
		mark(p)
	}
	if trainAll, err := c.Search(s, "", 5000); err == nil {
		for _, p := range trainAll {
			mark(p)
		}
	}
	testReply := map[string]bool{}
	for _, q := range s.Questions() {
		joined := strings.Join(q.Reply, "／")
		if len([]rune(joined)) >= 6 && !inTrainOrValid[joined] {
			testReply[joined] = true
		}
		for _, m := range q.Reply {
			if len([]rune(m)) >= 6 && !inTrainOrValid[m] {
				testReply[m] = true
			}
		}
	}

	var steps []string
	br, err := c.BuildLayer3(context.Background(), s, s.Skill, func(step string) {
		steps = append(steps, step)
	})
	if err != nil {
		t.Fatal(err)
	}
	if br.Calls == 0 {
		t.Fatal("預期會呼叫假 AI")
	}
	if len(steps) == 0 || !slices.Contains(steps, core.StepContrast) || !slices.Contains(steps, core.StepHypos) {
		t.Errorf("進度步驟不完整：%v", steps)
	}

	// 假設驗證：只有讓分數變好的那條留下，變差的和 MBTI 標籤都被丟掉
	if !slices.Contains(br.Hypos, "被問近況時常反問對方") {
		t.Errorf("讓分數變好的假設沒有留下：%#v", br.Hypos)
	}
	for _, h := range br.Hypos {
		if strings.Contains(h, "被約吃飯") || strings.Contains(h, "ENFP") {
			t.Errorf("分數沒變好或個性標籤的假設不該留下：%q", h)
		}
	}

	// 錯誤卡數量上限 20、欄位型別正確、沒有遮字漏網
	if len(br.Cards) == 0 || len(br.Cards) > voice.MaxCards {
		t.Errorf("錯誤卡數量異常：%d（上限 %d）", len(br.Cards), voice.MaxCards)
	}
	for _, card := range br.Cards {
		if len(card.They) == 0 || len(card.Guess) == 0 || len(card.Real) == 0 {
			t.Errorf("錯誤卡欄位缺漏：%+v", card)
		}
		if strings.Contains(strings.Join(card.They, "")+strings.Join(card.Real, "")+card.Why, "火鍋") {
			t.Errorf("錯誤卡漏掉遮字：%+v", card)
		}
	}

	// 考試題目的回覆絕對沒有在建檔時送給 AI
	sentBytes, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	sent := string(sentBytes)
	if strings.Contains(sent, "火鍋") {
		t.Error("遮字「火鍋」被送給 AI 了")
	}
	if strings.Contains(sent, "0912") {
		t.Error("聯絡方式被送給 AI 了")
	}
	for phrase := range testReply {
		if strings.Contains(sent, phrase) {
			t.Errorf("建檔時送出了考試集獨有的回覆：%q", phrase)
		}
	}

	// 系統提示與 State JSON 欄位名稱符合約定（cards / contrast / hypos）
	if !br.Changed {
		t.Error("假 AI 改版分數明顯更好，應該採用新版本")
	}
	s.Cards, s.Contrast, s.Hypos, s.Skill = br.Cards, br.Contrast, br.Hypos, br.Skill
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"cards", "hypos"} {
		if _, ok := raw[k]; !ok {
			t.Errorf("State JSON 少了欄位 %q", k)
		}
	}
	if br.Contrast != "" {
		if _, ok := raw["contrast"]; !ok {
			t.Error("State JSON 少了欄位 contrast")
		}
	}
	sp := voice.SystemPrompt(s.Skill)
	if strings.Contains(sp, "先分析風格") {
		t.Error("系統提示不該叫 AI 先分析風格再寫")
	}
	if !strings.Contains(sp, "被問近況時常反問對方") || !strings.Contains(sp, "容易寫錯的例子") {
		t.Errorf("系統提示缺少驗證過的假設或錯誤卡：\n%s", sp)
	}
}

func TestSplitValidAndCombinedScore(t *testing.T) {
	var valid []tone.Pair
	for i := range 20 {
		valid = append(valid, tone.Pair{ID: string(rune('a' + i))})
	}
	mine, score := core.SplitValid(valid)
	if len(mine) == 0 || len(score) == 0 || len(mine)+len(score) != len(valid) {
		t.Fatalf("切分不對：%d / %d", len(mine), len(score))
	}
	seen := map[string]bool{}
	for _, p := range mine {
		seen[p.ID] = true
	}
	for _, p := range score {
		if seen[p.ID] {
			t.Fatalf("同一題 %s 同時出現在 mine 和 score", p.ID)
		}
	}

	g := []tone.Gap{{ID: "len", Me: 5, AI: 5, Percent: false}}
	good := core.CombinedScore(g, map[int]voice.Verdict{0: {Like: true, Score: 9}})
	bad := core.CombinedScore(g, map[int]voice.Verdict{0: {Like: false, Score: 2}})
	if !(good < bad) {
		t.Errorf("AI 判斷較像的分數應該比較小（good=%v bad=%v）", good, bad)
	}
}

func TestContrastNeverIncludesFriendOriginalInSkill(t *testing.T) {
	// 確認即使對比筆記裡含某句朋友原話，CleanContrast 也會擋掉不讓它寫進 State/SKILL.md
	lib := &chat.Library{
		Convs: []*chat.Conv{
			{
				ID: "room:1", Source: "discord", Title: "群組", People: []string{"我", "甲", "乙"},
				Msgs: []chat.Msg{
					{Who: "乙", T: 1000, Text: "大家今天晚上要吃什麼比較好呢"},
					{Who: "甲", T: 2000, Text: "我超想吃巷口那家秘密拉麵"},
					{Who: "我", T: 3000, Text: "隨便啊"},
				},
			},
		},
	}
	lib.Settle(map[string]string{"discord": "我"})
	cs := tone.ContrastCandidates(lib, tone.Options{}, 10)
	// 不管它落在 train 或被切到 valid/test，若產出裡被放進朋友原話，CleanContrast 必須過濾掉
	var friendLines []string
	for _, cp := range cs {
		friendLines = append(friendLines, cp.Others...)
	}
	friendLines = append(friendLines, "我超想吃巷口那家秘密拉麵")
	cleaned := voice.CleanContrast("- 別人會說「我超想吃巷口那家秘密拉麵」，我只會短回\n- 別人會講很長，我只回幾個字", friendLines)
	if strings.Contains(cleaned, "秘密拉麵") {
		t.Fatalf("朋友原話跑進了對比筆記：%s", cleaned)
	}
	skill := voice.ApplyNotes("---\nname: my-tone\n---\n\n# 說話方式\n- 短句\n", cleaned, nil, nil, nil)
	if strings.Contains(skill, "秘密拉麵") {
		t.Fatalf("朋友原話跑進了 SKILL.md：%s", skill)
	}
}
