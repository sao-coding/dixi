package tone_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

func hasAny(s string, words []string) bool {
	return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(s, w) })
}

// 自動回覆、共同珍藏和 IG 寫的句子都不算人講的話；長得像的真人訊息要留著。
func TestNotices(t *testing.T) {
	d := t.TempDir()
	if err := tonetest.WriteNotices(d); err != nil {
		t.Fatal(err)
	}
	paths := []string{filepath.Join(d, "instagram-notice")}
	raw, err := chat.Read(paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range raw.Convs { // 資料庫用這時候的 Kind 去重，改了的話舊使用者再匯入會重複
		for _, m := range c.Msgs {
			if m.Kind != chat.Text {
				t.Fatalf("匯入時就改了 Kind：%q", m.Text)
			}
		}
	}
	lib, err := chat.Load(paths, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	canned, typed := 0, map[string]bool{}
	for _, c := range lib.Convs {
		for _, m := range c.Msgs {
			bad := hasAny(m.Text, tonetest.Canned) && !slices.Contains(tonetest.Typed, m.Text)
			if bad != (m.Kind == chat.System) {
				t.Errorf("%s 判錯（%v）：%q", c.Title, m.Kind, m.Text)
			}
			if bad {
				canned++
			} else if slices.Contains(tonetest.Typed, m.Text) {
				typed[m.Text] = true
			}
		}
	}
	if canned != 8*40+8*25+3 || len(typed) != len(tonetest.Typed) {
		t.Errorf("制式的 %d 則，真人的 %d 種", canned, len(typed))
	}
	r, err := tone.Analyze(lib, tone.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if s := fmt.Sprintf("%+v", r.Profile.Phrases) + fmt.Sprintf("%+v", r.Stats.Openers); hasAny(s, []string{"分身", "目前不在", "補眠", "精選", "哈囉"}) {
		t.Errorf("口頭禪或開頭裡有制式字：%s", s)
	}
	if slices.Contains(r.Profile.Emoji, "😝") || r.Stats.Records.Longest.N > 25 {
		t.Errorf("emoji %v，最長 %d", r.Profile.Emoji, r.Stats.Records.Longest.N)
	}
	for _, p := range append(r.Examples, r.Questions...) {
		if hasAny(fmt.Sprint(p.Context, p.Reply), tonetest.Canned) {
			t.Errorf("範例裡有制式字：%v %v", p.Context, p.Reply)
		}
	}
}

// 規則沒認出來的，一樣的長句重複再多次也不會變成口頭禪；短句照算。
func TestRepeatedLine(t *testing.T) {
	lib := &chat.Library{}
	for k := range 6 {
		n := fmt.Sprintf("甲乙%c", '丙'+rune(k))
		c := &chat.Conv{ID: fmt.Sprint("x:", k), Source: "x", Title: n, People: []string{"me", n}}
		for i := range 60 {
			at := int64(1e12) + int64(i)*86400e3
			for j, s := range []string{fmt.Sprintf("問%c%c", '一'+rune(i), '一'+rune(k)), "先這樣", fmt.Sprintf("回%c", '一'+rune(i)), "超級划算", fmt.Sprintf("第 %d 屆%s歡迎來虛構市集逛逛走走", i, n)} {
				c.Msgs = append(c.Msgs, chat.Msg{Who: []string{n, "me"}[j%2], T: at + int64(j)*40e3, Text: s})
			}
			last := &c.Msgs[len(c.Msgs)-1] // 隔很久才傳，不是在回誰
			last.Who, last.T = "me", at+10*3600e3
		}
		lib.Convs = append(lib.Convs, c)
	}
	lib.Settle(map[string]string{"x": "me"})
	lib.Quiet(chat.Mute{})
	r, err := tone.Analyze(lib, tone.Options{})
	if err != nil {
		t.Fatal(err)
	}
	got := fmt.Sprintf("%+v", r.Profile.Phrases)
	if strings.Contains(got, "市集") || strings.Contains(got, "虛構") || !strings.Contains(got, "超級划算") {
		t.Errorf("口頭禪 %s", got)
	}
}

func TestMuteRules(t *testing.T) {
	say := func(at int64, who, s string) chat.Msg { return chat.Msg{Who: who, T: at, Text: s} }
	fresh := func() *chat.Library {
		lib := &chat.Library{Convs: []*chat.Conv{
			{ID: "a", Source: "x", Title: "甲乙", People: []string{"me", "甲乙"}, Msgs: []chat.Msg{say(1, "甲乙", "在嗎"), say(2, "me", "I am\nBUSY now"), say(3, "me", "好"), say(4, "me", "好喔")}},
			{ID: "b", Source: chat.DiscordSource, Title: "丙丁", People: []string{"me", "丙丁"}, Msgs: []chat.Msg{say(1, "丙丁", "iam busy"), say(2, "me", "好")}},
		}}
		lib.Settle(map[string]string{"x": "me", chat.DiscordSource: "me"})
		return lib
	}
	for _, c := range []struct {
		r       chat.Rule
		n, mine int
	}{
		{chat.Rule{Text: "i am busy"}, 2, 1}, // 不管大小寫、空白和換行，Discord 也算
		{chat.Rule{Text: "好"}, 3, 3},
		{chat.Rule{Text: "好", Whole: true}, 2, 2},
		{chat.Rule{Text: " \n"}, 0, 0}, // 空的不能把全部都去掉
		{chat.Rule{Text: "沒有這句"}, 0, 0},
	} {
		if m := fresh().Match(c.r); m.N != c.n || m.Mine != c.mine {
			t.Errorf("先看 %+v：%+v", c.r, m)
		}
		lib := fresh()
		lib.Quiet(chat.Mute{Rules: []chat.Rule{c.r}})
		gone := 0
		for _, x := range lib.Convs {
			for _, m := range x.Msgs {
				if m.Kind == chat.System {
					gone++
				}
			}
		}
		if x := lib.Muted[0]; gone != c.n || x.N != c.n || x.Mine != c.mine {
			t.Errorf("去掉 %+v：%d 則，%+v", c.r, gone, x)
		}
	}
}
