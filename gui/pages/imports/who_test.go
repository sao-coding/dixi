package imports

import (
	"path/filepath"
	"testing"

	"dixi/gui/guitest"
	"dixi/internal/tonetest"

	"github.com/egoist/mygo/ui"
)

// 哪個是你：選單可以搜尋，只講過一句的人也在裡面。
func TestPickMe(t *testing.T) {
	r, dir, _ := guitest.Ready(t)
	if err := tonetest.WriteCrowd(dir); err != nil {
		t.Fatal(err)
	}
	r.App.Analyze([]string{filepath.Join(dir, "crowd")}, nil)
	r.Wait("問哪個是你", func() bool { return r.App.Busy.Peek() == "" && r.Win.HasText("Discord 上哪個是你？") })
	r.Click("Discord上的你：選你自己")
	r.Wait("列出來", func() bool { return r.Win.HasText("成員00（member_00）") })
	r.Shot("47-who-open")
	r.Win.Type("quiet")
	r.Wait("找到", func() bool { return r.Win.HasText(tonetest.CrowdMe) && !r.Win.HasText("成員00（member_00）") })
	r.See("1 則 · " + tonetest.CrowdSaid)
	r.Shot("48-who-search")
	r.Win.Type("沒這個人")
	r.Wait("說沒有", func() bool {
		return r.Win.HasText("找不到這個人。要在匯出的紀錄裡說過話才會出現。")
	})
	r.Win.Key(ui.Cmd, ui.KeyA)
	r.Win.Type("路過")
	r.Wait("又找到", func() bool { return r.Win.HasText(tonetest.CrowdMe) })
	r.Click("選 " + tonetest.CrowdMe)
	r.Wait("算完", func() bool {
		return r.App.Busy.Peek() == "" && r.App.State.Peek().Result.Me["discord"] == tonetest.CrowdMe
	})
	r.Click("換聊天紀錄")
	r.See("Discord上的你：" + tonetest.CrowdMe)
	r.Shot("49-who-set")
}
