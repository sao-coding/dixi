package studio

import (
	"os"
	"strings"
	"testing"

	"dixi/gui/guitest"
	"dixi/internal/chat"
	"dixi/internal/core"
	"dixi/internal/store"
	"dixi/internal/tonetest"

	"github.com/egoist/mygo/ui"
)

// 第 4 層選配三件：批改開關、聊天頁假裝跟某位朋友聊、猜題分作答者並分開記分。
func TestTrialOptionsUI(t *testing.T) {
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

	// 1. 設定頁：批改開關預設關著，說明要寫清楚多問 AI 兩到四次
	r.App.Page.Set("settings")
	r.Settle()
	r.See("聊天時請 AI 批改重寫", "每句多問 AI 兩到四次，回得比較慢")
	if r.App.Settings.Peek().Critique {
		t.Fatal("批改開關預設要是關的")
	}
	r.Win.Scroll(ui.Point{X: 600, Y: 400}, 0, 360)
	r.Settle()
	r.Shot("trial-settings")

	// 2. 聊天頁：選一位朋友（私密對象不能出現）
	var friend, priv store.Person
	for _, p := range r.App.Folk.Peek() {
		if p.Room || p.Msgs <= p.Alone {
			continue
		}
		if friend.ID == "" {
			friend = p
		} else if priv.ID == "" {
			priv = p
			break
		}
	}
	if friend.ID == "" || priv.ID == "" {
		t.Fatal("找不到兩個一對一對象")
	}
	if err := r.App.Core.Tag(priv.ID, chat.Private); err != nil {
		t.Fatal(err)
	}
	r.App.Folk.Update(func(ps []store.Person) []store.Person {
		out := append([]store.Person(nil), ps...)
		for i := range out {
			if out[i].ID == priv.ID {
				out[i].Relation = chat.Private
			}
		}
		return out
	})
	for _, p := range core.PretendCandidates(r.App.State.Peek(), r.App.Folk.Peek()) {
		if p.ID == priv.ID {
			t.Fatal("私密對象不該出現在試聊選單裡")
		}
	}

	r.Click("AI 版的我")
	r.Click("做出 AI 版的我")
	r.Click("送出並開始")
	ready := func() bool { return !r.App.QuizBusy.Peek() && !r.App.Tune.Peek() && len(r.App.State.Peek().Quiz()) > 0 }
	r.Wait("題目出好", func() bool { return r.Win.HasText("先傳一句試試") && ready() })
	r.See("假裝跟誰聊")
	r.Shot("trial-chat")

	r.App.Pretend.Set(friend.ID)
	r.Settle()
	r.See("會帶入最近對話，遮字照套")
	if !strings.Contains(strings.Join(r.Win.Texts(), "\n"), friend.Name) {
		t.Errorf("聊天頁沒顯示選到的對象：%s", friend.Name)
	}
	r.Shot("trial-chat-friend")

	// 3. 猜題頁：開始前選我自己／朋友；自己作答有提醒；分數分開記、分開顯示
	r.Click("猜猜哪句是我")
	r.Settle()
	r.See("我自己", "朋友", "只供參考，因為你記得自己說過什麼")
	r.Shot("trial-quiz-q")

	qs := r.App.State.Peek().Quiz()
	for i, p := range qs {
		r.App.StartQuizAs(core.ByMe)
		r.App.Guess(p.ID, i%2 == 0)
	}
	r.App.QuizAt.Set(len(qs))
	r.Settle()
	r.See("我自己作答", "只供參考，因為你記得自己說過什麼", "換朋友來猜")
	r.Shot("trial-quiz-score-me")

	for i, p := range qs {
		r.App.StartQuizAs(core.ByFriend)
		r.App.Guess(p.ID, i%3 != 0)
	}
	r.App.QuizAt.Set(len(qs))
	r.Settle()
	r.See("朋友作答", "我自己作答", "只供參考，因為你記得自己說過什麼")
	r.Shot("trial-quiz-score-both")
}
