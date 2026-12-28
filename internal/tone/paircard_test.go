package tone_test

import (
	"testing"

	"dixi/internal/chat"
	"dixi/internal/tone"
)

func TestPairCard(t *testing.T) {
	c := &chat.Conv{
		ID: "fb/a", Source: "facebook", Person: "a", Name: "王大明",
		Msgs: []chat.Msg{
			{Who: "王大明", T: on(2025, 3, 1, 21), Text: "哈囉"},
			{Who: "我", Me: true, T: on(2025, 3, 1, 21) + 60e3, Text: "嗨"},
			{Who: "王大明", T: on(2025, 3, 1, 23), Text: "還沒睡嗎"},
			{Who: "我", Me: true, T: on(2025, 3, 2, 10), Text: "早安"},
			{Who: "我", Me: true, T: on(2025, 3, 2, 10) + 10e3, Kind: chat.Media, Pic: chat.Call}, // 通話不算
			{Who: "我", Me: true, T: on(2025, 3, 2, 10) + 20e3, Kind: chat.System, Text: "系統"},
		},
	}
	other := &chat.Conv{ID: "fb/other", Source: "facebook", Person: "b", Name: "其他人", Msgs: []chat.Msg{{Who: "我", Me: true, T: on(2023, 1, 1, 8), Text: "別人"}}}
	room := &chat.Conv{ID: "fb/room", Source: "facebook", Person: "a", Name: "群組", Group: true, Msgs: []chat.Msg{{Who: "我", Me: true, T: on(2024, 1, 1, 9), Text: "群組"}}}
	aside := &chat.Conv{ID: "fb/b", Source: "facebook", Person: "a", Aside: true, Msgs: []chat.Msg{{Who: "我", Me: true, T: on(2025, 3, 2, 11), Text: "忽略"}}}
	onlyMe := &chat.Conv{ID: "dc/c", Source: "discord-package", Person: "a", OnlyMe: true, Msgs: []chat.Msg{{Who: "我", Me: true, T: on(2025, 3, 2, 12), Text: "單方"}}}
	pc := tone.PairCardOf((&chat.Library{Convs: []*chat.Conv{c, other, room, aside, onlyMe}}), "a")
	if pc.TheirHours[21] != 1 || pc.MineHours[21] != 1 || pc.TheirHours[23] != 1 || pc.MineHours[10] != 1 {
		t.Errorf("時段統計不對：me=%v them=%v", pc.MineHours, pc.TheirHours)
	}
	if pc.MineHours[11] != 0 || pc.MineHours[12] != 0 || pc.MineHours[8] != 0 || pc.MineHours[9] != 0 {
		t.Errorf("不該算進其他人、群組、Aside 或 OnlyMe：%v", pc.MineHours)
	}
	if pc.BestDay != on(2025, 3, 1, 0) || pc.BestDayN != 3 || pc.BestDayMe != 1 {
		t.Errorf("最熱鬧的一天不對：%+v", pc)
	}
	if len(pc.YearHours) != 1 || pc.YearHours[0].Year != 2025 || pc.YearHours[0].N != 4 || pc.YearHours[0].Hours[21] != 2 {
		t.Errorf("PairCard.YearHours 不對：%+v", pc.YearHours)
	}
	if ms := pc.MineSummary(); ms.N != 2 || ms.Hours[21] != 1 || ms.Hours[10] != 1 || ms.Hours[23] != 0 {
		t.Errorf("PairCard.MineSummary 應只算你：%+v", ms)
	}
}

func TestPairCardPrivacy(t *testing.T) {
	if !tone.IsSensitive("密碼") || !tone.IsSensitive("看醫生") || tone.IsSensitive("喝珍奶") {
		t.Error("敏感詞過濾結果不對")
	}
	if !tone.NewNameFilter([]string{"王大明"})("問大明") || !tone.NewNameFilter([]string{"Amy Chen"})("找 Amy") || tone.NewNameFilter([]string{"王大明"})("喝珍奶") {
		t.Error("對方名字檢查不對")
	}
}
