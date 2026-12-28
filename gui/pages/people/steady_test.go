package people

import (
	"testing"
	"time"

	"dixi/gui/guitest"

	"github.com/egoist/mygo/ui"
)

// 換頻道時，新選的和原本選的那兩列都不可以閃。
func TestChannelTextSteady(t *testing.T) {
	r := guitest.ServersReady(t)
	r.Click("Discord 伺服器 3 個")
	r.Click("打開 #約團，你說了 110 則")
	r.Spot()
	r.Win.Advance(2 * time.Second)
	at := map[string]ui.Rect{}
	for _, n := range []string{"約團", "大廳"} {
		b, ok := r.Win.Find(n)
		if !ok {
			t.Fatalf("找不到 %s", n)
		}
		at[n] = b
	}
	r.Steady(func() {
		if err := r.Win.Click("大廳"); err != nil {
			t.Fatal(err)
		}
	}, at)
}
