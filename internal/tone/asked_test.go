package tone_test

import (
	"testing"

	"dixi/internal/tone"
)

// 出過題的對話，就算重新匯入後切到給 AI 學的那一邊，或使用者自己加進來，也不能當範例。
func TestAskedNeverExample(t *testing.T) {
	lib := both(t)
	train, _, _, _ := tone.Pairs(lib, tone.Options{})
	r, err := tone.Analyze(lib, tone.Options{})
	if err != nil {
		t.Fatal(err)
	}
	used := r.Examples[0].ID
	o := tone.Options{Asked: []string{used}, Pins: []string{used}, Examples: []string{used}}
	after, _, _, _ := tone.Pairs(lib, o)
	if len(after) >= len(train) {
		t.Errorf("給 AI 學的沒有變少：%d %d", len(train), len(after))
	}
	r2, err := tone.Analyze(lib, o)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range append(after, append(r2.Examples, r2.Questions...)...) {
		if p.ID == used {
			t.Fatal("出過的題目又出現了")
		}
	}
}
