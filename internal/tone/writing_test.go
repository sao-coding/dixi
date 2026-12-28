package tone_test

import (
	"slices"
	"strings"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
	"dixi/internal/voice"
)

func teller(t *testing.T) (*chat.Library, *tone.Result) {
	t.Helper()
	dir := t.TempDir()
	if err := tonetest.WriteTeller(dir); err != nil {
		t.Fatal(err)
	}
	lib, err := chat.Load([]string{dir}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := tone.Analyze(lib, tone.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return lib, r
}

func TestTellings(t *testing.T) {
	lib, r := teller(t)
	w := r.Writing
	if len(w.Tellings) < 15 || len(w.Tellings) > tone.NumTellings || w.Found < len(w.Tellings) {
		t.Fatalf("挑了 %d 段，找到 %d 段", len(w.Tellings), w.Found)
	}
	kinds, per := map[string]int{}, map[string]int{}
	joined := false
	for _, x := range w.Tellings {
		all := strings.Join(x.Msgs, "\n")
		for _, no := range []string{tonetest.TellerSaid, "醫", tonetest.TellerPlace, "嗯嗯", "在幹嘛"} {
			if strings.Contains(all, no) {
				t.Errorf("不該有「%s」：%s", no, all)
			}
		}
		joined = joined || len(x.Msgs) >= 5
		kinds[x.Kind]++
		per[x.PartnerID]++
	}
	if !joined {
		t.Error("對方插一句「嗯嗯」就斷掉了")
	}
	if len(kinds) < 3 || len(per) < 6 {
		t.Errorf("太集中：%v %v", kinds, per)
	}
	// 重算時照舊，換過的才補
	var keep []string
	for _, x := range w.Tellings[:5] {
		keep = append(keep, x.ID)
	}
	slices.Reverse(keep)
	r2, err := tone.Analyze(lib, tone.Options{Tellings: keep, SkipPairs: map[string]bool{w.Tellings[6].ID: true}})
	if err != nil {
		t.Fatal(err)
	}
	for i, id := range keep {
		if r2.Writing.Tellings[i].ID != id {
			t.Error("上次挑過的沒有留著")
		}
	}
	if slices.ContainsFunc(r2.Writing.Tellings, func(x tone.Telling) bool { return x.ID == w.Tellings[6].ID }) {
		t.Error("丟掉的又挑進來了")
	}

	s := w.Style
	if s.Msgs < 1000 || s.Sents < 100 || s.CV <= 0.2 || s.CV > 1.5 || s.Mean < 4 || s.Marks["—"] != 0 {
		t.Errorf("基準怪怪的：%+v", s)
	}
	if !s.Uses("老實說") || s.Uses("說白了") || s.Uses("contrast") {
		t.Errorf("自己會不會用算錯：%v", s.Own)
	}
	if !slices.ContainsFunc(s.Links, func(p tone.Phrase) bool { return p.Word == "結果" }) {
		t.Errorf("接話的詞：%v", s.Links)
	}
}

func TestWritingPrompt(t *testing.T) {
	_, r := teller(t)
	got := voice.SkillPrompt(voice.Brief{Profile: r.Profile, Examples: r.Examples, Writing: r.Writing})
	for _, want := range []string{"「寫文章時」「範例」", "「寫文章時」寫 5 到 10 條", "不要引用任何一句原話", "# 我講一件事的樣子", "幾乎不打破折號", "他自己本來就會這樣講，可以用，不要每段都用：老實說", "他不會這樣寫：「不是 A，而是 B」"} {
		if !strings.Contains(got, want) {
			t.Errorf("沒有「%s」", want)
		}
	}
	if got := voice.SkillPrompt(voice.Brief{Profile: r.Profile, Examples: r.Examples}); strings.Contains(got, "寫文章時") || strings.Contains(got, "我講一件事") {
		t.Error("沒有段落時不該提寫文章")
	}

	skill := "---\nname: x\ndescription: y\n---\n\n## 說話方式\n- 短\n\n## 寫文章時\n- 長一點\n### 不會用的句型\n- 對舉\n\n## 範例\n> 好喔\n"
	if !voice.HasWriting(skill) || voice.HasWriting(voice.ForChat(skill)) {
		t.Error("認不出寫文章時那一節")
	}
	for name, p := range map[string]string{"試聊": voice.ChatPrompt(skill, "", nil, "嗨", ""), "猜題": voice.QuizPrompt(skill, nil, nil, "")} {
		if strings.Contains(p, "長一點") || strings.Contains(p, "對舉") || !strings.Contains(p, "> 好喔") || !strings.Contains(p, "- 短") {
			t.Errorf("%s看到的檔案不對：%s", name, p)
		}
	}
	if p := voice.GhostPrompt(voice.Pen{Skill: skill, Place: tone.PlaceOf("blog"), Style: &r.Writing.Style, Tellings: r.Writing.Tellings}, nil, "寫"); !strings.Contains(p, "長一點") || !strings.Contains(p, "段落 6") || strings.Contains(p, "段落 7") || !strings.Contains(p, "要發在哪裡：部落格") {
		t.Error("代筆要看得到寫文章時和六段樣子")
	}
}

// own 是資料夠多、本來就會用這些寫法的人。
func own(keys ...string) *tone.Style {
	s := &tone.Style{Msgs: 1000, Own: map[string]int{}, Marks: map[string]float64{}}
	for _, k := range keys {
		s.Own[k] = 9
	}
	return s
}

func TestSniff(t *testing.T) {
	dash, tall, half := own(), own(), own()
	dash.Marks["—"], tall.Marks["、"], half.Half = 9, 9, 80
	even := strings.Repeat("這家店的麵真的很好吃喔。", 9)
	paras := func(ss ...string) string { return strings.Join(ss, "\n\n") }
	for _, x := range []struct {
		rule, bad, good string
		own             *tone.Style // 自己本來就會這樣寫，bad 就放行
		place, given    string
	}{
		{tone.RuleContrast, "露營不是逃離生活，而是重新認識自己。", "你是不是也要去？還是下次再說。", own("contrast"), "", "露營不是逃離生活，而是重新認識自己"},
		{tone.RuleContrast, "這不只是一個工具，更是一種態度。", "不是我不想去，是真的沒空。", own("contrast"), "", ""},
		{tone.RuleContrast, "與其說是旅行，不如說是逃跑。", "這不是我的。", own("contrast"), "", ""},
		{tone.RuleContrast, "它不是玩具。是工具。那也不是裝飾，是必需品。", "他說那不是他的。後來就走了。", own("contrast2"), "", ""},
		{tone.RuleContrast, "不是「口感偏硬」，不是「歐式嚼勁」，是石頭。", "不是今天，也不是明天。", own("contrast3"), "", "不是「口感偏硬」，不是「歐式嚼勁」，是石頭"},
		{tone.RuleReveal, "答案很簡單：早點出門。", "地點：河濱公園。", own("reveal"), "", ""},
		{tone.RuleOpen, "在這個瞬息萬變的時代，大家都很忙。我也是。", "在山上的時候，手機沒訊號。", own("open"), "", ""},
		{tone.RuleOpen, "隨著科技的發展，生活變了。", "隨著他走進去，門就關了。", own("open"), "", ""},
		{tone.RuleOpen, "先說結論，這台不要買。", "結論我也不知道。", own("conclude"), "", "先說結論"},
		{tone.RuleOpen, "你是否也曾半夜睡不著？我有。", "你有沒有我的雨傘？", own("hook"), "", ""},
		{tone.RuleOpen, "關於週末爬山遇到大雨這件事，很難忘。", "關於我阿伯，那是另一回事。", nil, "", "週末爬山遇到大雨"},
		{tone.RuleClose, "去爬山。下雨了。很慘。歡迎留言告訴我你的故事！", "去爬山。歡迎光臨四個字寫在門口。下雨了。很慘。", own("cta"), "", "最後要歡迎留言"},
		{tone.RuleClose, "去爬山。下雨了。很慘。有需要的朋友可以留言。\n\n#爬山 #下雨", "去爬山。可以帶傘。下雨了。很慘。\n\n#爬山", own("cta"), "", ""},
		{tone.RuleClose, "去爬山。下雨了。很慘。留言跟我說，讓我知道我不孤單", "去爬山。下雨了。他留言說很慘。", own("cta"), "", ""},
		{tone.RuleClose, "去爬山。下雨了。也想問問大家，你們爬山會帶傘嗎？真的很慘。", "去爬山。問了路人。下雨了。很慘。", own("cta"), "", ""},
		{tone.RuleClose, "去爬山。下雨了。很慘。讓我們一起走進山林吧！", "讓我們等很久。他去爬山。下雨了。很慘。", own("moral"), "", ""},
		{tone.RuleClose, "去爬山。下雨了。很慘。你也有這種經驗嗎？", "去爬山。下雨了。很慘。你看吧。", own("cta"), "", ""},
		{tone.RuleBuddy, "說白了就是懶。", "老闆說得很明白。", own("說白了"), "", "說白了"},
		{tone.RuleBuddy, "老實說我不想去。", "他是老實人。", own("老實說"), "", ""},
		{tone.RuleBot, "以下是為你整理的版本。", "以下交流道就到了。", own("bot"), "", ""},
		{tone.RuleHollow, "全方位的體驗。", "這個方位不對。", own("全方位"), "", ""},
		{tone.RuleChina, "這個軟件的界面不錯。", "這個軟體的介面不錯。", own("軟件"), "", ""},
		{tone.RuleChina, "这個很好用。", "這個很好用。", nil, "", ""},
		{tone.RuleMarks, "今天很累,不想動。", "花了 3,000 元，9:30 才到。", half, "", ""},
		{tone.RuleMarks, "他說“不要”。", "他說「不要」。`a,b` 是程式。", half, "", ""},
		{tone.RuleDash, "帳篷搭到一半——下雨了。", "帳篷搭到一半，下雨了。", dash, "", ""},
		{tone.RulePile, "火鍋、燒烤、熱炒、便當都有。", "火鍋、燒烤都有。", tall, "", "火鍋、燒烤、熱炒、便當都有"},
		{tone.RuleHeads, "# 露營\n\n去了。\n\n## 準備\n\n很多。\n\n## 出發\n\n很累。\n\n## 心得\n\n還行。", "# 露營\n\n去了。\n\n## 後來\n\n很多。", nil, "blog", ""},
		{tone.RuleHeads, "## 準備\n\n很多。", "準備很多。", nil, "threads", ""},
		{tone.RuleList, "買了這些。\n- 帳篷\n- 睡袋\n- 鍋子", "買了帳篷和睡袋。", nil, "threads", "- 帳篷\n- 睡袋\n- 鍋子"},
		{tone.RuleList, "買了這些。\n- 帳篷\n- 睡袋\n- 鍋子", "怎麼用。\n先裝起來。\n- 帳篷\n- 睡袋\n再打開。\n就好了。", nil, "blog", ""},
		{tone.RuleEmoji, "✅ 帳篷好搭\n✅ 睡袋很暖", "帳篷好搭✅睡袋很暖", nil, "ig", ""},
		{tone.RuleBold, "這**真的**很好。", "這真的很好。", nil, "fb", ""},
		{tone.RuleStack, "這是一個讓每個人都能在家裡自己動手完成的小型工具。", "這是一個很好用的工具。", own("stack"), "", ""},
		{tone.RuleFlat, even, "好吃。我跟你說那家店的老闆超兇但是麵真的很好吃。" + strings.Repeat("好。下次我要帶你們所有人一起去吃一次看看。", 4), nil, "", ""},
		{tone.RuleGlue, paras("去爬山。", "此外，下雨了。", "更重要的是，沒帶傘。"), paras("去爬山。", "此外，下雨了。", "沒帶傘。", "很慘。", "回家。"), own("此外", "更重要的是"), "", ""},
		{tone.RuleSwap, "這可以提升速度，也能增強效果，還會提高心情。", "這可以提升速度，也能提升效果，還會提升心情。", own("提升", "增強", "提高"), "", ""},
	} {
		k := tone.Look{Place: tone.PlaceOf(x.place)}
		has := func(text string, k tone.Look) bool {
			return slices.ContainsFunc(tone.Sniff(text, k), func(s tone.Smell) bool { return s.Rule == x.rule })
		}
		if !has(x.bad, tone.Look{Place: k.Place, Given: map[bool]string{true: x.given}[strings.HasPrefix(x.bad, "關於")]}) {
			t.Errorf("%s 該抓到：%s", x.rule, x.bad)
		}
		if has(x.good, tone.Look{Place: k.Place, Given: map[bool]string{true: x.given}[strings.HasPrefix(x.good, "關於")]}) {
			t.Errorf("%s 不該抓：%s", x.rule, x.good)
		}
		if x.own != nil {
			if has(x.bad, tone.Look{Place: k.Place, Style: x.own}) {
				t.Errorf("%s 自己會用就要放行：%s", x.rule, x.bad)
			}
			if !has(x.bad, tone.Look{Place: k.Place, Style: own()}) {
				t.Errorf("%s 自己不會用就要抓：%s", x.rule, x.bad)
			}
		}
		if x.given != "" && !strings.HasPrefix(x.bad, "關於") && has(x.bad, tone.Look{Place: k.Place, Given: x.given}) {
			t.Errorf("%s 是他自己給的話，不該抓：%s", x.rule, x.bad)
		}
	}
	// 引號、程式碼裡的字不看
	if got := tone.Sniff("他說「說白了就是懶」。\n```\n軟件--默認\n```\n`軟件`", tone.Look{Place: tone.PlaceOf("blog")}); len(got) > 0 {
		t.Errorf("引號和程式碼裡的也抓了：%+v", got)
	}
	// 每一處都對得回原文
	for _, s := range tone.Sniff("好😂。"+tonetest.AIPost, tone.Look{Place: tone.PlaceOf("threads")}) {
		if !strings.Contains(tonetest.AIPost, s.Text) || s.Text != strings.TrimSpace(("好😂。" + tonetest.AIPost)[s.From:s.To]) {
			t.Errorf("位置不對：%+v", s)
		}
	}
}

// 節奏跟自己比：講話長短差很多的人，要求高一點；本來就很平均的人不強求。
func TestFlatByStyle(t *testing.T) {
	text := strings.Repeat("這家店的麵真的很好吃喔。昨天跟朋友又去了。", 5) // 長短落差 0.18 左右
	mid := strings.Repeat("這家店的麵真的很好吃喔我說真的。昨天又跟他去了。", 5)
	at := func(text string, cv float64) bool {
		s := own("說真的")
		s.Sents, s.CV = 100, cv
		return slices.ContainsFunc(tone.Sniff(text, tone.Look{Style: s}), func(x tone.Smell) bool { return x.Rule == tone.RuleFlat })
	}
	if !at(text, 0.7) || at(mid, 0.4) || !at(mid, 0.75) {
		t.Errorf("%v %v %v", at(text, 0.7), at(mid, 0.4), at(mid, 0.75))
	}
}

func TestPosts(t *testing.T) {
	for _, id := range []string{"threads", "ig", "fb", "blog"} {
		k := tone.Look{Place: tone.PlaceOf(id)}
		if got := tone.Sniff(tonetest.HumanPost, k); len(got) > 0 {
			t.Errorf("%s：真人寫的抓到 %d 處：%+v", id, len(got), got)
		}
		if got := tone.Sniff(tonetest.AIPost, k); len(got) < 6 {
			t.Errorf("%s：AI 寫的只抓到 %d 處：%+v", id, len(got), got)
		}
	}
}

func TestFixMarks(t *testing.T) {
	for in, want := range map[string]string{
		"今天很累, 不想動.":                "今天很累，不想動。",
		"看 https://a.tw/x?好,b 就好":   "看 https://a.tw/x?好,b 就好",
		"他說\"好\"。":                  "他說「好」。",
		"3,000 元, v1.2.3 和 `好,啊`😂!": "3,000 元，v1.2.3 和 `好,啊`😂!",
		"```\n好,啊\n```":             "```\n好,啊\n```",
	} {
		if got, _ := tone.FixMarks(in, nil, ""); got != want {
			t.Errorf("%q → %q，要 %q", in, got, want)
		}
	}
	if _, n := tone.FixMarks("好,啊", &tone.Style{Msgs: 1000, Half: 80}, ""); n != 0 {
		t.Error("平常就打半形的人不要改")
	}
}
