package find

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/gui/app"
	"dixi/gui/guitest"
	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"

	"github.com/egoist/mygo/ui"
)

// 從側欄或 Ctrl+F 進來，打字、篩選、打開整段對話、跳到其他符合的，再到這種訊息不算。
// 三種語言的「找到幾則」。
var foundRE = regexp.MustCompile(`^(?:找到 ([\d,]+) [則条]|([\d,]+) results?$)`)

func TestSearch(t *testing.T) {
	r, dir, _ := guitest.Ready(t)
	small := r.App.C.Size().Peek().Width < 1000
	if err := tonetest.WriteGroups(dir); err != nil {
		t.Fatal(err)
	}
	r.App.Analyze([]string{filepath.Join(dir, "instagram-test"), filepath.Join(dir, "messenger-sealed"), filepath.Join(dir, "instagram-groups"), filepath.Join(dir, "facebook-groups"), filepath.Join(dir, "discord-groups")}, nil)
	r.Idle()
	r.App.Analyze(nil, func() error { return r.App.Core.SetMe("discord", tonetest.DiscordMe) })
	r.Idle()

	r.Win.Advance(8 * time.Second) // 等上面的「加了幾則」收起來，不然會擋到篩選
	r.Win.Key(ui.Cmd, ui.KeyF)
	r.Wait("找訊息", func() bool { return r.Win.HasText("打一個字就會開始找") })
	r.Shot("80-search")
	r.Win.Type("火鍋")
	n := 0
	found := func(what string, ok func(n int) bool) {
		t.Helper()
		r.Wait(what, func() bool {
			for _, x := range r.Win.Texts() {
				if m := foundRE.FindStringSubmatch(x); m != nil {
					n = atoi(m[1] + m[2])
					return ok(n)
				}
				if x == "沒有找到" || x == "没有找到" || x == "No results" {
					n = 0
					return ok(0)
				}
			}
			return false
		})
	}
	found("火鍋的結果", func(n int) bool { return n > 100 })
	all := n
	r.Shot("81-results")
	r.Click("你說的")
	r.Wait("沒有我說的火鍋", func() bool { return r.Win.HasText("這些條件裡沒有人說過這句") })
	r.Shot("82-none")
	r.Click("清除篩選")
	found("清掉篩選", func(n int) bool { return n == all })

	// 換排序，第一個要是最舊的
	first := func() string {
		for _, x := range r.Win.Texts() {
			if _, err := time.Parse(map[bool]string{false: "2006/1/2 15:04", true: "Jan 2, 2006, 3:04 PM"}[say.English()], x); err == nil {
				return x
			}
		}
		return ""
	}
	late := first()
	r.Click("換排序")
	if early := first(); early == late || early == "" {
		t.Errorf("換排序沒有用：%s", early)
	}
	r.Click("換排序")
	if first() != late {
		t.Errorf("換不回來：%s", first())
	}

	// 只找一個人，打開整段對話，再跳到別的符合的
	r.Click("在哪段對話裡找")
	r.Wait("可以挑的對話", func() bool { return r.Win.HasText("登山社 #閒聊") || r.Win.HasText("讀書會") })
	r.Shot("83-where")
	r.Win.Type("林小華")
	r.Win.Advance(300 * time.Millisecond)
	r.Click("林小華")
	found("只剩一個人", func(n int) bool { return n > 0 && n < all })
	one := n
	r.Click("什麼時候說的")
	r.Shot("84-when")
	r.Click("2025")
	found("只看 2025", func(k int) bool { return k > 0 && k <= one })
	hits := n
	r.Win.Key(0, ui.KeyF3) // 還沒打開對話，不能壞掉
	r.Click("林小華，林小華，" + first())
	r.Wait("整段對話", func() bool { return r.Win.HasText(say.Commas(float64(hits)) + " / " + say.Commas(float64(hits))) })
	r.Shot("85-record")
	r.Click("上一個")
	r.See(say.Commas(float64(hits-1)) + " / " + say.Commas(float64(hits)))
	r.Win.Key(0, ui.KeyF3)
	r.Win.Advance(300 * time.Millisecond)
	r.See(say.Commas(float64(hits)) + " / " + say.Commas(float64(hits)))

	// 一直往上捲，捲得到第一則
	x := float32(1000)
	if small {
		x = 600
	}
	for range 60 {
		r.Win.Scroll(ui.Point{X: x, Y: 400}, 0, -1500)
		r.Win.Advance(20 * time.Millisecond)
	}
	r.See("2025年1月2日")
	r.Click("跳到某一天")
	r.Shot("86-jump")
	r.Click("最新的一則")
	r.Win.Advance(300 * time.Millisecond)
	if strings.Contains(r.Texts(), "2025年1月2日") {
		t.Error("沒有跳到最新的一則")
	}
	if small {
		r.Click("回到結果")
		r.Wait("回到結果", func() bool { return r.Win.HasText("找到 ") })
	}

	// Discord 的頻道和群組，看得到誰說的
	r.Click("清除篩選")
	r.App.Hunt.Text.Set("雨衣")
	found("雨衣", func(n int) bool { return n > 0 && n != all })
	r.Shot("87-rooms")
	r.App.Hunt.Where.Set(app.FindPlace{Kind: tone.InServer})
	found("只看頻道", func(n int) bool { return n > 0 })
	r.See("登山社 #")
	r.App.Hunt.Where.Set(app.FindPlace{})
	r.App.Hunt.Text.Set("從來沒有人說過")
	r.Wait("沒有", func() bool { return r.Win.HasText("少打幾個字試試") })

	// 離開再回來條件還在，資料夾裡不會有找過的字
	r.App.Hunt.Text.Set("爬山")
	r.App.Page.Set("tone")
	r.Win.Advance(300 * time.Millisecond)
	r.Click("找訊息")
	found("回來還在", func(n int) bool { return n > 0 })

	// 結果上按右鍵也能複製
	if err := r.Win.RightClick(first()); err != nil {
		t.Fatal(err)
	}
	if err := r.Win.ChooseMenuItem("複製"); err != nil {
		t.Fatal(err)
	}
	if c := r.Win.Clipboard(); !strings.Contains(c, "爬山") {
		t.Errorf("複製到 %q", c)
	}
}

func atoi(s string) (n int) {
	for _, c := range s {
		if c >= '0' && c <= '9' {
			n = n*10 + int(c-'0')
		}
	}
	return n
}

// 其他頁直接打開某個人某個時間點：同一秒很多則要停對，回得去原本的頁，找不到要講一聲。
func TestOpenRecord(t *testing.T) {
	r, dir, _ := guitest.Ready(t)
	if err := tonetest.WriteGroups(dir); err != nil {
		t.Fatal(err)
	}
	r.App.Analyze([]string{filepath.Join(dir, "instagram-test"), filepath.Join(dir, "messenger-sealed"), filepath.Join(dir, "discord-groups"), filepath.Join(dir, "instagram-groups")}, nil)
	r.Idle()
	res := r.App.State.Peek().Result
	d := r.App.Dots.Peek()[len(r.App.Dots.Peek())/2]
	who := res.DotIDs[d.Who]
	r.App.Page.Set("tone")
	r.Win.Advance(300 * time.Millisecond)
	r.App.OpenRecord(who, d.T, d.Text)
	r.Wait("那段對話", func() bool { return r.Win.HasText("回到剛剛的地方") && r.Win.HasText(d.Text) })
	r.Shot("88-open")
	r.Click("複製 " + d.Text)
	if r.Win.Clipboard() != d.Text {
		t.Errorf("複製到 %q，要的是 %q", r.Win.Clipboard(), d.Text)
	}
	r.See("已複製這一則")

	// 這種訊息不算：算完之後同一則會標出來，位置不變
	r.Click("這種訊息不算 " + d.Text)
	r.Wait("先看會去掉哪些", func() bool { return r.Win.HasText("會去掉") })
	r.Click("不要算")
	r.Idle()
	r.Click("關閉")
	r.Wait("標出不算", func() bool { return r.Win.HasText("沒有算進統計") })
	r.Shot("89-skipped")
	r.Click("回到剛剛的地方")
	if r.App.Page.Peek() != "tone" {
		t.Errorf("回到 %s", r.App.Page.Peek())
	}
	r.App.OpenRecord(r.Folk("登山社").ID, 0, "")
	r.Wait("頻道最新的一則", func() bool { return r.Win.HasText("登山社 #") })
	r.App.OpenRecord("沒有這個人", 0, "")
	r.Wait("講一聲", func() bool { return r.Win.HasText("找不到這段對話了") })

	// 標成私密的：找不到也打不開，自己打開才有，離開就關掉
	p := r.Folk("Amy Chen")
	r.App.Tag(p.ID, chat.Private)
	r.Idle()
	r.App.OpenRecord(p.ID, 0, "")
	r.Wait("私密的不打開", func() bool { return r.Win.HasText("這段對話標成私密") })
	r.App.Hunt.Clear()
	r.App.Hunt.Text.Set("火鍋")
	r.Wait("說有沒找的", func() bool { return r.Win.HasText("有 1 個標成私密的對象沒有找") })
	has := func() bool {
		return slices.ContainsFunc(r.Win.Texts(), func(x string) bool { return x == "Amy Chen" })
	}
	r.App.Hunt.Where.Set(app.FindPlace{ID: p.ID, Name: "只看這個人"})
	r.Wait("沒有", func() bool { return r.Win.HasText("沒有找到") })
	r.Shot("90-private")
	r.Click("也要找")
	r.Wait("打開才有", has)
	r.See("標成私密的也在裡面", "沒有算進統計")
	r.Shot("91-private-on")
	r.App.Page.Set("tone")
	r.Win.Advance(300 * time.Millisecond)
	r.App.Page.Set("find")
	r.Wait("又關掉了", func() bool { return r.Win.HasText("沒有找到") })
	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}
}
