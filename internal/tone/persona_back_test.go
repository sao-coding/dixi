package tone

import (
	"slices"
	"testing"

	"dixi/internal/chat"
)

// 紀錄幾乎都是跟另一半、長輩的時候只好算回來，而且要記下來，畫面才不會還說沒算。
func TestPersonaBack(t *testing.T) {
	conv := func(id, rel string, n int) *chat.Conv {
		c := &chat.Conv{ID: id, Person: id, Relation: rel}
		for i := range n {
			c.Msgs = append(c.Msgs, chat.Msg{Me: true, Kind: chat.Text, Text: "好喔", T: int64(i+1) * 1000})
		}
		return c
	}
	for _, x := range []struct {
		friend, work int
		want         []string
	}{
		{100, 100, nil},
		{10, 100, []string{chat.Work}},
		{10, 10, []string{chat.Partner, chat.Work}},
	} {
		cs := []*chat.Conv{conv("a", chat.Friend, x.friend), conv("b", chat.Work, x.work), conv("c", chat.Partner, 100)}
		k := NewSkip(&chat.Library{Convs: cs}, Options{})
		if got := k.summary(cs, 0).Back; !slices.Equal(got, x.want) {
			t.Errorf("朋友 %d 則、長輩 %d 則：%v，應該是 %v", x.friend, x.work, got, x.want)
		}
	}
}
