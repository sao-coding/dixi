package tonetest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// 都是虛構的。Canned 是不該算進去的，Typed 是長得像、但真的是人打的。
var (
	AutoReply = [2]string{
		"哈囉！我是小測的分身😂\n目前不在手機旁邊😝\n有急事先打在下面😮\n醒來再慢慢看❤",  // 前面會多一行對方的帳號
		"嗨 %s，小測正在補眠😴醒來會照順序看完再找你 https://example.com", // 夾對方的名字
	}
	Canned = []string{"分身", "正在補眠", "精選集", "珍藏分類：", "則限時動態。", "quiet mode", "客服時間", "created the group.", "took a screenshot."}
	Typed  = []string{"我也放進珍藏分類了", "你剛剛分享了限時動態喔", "哈哈哈哈哈哈哈哈哈哈哈哈哈哈哈哈", "不好意思剛剛一直在忙現在才看到你的訊息", "she took a screenshot", "我們客服說會盡快回覆欸"}
)

// WriteNotices 產生夾著自動回覆、共同珍藏和 IG 系統句的匯出，資料夾叫 instagram-notice。
func WriteNotices(dir string) error {
	const me, base = "測試本人", int64(1735689600000)
	enc := func(s string) string {
		var b strings.Builder
		for _, c := range []byte(s) {
			b.WriteRune(rune(c))
		}
		return b.String()
	}
	write := func(id, title string, people []string, ms []map[string]any) error {
		var ps []map[string]string
		for _, p := range people {
			ps = append(ps, map[string]string{"name": enc(p)})
		}
		d := filepath.Join(dir, "instagram-notice", "your_instagram_activity", "messages", "inbox", id)
		b, err := json.Marshal(map[string]any{"title": enc(title), "participants": ps, "messages": ms})
		if err == nil {
			err = os.MkdirAll(d, 0o755)
		}
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(d, "message_1.json"), b, 0o644)
	}
	ask := []string{"在嗎", "晚點要不要吃宵夜", "你作業寫完沒", "明天幾點集合", "欸我跟你說"}
	reply := []string{"剛洗完澡", "可以欸", "還差一點點", "九點啦", "怎樣"}
	for k, name := range []string{"趙一一", "錢二二", "孫三三", "李四四", "周五五", "吳六六", "鄭七七", "王八八"} {
		var ms []map[string]any
		t := base + int64(k)*1e6
		say := func(after float64, who, text string) {
			t += int64(after * 1000)
			ms = append(ms, map[string]any{"sender_name": enc(who), "timestamp_ms": t, "content": enc(text)})
		}
		for i := range 40 {
			t = base + int64(k)*1e6 + int64(i)*30*3600e3
			say(0, name, ask[(i+k)%5]+strings.Repeat("？", i%3))
			if i < 30 {
				say(1.4, me, fmt.Sprintf("user_%d\n", k)+AutoReply[0])
			} else {
				say(1.4, me, fmt.Sprintf(AutoReply[1], name))
			}
			say(3, name, "哈哈自動的喔"+strings.Repeat("哈", i%4))
			say(600, me, reply[(i+k)%5]+strings.Repeat("啦", i%2))
			say(20, name, "好")
			say(3, me, Typed[2]) // 按著不放，很快也很長，但真的是人打的
			switch i % 8 {
			case 0:
				say(9, name, name+" 已新增內容到珍藏分類：宵夜")
			case 1:
				say(9, me, "你已新增內容到精選集：宵夜")
			case 2:
				say(9, name, name+"分享了 1 則限時動態。")
			case 3:
				say(9, me, name+" wasn't notified about this message because they're in quiet mode.")
			case 4:
				say(9, name, name+" took a screenshot.")
			case 5:
				say(300, me, Typed[3]) // 常講的長句，慢慢打的
			case 6:
				say(60, me, Typed[i/8%2])
			case 7:
				say(60, me, Typed[4+i/8%2])
			}
		}
		if err := write(fmt.Sprintf("user%d_1", k), name, []string{name, me}, ms); err != nil {
			return err
		}
	}
	// 商家只回一次；群組裡也會冒出自動回覆
	shop := []map[string]any{
		{"sender_name": enc(me), "timestamp_ms": base, "content": enc("請問今天有開嗎")},
		{"sender_name": enc("虛構小店"), "timestamp_ms": base + 900, "content": enc("感謝您的私訊！客服時間為：早上十點到晚上八點，我們會盡快回覆您")},
	}
	if err := write("shop_1", "虛構小店", []string{"虛構小店", me}, shop); err != nil {
		return err
	}
	room := []map[string]any{
		{"sender_name": enc("趙一一"), "timestamp_ms": base, "content": enc("趙一一 created the group.")},
		{"sender_name": enc("趙一一"), "timestamp_ms": base + 5000, "content": enc("大家好")},
		{"sender_name": enc(me), "timestamp_ms": base + 6000, "content": enc("room_1\n" + AutoReply[0])},
		{"sender_name": enc(me), "timestamp_ms": base + 99000, "content": enc("好喔")},
	}
	return write("room_1", "宵夜團", []string{"趙一一", "錢二二", me}, room)
}
