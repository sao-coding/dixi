package store_test

import (
	"path/filepath"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/store"
)

// 讀出來的時候，按了回覆的要接到原本那一則；原本那則不在的也要知道有按。別的頻道有一樣的編號也不能接錯。
func TestReplyLinked(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "dixi.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conv := func(id string, at int64) *chat.Conv {
		return &chat.Conv{ID: "discord:1/" + id, Source: chat.DiscordSource, Title: "群", Type: "GuildTextChat", People: []string{"甲", "乙", "丙"}, Msgs: []chat.Msg{
			{Who: "甲", T: at, Text: "吃什麼", More: &chat.More{ID: "1"}},
			{Who: "乙", T: at + 1, Text: "修好了嗎", More: &chat.More{ID: "2"}},
			{Who: "丙", T: at + 2, Text: "拉麵", More: &chat.More{ID: "3", Reply: "1"}},
			{Who: "丙", T: at + 3, Text: "咦", More: &chat.More{ID: "4", Reply: "99"}},
		}}
	}
	if _, err := db.Put(&chat.Library{Convs: []*chat.Conv{conv("a", 1e12), conv("b", 2e12)}, Names: &chat.Names{}}, nil); err != nil {
		t.Fatal(err)
	}
	lib, err := db.Library(nil, chat.Mute{})
	if err != nil {
		t.Fatal(err)
	}
	if len(lib.Convs) != 2 {
		t.Fatal(len(lib.Convs))
	}
	for _, c := range lib.Convs {
		m := c.Msgs
		if m[0].To != nil || m[1].To != nil || m[2].To == nil || *m[2].To != (chat.To{Who: "甲", T: m[0].T}) || m[3].To == nil || m[3].To.T != 0 {
			t.Errorf("%s 接錯了：%+v %+v", c.ID, m[2].To, m[3].To)
		}
	}
}
