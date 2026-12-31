package voice_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/voice"
)

func TestCritiqueLoopOffAndPass(t *testing.T) {
	refs := []tone.Pair{{
		Context: []tone.Turn{{Msgs: []string{"在幹嘛"}}},
		Reply:   []string{"耍廢", "你咧"},
	}}

	// 0 輪（關閉）時不能多問 AI
	calls := 0
	ask := func(context.Context, string) (string, error) {
		calls++
		return "不應該叫到我", nil
	}
	out, used, err := voice.CritiqueLoop(context.Background(), ask, "在幹嘛", "好的，沒問題呢～", refs, nil, "", 0)
	if err != nil || calls != 0 || used != 0 || out != "好的，沒問題呢～" {
		t.Fatalf("關閉時不該呼叫 AI：out=%q used=%d calls=%d err=%v", out, used, calls, err)
	}

	// 第一輪就說「通過」，只問 1 次批改、不重寫
	calls = 0
	ask = func(context.Context, string) (string, error) {
		calls++
		return "通過", nil
	}
	out, used, err = voice.CritiqueLoop(context.Background(), ask, "在幹嘛", "耍廢", refs, nil, "", voice.MaxCritiqueRounds)
	if err != nil || calls != 1 || used != 0 || out != "耍廢" {
		t.Fatalf("通過後應該停下來：out=%q used=%d calls=%d err=%v", out, used, calls, err)
	}
}

func TestCritiqueLoopMaxTwoRoundsAndMasks(t *testing.T) {
	masks := []chat.Mask{{Word: "小明", Label: "［某人］"}}
	refs := []tone.Pair{{
		Context: []tone.Turn{{Msgs: []string{"找小明吃飯嗎"}}},
		Reply:   []string{"走啊", "吃拉麵"},
	}}
	var prompts []string
	ask := func(_ context.Context, prompt string) (string, error) {
		prompts = append(prompts, prompt)
		if strings.Contains(prompt, "小明") {
			t.Errorf("送給批改的內容沒有遮字：%s", prompt)
		}
		if len(prompts)%2 == 1 {
			return "- 太客套，不像原話", nil
		}
		if len(prompts) == 2 {
			return "可以啊", nil
		}
		return "走啊", nil
	}
	// 故意傳入 5 輪，還是只能最多 2 輪（2 次批改 + 2 次重寫 = 4 次）
	out, used, err := voice.CritiqueLoop(context.Background(), ask, "約小明嗎", "好的，沒問題呢", refs, masks, "", 5)
	if err != nil {
		t.Fatal(err)
	}
	if used != voice.MaxCritiqueRounds || len(prompts) != 4 || out != "走啊" {
		t.Fatalf("最多只能 2 輪（4 次呼叫）：out=%q used=%d calls=%d", out, used, len(prompts))
	}
	if !strings.Contains(prompts[0], "［某人］") || !strings.Contains(prompts[0], "走啊") {
		t.Fatalf("批改提示沒帶入遮字後的原話：%s", prompts[0])
	}

	// 錯誤時保留上一版草稿
	boom := errors.New("連線中斷")
	askFail := func(context.Context, string) (string, error) {
		return "", boom
	}
	out, used, err = voice.CritiqueLoop(context.Background(), askFail, "hi", "原草稿", refs, nil, "", 2)
	if !errors.Is(err, boom) || out != "原草稿" || used != 0 {
		t.Fatalf("失敗時應保留原草稿：out=%q used=%d err=%v", out, used, err)
	}
}
