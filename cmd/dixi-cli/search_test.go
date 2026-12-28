package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"dixi/internal/tonetest"
)

func TestSearchCommand(t *testing.T) {
	b := setup(t)
	if err := tonetest.WriteGroups(b.src); err != nil {
		t.Fatal(err)
	}
	b.ok("import", filepath.Join(b.src, "instagram-test"), filepath.Join(b.src, "discord-groups"))
	type got struct {
		Total, Private int
		Messages       []struct {
			Time, Conversation, Source, Who, Text string
			Me, Counted                           bool
		}
	}
	ask := func(args ...string) (g got) {
		t.Helper()
		if err := json.Unmarshal([]byte(b.ok(append([]string{"search", "--json"}, args...)...)), &g); err != nil {
			t.Fatal(err)
		}
		return g
	}
	all := ask("火鍋", "--limit", "0")
	if all.Total < 100 || len(all.Messages) != all.Total || all.Messages[0].Time < all.Messages[all.Total-1].Time {
		t.Fatalf("%d 則，列出 %d 則", all.Total, len(all.Messages))
	}
	if g := ask("火 鍋"); g.Total != all.Total || len(g.Messages) != 50 {
		t.Errorf("預設列出 %d 則", len(g.Messages))
	}
	if g := ask("火鍋", "--old", "--limit", "1"); g.Messages[0].Time != all.Messages[all.Total-1].Time {
		t.Error("--old 不是從最舊的開始")
	}
	if g := ask("火鍋", "--mine"); g.Total != 0 {
		t.Errorf("我沒說過，找到 %d 則", g.Total)
	}
	one := ask("火鍋", "--in", "林小華", "--from", "2025-02-01", "--to", "2025-02-28", "--limit", "0")
	if one.Total == 0 {
		t.Error("二月沒有")
	}
	for _, m := range one.Messages {
		if m.Conversation != "林小華" || !strings.HasPrefix(m.Time, "2025-02") {
			t.Errorf("不該出現：%+v", m)
		}
	}
	server, room := ask("雨衣", "--in", "登山社"), ask("雨衣", "--in", "登山社 #閒聊")
	if room.Total == 0 || server.Total <= room.Total {
		t.Errorf("伺服器 %d 則，頻道 %d 則", server.Total, room.Total)
	}
	b.ok("tag", "林小華", "私密")
	if g := ask("火鍋"); g.Private != 1 || g.Total >= all.Total {
		t.Errorf("私密的還在：%d 則", g.Total)
	}
	if g := ask("火鍋", "--private", "--in", "林小華"); g.Total == 0 || g.Messages[0].Counted {
		t.Errorf("加了 --private 還是沒有：%d 則", g.Total)
	}
	b.has(b.ok("search", "Liked a message", "--limit", "1"), "沒有算進統計")
	b.fails("要給一段字", "search", " ")
	b.fails("只能選一個", "search", "好", "--mine", "--theirs")
	b.fails("看不懂日期", "search", "好", "--from", "去年")
	b.fails("找不到「誰啊」", "search", "好", "--in", "誰啊")
	b.fails("--limit", "search", "好", "--limit", "很多")
}
