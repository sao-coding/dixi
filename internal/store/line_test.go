package store

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/tonetest"
)

type said struct {
	day, min  int
	who, text string
}

func file(head string, ms ...said) string {
	at, xs := make([]time.Time, len(ms)), make([][2]string, len(ms))
	for i, m := range ms {
		at[i], xs[i] = time.Date(2026, 1, m.day, 9, m.min, 0, 0, time.Local), [2]string{m.who, m.text}
	}
	return tonetest.LineFile(head, at, xs)
}

// 同一個聊天之後再匯出一次，要接到同一個對話、一則都不重複；同名的兩個人不能混在一起。
func TestLineAgain(t *testing.T) {
	const a = "[LINE] 與小華的聊天記錄"
	talk := func(who, me string) []said {
		return []said{{2, 1, who, "哈"}, {2, 1, who, "哈"}, {2, 1, me, "笑什麼"}, {2, 1, who, "哈"}, {3, 5, me, "明天呢"}, {3, 6, who, "可以"}, {3, 7, me, "[貼圖]"}, {3, 7, me, "[貼圖]"}, {4, 1, who, "到了"}, {4, 1, me, "我也到了"}}
	}
	first := talk("小華", "本人")
	more := append(talk("小華", "本人"), said{4, 1, "小華", "到了"}, said{5, 0, "本人", "晚安"})
	type step struct {
		text          string
		convs, add, n int // 這次多幾個對話、幾則，總共有幾個對話
	}
	for name, steps := range map[string][]step{
		"同一份":        {{file(a, first...), 1, 10, 1}, {file(a, first...), 0, 0, 1}},
		"後來多聊的":      {{file(a, first...), 1, 10, 1}, {file(a, more...), 0, 2, 1}, {file(a, first...), 0, 0, 1}},
		"從一分鐘的中間開始":  {{file(a, first...), 1, 10, 1}, {file(a, more[3:]...), 0, 2, 1}},
		"先匯入新的再匯入舊的": {{file(a, more[5:]...), 1, 7, 1}, {file(a, first...), 0, 5, 1}},
		"完全接在後面":     {{file(a, first[:4]...), 1, 4, 1}, {file(a, first[4:]...), 0, 6, 1}},
		"對方改名字":      {{file(a, first...), 1, 10, 1}, {file("[LINE] 與華華的聊天記錄", append(talk("華華", "本人"), said{5, 0, "華華", "新的"})...), 0, 1, 1}},
		"我改名字":       {{file(a, first...), 1, 10, 1}, {file(a, append(talk("小華", "新的我"), said{5, 0, "新的我", "新的"})...), 0, 1, 1}},
		"兩個同名的人":     {{file(a, first...), 1, 10, 1}, {file(a, said{2, 1, "小華", "請問"}, said{3, 1, "本人", "是"}, said{3, 6, "小華", "寄出了"}, said{4, 1, "本人", "收到"}), 1, 4, 2}, {file(a, first...), 0, 0, 2}, {file(a, said{2, 1, "小華", "請問"}, said{3, 1, "本人", "是"}, said{3, 6, "小華", "寄出了"}, said{4, 1, "本人", "收到"}, said{5, 1, "小華", "謝謝"}), 0, 1, 2}},
		"同一段話傳給兩個人":  {{file(a, said{2, 1, "本人", "新年"}, said{2, 1, "本人", "快樂"}, said{2, 2, "本人", "吃飽沒"}), 1, 3, 1}, {file("[LINE] 與小美的聊天記錄", said{2, 1, "本人", "新年"}, said{2, 1, "本人", "快樂"}, said{2, 2, "本人", "吃飽沒"}), 1, 3, 2}},
		"跟人同名的群組":    {{file(a, first...), 1, 10, 1}, {file("[LINE] 小華的聊天記錄", said{2, 1, "甲", "一"}, said{2, 2, "乙", "二"}, said{2, 3, "本人", "三"}), 1, 3, 2}},
		"群組改名":       {{file("[LINE] 羽球的聊天記錄", said{2, 1, "甲", "一"}, said{2, 2, "乙", "二"}, said{2, 3, "本人", "三"}), 1, 3, 1}, {file("[LINE] 桌球的聊天記錄", said{2, 1, "甲", "一"}, said{2, 2, "乙", "二"}, said{2, 3, "本人", "三"}, said{2, 4, "甲", "四"}), 0, 1, 1}},
	} {
		t.Run(name, func(t *testing.T) {
			db, err := Open(filepath.Join(t.TempDir(), "a.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			for i, s := range steps {
				p := filepath.Join(t.TempDir(), "a.txt")
				os.WriteFile(p, []byte(s.text), 0o644)
				raw, err := chat.Read([]string{p}, nil)
				if err != nil {
					t.Fatal(err)
				}
				raw.Settle(nil)
				r, err := db.Put(raw, []string{p})
				if err != nil {
					t.Fatal(err)
				}
				lib, err := db.Library(nil, chat.Mute{})
				if err != nil {
					t.Fatal(err)
				}
				if r.Convs != s.convs || r.Added != s.add || len(lib.Convs) != s.n {
					t.Errorf("第 %d 次：多 %d 個對話、%d 則，共 %d 個；應該是 %d、%d、%d", i+1, r.Convs, r.Added, len(lib.Convs), s.convs, s.add, s.n)
				}
				if c := lib.Convs[0]; c.Title == "小華" && c.Type == "DirectTextChat" && (len(c.People) != 2 || name != "同一段話傳給兩個人" && lib.Me["line"] == "小華") {
					t.Errorf("第 %d 次：%q，你是 %q", i+1, c.People, lib.Me["line"])
				}
			}
		})
	}
}

// 順序要跟檔案一樣，刪掉的人再匯入也不會回來。
func TestLineOrderAndForget(t *testing.T) {
	d := t.TempDir()
	if err := tonetest.WriteLine(d); err != nil {
		t.Fatal(err)
	}
	db, err := Open(filepath.Join(d, "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	load := func() (*chat.Library, Report) {
		raw, err := chat.Read([]string{filepath.Join(d, "line-test")}, nil)
		if err != nil {
			t.Fatal(err)
		}
		raw.Settle(nil)
		r, err := db.Put(raw, nil)
		if err != nil {
			t.Fatal(err)
		}
		return raw, r
	}
	raw, _ := load()
	lib, err := db.Library(nil, chat.Mute{})
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range raw.Convs {
		if fmt.Sprint(c.Msgs) != fmt.Sprint(lib.Convs[i].Msgs) {
			t.Errorf("第 %d 個對話存進去再讀出來不一樣", i)
		}
	}
	ps, _ := db.People()
	if len(ps) != 6 {
		t.Fatalf("%d 個人", len(ps))
	}
	if _, err := db.Forget(ps[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, r := load(); r.Added != 0 || r.Convs != 0 {
		t.Errorf("刪掉的又回來了：%+v", r)
	}
}
