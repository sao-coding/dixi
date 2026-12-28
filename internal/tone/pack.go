package tone

import (
	"dixi/internal/chat"
	"dixi/internal/lang"
)

// LangOf 看「本人」說的話是哪一種寫作語言，回傳那一包的 ID。
// 模仿別人時 lib 已經換成那個人的角度，看的就是那個人。
func LangOf(lib *chat.Library) string {
	var v lang.Scripts
	for _, c := range lib.Convs {
		for i := range c.Msgs {
			if m := &c.Msgs[i]; m.Me && m.Kind == chat.Text {
				v.Add(m.Text)
			}
		}
	}
	return v.ID()
}

func langOf(lib *chat.Library) *lang.Pack { return lang.Get(LangOf(lib)) }
