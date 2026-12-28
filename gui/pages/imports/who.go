package imports

import (
	"cmp"
	"slices"
	"strings"

	"dixi/gui/app"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/internal/core"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// NeedDialog 問哪個是你。只有 Discord 的人匯入後，要先選了才算得出東西。
func NeedDialog(a *app.App, box, right s.Attr) {
	ui.DialogFor(a.Need, func(n *tone.NeedMe, panel ui.Element) {
		title := locales.ImportWhoTitle(say.SourceName(n.Source))
		panel.Label(title).Style(box, s.Width(440))
		ui.Text(title).Style(look.H1, s.FontSize(18))
		look.Para(locales.ImportWhoText())
		who := ui.NewSignal("")
		pickMe(a, n.Source, who.Get, func(x string) { who.Set(x) }).Style(s.Width(s.Fill))
		ui.Row().Style(right).Children(func() {
			look.Act(look.Plain, locales.UiCancel(), "").OnClick(func() { a.Need.Set(nil) })
			look.Act(look.Solid, locales.ImportThatsMe(), "").Disabled(func() bool { return who.Get() == "" }).OnClick(func() {
				me := who.Peek()
				a.Need.Set(nil)
				a.Analyze(nil, func() error { return a.Core.SetMe(n.Source, me) })
			})
		})
	})
}

// whoAmI 選某個平台上哪個是你。
func whoAmI(a *app.App, r *tone.Result, source string) ui.Element {
	return pickMe(a, source, func() string { return r.Me[source] }, func(x string) {
		if x != r.Me[source] {
			a.Analyze(nil, func() error { return a.Core.SetMe(source, x) })
		}
	})
}

// pickMe 是可以搜尋的選單，列出這個平台每一個說過話的人。
// 不能只列話多的：在大伺服器只講過一句的人也要找得到自己。
func pickMe(a *app.App, source string, now func() string, pick func(string)) ui.Element {
	open := ui.NewSignal(false)
	label := locales.ImportYouOn(say.SourceName(source))
	b := ui.ButtonBase().Label(func() string { return locales.ImportPickNow(label, cmp.Or(now(), locales.ImportPickYou())) }).
		Style(look.Chip, s.Height(34), s.Padding(0, 10, 0, 12), s.Gap(8), s.Width(200)).
		OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
		ui.Text(func() string { return cmp.Or(now(), locales.ImportPickYou()) }).Style(look.Rest, look.One, s.FontSize(13))
		look.Icon("chevron-down", 14).Style(look.Muted)
	})
	ui.Popover(b, open, func(p ui.Element) { mePopover(a, p, open, source, label, now, pick) })
	return b
}

func mePopover(a *app.App, p ui.Element, open *ui.Signal[bool], source, label string, now func() string, pick func(string)) {
	p.Label(label).Style(s.Width(340), s.Height(400), s.MaxHeight(s.Percent(72)), s.Padding(0), s.Radius(12), s.Background(s.Palette.Background), s.Gap(0), look.Low)
	q, all, busy := ui.NewSignal(""), ui.NewSignalFunc[[]core.Speaker](nil, nil), ui.NewSignal(true)
	go func() { // 紀錄可能要重讀，幾十萬則要一兩秒
		got, err := a.Core.Speakers(source)
		a.Post(func() {
			all.Set(got)
			busy.Set(false)
			if err != nil {
				a.Err.Set(say.Err(err))
			}
		})
	}()
	ui.Column().Style(s.Padding(12, 12, 10, 12), s.NoShrink(true), s.BorderWidth(0, 0, 1, 0), look.Line).Children(func() {
		ui.SearchField(q).Placeholder(locales.ImportFindYou()).Label(locales.ImportFindYou()).Style(s.Width(s.Fill), s.Background(look.Them), s.BorderWidth(0), s.Radius(8)).Focus()
	})
	ui.List(func() []core.Speaker {
		k := strings.ToLower(strings.TrimSpace(q.Get()))
		return slices.DeleteFunc(slices.Clone(all.Get()), func(x core.Speaker) bool { return !x.Has(k) })
	}, func(x core.Speaker) string { return x.Name }, func(x core.Speaker, _ ui.ListRow) {
		ui.Row().Role(ui.RoleButton).Focusable().Label(locales.ImportPickRow(x.Name)).
			Style(s.Width(s.Fill), s.Height(52), s.Padding(0, 10), s.Gap(11), s.Align(s.Center), s.Radius(9),
				s.Hover(s.Background(look.Hover)), look.Press, s.When(func() bool { return now() == x.Name }, s.Background(look.OnC))).
			OnClick(func() {
				open.Set(false)
				pick(x.Name)
			}).Children(func() {
			look.Face(x.Name, x.Name, 32)
			ui.Column().Style(look.Rest).Children(func() {
				ui.Text(x.Name).Style(look.One, s.FontWeight(s.Medium))
				sub := say.Msgs(x.N)
				if x.Says != "" {
					sub += " · " + x.Says
				}
				ui.Text(sub).Style(look.One, look.Muted, look.Tiny)
			})
		})
	}).EstimatedRowHeight(52).RowStyle(s.Padding(0, 6)).Style(look.Rest, s.Padding(6, 0)).Children(func() {
		ui.Text(func() string {
			if busy.Get() {
				return locales.PeopleSearching()
			}
			return locales.ImportNoSuch()
		}).Style(look.Muted, s.Padding(16, 12))
	})
}

const notMe = "-" // 使用者說先不用這個平台

// AskWho 問某個平台上哪個是你。Discord 和只有群組的 LINE，匯出檔裡看不出來，只能用問的。一次問一個。
func AskWho(a *app.App, r *tone.Result) {
	i := slices.IndexFunc(r.Sources, func(x tone.Source) bool {
		return chat.InfoOf(x.Name).Ask && r.Me[x.Name] == "" && a.Settings.Peek().Me[x.Name] != notMe
	})
	if i < 0 || a.State.Peek().Target != "" {
		return
	}
	src, what := r.Sources[i].Name, "chat"
	if src == chat.DiscordSource {
		what = "channel"
	}
	shut := ui.NewSignal(false)
	ui.Show(func() bool { return !shut.Get() }, func() {
		ui.Row().Style(s.Padding(14, 18), s.Gap(12), s.Align(s.Center), s.Radius(12), s.Background(look.Side), s.Margin(0, 0, -16, 0)).Children(func() {
			ui.Column().Style(look.Rest, s.Gap(1)).Children(func() {
				ui.Text(locales.ImportWhoTitle(say.SourceName(src))).Style(look.Bold)
				ui.Text(locales.ImportNeedMe(r.Sources[i].Convs, what)).Style(look.Muted, s.FontSize(13))
			})
			whoAmI(a, r, src).Style(s.Width(200))
			look.Act(look.Ghost, locales.ImportNotNow(), "").OnClick(func() {
				shut.Set(true)
				if err := a.Core.SetMe(src, notMe); err != nil {
					a.Err.Set(say.Err(err))
				}
				a.Settings.Set(a.Core.Settings())
			})
		})
	})
}
