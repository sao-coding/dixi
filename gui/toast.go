package gui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// toasts 是畫面上方跳出來的提示。樣子跟 MyGo 原本的一樣，差在點得過去：
// 提示會蓋到分頁，只有裡面的按鈕（復原）接滑鼠，其他地方按下去是按到下面的東西。
func toasts() {
	ui.ToastViewportBase(func(v ui.Element) {
		v.Style(s.AlignSelf(s.Center), s.Margin(64, 0, 0, 0), s.Gap(8), s.Align(s.Center)).PassThrough(true)
	}, func(t ui.ToastParts) {
		t.Root.PassThrough(true).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12), s.Padding(8, 14), s.Radius(8), s.MaxWidth(480),
			s.Background(s.Palette.Inverse), s.TextColor(s.Palette.InverseText),
			s.Shadow(s.BoxShadow{Y: 4, Blur: 16, Color: s.RGBA(0, 0, 0, 0.2)}))
		ui.Text(t.Title).Style(s.Shrink(1), s.FontWeight(s.Medium)).PassThrough(true)
		if t.Action != "" {
			t.ActionButton().Style(s.Padding(4, 10), s.Radius(6), s.Background(s.RGBA(255, 255, 255, 0.15)),
				s.BorderColor(s.RGBA(255, 255, 255, 0.3)), s.Hover(s.Background(s.RGBA(255, 255, 255, 0.25))),
				s.Pressed(s.Background(s.RGBA(255, 255, 255, 0.3)))).Children(func() { ui.Text(t.Action).PassThrough(true) })
		}
	})
}
