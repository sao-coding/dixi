package tone_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
	"dixi/internal/voice"
)

func TestPairsKeepNamesAndSensitiveDropContact(t *testing.T) {
	names := chat.NewNames()
	names.Add("王大明")
	base := time.Date(2025, 3, 1, 20, 0, 0, 0, time.Local).UnixMilli()
	// 每一段用不同 session（隔 7 小時），方便個別檢查有沒有留下
	conv := &chat.Conv{
		ID: "ig:c1", Source: "instagram", Person: "p1", Name: "林小華",
		People: []string{"林小華", "測試本人"},
	}
	var cur int64 = base
	addSession := func(they1, me1, they2, me2 string) {
		conv.Msgs = append(conv.Msgs,
			chat.Msg{T: cur, Who: "林小華", Kind: chat.Text, Text: they1},
			chat.Msg{T: cur + 10e3, Who: "測試本人", Me: true, Kind: chat.Text, Text: me1},
			chat.Msg{T: cur + 20e3, Who: "林小華", Kind: chat.Text, Text: they2},
			chat.Msg{T: cur + 30e3, Who: "測試本人", Me: true, Kind: chat.Text, Text: me2},
		)
		cur += 7 * 3600e3
	}
	// 應該留下：提到人名、敏感詞
	keep := []string{
		"我跟大明去吃飯",
		"他昨天去醫院看醫生",
		"密碼先不要亂給",
	}
	addSession("晚上要幹嘛", "還沒想", keep[0], "好喔我也想去")
	addSession("最近還好嗎", "還行啊", keep[1], "希望他沒事")
	addSession("帳號怪怪的", "怎麼了", keep[2], "對啊先改掉比較好")

	// 應該丟掉：聯絡方式（電話、網址、email、@帳號、門牌）
	drop := []string{
		"打 0912345678 給我",
		"看這個 https://example.com",
		"寄給我 test@example.com",
		"問 @myfriend 就好",
		"店在中正路 88 號",
	}
	for _, s := range drop {
		addSession("跟你說", "嗯嗯", s, "收到謝謝")
	}

	lib := &chat.Library{Me: map[string]string{"instagram": "測試本人"}, Names: names, Convs: []*chat.Conv{conv}}
	sp := tone.Pairs(lib, tone.Options{Now: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)})
	all := append(append(slices.Clone(sp.Train), sp.Valid...), sp.Test...)
	var joined []string
	for _, p := range all {
		for _, turn := range p.Context {
			joined = append(joined, turn.Msgs...)
		}
		joined = append(joined, p.Reply...)
	}
	text := strings.Join(joined, "\n")
	for _, want := range keep {
		if !strings.Contains(text, want) {
			t.Errorf("應該留下「%s」，但不在往來裡", want)
		}
	}
	for _, no := range drop {
		if strings.Contains(text, no) {
			t.Errorf("有聯絡方式「%s」，不該出現在往來裡", no)
		}
	}
	if sp.Drop.Private != len(drop) {
		t.Errorf("Dropped.Private 應為 %d（只算聯絡方式），得到 %d", len(drop), sp.Drop.Private)
	}
	// 使用者自己設的遮字仍然生效
	prompt := voice.SkillPrompt(voice.Brief{Examples: all, Masks: []chat.Mask{{Word: "大明", Label: "［某人］"}}})
	if strings.Contains(prompt, "大明") {
		t.Errorf("使用者設的遮字「大明」仍出現在提示裡")
	}
	if !strings.Contains(prompt, "［某人］") {
		t.Errorf("遮字代號［某人］應該出現在提示裡")
	}
}

func TestTellingsDropContactKeepSensitive(t *testing.T) {
	names := chat.NewNames()
	names.Add("王大明")
	base := time.Date(2025, 3, 1, 20, 0, 0, 0, time.Local).UnixMilli()
	conv := &chat.Conv{
		ID: "ig:t1", Source: "instagram", Person: "p1", Name: "林小華",
		People: []string{"林小華", "測試本人"},
	}
	// 第一段：含敏感詞與人名（無聯絡方式），應能保留
	lines1 := []string{
		"欸我跟你說王大明上禮拜",
		"因為突然不舒服所以我們就趕快送醫院",
		"結果醫生說要再觀察幾天",
		"但是他本來就很不愛看醫生",
		"所以這次真的嚇到大家",
	}
	for j, l := range lines1 {
		conv.Msgs = append(conv.Msgs, chat.Msg{T: base + int64(j)*20e3, Who: "測試本人", Me: true, Kind: chat.Text, Text: l})
	}
	// 第二段：中間有門牌，該則應該被切開丟掉
	t2 := base + 10*3600e3
	lines2 := []string{
		"我後來發現一間超好吃的麵店",
		"因為老闆是自己擀麵所以每天只賣到中午",
		"可是要早點去排隊",
		"在" + tonetest.TellerPlace,
		"不然真的賣超快",
	}
	for j, l := range lines2 {
		conv.Msgs = append(conv.Msgs, chat.Msg{T: t2 + int64(j)*20e3, Who: "測試本人", Me: true, Kind: chat.Text, Text: l})
	}
	// 補幾則一般對話避免分析樣本過少
	t3 := t2 + 10*3600e3
	for i := range 20 {
		tt := t3 + int64(i)*7*3600e3
		conv.Msgs = append(conv.Msgs,
			chat.Msg{T: tt, Who: "林小華", Kind: chat.Text, Text: "早安"},
			chat.Msg{T: tt + 10e3, Who: "測試本人", Me: true, Kind: chat.Text, Text: "早啊"},
			chat.Msg{T: tt + 20e3, Who: "林小華", Kind: chat.Text, Text: "吃什麼"},
			chat.Msg{T: tt + 30e3, Who: "測試本人", Me: true, Kind: chat.Text, Text: "還沒想欸"},
		)
	}
	lib := &chat.Library{Me: map[string]string{"instagram": "測試本人"}, Names: names, Convs: []*chat.Conv{conv}}
	r, err := tone.Analyze(lib, tone.Options{Now: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	foundSick := false
	for _, x := range r.Writing.Tellings {
		all := strings.Join(x.Msgs, "\n")
		if strings.Contains(all, tonetest.TellerPlace) {
			t.Errorf("有門牌「%s」不該出現在 Telling 裡：%s", tonetest.TellerPlace, all)
		}
		if strings.Contains(all, "醫院") && strings.Contains(all, "王大明") {
			foundSick = true
		}
	}
	if !foundSick {
		t.Errorf("含人名與敏感詞的長段落應該保留，但沒找到（Found=%d）", r.Writing.Found)
	}
}
