package tone_test

import (
	"path/filepath"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

func TestYearHoursFromAnalyzeAndReview(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteYears(dir); err != nil {
		t.Fatal(err)
	}
	lib, err := chat.Load([]string{filepath.Join(dir, "facebook-years"), filepath.Join(dir, "instagram-years")}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := tone.Analyze(lib, tone.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Stats.YearHours) < 3 {
		t.Fatalf("跨年時段應至少有三年：%v", res.Stats.YearHours)
	}
	// 各年各小時加總應等於 Week（因為都算 m.Me && chatted(m)）
	var weekSum, hourSum int
	for d := range 7 {
		for h := range 24 {
			weekSum += res.Stats.Week[d][h]
		}
	}
	for _, y := range res.Stats.YearHours {
		for h := range 24 {
			hourSum += y.Hours[h]
		}
	}
	if weekSum != hourSum {
		t.Errorf("Week 加總 %d != YearHours 加總 %d", weekSum, hourSum)
	}
	// 對象也有自己的 YearHours（算全部人）與 MyYearHours（只算你）
	foundPerson := false
	for _, p := range res.Stats.People {
		if p.Name == "林小滿" {
			foundPerson = true
			if len(tone.ComparableYearHours(p.YearHours, 0)) < 2 {
				t.Errorf("林小滿應該有多年份時段分布：%+v", p.YearHours)
			}
			allN := tone.SumYearHours(p.YearHours).N
			myN := p.MyHourSummary().N
			if myN == 0 || myN >= allN {
				t.Errorf("林小滿 MyHourSummary 應只算你且小於全部人：mine=%d all=%d", myN, allN)
			}
		}
	}
	if !foundPerson {
		t.Fatal("找不到林小滿")
	}

	y25 := tone.Review(lib, 2025, nil)
	if len(y25.Hours) != 2 || y25.Hours[0].Year != 2024 || y25.Hours[1].Year != 2025 {
		t.Errorf("2025 年度回顧應包含 2024 與 2025 時段分布：%+v", y25.Hours)
	}
	y23 := tone.Review(lib, 2023, nil)
	if len(tone.ComparableYearHours(y23.Hours, 0)) >= 2 {
		t.Errorf("2023 第一年不該有兩年可比：%+v", y23.Hours)
	}
}
