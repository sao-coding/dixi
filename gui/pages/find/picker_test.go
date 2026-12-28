package find_test

import (
	"path/filepath"
	"testing"
	"time"

	"dixi/gui/app"
	"dixi/gui/guitest"
	"dixi/internal/tone"
	"dixi/internal/tonetest"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
)

// 還沒選日期時，日期選單開在現在挑的範圍裡最新一則訊息的月份；一則都沒有才開今天的月份。
func TestPickerMonth(t *testing.T) {
	r, dir, _ := guitest.Ready(t)
	if err := tonetest.WriteGroups(dir); err != nil {
		t.Fatal(err)
	}
	r.App.Analyze([]string{filepath.Join(dir, "instagram-test"), filepath.Join(dir, "instagram-groups"), filepath.Join(dir, "discord-groups")}, nil)
	r.Idle()
	r.Win.Advance(8 * time.Second)
	r.App.GoFind()
	r.Wait("找訊息", func() bool { return r.Win.HasText("打一個字就會開始找") })

	shelf, err := r.App.Core.Shelf(r.App.State.Peek().Target)
	if err != nil {
		t.Fatal(err)
	}
	month := func(at time.Time) string {
		return i18n.FormatDate(guitest.Lang(), at, i18n.DateOptions{Skeleton: "yMMMM"})
	}
	var newest tone.Thread
	for _, x := range shelf.Threads {
		if !x.Private && x.Last > newest.Last {
			newest = x
		}
	}
	// 挑一段最新訊息落在別的月份的，才看得出有跟著範圍走
	var older tone.Thread
	for _, x := range shelf.Threads {
		if !x.Private && x.Kind == tone.InSolo && month(time.UnixMilli(x.Last)) != month(time.UnixMilli(newest.Last)) {
			older = x
		}
	}
	if newest.ID == "" || older.ID == "" {
		t.Fatal("假資料裡要有兩段不同月份的對話")
	}

	// 每次打開都要看到那個月，看完關掉
	opens := func(shot string, at time.Time) {
		t.Helper()
		r.Click("什麼時候說的")
		want := month(at)
		r.Wait("月曆開在 "+want, func() bool { return r.Win.HasText(want) })
		if !r.App.Hunt.Days.Peek().IsZero() {
			t.Error("只是打開選單，不該選起日期")
		}
		if shot != "" {
			r.Shot(shot)
		}
		r.Click("什麼時候說的")
		r.Win.Advance(300 * time.Millisecond)
	}
	opens("92-picker", time.UnixMilli(newest.Last))

	r.App.Hunt.Where.Set(app.FindPlace{Kind: older.Kind, ID: older.ID, Name: older.Name})
	r.Wait("那段對話", func() bool { return r.Win.HasText(older.Name) })
	r.Idle()
	opens("93-picker-one", time.UnixMilli(older.Last))

	// 點頭尾兩天，選到的日期要真的套用到搜尋條件
	r.Click("什麼時候說的")
	at := time.UnixMilli(older.Last)
	first := time.Date(at.Year(), at.Month(), 1, 0, 0, 0, 0, time.Local)
	last := first.AddDate(0, 0, 9)
	day := func(d time.Time) string {
		return i18n.FormatDate(guitest.Lang(), d, i18n.DateOptions{Skeleton: "yMMMMd"})
	}
	r.Click(day(first))
	r.Click(day(last))
	if d := r.App.Hunt.Days.Peek(); !d.Start.Equal(first) || !d.End.Equal(last) {
		t.Errorf("選的日期沒有套用：%v", d)
	}
	r.App.Hunt.Days.Set(ui.DateRange{})

	r.App.Hunt.Source.Set("沒有這個平台")
	opens("", r.App.C.Now())
}

// 名單還沒讀好就打開日期選單：讀好之後要自己換到最新一則訊息的月份，年份也要出來。
func TestPickerEarly(t *testing.T) {
	r, _, _ := guitest.Ready(t)
	r.Idle()
	shelf, err := r.App.Core.Shelf(r.App.State.Peek().Target)
	if err != nil {
		t.Fatal(err)
	}
	var last int64
	for _, x := range shelf.Threads {
		last = max(last, x.Last)
	}
	want := i18n.FormatDate(guitest.Lang(), time.UnixMilli(last), i18n.DateOptions{Skeleton: "yMMMM"})
	free := r.App.Core.Block() // 讓名單讀不到，像在重讀幾十萬則
	r.App.GoFind()
	r.Win.Advance(100 * time.Millisecond)
	r.Click("什麼時候說的")
	early := r.Win.HasText(want)
	free()
	if early {
		t.Fatal("名單還沒讀好就知道月份，測不出東西")
	}
	r.Wait("月曆換到 "+want, func() bool { return r.Win.HasText(want) })
	r.See("2025")
}
