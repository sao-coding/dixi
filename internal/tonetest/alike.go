package tonetest

import (
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// WriteAlike 產生虛構的 Instagram 聊天，給「像不像你」用。你固定愛打「哈」、emoji、句尾「啦」。
// 許小晴跟你一樣，話也多；柯子安也一樣，但很久沒聊；其他人各有各的習慣；羅平平跟你講話時兩邊都什麼習慣也沒有；
// 江過客只有幾十則，而且多半是回限時動態。都是亂數，但每次產生的都一樣。
func WriteAlike(dir string) error {
	enc := func(s string) string { // 模擬 Meta 的亂碼
		var b strings.Builder
		for _, c := range []byte(s) {
			b.WriteRune(rune(c))
		}
		return b.String()
	}
	type msg map[string]any
	type style map[string]float64
	r := rand.New(rand.NewSource(5))
	bits := []string{"今天", "晚上", "等等", "可以", "不要", "吃飯", "走路", "出門", "睡覺", "開會", "作業", "天氣", "公車", "咖啡", "電影", "週末", "下雨", "運動"}
	say := func(st style) string {
		s := bits[r.Intn(len(bits))] + bits[r.Intn(len(bits))]
		for _, k := range []string{"超ㄎ", "太神啦", "，", "哈哈哈", "啦", "欸", "喔", "。", "！", "😂"} { // 照這個順序接，才會落在句尾
			if r.Float64() >= st[k] {
				continue
			}
			switch k {
			case "超ㄎ", "太神啦":
				s = k + s
			case "，":
				s += "，" + bits[r.Intn(len(bits))]
			default:
				s += k
			}
		}
		return s
	}
	mine := style{"哈哈哈": 0.28, "啦": 0.12, "😂": 0.15, "太神啦": 0.04}
	for k, p := range []struct {
		name        string
		n, m        int
		year        int
		mine, their style
	}{
		{"許小晴", 900, 850, 2025, mine, style{"哈哈哈": 0.31, "啦": 0.11, "😂": 0.05, "太神啦": 0.04, "喔": 0.06}},
		{"柯子安", 520, 480, 2021, mine, style{"哈哈哈": 0.24, "啦": 0.09, "😂": 0.13, "。": 0.09}},
		{"方正經", 700, 760, 2025, mine, style{"。": 0.62, "，": 0.4, "喔": 0.05}},
		{"簡驚嘆", 450, 420, 2025, mine, style{"！": 0.45, "欸": 0.2, "哈哈哈": 0.06}},
		{"馬尾喔", 380, 640, 2025, mine, style{"喔": 0.3, "😂": 0.05, "，": 0.12}},
		{"羅平平", 600, 600, 2025, style{}, style{}},
		{"江過客", 91, 50, 2022, mine, mine},
	} {
		var ms []msg
		t := time.Date(p.year, 3, 1, 12, 0, 0, 0, time.Local)
		left := [2]int{p.n, p.m}
		for left[0]+left[1] > 0 {
			t = t.Add(time.Duration(40+r.Intn(9000)) * time.Second)
			i := 0
			if r.Intn(left[0]+left[1]) >= left[0] {
				i = 1
			}
			left[i]--
			ms = append(ms, msg{"sender_name": enc([]string{Me, p.name}[i]), "timestamp_ms": t.UnixMilli(), "content": enc(say([]style{p.mine, p.their}[i]))})
		}
		if p.name == "江過客" {
			for range 12 {
				t = t.Add(200 * time.Hour)
				ms = append(ms, msg{"sender_name": enc(p.name), "timestamp_ms": t.UnixMilli(), "content": enc("好美。"), "share": msg{"link": "https://instagram.com/stories/tester/1"}})
			}
			ms = append(ms, msg{"sender_name": enc(p.name), "timestamp_ms": t.UnixMilli() + 1, "content": enc("江過客傳送了附件。"), "share": msg{"link": "https://www.instagram.com/p/1/"}})
		}
		d := filepath.Join(dir, "instagram-alike", "your_instagram_activity", "messages", "inbox", "friend"+string(rune('a'+k)))
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
		b, err := json.Marshal(map[string]any{"title": enc(p.name), "participants": []map[string]string{{"name": enc(p.name)}, {"name": enc(Me)}}, "messages": ms})
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(d, "message_1.json"), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}
