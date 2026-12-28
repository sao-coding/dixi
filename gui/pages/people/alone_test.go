package people

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dixi/gui/guitest"
	"dixi/internal/tonetest"

	"github.com/egoist/mygo/ui"
)

// 教學：Discord 有兩種下載方法，風險要寫在步驟前面，也不可以跟使用者要登入碼。
func TestHowtoDiscord(t *testing.T) {
	r := guitest.Start(t, t.TempDir())
	r.Click("怎麼下載紀錄？")
	r.Click("Discord")
	r.See("官方資料包", "只有你說的話，帳號沒有風險", "找到「要求您的資料」", "最久要等 30 天")
	r.Shot("d1-howto-package")
	r.Click("DiscordChatExporter")
	r.See("帳號有被停權的風險", "違反 Discord 的條款", "Direct Messages", "格式選 JSON", "登入碼等於密碼，不要給任何人。Dixi 不會跟你要")
	if r.Win.HasText("最久要等 30 天") {
		t.Error("兩種方法的步驟混在一起")
	}
	r.Shot("d2-howto-exporter")
	r.Click("LINE")
	if r.Win.HasText("帳號有被停權的風險") {
		t.Error("別的平台不該有這個警告")
	}
	r.Click("關閉")
}

// 只有資料包的時候，要說清楚為什麼還不能分析。
func TestPackageAlone(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WritePackage(dir, tonetest.Pack{}); err != nil {
		t.Fatal(err)
	}
	r := guitest.Start(t, dir)
	r.See("Discord")
	r.Shot("d3-found")
	r.Click("用這些開始")
	r.Wait("說明", func() bool { return r.Win.HasText("資料包存好了，還差有對方的紀錄") })
	if r.App.Need.Peek() != nil {
		t.Error("資料包有寫哪個是你，不用問")
	}
	r.Shot("d4-only-package")
	r.Click("怎麼下載")
	r.See("怎麼下載聊天紀錄")
}

// 只有你說的話，畫面不可以看起來像自言自語，也不可以說對方不回。
func TestPackagePages(t *testing.T) {
	r, dir, _ := guitest.Ready(t)
	if err := tonetest.WritePackage(dir, tonetest.Pack{}); err != nil {
		t.Fatal(err)
	}
	if err := tonetest.WriteDirect(dir, time.Date(2025, 8, 1, 0, 0, 0, 0, time.UTC), nil, 0, false); err != nil {
		t.Fatal(err)
	}
	r.App.Analyze([]string{filepath.Join(dir, "package.zip")}, nil)
	r.Idle()
	never := func(where string, more ...string) {
		t.Helper()
		all := strings.Join(r.Win.Texts(), "\n")
		for _, s := range append(more, "只有你一個人說過話", "對方 0", "全部 0", "誰先開口\n", "你話最多", "最熱鬧", "聊得太少", "人在潛水", "%!") {
			if strings.Contains(all, s) {
				t.Errorf("%s不該有「%s」", where, s)
			}
		}
	}
	r.App.Page.Set("tone")
	r.App.Tab.Set(4)
	r.Win.Advance(400 * time.Millisecond)
	r.Click("照「你傳了」排")
	r.See("green_tea", "只有你說的話", "—")
	r.Shot("d5-people")
	r.App.OpenMate(r.Person("green_tea").ID)
	r.Win.Advance(600 * time.Millisecond)
	r.See("你跟對方說了 300 則", "不是對方沒有回", "你跟對方講話，跟平常一對一差在哪")
	never("一對一", "一次連傳好幾則", "像的地方")
	r.Shot("d6-mate")
	r.Down(5000)
	r.Shot("d7-mate-more")
	r.Click("更多")
	if r.Win.HasText("做一個像對方的 AI") {
		t.Error("沒有對方的話，不能學對方")
	}
	r.Win.Key(0, ui.KeyEscape)
	r.App.Mate.Set(nil)
	r.Win.Advance(400 * time.Millisecond)

	sea := r.Person("海洋館")
	r.App.Tab.Set(4)
	r.Click("Discord 伺服器 2 個")
	r.See("只有你說的話")
	never("伺服器列表")
	r.Shot("d8-servers")
	r.App.OpenServer(sea.ID, "")
	r.Wait("伺服器", func() bool { return r.App.Server.Got.Peek() != nil })
	r.Win.Advance(600 * time.Millisecond)
	r.See("你在這裡說了", "不是沒有人說話", "你說最多")
	never("伺服器")
	r.Shot("d9-server")
	r.App.ToChannel("discord:300000000000000001/" + tonetest.PackMusic)
	r.Wait("頻道", func() bool { return r.App.Server.Got.Peek() != nil })
	r.Win.Advance(600 * time.Millisecond)
	r.See("你在這裡說了 120 則", "不是沒有人說話")
	never("頻道", "一次連傳好幾則", "其他的看不出來")
	r.Shot("d10-channel")

	r.App.OpenRecord(r.Person("green_tea").ID, 0, "")
	r.Wait("完整對話", func() bool { return r.Win.HasText("不是沒有人回") })
	r.Shot("d11-record")

	r.App.Page.Set("import")
	r.Win.Advance(400 * time.Millisecond)
	r.See("來自官方資料包，只有你說的話")
	r.Shot("d12-sources")
	r.App.Page.Set("tone")
	r.App.Tab.Set(3)
	r.Win.Advance(400 * time.Millisecond)
	r.Shot("d13-change")
	r.App.Page.Set("year")
	r.Wait("年度", func() bool { return r.Win.HasText("說過話") })
	r.Down(700)
	r.Shot("d14-year")

	// 再加上有對方的那份：有對方的部分照常比，其他的另外說明
	r.App.Analyze([]string{filepath.Join(dir, "discord-direct")}, nil)
	r.Idle()
	for _, p := range r.App.State.Peek().Result.Stats.People {
		if p.Source == "discord" && !p.Room && p.Theirs > 0 {
			r.App.OpenMate(p.ID)
		}
	}
	r.Win.Advance(600 * time.Millisecond)
	r.Wait("翻好", func() bool { return r.Win.HasText("第一則") })
	r.See("你傳了 28 則文字，對方 30 則", "另外有 90 則只有你說的話")
	r.Shot("d15-mixed")
	r.App.Mate.Set(nil)
	r.App.OpenServer(sea.ID, "discord:300000000000000001/"+tonetest.PackHall)
	r.Wait("大廳", func() bool { return r.App.Server.Got.Peek() != nil })
	r.Win.Advance(600 * time.Millisecond)
	r.See("你話")
	r.App.ToChannel("")
	r.Wait("伺服器", func() bool { return r.App.Server.Got.Peek() != nil })
	r.Win.Advance(600 * time.Millisecond)
	r.See("另外有 180 則只有你說的話")
	r.Shot("d16-server-mixed")
}
