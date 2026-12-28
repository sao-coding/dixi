package lang

// 看一個人寫簡體還是繁體。只用兩邊寫法不一樣、日文也不會這樣寫的常用字；
// 兩邊都會出現的（后、里、台、只、面、干、发以外的同形字、体、会、国、学這些）不拿來判斷。

import (
	"unicode"
	"unicode/utf8"
)

// 一簡一繁交錯排。
const scriptPairs = "这這们們说說时時对對发發过過还還进進经經现現问問样樣让讓给給听聽边邊请請认認该該谢謝应應书書爱愛网網页頁线線级級远遠长長见見钱錢东東车車马馬鸟鳥鱼魚门門风風饭飯飞飛单單电電话話语語读讀间間题題业業务務产產动動员員块塊钟鐘际際场場么麼吗嗎个個为為从從两兩开開热熱买買难難欢歡乐樂觉覺岁歲种種后後无無气氣师師"

var scriptOf = func() map[rune]int {
	m := map[rune]int{}
	rs := []rune(scriptPairs)
	for i := 0; i+1 < len(rs); i += 2 {
		m[rs[i]], m[rs[i+1]] = 1, -1
	}
	delete(m, '后') // 皇后的后繁體也這樣寫；「後」只有繁體有
	return m
}()

// minVotes 是簡體至少要贏過這麼多則才算數。少於這個數，貼幾句別人的話就可能翻盤。
const minVotes = 5

// Scripts 一則一則收票。零值可以直接用。
type Scripts struct{ hans, hant int }

// Add 看一則訊息偏哪一邊，一則最多一票。假名多的是日文，不投。
func (v *Scripts) Add(s string) {
	hans, hant, han, kana := 0, 0, 0, 0
	for _, r := range s {
		switch {
		case r < utf8.RuneSelf:
		case r >= 0x3041 && r <= 0x30FA:
			kana++
		case unicode.Is(unicode.Han, r):
			han++
			switch scriptOf[r] {
			case 1:
				hans++
			case -1:
				hant++
			}
		}
	}
	if kana >= 2 && kana*3 >= han {
		return
	}
	if hans > hant {
		v.hans++
	} else if hant > hans {
		v.hant++
	}
}

// ID 是票數決定的那一包。簡體票要夠多、而且比繁體多；其他情況（平手、看不出來、別的語言）都用 Default。
func (v Scripts) ID() string {
	if v.hans >= minVotes && v.hans > v.hant {
		return ZhHans
	}
	return Default
}
