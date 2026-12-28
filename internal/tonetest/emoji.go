package tonetest

import (
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// NewEmoji 是 Windows 10 內建字型畫不出來的幾個，OldEmoji 是畫得出來的。
const NewEmoji, OldEmoji = "🥹🥲🫠🫶🩷", "😂👍❤️"

// WriteEmoji 產生虛構的一年 Messenger 對話，兩邊都很愛用 emoji，新舊都有。
func WriteEmoji(dir string) error {
	enc := func(s string) string { // 模擬 Meta 的亂碼
		var b strings.Builder
		for _, c := range []byte(s) {
			b.WriteRune(rune(c))
		}
		return b.String()
	}
	type msg map[string]any
	const friend = "林小滿"
	r := rand.New(rand.NewSource(7))
	asks := []string{"你到家了嗎", "週末要不要出去走走", "我考完了", "剛剛那家店收掉了", "幫你買了飲料", "今天加班到好晚", "貓又把杯子推下去了"}
	says := []string{"好想你喔🥹", "累到不行🫠", "笑到流淚🥲", "愛你🫶", "收到啦🩷", "太好笑了😂", "沒問題👍", "謝謝你❤️", "真的假的🥹🥹", "我不行了🫠", "啊啊啊🫶🏻", "好喔🩷🩷", "心都熱了❤️‍🔥"}
	var ms []msg
	for d := time.Date(2025, 1, 2, 20, 0, 0, 0, time.Local); d.Year() == 2025; d = d.AddDate(0, 0, 2) {
		t := d
		say := func(who, text string) {
			t = t.Add(time.Duration(20+r.Intn(60)) * time.Second)
			ms = append(ms, msg{"sender_name": enc(who), "timestamp_ms": t.UnixMilli(), "content": enc(text)})
		}
		for range 3 {
			say(friend, asks[r.Intn(len(asks))]+[]string{"", "🥲", "🥹", "😂"}[r.Intn(4)])
			say(Me, says[r.Intn(len(says))])
			say(Me, says[r.Intn(len(says))])
		}
	}
	b, err := json.Marshal(msg{"title": enc(friend), "participants": []msg{{"name": enc(friend)}, {"name": enc(Me)}}, "messages": ms})
	if err != nil {
		return err
	}
	f := filepath.Join(dir, "facebook-emoji", "messages", "inbox", "emoji_a", "message_1.json")
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		return err
	}
	return os.WriteFile(f, b, 0o644)
}
