package main

import (
	"strings"
	"testing"
)

func made(t *testing.T, hant, hans, en string) set {
	t.Helper()
	out := set{}
	for i, s := range []string{hant, hans, en} {
		c, err := parse([]byte(s))
		if err != nil {
			t.Fatal(err)
		}
		out[langs[i]] = c
	}
	return out
}

func TestCheck(t *testing.T) {
	good := made(t,
		`{"uiMsgs":"{n, plural, other {{text} 則}}","uiHi":"你好，{name}"}`,
		`{"uiMsgs":"{n, plural, other {{text} 条}}","uiHi":"你好，{name}"}`,
		`{"uiMsgs":"{n, plural, one {{text} message} other {{text} messages}}","uiHi":"Hi, {name}"}`)
	if bad, warn := good.check(); len(bad)+len(warn) > 0 {
		t.Errorf("對的被說有錯：%v %v", bad, warn)
	}
	for _, x := range []struct{ hant, hans, en, want string }{
		{`{"uiA":"好"}`, `{"uiA":"好"}`, `{}`, "漏了這一句"},
		{`{"uiA":"好"}`, `{"uiA":"好"}`, `{"uiA":"OK","uiB":"No"}`, "繁中沒有這一句"},
		{`{"uiA":"{a}好"}`, `{"uiA":"{a}好"}`, `{"uiA":"OK"}`, "少了 {a}"},
		{`{"uiA":"好"}`, `{"uiA":"好"}`, `{"uiA":"{a} OK"}`, "多了 {a}"},
		{`{"uiA":"{n, number} 則"}`, `{"uiA":"{n, number} 条"}`, `{"uiA":"{n, plural, other {# messages}}"}`, "沒有寫一個的時候"},
		{`{"uiA":"{a"}`, `{"uiA":"好"}`, `{"uiA":"OK"}`, "寫法不對"},
		{`{"uiA":"設定"}`, `{"uiA":"设定"}`, `{"uiA":"Settings"}`, "大陆說「设置」"},
		{`{"uiA":"說話"}`, `{"uiA":"說話"}`, `{"uiA":"Talk"}`, "還有繁體字"},
		{`{"uiA":"說話"}`, `{"uiA":"说话"}`, `{"uiA":"說話"}`, "還有中文"},
		{`{"uiA":"{year, number} 年"}`, `{"uiA":"{year, number} 年"}`, `{"uiA":"{year, number}"}`, "2,025"},
		{`{"whoA":"好"}`, `{"whoA":"好"}`, `{"whoA":"OK"}`, "不是任何一組"},
	} {
		if bad, _ := made(t, x.hant, x.hans, x.en).check(); !strings.Contains(strings.Join(bad, "\n"), x.want) {
			t.Errorf("%s 沒有抓到「%s」：%v", x.en, x.want, bad)
		}
	}
	if _, err := parse([]byte(`{"uiA":"一","uiA":"二"}`)); err == nil {
		t.Error("同一個鍵寫兩次沒有抓到")
	}
}

// 一組重新合併時，改名和刪掉的要跟著消失，別組的不動；重跑結果一樣。
func TestTake(t *testing.T) {
	all := made(t, `{"uiOld":"舊","toneA":"甲"}`, `{"uiOld":"旧","toneA":"甲"}`, `{"uiOld":"Old","toneA":"A"}`)
	part := made(t, `{"uiNew":"新"}`, `{"uiNew":"新"}`, `{"uiNew":"New"}`)
	want := "{\n  \"@@locale\": \"en\",\n  \"toneA\": \"A\",\n  \"uiNew\": \"New\"\n}\n"
	for range 2 {
		if err := all.take("base", part); err != nil {
			t.Fatal(err)
		}
		if got := string(all["en"].json("en")); got != want {
			t.Errorf("合併後是 %s", got)
		}
	}
	if err := all.take("tone", part); err == nil {
		t.Error("寫了別組的鍵沒有抓到")
	}
}
