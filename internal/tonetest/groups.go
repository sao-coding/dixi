package tonetest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Me 是虛構匯出檔裡的你，DiscordMe 是 Discord 上的。
const Me, DiscordMe = "測試本人", "小測（tester_01）"

var (
	asks = []string{"這週要約哪一天", "有人看完第三章了嗎", "我找到一間超好吃的", "明天會下雨欸", "誰要負責帶零食", "剛剛那個笑話好冷", "集合時間改了嗎", "有人撿到我的雨傘嗎"}
	adds = []string{"我都可以", "先等大家回覆", "上次那家不錯", "我可能會晚到", "投票決定好了", "這個我有興趣"}
	mine = []string{"我禮拜六可以", "還沒看完欸", "帶我一個", "雨衣記得帶", "零食我來", "笑死好冷😂", "七點老地方啦", "沒看到欸", "那我先訂位", "等我下班", "可以啊", "都行"}
	ends = []string{"", "啦", "欸", "喔", "吧", "哈哈"}
)

// WriteGroups 產生虛構的群組：一個 IG 群組、一個大家都退出的 Messenger 群組，和 Discord 的伺服器、多人私訊、一對一私訊。
// 沒有任何 IG 或 Messenger 的一對一，可以拿來當只聊群組的人。
func WriteGroups(dir string) error {
	enc := func(s string) string { // 模擬 Meta 的亂碼
		var b strings.Builder
		for _, c := range []byte(s) {
			b.WriteRune(rune(c))
		}
		return b.String()
	}
	type msg map[string]any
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
	// 一天一段：兩個人先說，你回，有時候再補一句
	chat := func(days, k int, who []string, say func(t time.Time, who, text string)) {
		for i := range days {
			t := time.Date(2025, 3, 1+i, 19+k%3, 7*k%60, 0, 0, time.FixedZone("", 8*3600))
			a, b := who[i%len(who)], who[(i*i+1)%len(who)]
			if a == b {
				b = who[(i+1)%len(who)]
			}
			say(t, a, asks[(i+k)%len(asks)]+ends[i%len(ends)])
			say(t.Add(25*time.Second), b, adds[(i*5+k)%len(adds)]+ends[(i/2)%len(ends)])
			say(t.Add(50*time.Second), "", mine[(i*7+k)%len(mine)]+ends[(i/3+k)%len(ends)])
			if i%3 == 0 {
				say(t.Add(58*time.Second), "", mine[(i*5+k+1)%len(mine)])
			}
			if i%4 == 0 {
				say(t.Add(90*time.Second), who[0], "就這麼說定了"+ends[(i/4)%len(ends)])
			}
		}
	}
	meta := func(file, title string, members, who []string, days, k int, system ...string) error {
		var ps, ms []msg
		for _, p := range members {
			ps = append(ps, msg{"name": enc(p)})
		}
		chat(days, k, who, func(t time.Time, w, text string) {
			if w == "" {
				w = Me
			}
			ms = append([]msg{{"sender_name": enc(w), "timestamp_ms": t.UnixMilli(), "content": enc(text)}}, ms...)
		})
		for i, x := range system {
			t := time.Date(2025, 3, 1+i, 23, 0, 0, 0, time.UTC).UnixMilli()
			ms = append(ms, msg{"sender_name": enc(who[0]), "timestamp_ms": t, "content": enc(x)})
		}
		return put(filepath.Join(dir, file, "message_1.json"), msg{"title": enc(title), "participants": ps, "messages": ms})
	}
	club, trip := []string{"周杰森", "許乃文", "何必問", "蔡依珊"}, []string{"高小琪", "方大同", "溫嵐嵐"}
	if err := meta("instagram-groups/your_instagram_activity/messages/inbox/bookclub_1", "讀書會", append(club[:4:4], Me), club, 90, 1); err != nil {
		return err
	}
	if err := meta("facebook-groups/messages/inbox/trip_2", "花東自由行", []string{Me}, trip, 60, 2, "高小琪加入了視訊通話。"); err != nil {
		return err
	}

	who := map[string]msg{}
	for _, x := range [][3]string{{"", "tester_01", "小測"}, {"貓王", "cat_lord", "貓王"}, {"阿樂", "happy_le", "阿樂"}, {"山友丙", "hiker_c", "山友丙"}} {
		who[x[0]] = msg{"id": x[1], "name": x[1], "nickname": x[2], "isBot": false}
	}
	for k, x := range []struct {
		guild, id, kind, folder, name string
		who                           []string
		days                          int
	}{
		{"88", "c1", "GuildTextChat", "文字頻道", "閒聊", []string{"貓王", "阿樂", "山友丙"}, 70},
		{"88", "c2", "GuildTextChat", "文字頻道", "裝備討論", []string{"山友丙", "貓王"}, 40},
		{"88", "c3", "GuildNews", "社團事務", "公告", []string{"貓王", "阿樂"}, 12},
		{"88", "c4", "GuildVoiceChat", "語音頻道", "出發前集合", []string{"阿樂", "山友丙"}, 25},
		{"88", "c5", "GuildPublicThread", "閒聊", "週末走嘉明湖", []string{"貓王", "山友丙"}, 30},
		{"88", "c6", "GuildForum", "社團事務", "二手交換", []string{"貓王", "阿樂"}, 8},
		{"0", "d1", "DirectGroupTextChat", "", "貓王, 阿樂", []string{"貓王", "阿樂"}, 45},
		{"0", "d2", "DirectTextChat", "", "阿樂", []string{"阿樂"}, 30},
	} {
		var ms []msg
		add := func(t time.Time, w msg, text, kind string) {
			ms = append(ms, msg{"id": fmt.Sprint(len(ms)), "type": kind, "timestamp": t.Format("2006-01-02T15:04:05.000-07:00"), "content": text, "author": w, "attachments": []any{}, "stickers": []any{}})
		}
		chat(x.days, k+3, x.who, func(t time.Time, w, text string) { add(t, who[w], text, "Default") })
		at := time.Date(2025, 3, 1, 23, 0, 0, 0, time.UTC)
		add(at, who["阿樂"], "Joined the server.", "GuildMemberJoin")
		add(at.Add(time.Minute), who["阿樂"], "Started a call.", "Call")
		name := "登山社"
		if x.guild == "0" {
			name = "Direct Messages"
		}
		if err := put(filepath.Join(dir, "discord-groups", x.id+".json"), msg{"guild": msg{"id": x.guild, "name": name},
			"channel": msg{"id": x.id, "type": x.kind, "categoryId": "9", "category": x.folder, "name": x.name}, "messages": ms}); err != nil {
			return err
		}
	}
	return nil
}
