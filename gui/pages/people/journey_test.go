package people

import (
	"path/filepath"
	"testing"
	"time"

	"dixi/gui/guitest"
	"dixi/gui/say"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

// 點開一個人看從頭到現在，點進去是當時的對話；點開群組看排行。
func TestJourney(t *testing.T) {
	r, dir, _ := guitest.Ready(t)
	if err := tonetest.WriteJourney(dir); err != nil {
		t.Fatal(err)
	}
	r.App.Analyze([]string{filepath.Join(dir, "facebook-journey"), filepath.Join(dir, "instagram-journey")}, nil)
	r.Idle()
	ids := []string{r.Folk("沈一帆").ID, r.Folk("一帆風順").ID}
	r.App.Recount(func() error { _, err := r.App.Core.Merge(ids[0], ids[1]); return err })
	r.Idle()
	r.App.Years(2) // 分析只看兩年，歷程還是從頭看
	r.Idle()
	r.App.Page.Set("tone")
	r.App.Tab.Set(4)
	r.Win.Advance(400 * time.Millisecond)

	open := func(name string) {
		r.App.OpenMate(r.Person(name).ID)
		r.Win.Advance(300 * time.Millisecond)
	}
	open("沈一帆")
	r.Wait("翻好", func() bool { return r.Win.HasText("第一則") })
	r.See("你們聊了 7 年 2 個月，2022 年 7 月最熱鬧", "不管現在分析哪幾年", "2018/3/10（六）", "嗨，我是登山社坐你旁邊的那個", "208 天", "2020/2/1 到 2020/8/27，最後是你先開口", "誰比較常先開口", "最後一則", "聊天的節奏")
	r.Shot("100-journey")
	r.Down(620)
	r.Shot("101-journey-more")
	r.Click("看對話：隔最久才又聊")
	r.Wait("打開當時的對話", func() bool { return r.App.Page.Peek() == "find" && r.Win.HasText("欸好久不見，最近還好嗎") })
	r.Shot("102-journey-open")

	r.App.Page.Set("tone")
	r.App.Tab.Set(4)
	r.Win.Advance(300 * time.Millisecond)
	open("沈一帆")
	r.Wait("翻好", func() bool { return r.Win.HasText("第一則") })
	r.Down(460) // 小視窗要往下捲才按得到
	r.Click("看對話：第一則")
	r.Wait("打開第一則", func() bool {
		return r.App.Page.Peek() == "find" && r.Win.HasText("喔喔我找一下，晚點傳給你")
	})

	r.App.Page.Set("tone")
	r.App.Tab.Set(4)
	r.Win.Advance(300 * time.Millisecond)
	open("宵夜團")
	r.Wait("翻好", func() bool { return r.Win.HasText("夜貓子最常熬夜") })
	r.See("老張潛水最久，160 天沒說話", "上次說話 2024/7/10", "已經退出的 1 個人沒有列", "特別常接", "照對方的話量，本來大約幾次", "200 天裡有 80 晚")
	r.Shot("103-ranks")
	r.Down(430)
	r.Shot("104-ranks-more")
	r.Down(430)
	r.Shot("105-ranks-end")
	r.Click("關閉")
	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}
}

// 訊息很少的人只說第一則和最後一則。
func TestJourneyFew(t *testing.T) {
	r, _, _ := guitest.Ready(t)
	id := r.Folk("王大明").ID
	j, err := r.App.Core.Journey("", id)
	if err != nil || j == nil {
		t.Fatal(err)
	}
	at := j.First.T
	if got := nearMonth(&tone.Journey{First: j.First, At: []int64{at, 0, 0, 7}}, time.UnixMilli(at).AddDate(0, 1, 0)); got != at {
		t.Errorf("沒有說話的月份要找最近的：%d", got)
	}
	r.App.OpenMate(id)
	r.Wait("翻好", func() bool { return r.Win.HasText("第一則") })
	r.Shot("106-journey-short")
	guitest.OnlyZh(t)
	for _, x := range []struct {
		from, to time.Time
		want     string
	}{
		{time.Date(2020, 1, 1, 9, 0, 0, 0, time.Local), time.Date(2020, 1, 1, 10, 0, 0, 0, time.Local), "1 天"},
		{time.Date(2020, 1, 15, 9, 0, 0, 0, time.Local), time.Date(2020, 12, 1, 9, 0, 0, 0, time.Local), "10 個月"},
		{time.Date(2020, 1, 15, 9, 0, 0, 0, time.Local), time.Date(2022, 1, 15, 9, 0, 0, 0, time.Local), "2 年"},
	} {
		if got := say.Lasted(x.from.UnixMilli(), x.to.UnixMilli()); got != x.want {
			t.Errorf("%s，應該是 %s", got, x.want)
		}
	}
}
