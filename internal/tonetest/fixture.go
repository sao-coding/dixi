// Package tonetest 產生虛構的聊天匯出，給測試用。
package tonetest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// WriteFixture 在 dir 產生一份虛構的 Instagram 匯出，給測試和截圖用。
func WriteFixture(dir string) error {
	enc := func(s string) string { // 模擬 Meta 的亂碼
		var b strings.Builder
		for _, c := range []byte(s) {
			b.WriteRune(rune(c))
		}
		return b.String()
	}
	const me = "測試本人"
	people := []string{"王大明", "林小華", "Amy Chen", "陳美麗", "Instagram 使用者", "Instagram 使用者", "張三豐", "李四光", "周五倫", "吳六奇", "鄭七巧", "黃八方", "許九如", "何十全"}
	chats := [][][2]string{ // 1 = 我
		{{"0", "你下班了嗎"}, {"1", "剛到家"}, {"1", "累死"}, {"0", "週末要不要去爬山"}, {"0", "聽說天氣不錯"}, {"1", "蛤"}, {"1", "我看天氣欸"}},
		{{"0", "我今天被主管唸了一頓"}, {"1", "蛤怎樣"}, {"0", "報告有一頁數字放錯"}, {"0", "好累"}, {"1", "辛苦了欸"}, {"1", "先去吃好料的😂"}},
		{{"0", "那部電影你看了沒"}, {"1", "昨天看了"}, {"0", "好看嗎"}, {"1", "普通吧"}, {"1", "特效可以ㄏㄏ"}},
		{{"0", "上次的事謝謝你"}, {"1", "小事啦"}, {"0", "改天請你喝飲料"}, {"1", "不會啦"}, {"1", "那我要大杯的😂"}},
		{{"0", "我剛剛把鹽當成糖加進咖啡"}, {"1", "？？？"}, {"0", "哈哈哈喝了一大口"}, {"1", "笑死"}, {"1", "你在幹嘛啦🤣"}},
		{{"0", "晚餐吃什麼"}, {"1", "還沒想"}, {"0", "火鍋怎樣"}, {"1", "可以欸"}, {"1", "ㄅ要太辣就好"}},
		{{"0", "你到底要不要買那台相機。"}, {"1", "還在想"}, {"0", "想一個月了喔。"}, {"1", "錢包不同意😂"}},
	}
	num := []string{"一", "二", "三", "四", "五", "六", "七", "八", "九", "十"}
	type msg map[string]any
	const base = int64(1735689600000) // 2025-01-01
	for k, name := range people {
		var ms []msg
		t := base + int64(k)*1e6
		for i := range 60 {
			t += 30 * 3600e3
			for j, l := range chats[(i+k)%len(chats)] {
				who, text := name, l[1]
				if l[0] == "1" {
					who = me
				}
				if j == len(chats[(i+k)%len(chats)])-1 {
					text += num[(i*3+k)%10] + num[(i+k)%10]
				}
				if j == 2 && l[0] == "0" { // 對方的話也要有變化
					text += num[(i*7+k)%10] + num[(i/3+k)%10]
				}
				ms = append(ms, msg{"sender_name": enc(who), "timestamp_ms": t + int64(j)*20e3, "content": enc(text)})
			}
			ms = append(ms, msg{"sender_name": enc(me), "timestamp_ms": t + 150e3, "content": enc([]string{"超扯的", "笑爛欸"}[i/45])})
			end := t + 200e3
			switch {
			case i%9 == 0:
				ms = append(ms, msg{"sender_name": enc(name), "timestamp_ms": end, "content": "Liked a message"})
			case i%11 == 0:
				ms = append(ms, msg{"sender_name": enc(name), "timestamp_ms": end, "content": enc("我跟大明去")}, msg{"sender_name": enc(me), "timestamp_ms": end + 9e3, "content": enc("好喔")})
			case i%13 == 0:
				ms = append(ms, msg{"sender_name": enc(name), "timestamp_ms": end, "content": enc("電話0912345678")}, msg{"sender_name": enc(me), "timestamp_ms": end + 9e3, "content": enc("收到")})
			}
			switch i % 10 {
			case 1:
				ms = append(ms, msg{"sender_name": enc(me), "timestamp_ms": end + 20e3, "photos": []msg{{"uri": "photo.jpg"}}})
			case 2:
				ms = append(ms, msg{"sender_name": enc(name), "timestamp_ms": end + 20e3, "photos": []msg{{"uri": "photo2.jpg"}}})
			case 4:
				ms = append(ms, msg{"sender_name": enc(me), "timestamp_ms": end + 20e3, "videos": []msg{{"uri": "clip.mp4"}}})
			case 6:
				ms = append(ms, msg{"sender_name": enc(me), "timestamp_ms": end + 20e3, "audio_files": []msg{{"uri": "voice.aac"}}})
			case 8:
				ms = append(ms, msg{"sender_name": enc(name), "timestamp_ms": end + 20e3, "share": msg{"link": "https://example.com"}})
			}
		}
		d := filepath.Join(dir, "instagram-test", "your_instagram_activity", "messages", "inbox", "user"+num[k%10]+string(rune('a'+k)))
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
		for i, part := range [][]msg{ms[len(ms)/2:], ms[:len(ms)/2]} {
			rev := make([]msg, 0, len(part))
			for j := len(part) - 1; j >= 0; j-- {
				rev = append(rev, part[j])
			}
			b, err := json.Marshal(map[string]any{"title": enc(name), "participants": []map[string]string{{"name": enc(name)}, {"name": enc(me)}}, "messages": rev})
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(d, "message_"+string(rune('1'+i))+".json"), b, 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

// WriteSealed 產生一份虛構的 Messenger 加密聊天匯出，外加一個群組。結構照公開解析器的說明。
func WriteSealed(dir string) error {
	const me = "測試本人"
	d := filepath.Join(dir, "messenger-sealed")
	if err := os.MkdirAll(d, 0o755); err != nil {
		return err
	}
	type msg map[string]any
	const base = int64(1748736000000) // 2025-06-01
	write := func(thread string, people []string, n int, lines [][2]string) error {
		var ms []msg
		for i := range n {
			for j, l := range lines {
				m := msg{"isUnsent": false, "media": []any{}, "reactions": []any{}, "senderName": l[0], "text": l[1], "timestamp": base + int64(i)*30*3600e3 + int64(j)*20e3, "type": "text"}
				if l[1] == "" {
					uri := "./media/a.jpeg"
					switch i % 3 {
					case 1:
						uri = "./media/clip.mp4"
					case 2:
						uri = "./media/voice.m4a"
					}
					m["media"], m["type"] = []any{msg{"uri": uri}}, "media"
				}
				ms = append([]msg{m}, ms...) // 新到舊
			}
		}
		b, err := json.Marshal(msg{"participants": people, "threadName": thread, "messages": ms})
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(d, thread+".json"), b, 0o644)
	}
	if err := write("王大明_6", []string{me, "王大明"}, 40, [][2]string{{"王大明", "晚上打球嗎"}, {me, "可以啊"}, {"王大明", "幾點"}, {me, "七點ㄅ"}, {me, "café 門口集合"}, {me, ""}}); err != nil {
		return err
	}
	if err := write("阿公_2", []string{"阿公", me}, 60, [][2]string{{"阿公", "吃飽了沒"}, {me, "吃飽了。"}, {"阿公", "什麼時候回來看我"}, {me, "這個週末會回去。"}, {me, "你要記得多喝水。"}}); err != nil {
		return err
	}
	return write("球隊_9", []string{me, "王大明", "球友甲", "球友乙"}, 30, [][2]string{{"球友甲", "明天集合"}, {me, "衝了衝了"}, {"球友乙", "好"}})
}

// WriteDiscord 產生一份虛構的 Discord 伺服器匯出：兩個頻道，有機器人、指令、撞名的暱稱和刪掉的帳號。
func WriteDiscord(dir string) error {
	d := filepath.Join(dir, "discord")
	if err := os.MkdirAll(d, 0o755); err != nil {
		return err
	}
	type msg map[string]any
	who := func(name, nick string, bot bool) msg {
		return msg{"id": name, "name": name, "nickname": nick, "isBot": bot}
	}
	me, a, b, bot := who("tester_01", "小測", false), who("cat_lord", "貓王", false), who("cat_two", "貓王", false), who("music", "音樂機器人", true)
	for n, room := range []string{"大廳", "遊戲"} {
		var ms []msg
		say := func(t time.Time, who msg, text, kind string) {
			ms = append(ms, msg{"id": len(ms), "type": kind, "timestamp": t.Format("2006-01-02T15:04:05.000-07:00"), "content": text, "author": who, "attachments": []any{}, "stickers": []any{}})
		}
		end := []string{"啦", "欸", "喔", "吧", "了"}
		for i := range 50 {
			t := time.Date(2025, 2, 1+i, 21, n*30, 0, 0, time.FixedZone("", 8*3600))
			say(t, a, "今天要打幾場"+end[i%5], "Default")
			say(t.Add(20*time.Second), b, "我只能打到十點", "Reply")
			say(t.Add(40*time.Second), me, []string{"我先上線", "等我五分鐘", "今天手感超差", "你們先開"}[i%4]+end[(i+n)%5], "Default")
			say(t.Add(50*time.Second), me, "!play lofi", "Default")
			say(t.Add(55*time.Second), bot, "正在播放 lofi", "Default")
			say(t.Add(3*time.Hour), a, "大家還在嗎", "Default")
			say(t.Add(3*time.Hour+30*time.Minute), me, "隔太久才看到", "Default") // 不算在回上一句
			if i%4 == 0 {
				ms = append(ms, msg{"id": len(ms), "type": "Default", "timestamp": t.Add(3*time.Hour + 31*time.Minute).Format("2006-01-02T15:04:05.000-07:00"), "content": "", "author": me,
					"attachments": []any{}, "stickers": []any{msg{"id": "stk1", "name": "貓咪點頭", "format": "Png"}}})
			} else if i%4 == 1 {
				ms = append(ms, msg{"id": len(ms), "type": "Default", "timestamp": t.Add(3*time.Hour + 31*time.Minute).Format("2006-01-02T15:04:05.000-07:00"), "content": "", "author": me,
					"attachments": []any{msg{"id": "att1", "fileName": "截圖.png"}}, "stickers": []any{}})
			} else if i%4 == 2 {
				ms = append(ms, msg{"id": len(ms), "type": "Default", "timestamp": t.Add(3*time.Hour + 31*time.Minute).Format("2006-01-02T15:04:05.000-07:00"), "content": "", "author": a,
					"attachments": []any{msg{"id": "att2", "fileName": "紀錄.pdf"}}, "stickers": []any{}})
			}
		}
		b, err := json.Marshal(msg{"guild": msg{"id": "77", "name": "測試伺服器"}, "channel": msg{"id": room, "type": "GuildTextChat", "name": room}, "messages": ms})
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(d, "測試伺服器 - "+room+".json"), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}
