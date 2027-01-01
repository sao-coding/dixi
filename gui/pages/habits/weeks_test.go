package habits

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"dixi/gui/guitest"
	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/internal/tonetest"
	"dixi/locales"
)

// 做人格分清楚對象：可能是另一半的提示、略過的長文、講話差很多的幾週、設定開關。
func TestPersonaPage(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WritePersona(dir); err != nil {
		t.Fatal(err)
	}
	exe, _ := os.Executable()
	t.Setenv("TONE_AGY", exe)
	t.Setenv("TONE_FAKE_AGY", filepath.Join(t.TempDir(), "sent.txt"))
	r := guitest.Start(t, dir)
	r.App.Analyze([]string{filepath.Join(dir, "instagram-persona"), filepath.Join(dir, "facebook-persona")}, nil)
	r.Wait("分析完成", func() bool { return r.App.State.Peek().Result != nil })
	r.Idle()

	r.Click("對象")
	r.See("可能是另一半？")
	r.Shot("110-partner-ask")
	r.Click(tonetest.Lover + "是另一半")
	r.Idle()
	if got := r.Folk(tonetest.Lover).Relation; got != chat.Partner {
		t.Fatalf("沒有標上：%q", got)
	}
	r.App.Recount(func() error { return r.App.Core.Tag(r.Folk(tonetest.Elder).ID, chat.Work) })
	r.Idle()
	r.See("另一半", "長輩／工作")
	r.Shot("111-tagged")

	r.App.Tab.Set(0)
	r.Win.Advance(400 * time.Millisecond)
	// 有數字、日期的字要照介面語言組出來，換成英文、簡中跑也找得到
	week := weekSpan(time.Date(2025, 6, 2, 0, 0, 0, 0, time.Local).UnixMilli())
	skipWeek := locales.WeeksSkipLabel(week)
	block := func() { // 捲到那一週的開關看得到
		for range 40 {
			if b, ok := r.Win.Find(skipWeek); ok && b.Y > 80 && b.Y < 440 {
				break
			}
			r.Down(120)
		}
	}
	block()
	r.See(locales.WeeksSkipped(3, say.Thousands(3)), locales.WeeksPartnerCount(1, "1"), locales.WeeksForeignCount(1, "1"), "講話跟平常差很多的幾週", week)
	r.Shot("112-weeks")
	r.Click(skipWeek)
	r.Idle()
	if !r.App.Core.Settings().SkipWeeks["2025-06-02"] {
		t.Fatal("沒有記下不要用的週")
	}
	block()
	r.See(week)
	r.Shot("113-week-off")

	openPasted(r.App)
	r.Wait("找到略過的", func() bool { return r.Win.HasText("這是我自己打的") })
	r.Shot("114-pasted")
	r.Click("這是我自己打的")
	r.Idle()
	r.See("還是略過")
	if r.App.State.Peek().Result.Persona.Pasted != 2 {
		t.Fatalf("放回去之後應該剩 2 則：%d", r.App.State.Peek().Result.Persona.Pasted)
	}
	r.Click("關閉")

	r.App.Page.Set("settings")
	r.Win.Advance(400 * time.Millisecond)
	partner := locales.SettingsPartner()
	for range 40 { // 捲到開關看得到；960×600 時要捲比較多
		if b, ok := r.Win.Find(partner); ok && b.Y > 80 && b.Y < 440 {
			break
		}
		r.Down(120)
	}
	r.Shot("115-setting")
	r.Click("把對另一半的口氣寫進檔案")
	r.Idle()
	if r.App.State.Peek().Result.Rel["say:partner"] == nil {
		t.Fatal("打開開關沒有那一段")
	}

	r.App.Page.Set("tone")
	r.App.Tab.Set(4)
	r.Win.Advance(400 * time.Millisecond)
	r.App.OpenMate(r.Folk(tonetest.Elder).ID)
	r.Win.Advance(500 * time.Millisecond)
	r.Shot("116-mate-elder")

	// 紀錄太少、另一半只好算回來時，畫面不能還說沒算（什麼時候會算回來在 tone 的測試裡）
	r.Click("關閉")
	s := r.App.State.Peek()
	res := *s.Result
	res.Persona.Back = []string{chat.Partner}
	s.Result = &res
	r.App.State.Set(s)
	r.App.Tab.Set(0)
	r.Win.Advance(400 * time.Millisecond)
	for range 40 {
		if b, ok := r.Win.Find(locales.WeeksSkipped(2, say.Thousands(2))); ok && b.Y < 440 {
			break
		}
		r.Down(120)
	}
	r.See("紀錄太少，這次另一半也算進去了。")
	r.Shot("117-partner-back")
}
