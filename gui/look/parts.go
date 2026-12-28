package look

import (
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Heading 是標題列左邊的名稱和說明。
func Heading(name string, sub func() string) {
	ui.Column().Style(Rest, s.Gap(0)).Children(func() {
		ui.Text(name).Style(H2, One)
		ui.Text(sub).Style(Muted, Tiny, One)
	})
}

func Para(v string) ui.Element { return ui.Text(v).Style(s.LineHeight(1.6)) }

func PickChip(label string, on func() bool, do func()) {
	ui.ButtonBase().Style(Chip, s.FontSize(13), s.When(on, s.Of(s.Background(s.Palette.Text), s.TextColor(s.Palette.Background), s.Hover(s.Background(s.Palette.Text))))).OnClick(do).Children(func() { ui.Text(label).Style(s.SingleLine(true)) })
}

// Avatar 是頭像。群組是圓角方形，一眼就跟人分得開。
func Avatar(room bool, id, name string, size float32) {
	if !room {
		Face(id, name, size)
		return
	}
	ui.Box().Style(s.Width(size), s.Height(size), s.Radius(size*0.28), s.Overflow(s.Clip), s.NoShrink(true)).Children(func() { Face(id, name, size) }).Style(s.Background(faceColor(id)))
}

// Pills 是並排的切換鈕。內建的在深色模式幾乎看不出選了哪個，所以自己畫。
//
// 裡外圓角同一個圓心：外面 10，縮進去 3，裡面就是 7。icons 可以不給。
func Pills(at *ui.Signal[int], label string, names []string, icons ...string) {
	g := ui.SegmentedBase(at)
	g.Group.Label(label).Style(s.Direction(s.Horizontal), s.Padding(3), s.Gap(2), s.Radius(10), s.Background(Them), s.NoShrink(true)).Children(func() {
		for i, n := range names {
			on := func() bool { return at.Get() == i }
			g.Segment().Label(n).Style(s.Direction(s.Horizontal), s.Gap(6), s.Height(28), s.Padding(0, 12), s.Radius(7), s.Align(s.Center), s.Justify(s.Center), Muted, Under(on), Press, Focus, s.Hover(s.TextColor(s.Palette.Text)),
				s.Checked(s.TextColor(s.Palette.Text), s.FontWeight(s.Medium))).Children(func() {
				ui.Show(on, func() {
					ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), Fill, s.Radius(7), s.Background(s.LightDark(s.Hex("#ffffff"), s.Hex("#46464d"))),
						s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.14)}), Moves(segPill{at}))
				})
				if i < len(icons) {
					Icon(icons[i], 15)
				}
				ui.Text(n).Style(s.SingleLine(true))
			})
		}
	})
}

// More 是「看全部」和「收起來」。
func More(open *ui.Signal[bool], text string) {
	ui.Row().Style(s.Margin(6, 0, 0, -9)).Children(func() {
		Act(s.Of(Ghost, s.Height(30), s.FontSize(13)), "", "").OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
			ui.Text(func() string {
				if open.Get() {
					return locales.UiShowLess()
				}
				return text
			})
		})
	})
}

// WarnBox 是要你注意、但不是出錯的一塊。用中性色，橘色只代表「你」。
var WarnBox = s.Of(s.Radius(10), s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong), s.Background(Side))

// Option 是設定的一列：左邊說明，右邊是開關或按鈕。
func Option(name, text string, control func()) {
	ui.Row().Style(s.Gap(24), s.Align(s.Center), s.Padding(16, 0), s.BorderWidth(1, 0, 0, 0), Line).Children(func() {
		ui.Column().Style(Rest, s.Gap(2)).Children(func() {
			ui.Text(name).Style(s.FontWeight(s.Medium))
			Para(text).Style(Muted, s.FontSize(13))
		})
		ui.Row().Style(s.NoShrink(true), s.Gap(8), s.Align(s.Center)).Children(control)
	})
}

func Small(look s.Attr) s.Attr { return s.Of(look, s.Height(30), s.FontSize(13)) }
