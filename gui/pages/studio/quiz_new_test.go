package studio

import (
	"os"
	"slices"
	"testing"

	"dixi/gui/app"
	"dixi/gui/guitest"
	"dixi/internal/core"
	"dixi/internal/tonetest"
)

// 猜完一批可以換一批：題目不一樣、批次寫在畫面上、舊分數留著，用完就改成說明。
func TestNewBatch(t *testing.T) {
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
	r.Click("AI 版的我")
	r.Click("做出 AI 版的我")
	r.Click("送出並開始")
	ready := func() bool { return !r.App.QuizBusy.Peek() && !r.App.Tune.Peek() && len(r.App.State.Peek().Quiz()) > 0 }
	r.Wait("題目出好", func() bool { return r.Win.HasText("先傳一句試試") && ready() })
	r.Click("猜猜哪句是我")
	r.See("換一批題目")
	r.Shot("nq-question")

	var first []string
	for i, p := range r.App.State.Peek().Quiz() {
		first = append(first, p.ID)
		r.App.Guess(p.ID, i%3 != 0)
	}
	r.App.QuizAt.Set(len(first))
	r.Settle()
	r.See("這批題目第 1 批", "換一批題目")
	r.Shot("nq-score")

	r.Click("換一批題目")
	r.Wait("第二批出好", func() bool { return r.App.State.Peek().BatchNo() == 2 && ready() })
	for _, p := range r.App.State.Peek().Quiz() {
		if slices.Contains(first, p.ID) {
			t.Fatal("又出到舊題")
		}
	}
	r.See("第 2 批題目，第 1 題，共 20 題")
	r.Shot("nq-second")
	st := r.App.State.Peek()
	if v := st.Versions[0]; len(v.Past) != 1 || v.Past[0].N != len(first) || len(v.Past[0].Guesses) != len(first) {
		t.Fatalf("第 1 批的猜測沒留著：%+v", v.Past)
	}

	// 做第二版，在版本紀錄看得到兩批分開
	for i, p := range st.Quiz() {
		r.App.Guess(p.ID, i%2 == 0)
	}
	r.App.Edit(func(s *app.Saved) { s.Adopt(s.Skill+"\n", "改的", "m", s.Answers) })
	for i, p := range r.App.State.Peek().Quiz() {
		r.App.Guess(p.ID, i%4 != 0)
	}
	r.App.QuizAt.Set(20)
	r.Settle()
	r.See("這批題目第 2 批", "有沒有越來越像")
	r.Shot("nq-score-2")
	r.Click("成品檔案")
	r.See("換過題目之後，不同批的數字不能直接比。")
	r.Shot("nq-versions")

	// 用完了
	r.App.Edit(func(s *app.Saved) { n := *s.Result; n.More = false; s.Result = &n })
	r.Click("猜猜哪句是我")
	r.See("沒有沒考過的對話了")
	if r.Win.HasText("換一批題目") {
		t.Error("用完了還有按鈕")
	}
	r.Shot("nq-none")
}
