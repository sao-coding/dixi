package lang

// 跟語言無關的機械工具，各包和 tone 共用。詞表、句型不放這裡。

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// emoji 一律以「看到的一個圖」為單位：❤️ 的 VS16、膚色、用 ZWJ 接起來的組合、國旗、鍵帽都算在同一個裡面。
// 標準函式庫和 x/text 都沒有分字形的功能，這裡只處理 emoji 用得到的那幾條規則。

const (
	zwj    = 0x200D
	vs15   = 0xFE0E
	vs16   = 0xFE0F
	keycap = 0x20E3
)

// Pictograph 是能單獨當一個 emoji 的字元。膚色不算，它只能跟在別人後面。
func Pictograph(r rune) bool {
	return r >= 0x1F300 && r <= 0x1FAFF && !SkinTone(r) || r >= 0x2600 && r <= 0x27BF || r == 0x2B50 || r == 0x2B55
}

func SkinTone(r rune) bool { return r >= 0x1F3FB && r <= 0x1F3FF }
func Regional(r rune) bool { return r >= 0x1F1E6 && r <= 0x1F1FF } // 兩個拼成一面國旗
func TagRune(r rune) bool  { return r >= 0xE0020 && r <= 0xE007F } // 英格蘭旗這類
func KeyBase(r rune) bool  { return r >= '0' && r <= '9' || r == '#' || r == '*' }

// textStyle 是沒有加 VS16 時會畫成黑白文字的字元。算的時候補上，❤ 和 ❤️ 才會是同一個，畫出來也是彩色的。
const textStyle = "☀☁☂☃☄☎☑☘☝☠☢☣☦☪☮☯☸☹☺♀♂♟♠♣♥♦♨♻♾⚒⚔⚕⚖⚗⚙⚛⚜⚠⚧⚰⚱⛈⛏⛑⛓⛩⛰⛱⛴⛷⛸⛹✂✈✉✌✍✏✒✔✖✝✡✳✴❄❇❣❤➡" +
	"🌡🌤🌥🌦🌧🌨🌩🌪🌫🌬🌶🍽🎖🎗🎙🎚🎛🎞🎟🏋🏌🏍🏎🏔🏕🏖🏗🏘🏙🏚🏛🏜🏝🏞🏟🏳🏵🏷🐿👁📽🕉🕊🕯🕰🕳🕴🕵🕶🕷🕸🕹🖇🖊🖋🖌🖍🖐🖥🖨🖱🖲🖼🗂🗃🗄🗑🗒🗓🗜🗝🗞🗡🗣🗨🗯🗳🗺🛋🛍🛎🛏🛠🛡🛢🛣🛤🛥🛩🛰🛳"

// EmojiLen 是 s 開頭那一個 emoji 占幾個 byte，開頭不是 emoji 是 0。
func EmojiLen(s string) int {
	r, n := utf8.DecodeRuneInString(s)
	next := func() (rune, int) { return utf8.DecodeRuneInString(s[n:]) }
	switch {
	case Regional(r):
		if r2, m := next(); Regional(r2) {
			return n + m
		}
		return 0
	case KeyBase(r):
		if r2, m := next(); r2 == vs16 {
			n += m
		}
		if r2, m := next(); r2 == keycap {
			return n + m
		}
		return 0
	case !Pictograph(r):
		return 0
	}
	for n < len(s) {
		r, m := next()
		if r == vs16 || r == vs15 || SkinTone(r) || TagRune(r) {
			n += m
			continue
		}
		if r != zwj {
			break
		}
		r2, m2 := utf8.DecodeRuneInString(s[n+m:])
		if !Pictograph(r2) && r2 != 0x2B1B { // 2B1B 是黑貓、黑鳥用的黑方塊
			break
		}
		n += m + m2
	}
	return n
}

// Canonical 把同一個 emoji 的不同寫法變成一種。
func Canonical(e string) string {
	var b strings.Builder
	for i, r := range e {
		if r == vs16 || r == vs15 {
			continue
		}
		b.WriteRune(r)
		after := strings.TrimLeft(e[i+utf8.RuneLen(r):], "\ufe0e\ufe0f")
		r2, _ := utf8.DecodeRuneInString(after)
		if r2 == keycap || strings.ContainsRune(textStyle, r) && !SkinTone(r2) {
			b.WriteRune(vs16)
		}
	}
	return b.String()
}

// Emojis 照順序找出 s 裡的每一個 emoji。
func Emojis(s string, f func(e string)) {
	if !HasEmoji(s) {
		return
	}
	for i := 0; i < len(s); {
		if n := EmojiLen(s[i:]); n > 0 {
			f(Canonical(s[i : i+n]))
			i += n
			continue
		}
		_, n := utf8.DecodeRuneInString(s[i:])
		i += n
	}
}

// HasEmoji 是 s 裡有沒有 emoji。
func HasEmoji(s string) bool {
	var a, b rune // 前一個、前兩個
	for _, r := range s {
		if Pictograph(r) || Regional(r) && Regional(a) || r == keycap && (KeyBase(a) || a == vs16 && KeyBase(b)) {
			return true
		}
		a, b = r, a
	}
	return false
}

// Plain 拿掉 VS16，用字比對時 ❤ 和 ❤️ 算一樣。
func Plain(s string) string { return strings.ReplaceAll(s, "\ufe0f", "") }

// TailRE 是一段標點、emoji 和空白，比對句尾時拿掉。
var TailRE = regexp.MustCompile(`[\x{1F1E6}-\x{1F1FF}\x{1F300}-\x{1FAFF}\x{2600}-\x{27BF}\x{2B1B}\x{E0020}-\x{E007F}\x{200d}\x{fe0e}\x{fe0f}\x{20e3}\s!！?？。.~～…，,]+`)

// 下面這幾個每一則訊息都要過，自己看字比正規表示式快很多。結果跟 tone/fast_test.go 裡的正規表示式一樣。

// Has 是有沒有這個字串。
func Has(sub string) func(string) bool {
	return func(s string) bool { return strings.Contains(s, sub) }
}

// HasAny 是有沒有其中一個字。
func HasAny(chars string) func(string) bool {
	return func(s string) bool { return strings.ContainsAny(s, chars) }
}

// latin 是不分大小寫的 [a-z]：正規表示式的這個寫法也算 ſ 和克耳文符號。
func latin(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == 'ſ' || r == 'K'
}

// TwoLatin 同 (?i)[a-z]{2,}。
func TwoLatin(s string) bool {
	was := false
	for _, r := range s {
		is := latin(r)
		if is && was {
			return true
		}
		was = is
	}
	return false
}

// Spaced 同 \p{Han} +\p{Han}。
func Spaced(s string) bool {
	han, gap := false, false
	for _, r := range s {
		switch {
		case r == ' ':
			gap = han
		case unicode.Is(unicode.Han, r):
			if gap {
				return true
			}
			han = true
		default:
			han, gap = false, false
		}
	}
	return false
}

// XD 同 (?i)xd。
func XD(s string) bool {
	x := false
	for _, r := range s {
		if x && (r == 'd' || r == 'D') {
			return true
		}
		x = r == 'x' || r == 'X'
	}
	return false
}

// WW 同 (?i)w{2,}。
func WW(s string) bool {
	w := false
	for _, r := range s {
		is := r == 'w' || r == 'W'
		if is && w {
			return true
		}
		w = is
	}
	return false
}

// Bopomofo 是注音符號。
func Bopomofo(r rune) bool { return r >= 'ㄅ' && r <= 'ㄩ' }

// Ellipsis 是有沒有刪節號。
func Ellipsis(s string) bool { return strings.Contains(s, "…") || strings.Contains(s, "...") }
