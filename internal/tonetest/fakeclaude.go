package tonetest

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
)

// FakeClaude 照 claude -p 的 stream-json 格式回話。用法跟 FakeAgy 一樣，內容記在 TONE_FAKE_CLAUDE，
// 啟動參數記成一行「ARGS …」。回什麼沿用 FakeAgy 的規則。
func FakeClaude() {
	log := os.Getenv("TONE_FAKE_CLAUDE")
	f, _ := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	quoted := make([]string, len(os.Args)-1)
	for i, a := range os.Args[1:] {
		quoted[i] = strconv.Quote(a)
	}
	fmt.Fprintln(f, "ARGS "+strings.Join(quoted, " "))
	f.Close()
	if log == "login" {
		fmt.Println(`{"type":"result","subtype":"success","is_error":true,"result":"Not logged in · Please run /login"}`)
		return
	}
	web := slices.Contains(os.Args, "--allowedTools")
	tools := []string{}
	if web {
		tools = []string{"WebFetch", "WebSearch"}
	}
	send := func(v any) { b, _ := json.Marshal(v); fmt.Println(string(b)) }
	in := bufio.NewReader(os.Stdin)
	for {
		l, err := in.ReadString('\n')
		if err != nil {
			return
		}
		var m struct {
			Type    string                   `json:"type"`
			Message struct{ Content string } `json:"message"`
		}
		if json.Unmarshal([]byte(l), &m) != nil || m.Type != "user" {
			continue
		}
		q := m.Message.Content
		f, _ := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		f.WriteString(q + "\n=====\n")
		f.Close()
		out := "耍廢\n你咧😂"
		if strings.Contains(q, "你要替「我」寫一份 SKILL.md") {
			out = "---\nname: my-tone\ndescription: 用我的口吻回聊天訊息。\n---\n\n# 說話方式\n" + strings.Repeat("- 一次回一到三則，每則大約六個字，不打句號。\n", 14)
		}
		if w, ok := writing(q); ok {
			out = w
		} else if strings.Contains(q, "現在跟你說話的就是他本人") && strings.Contains(q, "露營") {
			out = AIPost
		}
		send(map[string]any{"type": "system", "subtype": "init", "tools": tools})
		send(map[string]any{"type": "stream_event", "event": map[string]any{"type": "message_start"}})
		send(map[string]any{"type": "stream_event", "event": map[string]any{"type": "content_block_delta", "delta": map[string]string{"type": "text_delta", "text": out}}})
		send(map[string]any{"type": "result", "subtype": "success", "is_error": false, "result": out})
	}
}
