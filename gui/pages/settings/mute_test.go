package settings

import (
	"dixi/locales"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/gui/guitest"
	"dixi/internal/chat"
	"dixi/internal/tonetest"

	"github.com/egoist/mygo/ui"
)

// 自動認出來的可以放回去，漏掉的可以自己加，改完統計、口頭禪和範例都要跟著變。
func TestMute(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteNotices(dir); err != nil {
		t.Fatal(err)
	}
	r := guitest.Start(t, dir)
	r.App.Analyze([]string{dir}, nil)
	r.Wait("分析完成", func() bool { return r.App.Busy.Peek() == "" && r.App.State.Peek().Result != nil })
	total := func() int { return r.App.State.Peek().Result.Stats.Total }
	settle := func() {
		r.Helper()
		r.Wait("算完", func() bool { return !r.App.Calc.Peek() })
		r.Wait("清單換好", func() bool { return !r.Win.HasText("正在看有哪些") })
		r.Win.Advance(300 * time.Millisecond)
	}
	mine := func(id string) (out chat.Muted) {
		now, _, err := r.App.Core.Muted()
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range now {
			if x.Why == id || x.Rule != nil && x.Rule.Text == id {
				return x
			}
		}
		return
	}
	down := func(y float32) { r.Win.Scroll(ui.Point{X: 600, Y: 500}, 0, y); r.Win.Advance(300 * time.Millisecond) }
	was := total()

	said := locales.In(guitest.Lang())
	if os.Getenv("TONE_SMALL") != "" {
		down(250)
	}
	r.Click("有自動回覆混進來？")
	r.Wait("清單", func() bool { return r.Win.HasText("Dixi 認出來的") })
	r.See("你的自動回覆", "商家的自動回覆", "這些也是自動回覆嗎？")
	r.Shot("60-mute")

	// 認錯的放回去
	auto := mine("你的自動回覆")
	if auto.Mine < 200 || auto.Kept {
		t.Fatalf("認出來的是 %+v", auto)
	}
	down(260)
	r.Shot("60-mute-more")
	r.Click(said.MuteButtonTell(said.MuteCount(), said.MuteWhyYours()))
	settle()
	if total() <= was {
		t.Errorf("放回去之後還是 %d 則", total())
	}
	if x, _, _ := r.App.Core.Muted(); !slices.ContainsFunc(x, func(x chat.Muted) bool { return x.Kept && x.ID == r.App.Core.Settings().Mute.Keep[0] }) {
		t.Error("放回去的不在清單上，沒辦法反悔")
	}
	r.See("現在有算")
	r.Click(said.MuteButtonTell(said.MuteSkip(), said.MuteWhyYours()))
	settle()
	if total() != was {
		t.Errorf("又不要算之後是 %d，原本 %d", total(), was)
	}

	down(-5000)
	// 自己加：先看會去掉哪些
	r.Click("不要算的字")
	r.Win.Type("剛洗 完澡")
	r.Wait("先看會去掉哪些", func() bool { return r.Win.HasText("會去掉") })
	r.See("像是")
	r.Shot("61-mute-try")
	if total() != was || len(r.App.Core.Settings().Mute.Rules) != 0 {
		t.Error("只是看看就改了")
	}
	r.Click("不要算")
	settle()
	x := mine("剛洗 完澡")
	if x.N == 0 || total() != was-x.Mine {
		t.Errorf("去掉 %+v，從 %d 變 %d", x, was, total())
	}
	r.See("你加的")
	r.Shot("62-mute-added")
	for _, d := range r.App.Dots.Peek() {
		if strings.Contains(d.Text, "剛洗完澡") {
			t.Fatal("點圖上還有")
		}
	}
	res := r.App.State.Peek().Result
	for _, p := range slices.Concat(res.Examples, res.Questions) {
		if strings.Contains(strings.Join(p.Reply, ""), "剛洗完澡") {
			t.Fatal("範例裡還有")
		}
	}
	r.Click("拿掉 剛洗 完澡")
	settle()
	if total() != was {
		t.Errorf("拿掉規則後是 %d，原本 %d", total(), was)
	}

	// 問過說不是的，不會再問
	_, maybe, _ := r.App.Core.Muted()
	r.Click("不是自動回覆 " + maybe[0].Text)
	settle()
	if _, now, _ := r.App.Core.Muted(); slices.ContainsFunc(now, func(x chat.Muted) bool { return x.ID == maybe[0].ID }) || total() != was {
		t.Error("說不是之後還在問，或是改到統計")
	}
	r.Click("關閉")

	// 從點圖直接加
	d := r.App.Dots.Peek()[0]
	r.App.Around(r.App.State.Peek().Result.DotIDs[d.Who], d)
	r.Wait("前後的對話", func() bool { return r.App.Full.Peek() != nil })
	r.Shot("63-around")
	r.Click("這種訊息不算")
	r.Wait("先填好", func() bool { return r.Win.HasText("會去掉") })
}
