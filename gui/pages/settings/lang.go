package settings

import (
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// langOption 是設定裡選語言的那一列。
func langOption() {
	look.Option(locales.LangName(), locales.LangSub(), func() {
		at := ui.NewSignal(say.Picked())
		ui.SelectNamed(at, []string{"", "zh-Hant", "zh-Hans", "en"}, func(tag string) string {
			switch tag { // 每一種都用自己的語言寫，看不懂現在這種的人才找得到
			case "zh-Hant":
				return "繁體中文"
			case "zh-Hans":
				return "简体中文"
			case "en":
				return "English"
			}
			return locales.LangSystem()
		}).Label(locales.LangName()).Style(s.Width(168))
		ui.Watch(at.Get, func(now, was string) {
			if now != was {
				say.PickLang(now)
			}
		})
	})
}
