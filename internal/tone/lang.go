package tone

import (
	"strings"
	"unicode"

	"dixi/internal/chat"
)

// 外語：整段用別的語言聊的對話，做人格時不算進平常的口氣。夾幾個英文字不算。

type Script int

const (
	noScript Script = iota
	HanScript
	HangulScript
	KanaScript
	LatinScript
)

var ScriptName = map[Script]string{HanScript: "中文", HangulScript: "韓文", KanaScript: "日文", LatinScript: "英文"}

var ScriptKey = map[Script]string{HanScript: "han", HangulScript: "hangul", KanaScript: "kana", LatinScript: "latin"}

// filler 是中文裡常夾的，不算一個英文字。
var filler = map[string]bool{"ok": true, "okay": true, "okok": true, "lol": true, "xd": true, "xdd": true, "sorry": true, "haha": true, "hahaha": true, "thx": true, "thanks": true, "yes": true, "no": true, "ya": true, "yeah": true, "hi": true, "bye": true, "omg": true, "www": true}

type letters struct{ han, hangul, kana, latin, words int }

func count4(s string) (n letters) {
	if strings.Contains(s, "http") {
		s = URLRE.ReplaceAllString(s, " ")
	}
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Han, r):
			n.han++
		case unicode.Is(unicode.Hangul, r):
			n.hangul++
		case unicode.In(r, unicode.Hiragana, unicode.Katakana):
			n.kana++
		case unicode.Is(unicode.Latin, r):
			n.latin++
		}
	}
	wordsIn(s, func(w string) {
		if len(w) > 1 && !filler[strings.ToLower(w)] {
			n.words++
		}
	})
	return n
}

// of 是這一則主要是哪種文字。日文本來就夾漢字，假名佔三成就算日文。
func (n letters) of() Script {
	switch {
	case n.kana >= 2 && n.kana*10 >= (n.han+n.kana)*3 && n.kana >= n.hangul:
		return KanaScript
	case n.hangul >= 2 && n.hangul >= n.han:
		return HangulScript
	case n.han > 0:
		return HanScript
	case n.latin > 0:
		return LatinScript
	}
	return noScript
}

// lean 判斷一則訊息：+1 是你主要的語言，-1 是整句別的語言，0 是看不出來。
func lean(s string, mine Script) int {
	n := count4(s)
	at := n.of()
	switch {
	case at == noScript:
		return 0
	case mine == LatinScript:
		if at == LatinScript {
			return 1
		}
		if n.han+n.kana+n.hangul >= 4 && n.han+n.kana+n.hangul > n.latin {
			return -1
		}
		return 0
	case at == mine || mine == KanaScript && at == HanScript:
		return 1
	case at == LatinScript:
		if n.words >= 4 {
			return -1
		}
		return 0
	case at == HangulScript && n.hangul >= 2, at == KanaScript && n.kana >= 4:
		return -1
	case at == HanScript && n.han >= 4:
		return -1
	}
	return 0
}

// mainScript 是你說的話最常用哪種文字。
func mainScript(convs []*chat.Conv) Script {
	var n [LatinScript + 1]int
	for _, c := range convs {
		for i := range c.Msgs {
			if m := &c.Msgs[i]; m.Me && m.Kind == chat.Text {
				n[count4(m.Text).of()]++
			}
		}
	}
	best := HanScript
	for s := HanScript; s <= LatinScript; s++ {
		if n[s] > n[best] {
			best = s
		}
	}
	return best
}

const (
	foreignShare = 0.6
	foreignLeast = 5 // 只講過一兩句的不算整個對話是外語
)

// foreignTalk 是「整段用別的語言聊」的對話，回傳那是哪種語言。看得出語言的訊息裡六成以上是外語才算。
func foreignTalk(c *chat.Conv, mine Script) (Script, bool) {
	other, same := 0, 0
	var n [LatinScript + 1]int
	for i := range c.Msgs {
		m := &c.Msgs[i]
		if !m.Me || m.Kind != chat.Text {
			continue
		}
		switch lean(m.Text, mine) {
		case 1:
			same++
		case -1:
			other++
			n[count4(m.Text).of()]++
		}
	}
	if other < foreignLeast || float64(other) < foreignShare*float64(other+same) {
		return noScript, false
	}
	best := LatinScript
	for s := HanScript; s <= LatinScript; s++ {
		if n[s] > n[best] {
			best = s
		}
	}
	return best, true
}
