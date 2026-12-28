package tone

import (
	"strings"
	"testing"

	"dixi/internal/chat"
)

func TestLean(t *testing.T) {
	for _, c := range []struct {
		s    string
		main Script
		want int
	}{
		{"ok", HanScript, 0}, {"sorry lol XD", HanScript, 0}, {"meeting", HanScript, 0}, {"等等開 meeting 喔", HanScript, 1},
		{"I will send it tomorrow morning", HanScript, -1}, {"ok ok haha yes thanks", HanScript, 0},
		{"오늘 뭐 해?", HanScript, -1}, {"今日はいい天気ですね", HanScript, -1}, {"看の", HanScript, 1},
		{"see you at the station", LatinScript, 1}, {"你今天要不要出來", LatinScript, -1}, {"了解しました", KanaScript, 1}, {"了解", KanaScript, 1},
	} {
		if got := lean(c.s, c.main); got != c.want {
			t.Errorf("%q（主要 %s）：%d，應該是 %d", c.s, ScriptName[c.main], got, c.want)
		}
	}
}

func TestPasted(t *testing.T) {
	long := strings.Repeat("今天發生的事情真的很多我慢慢跟你說", 12)
	for _, c := range []struct {
		m    chat.Msg
		want bool
	}{
		{chat.Msg{Text: long}, false}, // 普通的長訊息
		{chat.Msg{Text: long + "\n\n然後呢"}, false},
		{chat.Msg{Text: "1. 牛奶\n2. 蛋\n3. 吐司"}, false}, // 自己打的短清單
		{chat.Msg{Text: "以下是我的想法"}, false},
		{chat.Msg{Text: "以下是" + long}, true},
		{chat.Msg{Text: long + "\n- 一\n- 二"}, true},
		{chat.Msg{Text: "## 標題\n" + long}, true},
		{chat.Msg{Text: "https://example.com/a " + long}, true},
		{chat.Msg{Text: long + "\n\n第二段\n\n第三段"}, true},
		{chat.Msg{Text: "短短一句", Fwd: true}, true},
	} {
		if got := pasted(&c.m, pasteLen); got != c.want {
			t.Errorf("%.20q：%v", c.m.Text, got)
		}
	}
	if !forwarded(&chat.Msg{More: &chat.More{JSON: `{"forwarded_from":{"chat":"1"}}`}}) {
		t.Error("剛讀進來的轉傳沒認出來")
	}
}
