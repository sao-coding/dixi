package voice_test

import (
	"slices"
	"strings"
	"testing"

	"dixi/internal/tone"
	"dixi/internal/tonetest"
	"dixi/internal/voice"
)

func TestApplyFixes(t *testing.T) {
	k := tone.Look{Place: tone.PlaceOf("threads"), Given: "上週末去露營，帳篷搭了 2 小時"}
	text := tonetest.AIPost
	ts := voice.Targets(text, tone.Sniff(text, k))
	find := func(s string) int {
		return slices.IndexFunc(ts, func(x voice.Target) bool { return strings.Contains(x.Text, s) })
	}
	for i := 1; i < len(ts); i++ {
		if ts[i].From < ts[i-1].To {
			t.Fatal("兩處疊在一起")
		}
	}
	list, neg, end, buddy := find("⛺"), find("而是"), find("歡迎"), find("說白了")
	if min(list, neg, end, buddy) < 0 {
		t.Fatalf("少抓：%+v", ts)
	}
	got, done := voice.ApplyFixes(text, ts, map[int]string{
		list:  "帳篷搭了 3 小時才好，火點不起來，睡袋濕掉。", // 數字改掉了，不收
		neg:   "露營就是去山上待著。",
		end:   "（刪掉）",
		buddy: "老實說準備不夠就是這樣，花了我 500 元。", // 多出沒有的數字，不收
	}, k)
	if len(done) != 2 || !strings.Contains(got, "2 小時") || strings.Contains(got, "3 小時") || strings.Contains(got, "500") || strings.Contains(got, "歡迎") || !strings.Contains(got, "露營就是去山上待著。") {
		t.Errorf("改了 %d 處：%s", len(done), got)
	}
	if !strings.Contains(got, "上週末我去了一趟山上，本來以為會很輕鬆。") {
		t.Error("沒標到的句子被動到了")
	}
	if g := voice.ParseFixes("```\n【1】\n改好了\n第二行\n\n【2】（刪掉）\n【9】不存在\n```", 2); g[0] != "改好了\n第二行" || g[1] != "（刪掉）" || len(g) != 2 {
		t.Errorf("%v", g)
	}
	for _, x := range []struct {
		was, now string
		ok       bool
	}{
		{"我在 GitHub 上放了 3 個版本。", "GitHub 上有 3 個版本。", true},
		{"我在 GitHub 上放了 3 個版本。", "網站上有 3 個版本。", false},
		{"花了三小時。", "花了很久。", false},
		{"他說「不要」。", "他說不要。", false},
		{"跟小華去的。", "跟朋友去的。", false},
		{"[某人]來了。", "很多人來了。", true},
		{"［某人］來了。", "有人來了。", false},
		{"很累。", "很累，走了 20 公里。", false},
	} {
		if voice.Safe(x.was, x.now, x.was, "") != x.ok {
			t.Errorf("%s → %s", x.was, x.now)
		}
	}
}

func TestThin(t *testing.T) {
	th := tone.PlaceOf("threads")
	if !voice.Thin(voice.GhostMsg{Text: "寫一篇露營的"}, th, "") || voice.Thin(voice.GhostMsg{Text: "寫一篇露營的"}, tone.PlaceOf("other"), "") {
		t.Error("只有題目要問，其他類不問")
	}
	if voice.Thin(voice.GhostMsg{Text: "上週末去露營，帳篷搭到一半下雨，搞了 2 小時才好，睡袋全部濕掉，火也點不起來，最後只能吃吐司，超煩。隔天早上天氣又好得要命，曬東西曬到下午。"}, th, "") {
		t.Error("講得很細就不要再問")
	}
	doc := []voice.Attach{{Name: "a.md", Text: strings.Repeat("這是一個小工具。", 20)}}
	if voice.Thin(voice.GhostMsg{Text: "介紹這個", Files: doc}, tone.PlaceOf("readme"), "") || !voice.Thin(voice.GhostMsg{Text: "介紹這個", Files: doc}, tone.PlaceOf("blog"), "") {
		t.Error("README 有檔案就夠了，部落格還要問他自己的經過")
	}
	if q := voice.ParseAsk("好的！\n1. 最煩的是哪段？\n- 花了多久?\n謝謝", th, ""); len(q) != 2 || q[0] != "最煩的是哪段？" {
		t.Errorf("%q", q)
	}
	if q := voice.ParseAsk("我不知道", tone.PlaceOf("readme"), ""); len(q) != 3 {
		t.Errorf("%q", q)
	}
}
