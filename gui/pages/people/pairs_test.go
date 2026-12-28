package people

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"dixi/gui/app"
	"dixi/gui/guitest"
	"dixi/internal/core"
	"dixi/internal/store"
	"dixi/internal/tonetest"

	"github.com/egoist/mygo/ui"
)

// 加密前後同名的自動合好，清單上看得出來、可以拆開；同名有兩個的才問。
func TestSealedAuto(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WritePairs(dir); err != nil {
		t.Fatal(err)
	}
	r := guitest.Start(t, dir)
	r.App.Analyze([]string{filepath.Join(dir, "facebook-pair"), filepath.Join(dir, "messenger-sealed"), filepath.Join(dir, "instagram-pair")}, nil)
	r.Wait("分析完成", func() bool { return r.App.Busy.Peek() == "" && r.App.State.Peek().Result != nil })
	r.Click("對象")
	r.Wait("猜完", func() bool { return r.App.Twins.Peek() != nil })
	r.See("加密前後同名的 3 個已經自動合併")
	r.Shot("70-hint")
	r.Click("看看有誰")
	r.See("名字一樣，但加密後有 2 個")
	r.Shot("71-ask")
	r.Win.Scroll(ui.Point{X: 600, Y: 350}, 0, 9000)
	r.Win.Advance(300 * time.Millisecond)
	r.See("合併過的人", "加密前後同名，自動合併")
	r.Shot("72-joined")
	n := len(r.App.Folk.Peek())
	r.Win.Scroll(ui.Point{X: 600, Y: 350}, 0, -9000)
	r.Reach("拆開 讀書會")
	r.Settle()
	if len(r.App.Folk.Peek()) != n+1 {
		t.Error("沒有拆開")
	}
	r.App.Recount(func() error { return nil })
	r.Settle()
	if len(r.App.Folk.Peek()) != n+1 {
		t.Error("重算之後又合回去了")
	}
	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}
	if e := r.App.Err.Peek(); e != "" {
		t.Error(e)
	}
}

// 做過語氣的人合併：正在看的就是那一份時要跟著換過去，復原也要換回來。分析時按設定不用等。
func TestMergeMate(t *testing.T) {
	r, _, _ := guitest.Ready(t)
	ig := slices.IndexFunc(r.App.Folk.Peek(), func(p store.Person) bool { return p.Name == "林小華" })
	a, b := r.App.Folk.Peek()[ig], r.Folk("李四光")
	for _, p := range []store.Person{a, b} {
		r.App.Imitate(p)
		r.Win.Advance(300 * time.Millisecond)
		r.Click(p.Name + " 知道這件事，而且同意")
		r.Click("開始")
		r.Wait("換過去", func() bool { return r.App.State.Peek().Target == p.ID && r.App.Busy.Peek() == "" })
		r.App.Edit(func(s *app.Saved) { s.Adopt("像"+p.Name, "第一次做", "m", nil) })
		if p.ID == a.ID {
			r.Click("回到我自己")
		}
	}
	// 現在看的是李四光那份，把他併給林小華
	merge(r.App, a, b)
	r.Settle()
	s := r.App.State.Peek()
	if s.Target != a.ID || s.Name != "林小華" || len(s.Versions) != 2 || len(r.App.Mates.Peek()) != 1 || r.App.Err.Peek() != "" {
		t.Fatalf("沒有跟著換：%s %d 版，%d 份，%s", s.Name, len(s.Versions), len(r.App.Mates.Peek()), r.App.Err.Peek())
	}
	r.App.Page.Set("file")
	r.Win.Advance(300 * time.Millisecond)
	r.See("從另一個帳號帶過來的")
	r.Shot("73-versions")
	r.Click("復原")
	r.Settle()
	if s := r.App.State.Peek(); s.Target != b.ID || s.Skill != "像李四光" || len(s.Versions) != 1 || len(r.App.Mates.Peek()) != 2 || r.App.Err.Peek() != "" {
		t.Fatalf("復原後：%s %q %d 份 %s", s.Name, s.Skill, len(r.App.Mates.Peek()), r.App.Err.Peek())
	}
	r.Click("回到我自己")

	r.App.Recount(func() error { return nil })
	for i := 0; i < 3 || r.App.Calc.Peek(); i++ {
		at := time.Now()
		r.App.Setting(func(s *core.Settings) { s.Recall = !s.Recall })
		if d := time.Since(at); d > tonetest.Within(150*time.Millisecond) {
			t.Errorf("分析時按設定等了 %v", d)
		}
		r.Win.Frame()
		time.Sleep(5 * time.Millisecond)
	}
}
