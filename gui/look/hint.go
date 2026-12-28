package look

import (
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 下面還有東西、要捲才看得到的時候，要讓人看得出來：底部淡出，加一顆「下面還有」。捲到底就收起來。

var (
	fade    = ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: s.Transparent, At: 0}, {Color: s.Palette.Background, At: 0.92}}}
	fadeTop = ui.LinearGradient{Angle: 0, Stops: fade.Stops}
	// HintIn 是提示浮上來的樣子
	HintIn = s.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 240 * Ms}, Opacity: true, Pose: true}), s.Enter(s.Opacity(0), s.Y(8)))
)

func below(st *ui.ScrollState) bool { return st.MaxY()-st.Y() > 4 }

// Scroller 是會捲的一塊。look 決定它佔多少地方，hints 是浮在底部的提示。
func Scroller(st *ui.ScrollState, look s.Attr, view func(sv ui.Element), hints func()) {
	ui.Column().Style(look, s.Position(s.Relative)).Children(func() {
		sv := ui.ScrollView().TrackScroll(st).Style(s.Grow(1), s.Shrink(1), s.MinHeight(0))
		view(sv)
		ui.Show(func() bool { return st.Y() > 4 }, func() { // 上面捲掉的淡出就好
			ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Height(28), ui.GradientFill(fadeTop), HintIn)
		})
		ui.Show(func() bool { return below(st) }, func() {
			ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(52), ui.GradientFill(fade), HintIn)
			ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(6), s.Justify(s.Center), HintIn).Children(hints)
		})
	})
}

// MorePill 是那顆提示，按了往下捲。中性色，橘色只代表「你」。
func MorePill(st *ui.ScrollState, text func() string) {
	ui.ButtonBase().Style(Chip, s.Gap(4), s.Height(28), s.Padding(0, 12, 0, 10), s.Radius(14), s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong)).OnClick(func() {
		st.ScrollTo(0, st.MaxY(), ui.Animation{Duration: 320 * Ms, Ease: ui.EaseOut})
	}).Children(func() {
		Icon("chevron-down", 15)
		ui.Text(text).Style(s.FontSize(13), s.FontFeatures("tnum"))
	})
}

// HiddenBelow 是一串訊息最後面有幾則還看不到。
func HiddenBelow(seen []ui.Reader[bool]) int {
	n := 0
	for i := len(seen) - 1; i >= 0 && !seen[i].Get(); i-- {
		n++
	}
	return n
}

func MoreText(n int) string {
	if n == 0 {
		return locales.UiMoreBelow()
	}
	return locales.UiMoreBelowN(n)
}
