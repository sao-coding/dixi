package tonetest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type said struct {
	who, text string
	at        int64
}

// WritePairs 產生同一批人加密前（facebook-pair）和加密後（messenger-sealed）的匯出，外加一個 IG 帳號，都是虛構的：
// 林一心和 Café Lin 兩邊各一個；張二寶加密後有兩個；刪掉的帳號兩邊各一個；
// 讀書會兩邊各一個、成員有重疊；家族群兩邊各一個、但成員都不一樣。
func WritePairs(dir string) error {
	const me, base = "測試本人", int64(1700000000000)
	enc := func(s string) string {
		var b strings.Builder
		for _, c := range []byte(s) {
			b.WriteRune(rune(c))
		}
		return b.String()
	}
	talk := func(k, n int, after int64, others ...string) (out []said) {
		for i := range n {
			t := base + after + int64(k)*1e6 + int64(i)*40*3600e3
			out = append(out, said{others[i%len(others)], []string{"你在幹嘛", "晚點要不要出門", "我到了喔"}[(i+k)%3], t}, said{me, []string{"等我一下", "好啊走", "在路上"}[(i+k)%3] + strings.Repeat("啦", i%3), t + 40e3},
				said{others[i%len(others)], []string{"真的假的", "快一點"}[i%2], t + 80e3}, said{me, []string{"真的啊", "催什麼", "不要急"}[i%3] + strings.Repeat("欸", i%4), t + 120e3})
		}
		return out
	}
	put := func(file string, v any) error {
		b, err := json.Marshal(v)
		if err == nil {
			err = os.MkdirAll(filepath.Dir(file), 0o755)
		}
		if err != nil {
			return err
		}
		return os.WriteFile(file, b, 0o644)
	}
	plain := func(app, folder, title string, ms []said, others ...string) error {
		ps := []map[string]string{{"name": enc(me)}}
		for _, o := range others {
			ps = append(ps, map[string]string{"name": enc(o)})
		}
		var out []map[string]any
		for _, m := range ms {
			out = append(out, map[string]any{"sender_name": enc(m.who), "timestamp_ms": m.at, "content": enc(m.text)})
		}
		return put(filepath.Join(dir, app, "messages", "inbox", folder, "message_1.json"), map[string]any{"title": enc(title), "participants": ps, "messages": out})
	}
	sealed := func(thread string, ms []said, others ...string) error {
		var out []map[string]any
		for _, m := range ms {
			out = append(out, map[string]any{"isUnsent": false, "media": []any{}, "reactions": []any{}, "senderName": m.who, "text": m.text, "timestamp": m.at, "type": "text"})
		}
		return put(filepath.Join(dir, "messenger-sealed", thread+".json"), map[string]any{"participants": append([]string{me}, others...), "threadName": thread, "messages": out})
	}
	const later = 200 * 24 * 3600e3
	old := talk(1, 40, 0, "林一心")
	both := append(append([]said{}, old[len(old)-8:]...), talk(1, 30, later, "林一心")...) // 最後 8 則兩邊都有
	for i, err := range []error{
		plain("facebook-pair", "linyixin_1", "林一心", old, "林一心"),
		sealed("林一心_11", both, "林一心"),
		plain("facebook-pair", "cafelin_2", "Café  Lin", talk(2, 20, 0, "Café  Lin"), "Café  Lin"),
		sealed("Cafe\u0301 Lin_12", talk(2, 20, later, "Cafe\u0301 Lin"), "Cafe\u0301 Lin"),
		plain("facebook-pair", "zhangerbao_3", "張二寶", talk(3, 20, 0, "張二寶"), "張二寶"),
		sealed("張二寶_13", talk(3, 20, later, "張二寶"), "張二寶"),
		sealed("張二寶_14", talk(4, 20, later, "張二寶"), "張二寶"),
		plain("facebook-pair", "facebookuser_5", "Facebook 使用者", talk(5, 5, 0, "Facebook 使用者"), "Facebook 使用者"),
		sealed("Facebook 使用者_15", talk(5, 5, later, "Facebook 使用者"), "Facebook 使用者"),
		plain("facebook-pair", "dushuhui_6", "讀書會", talk(6, 12, 0, "林一心", "趙四喜"), "林一心", "趙四喜"),
		sealed("讀書會_16", talk(6, 12, later, "林一心", "錢五福"), "林一心", "錢五福"),
		plain("facebook-pair", "jiazu_7", "家族群", talk(7, 12, 0, "孫六順", "李七巧"), "孫六順", "李七巧"),
		sealed("家族群_17", talk(7, 12, later, "周八方", "吳九如"), "周八方", "吳九如"),
		plain("instagram-pair", "linyixin_8", "林一心", talk(8, 20, 0, "林一心"), "林一心"),
	} {
		if err != nil {
			return fmt.Errorf("第 %d 個：%w", i, err)
		}
	}
	return nil
}
