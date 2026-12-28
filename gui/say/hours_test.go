package say_test

import (
	"strings"
	"testing"

	"dixi/gui/guitest"
	"dixi/gui/say"
	"dixi/internal/tone"
)

func makeYearHours(year int, hours [24]int, week [7]int) tone.YearHours {
	sumH, sumW := 0, 0
	for _, n := range hours {
		sumH += n
	}
	for _, n := range week {
		sumW += n
	}
	return tone.YearHours{Year: year, N: max(sumH, sumW), Hours: hours, Week: week}
}

func TestHoursConclusion(t *testing.T) {
	guitest.OnlyZh(t)
	if got := say.HoursConclusion([]tone.YearHours{{Year: 2024, N: 100}}); got != "" {
		t.Errorf("只有一年不該有結論：%q", got)
	}
	// 深夜 32% 降到 11%
	y21 := makeYearHours(2021, [24]int{10, 12, 10, 0, 0, 0, 0, 0, 0, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 3, 0}, [7]int{20, 10, 10, 10, 10, 15, 25})
	y25 := makeYearHours(2025, [24]int{3, 4, 4, 0, 0, 0, 0, 0, 0, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 8, 16, 5}, [7]int{10, 16, 16, 16, 16, 16, 10})
	if got := say.HoursConclusion([]tone.YearHours{y21, y25}); !strings.Contains(got, "深夜（0–5 點）") || !strings.Contains(got, "32%") || !strings.Contains(got, "11%") {
		t.Errorf("深夜變化結論不對：%q", got)
	}

	// 最常聊從半夜 1 點變成這兩年的晚上 10 點（深夜差不到 10 個百分點）
	a := makeYearHours(2021, [24]int{5, 18, 4, 1, 0, 2, 2, 3, 4, 4, 4, 4, 5, 5, 4, 4, 4, 4, 5, 5, 5, 4, 4, 0}, [7]int{15, 14, 14, 14, 14, 14, 15})
	b := makeYearHours(2024, [24]int{5, 7, 5, 3, 1, 2, 2, 3, 4, 4, 4, 4, 5, 5, 4, 4, 4, 4, 5, 5, 5, 5, 15, 0}, [7]int{15, 14, 14, 14, 14, 14, 15})
	c := makeYearHours(2025, [24]int{4, 7, 5, 3, 1, 2, 2, 3, 4, 4, 4, 4, 5, 5, 4, 4, 4, 4, 5, 5, 5, 5, 16, 0}, [7]int{15, 14, 14, 14, 14, 14, 15})
	if got := say.HoursConclusion([]tone.YearHours{a, b, c}); got != "2021 年你最常半夜 1 點聊，這兩年變成晚上 10 點" {
		t.Errorf("尖峰移動結論不對：%q", got)
	}

	// 幾乎沒變
	if got := say.HoursConclusion([]tone.YearHours{b, c}); !strings.Contains(got, "差不多") || !strings.Contains(got, "晚上 10 點") {
		t.Errorf("作息固定結論不對：%q", got)
	}

	// 少於門檻的年份會被跳過
	thin := tone.YearHours{Year: 2026, N: 5}
	if got := tone.ComparableYearHours([]tone.YearHours{c, thin}, 0); len(got) != 1 || got[0].Year != 2025 {
		t.Errorf("太少訊息的年份不該拿來比：%+v", got)
	}
}

func TestRoomHoursConclusion(t *testing.T) {
	guitest.OnlyZh(t)
	if got := say.RoomHoursConclusion([]tone.YearHours{{Year: 2024, N: 100}}, "這個群組"); got != "" {
		t.Errorf("只有一年不該有結論：%q", got)
	}
	y24 := makeYearHours(2024, [24]int{5, 18, 4, 1, 0, 2, 2, 3, 4, 4, 4, 4, 5, 5, 4, 4, 4, 4, 5, 5, 5, 4, 4, 0}, [7]int{15, 14, 14, 14, 14, 14, 15})
	y25 := makeYearHours(2025, [24]int{4, 7, 5, 3, 1, 2, 2, 3, 4, 4, 4, 4, 5, 5, 4, 4, 4, 4, 5, 5, 5, 16, 5, 0}, [7]int{15, 14, 14, 14, 14, 14, 15})
	if got := say.RoomHoursConclusion([]tone.YearHours{y24, y25}, "這個群組"); got != "這個群組 2024 年最常在半夜 1 點聊，2025 年變成晚上 9 點" {
		t.Errorf("群組尖峰移動結論不對：%q", got)
	}
	y25Same := makeYearHours(2025, [24]int{5, 17, 4, 1, 0, 2, 2, 3, 4, 4, 4, 4, 5, 5, 4, 4, 4, 4, 5, 5, 5, 4, 5, 0}, [7]int{15, 14, 14, 14, 14, 14, 15})
	if got := say.RoomHoursConclusion([]tone.YearHours{y24, y25Same}, "你們"); !strings.Contains(got, "你們") || !strings.Contains(got, "時間差不多") {
		t.Errorf("雙人作息固定結論不對：%q", got)
	}
}

func TestHoursCompareNote(t *testing.T) {
	guitest.OnlyZh(t)
	// 整體最常在晚上 9 點聊（晚上 80%、白天 20%）
	var grp24, grp25 [24]int
	grp24[12], grp24[20], grp24[21] = 20, 30, 50
	grp25[12], grp25[21], grp25[22] = 20, 60, 20
	ys := []tone.YearHours{
		makeYearHours(2024, grp24, [7]int{15, 14, 14, 14, 14, 14, 15}),
		makeYearHours(2025, grp25, [7]int{15, 14, 14, 14, 14, 14, 15}),
	}
	// 你太少（<30 則）不給對照句
	var fewH [24]int
	fewH[0] = 20
	if got := say.HoursCompareNote(ys, makeYearHours(0, fewH, [7]int{20}), "這個群組"); got != "" {
		t.Errorf("太少訊息不該產生對照句：%q", got)
	}
	// 你多在半夜 12 點（晚群組 3 小時）
	var nightH [24]int
	nightH[0], nightH[1] = 30, 10
	if got := say.HoursCompareNote(ys, makeYearHours(0, nightH, [7]int{40}), "這個群組"); !strings.Contains(got, "半夜 12 點") || !strings.Contains(got, "比群組晚 3 小時") {
		t.Errorf("時段差異對照句不對：%q", got)
	}
	// 你跟群組一樣常在晚上 9 點聊（晚上比例也相近）：差異不明顯不該寫
	var sameH [24]int
	sameH[21], sameH[20], sameH[12] = 24, 12, 9 // 晚上占 80%，跟群組相同
	if got := say.HoursCompareNote(ys, makeYearHours(0, sameH, [7]int{45}), "這個群組"); got != "" {
		t.Errorf("差異不明顯不該硬寫對照：%q", got)
	}
}

func TestWeekdayConclusion(t *testing.T) {
	guitest.OnlyZh(t)
	y23 := makeYearHours(2023, [24]int{}, [7]int{20, 10, 10, 10, 10, 20, 20}) // 週末 40%
	y25 := makeYearHours(2025, [24]int{}, [7]int{10, 15, 18, 16, 15, 16, 10}) // 週末 20%
	if got := say.WeekdayConclusion([]tone.YearHours{y23, y25}); !strings.Contains(got, "週末（六、日）") || !strings.Contains(got, "40%") || !strings.Contains(got, "20%") {
		t.Errorf("週末變化結論不對：%q", got)
	}
	if got := say.RoomWeekdayConclusion([]tone.YearHours{y23, y25}, "這個群組"); !strings.Contains(got, "這個群組") {
		t.Errorf("群組星期結論應有主詞：%q", got)
	}
}

func TestMemberHoursConclusion(t *testing.T) {
	guitest.OnlyZh(t)
	var nightH, dayH, tinyNight [24]int
	nightH[1], nightH[21] = 15, 15 // 深夜 50%
	dayH[14], dayH[15] = 15, 15    // 白天 100%
	tinyNight[2] = 5               // 只有 5 則，不該算最夜貓
	got := say.MemberHoursConclusion([]tone.MemberHours{
		{Name: "小樹", N: 30, Hours: dayH},
		{Name: "阿棋", N: 30, Hours: nightH},
		{Name: "路人", N: 5, Hours: tinyNight},
	})
	if !strings.Contains(got, "阿棋最夜貓") || strings.Contains(got, "路人") {
		t.Errorf("成員夜貓結論不對：%q", got)
	}
}
