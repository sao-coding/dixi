package studio

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"dixi/gui/app"
	"dixi/gui/guitest"
	"dixi/internal/chat"
	"dixi/internal/core"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
	"dixi/locales"

	"github.com/egoist/mygo/ui"
)

// 猜題頁：訊息很多時看得出下面還有，捲到底就收起來；emoji 照樣在；一個字的遮字會提醒。
func TestQuizLong(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteFixture(dir); err != nil {
		t.Fatal(err)
	}
	exe, _ := os.Executable()
	t.Setenv("TONE_AGY", exe)
	t.Setenv("TONE_FAKE_AGY", t.TempDir()+"/sent.txt")
	r := guitest.Start(t, dir)
	r.App.Setting(func(s *core.Settings) { s.NoCheck = true })
	r.Click("用這些開始")
	r.Wait("分析完成", func() bool { return r.App.State.Peek().Result != nil })

	// 一個字的遮字不收
	r.App.Page.Set("talk")
	for _, p := range r.App.State.Peek().Result.Stats.People[:1] {
		r.App.Who.Set(p.ID)
	}
	r.Win.Advance(time.Second)
	if err := r.Win.Focus("例如綽號、公司"); err != nil {
		t.Fatal(err)
	}
	r.Win.Type("要")
	r.Click("遮掉")
	r.See("只有一個字會把很多普通的話也遮掉，請打完整的名字或綽號")
	if len(r.App.State.Peek().Masks) != 0 {
		t.Error("一個字的遮字收進去了")
	}
	r.Shot("qf-refused")
	// 以前存下來的要標出來，不自動刪
	r.App.Edit(func(s *app.Saved) {
		s.Masks = []chat.Mask{{Word: "要", Label: "［某人］"}, {Word: "火鍋", Label: "［某人］"}}
	})
	r.Win.Advance(time.Second)
	r.See("這幾個遮字只有一個字", "火鍋")
	r.Shot("qf-old-mask")

	r.Click("AI 版的我")
	r.Click("做出 AI 版的我")
	r.Click("送出並開始")
	r.Wait("題目出好", func() bool {
		return r.Win.HasText("先傳一句試試") && !r.App.QuizBusy.Peek() && !r.App.Tune.Peek()
	})

	st := r.App.State.Peek()
	q := st.Quiz()[0]
	var mine, ai []string
	for i := range 11 {
		mine = append(mine, fmt.Sprintf("第 %d 則，好喔😂🤣👍❤️ 那我們週末再約", i+1))
	}
	ai = []string{"笑死 🤣", "有男朋友ㄉ人欸 🥺"}
	st.Answers[q.ID] = ai
	for i := range st.Result.Questions {
		if p := &st.Result.Questions[i]; p.ID == q.ID {
			p.Reply = mine
			var long []string
			for k := range 9 {
				long = append(long, fmt.Sprintf("上文第 %d 句，你要不要一起去 😭🙏", k+1))
			}
			p.Context = []tone.Turn{{Msgs: long}}
		}
	}
	r.Click("猜猜哪句是我")
	r.See("知道了")
	r.Settle()
	// 上文停在最後面，下面的選項被切到要看得出來
	more := func() bool {
		return r.Win.HasText("下面還有") || strings.Contains(strings.Join(r.Win.Texts(), "\n"), "下面還有")
	}
	if !more() {
		t.Error("沒有提示下面還有")
	}
	r.Shot("qf-long")
	r.Win.ClickAt(guitest.Center(r.Win.AccessAll(), locales.In(guitest.Lang()).QuizPick("left", "")))
	r.Win.Advance(time.Second)
	r.Shot("qf-long-answered")
	// 捲到底就收起來
	for y := float32(300); y < 760; y += 60 {
		r.Win.Scroll(ui.Point{X: 600, Y: y}, 0, 4000)
		r.Win.Advance(100 * time.Millisecond)
	}
	r.Win.Advance(time.Second)
	if more() {
		t.Error("捲到底了還在提示")
	}
	r.Shot("qf-bottom")
	// 上文往上捲，最後面看不到了，也要提示
	r.Win.Scroll(ui.Point{X: 600, Y: 200}, 0, -4000)
	r.Win.Advance(time.Second)
	if !more() {
		t.Error("上文往上捲之後沒有提示")
	}
	r.Shot("qf-up")

	r.Click("恢復")
	if len(r.App.State.Peek().Masks) != 1 || r.Win.HasText("知道了") {
		t.Error("恢復之後提醒還在")
	}
}
