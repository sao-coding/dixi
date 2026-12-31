package core

import (
	"testing"
	"time"

	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

func TestShapeCacheAndAvoidWords(t *testing.T) {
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
	res, err := c.Analyze(s)
	if err != nil {
		t.Fatal(err)
	}
	s.Result = res

	sh, err := c.Shape(s)
	if err != nil {
		t.Fatal(err)
	}
	if !c.pool.hasShape {
		t.Fatal("形狀表沒有快取在 pool")
	}
	if sh.All.Total != len(c.pool.train) && sh.All.Total == 0 {
		t.Fatalf("形狀表不該是空的：%d", sh.All.Total)
	}
	want := tone.ShapeOf(c.pool.train)
	if sh.All != want.All {
		t.Fatalf("形狀表與 train 算出來的不同：%+v vs %+v", sh.All, want.All)
	}
	// 修改回傳的 ByRel 不該污染快取
	if sh.ByRel != nil {
		for k := range sh.ByRel {
			delete(sh.ByRel, k)
			break
		}
		sh2, err := c.Shape(s)
		if err != nil {
			t.Fatal(err)
		}
		if len(sh2.ByRel) != len(want.ByRel) {
			t.Fatalf("修改回傳值影響了快取：%d vs %d", len(sh2.ByRel), len(want.ByRel))
		}
	}

	// 清快取時形狀表也要一起清掉
	c.used = time.Now().Add(-2 * restAfter)
	c.rest()
	if c.pool.hasShape || c.pool.shape.All.Total != 0 {
		t.Fatal("放掉紀錄後形狀表快取沒清乾淨")
	}

	// AvoidWords 反映 TopAIWords 並尊重 SkipWords
	words := s.AvoidWords()
	if len(words) == 0 {
		t.Fatal("AvoidWords 不該是空的")
	}
	drop := words[0]
	s.SkipWords = map[string]bool{drop: true}
	after := s.AvoidWords()
	for _, w := range after {
		if w == drop {
			t.Fatalf("SkipWords 沒有濾掉 %q", drop)
		}
	}
}
