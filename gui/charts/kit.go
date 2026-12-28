// Package charts 是圖表。只收資料，不知道 app 的狀態。
package charts

// 共用圖表。每一張都是填一個 struct、呼叫 Draw()，標題、單位、圖例、滑過說明、鍵盤、進場動畫都已經包好：
//
//	YearMap{Title: "你 2025 年有 212 天在講話", Year: 2025, Days: n, From: 第一天, To: 最後一天, Mine: true, Pick: func(d time.Time) { … }}.Draw()
//	MonthLine{Title: "你們聊了 6 年", From: 第一個月, Mine: 你每月幾則, Others: 對方每月幾則, Other: "對方", Flags: []MonthFlag{…}, Pick: …}.Draw()
//	TopList{Title: "誰話最多", What: "一共幾則訊息", Unit: " 則", Rows: []TopRow{…}}.Draw()
//	ReplyList{Title: "誰最常接誰的話", Rows: []ReplyRow{…}}.Draw()
//
// 標題要寫結論，不要只寫「趨勢」。橘色只代表你，別人一律灰色。Pick 不給就不能點。
// 要畫進分享的圖片（ui.Render）時給 Print：那張圖在圖片上有多寬。這時沒有動畫、沒有按鈕，一開始就是完整的。

import (
	"dixi/gui/look"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
)

// ---------- 大家共用的 ----------

// GrowIn 是進場的進度。畫進圖片時一開始就是完整的。
func GrowIn(print float32) *ui.Animated {
	if print > 0 {
		return ui.NewAnimated(1, ui.Animation{})
	}
	return look.Grow()
}

// Tint 是同一個顏色的第 i 階（1 到 4），越大越深。橘色是你說的，灰色是大家的。
func Tint(mine bool, i int) s.Color {
	i = min(max(i, 1), 4) - 1
	if mine {
		a := [][2]float32{{0.24, 0.3}, {0.48, 0.5}, {0.74, 0.74}, {1, 1}}[i]
		return s.LightDark(s.Hex(look.LightC["me"]).Alpha(a[0]), s.Hex(look.DarkC["meText"]).Alpha(a[1]))
	}
	a := [][2]float32{{0.26, 0.26}, {0.45, 0.44}, {0.66, 0.66}, {0.92, 0.92}}[i]
	return s.LightDark(s.Hex(look.LightC["text"]).Alpha(a[0]), s.Hex(look.DarkC["text"]).Alpha(a[1]))
}

// TipBox 是滑過去馬上出現的說明。x、y 是圖上的位置（0 到 1，y 從下面算），離邊緣近就往另一邊長。
func TipBox(x, y, gap float32, head, text string) {
	h, v := s.Start, s.End
	if x > 0.5 {
		h = s.End
	}
	if y > 0.6 {
		v = s.Start
	}
	chart.Anchor(x, y, h, v, func() {
		ui.Column().PassThrough(true).AccessHidden(true).Style(s.Margin(gap), s.Padding(7, 11), s.Radius(8), s.Background(s.Palette.Text), s.TextColor(s.Palette.Background), s.NoWrap(true), s.Shadow(s.BoxShadow{Y: 4, Blur: 14, Color: s.RGBA(0, 0, 0, 0.2)})).Children(func() {
			ui.Text(head).Style(look.Tiny, look.Bold)
			ui.Text(text).Style(look.Tiny, s.FontFeatures("tnum"))
		})
	})
}

// textWide 是字有多寬。畫進圖片時沒有套視窗的字型，所以要自己指定。
func textWide(text string, attr s.Attr) float32 {
	return ui.Current().ShapeText(text, s.Of(s.Font(look.Sans()), attr), 0).Width
}
