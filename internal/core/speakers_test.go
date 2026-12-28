package core_test

import (
	"path/filepath"
	"slices"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/core"
	"dixi/internal/tonetest"
)

// 在大伺服器只講過一句的人，也要找得到自己、選得了。
func TestSpeakers(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteCrowd(dir); err != nil {
		t.Fatal(err)
	}
	c, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	if _, err := c.Import([]string{filepath.Join(dir, "crowd")}, nil); err != nil {
		t.Fatal(err)
	}
	all, err := c.Speakers(chat.DiscordSource)
	if err != nil || len(all) != 81 {
		t.Fatalf("%d 個人 %v", len(all), err)
	}
	if !slices.IsSortedFunc(all, func(a, b core.Speaker) int { return b.N - a.N }) {
		t.Error("沒有照話多的排")
	}
	for _, q := range []string{"路過", "quiet_one"} {
		var got []core.Speaker
		for _, x := range all {
			if x.Has(q) {
				got = append(got, x)
			}
		}
		if len(got) != 1 || got[0].Name != tonetest.CrowdMe || got[0].N != 1 || got[0].Says != tonetest.CrowdSaid {
			t.Errorf("找「%s」：%+v", q, got)
		}
	}
	if err := c.SetMe(chat.DiscordSource, tonetest.CrowdMe); err != nil {
		t.Fatal(err)
	}
	srcs, err := c.MeSources()
	if err != nil || srcs[0].Me != tonetest.CrowdMe || srcs[0].MeID != "7" {
		t.Errorf("沒有記住：%+v %v", srcs, err)
	}
}
