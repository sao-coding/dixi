package core_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/core"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

// 真的存進資料庫再找：合併、屏蔽、關掉的頻道、私密都要反映出來，而且不能留下找過什麼。
func TestHuntStore(t *testing.T) {
	c, src := setup(t)
	if err := tonetest.WriteGroups(src); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Import([]string{filepath.Join(src, "instagram-test"), filepath.Join(src, "messenger-sealed"), filepath.Join(src, "discord-groups")}, nil); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	count := func(q tone.Query) int {
		t.Helper()
		f, err := c.Hunt(ctx, "", q)
		if err != nil {
			t.Fatal(err)
		}
		return len(f.Hits)
	}
	ig, fb := who(t, c, "林小華", "instagram"), who(t, c, "阿公", chat.SealedSource)
	a, b := count(tone.Query{Text: "你", Where: ig.ID}), count(tone.Query{Text: "你", Where: fb.ID})
	if a == 0 || b == 0 {
		t.Fatal("找不到")
	}
	if _, err := c.Merge(ig.ID, fb.ID); err != nil {
		t.Fatal(err)
	}
	if n := count(tone.Query{Text: "你", Where: ig.ID}); n != a+b {
		t.Errorf("合併後 %d 則，要 %d", n, a+b)
	}
	th, in, err := c.Record(ctx, "", ig.ID, 0, tone.Query{Text: "你"})
	if err != nil || len(in) != a+b || len(th.Sources) != 2 {
		t.Errorf("合併後的對話：%v，%d 個符合", err, len(in))
	}

	// 屏蔽的還找得到，但要標出來
	if err := c.SetMute(func(m *chat.Mute) { m.Rules = append(m.Rules, chat.Rule{Text: "多喝水"}) }); err != nil {
		t.Fatal(err)
	}
	f, err := c.Hunt(ctx, "", tone.Query{Text: "多喝水"})
	if err != nil || len(f.Hits) == 0 || !f.Said(0).Skipped {
		t.Errorf("屏蔽的找不到或沒標：%v", err)
	}
	shelf, err := c.Shelf("")
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(shelf.Threads, func(x tone.Thread) bool { return x.Channel == "閒聊" })
	if err := c.Channel(shelf.Threads[i].ID, true); err != nil {
		t.Fatal(err)
	}
	if f, _ = c.Hunt(ctx, "", tone.Query{Text: "雨衣", Where: shelf.Threads[i].ID}); len(f.Hits) == 0 || !f.At(0).Off {
		t.Error("關掉的頻道找不到或沒標")
	}

	if err := c.Tag(ig.ID, chat.Private); err != nil {
		t.Fatal(err)
	}
	if n := count(tone.Query{Text: "你", Where: ig.ID}); n != 0 {
		t.Errorf("私密的還找得到 %d 則", n)
	}
	if _, _, err := c.Record(ctx, "", ig.ID, 0, tone.Query{}); !errors.Is(err, core.ErrLocked) {
		t.Errorf("私密的打得開：%v", err)
	}
	if _, _, err := c.Record(ctx, "", ig.ID, 0, tone.Query{Private: true}); err != nil {
		t.Error(err)
	}

	count(tone.Query{Text: "絕對沒有人說過的咒語"})
	c.Close()
	fs, _ := filepath.Glob(filepath.Join(c.Dir, "*"))
	for _, p := range fs {
		if b, _ := os.ReadFile(p); strings.Contains(string(b), "咒語") {
			t.Errorf("%s 記下了找過的字", filepath.Base(p))
		}
	}
}
