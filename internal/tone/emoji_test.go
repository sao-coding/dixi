package tone

import (
	"slices"
	"testing"

	"dixi/internal/lang"
)

func TestEmojiClusters(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"愛你❤️❤", []string{"❤️", "❤️"}},
		{"👍🏻好👍🏿", []string{"👍🏻", "👍🏿"}},
		{"✌🏽", []string{"✌🏽"}},
		{"❤️‍🔥❤‍🔥", []string{"❤️‍🔥", "❤️‍🔥"}},
		{"👨‍👩‍👧 🫶🏻", []string{"👨‍👩‍👧", "🫶🏻"}},
		{"🇹🇼🇯🇵", []string{"🇹🇼", "🇯🇵"}},
		{"1️⃣ 2⃣ 3 #", []string{"1️⃣", "2️⃣"}},
		{"🏽 🇹 ！", nil},
		{"😂‍", []string{"😂"}},
	} {
		var got []string
		lang.Emojis(c.in, func(e string) { got = append(got, e) })
		if !slices.Equal(got, c.want) {
			t.Errorf("%q：%q，要 %q", c.in, got, c.want)
		}
		if lang.HasEmoji(c.in) != (len(c.want) > 0) {
			t.Errorf("HasEmoji(%q) 不對", c.in)
		}
	}
	var got []string
	tokens(defaultLang(), "好喔👍🏻🇹🇼", func(w string, long bool) { got = append(got, w) })
	if !slices.Contains(got, "👍🏻") || !slices.Contains(got, "🇹🇼") || slices.Contains(got, "🏻") {
		t.Errorf("tokens：%q", got)
	}
	if got := defaultLang().Tail("好啦🇹🇼👍🏻"); got != "啦" {
		t.Errorf("tail：%q", got)
	}
}
