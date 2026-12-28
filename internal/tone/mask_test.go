package tone

import (
	"testing"
)

// 代號不算字數，也不算用字。
func TestCodesNotCounted(t *testing.T) {
	mine := [][]string{{"好啊［某人］"}}
	ai := [][]string{{"好啊［某人］［某事］"}}
	for _, g := range Compare(mine, ai, "") {
		if g.Me != g.AI {
			t.Errorf("代號算進去了：%+v", g)
		}
		if g.Name == "一則幾個字" && g.Me != 2 {
			t.Errorf("字數：%v", g.Me)
		}
	}
	w := Words{Phrases: []string{"某人"}, Openers: []string{"［"}, Avoid: []string{"某"}}
	if gs := CompareWords(mine, ai, w); len(gs) != 0 {
		t.Errorf("代號算成用字了：%+v", gs)
	}
}
