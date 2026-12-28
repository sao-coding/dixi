package settings

import (
	"context"
	"log"
	"slices"

	"dixi/gui/app"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/ai"
	"dixi/internal/claudecli"
	"dixi/internal/core"
	"dixi/locales"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 設定裡跟 AI 有關的：用哪一個、它在哪裡、用哪個模型。

// 模型清單裡帶中文的名稱，畫面上換成介面的語言。
var _ = say.Hear(
	say.As("Claude Haiku（最快）", say.Just(locales.AiHaiku)),
	say.As("Claude Opus（寫得最細）", say.Just(locales.AiOpus)),
)

func aiAbout(id string) string {
	switch id {
	case ai.Antigravity:
		return locales.AiAboutAntigravity()
	case ai.Claude:
		return locales.AiAboutClaude()
	}
	return ""
}

// useAI 換一個 AI，下一句話就用新的。正在回的那一句先講完。
func useAI(a *app.App, id string) {
	a.Setting(func(x *core.Settings) { x.AI = id })
	a.NewSession()
	a.RenewPen()
}

// setClaude 記下手動選的 claude 位置，空的是改回自動找。
func setClaude(a *app.App, path string) {
	a.Setting(func(x *core.Settings) { x.ClaudePath = path })
	a.NewSession()
	a.RenewPen()
}

// foundAI 是每一種 AI 的程式在哪裡，空字串是找不到。
func foundAI(a *app.App) map[string]string {
	out := map[string]string{}
	for _, id := range ai.IDs {
		out[id] = ai.New(id, a.Settings.Peek().ClaudePath).Find()
	}
	return out
}

func aiOptions(a *app.App) {
	found := ui.NewSignalFunc(foundAI(a), nil)
	now := func() string { return a.Settings.Get().Provider().ID() }
	ui.Column().Style(s.Gap(10), s.Padding(16, 0), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
		ui.Text(locales.AiWhich()).Style(s.FontWeight(s.Medium))
		ui.Row().Role(ui.RoleRadioGroup).Label(locales.AiWhich()).Style(s.Gap(10), s.Align(s.Stretch)).Children(func() {
			for _, id := range ai.IDs {
				name := ai.New(id, "").Name()
				on := func() bool { return now() == id }
				has := func() bool { return found.Get()[id] != "" }
				ui.ButtonBase().Role(ui.RoleRadio).Label(name).Checked(on).
					Style(s.Direction(s.Vertical), s.Align(s.Start), s.Justify(s.Start), s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(6), s.Padding(14, 16), s.Radius(12), s.BorderWidth(2), look.Line, s.Hover(s.Background(look.Hover)), look.Press, look.Focus,
						s.When(on, s.Of(s.BorderColor(s.Palette.Text)))).
					OnClick(func() {
						if !on() {
							useAI(a, id)
						}
					}).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Text(name).Style(look.Rest, look.Bold, look.One)
						// 選中的打勾。橘色只代表你，這裡用文字色
						ui.Show(on, func() { look.Icon("check", 16) })
					})
					look.Para(aiAbout(id)).Style(look.Muted, s.FontSize(13))
					ui.Show(has, func() {
						ui.Text(locales.AiInstalled()).Style(look.Muted, look.Tiny)
					}, func() {
						ui.Text(locales.AiNotFound()).Style(look.Tiny, look.Bold, s.TextColor(s.Palette.Danger))
					})
				})
			}
		})
		ui.Show(func() bool { return found.Get()[now()] == "" }, func() {
			ui.Text(func() string { return say.Err(a.Settings.Get().Provider().Missing()) }).Style(s.FontSize(13), s.LineHeight(1.6), s.TextColor(s.Palette.Danger))
		})
	})
	ui.Show(func() bool { return now() == ai.Claude }, func() {
		look.Option(locales.AiClaudeWhere(), locales.AiClaudeWhereSub(), func() {
			look.Act(look.Plain, locales.AiChoose(), "folder-open").Label(locales.AiChooseLabel()).OnClick(func() { pickClaude(a, func() { found.Set(foundAI(a)) }) })
			ui.Show(func() bool { return a.Settings.Get().ClaudePath != "" }, func() {
				look.Act(look.Plain, locales.AiAutoFind(), "").OnClick(func() { setClaude(a, ""); found.Set(foundAI(a)) })
			})
		})
		ui.Show(func() bool { return found.Get()[ai.Claude] != "" }, func() {
			ui.Text(func() string { return found.Get()[ai.Claude] }).Style(look.Muted, look.Tiny, s.Margin(-6, 0, 12, 0))
		})
	})
	// 兩個 AI 的模型各記各的，換的時候整組重做
	ui.Show(func() bool { return now() == ai.Claude }, func() { modelOptions(a) }, func() { modelOptions(a) })
}

func pickClaude(a *app.App, done func()) {
	go func() {
		ps, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: locales.AiPickTitle(), Filters: []mygo.FileFilter{{Name: "Claude Code", Extensions: []string{"exe", "cmd"}}}})
		if err != nil || len(ps) == 0 {
			return
		}
		ok := claudecli.Is(ps[0])
		a.Post(func() {
			if !ok {
				a.Err.Set(locales.AiNotClaude())
				return
			}
			setClaude(a, ps[0])
			done()
		})
	}()
}

func modelOptions(a *app.App) {
	p := a.Settings.Peek().Provider()
	known := p.Known()
	models := ui.NewSignalFunc(known, nil)
	if len(known) == 0 { // 要問程式才知道的，在背景問
		go func() {
			ms, err := p.Models(context.Background())
			if err != nil {
				log.Print(err) // 查不到清單時，至少還能用現在這個
			}
			a.Post(func() { models.Set(ms) })
		}()
	}
	pick := func(name, text string, get func(core.Settings) string, put func(*core.Settings, string)) {
		at := ui.NewSignal(get(a.Settings.Peek()))
		ui.Watch(at.Get, func(now, _ string) {
			a.Setting(func(x *core.Settings) { put(x, now) })
			a.NewSession()
			a.RenewPen()
		})
		look.Option(name, text, func() {
			ids := ui.NewMemoFunc(func() []string {
				out := []string{at.Peek()}
				for _, m := range models.Get() {
					if !slices.Contains(out, m.ID) {
						out = append(out, m.ID)
					}
				}
				slices.Sort(out)
				return out
			}, slices.Equal)
			ui.SelectNamed(at, ids, func(id string) string {
				if ms := models.Get(); slices.ContainsFunc(ms, func(m ai.Model) bool { return m.ID == id }) {
					return say.Ours(ms[slices.IndexFunc(ms, func(m ai.Model) bool { return m.ID == id })].Name)
				}
				return id
			}).Label(name).Style(s.Width(230))
		})
	}
	pick(locales.AiWriter(), locales.AiWriterSub(), core.Settings.WriterModel, (*core.Settings).SetWriter)
	pick(locales.AiChatter(), locales.AiChatterSub(), core.Settings.ChatterModel, (*core.Settings).SetChatter)
}
