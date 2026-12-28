package settings

import (
	"dixi/locales"
	"fmt"
	"slices"
	"strings"
	"time"

	"dixi/gui/app"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/chat"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 怎樣才不算的代號。
const (
	partly = "partly"
	wholly = "wholly"
)

func howName(how string) string {
	if how == wholly {
		return locales.MuteWholly()
	}
	return locales.MutePartly()
}

// 為什麼認得出來是 internal/ 的中文，顯示時才換字。指名的那一句放最後面比。
var _ = say.Hear(
	say.As("共同珍藏的通知", say.Just(locales.MuteWhySaved)),
	say.As("分享限時動態的通知", say.Just(locales.MuteWhyStory)),
	say.As("勿擾模式的提示", say.Just(locales.MuteWhyQuiet)),
	say.As("其他系統提示", say.Just(locales.MuteWhyOther)),
	say.As("商家的自動回覆", say.Just(locales.MuteWhyShop)),
	say.As("遊戲的通知", say.Just(locales.MuteWhyGame)),
	say.As("群組變動的通知", say.Just(locales.MuteWhyGroup)),
	say.As("通話的通知", say.Just(locales.MuteWhyCall)),
	say.As("提醒的通知", say.Just(locales.MuteWhyAlarm)),
	say.As("你的自動回覆", say.Just(locales.MuteWhyYours)),
	say.As("%s的自動回覆", func(v []string) string { return locales.MuteWhyTheirs(v[0]) }),
)

// MuteDialog 讓使用者決定哪些訊息不是自己講的話：自動認出來的可以放回去，漏掉的可以自己加。
func MuteDialog(a *app.App, box s.Attr) {
	ui.DialogFor(a.Mute, func(m *app.Muting, panel ui.Element) {
		panel.Label(locales.MuteTitle()).Style(box, s.Width(640), s.MaxWidth(640), s.Height(660), look.Low, s.Padding(0), s.Gap(0))
		now, maybe := ui.NewSignalFunc[[]chat.Muted](nil, nil), ui.NewSignalFunc[[]chat.Muted](nil, nil)
		loading, fail := ui.NewSignal(true), ui.NewSignal("")
		load := func() {
			go func() {
				n, x, err := a.Core.Muted()
				a.Post(func() {
					if a.Calc.Peek() { // 又改了，等算完再換
						return
					}
					loading.Set(false)
					if err != nil {
						fail.Set(say.Err(err))
						return
					}
					now.Set(n)
					maybe.Set(x)
				})
			}()
		}
		if !a.Calc.Peek() {
			load()
		}
		ui.Watch(a.Calc.Get, func(on, _ bool) {
			if !on {
				load()
			}
		})
		change := func(fn func(*chat.Mute)) { a.Recount(func() error { return a.Core.SetMute(fn) }) }
		add := func(r chat.Rule, n, mine int) {
			if !slices.ContainsFunc(now.Peek(), func(x chat.Muted) bool { return x.Rule != nil && x.Rule.Same(r) }) {
				now.Set(append([]chat.Muted{{Text: r.Text, Rule: &r, N: n, Mine: mine}}, now.Peek()...))
			}
			change(func(m *chat.Mute) {
				if !slices.ContainsFunc(m.Rules, r.Same) {
					m.Rules = append([]chat.Rule{r}, m.Rules...)
				}
			})
			a.Say(locales.MuteAdded())
		}
		keep := func(id string, on bool) {
			change(func(m *chat.Mute) {
				m.Keep = slices.DeleteFunc(m.Keep, func(k string) bool { return k == id })
				if on {
					m.Keep = append(m.Keep, id)
				}
			})
		}

		ui.Column().Style(s.Padding(20, 14, 16, 22), s.Gap(14), s.BorderWidth(0, 0, 1, 0), look.Line, s.NoShrink(true)).Children(func() {
			ui.Row().Style(s.Gap(12), s.Align(s.Start)).Children(func() {
				ui.Column().Style(look.Rest, s.Gap(3)).Children(func() {
					ui.Text(locales.MuteTitle()).Style(look.H1, s.FontSize(18))
					look.Para(locales.MuteAbout()).Style(look.Muted, s.FontSize(13))
				})
				look.Tool(locales.UiClose(), "x").OnClick(func() { a.Mute.Set(nil) })
			})
			muteForm(a, m.Text, add)
		})
		ui.ScrollView().Style(look.Rest).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(20, 22, 28, 22), s.Gap(26)).Children(func() {
				ui.Show(loading.Get, func() { ui.Text(locales.MuteLooking()).Style(look.Muted) })
				ui.Show(func() bool { return fail.Get() != "" }, func() { ui.Text(fail).Style(s.TextColor(s.Palette.Danger)) })
				part := func(name, sub string, list func() []chat.Muted, row func(chat.Muted)) {
					ui.Show(func() bool { return len(list()) > 0 }, func() {
						ui.Column().Style(s.Width(s.Fill)).Children(func() {
							charts.Section(name, sub)
							ui.For(list, func(x chat.Muted) string {
								if x.Rule != nil {
									return fmt.Sprint(x.Rule.Whole, x.Rule.Text, x.N)
								}
								return fmt.Sprint(x.ID, x.Kept, x.N)
							}, row)
						})
					})
				}
				only := func(mine bool) func() []chat.Muted {
					return func() []chat.Muted {
						return slices.DeleteFunc(slices.Clone(now.Get()), func(x chat.Muted) bool { return (x.Rule != nil) != mine })
					}
				}
				part(locales.MuteYours(), "", only(true), func(x chat.Muted) {
					why := howName(partly)
					if x.Rule.Whole {
						why = howName(wholly)
					}
					mutedRow(x, why, func() {
						look.Act(look.Small(look.Plain), locales.MuteRemove(), "").Label(locales.MuteRemoveText(x.Text)).OnClick(func() {
							now.Set(slices.DeleteFunc(slices.Clone(now.Peek()), func(y chat.Muted) bool { return y.Rule != nil && y.Rule.Same(*x.Rule) }))
							change(func(m *chat.Mute) { m.Rules = slices.DeleteFunc(m.Rules, x.Rule.Same) })
						})
					})
				})
				part(locales.MuteMaybe(), locales.MuteMaybeSub(), func() []chat.Muted { return maybe.Get()[:min(len(maybe.Get()), 3)] }, func(x chat.Muted) { // 一次問三句，答完再補
					gone := func() {
						maybe.Set(slices.DeleteFunc(slices.Clone(maybe.Peek()), func(y chat.Muted) bool { return y.ID == x.ID }))
					}
					mutedRow(x, "", func() {
						look.Act(look.Small(look.Ghost), locales.MuteNo(), "").Label(locales.MuteNotAuto(x.Text)).OnClick(func() { gone(); keep(x.ID, true) })
						look.Act(look.Small(look.Plain), locales.MuteYes(), "").Label(locales.MuteSkipText(x.Text)).OnClick(func() { gone(); add(chat.Rule{Text: x.Text}, x.N, x.Mine) })
					})
				})
				part(locales.MuteFound(), locales.MuteFoundSub(), only(false), func(x chat.Muted) {
					label := locales.MuteCount()
					if x.Kept {
						label = locales.MuteSkip()
					}
					mutedRow(x, say.Ours(x.Why), func() {
						look.Act(look.Small(look.Plain), label, "").Label(locales.MuteButtonTell(label, say.Ours(x.Why))).OnClick(func() {
							l := slices.Clone(now.Peek())
							for i := range l {
								if l[i].Rule == nil && l[i].ID == x.ID {
									l[i].Kept = !x.Kept
								}
							}
							now.Set(l)
							keep(x.ID, !x.Kept)
						})
					})
				})
				ui.Show(func() bool { return !loading.Get() && fail.Get() == "" && len(now.Get())+len(maybe.Get()) == 0 }, func() {
					look.Para(locales.MuteNone()).Style(look.Muted)
				})
			})
		})
	})
}

// mutedRow 是一種不算的訊息：內容、為什麼、有幾則。
func mutedRow(x chat.Muted, why string, control func()) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(18), s.Align(s.Center), s.Padding(12, 0), s.BorderWidth(0, 0, 1, 0), look.Line).Children(func() {
		ui.Column().Style(look.Rest, s.Gap(3), s.When(x.Kept, s.Of(s.Opacity(0.55)))).Children(func() {
			text := strings.Join(strings.Fields(x.Text), " ")
			t := ui.Text(text).Style(s.MaxLines(2), s.LineHeight(1.5))
			if len([]rune(text)) > 50 { // 放不下的才需要滑過去看
				t.Tooltip(x.Text)
			}
			var out []string
			if why != "" {
				out = append(out, why)
			}
			out = append(out, howMany(x.N, x.Mine))
			if x.Kept {
				out = append(out, locales.MuteCounted())
			}
			line := out[0]
			for _, x := range out[1:] {
				line = locales.UiJoin(line, x)
			}
			ui.Text(line).Style(look.Muted, look.Tiny)
		})
		ui.Row().Style(s.NoShrink(true), s.Gap(4)).Children(control)
	})
}

func howMany(n, mine int) string {
	if n == 0 {
		return locales.MuteNoMatch()
	}
	switch mine {
	case n:
		return locales.MuteMine(say.MsgsRound(n))
	case 0:
		return locales.MuteTheirs(say.MsgsRound(n))
	}
	return locales.MuteMixed(say.MsgsRound(n), say.MsgsRound(mine))
}

// muteForm 打一段字，先看會去掉哪些，再決定要不要加。
func muteForm(a *app.App, text string, add func(r chat.Rule, n, mine int)) {
	type looked struct {
		r   chat.Rule
		m   chat.Match
		err string
	}
	q, how, got := ui.NewSignal(text), ui.NewSignal(partly), ui.NewSignalFunc[*looked](nil, nil)
	rule := func() chat.Rule { return chat.Rule{Text: strings.TrimSpace(q.Peek()), Whole: how.Peek() == wholly} }
	var wait func()
	check := func() {
		r := rule()
		if r.Text == "" {
			got.Set(nil)
			return
		}
		go func() {
			m, err := a.Core.TryMute(r)
			a.Post(func() {
				if r != rule() {
					return
				}
				x := &looked{r: r, m: m}
				if err != nil {
					x.err = say.Err(err)
				}
				got.Set(x)
			})
		}()
	}
	check()
	later := func(_, _ string) {
		got.Set(nil)
		if wait != nil {
			wait()
		}
		wait = a.C.After(180*time.Millisecond, check)
	}
	ui.Watch(q.Get, later)
	ui.Watch(how.Get, later)
	ready := func() bool { x := got.Get(); return x != nil && x.m.N > 0 }
	put := func() {
		if x := got.Peek(); x != nil && x.m.N > 0 {
			q.Set("")
			add(x.r, x.m.N, x.m.Mine)
		}
	}
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(0, 8, 0, 0)).Children(func() {
		ui.TextInput(q).Placeholder(locales.MutePlaceholder()).OnSubmit(put).Label(locales.MuteField()).Style(look.Rest, s.Height(34)).Focus()
		ui.SelectNamed(how, []string{partly, wholly}, howName).Label(locales.MuteHow()).Style(s.Width(156), s.MinWidth(0), s.Height(34), s.FontSize(13))
		look.Act(look.Solid, locales.MuteSkip(), "").Disabled(func() bool { return !ready() }).OnClick(put)
	})
	ui.Show(func() bool { return strings.TrimSpace(q.Get()) != "" }, func() {
		ui.DynamicOn(got.Get, func(x *looked) {
			ui.Column().Style(s.Gap(6), s.Margin(0, 8, 0, 0), s.Padding(12, 14), s.Radius(10), s.Background(look.Side)).Children(func() {
				switch {
				case x == nil:
					ui.Text(locales.MuteSearching()).Style(look.Muted, s.FontSize(13))
				case x.err != "":
					ui.Text(x.err).Style(s.TextColor(s.Palette.Danger), s.FontSize(13))
				case x.m.N == 0:
					ui.Text(locales.MuteNothing()).Style(look.Muted, s.FontSize(13))
				default:
					ui.Text(locales.MuteWould(howMany(x.m.N, x.m.Mine))).Style(s.FontSize(13), s.FontWeight(s.Medium))
					for _, l := range x.m.Samples {
						ui.Row().Style(s.Gap(12)).Children(func() {
							attr, who := s.Of(look.Rest, look.One, s.FontSize(13)), l.Who
							if l.Me {
								attr, who = s.Of(attr, s.TextColor(look.MeText)), locales.NameYou()
							}
							ui.Text(strings.Join(strings.Fields(l.Text), " ")).Style(attr)
							ui.Text(locales.UiJoin(who, say.Day(l.T))).Style(look.Muted, look.Tiny, look.One, s.MaxWidth(180), s.NoShrink(true))
						})
					}
				}
			})
		})
	})
}
