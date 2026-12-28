package lang

import (
	"strings"
	"testing"
)

func TestScripts(t *testing.T) {
	hant := []string{"今天還是很累", "等等再說吧", "我們明天見", "這個真的沒辦法", "你過來嗎", "好啊沒問題"}
	hans := []string{"今天还是很累", "等会儿再说吧", "我们明天见", "这个真的没办法", "你过来吗", "好啊没问题"}
	short := []string{"好", "嗯", "哈哈哈", "😂😂", "ok", "XD"}
	ja := []string{"今日は本当に疲れた", "学校に行ってきます", "気をつけてね", "会社の問題です", "来週また会いましょう", "写真を送るね"}
	for name, c := range map[string]struct {
		msgs []string
		want string
	}{
		"純繁":          {hant, Default},
		"純簡":          {hans, ZhHans},
		"簡的太少":        {hans[:4], Default},
		"混雜、繁多":       {append(append([]string{}, hant...), hans...), Default},
		"混雜、簡多":       {append(append([]string{}, hans...), hant[:2]...), ZhHans},
		"全是短句和 emoji": {short, Default},
		"日文":          {ja, Default},
		"英文":          {[]string{"see you tomorrow", "lol", "that is so funny", "good night", "ok sure", "what"}, Default},
		"一則很長也只算一票":   {append([]string{strings.Repeat("这们说时对发过还进经", 50)}, hant...), Default},
		"什麼都沒有":       {nil, Default},
	} {
		var v Scripts
		for _, m := range c.msgs {
			v.Add(m)
		}
		if got := v.ID(); got != c.want {
			t.Errorf("%s：%s，應該是 %s", name, got, c.want)
		}
	}
}

// 單獨一個「哈」接在別的字後面是語助詞，「哈哈」以上是笑。
func TestSoloHa(t *testing.T) {
	p := Get(ZhHans)
	for s, want := range map[string]string{"好哈": "哈", "没事哈～": "哈", "好哈哈": "好", "好的哈哈哈": "的", "哈": "", "哈哈哈": "", "好，哈": "好"} {
		got := p.Tail(s)
		if got != want {
			t.Errorf("Tail(%q) = %q，應該是 %q", s, got, want)
		}
	}
}
