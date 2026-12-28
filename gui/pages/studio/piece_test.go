package studio

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/gui/app"
	"dixi/gui/guitest"
	"dixi/internal/core"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
	"dixi/locales"

	"github.com/egoist/mygo/ui"
)

func pen(r *guitest.Rig, text string) {
	r.Helper()
	r.App.Pen.Draft.Set(text)
	r.Win.Advance(300 * time.Millisecond)
}

func writer(t *testing.T, skill string) *guitest.Rig {
	dir := t.TempDir()
	if err := tonetest.WriteTeller(dir); err != nil {
		t.Fatal(err)
	}
	exe, _ := os.Executable()
	t.Setenv("TONE_AGY", exe)
	t.Setenv("TONE_FAKE_AGY", filepath.Join(t.TempDir(), "sent.txt"))
	r := guitest.Start(t, dir)
	t.Cleanup(r.App.ClosePen)
	r.App.Setting(func(s *core.Settings) { s.NoCheck = true })
	r.Click("用這些開始")
	r.Wait("分析完成", func() bool { return r.App.State.Peek().Result != nil && r.Win.HasText("你跟別人差在哪") })
	r.App.Edit(func(s *app.Saved) { s.Skill = skill })
	r.App.Page.Set("chat")
	r.Win.Advance(1e9)
	r.Click("代筆")
	return r
}

const wrote = "---\nname: my-tone\n---\n\n# 說話方式\n- 不打句號\n\n# 寫文章時\n- 先講發生什麼事\n"

// 選平台、先問、跳過、抓 AI 味、看初稿、接著改。
func TestPiece(t *testing.T) {
	r := writer(t, wrote)
	r.Click("Facebook")
	r.See(tone.PlaceOf("fb").About)
	r.Shot("w1-place")
	if r.App.Core.Settings().Place != "fb" {
		t.Error("沒記住平台")
	}
	pen(r, "寫一篇露營的心得")
	r.Click("送出")
	r.Wait("先問", func() bool { return r.Win.HasText("寫之前先問你") })
	if !slices.ContainsFunc(r.Win.AccessAll(), func(x ui.AccessInfo) bool { return x.Placeholder == locales.In(guitest.Lang()).WriteHintAnswer() }) {
		t.Error("輸入框的提示沒換")
	}
	r.See("那天最狼狽的是哪一段？", "跳過，直接寫")
	r.Shot("w2-ask")
	pen(r, "打到一半的字")
	r.Click("跳過，直接寫")
	r.Wait("寫好", func() bool { return r.Win.HasText("複製") && !r.App.Pen.Replying.Peek() })
	if r.App.Pen.Draft.Peek() != "打到一半的字" {
		t.Error("按跳過把打到一半的字弄不見了")
	}
	if n := len(r.App.Pen.Chat.Peek()); n != 4 {
		t.Fatalf("%d 則", n)
	}
	b := r.App.Pen.Chat.Peek()[3]
	d := b.Piece.Draft.Peek()
	if d == nil || len(d.Changes) == 0 || strings.Contains(b.Text.Peek(), "不是逃離生活") {
		t.Fatalf("沒有改：%+v", d)
	}
	r.Shot("w3-done")
	l := locales.In(guitest.Lang())
	n, left := spots(d.First, d.Found), spots(d.Text, d.Left)
	head := l.WriteFoundAll(n, fmt.Sprint(n))
	if left > 0 {
		head = l.WriteFoundLeft(n, fmt.Sprint(n), fmt.Sprint(left))
	}
	if r.Win.HasText("原本：" + d.Changes[0].Was) {
		t.Error("一開始就攤開了")
	}
	r.Click(head)
	r.See("原本："+d.Changes[0].Was, "看初稿")
	r.Shot("w4-changes")
	r.Click(head)
	r.Click("看初稿")
	if b.Text.Peek() != d.First {
		t.Error("看不到初稿")
	}
	r.Click("複製")
	if r.Win.Clipboard() != d.First {
		t.Error("複製的不是畫面上那一版")
	}
	// 看著初稿接著改，帶上的是改好的那一版
	if m := ghostMsg(b); m.Text != d.Text {
		t.Error("接著改會拿到初稿")
	}
	r.Click("看改好的")
	pen(r, "短一點")
	r.Click("送出")
	r.Wait("改短", func() bool {
		return r.Win.HasText("沒抓到 AI 味") || len(r.App.Pen.Chat.Peek()) == 6 && !r.App.Pen.Replying.Peek()
	})
	r.Shot("w5-again")
}

// 盲測：選之前看不出誰寫的，選完才揭曉，Dixi 那篇留下來。
func TestTrialDialog(t *testing.T) {
	r := writer(t, wrote)
	r.Click("Facebook")
	pen(r, "寫一篇露營的心得")
	r.Click("盲測")
	r.Wait("先問", func() bool { return r.Win.HasText("寫之前先問你") })
	r.Click("跳過，直接寫")
	r.See("一般 AI 和 Dixi 各寫一篇，大約要一兩分鐘")
	r.Wait("兩篇寫好", func() bool { return r.App.Pen.Trial.Peek() != nil })
	r.See("哪一篇比較像你寫的？", "分不出來")
	for _, no := range []string{"Dixi 代筆", "一般 AI"} {
		if slices.Contains(r.Win.Texts(), no) {
			t.Errorf("還沒選就看得到「%s」", no)
		}
	}
	r.Shot("w6-trial")
	r.Click("關閉") // 關掉還能再打開
	r.Click("選哪篇比較像你")
	m := r.App.Pen.Trial.Peek()
	r.Click(map[bool]string{true: "左邊這篇比較像我", false: "右邊這篇比較像我"}[m.Left])
	r.See("Dixi 代筆，你選的", "一般 AI", "做過 1 次盲測，你選 Dixi 1 次、一般 AI 0 次")
	r.Shot("w7-reveal")
	if d, _, _ := r.App.State.Peek().Score(); d != 1 {
		t.Error("沒記下來")
	}
	r.Click("完成")
	r.See("盲測你選了這篇", "複製")
	r.Shot("w8-after")
	// 重新開始之後，舊的不會跑回來
	r.Click("重新開始")
	r.See("要寫什麼？")
}

// 初稿已經寫好、正在改的時候按停止，留著初稿。舊成品沒學過寫文章時要說。
func TestPieceStop(t *testing.T) {
	r := writer(t, "# 說話方式\n- 不打句號\n")
	r.See("這份成品還沒學過你怎麼講一件長一點的事。按右邊的「重新做一次」，寫出來會更像你。")
	r.Shot("w9-old-skill")
	pen(r, "寫一篇露營的心得")
	r.Click("送出")
	for end := time.Now().Add(8 * time.Second); !r.App.Pen.Fixing && time.Now().Before(end); time.Sleep(time.Millisecond) {
		r.Win.Frame()
	}
	if !r.App.Pen.Fixing {
		t.Fatal("沒等到正在改")
	}
	r.Click("停止")
	if n := len(r.App.Pen.Chat.Peek()); n != 2 || r.App.Pen.Replying.Peek() {
		t.Fatalf("停止後 %d 則", n)
	}
	if got := r.App.Pen.Chat.Peek()[1].Text.Peek(); got != tonetest.AIPost {
		t.Errorf("初稿不見了：%q", got)
	}
	r.See("複製")
	time.Sleep(300 * time.Millisecond)
	r.Win.Advance(300 * time.Millisecond)
	if got := r.App.Pen.Chat.Peek()[1].Text.Peek(); got != tonetest.AIPost {
		t.Error("停止之後還是被改掉")
	}
}
