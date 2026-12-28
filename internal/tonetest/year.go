package tonetest

import (
	"encoding/json"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// WriteYears 產生虛構的三年聊天，給年度回顧用：Messenger 從 2023 年中到 2026 年初，Instagram 只到 2025 年 9 月，
// 有熬夜、早起、話特別多的一天、2025 年才開始說的詞，和一個群組。都是亂數，但每次產生的都一樣。
func WriteYears(dir string) error {
	enc := func(s string) string { // 模擬 Meta 的亂碼
		var b strings.Builder
		for _, c := range []byte(s) {
			b.WriteRune(rune(c))
		}
		return b.String()
	}
	type msg map[string]any
	r := rand.New(rand.NewSource(11))
	bits := []string{"今天", "晚上", "等等", "好啊", "可以", "不要", "吃飯", "走吧", "真的", "累了", "睡覺", "開會", "作業", "哈哈", "天氣", "公車", "咖啡", "電影", "週末", "下雨"}
	ends := []string{"", "", "啦", "欸", "喔", "吧", "了"}
	fresh := []string{"超級巨", "先不要", "笑到升天", "很可以", "狀況外"}
	line := func(y int) string {
		s := bits[r.Intn(len(bits))]
		for range r.Intn(3) {
			s += bits[r.Intn(len(bits))]
		}
		if y == 2025 && r.Float64() < 0.07 {
			s = fresh[int(math.Pow(r.Float64(), 1.8)*float64(len(fresh)))] + s
		}
		return s + ends[r.Intn(len(ends))]
	}
	at := func(y, m, d, h, min int) time.Time { return time.Date(y, time.Month(m), d, h, min, 0, 0, time.Local) }
	for k, p := range []struct {
		app, name string
		group     []string
		from, to  time.Time
		busy      func(time.Time) float64 // 那天聊起來的機會
	}{
		{"facebook", "林小滿", nil, at(2023, 6, 1, 0, 0), at(2026, 1, 9, 0, 0), func(t time.Time) float64 { return 0.35 + 0.3*math.Sin(float64(t.YearDay())/58) }},
		{"facebook", "阿哲", nil, at(2023, 6, 1, 0, 0), at(2026, 1, 9, 0, 0), func(t time.Time) float64 {
			if t.Year() == 2025 && t.Month() < 5 {
				return 0.75
			}
			return 0.2
		}},
		{"facebook", "許乃文", nil, at(2024, 2, 1, 0, 0), at(2026, 1, 9, 0, 0), func(t time.Time) float64 { return 0.15 }},
		{"instagram", "Amy Chen", nil, at(2023, 7, 1, 0, 0), at(2025, 10, 1, 0, 0), func(t time.Time) float64 { return 0.22 }},
		{"instagram", "周杰森", nil, at(2023, 7, 1, 0, 0), at(2025, 10, 1, 0, 0), func(t time.Time) float64 { return 0.1 }},
		{"facebook", "花東自由行", []string{"高小琪", "方大同", "溫嵐嵐"}, at(2024, 3, 1, 0, 0), at(2026, 1, 9, 0, 0), func(t time.Time) float64 { return 0.14 }},
		{"instagram", "讀書會", []string{"何必問", "蔡依珊", "周杰森"}, at(2024, 9, 1, 0, 0), at(2025, 10, 1, 0, 0), func(t time.Time) float64 { return 0.12 }},
	} {
		who := p.group
		if who == nil {
			who = []string{p.name}
		}
		var ms []msg
		say := func(t time.Time, w, text string) {
			ms = append(ms, msg{"sender_name": enc(w), "timestamp_ms": t.UnixMilli(), "content": enc(text)})
		}
		talk := func(t time.Time, n int) {
			for j := range n {
				if t = t.Add(time.Duration(8+r.Intn(70)) * time.Second); r.Float64() < 0.47 {
					say(t, Me, line(t.Year()))
					if j%12 == 0 {
						mt := t.Add(2 * time.Second)
						switch r.Intn(5) {
						case 0:
							ms = append(ms, msg{"sender_name": enc(Me), "timestamp_ms": mt.UnixMilli(), "photos": []msg{{"uri": "photo.jpg"}}})
						case 1:
							if p.app == "facebook" {
								id := []string{"369239263222822", "369239263222822", "100001"}[r.Intn(3)]
								ms = append(ms, msg{"sender_name": enc(Me), "timestamp_ms": mt.UnixMilli(), "sticker": msg{"uri": "stickers_used/" + id + ".png"}})
							} else {
								ms = append(ms, msg{"sender_name": enc(Me), "timestamp_ms": mt.UnixMilli(), "photos": []msg{{"uri": "photo.jpg"}}})
							}
						case 2:
							ms = append(ms, msg{"sender_name": enc(Me), "timestamp_ms": mt.UnixMilli(), "videos": []msg{{"uri": "clip.mp4"}}})
						case 3:
							ms = append(ms, msg{"sender_name": enc(Me), "timestamp_ms": mt.UnixMilli(), "audio_files": []msg{{"uri": "voice.aac"}}})
						default:
							ms = append(ms, msg{"sender_name": enc(Me), "timestamp_ms": mt.UnixMilli(), "gifs": []msg{{"uri": "anim.gif"}}})
						}
					}
				} else {
					say(t, who[r.Intn(len(who))], line(0))
				}
			}
		}
		for d := p.from; d.Before(p.to); d = d.AddDate(0, 0, 1) {
			if d.Month() == 2 && d.Day() > 8 && d.Day() < 14 { // 出國，整個沒聊
				continue
			}
			if r.Float64() < p.busy(d) {
				talk(d.Add(time.Duration(9*60+r.Intn(9*60))*time.Minute), 6+r.Intn(18))
			}
			if late := r.Float64(); late < p.busy(d)*0.7 { // 晚上，偶爾過了半夜
				talk(d.Add(time.Duration(20*60+int(math.Abs(r.NormFloat64())*110))*time.Minute), 12+r.Intn(26))
			}
		}
		if k == 0 {
			for h := range 9 { // 話最多的一天
				talk(at(2025, 8, 3, 12+h, 5), 40+r.Intn(50))
			}
			talk(at(2025, 11, 22, 23, 40), 330) // 聊到快天亮
			say(at(2025, 6, 5, 5, 40), "林小滿", "起床了嗎")
			say(at(2025, 6, 5, 5, 41), Me, "早起搭車") // 是早起，不是熬夜
		}
		var ps []msg
		for _, w := range append(append([]string{}, who...), Me) {
			ps = append(ps, msg{"name": enc(w)})
		}
		b, err := json.Marshal(msg{"title": enc(p.name), "participants": ps, "messages": ms})
		if err != nil {
			return err
		}
		f := filepath.Join(dir, p.app+"-years", "messages", "inbox", "year_"+string(rune('a'+k)), "message_1.json")
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(f, b, 0o644); err != nil {
			return err
		}
	}
	return nil
}
