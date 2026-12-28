package gui

import (
	"fmt"
	"strings"

	"dixi/gui/app"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/pages/people"
	"dixi/gui/say"
	"dixi/internal/store"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 左邊的列表 ----------

type sideRow struct {
	key  string
	kind int // 0：挑出的對話，1：小標，2：其他聊天對象
	p    app.Person
	t    tone.Thread
}

func sidebar(a *app.App) {
	made := func() bool { return a.State.Get().Skill != "" }
	at := func(p string) func() bool { // 伺服器是從「說話習慣」進去的
		return func() bool { now := a.Page.Get(); return now == p || p == "tone" && now == "server" }
	}
	row := s.Of(s.Padding(0, 10), s.Gap(11), s.Align(s.Center), s.Radius(9), s.NoShrink(true), s.Hover(s.Background(look.Hover)), look.Press)
	picked := s.Of(s.Background(look.Pick), s.BorderWidth(1), s.BorderColor(look.Edge))
	item := func(id, label string, ready func() bool, attr s.Attr, content func()) {
		ui.Row().Label(label).Role(ui.RoleButton).Focusable().Disabled(func() bool { return !ready() }).
			OnClick(func() { a.Err.Set(""); a.Page.Set(id) }).Style(row, look.Under(at(id)), attr).Children(func() {
			ui.Show(at(id), func() { // 選到的底色會從上一項滑過來
				ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), look.Fill, s.Radius(9), picked, look.Moves(look.NavPill{}),
					// 伺服器頁的清單在旁邊，選到的頻道才是紙上的東西，這裡只淡淡標出從哪裡進來
					s.When(func() bool { return a.Page.Get() == "server" }, s.Of(s.Background(look.Them), s.BorderColor(s.Transparent))))
			})
			content()
		})
	}
	nav := func(id, label, ic string, ready func() bool) {
		item(id, label, ready, s.Of(s.Height(36), look.Muted, s.When(at(id), s.Of(s.TextColor(s.Palette.Text), look.Bold))), func() {
			ui.Box().Style(s.Width(40), s.Align(s.Center)).Children(func() { look.Icon(ic, 17) })
			ui.Text(label)
		})
	}
	yes := func() bool { return true }
	ui.Column().Style(s.Width(276), s.NoShrink(true), s.Height(s.Fill)).Children(func() {
		ui.Row().DragWindow().Style(s.Height(56), s.NoShrink(true), s.Padding(0, 10, 0, 18), s.Align(s.Center)).Children(func() {
			// 開場時先藏起來，等大標誌飛到這裡才接手
			ui.Row().Style(look.Rest, s.Align(s.Center), s.When(a.Splash, s.Opacity(0))).Children(charts.Brand)
			look.Tool(locales.NavImport(), "folder-open").OnClick(func() { a.Err.Set(""); a.Page.Set("import") })
			look.Tool(locales.NavSettings(), "settings-2").OnClick(func() { a.Err.Set(""); a.Page.Set("settings") })
		})
		if x := a.State.Peek(); x.Target != "" { // 做別人的語氣時，講清楚「你」是誰
			ui.Column().Style(s.Margin(0, 12, 12, 12), s.Padding(12, 14), s.Gap(8), s.Radius(10), s.Background(look.Seen), s.NoShrink(true), s.Align(s.Start)).Children(func() {
				look.Para(locales.NavBecomeOther(x.Name)).Style(s.FontSize(13))
				look.Act(s.Of(look.Plain, s.Height(30), s.FontSize(13)), locales.NavBackToMe(), "undo-2").OnClick(func() { a.Become("") })
			})
		}
		ui.Column().Style(s.Padding(0, 8), s.Gap(1), s.NoShrink(true)).Children(func() {
			item("chat", locales.NavAiOf(a.MeCode(), a.Whose()), yes, s.Of(s.Height(54), s.Margin(0, 0, 4, 0)), func() {
				ui.Box().Style(s.Width(40), s.Align(s.Center)).Children(func() { look.MyFace(34) })
				ui.Column().Style(look.Rest, s.Gap(1)).Children(func() {
					ui.Text(locales.NavAiOf(a.MeCode(), a.Whose())).Style(look.Bold, look.One)
					ui.Text(func() string {
						bs := a.Chat.Get()
						switch {
						case a.Busy.Get() != "":
							return locales.NavMaking()
						case !made():
							return locales.NavNotMade()
						case len(bs) == 0:
							return locales.NavSaySomething()
						}
						t := strings.Split(bs[len(bs)-1].Text.Get(), "\n")
						if last := t[len(t)-1]; last != "" {
							return last
						}
						return locales.NavTyping()
					}).Style(look.Muted, look.One, s.FontSize(13))
				})
			})
			nav("tone", locales.NavHabits(), "stats", yes)
			if a.State.Peek().Target == "" { // 別人的語氣只看得到跟你的對話，湊不出那個人的一年
				nav("year", locales.NavYear(), "calendar", yes)
			}
			nav("find", locales.NavFind(), "search", yes)
			nav("quiz", locales.NavQuiz(a.MeCode(), a.Whose()), "circle-question-mark", made)
			nav("file", locales.NavFile(), "file-text", made)
		})
		seeAll := func() {
			a.Err.Set("")
			if a.State.Peek().Target == "" {
				a.Page.Set("tone")
				a.Tab.Set(4)
			} else {
				a.GoFind()
			}
		}
		ui.Column().Style(s.Padding(12, 10, 6, 18), s.Gap(2), s.NoShrink(true)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text(locales.NavExamples()).Style(look.Muted, look.Tiny, look.Bold, look.Rest)
				look.Tool(locales.NavAddChat(), "plus").Style(s.Width(28), s.Height(28)).OnClick(func() { a.Adding.Set(true) })
			})
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text(func() string {
					exs := a.State.Get().Examples()
					return locales.NavPicked(len(exs), app.ExamplePeopleCount(exs))
				}).Style(look.Muted, look.Tiny, look.One, look.Rest)
				look.Act(s.Of(look.Ghost, s.Height(22), s.Padding(0, 6), look.Tiny), locales.NavEveryone(), "").Tooltip(locales.NavEveryoneTip()).OnClick(seeAll)
			})
		})
		ui.Box().Style(s.Padding(0, 12, 8, 12), s.NoShrink(true)).Children(func() {
			ui.SearchField(a.Query).Placeholder(locales.NavSearchPeople()).Label(locales.NavSearchPeople()).Style(s.Width(s.Fill), s.Background(look.Them), s.BorderWidth(0), s.Radius(8))
		})
		ui.Effect(func() {
			if strings.TrimSpace(a.Query.Get()) != "" {
				a.EnsureShelf()
			}
		})
		ui.List(func() []sideRow {
			q := strings.ToLower(strings.TrimSpace(a.Query.Get()))
			st := a.State.Get()
			ps := app.PeopleOf(st)
			var rows []sideRow
			picked := make(map[string]bool, len(ps))
			for _, p := range ps {
				picked[p.ID] = true
				if q == "" || strings.Contains(strings.ToLower(p.Name), q) {
					rows = append(rows, sideRow{key: "p:" + p.ID, kind: 0, p: p})
				}
			}
			if q != "" {
				var folk []store.Person
				if st.Target == "" {
					folk = a.Folk.Get()
				}
				if sh := a.Shelf.Get(); sh.Data != nil && sh.Target == st.Target {
					if others := people.OtherThreads(sh.Data, picked, q, folk); len(others) > 0 {
						rows = append(rows, sideRow{key: "#other", kind: 1})
						for _, t := range others {
							rows = append(rows, sideRow{key: fmt.Sprintf("t:%s:%d:%d", t.ID, t.N, t.Last), kind: 2, t: t})
						}
					}
				}
			}
			return rows
		}, func(sr sideRow) string { return sr.key }, func(sr sideRow, _ ui.ListRow) {
			switch sr.kind {
			case 1:
				ui.Row().Style(s.Width(s.Fill), s.Padding(12, 10, 4, 10), s.Align(s.Center)).Children(func() {
					ui.Text(locales.NavOthers()).Style(look.Muted, look.Tiny, look.Bold)
				})
			case 2:
				t := sr.t
				name := say.ThreadName(&t)
				on := func() bool { return a.Page.Get() == "find" && a.Hunt.Where.Get().ID == t.ID }
				ui.Row().Label(locales.NavOpenThread(name)).Role(ui.RoleButton).Focusable().
					OnClick(func() { a.OpenIn(t.ID, 0, "", app.FindPlace{Kind: t.Kind, ID: t.ID, Name: name}) }).
					Style(row, s.Height(58), s.Width(s.Fill), s.When(on, s.Background(look.Pick), s.Hover(s.Background(look.Pick)))).Children(func() {
					look.Avatar(t.Kind != tone.InSolo, t.Person, t.Name, 38)
					ui.Column().Style(look.Rest, s.Gap(1)).Children(func() {
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Text(name).Style(s.FontWeight(s.Medium), look.One, look.Rest)
							if t.Last > 0 {
								ui.Text(say.Day(t.Last)).Style(look.Muted, look.Tiny, s.NoShrink(true))
							}
						})
						ui.Text(locales.NavThreadCount(strings.Join(say.SourceNames(t.Sources), locales.ShellListSep()), t.N, strings.TrimSpace(say.Thousands(t.N)))).Style(look.Muted, look.One, s.FontSize(13))
					})
				})
			default:
				p := sr.p
				on := func() bool { return a.Page.Get() == "talk" && a.Who.Get() == p.ID }
				off := func() bool { return app.UsedOf(a.State.Get(), p) == 0 }
				l := p.Last()
				ui.Row().Label(locales.NavTalkWith(p.Name)).Role(ui.RoleButton).Focusable().OnClick(func() { a.Open(p.ID) }).
					Style(row, s.Height(58), s.Width(s.Fill), s.When(on, s.Background(look.Pick), s.Hover(s.Background(look.Pick))), s.When(off, s.Of(s.Opacity(0.45)))).Children(func() {
					look.Avatar(p.Room, p.ID, p.Name, 38)
					ui.Column().Style(look.Rest, s.Gap(1)).Children(func() {
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Text(p.Name).Style(s.FontWeight(s.Medium), look.One, look.Rest)
							ui.Text(say.Day(l.T)).Style(look.Muted, look.Tiny, s.NoShrink(true))
						})
						ui.Text(func() string {
							if off() {
								return locales.NavHidden()
							}
							if l.Channel != "" {
								return locales.NavYouSaidIn(l.Channel, l.Reply[len(l.Reply)-1])
							}
							return locales.NavYouSaid(l.Reply[len(l.Reply)-1])
						}).Style(look.Muted, look.One, s.FontSize(13))
					})
				})
			}
		}).EstimatedRowHeight(58).RowStyle(s.Padding(0, 8)).Style(look.Rest).Children(func() {
			ui.Show(func() bool { return strings.TrimSpace(a.Query.Get()) != "" }, func() {
				loading := func() bool {
					sh := a.Shelf.Get()
					return sh.Data == nil || sh.Target != a.State.Get().Target
				}
				ui.Show(loading, func() {
					ui.Text(locales.NavSearching()).Style(look.Muted, look.Tiny, s.Padding(16, 14))
				}, func() {
					ui.Column().Style(s.Padding(16, 14), s.Gap(8), s.Align(s.Start)).Children(func() {
						ui.Text(locales.NavNobody()).Style(look.Muted, look.Tiny)
						look.Act(look.Small(look.Plain), locales.NavEveryone(), "search").OnClick(seeAll)
					})
				})
			})
		})
	})
}
