package tone_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/tone"
)

func TestGroupTopicsBasic(t *testing.T) {
	base := time.Date(2025, 4, 1, 12, 0, 0, 0, time.Local)
	at := func(day, min, sec int) int64 {
		return base.Add(time.Duration(day)*24*time.Hour + time.Duration(min)*time.Minute + time.Duration(sec)*time.Second).UnixMilli()
	}
	// 一般熱度（3 天以上，每天約 8 則 -> 30 分鐘開話題、15 分鐘接話）
	c := &chat.Conv{
		ID: "fb:room1", Source: "facebook", Title: "週末出遊群", Group: true,
		People: []string{"小美", "阿明", "本人"},
	}
	for d := range 20 {
		// 1) 你開話題，小美 2 分鐘後接，阿明 4 分鐘後再接（計為 1 次有人接、120 秒、2 則）
		c.Msgs = append(c.Msgs,
			chat.Msg{Who: "本人", Me: true, T: at(d, 0, 0), Text: fmt.Sprintf("第%d天中午吃什麼", d)},
			chat.Msg{Who: "本人", Me: true, T: at(d, 0, 20), Text: "好餓"}, // 自己補一句不算有人接
			chat.Msg{Who: "小美", T: at(d, 2, 0), Text: "吃拉麵"},
			chat.Msg{Who: "阿明", T: at(d, 4, 0), Text: "加一"},
			// 系統訊息與通話都要排除
			chat.Msg{Who: "小美", T: at(d, 5, 0), Kind: chat.System, Text: "小美釘選了一則訊息。"},
			chat.Msg{Who: "小美", T: at(d, 5, 10), Pic: chat.Call, Kind: chat.Media, Text: "通話"},
		)
		// 2) 只隔 20 分鐘（不到 30 分鐘），不算新開話題
		c.Msgs = append(c.Msgs,
			chat.Msg{Who: "阿明", T: at(d, 24, 0), Text: "那約幾點"},
		)
		// 3) 安靜 41 分鐘後你開話題：前 6 天沒人接（第 6 天超過 15 分鐘才回，也算沒接）；後面幾天有人接
		c.Msgs = append(c.Msgs,
			chat.Msg{Who: "本人", Me: true, T: at(d, 65, 0), Text: fmt.Sprintf("第%d天晚上有空嗎", d)},
		)
		switch {
		case d == 5:
			c.Msgs = append(c.Msgs, chat.Msg{Who: "阿明", T: at(d, 85, 0), Text: "太晚才看到"}) // 隔 20 分鐘才回，超過 15 分鐘
		case d >= 6:
			c.Msgs = append(c.Msgs, chat.Msg{Who: "小美", T: at(d, 67, 0), Text: "我有空"})
		}
		// 4) 安靜 60 分鐘後小美開話題，每次都 60 秒內有人接，你再回一句讓 Analyze 有足夠範例
		c.Msgs = append(c.Msgs,
			chat.Msg{Who: "小美", T: at(d, 150, 0), Text: fmt.Sprintf("第%d天順便帶傘", d)},
			chat.Msg{Who: "阿明", T: at(d, 151, 0), Text: fmt.Sprintf("好喔第%d天", d)},
			chat.Msg{Who: "本人", Me: true, T: at(d, 152, 0), Text: fmt.Sprintf("我也帶%d", d)},
		)
	}

	lib := &chat.Library{Convs: []*chat.Conv{c}}
	lib.Settle(map[string]string{"facebook": "本人"})

	r := tone.RanksOf(lib, c.Person, 0)
	if r == nil || r.Topics == nil {
		t.Fatal("沒有算出開話題統計")
	}
	tp := r.Topics
	if tp.OpenMin != 30 || tp.OpenMax != 30 || tp.ReplyMin != 15 || tp.ReplyMax != 15 {
		t.Errorf("一般群組門檻不對：%+v", tp)
	}
	if tp.Mine.N != 40 || tp.Mine.Answered != 34 || tp.Mine.WaitSec != 120 {
		t.Errorf("你的統計不對：%+v", tp.Mine)
	}
	if tp.Others.People != 1 || tp.Others.N != 20 || tp.Others.Answered != 20 || tp.Others.WaitSec != 60 || tp.Others.Replies != 2 {
		t.Errorf("其他人統計不對：%+v", tp.Others)
	}
	if len(tp.ByCount) != 2 || !tp.ByCount[0].Me || tp.ByCount[0].N != 40 {
		t.Errorf("開話題次數排行不對：%+v", tp.ByCount)
	}
	if len(tp.ByRate) != 2 || tp.ByRate[0].Name != "小美" || tp.ByRate[0].Rate() != 100 || !tp.ByRate[1].Me || tp.ByRate[1].Rate() != 85 {
		t.Errorf("被接率排行不對：%+v", tp.ByRate)
	}
	if len(tp.Cold) != 5 {
		t.Errorf("沒人接例子應該留 5 個，實際 %d 個", len(tp.Cold))
	}
	if tp.Cold[0].T < tp.Cold[1].T || tp.Cold[0].Start == "" {
		t.Errorf("沒人接例子排序或開頭不對：%+v", tp.Cold)
	}
	// 點例子要找得到正確那一則
	th := tone.OpenThread(lib, tp.Cold[0].ConvID, tp.Cold[0].T)
	if th == nil {
		t.Fatal("打不開沒人接的完整對話")
	}
	idx := th.Near(tp.Cold[0].T, tp.Cold[0].Start)
	if got := th.Said(idx); got.T != tp.Cold[0].T || !got.Me {
		t.Errorf("定位錯則：%d != %d (%+v)", got.T, tp.Cold[0].T, got)
	}

	// 總覽裡的「你在群組開話題，平均幾成有人接」也要算對
	st, err := tone.Analyze(lib, tone.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if st.Stats.TopicOpens != 40 || st.Stats.TopicReplied != 34 {
		t.Errorf("總覽群組開話題不對：opens=%d replied=%d", st.Stats.TopicOpens, st.Stats.TopicReplied)
	}
}

func TestGroupTopicsHeatAndDiscord(t *testing.T) {
	base := time.Date(2025, 5, 1, 10, 0, 0, 0, time.Local)
	// 熱鬧頻道：連續 4 天每天 45 則 -> 安靜 20 分鐘算開話題、15 分鐘內有人接
	hot := &chat.Conv{
		ID: "discord:1/hot", Source: chat.DiscordSource, Title: "大伺服器", Channel: "熱鬧頻道",
		People: []string{"小測（me1）", "貓王（c1）", "貓王（c2）"},
	}
	for d := range 4 {
		day := base.Add(time.Duration(d) * 24 * time.Hour)
		// 每天先由你開話題，貓王 c1 10 秒後接；後面塞滿 43 則，最後間隔 22 分鐘由貓王 c2 再開一次（你 30 秒後接）
		hot.Msgs = append(hot.Msgs,
			chat.Msg{Who: "小測（me1）", Me: true, T: day.UnixMilli(), Text: "早安各位"},
			chat.Msg{Who: "貓王（c1）", T: day.Add(10 * time.Second).UnixMilli(), Text: "早啊"},
		)
		for k := range 41 {
			hot.Msgs = append(hot.Msgs, chat.Msg{
				Who: []string{"貓王（c1）", "小測（me1）"}[k%2], Me: k%2 == 1,
				T:    day.Add(time.Duration(k+1) * 30 * time.Second).UnixMilli(),
				Text: fmt.Sprintf("聊天 %d", k),
			})
		}
		last := day.Add(42 * 30 * time.Second)
		// 22 分鐘安靜後（超過熱鬧門檻 20 分鐘，不到一般 30 分鐘）
		hot.Msgs = append(hot.Msgs,
			chat.Msg{Who: "貓王（c2）", T: last.Add(22 * time.Minute).UnixMilli(), Text: "晚上打嗎"},
			chat.Msg{Who: "小測（me1）", Me: true, T: last.Add(22*time.Minute + 30*time.Second).UnixMilli(), Text: "打"},
			// 機器人指令和系統訊息要略過
			chat.Msg{Who: "小測（me1）", Me: true, T: last.Add(23 * time.Minute).UnixMilli(), Kind: chat.System, Text: "!roll"},
		)
	}

	// 慢熱頻道：連續 4 天每天 2 則 -> 安靜 60 分鐘算開話題、30 分鐘內有人接
	slow := &chat.Conv{
		ID: "discord:1/slow", Source: chat.DiscordSource, Title: "大伺服器", Channel: "慢熱頻道",
		People: []string{"小測（me1）", "貓王（c1）"},
	}
	for d := range 4 {
		day := base.Add(time.Duration(d) * 24 * time.Hour)
		slow.Msgs = append(slow.Msgs,
			chat.Msg{Who: "小測（me1）", Me: true, T: day.UnixMilli(), Text: fmt.Sprintf("慢問 %d", d)},
			// 20 分鐘後才回（超過 15 分鐘，但在慢熱 30 分鐘內 -> 算有人接！）
			chat.Msg{Who: "貓王（c1）", T: day.Add(20 * time.Minute).UnixMilli(), Text: "慢回"},
		)
	}

	lib := &chat.Library{Convs: []*chat.Conv{hot, slow}}
	lib.Settle(map[string]string{chat.DiscordSource: "小測（me1）"})

	rHot := tone.SpotOf(lib, hot.Person, hot.ID, 0)
	if rHot == nil || rHot.Ranks == nil || rHot.Ranks.Topics == nil {
		t.Fatal("熱鬧頻道沒算出開話題")
	}
	if tp := rHot.Ranks.Topics; tp.OpenMin != 20 || tp.ReplyMin != 15 || tp.Total != 8 {
		t.Errorf("熱鬧頻道門檻或次數不對：%+v", tp)
	} else {
		// 兩個同名「貓王」必須分開顯示帳號
		names := make([]string, len(tp.ByCount))
		for i, w := range tp.ByCount {
			names[i] = w.Name
		}
		if !slices.Contains(names, "貓王（c2）") {
			t.Errorf("同名成員沒寫出帳號：%v", names)
		}
	}

	rSlow := tone.SpotOf(lib, slow.Person, slow.ID, 0)
	if rSlow == nil || rSlow.Ranks == nil || rSlow.Ranks.Topics == nil {
		t.Fatal("慢熱頻道沒算出開話題")
	}
	if tp := rSlow.Ranks.Topics; tp.OpenMin != 60 || tp.ReplyMin != 30 || tp.Mine.N != 4 || tp.Mine.Answered != 4 {
		t.Errorf("慢熱頻道門檻或統計不對：%+v", tp)
	}

	// 整個伺服器一起看：門檻會寫出範圍（20-60 分鐘 / 15-30 分鐘），且總數合起來
	rAll := tone.SpotOf(lib, hot.Person, "", 0)
	if tp := rAll.Ranks.Topics; tp.OpenMin != 20 || tp.OpenMax != 60 || tp.ReplyMin != 15 || tp.ReplyMax != 30 || tp.Total != 12 || tp.Mine.N != 8 {
		t.Errorf("整個伺服器彙總不對：%+v", tp)
	}
}
