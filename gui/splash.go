package gui

import (
	"time"

	"dixi/gui/app"
	"dixi/gui/charts"
	"dixi/gui/look"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// splash 是打開 Dixi 時蓋住整個視窗的開場：標誌在正中央彈出來、歪頭眨眼，
// 再縮小飛到左上角的標誌上，底色同時退掉，露出後面的畫面。按一下可以跳過。
func splash(a *app.App) {
	const size = 168
	at := look.Ms
	move := ui.Animation{Duration: 520 * at, Ease: ui.CubicBezier(0.6, 0, 0.15, 1)}
	fade := func(v float32, d time.Duration) *ui.Animated {
		return ui.NewAnimated(v, ui.Animation{Duration: d, NonMotion: true})
	}
	x, y, scale := ui.NewAnimated(0, move), ui.NewAnimated(0, move), ui.NewAnimated(1, move)
	back, mark, word := fade(1, 420*at), fade(1, 300*at), fade(0, 260*at)
	wink := ui.NewSignal(false)

	left := false
	leave := func() {
		if left {
			return
		}
		left = true
		wink.Set(false)
		word.Set(0)
		back.Set(0)
		if a.State.Peek().Result != nil { // 有側邊欄才有地方飛
			w := a.C.Size().Peek()
			x.Set(18 + 40/2 - w.Width/2) // 左上角標誌的中心
			y.Set(56/2 - w.Height/2)
			scale.Set(float32(charts.BrandMark) / size)
		} else {
			mark.Set(0)
		}
		a.C.After(540*at, func() { a.Splash.Set(false) })
	}
	a.C.After(850*at, func() { word.Set(1) })
	a.C.After(1250*at, func() { wink.Set(true) })
	a.C.After(1950*at, func() { wink.Set(false) })
	a.C.After(2150*at, leave)

	ui.Box().Style(look.Fill, s.Position(s.Absolute), s.Left(0), s.Top(0), s.Align(s.Center), s.Justify(s.Center)).OnClick(leave).Children(func() {
		ui.Box().Style(look.Fill, s.Position(s.Absolute), s.Left(0), s.Top(0), s.Background(look.Base), ui.LiveOpacity(back))
		ui.Box().Style(s.NoShrink(true), ui.LivePose(ui.AnimatedPose{X: x, Y: y, Scale: scale}), ui.LiveOpacity(mark)).Children(func() {
			charts.LogoMark(size, wink, true)
		})
		// 字標不佔位置，標誌才會在正中央
		ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(s.Percent(50)), s.Margin(size/2+28, 0, 0, 0), s.Justify(s.Center), ui.LiveOpacity(word)).Children(func() {
			charts.Wordmark(48)
		})
	})
}
