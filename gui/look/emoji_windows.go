package look

import (
	"log"

	"dixi/assets"

	"github.com/egoist/mygo/ui"
)

// Windows 10 內建的 emoji 字型停在 Emoji 12，🥹🥲🫠 這些比較新的會是方框。
// 這個字型只裝它缺的那些（tools/emoji 做出來的），排在 Sans 的最後面，系統畫得出來的還是用系統的。
// 只有 Windows 版帶著：Linux 的系統字型本來就有，帶了反而會搶在前面，變成兩種畫風。
func init() {
	if err := ui.RegisterFont(assets.Emoji, "Dixi Emoji"); err != nil {
		log.Print(err)
	}
}
