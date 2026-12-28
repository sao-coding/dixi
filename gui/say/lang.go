package say

import "github.com/egoist/mygo"

// 介面的語言。選了哪一種由 MyGo 存在 Dixi-data 的 locale 檔；沒選就跟著系統，系統不是中文的一律用英文。

// Langs 是有的語言，第一個是都對不上時用的。文字少翻一句時退回繁中，那是 locales/ 決定的，跟這裡無關。
var Langs = []string{"en", "zh-Hant", "zh-Hans"}

// picked 和 PickLang 是查、換使用者選的語言，空的是跟隨系統。測試沒有真的在跑程式，所以在 UseLang 才接上 MyGo。
var (
	Picked   = func() string { return "" }
	PickLang = func(tag string) {}
)

// UseLang 接上 MyGo 存的選擇。要在開視窗之前叫。
func UseLang() {
	mygo.App.SetLanguages(Langs...)
	Picked, PickLang = mygo.App.ChosenLocale, mygo.App.SetLocale
	if Picked() == "zh-TW" { // 以前只有中文，每次打開都自己寫進去的，不是使用者選的
		PickLang("")
	}
}
