package tonetest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Nicks 是 WriteDirect 裡每個帳號的暱稱，用帳號編號查。沒寫的用原本的。
type Nicks map[string]string

// WriteDirect 照 DiscordChatExporter 的寫法產生虛構的 Discord 私訊（guild.id 是 "0"）和一個伺服器頻道：
// 一對一、三個人的私訊，還有兩個暱稱一樣的人。made 是哪天匯出的，nicks 可以讓人改名字。
// more 是在後面多聊幾則；edited 是第一則後來被編輯過。
func WriteDirect(dir string, made time.Time, nicks Nicks, more int, edited bool) error {
	type obj = map[string]any
	users := map[string]string{"100000000000000001": "tester_01", "100000000000000002": "blue_whale", "100000000000000003": "blue_fish"}
	const me, a, b = "100000000000000001", "100000000000000002", "100000000000000003"
	base := Nicks{me: "小測", a: "阿藍", b: "阿藍"}
	user := func(id string) obj {
		n := base[id]
		if nicks[id] != "" {
			n = nicks[id]
		}
		return obj{"id": id, "name": users[id], "discriminator": "0000", "nickname": n, "color": nil, "isBot": false,
			"roles": []any{}, "avatarUrl": "https://cdn.discordapp.com/embed/avatars/0.png"}
	}
	start := time.Date(2025, 5, 1, 20, 0, 0, 123e6, time.FixedZone("", 8*3600))
	write := func(guild obj, ch obj, order []string) error {
		var ms []obj
		id := func(i int) string { return fmt.Sprintf("13%s%012d", ch["id"].(string)[15:], i) }
		for i := range 60 + more {
			at := start.Add(time.Duration(i/len(order))*20*time.Hour + time.Duration(i%len(order))*30*time.Second)
			m := obj{"id": id(i), "type": "Default", "timestamp": at.Format("2006-01-02T15:04:05.999-07:00"), "timestampEdited": nil, "callEndedTimestamp": nil,
				"isPinned": false, "content": fmt.Sprintf("第 %d 句話", i), "author": user(order[i%len(order)]),
				"attachments": []any{}, "embeds": []any{}, "stickers": []any{}, "reactions": []any{}, "mentions": []any{}, "inlineEmojis": []any{}}
			switch {
			case i == 0 && edited:
				m["content"], m["timestampEdited"] = "第 0 句話，改過", at.Add(time.Hour).Format(time.RFC3339)
			case i%10 == 3:
				m["type"], m["reference"] = "Reply", obj{"type": "Default", "messageId": id(i - 1), "channelId": ch["id"], "guildId": nil}
				m["mentions"] = []any{user(order[(i-1)%len(order)])}
			case i == 11:
				m["content"], m["attachments"] = "", []any{obj{"id": "9", "url": `C:\Users\someone\Desktop\a_Files\cat.png`, "fileName": "cat.png", "fileSizeBytes": 12345}}
			case i == 12:
				m["reactions"] = []any{obj{"emoji": obj{"id": "", "name": "👍", "code": "thumbsup", "isAnimated": false, "imageUrl": "https://example.com/a.svg"}, "count": 1, "users": []any{user(me)}}}
			}
			ms = append(ms, m)
		}
		if i := 21; ch["type"] == "DirectTextChat" {
			ms[i]["type"], ms[i]["content"], ms[i]["callEndedTimestamp"] = "Call", "Started a call that lasted 3 minutes.", start.Format(time.RFC3339)
		}
		b, err := json.Marshal(obj{"guild": guild, "channel": ch, "dateRange": obj{"after": nil, "before": nil}, "exportedAt": made.Format(time.RFC3339), "messages": ms, "messageCount": len(ms)})
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(dir, "discord-direct"), 0o755); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, "discord-direct", ch["id"].(string)+".json"), b, 0o644)
	}
	dm := obj{"id": "0", "name": "Direct Messages", "iconUrl": "https://cdn.discordapp.com/embed/avatars/0.png"}
	if err := write(dm, obj{"id": "200000000000000001", "type": "DirectTextChat", "categoryId": nil, "category": nil, "name": "阿藍", "topic": nil}, []string{a, me}); err != nil {
		return err
	}
	if err := write(dm, obj{"id": "200000000000000002", "type": "DirectGroupTextChat", "categoryId": nil, "category": nil, "name": "阿藍, 阿藍", "topic": nil}, []string{a, b, me}); err != nil {
		return err
	}
	return write(obj{"id": "300000000000000001", "name": "海洋館", "iconUrl": ""}, obj{"id": "200000000000000003", "type": "GuildTextChat", "categoryId": "400000000000000001", "category": "閒聊", "name": "大廳", "topic": "隨便聊"}, []string{b, a, me})
}
