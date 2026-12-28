package tone_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

func TestMediaIngestAllSources(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, content string) string {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	// 1. Facebook / Instagram (Meta)
	fb := write("facebook/messages/inbox/a_1/message_1.json", `{
		"title": "小花",
		"participants": [{"name": "小花"}, {"name": "我本人"}],
		"messages": [
			{"sender_name": "我本人", "timestamp_ms": 1735689600000, "photos": [{"uri": "a.jpg"}]},
			{"sender_name": "我本人", "timestamp_ms": 1735689610000, "videos": [{"uri": "b.mp4"}]},
			{"sender_name": "我本人", "timestamp_ms": 1735689620000, "audio_files": [{"uri": "c.aac"}]},
			{"sender_name": "我本人", "timestamp_ms": 1735689630000, "gifs": [{"uri": "d.gif"}]},
			{"sender_name": "我本人", "timestamp_ms": 1735689640000, "sticker": {"uri": "stickers_used/369239263222822.png"}},
			{"sender_name": "我本人", "timestamp_ms": 1735689650000, "files": [{"uri": "e.pdf"}]},
			{"sender_name": "我本人", "timestamp_ms": 1735689660000, "share": {"link": "https://example.com"}},
			{"sender_name": "我本人", "timestamp_ms": 1735689670000, "call_duration": 15}
		]
	}`)

	// 2. Messenger 加密聊天 (Sealed)
	sealed := write("sealed/messages_1.json", `{
		"threadName": "阿明_1",
		"participants": ["阿明", "我本人"],
		"messages": [
			{"senderName": "我本人", "timestamp": 1735689700000, "text": "", "type": "media", "media": [{"uri": "./media/1.jpg"}]},
			{"senderName": "我本人", "timestamp": 1735689710000, "text": "", "type": "media", "media": [{"uri": "./media/2.mp4"}]},
			{"senderName": "我本人", "timestamp": 1735689720000, "text": "", "type": "media", "media": [{"uri": "./media/3.m4a"}]},
			{"senderName": "我本人", "timestamp": 1735689730000, "text": "", "type": "media", "media": [{"uri": "Failed to download media"}]}
		]
	}`)

	// 3. Discord (DCE)
	dc := write("discord/dm.json", `{
		"guild": {"id": "0", "name": "Direct Messages"},
		"channel": {"id": "99", "type": "DirectTextChat", "name": "阿強"},
		"messages": [
			{"id": "1", "type": "Default", "timestamp": "2025-01-01T12:00:00Z", "content": "", "author": {"id": "u1", "name": "me", "isBot": false}, "attachments": [{"id": "a1", "fileName": "pic.png"}], "stickers": []},
			{"id": "2", "type": "Default", "timestamp": "2025-01-01T12:01:00Z", "content": "", "author": {"id": "u1", "name": "me", "isBot": false}, "attachments": [{"id": "a2", "fileName": "clip.mov"}], "stickers": []},
			{"id": "3", "type": "Default", "timestamp": "2025-01-01T12:02:00Z", "content": "", "author": {"id": "u1", "name": "me", "isBot": false}, "attachments": [{"id": "a3", "fileName": "doc.pdf"}], "stickers": []},
			{"id": "4", "type": "Default", "timestamp": "2025-01-01T12:03:00Z", "content": "", "author": {"id": "u1", "name": "me", "isBot": false}, "attachments": [{"id": "a4", "fileName": "anim.gif"}], "stickers": []},
			{"id": "5", "type": "Default", "timestamp": "2025-01-01T12:04:00Z", "content": "", "author": {"id": "u1", "name": "me", "isBot": false}, "attachments": [], "stickers": [{"id": "s1", "name": "貓咪點頭"}]}
		]
	}`)

	// 4. LINE
	line := write("line/[LINE] 與小華的聊天記錄.txt", "\ufeff[LINE] 與小華的聊天記錄\n儲存日期：2026/1/3\n\n2025/1/1（週三）\n10:00\t我本人\t[照片]\n10:01\t我本人\t[影片]\n10:02\t我本人\t[貼圖]\n10:03\t我本人\t[語音訊息]\n")

	// 5. dixi-chat JSONL
	dcJSONL := write("dixichat/chat.jsonl", `{"id":"1","time":"2025-01-01T00:00:00Z","from":"a","text":"[影片]","parts":[{"type":"video"}]}
{"id":"2","time":"2025-01-01T00:01:00Z","from":"a","text":"[貼圖]","parts":[{"type":"sticker","name":"狐狸揮手","id":"fox1"}]}
`)

	// 6. ChatLab JSONL
	clJSONL := write("chatlab/chat.jsonl", `{"_type":"header","chatlab":{"version":"0.0.2","exportedAt":1735689600},"meta":{"name":"群","platform":"qq","type":"group","groupId":"123"}}
{"_type":"member","platformId":"1","accountName":"甲"}
{"_type":"message","sender":"1","accountName":"甲","timestamp":1735689600,"type":3,"content":"[影片]"}
{"_type":"message","sender":"1","accountName":"甲","timestamp":1735689610,"type":5,"content":"[貼圖]"}
`)

	check := func(p string, want []chat.Pic) {
		t.Helper()
		lib, err := chat.Read([]string{p}, nil)
		if err != nil {
			t.Fatalf("%s：%v", p, err)
		}
		ms := lib.Convs[0].Msgs
		if len(ms) != len(want) {
			t.Fatalf("%s：讀到 %d 則，應該是 %d", p, len(ms), len(want))
		}
		for i, w := range want {
			if ms[i].Pic != w {
				t.Errorf("%s 第 %d 則 Pic=%v，應該是 %v", p, i, ms[i].Pic, w)
			}
		}
	}

	check(fb, []chat.Pic{chat.Photo, chat.Video, chat.Audio, chat.Gif, chat.Sticker, chat.File, chat.Link, chat.Call})
	check(sealed, []chat.Pic{chat.Photo, chat.Video, chat.Audio, chat.NoPic})
	check(dc, []chat.Pic{chat.Photo, chat.Video, chat.File, chat.Gif, chat.Sticker})
	check(line, []chat.Pic{chat.Photo, chat.Video, chat.Sticker, chat.Audio})
	check(dcJSONL, []chat.Pic{chat.Video, chat.Sticker})
	check(clJSONL, []chat.Pic{chat.Video, chat.Sticker})

	// 貼圖編號／名稱
	if lib, err := chat.Read([]string{fb}, nil); err != nil || lib.Convs[0].Msgs[4].Sticker != "369239263222822" {
		t.Errorf("FB 貼圖編號：%v %+v", err, lib.Convs[0].Msgs[4])
	}
	if lib, err := chat.Read([]string{dc}, nil); err != nil || lib.Convs[0].Msgs[4].Sticker != "貓咪點頭" {
		t.Errorf("Discord 貼圖名稱：%v %+v", err, lib.Convs[0].Msgs[4])
	}
	if lib, err := chat.Read([]string{dcJSONL}, nil); err != nil || lib.Convs[0].Msgs[1].Sticker != "狐狸揮手" {
		t.Errorf("dixi-chat 貼圖名稱：%v %+v", err, lib.Convs[0].Msgs[1])
	}
}

func TestMediaStatsAndDropped(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteFixture(dir); err != nil {
		t.Fatal(err)
	}
	if err := tonetest.WriteDiscord(dir); err != nil {
		t.Fatal(err)
	}
	lib, err := chat.Load([]string{filepath.Join(dir, "instagram-test"), filepath.Join(dir, "discord")}, map[string]string{"discord": "小測（tester_01）"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := tone.Analyze(lib, tone.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Dropped.Media == 0 {
		t.Fatal("應該有因為非文字排除的對話")
	}
	sum := 0
	for _, n := range r.Dropped.MediaBy {
		sum += n
	}
	if sum != r.Dropped.Media {
		t.Errorf("MediaBy 總和 %d 與 Dropped.Media %d 不符", sum, r.Dropped.Media)
	}
	if len(r.Dropped.MediaCounts()) == 0 {
		t.Error("MediaCounts 不該是空的")
	}
	st := r.Stats
	if st.NonText.Me == 0 || len(st.NonText.Items) < 3 {
		t.Fatalf("NonText 統計太少：%+v", st.NonText)
	}
	if len(st.NonText.Stickers) == 0 || st.NonText.Stickers[0].Word != "貓咪點頭" {
		t.Errorf("最常用貼圖不對：%v", st.NonText.Stickers)
	}
	// 確認影片與照片各自成一類
	hasPhoto, hasVideo := false, false
	for _, it := range st.NonText.Items {
		if it.Kind == chat.Photo && it.Me > 0 {
			hasPhoto = true
		}
		if it.Kind == chat.Video && it.Me > 0 {
			hasVideo = true
		}
	}
	if !hasPhoto || !hasVideo {
		t.Errorf("照片與影片沒有分開：%+v", st.NonText.Items)
	}
}

func TestYearMedia(t *testing.T) {
	base := time.Date(2025, 2, 1, 12, 0, 0, 0, time.Local).UnixMilli()
	c := &chat.Conv{
		ID: "facebook:a", Source: "facebook", Title: "小滿", People: []string{"小滿", "我"},
		Msgs: []chat.Msg{
			{Who: "小滿", T: base, Text: "早"},
			{Who: "我", T: base + 60e3, Text: "早安"},
			{Who: "我", T: base + 120e3, Kind: chat.Media, Pic: chat.Photo},
			{Who: "我", T: base + 121e3, Kind: chat.Media, Pic: chat.Sticker, Sticker: "369239263222822"},
			{Who: "我", T: base + 122e3, Kind: chat.Media, Pic: chat.Sticker, Sticker: "369239263222822"},
			{Who: "我", T: base + 123e3, Kind: chat.Media, Pic: chat.Video},
			{Who: "我", T: base + 124e3, Kind: chat.Media, Pic: chat.Audio},
			{Who: "我", T: base + 125e3, Kind: chat.Media, Pic: chat.Call}, // 通話不算
		},
	}
	lib := &chat.Library{Convs: []*chat.Conv{c}}
	lib.Settle(map[string]string{"facebook": "我"})
	y := tone.Review(lib, 2025, nil)
	if y.Mine != 1 || y.Media.Total != 5 || y.Media.All != 6 {
		t.Fatalf("年度媒體總數不對：%+v", y.Media)
	}
	if y.Media.By[chat.Photo] != 1 || y.Media.By[chat.Sticker] != 2 || y.Media.By[chat.Video] != 1 || y.Media.By[chat.Audio] != 1 {
		t.Errorf("各類不對：%v", y.Media.By)
	}
	if len(y.Media.Stickers) != 1 || y.Media.Stickers[0].Word != "369239263222822" || y.Media.Stickers[0].N != 2 {
		t.Errorf("年度貼圖排行：%v", y.Media.Stickers)
	}
}
