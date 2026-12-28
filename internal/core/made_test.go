package core

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

// madeCore 有一對一、群組和伺服器，已經分析好。
func madeCore(t *testing.T) (c *Core, s *State, dir string) {
	t.Helper()
	src := t.TempDir()
	for _, write := range []func(string) error{tonetest.WriteYears, tonetest.WriteGroups, tonetest.WriteServers} {
		if err := write(src); err != nil {
			t.Fatal(err)
		}
	}
	dir = t.TempDir()
	c, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	var in []string
	for _, p := range []string{"facebook-years", "instagram-years", "instagram-groups", "discord-groups", "discord-servers"} {
		in = append(in, filepath.Join(src, p))
	}
	if _, err := c.Import(in, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.SetMe("discord", tonetest.DiscordMe); err != nil {
		t.Fatal(err)
	}
	s = &State{}
	if s.Result, err = c.Analyze(s); err != nil {
		t.Fatal(err)
	}
	return c, s, dir
}

// pages 打開每一頁，回傳看到的東西。
func pages(t *testing.T, c *Core, s *State) map[string]any {
	t.Helper()
	out, ctx, since := map[string]any{}, context.Background(), s.Result.Since
	put := func(k string, v any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(k, err)
		}
		out[k] = v
	}
	sh, err := c.Shelf("")
	put("shelf", sh, err)
	sc, err := c.ReviewScopes(ctx, s, nil)
	put("scopes", sc, err)
	y, ys, err := c.Year(ctx, s, nil, 0)
	put("year", y, err)
	out["years"] = ys
	m, yms, err := c.Month(ctx, s, nil, 0, tone.ReviewScope{})
	put("month", m, err)
	out["months"] = yms
	v, err := c.VoiceCard(s)
	put("voice", v, err)
	ps, err := c.People()
	put("people", ps, err)
	kinds := map[string]bool{}
	for _, p := range ps {
		if len(p.Channels) > 0 {
			kinds["server"] = true
			x, err := c.Spot("", p.ID, "", since)
			put("spot "+p.ID, x, err)
		} else if p.Room {
			kinds["room"] = true
			x, err := c.Ranks("", p.ID, since)
			put("ranks "+p.ID, x, err)
		} else {
			kinds["solo"] = true
			x, err := c.Journey("", p.ID)
			put("journey "+p.ID, x, err)
			q, err := c.PairCard("", p.ID)
			put("pair "+p.ID, q, err)
			continue
		}
		x, err := c.RoomCard("", p.ID)
		put("roomcard "+p.ID, x, err)
	}
	if len(kinds) != 3 {
		t.Fatal("一對一、群組、伺服器要都有才測得出來", kinds)
	}
	return out
}

func rawDB(t *testing.T, dir string, fn func(*sql.DB) error) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(dir, "dixi.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := fn(db); err != nil {
		t.Fatal(err)
	}
}

func rows(t *testing.T, dir string) (n int) {
	t.Helper()
	rawDB(t, dir, func(db *sql.DB) error { return db.QueryRow(`SELECT count(*) FROM made`).Scan(&n) })
	return n
}

// 先算好之後關掉再打開，每一頁都不用讀紀錄，內容也跟重新算的一模一樣。
func TestMadeOpensWithoutHistory(t *testing.T) {
	c, s, dir := madeCore(t)
	if err := c.Warm(context.Background(), s, nil); err != nil {
		t.Fatal(err)
	}
	c.Close()
	c2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	got := pages(t, c2, s)
	if c2.lib != nil {
		t.Error("還是把紀錄讀進來了，有一頁沒有存到")
	}
	rawDB(t, dir, func(db *sql.DB) error { _, err := db.Exec(`DELETE FROM made`); return err })
	want := pages(t, c2, s)
	if c2.lib == nil {
		t.Fatal("沒有重新算，比不出來")
	}
	for k := range want {
		if !reflect.DeepEqual(got[k], want[k]) {
			t.Errorf("%s 存的跟重新算的不一樣：\n%+v\n%+v", k, got[k], want[k])
		}
	}
}

// 影響結果的事一變，存著的就不能再用；刪掉的人也不能留在裡面。
func TestMadeForgets(t *testing.T) {
	c, s, dir := madeCore(t)
	ps, err := c.People()
	if err != nil {
		t.Fatal(err)
	}
	var solo, channel string
	for _, p := range ps {
		if len(p.Channels) > 0 {
			channel = p.Channels[0].ID
		} else if !p.Room && solo == "" {
			solo = p.ID
		}
	}
	fill := func() {
		t.Helper()
		if _, _, err := c.Year(context.Background(), s, nil, 0); err != nil {
			t.Fatal(err)
		}
		if rows(t, dir) < 3 { // 條件、哪幾年、那一年
			t.Fatal("沒有存")
		}
	}
	empty := func(what string) {
		t.Helper()
		if n := rows(t, dir); n != 0 {
			t.Errorf("%s之後還留著 %d 份，裡面有原句", what, n)
		}
	}
	fill()
	if err := c.Tag(solo, chat.Relations[0]); err != nil {
		t.Fatal(err)
	}
	empty("改關係")
	fill()
	if err := c.Channel(channel, true); err != nil {
		t.Fatal(err)
	}
	empty("關掉頻道")
	fill() // 舊版程式不知道有這張表
	rawDB(t, dir, func(db *sql.DB) error {
		_, err := db.Exec(`UPDATE people SET relation='' WHERE id=?`, solo)
		return err
	})
	empty("別的程式改了資料庫")

	fill() // 設定變了，存著的還在，但不能拿來用
	was, _ := c.mark()
	if err := c.SetMute(func(m *chat.Mute) { m.Rules = append(m.Rules, chat.Rule{Text: "公車"}) }); err != nil {
		t.Fatal(err)
	}
	if now, _ := c.mark(); now == was {
		t.Error("改了哪些不算，存著的還會拿來用")
	}
	fill()
	if _, err := c.Forget(solo); err != nil {
		t.Fatal(err)
	}
	empty("刪掉一個人")
}

// 結束之後，還在背景算的、還在排隊的，都不能又把資料庫打開。
func TestQuit(t *testing.T) {
	c, s, _ := madeCore(t)
	end := make(chan error)
	go func() { end <- c.Warm(context.Background(), s, nil) }()
	c.Quit()
	if c.db != nil {
		t.Error("還沒停好就關了")
	}
	<-end
	_, people := c.People()
	_, shelf := c.Shelf("")
	_, twins := c.Twins()
	for name, err := range map[string]error{"先算好": c.Warm(context.Background(), s, nil), "人物": people, "對話清單": shelf, "同一個人": twins} {
		if !errors.Is(err, context.Canceled) {
			t.Errorf("結束之後%s還在做：%v", name, err)
		}
	}
	if c.db != nil {
		t.Error("結束之後又打開了資料庫")
	}
}
