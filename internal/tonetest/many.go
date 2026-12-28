package tonetest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// WriteMany 產生超過 40 個常聊對象、幾個不到 20 則的對象，以及一個你沒開口的安靜群組，給全量找人與對象分頁測試用。
func WriteMany(dir string) error {
	enc := func(s string) string {
		var b strings.Builder
		for _, c := range []byte(s) {
			b.WriteRune(rune(c))
		}
		return b.String()
	}
	const me = "測試本人"
	type msg map[string]any
	put := func(folder, title string, members []string, ms []msg) error {
		d := filepath.Join(dir, "instagram-many", "your_instagram_activity", "messages", "inbox", folder)
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
		var ps []msg
		for _, m := range members {
			ps = append(ps, msg{"name": enc(m)})
		}
		rev := make([]msg, 0, len(ms))
		for i := len(ms) - 1; i >= 0; i-- {
			rev = append(rev, ms[i])
		}
		b, err := json.Marshal(map[string]any{"title": enc(title), "participants": ps, "messages": rev})
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(d, "message_1.json"), b, 0o644)
	}

	base := time.Date(2025, 1, 10, 12, 0, 0, 0, time.Local).UnixMilli()
	chats := [][][2]string{
		{{"0", "你下班了嗎"}, {"1", "剛到家"}, {"0", "週末要不要去爬山"}, {"1", "我看天氣欸"}},
		{{"0", "那部電影你看了沒"}, {"1", "昨天看了"}, {"0", "好看嗎"}, {"1", "特效可以ㄏㄏ"}},
		{{"0", "上次的事謝謝你"}, {"1", "小事啦"}, {"0", "改天請你喝飲料"}, {"1", "那我要大杯的😂"}},
		{{"0", "晚餐吃什麼"}, {"1", "還沒想"}, {"0", "火鍋怎樣"}, {"1", "可以欸不要太辣"}},
		{{"0", "今天好累喔"}, {"1", "辛苦了"}, {"0", "報告寫不完"}, {"1", "先休息一下啦"}},
		{{"0", "咖啡喝完了嗎"}, {"1", "喝完了"}, {"0", "再買一杯嗎"}, {"1", "不要太晚喝會睡不著"}},
		{{"0", "恭喜你過關了！"}, {"1", "謝謝啦"}, {"0", "晚上慶祝嗎"}, {"1", "好啊約七點吧"}},
		{{"0", "剛剛那個超好笑"}, {"1", "笑死"}, {"0", "你有看到嗎"}, {"1", "有啊差點噴茶🤣"}},
	}
	num := []string{"甲", "乙", "丙", "丁", "戊", "己", "庚", "辛", "壬", "癸"}
	// 45 個常聊一對一對象（各有 25～69 則你說的話，確保全進 Stats.People）
	for k := range 45 {
		name := fmt.Sprintf("熱絡好友%02d", k+1)
		n := 13 + (44-k)/2 // 每輪 2 則我說的話，共 26～70 則，全都超過 minPerson=20
		var ms []msg
		t := base + int64(k)*3600e3
		for i := range n {
			t += 18 * 3600e3
			c := chats[(i+k)%len(chats)]
			for j, l := range c {
				who, text := name, l[1]
				if l[0] == "1" {
					who = me
				}
				if j == len(c)-1 {
					text += num[(i+k)%10] + num[(i*3+k)%10]
				}
				ms = append(ms, msg{"sender_name": enc(who), "timestamp_ms": t + int64(j)*20e3, "content": enc(text)})
			}
		}
		if err := put(fmt.Sprintf("active_%02d", k+1), name, []string{name, me}, ms); err != nil {
			return err
		}
	}

	// 幾個傳不到 20 則的對象，句子故意短讓挑選範例不會選中
	few := []struct {
		folder, name string
		day          time.Time
		lines        [][2]string // 0=對方, 1=我
	}{
		{"few_a", "微聊甲", time.Date(2025, 5, 10, 10, 0, 0, 0, time.Local), [][2]string{
			{"0", "在嗎"}, {"1", "在"}, {"0", "好"}, {"1", "嗯"}, {"0", "謝"}, {"1", "不會"}, {"0", "掰"}, {"1", "掰"}, {"0", "早"},
		}},
		{"few_b", "微聊乙", time.Date(2025, 5, 20, 15, 30, 0, 0, time.Local), [][2]string{
			{"0", "嗨"}, {"1", "嗨"}, {"0", "ok"},
		}},
		{"few_c", "微聊丙", time.Date(2025, 4, 1, 9, 0, 0, 0, time.Local), [][2]string{
			{"0", "收到"}, {"1", "收到"}, {"0", "好"}, {"1", "好"}, {"0", "嗯"}, {"1", "嗯"},
		}},
		{"few_secret", "秘密微聊", time.Date(2025, 5, 15, 20, 0, 0, 0, time.Local), [][2]string{
			{"0", "密"}, {"1", "密"}, {"0", "嗯"}, {"1", "嗯"}, {"0", "好"},
		}},
	}
	for _, f := range few {
		var ms []msg
		for i, l := range f.lines {
			who := f.name
			if l[0] == "1" {
				who = me
			}
			ms = append(ms, msg{"sender_name": enc(who), "timestamp_ms": f.day.UnixMilli() + int64(i)*30e3, "content": enc(l[1])})
		}
		if err := put(f.folder, f.name, []string{f.name, me}, ms); err != nil {
			return err
		}
	}

	// 兩個群組：一個常聊、一個你沒講過話（不在 Stats.People）
	var activeRoom []msg
	for i := range 25 {
		t := base + int64(i)*24*3600e3
		activeRoom = append(activeRoom,
			msg{"sender_name": enc("群友甲"), "timestamp_ms": t, "content": enc(fmt.Sprintf("週末要去哪裡玩第%d次", i+1))},
			msg{"sender_name": enc(me), "timestamp_ms": t + 20e3, "content": enc(fmt.Sprintf("都可以啦看大家%d", i+1))},
			msg{"sender_name": enc("群友乙"), "timestamp_ms": t + 40e3, "content": enc("那約十點")},
		)
	}
	if err := put("room_active", "熱鬧群組", []string{"群友甲", "群友乙", me}, activeRoom); err != nil {
		return err
	}
	quietT := time.Date(2025, 5, 18, 18, 0, 0, 0, time.Local).UnixMilli()
	quietRoom := []msg{
		{"sender_name": enc("群友甲"), "timestamp_ms": quietT, "content": enc("大家晚安")},
		{"sender_name": enc("群友乙"), "timestamp_ms": quietT + 10e3, "content": enc("晚安")},
		{"sender_name": enc("群友甲"), "timestamp_ms": quietT + 20e3, "content": enc("明天見")},
	}
	return put("room_quiet", "安靜群組", []string{"群友甲", "群友乙", me}, quietRoom)
}
