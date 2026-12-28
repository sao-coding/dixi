package tone

import (
	"slices"
	"testing"

	"dixi/internal/chat"
)

// 一輪直接指著原本的訊息，不複製；中間隔著系統訊息時才另外放，而且不能寫壞原本的。
func TestTurnsShare(t *testing.T) {
	c := &chat.Conv{ID: "x"}
	for i, s := range []string{"a1", "a2", "!", "a3", "a4", "b1", "a5"} {
		m := chat.Msg{Who: s[:1], Text: s, T: int64(i+1) * 1000}
		if s == "!" {
			m.Who, m.Kind = "a", chat.System
		}
		c.Msgs = append(c.Msgs, m)
	}
	was := slices.Clone(c.Msgs)
	var got [][]string
	ts := turnsOf(c)
	for _, x := range ts {
		got = append(got, texts(x.msgs))
	}
	want := [][]string{{"a1", "a2", "a3", "a4"}, {"b1"}, {"a5"}}
	if !slices.EqualFunc(got, want, slices.Equal[[]string]) || ts[0].from != 0 || ts[0].to != 4 {
		t.Errorf("%v %d-%d", got, ts[0].from, ts[0].to)
	}
	if !slices.Equal(c.Msgs, was) {
		t.Error("原本的訊息被改到了")
	}
	if &ts[1].msgs[0] != &c.Msgs[5] || cap(ts[1].msgs) != 1 {
		t.Error("又複製了一份，或容量沒卡住")
	}
}

func TestAudience(t *testing.T) {
	var a audience
	for i := range 60 {
		a.add(string(rune('A' + i%20)))
		if want := min(i+1, 20); a.n != want {
			t.Fatalf("第 %d 次：%d 人，應該是 %d", i, a.n, want)
		}
	}
}
