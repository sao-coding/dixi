package settings

import (
	"testing"
	"time"

	"dixi/gui/guitest"

	"github.com/egoist/mygo/ui"
)

// 設定頁最下面要看得到版本、字型出處和授權。
func TestCredits(t *testing.T) {
	r, _, _ := guitest.Ready(t)
	r.Click("設定")
	for range 10 {
		r.Win.Scroll(ui.Point{X: 700, Y: 400}, 0, 600)
		r.Win.Advance(200 * time.Millisecond)
	}
	r.See("關於", "授權全文放在 Dixi 資料夾裡的 licenses。")
	r.Shot("credits")
}
