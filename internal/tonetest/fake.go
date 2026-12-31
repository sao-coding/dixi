package tonetest

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

func cutLast(s, sep string) (string, string, bool) {
	if i := strings.LastIndex(s, sep); i >= 0 {
		return s[:i], s[i+len(sep):], true
	}
	return s, "", false
}

// FakeAgy 照 agy 的 stream-json 格式回話，並把收到的內容記下來。
func FakeAgy() {
	log := os.Getenv("TONE_FAKE_AGY")
	if log == "login" {
		fmt.Fprintln(os.Stderr, "error: please login first")
		os.Exit(1)
	}
	in := bufio.NewReader(os.Stdin)
	ghost := false // 這段對話是代筆
	for {
		l, err := in.ReadString('\n')
		if err != nil {
			return
		}
		var m struct {
			Message struct{ Content string } `json:"message"`
		}
		json.Unmarshal([]byte(l), &m)
		q := m.Message.Content
		f, _ := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		f.WriteString(q + "\n=====\n")
		f.Close()
		out := "耍廢\n你咧😂"
		ghost = ghost || strings.Contains(q, "現在跟你說話的就是他本人")
		w, isWriting := writing(q)
		switch {
		case isWriting:
			out = w
		case ghost:
			_, now, ok := cutLast(q, "\n本人說：\n") // 開場那一次只看最後交代的事
			if !ok {
				now = q
			}
			switch {
			case strings.Contains(now, "寫很久"):
				time.Sleep(20 * time.Second)
			case strings.Contains(now, "短一點") && !strings.Contains(now, "先不回答"): // 「跳過」那句話裡也有短一點
				out = "一個幫你把聊天紀錄變成語氣檔案的小工具啦\n裝好就能用"
			case strings.Contains(now, "請假"):
				out = "你要請哪一天？"
			case strings.Contains(now, "露營") || strings.Contains(q, "寫一篇露營") || strings.Contains(q, "# 要發在哪裡：Threads"):
				out = AIPost
			default:
				out = "這是一個小工具啦\n\n它會讀你的聊天紀錄，學你講話的樣子，之後可以幫你寫東西。\n\n- 資料都在自己電腦\n- 要送給 AI 之前會先問你\n- 不想被看到的字可以先遮掉\n\n有問題直接跟我講就好"
			}
		case strings.Contains(q, "把差距補起來"):
			if os.Getenv("TONE_FAKE_AGY_FAIL") == "better" && !strings.Contains(q, "剛才猜錯的例子") {
				fmt.Fprintln(os.Stderr, "simulated better failure")
				os.Exit(1)
			}
			out = "---\nname: my-tone\ndescription: 用我的口吻回聊天訊息。\n---\n\n# 說話方式\n" + strings.Repeat("- 改過的第二版，每則三個字。\n", 20)
		case strings.Contains(q, "寫出 4 到 8 條「別人會這樣，但我不會」"):
			out = "- 別人常先客套附和再回答，我會直接講重點\n- 別人句尾常拉長或打句號，我大多短句收尾"
		case strings.Contains(q, "提出 3 條「遇到某種情況時，我會怎麼回」"):
			out = "{\"rule\":\"被問近況時常反問對方\"}\n{\"rule\":\"被約吃飯時先問時間地點\"}\n{\"rule\":\"我是ENFP外向型人格\"}"
		case strings.Contains(q, "請比較「AI 猜的」和「本人真的回的」"):
			out = ""
			score := 4
			like := "false"
			why := `"本人用短句帶過，AI 寫成一整句解釋"`
			switch {
			case strings.Contains(q, "被約吃飯時先問時間地點"):
				score, like, why = 2, "false", `"反而不像本人平常的講法"`
			case strings.Contains(q, "改過的第二版"):
				score, like, why = 9, "true", `""`
			case strings.Contains(q, "被問近況時常反問對方"):
				score, like, why = 6, "false", `"長度還是偏長，但反問語氣較接近"`
			}
			for _, n := range regexp.MustCompile(`# 第 (\d+) 題`).FindAllStringSubmatch(q, -1) {
				out += fmt.Sprintf(`{"n": %s, "like": %s, "score": %d, "why": %s}`+"\n", n[1], like, score, why)
			}
		case strings.Contains(q, "你要替「我」寫一份 SKILL.md"):
			out = "---\nname: my-tone\ndescription: 用我的口吻回聊天訊息。\n---\n\n# 說話方式\n" + strings.Repeat("- 一次回一到三則，每則大約六個字，不打句號。\n", 14) + map[bool]string{true: "\n# 寫文章時\n- 開頭直接講那天發生什麼事\n- 不寫「不是 A 而是 B」\n"}[strings.Contains(q, "「寫文章時」寫 5 到 10 條")] + "\n# 範例\n情境：朋友約爬山\n> 蛤\n> 我看天氣欸"
		case strings.Contains(q, "每題輸出一行 JSON"):
			out = ""
			reply := `["好的，沒問題呢～我們可以一起去那邊走走。"]` // 第一版故意不像
			if strings.Contains(q, "改過的第二版") {
				reply = `["可以啊", "看你😂"]`
			}
			for _, n := range regexp.MustCompile(`# 第 (\d+) 題`).FindAllStringSubmatch(q, -1) {
				out += `{"n": ` + n[1] + `, "reply": ` + reply + "}\n"
			}
		}
		send := func(v any) { b, _ := json.Marshal(v); fmt.Println(string(b)) }
		send(map[string]any{"event": "step_update", "step_update": map[string]string{"step_type": "agent_response", "text_delta": out}})
		send(map[string]any{"event": "result", "result": map[string]string{"status": "SUCCESS", "response": out}})
	}
}
