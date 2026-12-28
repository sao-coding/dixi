package app

import (
	"dixi/gui/look"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Head 是每一欄最上面那一條，直接放在底色上，可以拖著移動視窗。last 是最右邊那欄，要讓出視窗按鈕的位置。
func (a *App) Head(last bool, content func()) ui.Element {
	bar := a.C.TitleBar()
	return ui.Row().DragWindow().Style(s.Height(56), s.NoShrink(true), s.Gap(10), s.Align(s.Center), s.Dynamic(func() s.Attr {
		if last {
			return s.Padding(0, bar.Get().Right+14, 0, 22)
		}
		return s.Padding(0, 14, 0, 22)
	})).Children(content)
}

// Sheet 是正在看的內容：一張浮在底色上的紙。出錯的那一條放在紙的最上面。
// last 是最右邊那欄，要跟視窗邊留一條縫。
func (a *App) Sheet(last bool, content func()) {
	right := float32(0)
	if last {
		right = 8
	}
	ui.Column().Style(look.Rest, look.Paper, s.Margin(0, right, 8, 0)).Children(func() {
		a.Notice()
		content()
	})
}

// Notice 是出錯時的一條。
func (a *App) Notice() {
	ui.Show(func() bool { return a.Err.Get() != "" }, func() {
		ui.Row().Style(look.Unfold, s.Padding(10, 12, 10, 20), s.Gap(16), s.Align(s.Center), s.NoShrink(true), s.Background(s.Palette.Danger), s.TextColor(s.Hex("#ffffff"))).Children(func() {
			ui.Text(a.Err).Style(look.Rest, s.LineHeight(1.5))
			white := s.TextColor(s.Hex("#ffffff"))
			look.Act(s.Of(look.Ghost, white, s.Background(s.RGBA(255, 255, 255, 0.16)), s.Hover(s.Background(s.RGBA(255, 255, 255, 0.28)), white)), locales.ShellGotIt(), "").OnClick(func() { a.Err.Set("") })
		})
	})
}

func (a *App) Working() {
	ui.Column().Style(s.Gap(12), s.Width(s.Fill)).Children(func() {
		ui.Text(a.Busy).Style(look.Bold)
		ui.ProgressBar(a.Part).Label(locales.ShellProgress())
	})
}

// Panel 是最右邊的資訊欄，跟清單一樣放在底色上。
func (a *App) Panel(name string, content, bottom func()) {
	ui.Column().Style(s.Width(292), s.NoShrink(true), s.Height(s.Fill)).Children(func() {
		a.Head(true, func() { ui.Text(name).Style(look.H2, look.Rest, look.One) })
		ui.ScrollView().Style(look.Rest).Children(func() { ui.Column().Style(s.Padding(8, 20, 20, 20), s.Gap(26)).Children(content) })
		if bottom != nil {
			ui.Row().Style(s.Padding(12, 20, 16, 20), s.NoShrink(true)).Children(bottom)
		}
	})
}

// MeCode 給句子挑「我」還是別人的名字。
func (a *App) MeCode() string {
	if a.State.Peek().Target == "" {
		return "yes"
	}
	return "no"
}

// Say 在上面跳一句話。新的蓋掉舊的，不疊成一排。
func (a *App) Say(msg string) { a.C.AddToast(ui.Toast{ID: "say", Title: msg}) }

// Neutral 裡面的內建元件選到時用黑白，不用橘色，橘色只代表你。
func (a *App) Neutral(fn func()) {
	ui.Themed(func() *ui.Theme {
		was := a.C.Theme()
		t := *was.WithAccent(was.Text)
		t.AccentText, t.InactiveAccent = was.Background, s.Color{}
		return &t
	}).Style(s.Background(s.Transparent)).Children(fn)
}

func (a *App) MakeButton(attr s.Attr) ui.Element {
	return ui.ButtonBase().Style(attr).Disabled(func() bool { return a.Busy.Get() != "" }).OnClick(func() { a.Asking.Set(true) }).Children(func() {
		ui.Text(func() string {
			if a.State.Get().Skill != "" {
				return locales.ShellMakeAgain()
			}
			return locales.ShellMake(a.MeCode(), a.Whose())
		})
	})
}
