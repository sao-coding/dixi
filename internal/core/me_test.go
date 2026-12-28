package core_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/internal/core"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

func TestMeDiscordOnly(t *testing.T) {
	src := t.TempDir()
	if err := tonetest.WriteDirect(src, day(1), nil, 0, false); err != nil {
		t.Fatal(err)
	}
	c, err := core.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)

	dc := filepath.Join(src, "discord-direct")
	if _, err := c.Import([]string{dc}, nil); err != nil {
		t.Fatal(err)
	}

	srcs, err := c.MeSources()
	if err != nil {
		t.Fatal(err)
	}
	if len(srcs) != 1 || srcs[0].Source != "discord" || srcs[0].Me != "" {
		t.Fatalf("匯入後來源不對：%+v", srcs)
	}
	if !slices.ContainsFunc(srcs[0].Candidates, func(x core.MeCandidate) bool {
		return x.Name == tonetest.DiscordMe && x.ID == "100000000000000001"
	}) {
		t.Fatalf("候選帳號少掉小測：%+v", srcs[0].Candidates)
	}

	_, err = c.Analyze(&core.State{Paths: []string{dc}})
	var need *tone.NeedMe
	if !errors.As(err, &need) || need.Source != "discord" {
		t.Fatalf("還沒選之前應該回傳 NeedMe，得到 %v", err)
	}
	msg := c.NeedMeMessage(need)
	for _, want := range []string{"Discord（discord）", tonetest.DiscordMe, "dixi-cli me discord", "--me"} {
		if !strings.Contains(msg, want) {
			t.Errorf("說明缺少「%s」：%s", want, msg)
		}
	}

	// 錯誤與同名處理
	if _, err := c.PickMe("line", "小測"); err == nil || !strings.Contains(err.Error(), "沒有「line」這個來源") {
		t.Errorf("不存在的來源：%v", err)
	}
	if _, err := c.PickMe("discord", "不存在"); err == nil || !strings.Contains(err.Error(), "沒有「不存在」這個人") {
		t.Errorf("不存在的名字：%v", err)
	}
	if _, err := c.PickMe("", "阿藍"); err == nil || !strings.Contains(err.Error(), "有 2 個「阿藍」") {
		t.Errorf("同名暱稱要擋下並列出編號：%v", err)
	}

	// 用編號指定（也能用 username 或完整名稱）
	p, err := c.PickMe("", "100000000000000001")
	if err != nil {
		t.Fatal(err)
	}
	if p.Source != "discord" || p.Me != tonetest.DiscordMe || p.ID != "100000000000000001" {
		t.Fatalf("指定結果不對：%+v", p)
	}
	set := c.Settings()
	if set.Me["discord"] != tonetest.DiscordMe || set.MeID["discord"] != "100000000000000001" {
		t.Errorf("設定沒存對：Me=%v MeID=%v", set.Me, set.MeID)
	}

	r, err := c.Analyze(&core.State{Paths: []string{dc}})
	if err != nil {
		t.Fatal(err)
	}
	if r.Me["discord"] != tonetest.DiscordMe || r.Stats.Total == 0 {
		t.Errorf("指定後分析不對：Me=%v Total=%d", r.Me, r.Stats.Total)
	}
}

func TestMeLineGroupOnlyAndMultiSource(t *testing.T) {
	src := t.TempDir()
	lineDir := filepath.Join(src, "line-only")
	if err := os.MkdirAll(lineDir, 0o755); err != nil {
		t.Fatal(err)
	}
	var at []time.Time
	var ms [][2]string
	for i := range 30 {
		t0 := time.Date(2025, 10, 1+i, 21, 0, 0, 0, time.Local)
		for j, m := range [][2]string{{"林小滿", "這週要約哪一天"}, {"何必問", "我都可以"}, {tonetest.LineMe, "我禮拜六可以"}} {
			at, ms = append(at, t0.Add(time.Duration(j)*time.Minute)), append(ms, m)
		}
	}
	if err := os.WriteFile(filepath.Join(lineDir, "[LINE]羽球團的聊天.txt"), []byte(tonetest.LineFile("[LINE] 羽球團的聊天記錄", at, ms)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := tonetest.WriteGroups(src); err != nil {
		t.Fatal(err)
	}

	c, err := core.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)

	dc := filepath.Join(src, "discord-groups")
	if _, err := c.Import([]string{lineDir, dc}, nil); err != nil {
		t.Fatal(err)
	}

	var need *tone.NeedMe
	if _, err := c.Analyze(&core.State{Paths: []string{lineDir, dc}}); !errors.As(err, &need) {
		t.Fatalf("兩個平台都猜不出來時應該要 NeedMe，得到 %v", err)
	}
	msg := c.NeedMeMessage(need)
	if !strings.Contains(msg, "LINE（line）") || !strings.Contains(msg, "Discord（discord）") {
		t.Errorf("要同時提醒另一個還沒選的平台：%s", msg)
	}

	if _, err := c.ApplyMe("discord=tester_01,line=" + tonetest.LineMe); err != nil {
		t.Fatal(err)
	}
	r, err := c.Analyze(&core.State{Paths: []string{lineDir, dc}})
	if err != nil {
		t.Fatal(err)
	}
	if r.Me["discord"] != tonetest.DiscordMe || r.Me["line"] != tonetest.LineMe {
		t.Errorf("同時指定兩個平台失敗：%v", r.Me)
	}
}
