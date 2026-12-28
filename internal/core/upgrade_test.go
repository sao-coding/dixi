package core_test

import (
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/core"
	"dixi/internal/store"
	"dixi/internal/tonetest"
)

const oldMe = "小測（tester_01）"

// aged 把資料庫變回還沒有編號的樣子。
func aged(t *testing.T, file string) {
	t.Helper()
	db, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{"DROP TABLE accounts", "DROP TABLE aliases", "PRAGMA wal_checkpoint(TRUNCATE)"} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	for table, cols := range map[string]string{"messages": "mid account reply edited more", "conversations": "kind parent precision more"} {
		for _, c := range strings.Fields(cols) {
			if _, err := db.Exec("ALTER TABLE " + table + " DROP COLUMN " + c); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func count(t *testing.T, file, q string) (n int) {
	t.Helper()
	db, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.QueryRow(q).Scan(&n); err != nil {
		t.Fatal(q, err)
	}
	return n
}

// 舊的資料庫直接打開，再匯入同一批檔案：則數不變，編號補上，使用者設定過的都在。
func TestUpgrade(t *testing.T) {
	c, src := setup(t)
	if err := errors.Join(tonetest.WriteDirect(src, day(1), nil, 0, false), tonetest.WriteLine(src), tonetest.WriteGroups(src)); err != nil {
		t.Fatal(err)
	}
	must := func(errs ...error) {
		t.Helper()
		if err := errors.Join(errs...); err != nil {
			t.Fatal(err)
		}
	}
	_, err := c.Import([]string{src}, nil)
	must(err, c.SetMe("discord", oldMe))
	ig, fb := who(t, c, "王大明", "instagram"), who(t, c, "阿公", chat.SealedSource)
	hall := who(t, c, "海洋館", "discord")
	_, err = c.Merge(ig.ID, fb.ID)
	must(err, c.Tag(ig.ID, chat.Friend), c.Tag(hall.ID, chat.Work), c.Channel(hall.Channels[0].ID, true),
		c.SetMute(func(m *chat.Mute) { m.Rules = append(m.Rules, chat.Rule{Text: "第 5 句話"}) }), c.NotSame(ig.ID, hall.ID))
	people := func() string {
		_, err := c.Analyze(&core.State{})
		must(err)
		ps, err := c.People()
		must(err)
		return fmt.Sprintf("%+v", ps)
	}
	was := people()
	file := filepath.Join(c.Dir, "dixi.db")
	set := c.Settings()
	must(c.SetSettings(func(s *core.Settings) { s.MeID = nil })) // 以前的設定只有名字
	c.Close()
	accounts := count(t, file, `SELECT count(*) FROM accounts`)
	aged(t, file)
	total := count(t, file, `SELECT count(*) FROM messages`)

	// 升級到一半失敗，要跟沒升級過一樣
	func() {
		db, err := sql.Open("sqlite", file)
		must(err)
		defer db.Close()
		_, err = db.Exec(`CREATE TABLE aliases(x)`)
		must(err)
	}()
	if db, err := store.Open(file); err == nil {
		db.Close()
		t.Fatal("故意弄壞還是升級成功了")
	}
	if count(t, file, `SELECT count(*) FROM pragma_table_info('messages') WHERE name='mid'`) != 0 || count(t, file, `SELECT count(*) FROM sqlite_master WHERE name='accounts'`) != 0 ||
		count(t, file, `SELECT count(*) FROM messages`) != total {
		t.Fatal("升級失敗之後留下做到一半的東西")
	}
	func() {
		db, err := sql.Open("sqlite", file)
		must(err)
		defer db.Close()
		_, err = db.Exec(`DROP TABLE aliases`)
		must(err)
	}()

	if got := people(); got != was {
		t.Errorf("升級後不一樣了\n%s\n%s", was, got)
	}
	if n := count(t, store.Backup(file), `SELECT count(*) FROM messages`); n != total {
		t.Errorf("備份裡有 %d 則，應該是 %d", n, total)
	}
	r, err := c.Import([]string{src}, nil)
	if must(err); r.Added != 0 || r.Convs != 0 || r.Repeated < total {
		t.Errorf("再匯入一次：%+v", r)
	}
	if got := people(); got != was {
		t.Errorf("再匯入後不一樣了\n%s\n%s", was, got)
	}
	c.Close()
	for q, want := range map[string]int{
		`SELECT count(*) FROM messages`: total,
		`SELECT count(*) FROM messages m JOIN conversations c ON c.n=m.conv WHERE c.source='discord' AND (mid IS NULL OR account IS NULL)`: 0,
		`SELECT count(*) FROM accounts`: accounts,
		`SELECT count(*) FROM conversations WHERE precision='minute' AND source<>'line' OR precision='' AND source='line'`: 0,
	} {
		if n := count(t, file, q); n != want {
			t.Errorf("%s 是 %d，應該是 %d", q, n, want)
		}
	}
	if count(t, file, `SELECT count(reply) FROM messages`) != 18 {
		t.Error("回覆對象沒有補齊")
	}
	now := c.Settings()
	if !maps.Equal(now.Me, set.Me) || now.MeID["discord"] != "100000000000000001" || !slices.Equal(now.Apart, set.Apart) || len(now.Mute.Rules) != 1 {
		t.Errorf("設定變了：%+v", now)
	}

	// 刪掉一個人，備份裡的也要刪
	if _, err := c.Forget(hall.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(store.Backup(file)); err == nil {
		t.Error("刪掉的人還在備份裡")
	}
	if n := count(t, file, `SELECT count(*) FROM accounts`); n != accounts {
		t.Errorf("還有在別處說話的帳號不可以刪，剩 %d 個", n)
	}
}

func day(d int) time.Time { return time.Date(2025, 9, d, 12, 0, 0, 0, time.UTC) }

// 改了名字、改過訊息之後再匯出一次，不可以變成兩個人，也不可以多出一樣的訊息。有沒有編號的舊資料都一樣。
func TestRenamed(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		old, now := t.TempDir(), t.TempDir()
		if err := errors.Join(tonetest.WriteDirect(old, day(1), nil, 0, false),
			tonetest.WriteDirect(now, day(20), tonetest.Nicks{"100000000000000002": "大藍", "100000000000000001": "測試員"}, 4, true)); err != nil {
			t.Fatal(err)
		}
		c, err := core.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		step := func(dir string, added int) {
			t.Helper()
			if r, err := c.Import([]string{dir}, nil); err != nil || r.Added != added {
				t.Fatalf("舊資料=%v：多了 %d 則，應該是 %d。%v", legacy, r.Added, added, err)
			}
		}
		step(old, 180)
		if err := c.SetMe("discord", oldMe); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(c.Dir, "dixi.db")
		if legacy {
			c.Close()
			aged(t, file)
		}
		step(now, 12)
		step(now, 0)
		step(old, 0) // 舊檔案再匯入，名字和改過的內容不可以變回去
		r, err := c.Analyze(&core.State{})
		if err != nil {
			t.Fatal(err)
		}
		if r.Me["discord"] != "測試員（tester_01）" {
			t.Errorf("你變成 %q", r.Me["discord"])
		}
		ps, err := c.People()
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range ps {
			if p.Room && p.Members != 3 || !p.Room && p.Msgs != 64 {
				t.Errorf("舊資料=%v：%v %d 人 %d 則", legacy, p.Room, p.Members, p.Msgs)
			}
		}
		c.Close()

		db, err := store.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		folk, err := db.Folk()
		if err != nil || len(folk.List()) != 3 || folk.Name("discord", "100000000000000002") != "大藍（blue_whale）" {
			t.Errorf("帳號：%+v %v", folk.List(), err)
		}
		n, first := 0, ""
		if err := db.Full(func(c *chat.Conv) bool { return c.Form() == chat.KindDirect }, func(c *chat.Conv, m chat.Msg) error {
			if n == 0 {
				first = m.Who + m.Text
			}
			if n++; m.More.ID == "" || m.More.By == "" {
				t.Errorf("第 %d 則沒有編號", n)
			}
			return nil
		}); err != nil || n != 64 {
			t.Errorf("全部讀出來是 %d 則 %v", n, err)
		}
		if first != "阿藍（blue_whale）第 0 句話，改過" { // 名字留當時的，內容用改過的
			t.Errorf("第一則是 %q", first)
		}
		db.Close()
	}
}
