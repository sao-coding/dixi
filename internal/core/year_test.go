package core

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

// 算過的會記著，影響紀錄的事一變就重算。
func TestYearCache(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteYears(dir); err != nil {
		t.Fatal(err)
	}
	c, err := Open(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Import([]string{filepath.Join(dir, "facebook-years"), filepath.Join(dir, "instagram-years")}, nil); err != nil {
		t.Fatal(err)
	}
	s := &State{}
	get := func(hide map[string]bool, y int) *tone.Year {
		t.Helper()
		r, _, err := c.Year(context.Background(), s, hide, y)
		if err != nil || r == nil {
			t.Fatal(r, err)
		}
		return r
	}
	a := get(nil, 0)
	if a.Year != 2025 {
		t.Errorf("2026 年只有幾則，應該先看 2025 年：%d", a.Year)
	}
	if !reflect.DeepEqual(get(nil, 2025), a) {
		t.Error("存起來再拿出來不一樣")
	}
	top := a.People[0]
	has := func(y *tone.Year) bool {
		for _, p := range y.People {
			if p.ID == top.ID {
				return true
			}
		}
		return false
	}
	if b := get(map[string]bool{top.ID: true}, 2025); has(b) || b.Mine != a.Mine-top.Mine {
		t.Error("剛標成私密的要馬上不見")
	}
	if err := c.Tag(top.ID, chat.Private); err != nil {
		t.Fatal(err)
	}
	if b := get(nil, 2025); has(b) || b.Mine != a.Mine-top.Mine {
		t.Error("存成私密之後沒有重算")
	}
	c.Tag(top.ID, "")
	if b := get(nil, 2025); !has(b) || b.Mine != a.Mine {
		t.Error("拿掉私密沒有回來")
	}
	s.SkipPeople = map[string]bool{top.ID: true}
	if has(get(nil, 2025)) {
		t.Error("不想用的人還在")
	}
	s.SkipPeople = nil
	c.SetMute(func(m *chat.Mute) { m.Rules = append(m.Rules, chat.Rule{Text: "公車"}) })
	if b := get(nil, 2025); b.Mine >= a.Mine {
		t.Error("改了哪些不算，沒有重算")
	}
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if _, _, err := c.Year(ctx, s, nil, 2024); err == nil {
		t.Error("取消了還在算")
	}
}
