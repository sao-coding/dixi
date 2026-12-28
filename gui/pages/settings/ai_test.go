package settings

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/gui/guitest"
	"dixi/gui/pages/studio"
	"dixi/internal/ai"
	"dixi/internal/claudecli"
	"dixi/internal/core"
	"dixi/internal/tonetest"
)

// 切換 AI 的測試裡，這個測試程式要扮演兩家：看啟動參數分辨。
func init() {
	if os.Getenv("TONE_FAKE_CLAUDE") != "" && slices.Contains(os.Args, "--safe-mode") {
		tonetest.FakeClaude()
		os.Exit(0)
	}
}

func read(t *testing.T, p string) string {
	b, err := os.ReadFile(p)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

func TestSwitchAI(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteFixture(dir); err != nil {
		t.Fatal(err)
	}
	logs := t.TempDir()
	agyLog, claudeLog := filepath.Join(logs, "agy.txt"), filepath.Join(logs, "claude.txt")
	exe, _ := os.Executable()
	t.Setenv("TONE_AGY", exe)
	t.Setenv("TONE_FAKE_AGY", agyLog)
	t.Setenv("TONE_CLAUDE", filepath.Join(logs, "沒有這個檔案")) // 先當作沒裝
	t.Setenv("TONE_FAKE_CLAUDE", claudeLog)

	r := guitest.Start(t, dir)
	t.Cleanup(r.App.ClosePen)
	r.App.Setting(func(s *core.Settings) { s.NoCheck = true })
	r.Click("用這些開始")
	r.Wait("分析完成", func() bool { return r.App.State.Peek().Result != nil })

	r.Click("設定")
	r.See("用哪個 AI", "Antigravity", "Claude Code", "找不到")
	r.Shot("ai-1-missing")
	r.Click("Claude Code")
	r.See(claudecli.ErrMissing.Error(), "選位置")
	r.Shot("ai-2-missing-chosen")
	r.App.Page.Set("chat")
	r.Win.Advance(500 * time.Millisecond)
	r.Click("做出 AI 版的我")
	r.See("找不到 Claude Code")
	r.Shot("ai-3-ask-missing")
	r.App.Asking.Set(false)

	t.Setenv("TONE_CLAUDE", exe) // 裝好了
	r.Click("設定")
	r.See("這台電腦有裝", "Claude Code 在哪裡", "Claude Sonnet", "Claude Opus（寫得最細）")
	r.Shot("ai-4-claude")
	if set := r.App.Core.Settings(); set.AI != ai.Claude || set.WriterModel() != claudecli.Writer || set.ChatterModel() != claudecli.Chatter {
		t.Errorf("設定是 %q %q %q", set.AI, set.WriterModel(), set.ChatterModel())
	}
	// 各記各的模型
	r.App.Setting(func(s *core.Settings) { s.SetChatter("haiku") })
	r.Click("Antigravity")
	if set := r.App.Core.Settings(); set.AI != ai.Antigravity || set.ChatterModel() == "haiku" || set.ClaudeChatter != "haiku" {
		t.Errorf("換回去之後：%+v", set)
	}
	r.Shot("ai-5-agy")
	r.Click("Claude Code")
	r.Idle()
	r.See("Claude Haiku（最快）")

	r.App.Page.Set("chat")
	r.Win.Advance(500 * time.Millisecond)
	r.Click("做出 AI 版的我")
	r.See("Claude Code", "送到 Anthropic", "由 Claude 學")
	r.Shot("ai-6-ask")
	r.Click("送出並開始")
	r.Wait("做好", func() bool { return r.Win.HasText("先傳一句試試") })
	r.Wait("題目出好", func() bool { return !r.App.QuizBusy.Peek() && !r.App.Tune.Peek() })
	r.Click("晚餐吃什麼")
	r.Wait("回覆", func() bool { return !r.App.Replying.Peek() && r.Win.HasText("耍廢") })
	r.Settle()
	r.Click("代筆")
	r.App.Pen.Draft.Set("幫我寫一則請假訊息")
	studio.WriteFor(r.App)
	r.Wait("代筆回覆", func() bool { return !r.App.Pen.Replying.Peek() })

	sent := read(t, claudeLog)
	none, web := 0, 0
	for _, l := range strings.Split(sent, "\n") {
		switch {
		case !strings.HasPrefix(l, "ARGS "):
		case strings.HasSuffix(l, `"--tools" ""`):
			none++
		case strings.HasSuffix(l, `"--tools" "WebFetch,WebSearch" "--allowedTools" "WebFetch,WebSearch"`):
			web++
		default:
			t.Errorf("看不懂的啟動參數：%s", l)
		}
	}
	if none < 4 || web != 0 || !strings.Contains(sent, `"--model" "haiku"`) || !strings.Contains(sent, `"--model" "opus"`) {
		t.Errorf("不開工具 %d 次、讀網頁 %d 次", none, web)
	}
	if read(t, agyLog) != "" {
		t.Error("選了 Claude，卻有東西送給 Antigravity")
	}

	// 換回 Antigravity：下一句就給它，不用重開
	r.Click("設定")
	r.Click("Antigravity")
	r.App.Page.Set("chat")
	r.App.Pen.Mode.Set(0)
	r.Win.Advance(500 * time.Millisecond)
	before := read(t, claudeLog)
	r.App.Draft.Set("在嗎")
	r.App.Send()
	r.Wait("換回去的回覆", func() bool { return !r.App.Replying.Peek() })
	if got := read(t, agyLog); !strings.Contains(got, "在嗎") || !strings.Contains(got, "不要使用任何工具") {
		t.Error("換回 Antigravity 之後沒有送給它")
	}
	if read(t, claudeLog) != before {
		t.Error("換回 Antigravity 之後還在用 Claude")
	}
}
