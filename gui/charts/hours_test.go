package charts

import (
	"strings"
	"testing"

	"dixi/gui/guitest"
	"dixi/gui/say"
	"dixi/internal/tone"

	"github.com/egoist/mygo/ui"
)

func TestHoursCompareBarAndOmitted(t *testing.T) {
	y24 := tone.YearHours{Year: 2024, N: 120}
	y25 := tone.YearHours{Year: 2025, N: 140}
	y24.Hours[21], y25.Hours[21] = 60, 70
	y24.Week[5], y25.Week[5] = 60, 70
	ys := []tone.YearHours{y24, y25}

	collect := func(spec YearHoursSpec) string {
		tt := guitest.NewTester(func() { ui.Column().Children(func() { DrawYearHoursSection(spec) }) }, 800, 900)
		defer tt.Close()
		all := strings.Join(tt.Texts(), "｜")
		for _, a := range tt.AccessAll() {
			all += "｜" + a.Name
		}
		return all
	}

	// 1. 對照條只算你且足夠 (>=30 則)：顯示「你」對照條與差異說明
	var mine35 tone.YearHours
	mine35.N = 35
	mine35.Hours[0] = 25
	mine35.Hours[21] = 10
	mine35.Week[0] = 25
	mine35.Week[5] = 10
	withBar := collect(YearHoursSpec{
		Ys: ys, mine: mine35, where: "這個群組",
		Title: say.RoomHoursConclusion(ys, "這個群組"),
		Sub:   "單位：占那年這個群組訊息的 %",
	})
	for _, want := range []string{"你（跨年", "你跨所有年份合計", "主圖占那年：", "你多在半夜 12 點出現，比群組晚 3 小時"} {
		if !guitest.SaysPart(withBar, want) {
			t.Errorf("足夠訊息應出現「%s」：%s", want, withBar)
		}
	}

	// 1b. 主圖與「你」對照條各自依自己的最高時段分階（比節奏不比絕對量）
	var flatGrp24, flatGrp25 [24]int
	for h := range 24 {
		flatGrp24[h] = 10
		flatGrp25[h] = 10
	}
	flatGrp24[21], flatGrp25[21] = 25, 25 // 主圖最高僅約 9.8% (top=12)
	var sharpMine tone.YearHours
	sharpMine.N = 40
	sharpMine.Hours[0] = 30 // 75% (mineTop=80)
	sharpMine.Hours[1] = 10 // 25% (若用主圖 top=12 会變 lv4，各自歸一時為 lv2)
	rows, ok := build24hHeatRows(YearHoursSpec{Ys: []tone.YearHours{
		{Year: 2024, N: 255, Hours: flatGrp24},
		{Year: 2025, N: 255, Hours: flatGrp25},
	}, mine: sharpMine, where: "這個群組"}, 12, 80, 26, 5)
	if !ok || len(rows) != 3 || rows[0].top != 80 || rows[1].top != 12 {
		t.Fatalf("主圖與「你」對照條應各自用自己的最高階：ok=%v rows=%+v", ok, rows)
	}

	// 2. 你在這裡訊息太少 (<30 則)：不放對照條，並在說明寫一句
	var mine12 tone.YearHours
	mine12.N = 12
	mine12.Hours[0] = 12
	tooFew := collect(YearHoursSpec{
		Ys: ys, mine: mine12, where: "這個群組",
		Title: say.RoomHoursConclusion(ys, "這個群組"),
		Sub:   "單位：占那年這個群組訊息的 %",
	})
	if strings.Contains(tooFew, "你（跨年") || strings.Contains(tooFew, "你跨所有年份合計") {
		t.Errorf("太少訊息不該出現「你」對照條：%s", tooFew)
	}
	if !guitest.SaysPart(tooFew, "你在這裡只傳了 12 則（不到 30 則），所以不放「你」對照條") {
		t.Errorf("太少訊息應在說明寫清楚：%s", tooFew)
	}

	// 3. 沒有訊息 (0 則)：不放對照條，並在說明寫一句
	noMine := collect(YearHoursSpec{
		Ys: ys, mine: tone.YearHours{}, where: "這個群組",
		Title: say.RoomHoursConclusion(ys, "這個群組"),
		Sub:   "單位：占那年這個群組訊息的 %",
	})
	if strings.Contains(noMine, "你（跨年") || !guitest.SaysPart(noMine, "你在這裡沒有傳過訊息，所以不放「你」對照條") {
		t.Errorf("沒有訊息應說明不放對照條：%s", noMine)
	}

	// 4. 只有自己（OnlyMe / 語氣長圖）：不放對照條、只算你
	onlyYou := collect(YearHoursSpec{
		Ys: ys, OnlyMe: true,
		Title: say.HoursConclusion(ys),
		Sub:   "只算你傳的，單位：占那年訊息的 %",
	})
	if strings.Contains(onlyYou, "你（跨年") || !guitest.SaysPart(onlyYou, "占那年訊息：") {
		t.Errorf("只算你本人應使用單主圖無對照條：%s", onlyYou)
	}

	// 5. 對方訊息數為 0 的單向對話（Theirs == 0）：視同只算你、橘色、無對照條並加註小字
	pZero := &tone.Person{ID: "z", Name: "單向", Mine: 100, Theirs: 0, YearHours: ys, MyYearHours: ys}
	specZero, okZero := PersonHoursSpec(pZero)
	if !okZero || !specZero.OnlyMe {
		t.Fatalf("對方 0 則時應為 onlyMe：ok=%v spec=%+v", okZero, specZero)
	}
	zeroOut := collect(specZero)
	if strings.Contains(zeroOut, "你（跨年") || !guitest.SaysPart(zeroOut, "對方還沒有在這裡傳過訊息，所以只畫你傳的時段") {
		t.Errorf("對方 0 則應無對照條並加註小字：%s", zeroOut)
	}
}
