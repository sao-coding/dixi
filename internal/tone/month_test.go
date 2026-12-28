package tone

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"dixi/internal/chat"
)

func TestMonthNightsAndBounds(t *testing.T) {
	c := &chat.Conv{ID: "a", Source: "facebook"}
	add(add(add(add(add(add(add(add(add(c, "2024-12-31 23:50", false, "跨年了"), "2025-01-01 00:30", true, "新年快樂"), "2025-01-01 05:20", false, "早"), "2025-01-01 05:25", true, "早安"), "2025-01-10 12:00", true, "午安"), "2025-01-31 23:55", false, "還沒睡"), "2025-02-01 01:20", false, "還在嗎"), "2025-02-01 01:40", true, "還在聊"), "2025-02-10 14:00", true, "二月好")

	lib := yearLib(c)

	dec := ReviewMonth(lib, 2024, 12, nil, ReviewScope{})
	if dec.Year != 2024 || dec.Month != 12 || dec.PrevYear != 2024 || dec.PrevMonth != 11 {
		t.Fatalf("跨月基本欄位不對：%+v", dec)
	}
	if len(dec.Days) != 31 || dec.Mine != 0 {
		t.Errorf("2024-12 天數或則數不對：days=%d mine=%d", len(dec.Days), dec.Mine)
	}
	if len(dec.Nights) != 1 || dec.Nights[0].Day != 30 || dec.Nights[0].After != 6*60+30 {
		t.Errorf("元旦 0:30 應歸在 2024-12-31 晚：%+v", dec.Nights)
	}

	jan := ReviewMonth(lib, 2025, 1, nil, ReviewScope{})
	if jan.PrevYear != 2024 || jan.PrevMonth != 12 {
		t.Errorf("2025-01 的上個月應跨年到 2024-12：got %d-%d", jan.PrevYear, jan.PrevMonth)
	}
	if jan.Mine != 3 || jan.Active != 2 {
		t.Errorf("2025-01 應有 3 則、2 天：mine=%d active=%d", jan.Mine, jan.Active)
	}
	if len(jan.Nights) != 1 || jan.Nights[0].Day != 30 || jan.Nights[0].After != 7*60+40 {
		t.Errorf("2/1 01:40 應歸在 2025-01-31 晚：%+v", jan.Nights)
	}

	feb24 := ReviewMonth(lib, 2024, 2, nil, ReviewScope{})
	feb25 := ReviewMonth(lib, 2025, 2, nil, ReviewScope{})
	if len(feb24.Days) != 29 || len(feb25.Days) != 28 {
		t.Errorf("閏年 2 月天數不對：2024=%d 2025=%d", len(feb24.Days), len(feb25.Days))
	}
}

func TestMonthLocalTimezone(t *testing.T) {
	c := &chat.Conv{ID: "tz", Source: "instagram"}
	t1 := time.Date(2025, 3, 1, 0, 5, 0, 0, time.Local)
	t2 := time.Date(2025, 3, 31, 23, 55, 0, 0, time.Local)
	c.Msgs = []chat.Msg{
		{Who: "我", Me: true, T: t1.UnixMilli(), Text: "月初"},
		{Who: "我", Me: true, T: t2.UnixMilli(), Text: "月底"},
	}
	lib := yearLib(c)
	yms, counts := MyMonths(lib, nil, ReviewScope{})
	if !slices.Equal(yms, []int{202503}) || !slices.Equal(counts, []int{2}) {
		t.Fatalf("當地時區月份切分不對：yms=%v counts=%v", yms, counts)
	}
	m := ReviewMonth(lib, 2025, 3, nil, ReviewScope{})
	if m.Days[0] != 1 || m.Days[30] != 1 || m.Streak != [2]int{0, 0} {
		t.Errorf("月初月底應落在第 0 與第 30 天：days[0]=%d days[30]=%d", m.Days[0], m.Days[30])
	}
}

func TestMonthBeforeAndCover(t *testing.T) {
	daily := func(id, src, from, to string, n int) *chat.Conv {
		c := &chat.Conv{ID: id, Source: src}
		a, _ := time.ParseInLocation(time.DateOnly, from, time.Local)
		b, _ := time.ParseInLocation(time.DateOnly, to, time.Local)
		for d := a; !d.After(b); d = d.AddDate(0, 0, 1) {
			for i := range n {
				add(c, d.Format(time.DateOnly)+fmt.Sprintf(" 12:%02d", i), true, "早安")
			}
		}
		return c
	}

	fb := daily("fb", "facebook", "2024-11-28", "2025-02-05", 2)
	ig := daily("ig", "instagram", "2024-11-28", "2025-01-16", 1)
	lib := yearLib(fb, ig)

	// 2025-01（跨年比 2024-12），IG 只到 1/16，所以只公平比較 1/1..1/15（15 天）
	jan := ReviewMonth(lib, 2025, 1, nil, ReviewScope{})
	if jan.Before == nil || jan.Before.To.Format(time.DateOnly) != "2025-01-15" || jan.Before.Now != 15*3 || jan.Before.Then != 15*3 {
		t.Errorf("跨年且 IG 提早結束的比較不對：%+v", jan.Before)
	}
	if len(jan.Short) != 1 || jan.Short[0].Source != "instagram" {
		t.Errorf("應該標出 Instagram 較早結束：%+v", jan.Short)
	}

	// 只看 Messenger 單一平台時，不該受到 Instagram 提早結束影響
	janFB := ReviewMonth(lib, 2025, 1, nil, ReviewScope{Source: "messenger"})
	if janFB.Before == nil || janFB.Before.To.Format(time.DateOnly) != "2025-01-31" || janFB.Before.Now != 31*2 || janFB.Before.Then != 31*2 {
		t.Errorf("單一平台比較不該被別的平台截斷：%+v", janFB.Before)
	}
	if len(janFB.Short) != 0 {
		t.Errorf("單一平台不該出現其他平台的 Short：%+v", janFB.Short)
	}
}

func TestMonthFewMessages(t *testing.T) {
	c := &chat.Conv{ID: "few", Source: "line", Person: "小花", Name: "小花"}
	add(add(add(add(c, "2025-05-03 10:00", true, "在嗎"), "2025-05-03 10:05", false, "在"), "2025-05-04 11:00", true, "好"), "2025-05-20 20:00", true, "晚安")

	m := ReviewMonth(yearLib(c), 2025, 5, nil, ReviewScope{})
	if m.Mine != 3 || m.Active != 3 {
		t.Fatalf("訊息數不對：mine=%d active=%d", m.Mine, m.Active)
	}
	if m.WordsOK() || len(m.Words) > 0 {
		t.Errorf("訊息很少不該硬湊常用詞：ok=%v words=%+v", m.WordsOK(), m.Words)
	}
	if len(m.Hours) > 0 {
		t.Errorf("不到 %d 則不該出時段分布：%+v", MinMonthHourMsgs, m.Hours)
	}
	if m.Spree != nil || m.Before != nil {
		t.Errorf("訊息很少不該有暢聊或上月比對：spree=%+v before=%+v", m.Spree, m.Before)
	}
}

func TestMonthWords(t *testing.T) {
	c := &chat.Conv{ID: "w", Source: "facebook"}
	for i := range 80 {
		d := time.Date(2025, 6, 1+i/4, 12, i%4, 0, 0, time.Local).Format("2006-01-02 15:04")
		add(c, d, true, "普通日常")
	}
	for i := range 80 {
		d := time.Date(2025, 7, 1+i/4, 12, i%4, 0, 0, time.Local).Format("2006-01-02 15:04")
		s := "普通日常"
		if i%10 == 0 {
			s = "超絕大笑"
		}
		add(c, d, true, s)
	}
	lib := yearLib(c)

	// 7 月有 6 月可比：找出「超絕大笑」為新詞
	jul := ReviewMonth(lib, 2025, 7, nil, ReviewScope{})
	if !jul.WordsOK() || !jul.WordsCompared || len(jul.Words) != 1 || jul.Words[0].Word != "超絕大笑" {
		t.Errorf("7 月新詞不對：ok=%v cmp=%v words=%+v", jul.WordsOK(), jul.WordsCompared, jul.Words)
	}

	// 6 月沒有上個月可比，但本身 >= 60 則：降級顯示本月常說的詞
	jun := ReviewMonth(lib, 2025, 6, nil, ReviewScope{})
	if !jun.WordsOK() || jun.WordsCompared || len(jun.Words) == 0 || jun.Words[0].Word != "普通日常" {
		t.Errorf("6 月無上月時應列本月常用詞：ok=%v cmp=%v words=%+v", jun.WordsOK(), jun.WordsCompared, jun.Words)
	}
}

func TestMonthScopes(t *testing.T) {
	fbDM := &chat.Conv{ID: "fb1", Source: "facebook", Person: "p1", Name: "小滿"}
	add(add(fbDM, "2025-04-02 10:00", true, "吃早餐"), "2025-04-02 10:01", false, "吃了")
	sealedDM := &chat.Conv{ID: "fb2", Source: "sealed", Person: "p1", Name: "小滿"}
	add(sealedDM, "2025-04-03 10:00", true, "加密聊")
	igGrp := &chat.Conv{ID: "ig1", Source: "instagram", Group: true, Person: "g1", Name: "旅遊團"}
	add(add(igGrp, "2025-04-04 20:00", true, "訂房了嗎"), "2025-04-04 20:01", false, "訂好了")
	dcCh1 := &chat.Conv{ID: "discord:201/c1", Source: "discord", Person: "dc1", Name: "桌遊團", Channel: "大廳"}
	add(add(dcCh1, "2025-04-05 21:00", true, "週末開團"), "2025-04-05 21:02", false, "算我一個")
	dcCh2 := &chat.Conv{ID: "discord:201/c2", Source: "discord", Person: "dc1", Name: "桌遊團", Channel: "宵夜"}
	add(dcCh2, "2025-04-06 23:00", true, "吃鹽酥雞")
	dcOff := &chat.Conv{ID: "discord:201/off", Source: "discord", Person: "dc1", Name: "桌遊團", Channel: "關掉", Off: true}
	add(dcOff, "2025-04-07 10:00", true, "不該算")
	priv := &chat.Conv{ID: "priv", Source: "facebook", Person: "priv", Name: "秘密", Relation: chat.Private}
	add(priv, "2025-04-08 10:00", true, "秘密話")

	lib := yearLib(fbDM, sealedDM, igGrp, dcCh1, dcCh2, dcOff, priv)

	// Messenger 範圍把 facebook 與 sealed 合算為同平台
	fb := ReviewMonth(lib, 2025, 4, nil, ReviewScope{Source: "messenger"})
	if fb.Mine != 2 || fb.ScopeKind != "source" || len(fb.People) != 1 || fb.People[0].Mine != 2 {
		t.Errorf("Messenger 加密前後應合在同一平台：%+v", fb)
	}

	// Discord 整個伺服器範圍
	srv := ReviewMonth(lib, 2025, 4, nil, ReviewScope{Person: "dc1"})
	if srv.ScopeKind != "server" || srv.Mine != 2 || srv.All != 3 || len(srv.Channels) != 2 || len(srv.Talk) != 2 {
		t.Errorf("Discord 伺服器統計不對：mine=%d all=%d ch=%+v talk=%+v", srv.Mine, srv.All, srv.Channels, srv.Talk)
	}

	// Discord 單一頻道範圍
	ch := ReviewMonth(lib, 2025, 4, nil, ReviewScope{Person: "dc1", Thread: "discord:201/c1"})
	if ch.ScopeKind != "channel" || ch.ScopeName != "桌遊團 #大廳" || ch.Mine != 1 || ch.All != 2 {
		t.Errorf("Discord 單一頻道統計不對：%+v", ch)
	}

	// Scopes 清單不包含私密與關掉的頻道
	opts := ReviewScopes(lib, nil)
	for _, o := range opts {
		if o.Scope.Person == "priv" || o.Scope.Thread == "discord:201/off" {
			t.Errorf("不該列出私密或關掉的頻道：%+v", o)
		}
	}
}
