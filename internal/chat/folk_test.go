package chat_test

import (
	"cmp"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/chatfile"
	"dixi/internal/tonetest"
)

const (
	dMe = "100000000000000001"
	dA  = "100000000000000002"
	dB  = "100000000000000003"
)

func day(d int) time.Time { return time.Date(2025, 9, d, 12, 0, 0, 0, time.UTC) }

func byID(lib *chat.Library, id string) *chat.Conv {
	for _, c := range lib.Convs {
		if c.ID == id {
			return c
		}
	}
	return nil
}

// Discord 私訊：一對一要當成一個人，編號、回覆、附件都要讀到。
func TestDirect(t *testing.T) {
	d := t.TempDir()
	if err := tonetest.WriteDirect(d, day(1), nil, 0, false); err != nil {
		t.Fatal(err)
	}
	lib, err := chat.Load([]string{d}, map[string]string{"discord": "小測（tester_01）"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	one, three, hall := byID(lib, "discord-dm:200000000000000001"), byID(lib, "discord-dm:200000000000000002"), byID(lib, "discord:300000000000000001/200000000000000003")
	if one == nil || three == nil || hall == nil || len(lib.Convs) != 3 {
		t.Fatal("私訊和頻道沒有分對")
	}
	if one.Room() || one.Title != "阿藍" || one.Form() != chat.KindDirect || one.Parent != "" || len(one.People) != 2 {
		t.Errorf("一對一：%v %q %q %q %v", one.Room(), one.Title, one.Form(), one.Parent, one.People)
	}
	if !three.Group || three.Server() || three.Form() != chat.KindGroup || len(three.People) != 3 {
		t.Errorf("三個人的私訊：%v %q %v", three.Group, three.Form(), three.People)
	}
	if !hall.Server() || hall.Form() != chat.KindChannel || hall.Parent != "discord:300000000000000001/400000000000000001" {
		t.Errorf("頻道：%q %q", hall.Form(), hall.Parent)
	}
	ms := one.Msgs
	if len(ms) != 60 || ms[0].More.ID == "" || ms[0].More.By != dA || !ms[1].Me || ms[0].Me {
		t.Fatalf("一對一 %d 則，第一則 %+v", len(ms), ms[0].More)
	}
	if ms[3].More.Reply != ms[2].More.ID {
		t.Errorf("回覆哪一則：%q，應該是 %q", ms[3].More.Reply, ms[2].More.ID)
	}
	if ms[21].Kind != chat.System {
		t.Error("通話不是人打的字")
	}
	all := ""
	for _, m := range ms {
		all += m.More.JSON
	}
	for _, w := range []string{`"name":"cat.png"`, `"size":12345`, `"emoji":"👍"`, `"by":["` + dMe + `"]`, `"mentions":[{"id":"` + dA + `"`} {
		if !strings.Contains(all, w) {
			t.Errorf("沒有留下 %s", w)
		}
	}
	if strings.Contains(all, "someone") {
		t.Error("電腦上的位置不可以留著")
	}
}

// 有編號就用編號認人：改名還是同一個人，同名也不會混在一起。
func TestFolk(t *testing.T) {
	old, now := t.TempDir(), t.TempDir()
	if err := tonetest.WriteDirect(old, day(1), nil, 0, false); err != nil {
		t.Fatal(err)
	}
	if err := tonetest.WriteDirect(now, day(20), tonetest.Nicks{dA: "大藍", dMe: "測試員"}, 4, true); err != nil {
		t.Fatal(err)
	}
	for name, paths := range map[string][]string{"先舊後新": {old, now}, "先新後舊": {now, old}} {
		lib, err := chat.Load(paths, map[string]string{"discord": "小測（tester_01）"}, nil) // 選的是舊名字
		if err != nil {
			t.Fatal(name, err)
		}
		if lib.Me["discord"] != "測試員（tester_01）" || lib.Folk.ID("discord", lib.Me["discord"]) != dMe {
			t.Errorf("%s：你變成 %q", name, lib.Me["discord"])
		}
		c := byID(lib, "discord-dm:200000000000000001")
		if len(c.Msgs) != 64 || c.Room() || c.Msgs[0].Text != "第 0 句話，改過" {
			t.Errorf("%s：%d 則，%v，%q", name, len(c.Msgs), c.People, c.Msgs[0].Text)
		}
		three := byID(lib, "discord-dm:200000000000000002")
		who := map[string]int{}
		for _, m := range three.Msgs {
			who[m.Who]++
		}
		if len(who) != 3 || len(three.People) != 3 {
			t.Errorf("%s：三個人變成 %d 個、名單 %d 個", name, len(who), len(three.People))
		}
	}

	// 只有名字的平台給了編號之後，兩個小明要分得出來
	f := &chat.Folk{}
	f.Add(chat.Account{Source: "x", ID: "1", Name: "小明", Seen: 1})
	f.Add(chat.Account{Source: "x", ID: "2", Name: "小明", Seen: 1})
	f.Add(chat.Account{Source: "y", ID: "1", Name: "小明", Seen: 1})
	if f.Name("x", "1") != "小明" || f.Name("x", "2") != "小明（2）" || f.Name("y", "1") != "小明" {
		t.Error(f.Name("x", "1"), f.Name("x", "2"), f.Name("y", "1"))
	}
	f.Add(chat.Account{Source: "x", ID: "2", Name: "明仔", Seen: 5})
	f.Add(chat.Account{Source: "x", ID: "2", Name: "小明", Seen: 2}) // 比較舊的檔案後來才讀到
	if f.Name("x", "2") != "明仔" || f.Now("x", "沒看過") != "沒看過" || (*chat.Folk)(nil).Now("x", "小明") != "小明" {
		t.Error("改名：", f.Name("x", "2"))
	}
}

// 每個平台都要有名稱、檔名和來源，留下來的其他資料都是看得懂的 JSON。
func TestPlatforms(t *testing.T) {
	d := t.TempDir()
	for _, f := range []func(string) error{tonetest.WriteFixture, tonetest.WriteSealed, tonetest.WriteDiscord, tonetest.WriteLine, tonetest.WriteGroups,
		func(d string) error { return tonetest.WriteDirect(d, day(1), nil, 0, true) }} {
		if err := f(d); err != nil {
			t.Fatal(err)
		}
	}
	lib, err := chat.Load([]string{d}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, c := range lib.Convs {
		seen[chat.AppName(c.Source)] = true
		var saved chatfile.Chat
		if err := jsonv2.Unmarshal([]byte(cmp.Or(c.JSON, "{}")), &saved); err != nil || len(saved.Unknown) > 0 {
			t.Fatalf("不是 dixi-chat 的寫法：%s %v", c.JSON, err)
		}
		if (c.Source == chat.LineSource) != (c.Precision == chat.Minute) {
			t.Errorf("%s 的時間準到 %q", c.Source, c.Precision)
		}
		for _, m := range c.Msgs {
			if x := m.More; x != nil && x.JSON != "" && !json.Valid([]byte(x.JSON)) {
				t.Fatalf("不是 JSON：%s", x.JSON)
			}
			if x := m.More; x != nil && x.JSON != "" {
				var got chatfile.Message
				if err := jsonv2.Unmarshal([]byte(x.JSON), &got); err != nil || len(got.Unknown) > 0 {
					t.Fatalf("不是 dixi-chat 的寫法：%s %v", x.JSON, err)
				}
			}
		}
	}
	for _, a := range lib.Folk.List() {
		var p chatfile.Person
		if err := jsonv2.Unmarshal([]byte(a.JSON), &p); err != nil || len(p.Unknown) > 0 {
			t.Fatalf("不是 dixi-chat 的寫法：%s %v", a.JSON, err)
		}
	}
	var names []string
	for _, x := range chat.Apps() {
		names = append(names, x.Name)
		if !seen[x.Name] {
			t.Errorf("沒有讀到 %s", x.Name)
		}
	}
	if !slices.Equal(names, []string{"Instagram", "Messenger", "LINE", "Discord"}) {
		t.Error(names)
	}
	if s := chat.ErrNoChats.Error(); s != "這裡面找不到 Instagram、Messenger、LINE 或 Discord 的聊天紀錄。Instagram 和 Messenger 匯出時，格式要選 JSON，不是 HTML。" {
		t.Error(s)
	}
	for f, want := range map[string]string{"instagram-abc.zip": "instagram", "facebook-x": "messenger", "messages.zip": "messenger", "discord": "discord", "discord-chat.zip": "discord",
		"[LINE]與小華的聊天.txt": "line", "照片.zip": ""} {
		if got := chat.AppOf(filepath.Join("C:", "Downloads", f)); got != want {
			t.Errorf("%s 認成 %q", f, got)
		}
	}
}
