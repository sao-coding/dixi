package tone_test

import (
	"slices"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

func TestRoomCardGroup(t *testing.T) {
	d := t.TempDir()
	if err := tonetest.WriteGroups(d); err != nil {
		t.Fatal(err)
	}
	lib, err := chat.Load([]string{d}, discordMe, nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := tone.Analyze(lib, tone.Options{Years: 5})
	if err != nil {
		t.Fatal(err)
	}
	p := personOf(t, r, "讀書會")
	rc := tone.RoomCardOf(lib, p.ID)
	if rc.Server || rc.OnlyMe {
		t.Fatalf("讀書會不該是伺服器或 OnlyMe：%+v", rc)
	}
	if rc.Members != 5 || rc.Speakers != 5 || rc.Mine == 0 || rc.Theirs == 0 || rc.Days == 0 {
		t.Errorf("群組基本統計不對：%+v", rc)
	}
	if rc.Mine != p.Mine || rc.Theirs != p.Theirs || rc.Rank != p.Rank || len(rc.Talk) != 5 {
		t.Errorf("群組發言排行不對：rc.Mine=%d/%d rc.Talk=%v p.Talk=%v", rc.Mine, rc.Theirs, rc.Talk, p.Talk)
	}
	if rc.Topics == nil || rc.Topics.Total == 0 {
		t.Errorf("群組應該有開話題統計：%+v", rc.Topics)
	}
	if rc.BestDay == 0 || rc.BestDayN == 0 {
		t.Errorf("應該有最熱鬧的一天：%+v", rc)
	}
	if !slices.Contains(rc.HiddenNames, "讀書會") || !slices.Contains(rc.HiddenNames, "周杰森") {
		t.Errorf("HiddenNames 缺少群組或成員名字：%v", rc.HiddenNames)
	}
	hasName := tone.NewNameFilter(rc.HiddenNames)
	if !hasName("去讀書會") || !hasName("問杰森") || hasName("喝珍奶") {
		t.Error("NewNameFilter 過濾結果不對")
	}
}

func TestRoomCardServer(t *testing.T) {
	d := t.TempDir()
	if err := tonetest.WriteServers(d); err != nil {
		t.Fatal(err)
	}
	lib, err := chat.Load([]string{d}, discordMe, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range lib.Convs {
		c.Off = c.Channel == "深夜食堂"
	}
	r, err := tone.Analyze(lib, tone.Options{Years: 5})
	if err != nil {
		t.Fatal(err)
	}
	p := personOf(t, r, "週末桌遊團")
	rc := tone.RoomCardOf(lib, p.ID)
	if !rc.Server || rc.OnlyMe {
		t.Fatalf("週末桌遊團應該是伺服器：%+v", rc)
	}
	if rc.Mine != p.Mine || rc.Theirs != p.Theirs {
		t.Errorf("伺服器總則數應排除關掉的頻道：got %d/%d, want %d/%d", rc.Mine, rc.Theirs, p.Mine, p.Theirs)
	}
	if len(rc.Channels) == 0 || rc.Channels[0].Name != "大廳" {
		t.Errorf("最常講話頻道應為大廳：%v", rc.Channels)
	}
	for _, ch := range rc.Channels {
		if ch.Name == "深夜食堂" {
			t.Error("關掉的頻道不該出現在 RoomCard.Channels")
		}
		if ch.Mine == 0 {
			t.Errorf("沒說過話的頻道不該列進常用頻道：%v", ch)
		}
	}
	if !slices.Contains(rc.HiddenNames, "週末桌遊團") || !slices.Contains(rc.HiddenNames, "深夜食堂") || !slices.Contains(rc.HiddenNames, "約團") {
		t.Errorf("HiddenNames 應包含伺服器與所有頻道名稱：%v", rc.HiddenNames)
	}
	var sumHours int
	for h := range 24 {
		sumHours += rc.MineHours[h] + rc.TheirHours[h]
	}
	if sumHours != rc.Mine+rc.Theirs {
		t.Errorf("24小時總和 %d 與總則數 %d 不符", sumHours, rc.Mine+rc.Theirs)
	}
}

func TestRoomCardOnlyMeAndEdgeCases(t *testing.T) {
	c := &chat.Conv{
		ID: "dc/only", Source: "discord-package", Person: "only", Name: "只有我", Group: true, OnlyMe: true,
		People: []string{"測試本人"},
		Msgs: []chat.Msg{
			{Who: "測試本人", Me: true, T: time.Date(2025, 4, 1, 10, 0, 0, 0, time.Local).UnixMilli(), Text: "第一則"},
			{Who: "測試本人", Me: true, T: time.Date(2025, 4, 1, 11, 0, 0, 0, time.Local).UnixMilli(), Kind: chat.Media, Pic: chat.Photo},
		},
	}
	aside := &chat.Conv{ID: "dc/aside", Source: "discord-package", Person: "only", Group: true, Aside: true, Msgs: []chat.Msg{{Who: "測試本人", Me: true, T: time.Date(2025, 4, 2, 10, 0, 0, 0, time.Local).UnixMilli(), Text: "略過"}}}
	lib := &chat.Library{Convs: []*chat.Conv{c, aside}, Me: map[string]string{"discord-package": "測試本人"}}
	rc := tone.RoomCardOf(lib, "only")
	if !rc.OnlyMe || rc.Mine != 2 || rc.Theirs != 0 || rc.Spree != nil || len(rc.Talk) != 0 || rc.Topics != nil {
		t.Errorf("OnlyMe RoomCard 結果不對：%+v", rc)
	}
	if tone.RoomCardOf(lib, "missing").Mine != 0 {
		t.Error("找不到的群組應回傳空 RoomCard")
	}
}

func TestRoomCardYearHoursIsolation(t *testing.T) {
	// 驗證 RoomCard.YearHours 只算這個群組（或伺服器全部開啟的頻道），不混進一對一、其他群組、Aside 或關掉的頻道。
	targetCh1 := &chat.Conv{
		ID: "dc/s1", Source: "discord", Person: "srvA", Name: "群A", Channel: "一般", Group: true,
		People: []string{"小測", "阿棋"},
		Msgs: []chat.Msg{
			{Who: "阿棋", Me: false, T: on(2024, 5, 1, 1), Text: "夜聊"},
			{Who: "小測", Me: true, T: on(2024, 5, 1, 1) + 60e3, Text: "還沒睡"},
			{Who: "阿棋", Me: false, T: on(2025, 5, 1, 21), Text: "晚安前"},
			{Who: "小測", Me: true, T: on(2025, 5, 1, 21) + 60e3, Kind: chat.Media, Pic: chat.Photo},
			{Who: "小測", Me: true, T: on(2025, 5, 1, 22), Kind: chat.Media, Pic: chat.Call}, // 通話不算
			{Who: "系統", Me: false, T: on(2025, 5, 1, 23), Kind: chat.System, Text: "加入"},   // 系統不算
		},
	}
	targetCh2 := &chat.Conv{
		ID: "dc/s2", Source: "discord", Person: "srvA", Name: "群A", Channel: "約團", Group: true,
		People: []string{"小測", "阿棋"},
		Msgs: []chat.Msg{
			{Who: "阿棋", Me: false, T: on(2025, 6, 1, 21), Text: "週五見"},
		},
	}
	offCh := &chat.Conv{
		ID: "dc/off", Source: "discord", Person: "srvA", Name: "群A", Channel: "關閉", Group: true, Off: true,
		People: []string{"小測", "阿棋"},
		Msgs:   []chat.Msg{{Who: "小測", Me: true, T: on(2023, 1, 1, 9), Text: "關掉的頻道"}},
	}
	asideCh := &chat.Conv{
		ID: "dc/aside", Source: "discord", Person: "srvA", Name: "群A", Channel: "私藏", Group: true, Aside: true,
		People: []string{"小測", "阿棋"},
		Msgs:   []chat.Msg{{Who: "小測", Me: true, T: on(2022, 1, 1, 9), Text: "Aside"}},
	}
	otherRoom := &chat.Conv{
		ID: "ig/other", Source: "instagram", Person: "roomB", Name: "別群", Group: true,
		People: []string{"小測", "小美"},
		Msgs:   []chat.Msg{{Who: "小美", Me: false, T: on(2021, 1, 1, 14), Text: "別群"}},
	}
	directChat := &chat.Conv{
		ID: "ig/dm", Source: "instagram", Person: "dm1", Name: "小美",
		People: []string{"小測", "小美"},
		Msgs:   []chat.Msg{{Who: "小測", Me: true, T: on(2020, 1, 1, 10), Text: "一對一"}},
	}
	lib := &chat.Library{
		Convs: []*chat.Conv{targetCh1, targetCh2, offCh, asideCh, otherRoom, directChat},
		Me:    map[string]string{"discord": "小測", "instagram": "小測"},
	}
	rc := tone.RoomCardOf(lib, "srvA")
	if len(rc.YearHours) != 2 || rc.YearHours[0].Year != 2024 || rc.YearHours[1].Year != 2025 {
		t.Fatalf("應只有 2024 與 2025 兩年，不能混入其他群／關閉／Aside／一對一：%+v", rc.YearHours)
	}
	if rc.YearHours[0].N != 2 || rc.YearHours[0].Hours[1] != 2 {
		t.Errorf("2024 統計不對：%+v", rc.YearHours[0])
	}
	if rc.YearHours[1].N != 3 || rc.YearHours[1].Hours[21] != 3 {
		t.Errorf("2025 應合計 s1 與 s2 且排除通話與系統：%+v", rc.YearHours[1])
	}
	tot := 0
	for _, y := range rc.YearHours {
		tot += y.N
		var sumH, sumW int
		for h := range 24 {
			sumH += y.Hours[h]
		}
		for d := range 7 {
			sumW += y.Week[d]
		}
		if sumH != y.N || sumW != y.N {
			t.Errorf("%d 年 Hours=%d Week=%d 與 N=%d 不符", y.Year, sumH, sumW, y.N)
		}
	}
	if tot != rc.Mine+rc.Theirs {
		t.Errorf("YearHours 總和 %d != Mine+Theirs %d", tot, rc.Mine+rc.Theirs)
	}
	if ms := rc.MineSummary(); ms.N != rc.Mine || ms.Hours[1] != 1 || ms.Hours[21] != 1 {
		t.Errorf("RoomCard.MineSummary 應只算你：%+v (Mine=%d)", ms, rc.Mine)
	}
}

func TestRoomCardMemberHoursTop6(t *testing.T) {
	// 7 位成員，「你」排第 2 名：應放「你」+ 其他人前 5 名（跳過你往下補到第 6 名），共 6 條
	counts := []struct {
		who string
		me  bool
		n   int
		hr  int
	}{
		{"甲", false, 40, 10},
		{"小測", true, 35, 22},
		{"乙", false, 30, 11},
		{"丙", false, 25, 12},
		{"丁", false, 20, 13},
		{"戊", false, 15, 14},
		{"己", false, 10, 15},
	}
	c := &chat.Conv{ID: "ig/r7", Source: "instagram", Person: "r7", Name: "七人群", Group: true}
	for _, x := range counts {
		c.People = append(c.People, x.who)
		for i := range x.n {
			c.Msgs = append(c.Msgs, chat.Msg{Who: x.who, Me: x.me, T: on(2025, 5, 1, x.hr) + int64(i)*1000, Text: "嗨"})
		}
	}
	rc := tone.RoomCardOf((&chat.Library{Convs: []*chat.Conv{c}, Me: map[string]string{"instagram": "小測"}}), "r7")
	if len(rc.MemberHours) != 6 {
		t.Fatalf("應放 6 條（你 + 前 5 位其他成員）：%+v", rc.MemberHours)
	}
	if !rc.MemberHours[0].Me || rc.MemberHours[0].Name != "你" || rc.MemberHours[0].N != 35 {
		t.Errorf("第 1 條應為你：%+v", rc.MemberHours[0])
	}
	for i, want := range []string{"甲", "乙", "丙", "丁", "戊"} {
		if rc.MemberHours[i+1].Name != want {
			t.Errorf("第 %d 條應為 %s，實為 %+v", i+2, want, rc.MemberHours[i+1])
		}
	}

	// 「你」排第 7 名：仍放你 + 前 5 名其他人，不含第 6 名其他人
	c2 := &chat.Conv{ID: "ig/r7b", Source: "instagram", Person: "r7b", Name: "七人群B", Group: true}
	counts[1].n = 5
	for _, x := range counts {
		c2.People = append(c2.People, x.who)
		for i := range x.n {
			c2.Msgs = append(c2.Msgs, chat.Msg{Who: x.who, Me: x.me, T: on(2025, 5, 1, x.hr) + int64(i)*1000, Text: "嗨"})
		}
	}
	rc2 := tone.RoomCardOf((&chat.Library{Convs: []*chat.Conv{c2}, Me: map[string]string{"instagram": "小測"}}), "r7b")
	if len(rc2.MemberHours) != 6 || rc2.MemberHours[5].Name != "戊" {
		t.Errorf("應放你 + 前 5 名其他人（到戊為止）：%+v", rc2.MemberHours)
	}
}
