package tone

import (
	"slices"
	"strings"
	"testing"

	"dixi/internal/chat"
)

func TestCompareWords(t *testing.T) {
	mine := [][]string{{"好喔", "走啊"}, {"笑死"}}
	ai := [][]string{{"當然好呢"}, {"好的呢", "笑死"}}
	gs := CompareWords(mine, ai, Words{Phrases: []string{"笑死"}, Openers: []string{"好"}, Avoid: []string{"呢", "當然"}})
	want := []Gap{{GapPhrase, "口頭禪", 33.3, 33.3, true}, {GapOpener, "回話開頭", 50, 50, true}, {GapAI, "AI 腔", 0, 66.7, true}}
	if !slices.Equal(gs, want) {
		t.Errorf("%+v", gs)
	}
	if gs := CompareWords(mine, ai, Words{}); len(gs) != 0 {
		t.Errorf("清單空的不該有列：%+v", gs)
	}
}

func TestAvoidOf(t *testing.T) {
	mine := slices.Repeat([]string{"其實還好"}, 10) // 「其實」本人常用
	got := avoidOf(defaultLang(), mine, slices.Repeat([]float64{1}, 10), []string{"好呢"}, []float64{1}, chat.NewNames())
	has := func(w string) *Phrase {
		if i := slices.IndexFunc(got, func(p Phrase) bool { return p.Word == w }); i >= 0 {
			return &got[i]
		}
		return nil
	}
	if has("其實") != nil {
		t.Error("本人常用的不該進清單")
	}
	if p := has("呢"); p == nil || p.Me != 0 || p.Others != 1000 {
		t.Errorf("呢：%+v", p)
	}
	for i, w := range defaultLang().Candidates {
		if slices.Index(defaultLang().Candidates, w) != i {
			t.Errorf("候選重複：%s", w)
		}
	}
	if n := len(defaultLang().Candidates); n < 40 || n > 80 {
		t.Errorf("候選 %d 個", n)
	}
}

func TestCatch(t *testing.T) {
	names := chat.NewNames()
	names.Add("王小明")
	lib := &chat.Library{Names: names, Convs: []*chat.Conv{{Msgs: []chat.Msg{{Me: true, Kind: chat.Text, Text: "好喔走啊"}, {Kind: chat.Text, Text: "棒呢"}}}}}
	var qs []Pair
	ans := map[string][]string{}
	for _, id := range []string{"a", "b", "c", "d"} {
		qs = append(qs, Pair{ID: id, Context: []Turn{{Msgs: []string{"要不要爬山"}}}})
		ans[id] = []string{"超棒der～王小 123456 https://x.tw 爬山 ［某人］阿土 好喔呢"}
	}
	got := Catch(lib, []Phrase{{Word: "呢", Others: 500}}, []chat.Mask{{Word: "阿土", Label: "［某人］"}}, qs, ans)
	words := map[string]int{}
	for _, w := range got {
		words[w.Word] = w.Hits
	}
	if words["呢"] != 4 || words["超棒"] != 4 || words["～"] != 4 {
		t.Errorf("%v", words)
	}
	for w := range words {
		// 名字的一部分、遮掉的字、數字、網址、對方講過的、本人常用的都不行
		if strings.Contains("王小明阿土爬山好喔", w) || strings.ContainsAny(w, "0123456789:/［］") {
			t.Errorf("不該抓 %q", w)
		}
	}
	delete(ans, "c")
	delete(ans, "d")
	if got := Catch(lib, nil, nil, qs, ans); len(got) != 0 {
		t.Errorf("不到 3 題不算：%+v", got)
	}
}
