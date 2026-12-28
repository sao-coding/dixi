package tonetest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// WriteTwins 產生一份虛構的 Messenger 匯出，外加一個 IG 帳號：有幾個人跟 WriteFixture 的是同一個人，但名字不一樣。
func WriteTwins(dir string) error {
	enc := func(s string) string {
		var b strings.Builder
		for _, c := range []byte(s) {
			b.WriteRune(rune(c))
		}
		return b.String()
	}
	const me = "測試本人"
	const base = int64(1672531200000) // 2023-01-01
	type msg map[string]any
	for k, x := range []struct {
		app, name, folder string
		n                 int
		lines             []string
	}{
		{"facebook-test", "美麗", "meili_101", 40, []string{"上次那間早餐店還開著嗎", "我想吃蛋餅"}},
		{"facebook-test", "Amy Chen 陳艾咪", "amychenchenaimi_102", 12, []string{"特效真的做得很好", "下次一起看"}},
		{"facebook-test", "王曉婷", "wangxiaoting_103", 35, []string{"你的書還在我這裡", "哪天拿給你"}},
		{"instagram-test", "Hsiao-Ting Wang", "hsiaotingwang_104", 20, []string{"這張照片拍得好好看", "在哪裡拍的"}},
		{"facebook-test", "林小樺", "linxiaohua_105", 15, []string{"會議改到下午三點", "資料我再寄給你"}},
	} {
		var ms []msg
		for i := range x.n {
			t := base + int64(k)*1e6 + int64(i)*50*3600e3
			ms = append(ms,
				msg{"sender_name": enc(me), "timestamp_ms": t + 40e3, "content": enc("好喔")},
				msg{"sender_name": enc(x.name), "timestamp_ms": t, "content": enc(x.lines[i%len(x.lines)])})
		}
		b, err := json.Marshal(msg{"title": enc(x.name), "participants": []msg{{"name": enc(x.name)}, {"name": enc(me)}}, "messages": ms})
		if err != nil {
			return err
		}
		d := filepath.Join(dir, x.app, "messages", "inbox", x.folder)
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(d, "message_1.json"), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}
