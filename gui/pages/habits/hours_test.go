package habits

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dixi/gui/guitest"
	"dixi/gui/say"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
	"dixi/locales"
)

func TestHoursChangeTab(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteYears(dir); err != nil {
		t.Fatal(err)
	}
	r := guitest.Start(t, dir)
	r.App.Analyze([]string{filepath.Join(dir, "facebook-years"), filepath.Join(dir, "instagram-years")}, nil)
	r.Idle()
	r.Click("說話習慣")
	r.Settle()
	r.Click("變化")
	r.Settle()

	res := r.App.State.Peek().Result
	want := say.HoursConclusion(res.Stats.YearHours)
	if want == "" {
		t.Fatal("應有跨年時段結論")
	}
	r.ScrollTo("全部對象")
	r.See("你傳的時段", strings.TrimPrefix(want, "你"), "只算你傳的", "24 時", "星期幾傳訊息的比例", "依訊息本身的時間、這台電腦時區算", "週一", "週日")
	if r.Win.HasText("你（跨年") {
		t.Error("全部對象只算你本人，不應放「你」對照條")
	}
	r.Shot("hours-change-all")

	// 選特定對象看變化也只算你本人（主圖橘色、不加對照條）
	r.ScrollTo(locales.In(guitest.Lang()).HoursPick())
	r.Click(locales.In(guitest.Lang()).HoursPick()) // 「全部對象」的英文和側欄的 Everyone 一樣，照名稱開選單
	r.Win.Advance(200 * time.Millisecond)
	r.Click("跟 林小滿")
	r.Win.Advance(400 * time.Millisecond)
	r.See("你傳的時段", "只算你傳的，你對 林小滿 每年各時段傳訊息的比例")
	if r.Win.HasText("你（跨年") {
		t.Error("說話習慣選特定對象時也只算你本人，不應放「你」對照條")
	}
	r.Shot("hours-change-person")

	// 點進「對象」彈窗則看雙方（中性主圖 + 上方橘色「你」對照條）
	var mate tone.Person
	for _, p := range res.Stats.People {
		if p.Name == "林小滿" {
			mate = p
			break
		}
	}
	r.App.OpenMate(mate.ID)
	r.Wait("翻好紀錄", func() bool { return r.Win.HasText("第一則") })
	mateWant := say.RoomHoursConclusion(mate.YearHours, "你們")
	r.ScrollTo(mateWant)
	r.See(mateWant, "雙方的時段", "你（跨年", "24 時")
	r.Shot("hours-mate")
	r.Click("關閉")

	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}
}
