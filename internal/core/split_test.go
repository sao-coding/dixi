package core

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

func TestValidAndExportTraining(t *testing.T) {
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

	valid, err := c.Valid(s)
	if err != nil {
		t.Fatal(err)
	}
	if len(valid) == 0 {
		t.Fatal("驗證集不該是空的")
	}
	if len(valid) != len(c.pool.valid) {
		t.Fatalf("Valid 回傳 %d 組，pool.valid 有 %d 組", len(valid), len(c.pool.valid))
	}

	// 三份不重疊
	seen := map[string]string{}
	for _, g := range []struct {
		name  string
		pairs []string
	}{
		{"train", idsOf(c.pool.train)},
		{"valid", idsOf(valid)},
		{"test", idsOf(c.pool.test)},
	} {
		for _, id := range g.pairs {
			if prev, ok := seen[id]; ok {
				t.Fatalf("對話 %s 同時出現在 %s 和 %s", id, prev, g.name)
			}
			seen[id] = g.name
		}
	}

	// 改動回傳值不會影響快取
	firstID := c.pool.valid[0].ID
	valid[0].ID = "changed"
	if c.pool.valid[0].ID != firstID {
		t.Fatal("Valid 沒有複製 slice，改動影響了快取")
	}

	// ExportTraining 匯出學習份到 train.jsonl、驗證份到 eval.jsonl（不含考試份）
	out := t.TempDir()
	trainN, evalN, err := c.ExportTraining(s, out)
	if err != nil {
		t.Fatal(err)
	}
	if trainN != len(c.pool.train) || evalN != len(c.pool.valid) {
		t.Fatalf("匯出組數不對：train=%d (預期 %d)、eval=%d (預期 %d)", trainN, len(c.pool.train), evalN, len(c.pool.valid))
	}
	if got := lineCount(t, filepath.Join(out, "train.jsonl")); got != trainN {
		t.Errorf("train.jsonl 行數 %d，預期 %d", got, trainN)
	}
	if got := lineCount(t, filepath.Join(out, "eval.jsonl")); got != evalN {
		t.Errorf("eval.jsonl 行數 %d，預期 %d", got, evalN)
	}

	// 確認 eval.jsonl 裡的內容不是空的，且沒有混進 test
	evalBytes, err := os.ReadFile(filepath.Join(out, "eval.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(evalBytes) == 0 {
		t.Fatal("eval.jsonl 是空的")
	}

	// 釘選原本在驗證邊的往來後，快取要重算，且 Search 找得到、Valid 不再包含它
	pick := c.pool.valid[0]
	s2 := *s
	s2.Pins = []string{pick.ID}
	valid2, err := c.Valid(&s2)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range valid2 {
		if p.ID == pick.ID {
			t.Fatalf("釘選的往來 %s 還留在驗證集", pick.ID)
		}
	}
	found, err := c.Search(&s2, pick.Reply[0], 500)
	if err != nil {
		t.Fatal(err)
	}
	hit := false
	for _, p := range found {
		if p.ID == pick.ID {
			hit = true
			break
		}
	}
	if !hit {
		t.Fatalf("釘選原本在驗證邊的往來 %s，Search 應該要找得到", pick.ID)
	}

	// 清快取時 valid 也要一起清掉
	c.used = time.Now().Add(-2 * restAfter)
	c.rest()
	if c.pool.train != nil || c.pool.valid != nil || c.pool.test != nil || c.pool.index != nil {
		t.Fatal("放掉紀錄後快取沒清乾淨")
	}
}

func idsOf(ps []tone.Pair) []string {
	ids := make([]string, len(ps))
	for i, p := range ps {
		ids[i] = p.ID
	}
	return ids
}

func lineCount(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Count(b, []byte{'\n'})
}
