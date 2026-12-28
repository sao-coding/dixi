package cards

import (
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// mark 是一句話裡要換顏色或加粗的一段。
type mark struct {
	text  string
	style s.Attr
}

// rich 把整句翻好的話畫出來。sentence 拿到的是佔位字，填進句子後再換回各自的樣子，
// 所以每種語言可以用自己的語序，不用把句子拆開拼。
func rich(sentence func(m []string) string, marks ...mark) ui.Element {
	const first = 0xE000 // 私人使用區，句子裡不會出現
	hold := make([]string, len(marks))
	for i := range hold {
		hold[i] = string(rune(first + i))
	}
	line := sentence(hold)
	return ui.RichText(func() {
		for rest := line; rest != ""; {
			i := strings.IndexFunc(rest, func(r rune) bool { return r >= first && r < first+rune(len(marks)) })
			if i < 0 {
				ui.Text(rest)
				return
			}
			if i > 0 {
				ui.Text(rest[:i])
			}
			r, n := utf8.DecodeRuneInString(rest[i:])
			ui.Text(marks[r-first].text).Style(marks[r-first].style)
			rest = rest[i+n:]
		}
	})
}
