package habits

import (
	"slices"
	"testing"
	"time"

	"dixi/gui/guitest"
	"dixi/internal/core"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

// 「這一年算多少」：填出生年、改檔位、恢復建議，送出前看已經不用的習慣。
func TestYearLevels(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteAges(dir); err != nil {
		t.Fatal(err)
	}
	r := guitest.Start(t, dir)
	r.App.Setting(func(s *core.Settings) { s.NoCheck = true })
	r.Click("用這些開始")
	r.Wait("分析完成", func() bool { return r.Win.HasText("你跟別人差在哪") })
	r.Settle()
	r.Click("這一年算多少")
	r.Win.Advance(1500 * time.Millisecond)
	r.See("講話方式會慢慢變。圖上是做人格時每一年占幾成，加起來 100%", "目前用到", "出生年", "調整各年")
	r.Shot("120-years")
	level := func(y int) tone.Level {
		ys := r.App.State.Peek().Result.Years
		return ys[slices.IndexFunc(ys, func(p tone.YearPart) bool { return p.Year == y })].Level
	}
	if level(2026) != tone.LevelCore || level(2024) != tone.LevelMid || level(2017) != tone.LevelLittle {
		t.Errorf("預設不對：%v %v %v", level(2026), level(2024), level(2017))
	}
	r.App.ChangeYears(func(s *core.Settings) { s.Birth = 2000 })
	r.Idle()
	r.Win.Advance(1500 * time.Millisecond)
	if level(2017) != tone.LevelNone || level(2019) != tone.LevelLittle {
		t.Errorf("填了出生年：2017 %v、2019 %v", level(2017), level(2019))
	}
	r.App.ShowYears()
	r.Win.Advance(time.Second)
	r.See("26 歲")
	if r.Win.HasText("恢復建議") {
		t.Error("什麼都沒改，不用恢復建議")
	}
	r.Shot("121-birth")
	for range 8 {
		if b, ok := r.Win.Find("調整各年"); ok && b.Y < 540 {
			break
		}
		r.Down(100)
	}
	r.Click("調整各年")
	r.Win.Advance(time.Second)
	r.App.ShowYears()
	r.Win.Advance(time.Second)
	r.Shot("122-adjust")
	r.App.ChangeYears(func(s *core.Settings) { s.YearLevels = map[int]tone.Level{2026: tone.LevelNone, 2025: tone.LevelCore} })
	r.Idle()
	r.App.ShowYears()
	r.Win.Advance(1500 * time.Millisecond)
	if level(2026) != tone.LevelNone {
		t.Error("手動改的沒有生效")
	}
	r.See("恢復建議")
	r.Shot("123-manual")
	for range 8 {
		if b, ok := r.Win.Find("恢復建議"); ok && b.Y < 540 {
			break
		}
		r.Down(100)
	}
	r.Shot("123b-footer")
	r.Click("恢復建議")
	r.Idle()
	if s := r.App.Core.Settings(); len(s.YearLevels) != 0 || level(2026) != tone.LevelCore {
		t.Error("沒有恢復建議")
	}
	h := r.App.State.Peek().Result.Habits
	if len(h.Gone) == 0 || len(h.New) == 0 {
		t.Fatalf("抓不到新舊習慣：%+v", h)
	}
	r.App.Asking.Set(true)
	r.Win.Advance(time.Second)
	r.See("你以前常打、現在幾乎不打了", "XD")
	r.Shot("124-ask")
	r.Click("XD")
	if !r.App.State.Peek().StillUse["k:laugh.xd"] || slices.ContainsFunc(r.App.State.Peek().Habits().Gone, func(x tone.Habit) bool { return x.Key == "k:laugh.xd" }) {
		t.Errorf("取消勾選沒有記下：%v", r.App.State.Peek().StillUse)
	}
	r.App.Asking.Set(false)
	r.App.ChangeYears(func(s *core.Settings) {
		s.YearLevels = map[int]tone.Level{}
		for y := 2017; y <= 2026; y++ {
			s.YearLevels[y] = tone.LevelNone
		}
	})
	r.Idle()
	r.App.ShowYears()
	r.Win.Advance(1500 * time.Millisecond)
	if !r.App.NoYears() {
		t.Error("全部不用的時候要擋下來")
	}
	r.See("每一年都不採用")
	r.Shot("125-none")
	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}
}
