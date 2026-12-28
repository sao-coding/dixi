package review

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dixi/gui/guitest"
	"dixi/internal/core"
	"dixi/internal/tone"
	"dixi/internal/tonetest"

	"github.com/egoist/mygo/ui"
)

// 猜題、說話習慣、完整對話、年度回顧裡的新 emoji 截圖用。
func TestEmojiPages(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteEmoji(dir); err != nil {
		t.Fatal(err)
	}
	exe, _ := os.Executable()
	t.Setenv("TONE_AGY", exe)
	t.Setenv("TONE_FAKE_AGY", filepath.Join(t.TempDir(), "sent.txt"))
	r := guitest.Start(t, dir)
	r.App.Setting(func(s *core.Settings) { s.NoCheck = true })
	r.App.Analyze([]string{filepath.Join(dir, "facebook-emoji")}, nil)
	r.Wait("分析完成", func() bool { return r.Win.HasText("你跟別人差在哪") })

	r.Click("說話習慣")
	r.Settle()
	r.Click("用字")
	r.See("最常用的 emoji")
	r.Shot("em-words")
	r.Win.Scroll(ui.Point{X: 700, Y: 500}, 0, 700)
	r.Win.Advance(300 * time.Millisecond)
	r.Shot("em-words-2")

	d := r.App.Dots.Peek()
	r.App.Page.Set("tone")
	r.Win.Frame()
	r.App.Find.Set("")
	var hit tone.Dot
	for _, x := range d {
		if strings.Contains(x.Text, "🫠") {
			hit = x
			break
		}
	}
	r.App.Around(r.App.State.Peek().Result.DotIDs[hit.Who], hit)
	r.Wait("前後的對話", func() bool { return r.App.Full.Peek() != nil })
	r.Shot("em-around")
	r.Click("看整段")
	r.Wait("整段對話", func() bool { return r.App.Page.Peek() == "find" })
	r.Settle()
	r.Shot("em-record")

	r.Click("回顧")
	r.Year(2025)
	r.Shot("em-year")
	r.Win.Scroll(ui.Point{X: 700, Y: 500}, 0, 700)
	r.Win.Advance(300 * time.Millisecond)
	r.Shot("em-year-2")
	picture(r, "em-year-card", false, true, false)
	picture(r, "em-year-card-dark", false, true, true)

	r.Click("AI 版的我")
	r.Click("做出 AI 版的我")
	r.Click("送出並開始")
	r.Wait("題目出好", func() bool {
		return r.Win.HasText("先傳一句試試") && !r.App.QuizBusy.Peek() && !r.App.Tune.Peek()
	})
	st := r.App.State.Peek()
	q := st.Quiz()[0]
	st.Answers[q.ID] = []string{"我不行了🫠 " + tonetest.NewEmoji, "好喔 " + tonetest.OldEmoji}
	for i := range st.Result.Questions {
		if p := &st.Result.Questions[i]; p.ID == q.ID {
			p.Reply = []string{"好想你喔🥹 " + tonetest.NewEmoji, "太好笑了 " + tonetest.OldEmoji}
			p.Context = []tone.Turn{{Msgs: []string{"我考完了🥲", "幫你買了飲料🩷🫶", "貓又把杯子推下去了😂👍❤️"}}}
		}
	}
	r.Click("猜猜哪句是我")
	r.Settle()
	r.Shot("em-quiz")
}
