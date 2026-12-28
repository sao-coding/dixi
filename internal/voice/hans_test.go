package voice_test

// 寫簡體的人拿到的提示：要它用簡體寫，裡面不能叫它用繁體或台灣口吻。基準在 testdata/hans-*.txt。

import (
	"strings"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
	"dixi/internal/voice"
)

func TestHansPrompts(t *testing.T) {
	old := time.Local
	time.Local = time.FixedZone("golden", 8*3600)
	t.Cleanup(func() { time.Local = old })
	dir := t.TempDir()
	if err := tonetest.WriteHans(dir); err != nil {
		t.Fatal(err)
	}
	lib, err := chat.Load([]string{dir}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := tone.Analyze(lib, tone.Options{Now: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	b := voice.Brief{Lang: r.Lang, Profile: r.Profile, Examples: r.Examples, Habits: r.Habits, Writing: r.Writing, Rel: map[string]tone.Profile{}}
	pen := voice.Pen{Lang: r.Lang, Skill: "---\nname: x\n---\n说话很短\n", Place: tone.PlaceOf("blog"), Style: &r.Writing.Style, Tellings: r.Writing.Tellings}
	msg := voice.GhostMsg{Text: "写露营"}
	k := tone.Look{Style: pen.Style, Place: pen.Place, Lang: r.Lang}
	ts := voice.Targets(tonetest.HansAIPost, tone.Sniff(tonetest.HansAIPost, k))
	history := []tone.Turn{{Msgs: []string{"周末干嘛"}}, {Me: true, Msgs: []string{"睡觉呗"}}}
	prompts := map[string]string{
		"chat":   voice.ChatPrompt(pen.Skill, "", history, "在吗", r.Lang),
		"quiz":   voice.QuizPrompt(pen.Skill, r.Questions, nil, r.Lang),
		"revise": voice.RevisePrompt(pen.Skill, []tone.Gap{{Name: "句號", AI: 50, Percent: true}}, r.Lang),
		"skill":  voice.SkillPrompt(b),
		"ghost":  voice.GhostPrompt(pen, []voice.GhostMsg{msg, {AI: true, Text: "好"}}, "再短一点"),
		"fix":    voice.FixPrompt(pen, tonetest.HansAIPost, ts),
		"ask":    voice.AskPrompt(msg, pen.Place, nil, r.Lang),
		"plain":  voice.PlainPrompt(nil, msg, pen.Place, nil, r.Lang),
	}
	for name, p := range prompts {
		goldenText(t, "hans-"+name, p)
		if !strings.Contains(p, "簡體中文") {
			t.Errorf("%s 的提示沒有要它寫簡體", name)
		}
		if n := strings.Count(p, "用簡體中文寫。"); n > 1 {
			t.Errorf("%s 的提示重複講了 %d 次", name, n)
		}
		for _, bad := range []string{"繁體中文", "台灣"} {
			if strings.Contains(p, bad) {
				t.Errorf("%s 的提示裡有「%s」", name, bad)
			}
		}
	}
	for _, place := range []string{"blog", "readme"} {
		qs := voice.ParseAsk("", tone.PlaceOf(place), r.Lang)
		if len(qs) != 3 || strings.ContainsAny(strings.Join(qs, ""), "麼還個") {
			t.Errorf("現成的問題不是簡體：%v", qs)
		}
	}

	// 改稿時 “” 裡的話和中文數量不能被改掉
	was := "他说“这杆子插反了”，弄了两个小时，说白了就是笨。"
	ts = voice.Targets(was, tone.Sniff(was+"重点是：别急。", k)[:1])
	for _, now := range []string{"他说“杆子反了”，弄了两个小时。", "他说“这杆子插反了”，弄了三个小时。"} {
		ts[0] = voice.Target{From: 0, To: len(was), Text: was, Hints: []string{"x"}}
		if got, _ := voice.ApplyFixes(was, ts[:1], map[int]string{0: now}, k); got != was {
			t.Errorf("改掉了不該動的字：%s", got)
		}
	}
	ts[0] = voice.Target{From: 0, To: len(was), Text: was, Hints: []string{"x"}}
	good := "他说“这杆子插反了”，弄了两个小时，就是笨。"
	if got, _ := voice.ApplyFixes(was, ts[:1], map[int]string{0: good}, k); got != good {
		t.Errorf("好的改法沒收：%s", got)
	}
}

// 寫繁體的人拿到的提示不可以叫它寫簡體。
func TestHantPromptsNoHans(t *testing.T) {
	pen := voice.Pen{Place: tone.PlaceOf("blog"), Style: &tone.Style{}}
	msg := voice.GhostMsg{Text: "寫露營"}
	for _, id := range []string{"", "zh-Hant"} {
		pen.Lang = id
		for name, p := range map[string]string{
			"skill":  voice.SkillPrompt(voice.Brief{Lang: id}),
			"ghost":  voice.GhostPrompt(pen, nil, "寫露營"),
			"fix":    voice.FixPrompt(pen, "一段話。", nil),
			"ask":    voice.AskPrompt(msg, pen.Place, nil, id),
			"plain":  voice.PlainPrompt(nil, msg, pen.Place, nil, id),
			"chat":   voice.ChatPrompt("x", "", nil, "在嗎", id),
			"quiz":   voice.QuizPrompt("x", nil, nil, id),
			"revise": voice.RevisePrompt("x", nil, id),
		} {
			if strings.Contains(p, "簡體中文") {
				t.Errorf("%q 的 %s 提示叫它寫簡體", id, name)
			}
		}
	}
}

// 簡體的素材講得夠細就不用再問；繁體照舊。
func TestThinHans(t *testing.T) {
	blog := tone.PlaceOf("blog")
	const hans = "上周末去露营，帐篷搭到一半下雨，搞了两个钟头才弄好，睡袋全部湿掉，火也点不起来，最后只能啃面包，烦得很。后来天又放晴，晒东西晒到傍晚，回家路上还在笑。"
	const hant = "上週末去露營，帳篷搭到一半下雨，搞了兩個鐘頭才弄好，睡袋全部濕掉，火也點不起來，最後只能啃麵包，煩得很。後來天又放晴，曬東西曬到傍晚，回家路上還在笑。"
	if voice.Thin(voice.GhostMsg{Text: hans}, blog, "zh-Hans") {
		t.Error("簡體的細節沒看出來")
	}
	if voice.Thin(voice.GhostMsg{Text: hant}, blog, "zh-Hant") {
		t.Error("繁體的細節沒看出來")
	}
	for id, s := range map[string]string{"zh-Hans": "写一篇露营的", "zh-Hant": "寫一篇露營的"} {
		if !voice.Thin(voice.GhostMsg{Text: s}, blog, id) {
			t.Errorf("%s 只有題目卻不問", id)
		}
	}
}
