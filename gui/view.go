package gui

import (
	"dixi/gui/app"
	"dixi/gui/look"
	"dixi/gui/pages/find"
	"dixi/gui/pages/habits"
	"dixi/gui/pages/imports"
	"dixi/gui/pages/people"
	"dixi/gui/pages/review"
	"dixi/gui/pages/settings"
	"dixi/gui/pages/studio"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func View(a *app.App) {
	a.C = ui.Current()
	a.C.SetThemes(look.Themes())
	if look.KeepMotion() {
		a.C.SetMotion(ui.MotionFull)
	}
	still := ui.Untrack(a.C.Preferences).ReduceMotion && !look.KeepMotion()
	if still { // 不想看動畫的人直接進去
		a.C.Post(func() { a.Splash.Set(false) })
	}
	a.Refresh()
	settings.AutoUpdate(a)
	ui.Show(func() bool { return a.State.Get().Result == nil }, func() { imports.Welcome(a) }, func() {
		ui.DynamicOn(func() string { return a.State.Get().Target }, func(string) { screen(a) })
	})
	toasts()
	dialogs(a)
	habits.PastedDialog(a)
	ui.Show(func() bool { return a.Splash.Get() && !still }, func() { splash(a) })
}

func screen(a *app.App) {
	func() {
		ui.Shortcut(ui.Cmd, ui.KeyF, a.GoFind)
		ui.Box().Style(look.Fill, s.Position(s.Absolute), s.Left(0), s.Top(0), s.Background(look.Base))
		ui.Row().Style(look.Fill, s.Align(s.Stretch), look.PageIn).Children(func() {
			ui.Show(func() bool { return people.SidebarOn(a) }, func() { sidebar(a) })
			ui.Column().Style(look.Rest, s.Height(s.Fill)).Children(func() {
				ui.DynamicOn(a.Page.Get, func(p string) {
					ui.Column().Style(look.Rest, s.Width(s.Fill), look.PageIn).Children(func() {
						switch p {
						case "talk":
							ui.DynamicOn(a.Who.Get, func(id string) { ui.Column().Style(look.Rest, look.PageIn).Children(func() { people.TalkPage(a, id) }) })
						case "find":
							find.Page(a)
						case "server":
							people.ServerPage(a)
						case "year":
							review.Page(a)
						case "chat":
							studio.ChatPage(a)
						case "quiz":
							studio.QuizPage(a)
						case "file":
							studio.FilePage(a)
						case "import":
							imports.Page(a)
						case "settings":
							settings.Page(a)
						default:
							habits.Page(a)
						}
					})
				})
			})
		})
	}()
}
