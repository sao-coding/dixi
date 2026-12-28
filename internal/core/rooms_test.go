package core_test

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"dixi/internal/core"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

func room(t *testing.T, r *tone.Result, name string) *tone.Person {
	t.Helper()
	i := slices.IndexFunc(r.Stats.People, func(p tone.Person) bool { return p.Name == name })
	if i < 0 {
		t.Fatalf("沒有 %s", name)
	}
	return &r.Stats.People[i]
}

// 舊的資料庫沒有頻道名稱：檔案還在就自己補，不在就用替代的寫法。再匯入同一份都不能多出訊息。
func TestOldDatabaseRooms(t *testing.T) {
	for _, moved := range []bool{false, true} {
		c, src := setup(t)
		if err := tonetest.WriteGroups(src); err != nil {
			t.Fatal(err)
		}
		dc := filepath.Join(src, "discord-groups")
		paths := []string{filepath.Join(src, "instagram-groups"), filepath.Join(src, "facebook-groups"), dc}
		if _, err := c.Import(paths, nil); err != nil {
			t.Fatal(err)
		}
		if err := c.SetMe("discord", tonetest.DiscordMe); err != nil {
			t.Fatal(err)
		}
		fresh, err := c.Analyze(&core.State{Paths: paths})
		if err != nil {
			t.Fatal(err)
		}
		c.Close()
		db, err := sql.Open("sqlite", filepath.Join(c.Dir, "dixi.db"))
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range []string{"ALTER TABLE conversations DROP COLUMN channel", "ALTER TABLE conversations DROP COLUMN folder", "ALTER TABLE conversations DROP COLUMN type", "ALTER TABLE conversations DROP COLUMN off", "DELETE FROM facts WHERE k='channels'",
			`UPDATE conversations SET members='["測試本人"]' WHERE title='花東自由行'`} {
			if _, err := db.Exec(q); err != nil {
				t.Fatal(q, err)
			}
		}
		db.Close()
		away := dc + "-搬走"
		if moved {
			if err := os.Rename(dc, away); err != nil {
				t.Fatal(err)
			}
		}
		if c, err = core.Open(c.Dir); err != nil {
			t.Fatal(err)
		}
		r, err := c.Analyze(&core.State{Paths: paths})
		if err != nil {
			t.Fatal(err)
		}
		if got := room(t, r, "花東自由行"); !got.Room || got.Members != 4 {
			t.Errorf("大家都退出的群組：%+v", got.RoomInfo)
		}
		was, now := room(t, fresh, "登山社"), room(t, r, "登山社")
		if now.Mine != was.Mine || now.Theirs != was.Theirs || len(now.Channels) != 6 {
			t.Errorf("升級後則數變了：%d/%d、%d/%d，%d 個頻道", was.Mine, was.Theirs, now.Mine, now.Theirs, len(now.Channels))
		}
		for _, h := range now.Channels {
			if h.Lost != moved || h.Name == "" {
				t.Errorf("檔案搬走=%v，頻道是 %+v", moved, h)
			}
		}
		if moved {
			if err := os.Rename(away, dc); err != nil {
				t.Fatal(err)
			}
		}
		if got, err := c.Import(paths, nil); err != nil || got.Added != 0 {
			t.Errorf("再匯入多了 %d 則 %v", got.Added, err)
		}
		if r, err = c.Analyze(&core.State{Paths: paths}); err != nil {
			t.Fatal(err)
		}
		if h := room(t, r, "登山社").Channels[0]; h.Lost || h.Name != was.Channels[0].Name {
			t.Errorf("重新匯入之後要有名稱：%+v", h)
		}
		c.Close()
	}
}

// 關掉的頻道要記得，再匯入也不會自己打開；群組不能跟人合併。
func TestChannelOff(t *testing.T) {
	c, src := setup(t)
	if err := errors.Join(tonetest.WriteGroups(src)); err != nil {
		t.Fatal(err)
	}
	paths := []string{filepath.Join(src, "instagram-test"), filepath.Join(src, "instagram-groups"), filepath.Join(src, "discord-groups")}
	if _, err := c.Import(paths, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.SetMe("discord", tonetest.DiscordMe); err != nil {
		t.Fatal(err)
	}
	s := &core.State{Paths: paths}
	r, err := c.Analyze(s)
	if err != nil {
		t.Fatal(err)
	}
	p := room(t, r, "登山社")
	mine, h := p.Mine, p.Channels[0]
	if err := c.Channel(h.ID, true); err != nil {
		t.Fatal(err)
	}
	dir := c.Dir
	c.Close()
	if c, err = core.Open(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	if got, err := c.Import(paths, nil); err != nil || got.Added != 0 {
		t.Fatalf("多了 %d 則 %v", got.Added, err)
	}
	if r, err = c.Analyze(s); err != nil {
		t.Fatal(err)
	}
	if now := room(t, r, "登山社"); now.Mine != mine-h.Mine {
		t.Errorf("關掉後是 %d，應該是 %d", now.Mine, mine-h.Mine)
	}
	who := func(name string) string {
		ps, err := c.People()
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range ps {
			if p.Name == name {
				return p.ID
			}
		}
		t.Fatalf("沒有 %s", name)
		return ""
	}
	if _, err := c.Merge(who("讀書會"), who("王大明")); err == nil {
		t.Error("群組和人不能合併")
	}
}
