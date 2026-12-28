package tone

// 這裡是最常跑的幾個判斷。每一則訊息都要過好幾輪，用正規表示式的話重算一次要多花十幾秒，
// 所以自己看字。結果要跟 fast_test.go 裡的正規表示式完全一樣。跟語言無關的那幾個在 lang/text.go。

import (
	"unicode"
	"unicode/utf8"

	"dixi/internal/lang"
)

// phraseRuns 同 [\p{Han}ㄅ-ㄩ]+ 找出的每一段。
func phraseRuns(s string, f func(run string)) {
	from := -1
	for i, r := range s {
		if r >= 0x2E80 && unicode.Is(unicode.Han, r) || lang.Bopomofo(r) {
			if from < 0 {
				from = i
			}
		} else if from >= 0 {
			f(s[from:i])
			from = -1
		}
	}
	if from >= 0 {
		f(s[from:])
	}
}

// accented 是 wordRE 裡的字母。
func accented(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= 'À' && r <= 'ÿ'
}

// wordsIn 同 wordRE 找出的每一個字。
func wordsIn(s string, f func(word string)) {
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if !accented(r) {
			i += n
			continue
		}
		from := i
		for i < len(s) {
			r, n = utf8.DecodeRuneInString(s[i:])
			if !accented(r) {
				break
			}
			i += n
		}
		if r, n = utf8.DecodeRuneInString(s[i:]); r == '\'' || r == '’' { // 撇號後面接英文字才算同一個字
			j := i + n
			for j < len(s) && (s[j] >= 'a' && s[j] <= 'z' || s[j] >= 'A' && s[j] <= 'Z') {
				j++
			}
			if j > i+n {
				i = j
			}
		}
		f(s[from:i])
	}
}
