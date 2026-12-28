package tonetest

import (
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// WriteAges 產生 2017 到 2026 年的虛構聊天，給「這一年算多少」用。假設本人 2000 年生：
// 前三年愛打 XD 和「齁」，中間改打笑死和 😂，最近一年才開始打 🥺 和「確實」。朋友一批一批換。
func WriteAges(dir string) error {
	enc := func(s string) string { // 模擬 Meta 的亂碼
		var b strings.Builder
		for _, c := range []byte(s) {
			b.WriteRune(rune(c))
		}
		return b.String()
	}
	type msg map[string]any
	r := rand.New(rand.NewSource(7))
	pick := func(a []string) string { return a[r.Intn(len(a))] }
	bits := []string{"今天", "晚上", "等等", "好啊", "可以", "不要", "吃飯", "走吧", "真的", "累了", "睡覺", "開會", "作業", "天氣", "公車", "咖啡", "電影", "週末", "下雨", "考試"}
	line := func(y int) string {
		s := pick(bits)
		long := map[bool]int{true: 4, false: 2}[y >= 2019 && y <= 2021]
		for range r.Intn(long) {
			s += pick(bits)
		}
		switch {
		case y <= 2019:
			s += pick([]string{"", "XD", "XD", "齁", "啦", "XD"})
		case y <= 2023:
			s += pick([]string{"", "。", "😂", " 笑死", "啦", "喔。"})
		case y <= 2025:
			s += pick([]string{"", "", "😂", "笑死", "啦", "欸"})
		default:
			s += pick([]string{"", "🥺", "🥺", "欸", "確實", "笑死"})
			if r.Intn(8) == 0 {
				s = "確實" + s
			}
		}
		return s
	}
	eras := []struct {
		from, to int
		people   []string
	}{
		{2017, 2019, []string{"同學甲安", "同學乙寧", "同學丙晴", "同學丁和"}},
		{2019, 2023, []string{"大學阿元", "大學小北", "大學阿海", "大學小光"}},
		{2023, 2026, []string{"同事阿明", "朋友小雨", "朋友阿樹", "朋友小米"}},
	}
	n := 0
	for _, e := range eras {
		for _, who := range e.people {
			var ms []msg
			for y := e.from; y <= e.to; y++ {
				sessions := map[int]int{2017: 14, 2018: 30, 2026: 55}[y]
				if sessions == 0 {
					sessions = 40
				}
				for i := range sessions {
					t := time.Date(y, 1, 3, 20, 0, 0, 0, time.Local).Add(time.Duration(i*320/sessions)*24*time.Hour + time.Duration(n)*time.Minute)
					say := func(w, text string) {
						t = t.Add(40 * time.Second)
						ms = append(ms, msg{"sender_name": enc(w), "timestamp_ms": t.UnixMilli(), "content": enc(text)})
					}
					say(who, pick([]string{"你在幹嘛", "晚點要不要出門", "我到了喔", "今天好累"}))
					say(Me, line(y))
					say(who, pick(bits)+pick(bits))
					say(who, pick(bits)+"嗎")
					say(Me, line(y))
					if r.Intn(2) == 0 {
						say(Me, line(y))
					}
				}
			}
			b, err := json.Marshal(msg{"title": enc(who), "participants": []msg{{"name": enc(who)}, {"name": enc(Me)}}, "messages": ms})
			if err != nil {
				return err
			}
			f := filepath.Join(dir, "instagram-ages", "messages", "inbox", "ages_"+string(rune('a'+n)), "message_1.json")
			if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(f, b, 0o644); err != nil {
				return err
			}
			n++
		}
	}
	return nil
}
