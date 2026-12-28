package tone_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"dixi/internal/chat"
)

// 刪掉的帳號在名單裡沒有名字，三個人的群組不能因此變成一對一。
func TestDeletedMember(t *testing.T) {
	type person map[string]any
	load := func(names ...string) *chat.Conv {
		dir := filepath.Join(t.TempDir(), "facebook-x", "messages", "inbox", "x_1")
		os.MkdirAll(dir, 0o755)
		var ps []person
		for _, n := range names {
			ps = append(ps, person{"name": n})
		}
		b, _ := json.Marshal(person{"title": "Trip", "participants": ps, "messages": []person{
			{"sender_name": "Amy", "timestamp_ms": 1, "content": "hi"}, {"sender_name": "Me", "timestamp_ms": 2, "content": "yo"}}})
		os.WriteFile(filepath.Join(dir, "message_1.json"), b, 0o644)
		lib, err := chat.Load([]string{filepath.Dir(filepath.Dir(filepath.Dir(dir)))}, nil, nil)
		if err != nil || len(lib.Convs) != 1 {
			t.Fatal(err)
		}
		return lib.Convs[0]
	}
	if c := load("Amy", "", "Me"); !c.Room() || len(c.People) != 3 {
		t.Errorf("三個人的群組：%q", c.People)
	}
	if c := load("", "Me"); c.Room() {
		t.Errorf("跟刪掉的帳號一對一：%q", c.People)
	}
}
