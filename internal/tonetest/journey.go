package tonetest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// WriteJourney 產生一個聊了很多年、從 Messenger 換到 IG 的虛構朋友（兩邊名字不同，要合併），
// 和一個有人熬夜、潛水、退出、特別愛接某個人話的群組。
//
// 沈一帆：2018/3/10 對方先說話，2020/2/1 到 2020/8/27 沒聊，2021/6 起換到 IG，2022 年 7 月最熱鬧。
func WriteJourney(dir string) error {
	enc := func(s string) string {
		var b strings.Builder
		for _, c := range []byte(s) {
			b.WriteRune(rune(c))
		}
		return b.String()
	}
	type msg = map[string]any
	put := func(folder, title string, members []string, ms []msg) error {
		var ps []msg
		for _, p := range append(members, Me) {
			ps = append(ps, msg{"name": enc(p)})
		}
		b, err := json.Marshal(msg{"title": enc(title), "participants": ps, "messages": ms})
		if err == nil {
			err = os.MkdirAll(filepath.Join(dir, folder), 0o755)
		}
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, folder, "message_1.json"), b, 0o644)
	}
	at := func(y, m, d, h, min int) time.Time { return time.Date(y, time.Month(m), d, h, min, 0, 0, time.Local) }
	add := func(ms *[]msg, t time.Time, who, text string) {
		*ms = append(*ms, msg{"sender_name": enc(who), "timestamp_ms": t.UnixMilli(), "content": enc(text)})
	}

	// 一對一。每次聊天三到六則，每隔幾天一次
	talk := func(ms *[]msg, name string, from, to time.Time, every int) {
		i := 0
		for t := from; t.Before(to); t = t.AddDate(0, 0, every) {
			step := 1
			if t.Year() == 2022 && t.Month() == time.July {
				step = 4 // 最熱鬧的那個月
			}
			for k := range 3*step + i%4 {
				who, text := name, asks[(i+k)%len(asks)]
				if (k+i%3/2)%2 == 1 {
					who, text = Me, mine[(i*5+k)%len(mine)]
				}
				add(ms, t.Add(time.Duration(k)*70*time.Second), who, text+ends[(i+k)%len(ends)])
			}
			i++
		}
	}
	var fb, ig, bye []msg
	add(&fb, at(2018, 3, 9, 20, 0), "沈一帆", "現在起，你們可以互相傳送訊息和通話。") // 平台寫的，不是第一句話
	add(&fb, at(2018, 3, 10, 21, 4), "沈一帆", "嗨，我是登山社坐你旁邊的那個，昨天忘了跟你要照片")
	add(&fb, at(2018, 3, 10, 21, 9), Me, "喔喔我找一下，晚點傳給你")
	talk(&fb, "沈一帆", at(2018, 3, 12, 20, 0), at(2020, 2, 1, 0, 0), 5)
	add(&fb, at(2020, 2, 1, 22, 0), Me, "先睡了")
	add(&fb, at(2020, 8, 27, 19, 30), Me, "欸好久不見，最近還好嗎")
	talk(&fb, "沈一帆", at(2020, 8, 28, 20, 0), at(2021, 6, 10, 0, 0), 6)
	talk(&ig, "一帆風順", at(2021, 6, 12, 20, 0), at(2025, 5, 20, 0, 0), 4)
	add(&bye, at(2017, 5, 1, 12, 0), "早期同學", "哈囉") // 讓 Messenger 的紀錄更早開始
	add(&bye, at(2025, 5, 22, 12, 0), "早期同學", "生日快樂")
	if err := put("facebook-journey/messages/inbox/yifan_1", "沈一帆", []string{"沈一帆"}, fb); err != nil {
		return err
	}
	if err := put("facebook-journey/messages/inbox/old_2", "早期同學", []string{"早期同學"}, bye); err != nil {
		return err
	}
	if err := put("instagram-journey/messages/inbox/yifan_3", "一帆風順", []string{"一帆風順"}, ig); err != nil {
		return err
	}

	// 群組：夜貓子常聊過 12 點，小美說完阿凱幾乎都會接，老張很久沒出現，小陳退出了
	var room []msg
	day := at(2024, 6, 1, 0, 0)
	for i := range 200 {
		d := day.AddDate(0, 0, i)
		t := d.Add(20 * time.Hour)
		say := func(who string) {
			add(&room, t, who, asks[(i*3+len(room))%len(asks)]+ends[len(room)%len(ends)])
			t = t.Add(40 * time.Second)
		}
		order := [][]string{{"夜貓子", "小美", "阿凱", Me, "夜貓子"}, {Me, "夜貓子", Me, "小美", "阿凱"}, {"小美", "阿凱", "夜貓子", Me}, {"夜貓子", Me, "阿凱", "小美", Me}}[i%4]
		for _, who := range order {
			say(who)
		}
		if i%5 < 2 { // 同一晚，前後都有
			t = d.Add(23*time.Hour + 58*time.Minute)
			say("夜貓子")
			t = d.Add(24*time.Hour + 20*time.Minute)
			say("夜貓子")
			say("夜貓子")
			if i%10 == 0 {
				say(Me)
			}
		}
		if i < 40 && i%3 == 0 {
			t = d.Add(21 * time.Hour)
			say("老張")
		}
		if i < 60 && i%5 == 0 {
			t = d.Add(22 * time.Hour)
			say("小陳")
		}
		if i == 61 {
			add(&room, t, "小陳", "小陳退出了此群組。")
		}
	}
	return put("facebook-journey/messages/inbox/night_4", "宵夜團", []string{"夜貓子", "小美", "阿凱", "老張"}, room)
}
