package tone_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/store"
	"dixi/internal/tone"
)

// allWords 收集分析結果裡所有詞表的字詞，方便確認被標註的名字不會混進任何一張表。
func allWords(r *tone.Result, spot *tone.Spot, yr *tone.Year) []string {
	var out []string
	addPhrases := func(ps []tone.Phrase) {
		for _, p := range ps {
			out = append(out, p.Word)
		}
	}
	addPhrases(r.Profile.Phrases)
	addPhrases(r.Profile.Openers)
	addPhrases(r.Profile.Avoid)
	addPhrases(r.Stats.Openers)
	addPhrases(r.Stats.Change.Rising)
	addPhrases(r.Stats.Change.Fading)
	for _, x := range r.Rel {
		addPhrases(x.Profile.Phrases)
		addPhrases(x.Profile.Avoid)
		addPhrases(x.Stats.Openers)
		addPhrases(x.Stats.Change.Rising)
		addPhrases(x.Stats.Change.Fading)
	}
	for _, p := range r.Stats.People {
		out = append(out, p.Mate.Ours...)
		out = append(out, p.Mate.Mine...)
		out = append(out, p.Mate.Theirs...)
		for _, b := range p.Mate.Both {
			out = append(out, b.Word)
		}
	}
	if spot != nil {
		out = append(out, spot.Words...)
		out = append(out, spot.Mate.Mine...)
	}
	if yr != nil {
		for _, w := range yr.Words {
			out = append(out, w.Word)
		}
	}
	return out
}

func assertNoBadWords(t *testing.T, words []string, bad ...string) {
	t.Helper()
	for _, w := range words {
		for _, b := range bad {
			if strings.Contains(w, b) {
				t.Errorf("詞表裡出現不該算進來的詞 %q（命中 %q）", w, b)
			}
		}
	}
}

func TestStripMentionsShared(t *testing.T) {
	c := &chat.Conv{
		ID:      "discord:300/1",
		Source:  chat.DiscordSource,
		Channel: "討論區",
		People:  []string{"阿藍 🌊（blue_whale）", "Amy Chen（amy）"},
	}
	cases := []struct {
		name string
		text string
		more string
		want string
	}{
		{"DCE空白與emoji", "@星塵 貓貓 123 ✨ 走囉", `{"mentions":[{"type":"person","id":"1","name":"星塵 貓貓 123 ✨"}]}`, "  走囉"},
		{"資料包標記", "@某人 看 #頻道 @身分組", "", "  看    "},
		{"伺服器頻道", "去 #討論區 講", "", "去   講"},
		{"前後中文字不黏在一起", "對@Amy Chen說謝謝", "", "對 說謝謝"},
		{"Telegram帳號接中文", "@alice_123你好嗎", "", " 你好嗎"},
		{"電子郵件不動", "寄到 test@gmail.com 謝謝", "", "寄到 test@gmail.com 謝謝"},
		{"全體標註", "@everyone @所有人 集合", "", "    集合"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var m *chat.Msg
			if tc.more != "" {
				m = &chat.Msg{Text: tc.text, More: &chat.More{JSON: tc.more}}
			}
			got := chat.StripMentions(tc.text, m, c, nil)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestMentionDiscordDCE(t *testing.T) {
	dir := t.TempDir()
	type obj = map[string]any
	user := func(id, name, nick string) obj {
		return obj{"id": id, "name": name, "nickname": nick, "isBot": false, "roles": []any{}}
	}
	me := user("101", "me_user", "小測")
	target1 := user("102", "blue_whale", "藍鯨戰士")
	target2 := user("103", "star_cat", "星塵 貓貓 123 ✨")
	commonUser := user("104", "morning_user", "早安") // 常見詞當暱稱，不該誤擋正常說的「早安」
	shortUser := user("105", "one_char", "藍")       // 單字暱稱，不該誤擋「藍色海洋」
	other := user("106", "friend_a", "阿明")

	writeCh := func(chID, chName string, n int) {
		var ms []obj
		start := time.Date(2024, 2, 1, 20, 0, 0, 0, time.FixedZone("", 8*3600))
		for i := range n {
			t0 := start.Add(time.Duration(i) * 18 * time.Hour)
			// 自己頻繁標註中文暱稱（包含跨年份以便測試 Year.Words 和 Rising/Fading）
			txt := "@藍鯨戰士 @星塵 貓貓 123 ✨ 這個超級好玩欸 藍色海洋"
			if i%5 == 0 {
				txt = "@早安 @藍 早安！超級好玩 藍色海洋"
			}
			if i > n/2 {
				txt += " 宇宙好吃" // 後期才出現的正常詞
			}
			ms = append(ms, obj{
				"id":        fmt.Sprintf("%s-%d-m", chID, i),
				"type":      "Default",
				"timestamp": t0.Format(time.RFC3339),
				"content":   txt,
				"author":    me,
				"mentions":  []any{target1, target2, commonUser, shortUser},
			})
			ms = append(ms, obj{
				"id":        fmt.Sprintf("%s-%d-o", chID, i),
				"type":      "Default",
				"timestamp": t0.Add(time.Minute).Format(time.RFC3339),
				"content":   "@藍鯨戰士 收到喔",
				"author":    other,
				"mentions":  []any{target1},
			})
		}
		blob, _ := json.Marshal(obj{
			"guild":    obj{"id": "300000000000000001", "name": "測試公會"},
			"channel":  obj{"id": chID, "name": chName, "type": "GuildTextChat"},
			"messages": ms,
		})
		os.WriteFile(filepath.Join(dir, chID+".json"), blob, 0o644)
	}
	writeCh("200000000000000001", "大廳", 320)
	writeCh("200000000000000002", "閒聊", 80)

	// 確保每個對話都有足夠多輪乾淨的前後文（i-from >= 2），讓 Analyze 能產生足夠訓練對
	writeCleanDM := func(k int, name string, u obj) {
		var ms []obj
		start := time.Date(2024, 3, 1, 12, 0, 0, 0, time.FixedZone("", 8*3600))
		for i := range 160 {
			t0 := start.Add(time.Duration(i) * 24 * time.Hour)
			mine := "@藍鯨戰士 超級好玩 藍色海洋"
			if i%3 == 0 {
				mine = "@星塵 貓貓 123 ✨ 早安 藍色海洋"
			}
			ms = append(ms,
				obj{"id": fmt.Sprintf("dm%d-%d-0", k, i), "type": "Default", "timestamp": t0.Format(time.RFC3339), "content": "真的假的", "author": u},
				obj{"id": fmt.Sprintf("dm%d-%d-1", k, i), "type": "Default", "timestamp": t0.Add(time.Minute).Format(time.RFC3339), "content": "對啊超級好玩", "author": me},
				obj{"id": fmt.Sprintf("dm%d-%d-2", k, i), "type": "Default", "timestamp": t0.Add(2 * time.Minute).Format(time.RFC3339), "content": "讚喔", "author": u},
				obj{"id": fmt.Sprintf("dm%d-%d-3", k, i), "type": "Default", "timestamp": t0.Add(3 * time.Minute).Format(time.RFC3339), "content": "對啊藍色海洋", "author": me},
				obj{"id": fmt.Sprintf("dm%d-%d-4", k, i), "type": "Default", "timestamp": t0.Add(10 * time.Minute).Format(time.RFC3339), "content": "喔喔", "author": u},
				obj{"id": fmt.Sprintf("dm%d-%d-5", k, i), "type": "Default", "timestamp": t0.Add(11 * time.Minute).Format(time.RFC3339), "content": mine, "author": me, "mentions": []any{target1, target2}},
			)
		}
		blob, _ := json.Marshal(obj{
			"guild":    obj{"id": "0", "name": "Direct Messages"},
			"channel":  obj{"id": fmt.Sprintf("21000000000000000%d", k), "name": name, "type": "DirectTextChat"},
			"messages": ms,
		})
		os.WriteFile(filepath.Join(dir, fmt.Sprintf("dm%d.json", k)), blob, 0o644)
	}
	for k, name := range []string{"路人甲", "路人乙", "路人丙", "路人丁"} {
		writeCleanDM(k, name, user(fmt.Sprintf("20%d", k), fmt.Sprintf("p_%d", k), name))
	}

	// 同時測：直接讀入分析 與 經過 SQLite store 來回讀出再分析
	rawLib, err := chat.Load([]string{dir}, map[string]string{chat.DiscordSource: "小測（me_user）"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(filepath.Join(t.TempDir(), "dixi.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Put(rawLib, []string{dir}); err != nil {
		t.Fatal(err)
	}
	lib, err := db.Library(map[string]string{chat.DiscordSource: "小測（me_user）"}, chat.Mute{})
	if err != nil {
		t.Fatal(err)
	}

	res, err := tone.Analyze(lib, tone.Options{Years: tone.AllYears})
	if err != nil {
		t.Fatal(err)
	}
	spot := tone.SpotOf(lib, "discord:300000000000000001", "discord:300000000000000001/200000000000000001", res.Since)
	yr := tone.Review(lib, 2024, nil)
	ws := allWords(res, spot, yr)
	assertNoBadWords(t, ws, "藍鯨", "戰士", "星塵", "貓貓")

	// 正常高頻詞要進詞表，常見詞與單字暱稱沒有誤擋「早安」「藍色海洋」
	if !slices.ContainsFunc(res.Profile.Phrases, func(p tone.Phrase) bool {
		return strings.Contains(p.Word, "超級好玩") || strings.Contains(p.Word, "藍色海洋")
	}) {
		t.Errorf("正常高頻詞不該被擋掉：%v", res.Profile.Phrases)
	}
	if !slices.ContainsFunc(res.Stats.Openers, func(p tone.Phrase) bool { return p.Word == "早安" }) {
		t.Errorf("常見詞暱稱『早安』不該誤擋正常開頭詞：%v", res.Stats.Openers)
	}
	// 原文與搜尋維持原本
	found, err := tone.Hunt(lib, context.Background(), tone.Query{Text: "@藍鯨戰士"})
	if err != nil || len(found.Hits) == 0 {
		t.Errorf("原文搜尋應該找得到 @藍鯨戰士：%v", err)
	}
	if !slices.ContainsFunc(res.Dots, func(d tone.Dot) bool { return strings.Contains(d.Text, "@藍鯨戰士") }) {
		t.Error("Dot 原文應該保留 @藍鯨戰士")
	}
}

func TestMentionDiscordPackage(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "package")
	put := func(name string, v any) {
		p := filepath.Join(root, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		b, _ := json.Marshal(v)
		os.WriteFile(p, b, 0o644)
	}
	put("Account/user.json", map[string]any{"id": "100000000000000001", "username": "me_pack", "global_name": "小測"})
	put("Messages/index.json", map[string]string{
		"200000000000000001": "大廳 in 測試公會",
		"200000000000000002": "雜談 in 測試公會",
		"200000000000000003": "Direct Message with 甲",
		"200000000000000004": "Direct Message with 乙",
	})
	makeRows := func(n int, text string) []map[string]any {
		start := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
		var rows []map[string]any
		for i := range n {
			at := start.Add(time.Duration(i) * 12 * time.Hour)
			id := fmt.Sprint(uint64(at.UnixMilli()-1420070400000)<<22 | uint64(i))
			rows = append(rows, map[string]any{"ID": json.Number(id), "Timestamp": at.Format("2006-01-02 15:04:05"), "Contents": text, "Attachments": ""})
		}
		return rows
	}
	put("Messages/c200000000000000001/channel.json", map[string]any{"id": "200000000000000001", "type": "GUILD_TEXT", "guild": map[string]any{"id": "300000000000000001", "name": "測試公會"}})
	put("Messages/c200000000000000001/messages.json", makeRows(120, "<@100000000000000099> <@&100000000000000088> <#200000000000000002> 咖啡好喝"))
	put("Messages/c200000000000000002/channel.json", map[string]any{"id": "200000000000000002", "type": "GUILD_TEXT", "guild": map[string]any{"id": "300000000000000001", "name": "測試公會"}})
	put("Messages/c200000000000000002/messages.json", makeRows(80, "紅茶不錯"))
	put("Messages/c200000000000000003/channel.json", map[string]any{"id": "200000000000000003", "type": "DM", "recipients": []string{"100000000000000001", "100000000000000011"}})
	put("Messages/c200000000000000003/messages.json", makeRows(80, "<@100000000000000011> 咖啡好喝"))
	put("Messages/c200000000000000004/channel.json", map[string]any{"id": "200000000000000004", "type": "DM", "recipients": []string{"100000000000000001", "100000000000000012"}})
	put("Messages/c200000000000000004/messages.json", makeRows(80, "<@100000000000000012> 咖啡好喝"))

	// 再補一組雙向對話讓 Analyze 產出完整的 Profile 與 Result
	igDir := t.TempDir()
	var igMsgs []map[string]any
	for i := range 80 {
		t0 := int64(1735689600000) + int64(i)*8*3600e3
		igMsgs = append(igMsgs,
			map[string]any{"sender_name": "對方甲", "timestamp_ms": t0, "content": "哈囉"},
			map[string]any{"sender_name": "小測", "timestamp_ms": t0 + 10e3, "content": "咖啡好喝"},
			map[string]any{"sender_name": "對方甲", "timestamp_ms": t0 + 20e3, "content": "真的嗎"},
			map[string]any{"sender_name": "小測", "timestamp_ms": t0 + 30e3, "content": "超讚的"},
		)
	}
	b, _ := json.Marshal(map[string]any{"title": "對方甲", "participants": []map[string]string{{"name": "對方甲"}, {"name": "小測"}}, "messages": igMsgs})
	os.MkdirAll(filepath.Join(igDir, "instagram", "inbox", "a"), 0o755)
	os.WriteFile(filepath.Join(igDir, "instagram", "inbox", "a", "message_1.json"), b, 0o644)

	lib, err := chat.Load([]string{root, igDir}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := tone.Analyze(lib, tone.Options{Years: tone.AllYears})
	if err != nil {
		t.Fatal(err)
	}
	spot := tone.SpotOf(lib, "discord:300000000000000001", "discord:300000000000000001/200000000000000001", res.Since)
	ws := allWords(res, spot, nil)
	assertNoBadWords(t, ws, "某人", "身分組", "頻道")
	if !slices.ContainsFunc(res.Profile.Phrases, func(p tone.Phrase) bool { return strings.Contains(p.Word, "咖啡好喝") }) {
		t.Errorf("正常詞『咖啡好喝』應該保留：%v", res.Profile.Phrases)
	}
	if found, err := tone.Hunt(lib, context.Background(), tone.Query{Text: "@某人"}); err != nil || len(found.Hits) == 0 {
		t.Errorf("原文搜尋應該找得到 @某人：%v", err)
	}
}

func TestMentionLineGroup(t *testing.T) {
	dir := t.TempDir()
	var sb strings.Builder
	sb.WriteString("[LINE] 虛構群組的聊天記錄\n儲存日期：2026/1/10 上午9:00\n\n")
	start := time.Date(2025, 3, 1, 10, 0, 0, 0, time.Local)
	weekdays := []string{"日", "一", "二", "三", "四", "五", "六"}
	for i := range 90 {
		d := start.Add(time.Duration(i) * 24 * time.Hour)
		sb.WriteString(fmt.Sprintf("%s（週%s）\n", d.Format("2006/1/2"), weekdays[d.Weekday()]))
		sb.WriteString("10:00\t路人戊\t在嗎\n")
		sb.WriteString("10:01\t小測\t在喔\n")
		sb.WriteString("10:02\t路人戊\t打球嗎\n")
		sb.WriteString("10:03\t小測\t明天打羽球見\n")
		sb.WriteString("10:15\t小測\t@大明 99 🌟 @白雲朵朵 明天打羽球\n")
		sb.WriteString("10:16\t大明 99 🌟\t@小測 好喔\n")
	}
	os.WriteFile(filepath.Join(dir, "[LINE] 虛構群組的聊天.txt"), []byte(sb.String()), 0o644)

	lib, err := chat.Load([]string{dir}, map[string]string{chat.LineSource: "小測"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := tone.Analyze(lib, tone.Options{Years: tone.AllYears})
	if err != nil {
		t.Fatal(err)
	}
	ws := allWords(res, nil, nil)
	assertNoBadWords(t, ws, "大明", "白雲", "朵朵")
	if !slices.ContainsFunc(res.Profile.Phrases, func(p tone.Phrase) bool {
		return strings.Contains(p.Word, "明天打羽") || strings.Contains(p.Word, "打羽球")
	}) {
		t.Errorf("正常詞應該保留：%v", res.Profile.Phrases)
	}
	if found, err := tone.Hunt(lib, context.Background(), tone.Query{Text: "@大明 99 🌟"}); err != nil || len(found.Hits) == 0 {
		t.Errorf("LINE 原文應保留 @大明 99 🌟：%v", err)
	}
}

func TestMentionMessengerAndIG(t *testing.T) {
	dir := t.TempDir()
	enc := func(s string) string {
		var b strings.Builder
		for _, c := range []byte(s) {
			b.WriteRune(rune(c))
		}
		return b.String()
	}
	// 1. 一般 Messenger 群組（含結構化 mentions 欄位與純文字 @名字）
	fbDir := filepath.Join(dir, "facebook", "messages", "inbox", "grp1")
	os.MkdirAll(fbDir, 0o755)
	var fbMsgs []map[string]any
	base := int64(1735689600000)
	for i := range 90 {
		t0 := base + int64(i)*8*3600e3
		fbMsgs = append(fbMsgs,
			map[string]any{"sender_name": enc("隊友乙"), "timestamp_ms": t0, "content": enc("肚子餓了")},
			map[string]any{"sender_name": enc("小測"), "timestamp_ms": t0 + 2e3, "content": enc("走啊")},
			map[string]any{"sender_name": enc("隊友乙"), "timestamp_ms": t0 + 4e3, "content": enc("吃什麼")},
			map[string]any{"sender_name": enc("小測"), "timestamp_ms": t0 + 6e3, "content": enc("吃拉麵")},
			map[string]any{"sender_name": enc("小測"), "timestamp_ms": t0 + 600e3, "content": enc("@阿花 123 🌸 @沒說過話的人 我們去吃拉麵")},
			map[string]any{"sender_name": enc("阿花 123 🌸"), "timestamp_ms": t0 + 610e3, "content": enc("好啊")},
			map[string]any{"sender_name": enc("小測"), "timestamp_ms": t0 + 620e3, "content": enc("@特別標註者 好吃"), "mentions": []any{map[string]any{"name": enc("特別標註者")}}},
		)
	}
	fbBlob, _ := json.Marshal(map[string]any{
		"title":        enc("吃貨團"),
		"participants": []map[string]string{{"name": enc("阿花 123 🌸")}, {"name": enc("隊友乙")}, {"name": enc("小測")}},
		"messages":     fbMsgs,
	})
	os.WriteFile(filepath.Join(fbDir, "message_1.json"), fbBlob, 0o644)

	// 2. Messenger 加密聊天群組（messages.zip 格式）
	sealedDir := filepath.Join(dir, "messenger-sealed")
	os.MkdirAll(sealedDir, 0o755)
	var sMsgs []map[string]any
	for i := range 90 {
		t0 := base + int64(i)*8*3600e3 + 500
		sMsgs = append(sMsgs,
			map[string]any{"senderName": "加密丙", "timestamp": t0, "text": "走吧", "type": "text", "isUnsent": false, "media": []any{}, "reactions": []any{}},
			map[string]any{"senderName": "小測", "timestamp": t0 + 2e3, "text": "好啊", "type": "text", "isUnsent": false, "media": []any{}, "reactions": []any{}},
			map[string]any{"senderName": "加密丙", "timestamp": t0 + 4e3, "text": "吃什麼", "type": "text", "isUnsent": false, "media": []any{}, "reactions": []any{}},
			map[string]any{"senderName": "小測", "timestamp": t0 + 6e3, "text": "快來吃拉麵", "type": "text", "isUnsent": false, "media": []any{}, "reactions": []any{}},
			map[string]any{"senderName": "小測", "timestamp": t0 + 600e3, "text": "@秘密小熊 🐻 一起去吃拉麵", "type": "text", "isUnsent": false, "media": []any{}, "reactions": []any{}},
			map[string]any{"senderName": "秘密小熊 🐻", "timestamp": t0 + 610e3, "text": "衝呀", "type": "text", "isUnsent": false, "media": []any{}, "reactions": []any{}},
		)
	}
	sBlob, _ := json.Marshal(map[string]any{"threadName": "加密小隊_1", "participants": []string{"秘密小熊 🐻", "加密丙", "小測"}, "messages": sMsgs})
	os.WriteFile(filepath.Join(sealedDir, "sealed_1.json"), sBlob, 0o644)

	// 3. IG 群組
	igDir := filepath.Join(dir, "instagram", "messages", "inbox", "iggrp")
	os.MkdirAll(igDir, 0o755)
	var igMsgs []map[string]any
	for i := range 90 {
		t0 := base + int64(i)*8*3600e3 + 900
		igMsgs = append(igMsgs,
			map[string]any{"sender_name": enc("攝影乙"), "timestamp_ms": t0, "content": enc("算我一個")},
			map[string]any{"sender_name": enc("小測"), "timestamp_ms": t0 + 2e3, "content": enc("好喔")},
			map[string]any{"sender_name": enc("攝影乙"), "timestamp_ms": t0 + 4e3, "content": enc("幾點")},
			map[string]any{"sender_name": enc("小測"), "timestamp_ms": t0 + 6e3, "content": enc("吃拉麵去")},
			map[string]any{"sender_name": enc("小測"), "timestamp_ms": t0 + 600e3, "content": enc("@攝影師阿哲 吃拉麵嗎")},
			map[string]any{"sender_name": enc("攝影師阿哲"), "timestamp_ms": t0 + 610e3, "content": enc("好喔")},
		)
	}
	igBlob, _ := json.Marshal(map[string]any{
		"title":        enc("攝影小隊"),
		"participants": []map[string]string{{"name": enc("攝影師阿哲")}, {"name": enc("攝影乙")}, {"name": enc("小測")}},
		"messages":     igMsgs,
	})
	os.WriteFile(filepath.Join(igDir, "message_1.json"), igBlob, 0o644)

	lib, err := chat.Load([]string{dir}, map[string]string{chat.SealedSource: "小測"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := tone.Analyze(lib, tone.Options{Years: tone.AllYears})
	if err != nil {
		t.Fatal(err)
	}
	ws := allWords(res, nil, nil)
	assertNoBadWords(t, ws, "阿花", "沒說過", "特別標註", "秘密小熊", "攝影師阿哲")
	if !slices.ContainsFunc(res.Profile.Phrases, func(p tone.Phrase) bool { return strings.Contains(p.Word, "吃拉麵") }) {
		t.Errorf("正常詞『吃拉麵』應保留：%v", res.Profile.Phrases)
	}
}

func TestMentionTelegramChatLab(t *testing.T) {
	dir := t.TempDir()
	var sb strings.Builder
	sb.WriteString(`{"_type":"header","chatlab":{"version":"0.0.2","exportedAt":1740000000},"meta":{"name":"電報測試群","platform":"telegram","type":"group","groupId":"tg_999","ownerId":"u_me"}}` + "\n")
	sb.WriteString(`{"_type":"member","platformId":"u_me","accountName":"小測"}` + "\n")
	sb.WriteString(`{"_type":"member","platformId":"u_tg1","accountName":"電報藍鯨","groupNickname":"電報藍鯨"}` + "\n")
	sb.WriteString(`{"_type":"member","platformId":"u_tg2","accountName":"路人甲"}` + "\n")
	ts := int64(1740000000)
	for i := range 90 {
		t0 := ts + int64(i)*8*3600
		fmt.Fprintf(&sb, `{"_type":"message","sender":"u_tg2","accountName":"路人甲","timestamp":%d,"type":0,"content":"真假"}`+"\n", t0)
		fmt.Fprintf(&sb, `{"_type":"message","sender":"u_me","accountName":"小測","timestamp":%d,"type":0,"content":"走啊"}`+"\n", t0+5)
		fmt.Fprintf(&sb, `{"_type":"message","sender":"u_tg2","accountName":"路人甲","timestamp":%d,"type":0,"content":"好喔"}`+"\n", t0+10)
		fmt.Fprintf(&sb, `{"_type":"message","sender":"u_me","accountName":"小測","timestamp":%d,"type":0,"content":"火鍋超好吃"}`+"\n", t0+15)
		fmt.Fprintf(&sb, `{"_type":"message","sender":"u_me","accountName":"小測","timestamp":%d,"type":0,"content":"@電報藍鯨 @tg_user_99火鍋超好吃"}`+"\n", t0+400)
		fmt.Fprintf(&sb, `{"_type":"message","sender":"u_tg1","accountName":"電報藍鯨","timestamp":%d,"type":0,"content":"對呀"}`+"\n", t0+410)
	}
	os.WriteFile(filepath.Join(dir, "chatlab_tg.jsonl"), []byte(sb.String()), 0o644)

	lib, err := chat.Load([]string{filepath.Join(dir, "chatlab_tg.jsonl")}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := tone.Analyze(lib, tone.Options{Years: tone.AllYears})
	if err != nil {
		t.Fatal(err)
	}
	ws := allWords(res, nil, nil)
	assertNoBadWords(t, ws, "電報藍鯨", "電報", "藍鯨")
	if !slices.ContainsFunc(res.Profile.Phrases, func(p tone.Phrase) bool { return strings.Contains(p.Word, "火鍋") }) {
		t.Errorf("緊接在 @username 後面的正常詞『火鍋超好吃』應保留：%v", res.Profile.Phrases)
	}
}

func TestMentionTelegramDixiChatAndAIWords(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "chats"), 0o755)
	os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(`{"format":"dixi-chat","version":"1.0","chats":[{"id":"c1","platform":"telegram","kind":"direct","name":"結構藍鯨","members":[{"person":"u_me"},{"person":"u_1"}],"me":["u_me"],"file":"chats/c1.jsonl"}]}`), 0o644)
	os.WriteFile(filepath.Join(dir, "people.jsonl"), []byte(`{"id":"u_me","platform":"telegram","name":"小測"}`+"\n"+`{"id":"u_1","platform":"telegram","name":"結構藍鯨","ids":[{"type":"username","value":"tg_acc_01"}]}`+"\n"), 0o644)

	var sb strings.Builder
	ts := time.Date(2025, 3, 1, 10, 1, 0, 0, time.UTC)
	for i := range 90 {
		t0 := ts.Add(time.Duration(i) * 8 * time.Hour)
		fmt.Fprintf(&sb, `{"id":"o%da","time":%q,"from":"u_1","out":false,"text":"吃什麼"}`+"\n", i, t0.Format(time.RFC3339))
		fmt.Fprintf(&sb, `{"id":"m%da","time":%q,"from":"u_me","out":true,"text":"珍珠奶茶讚"}`+"\n", i, t0.Add(15*time.Second).Format(time.RFC3339))
		fmt.Fprintf(&sb, `{"id":"o%db","time":%q,"from":"u_1","out":false,"text":"真的嗎"}`+"\n", i, t0.Add(30*time.Second).Format(time.RFC3339))
		fmt.Fprintf(&sb, `{"id":"m%dc","time":%q,"from":"u_me","out":true,"text":"對呀很讚"}`+"\n", i, t0.Add(45*time.Second).Format(time.RFC3339))
		fmt.Fprintf(&sb, `{"id":"m%db","time":%q,"from":"u_me","out":true,"text":"@結構藍鯨 @tg_acc_01 珍珠奶茶好好喝","mentions":[{"type":"person","id":"u_1","name":"結構藍鯨"}]}`+"\n", i, t0.Add(10*time.Minute).Format(time.RFC3339))
	}
	os.WriteFile(filepath.Join(dir, "chats", "c1.jsonl"), []byte(sb.String()), 0o644)

	lib, err := chat.Load([]string{dir}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := tone.Analyze(lib, tone.Options{Years: tone.AllYears})
	if err != nil {
		t.Fatal(err)
	}
	ws := allWords(res, nil, nil)
	assertNoBadWords(t, ws, "結構藍鯨", "結構", "藍鯨")
	if !slices.ContainsFunc(res.Profile.Phrases, func(x tone.Phrase) bool { return strings.Contains(x.Word, "珍珠奶茶") }) {
		t.Errorf("正常詞『珍珠奶茶』應保留：%v", res.Profile.Phrases)
	}

	// AI 用字比對 Catch：被標註過的名字不該被抓成 AI 腔
	var qs []tone.Pair
	ans := map[string][]string{}
	for _, id := range []string{"q1", "q2", "q3", "q4"} {
		qs = append(qs, tone.Pair{ID: id, Context: []tone.Turn{{Msgs: []string{"明天要幹嘛"}}}})
		ans[id] = []string{"結構藍鯨 真的太棒了呢"}
	}
	caught := tone.Catch(lib, nil, nil, qs, ans)
	for _, w := range caught {
		if strings.Contains(w.Word, "藍鯨") || strings.Contains(w.Word, "結構") {
			t.Errorf("被標註過的名字不該進 AI 腔清單：%q", w.Word)
		}
	}
}
