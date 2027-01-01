package core

import (
	"slices"
	"testing"
	"time"

	"dixi/internal/tonetest"
)

// 太久沒用的紀錄會放掉，再用時自動讀回來，結果一樣。
func TestRest(t *testing.T) {
	src := t.TempDir()
	if err := tonetest.WriteFixture(src); err != nil {
		t.Fatal(err)
	}
	c, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	if _, err := c.Import([]string{src}, nil); err != nil {
		t.Fatal(err)
	}
	s := &State{}
	if s.Result, err = c.Analyze(s); err != nil {
		t.Fatal(err)
	}
	near := func() []string {
		ps, err := c.Search(s, s.Result.Examples[0].Reply[0], 3)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, p := range ps {
			ids = append(ids, p.ID)
		}
		return ids
	}
	was, lib, gen := near(), c.lib, c.gen
	if len(was) == 0 {
		t.Fatal("找不到像的對話，測不出東西")
	}

	if c.rest(); c.lib != lib {
		t.Fatal("剛用過就放掉了")
	}
	if _, _, err := c.Recall(s, "在嗎", "", 3, 10); err != nil {
		t.Fatal(err)
	}
	c.used = time.Now().Add(-2 * restAfter)
	c.work.Lock()
	if c.rest(); c.lib != lib {
		t.Fatal("還在算就放掉了")
	}
	c.work.Unlock()
	if c.rest(); c.lib != nil || c.pool.train != nil || c.pool.index != nil {
		t.Fatal("太久沒用卻沒放掉")
	}
	if now := near(); !slices.Equal(now, was) || c.lib == nil || c.gen != gen {
		t.Errorf("讀回來之後不一樣：%v → %v", was, now)
	}
}
