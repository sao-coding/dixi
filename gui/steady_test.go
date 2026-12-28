package gui

import (
	"testing"
	"time"

	"dixi/gui/guitest"

	"github.com/egoist/mygo/ui"
)

// 分頁、左邊選單、切換鈕：選取的底色滑過去時，字和圖示都要一直看得到。
func TestPickSteady(t *testing.T) {
	r, _, _ := guitest.Ready(t)
	r.App.Page.Set("tone")
	r.Win.Advance(2 * time.Second)
	go2 := func(from, to string, icon float32) {
		t.Helper()
		r.Win.Advance(2 * time.Second)
		at := map[string]ui.Rect{}
		for _, n := range []string{from, to} {
			b, ok := r.Win.Find(n)
			if !ok {
				t.Fatalf("找不到 %s", n)
			}
			at[n] = b
			if icon > 0 {
				at[n+"的圖示"] = ui.Rect{X: b.X - icon, Y: b.Y, W: 17, H: b.H}
			}
		}
		r.Steady(func() {
			if err := r.Win.Click(to); err != nil {
				t.Fatal(err)
			}
		}, at)
	}
	go2("總覽", "用字", 24)
	go2("用字", "對象", 24)
	go2("對象", "總覽", 24)
	go2("回顧", "找訊息", 0)
	go2("找訊息", "回顧", 0)
}
