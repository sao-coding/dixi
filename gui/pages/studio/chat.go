// Package studio 是做好的 AI：試聊、代筆、盲測、猜猜哪句是我、成品檔案。
package studio

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"dixi/gui/app"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/internal/core"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 跟 AI 版的自己聊天 ----------

// openers 是還沒聊過時的開場白，要叫的時候才取字，換語言才會跟著變。
func openers() []string {
	return []string{locales.ChatOpenerDoing(), locales.ChatOpenerWeekend(), locales.ChatOpenerTired(), locales.ChatOpenerFunny(), locales.ChatOpenerDinner()}
}

// relCode 是關係的代號，給句子挑說法用。
func relCode(r string) string {
	switch r {
	case chat.Family:
		return "family"
	case chat.Partner:
		return "partner"
	case chat.Work:
		return "work"
	}
	return "friend"
}

func ChatPage(a *app.App) {
	ready := func() bool { return a.Busy.Get() == "" && a.State.Get().Skill != "" }
	ui.Row().Style(look.Rest, s.Align(s.Stretch)).Children(func() {
		ui.Column().Style(look.Rest).Children(func() {
			a.Head(false, func() {
				look.MyFace(32)
				look.Heading(locales.ChatTitle(a.MeCode(), a.Whose()), func() string {
					st := a.State.Get()
					switch {
					case a.Busy.Get() != "":
						return locales.ChatMaking()
					case st.Skill == "":
						return locales.ChatNotMade()
					case len(st.Fixes) > 0:
						n, f := len(st.Examples()), len(st.Fixes)
						return locales.ChatLearnedFixed(n, fmt.Sprint(n), f, fmt.Sprint(f))
					}
					return locales.ChatLearned(len(st.Examples()), fmt.Sprint(len(st.Examples())))
				})
				ui.Show(func() bool { return ready() && !ghostOn(a) && a.Pretend.Get() == "" }, func() {
					ui.SelectNamed(a.Rel, chat.Relations, func(r string) string {
						return locales.ChatYouAre(relCode(r))
					}).Label(locales.ChatRoleLabel()).Style(s.NoShrink(true))
					ui.Watch(a.Rel.Get, func(_, _ string) { a.NewSession() })
				})
				ui.Show(func() bool { return ready() && !ghostOn(a) && len(a.Chat.Get()) > 0 }, func() { look.Tool(locales.ChatStartOver(), "rotate-ccw").OnClick(a.ResetChat) })
				ui.Show(func() bool { return ready() && ghostOn(a) && len(a.Pen.Chat.Get()) > 0 }, func() { look.Tool(locales.ChatStartOver(), "rotate-ccw").OnClick(a.ResetPen) })
			})
			a.Sheet(false, func() {
				ui.Show(ready, func() {
					modeRow(a)
					ui.Show(func() bool { return ghostOn(a) }, func() { writeRoom(a) }, func() { room(a) })
				}, func() { notYet(a) })
			})
		})
		a.Panel(locales.ChatYourVoice(), func() { learned(a) }, func() {
			ui.Show(func() bool { return a.State.Get().Skill != "" }, func() { a.MakeButton(s.Of(look.Plain, look.Rest)) })
		})
	})
}

func notYet(a *app.App) {
	ui.Column().Style(look.Rest, s.Align(s.Center), s.Justify(s.Center), s.Padding(24)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(360), s.Align(s.Center), s.Gap(16)).Children(func() {
			look.MyFace(64)
			ui.Show(func() bool { return a.Busy.Get() != "" }, func() {
				a.Working()
				look.Act(look.Ghost, locales.UiCancel(), "").OnClick(a.Stop)
			}, func() {
				ui.Column().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					ui.Text(locales.ChatCantTalk()).Style(look.H1)
					look.Para(locales.ChatCantTalkSub()).Style(look.Muted, s.TextAlign(s.Center))
				})
				a.MakeButton(look.Solid)
			})
		})
	})
}

func learned(a *app.App) {
	st := a.State.Peek()
	if st.Result == nil {
		return
	}
	ui.Show(a.Tune.Get, func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			ui.ProgressBar(-1.0).Label(locales.FileChecking())
			ui.Text(func() string {
				if step := a.TuneStep.Get(); step != "" {
					return step
				}
				return locales.FileCheckingSub()
			}).Style(look.Muted, s.FontSize(13), s.LineHeight(1.45))
		})
	})
	ui.Column().Style(s.Gap(16)).Children(func() {
		for _, f := range st.Result.Profile.Facts() {
			ui.Column().Style(s.Gap(1)).Children(func() {
				ui.Text(say.Ours(f.Title)).Style(look.Bold, s.LineHeight(1.5))
				ui.Text(say.Ours(f.Detail)).Style(look.Muted, s.FontSize(13), s.LineHeight(1.55))
			})
		}
	})
	ui.Show(func() bool { return len(a.State.Get().Fixes) > 0 }, func() {
		ui.Column().Style(s.Gap(12)).Children(func() {
			ui.Text(locales.ChatTaught()).Style(look.H2)
			ui.Dynamic(func() {
				fs := slices.Clone(a.State.Get().Fixes)
				slices.Reverse(fs)
				for _, f := range fs {
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text(locales.ChatThey(f.They)).Style(look.Muted, s.FontSize(13))
						ui.Text(locales.ChatYou(strings.ReplaceAll(f.Mine, "\n", locales.ChatLineSep()))).Style(s.TextColor(look.MeText))
					})
				}
			})
		})
	})
}

func pretendRow(a *app.App) {
	ids := ui.NewMemoFunc(func() []string {
		out := []string{""}
		for _, p := range core.PretendCandidates(a.State.Get(), a.Folk.Get()) {
			out = append(out, p.ID)
		}
		return out
	}, slices.Equal)
	nameOf := func(id string) string {
		if id == "" {
			return locales.ChatPretendNone()
		}
		if p := app.FindPerson(a.Folk.Get(), id); p != nil {
			return p.Name
		}
		return locales.ChatPretendNone()
	}
	ui.Watch(a.Pretend.Get, func(now, prev string) {
		if now == prev {
			return
		}
		if now != "" {
			if p := app.FindPerson(a.Folk.Peek(), now); p != nil {
				if p.Relation != "" {
					a.Rel.Set(p.Relation)
				} else {
					a.Rel.Set(chat.Friend)
				}
			}
		}
		a.ResetChat()
	})
	ui.Show(func() bool { return len(ids.Get()) > 1 }, func() {
		ui.Row().Style(s.Padding(8, 20), s.Gap(8), s.Align(s.Center), s.Wrap(true), s.NoShrink(true), s.BorderWidth(0, 0, 1, 0), look.Line).Children(func() {
			ui.Text(locales.ChatPretendLabel()).Style(look.Muted, s.FontSize(13), s.NoShrink(true))
			ui.SelectNamed(a.Pretend, ids, nameOf).Label(locales.ChatPretendLabel()).Style(s.NoShrink(true), s.MaxWidth(210))
			ui.Show(func() bool { return a.Pretend.Get() != "" }, func() {
				ui.Text(locales.ChatPretendNote()).Style(look.Muted, look.Tiny, s.NoShrink(true))
			})
		})
	})
}

func room(a *app.App) {
	pretendRow(a)
	var list *ui.ListElement[*app.Bubble, int]
	ui.Show(func() bool { return len(a.Chat.Get()) == 0 }, func() {
		ui.ScrollView().Style(look.Rest).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MinHeight(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(4), s.Padding(12, 20)).Children(func() {
				ui.Box().Style(s.Margin(0, 0, 8, 0)).Children(func() { look.MyFace(52) })
				ui.Text(locales.ChatSayHi()).Style(look.H1)
				ui.Text(func() string {
					if id := a.Pretend.Get(); id != "" {
						if p := app.FindPerson(a.Folk.Get(), id); p != nil {
							return locales.ChatPretendEmpty(relCode(p.Relation), p.Name)
						}
					}
					return locales.ChatRoles(relCode(a.Rel.Get()), a.MeCode(), a.Whose())
				}).Style(look.Muted, s.TextAlign(s.Center))
				ui.Row().Style(look.Wrap, s.Justify(s.Center), s.MaxWidth(420), s.Margin(12, 0, 0, 0)).Children(func() {
					for _, o := range openers() {
						look.Act(look.Chip, o, "").OnClick(func() { a.Draft.Set(o); a.Send() })
					}
				})
			})
		})
	}, func() {
		list = ui.List(a.Chat, func(b *app.Bubble) int { return b.ID }, func(b *app.Bubble, _ ui.ListRow) { bubbleRow(a, b) }).RowStyle(s.Padding(7, 20)).Style(look.Rest)
	})
	ui.Watch(func() string { // 有新訊息就捲到最下面
		bs := a.Chat.Get()
		if len(bs) == 0 {
			return ""
		}
		return fmt.Sprint(len(bs), len(bs[len(bs)-1].Text.Get()), bs[len(bs)-1].Done.Get())
	}, func(_, _ string) {
		if n := len(a.Chat.Peek()); n > 0 && list != nil && list.Valid() {
			list.ScrollTo(n-1, s.End)
		}
	})
	ui.Row().Style(s.Padding(8, 16, 16, 16), s.NoShrink(true)).Children(func() {
		ui.Row().Style(look.Rest, s.Height(46), s.Radius(23), s.Background(look.Them), s.Padding(0, 6, 0, 18), s.Gap(8), s.Align(s.Center)).Children(func() {
			in := ui.TextInputBase(a.Draft).Placeholder(locales.ChatPlaceholder()).OnSubmit(a.Send)
			in.Style(look.Rest, s.FontSize(15))
			in.Focus()
			ui.ButtonBase().Label(locales.ChatSend()).Tooltip(locales.ChatSend()).Disabled(func() bool { return a.Replying.Get() || strings.TrimSpace(a.Draft.Get()) == "" }).OnClick(a.Send).
				Style(s.Width(34), s.Height(34), s.Radius(17), s.Background(s.Palette.Text), s.TextColor(s.Palette.Background), look.Press).Children(func() { look.Icon("arrow-up", 18) })
		})
	})
}

func bubbleRow(a *app.App, b *app.Bubble) {
	in := s.Of()
	if time.Since(b.At) < time.Second { // 剛傳的才動，捲回去看舊的不動
		in = look.BubbleIn
	}
	if b.Mine { // 使用者扮演朋友，所以是灰的
		ui.Row().Style(in, s.Width(s.Fill), s.Justify(s.End)).Children(func() { ui.Text(b.Text).Selectable().Style(look.Bub) })
		return
	}
	ui.Row().Style(in, s.Width(s.Fill), s.Gap(10), s.Align(s.Start)).Children(func() {
		ui.Box().Style(s.Padding(5, 0, 0, 0)).Children(func() { look.MyFace(28) })
		ui.Column().Style(look.Rest, s.Gap(3), s.Align(s.Start)).Children(func() {
			ui.Dynamic(func() {
				t := b.Text.Get()
				if t == "" {
					look.Typing()
					return
				}
				for _, l := range strings.Split(t, "\n") {
					ui.Text(l).Selectable().Style(look.BubMe)
				}
			})
			ui.Show(func() bool { return b.Done.Get() && !b.Fixed.Get() }, func() {
				look.Act(s.Of(look.Ghost, s.Height(28), s.FontSize(13), s.Padding(0, 8)), locales.ChatNotMe(), "").OnClick(func() { a.Fixing.Set(b) })
			})
			ui.Show(b.Fixed, func() {
				ui.Row().Style(s.Gap(5), s.Align(s.Center), s.Height(28), s.Padding(0, 8), look.Muted, s.FontSize(13)).Children(func() { look.Icon("check", 14); ui.Text(locales.ChatFixed()) })
			})
		})
	})
}
