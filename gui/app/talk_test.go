package app_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"dixi/gui/app"
	"dixi/gui/guitest"
	"dixi/internal/chat"
	"dixi/internal/core"
	"dixi/internal/store"
	"dixi/internal/tonetest"
)

func buildFakeCritiqueAgy(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "main.go")
	bin := filepath.Join(dir, "fakeagy.exe")
	code := `package main

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
)

func main() {
	log := os.Getenv("TONE_FAKE_AGY")
	in := bufio.NewReader(os.Stdin)
	for {
		l, err := in.ReadString('\n')
		if err != nil {
			return
		}
		var m struct {
			Message struct{ Content string } ` + "`json:\"message\"`" + `
		}
		_ = json.Unmarshal([]byte(l), &m)
		q := m.Message.Content
		f, _ := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		_, _ = f.WriteString(q + "\n=====\n")
		_ = f.Close()
		out := "好的，沒問題呢～"
		switch {
		case strings.Contains(q, "語氣檢查員"):
			out = "- 太客套，不像原話"
		case strings.Contains(q, "照下面的檢查意見重寫"):
			out = "走啊\n你咧"
		}
		send := func(v any) { b, _ := json.Marshal(v); os.Stdout.Write(append(b, '\n')) }
		send(map[string]any{"event": "step_update", "step_update": map[string]string{"step_type": "agent_response", "text_delta": out}})
		send(map[string]any{"event": "result", "result": map[string]string{"status": "SUCCESS", "response": out}})
	}
}
`
	if err := os.WriteFile(src, []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "build", "-o", bin, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fake agy: %v\n%s", err, out)
	}
	return bin
}

func readSentPrompts(t *testing.T, logPath string) []string {
	t.Helper()
	b, err := os.ReadFile(logPath)
	if err != nil {
		return nil
	}
	var out []string
	for _, chunk := range strings.Split(string(b), "\n=====\n") {
		if c := strings.TrimSpace(chunk); c != "" {
			out = append(out, c)
		}
	}
	return out
}

func TestPretendChatAndPrivateBlocked(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteFixture(dir); err != nil {
		t.Fatal(err)
	}
	bin := buildFakeCritiqueAgy(t)
	logPath := filepath.Join(t.TempDir(), "sent.txt")
	t.Setenv("TONE_AGY", bin)
	t.Setenv("TONE_FAKE_AGY", logPath)

	r := guitest.Start(t, dir)
	r.Click("用這些開始")
	r.Wait("分析完成", func() bool { return r.App.State.Peek().Result != nil })

	// 先給一個假的成品，直接進聊天
	r.App.Edit(func(s *app.Saved) {
		s.Skill = "---\nname: my-tone\ndescription: 測試\n---\n\n# 說話方式\n" + strings.Repeat("- 短句。\n", 30)
	})
	r.App.Page.Set("chat")
	r.Settle()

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
	if err := r.App.Core.Tag(friend.ID, chat.Family); err != nil {
		t.Fatal(err)
	}
	if err := r.App.Core.Tag(priv.ID, chat.Private); err != nil {
		t.Fatal(err)
	}

	// 抓該朋友一段真實文字用來測遮字
	turns, rel, err := r.App.Core.PretendHistory(r.App.State.Peek(), friend.ID, core.PretendTurns)
	if err != nil || len(turns) == 0 || rel != chat.Family {
		t.Fatalf("取真實對話失敗：len=%d rel=%q err=%v", len(turns), rel, err)
	}
	secret := ""
	for _, tr := range turns {
		for _, m := range tr.Msgs {
			if chat.RuneLen(m) >= 2 {
				secret = string([]rune(m)[:2])
				break
			}
		}
		if secret != "" {
			break
		}
	}
	if secret != "" {
		r.App.Edit(func(s *app.Saved) {
			s.Masks = []chat.Mask{{Word: secret, Label: "［遮字］"}}
		})
	}

	// 批改關著時，只問 AI 一次；歷史是多輪（對方：／我：），而且關係是家人，遮字也套用
	r.App.Setting(func(s *core.Settings) { s.Critique = false; s.Recall = false })
	// 背景還在出題或自動改的話，那幾次也會記進同一個檔；等它們停了再清掉，只算這一句
	r.Wait("背景工作結束", func() bool { return !r.App.QuizBusy.Peek() && !r.App.Tune.Peek() })
	os.Truncate(logPath, 0)
	r.App.Pretend.Set(friend.ID)
	r.App.Draft.Set("週末要幹嘛")
	r.App.Send()
	r.Wait("回覆完成", func() bool { return !r.App.Replying.Peek() })

	prompts := readSentPrompts(t, logPath)
	if len(prompts) != 1 {
		t.Fatalf("批改關著時只該問 1 次，實際 %d 次", len(prompts))
	}
	p0 := prompts[0]
	if !strings.Contains(p0, "剛才聊過的內容") || !strings.Contains(p0, "對方：") || !strings.Contains(p0, "我：") {
		t.Fatalf("送出的歷史不是多輪來回：%s", p0)
	}
	if !strings.Contains(p0, "正在用手機跟家人聊天") {
		t.Fatalf("沒帶入對方的關係（家人）：%s", p0)
	}
	if secret != "" && strings.Contains(p0, secret) {
		t.Fatalf("遮字沒有套用在送出的對話歷史裡：%q", secret)
	}

	// 選私密對象時要擋掉，不送給 AI
	r.App.ResetChat()
	r.App.Pretend.Set(priv.ID)
	r.App.Draft.Set("嗨")
	r.App.Send()
	r.Wait("錯誤顯示", func() bool { return !r.App.Replying.Peek() })
	if r.App.Err.Peek() == "" {
		t.Fatal("選私密對象應該顯示錯誤")
	}
	if len(readSentPrompts(t, logPath)) != 1 {
		t.Fatal("私密對象不該送給 AI")
	}
}

func TestCritiqueLoopInTalk(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteFixture(dir); err != nil {
		t.Fatal(err)
	}
	bin := buildFakeCritiqueAgy(t)
	logPath := filepath.Join(t.TempDir(), "sent.txt")
	t.Setenv("TONE_AGY", bin)
	t.Setenv("TONE_FAKE_AGY", logPath)

	r := guitest.Start(t, dir)
	r.Click("用這些開始")
	r.Wait("分析完成", func() bool { return r.App.State.Peek().Result != nil })
	r.App.Edit(func(s *app.Saved) {
		s.Skill = "---\nname: my-tone\ndescription: 測試\n---\n\n# 說話方式\n" + strings.Repeat("- 短句。\n", 30)
	})
	r.App.Setting(func(s *core.Settings) { s.Critique = true; s.Recall = false })
	r.App.Page.Set("chat")
	r.App.Draft.Set("今天要幹嘛")
	r.App.Send()
	r.Wait("批改完成", func() bool { return !r.App.Replying.Peek() })

	// 1 次生成 + 2 輪 × (1 次批改 + 1 次重寫) = 5 次
	prompts := readSentPrompts(t, logPath)
	if len(prompts) != 5 {
		t.Fatalf("批改開著且每輪都沒通過時，最多應該問 1+4=5 次，實際 %d 次", len(prompts))
	}
	if got := r.App.Chat.Peek()[1].Text.Peek(); got != "走啊\n你咧" {
		t.Fatalf("回覆沒有更新成重寫後的內容：%q", got)
	}

	// 下一句要重建歷史，帶進重寫後的 A'，不能還記著原本的草稿 A
	r.App.Setting(func(s *core.Settings) { s.Critique = false })
	r.App.Draft.Set("那吃什麼")
	r.App.Send()
	r.Wait("第二句完成", func() bool { return !r.App.Replying.Peek() })

	prompts = readSentPrompts(t, logPath)
	if len(prompts) != 6 {
		t.Fatalf("第二句應該重建並送出第 6 次，實際 %d 次", len(prompts))
	}
	last := prompts[len(prompts)-1]
	if !strings.Contains(last, "剛才聊過的內容") || !strings.Contains(last, "我：走啊") || !strings.Contains(last, "我：你咧") {
		t.Fatalf("重建歷史沒帶入重寫後的回覆：%s", last)
	}
	if strings.Contains(last, "好的，沒問題呢") {
		t.Fatalf("重建歷史還留著原本的草稿：%s", last)
	}
}
