// Package people 是對象：一個人、一個群組、Discord 伺服器，和同一個人的兩個帳號。
package people

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"dixi/gui/app"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/pages/privacy"
	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/internal/store"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// personCols 是表格的欄位。what 會寫在表格上面，說明現在照什麼排。群組的在 roomCols。
var personCols = []personCol{
	{locales.PeopleColMine, locales.PeopleColMineWhat, func(p tone.Person) float64 { return float64(p.Mine) }, func(p tone.Person) string { return cellMsgs(p.Mine) }},
	{locales.PeopleColTheirs, locales.PeopleColTheirsWhat, func(p tone.Person) float64 {
		if p.OnlyMe() {
			return -1
		}
		return float64(p.Theirs)
	}, func(p tone.Person) string {
		if p.OnlyMe() {
			return "—"
		}
		return cellMsgs(p.Theirs)
	}},
	{locales.PeopleColLen, locales.PeopleColLenWhat, func(p tone.Person) float64 { return p.Len }, func(p tone.Person) string { return cellChars(p.Len) }},
	{locales.PeopleColBurst, locales.PeopleColBurstWhat, func(p tone.Person) float64 {
		if say.WithThem(&p) == 0 {
			return -1
		}
		return p.Burst
	}, func(p tone.Person) string {
		if say.WithThem(&p) == 0 {
			return "—"
		}
		return say.Pct(p.Burst)
	}},
	{func() string { return "emoji" }, locales.PeopleColEmojiWhat, func(p tone.Person) float64 { return p.Emoji }, func(p tone.Person) string { return say.Pct(p.Emoji) }},
	{locales.PeopleColWait, locales.PeopleColWaitWhat, func(p tone.Person) float64 { return float64(p.Wait) }, func(p tone.Person) string {
		if p.Wait < 0 {
			return "—"
		}
		return say.Span(p.Wait)
	}},
	{locales.PeopleColAlike, locales.PeopleColAlikeWhat, func(p tone.Person) float64 { return p.Mate.Alike }, nil},
}

// PeopleTab 是你對每個人講話的差別。點欄位名稱可以排序，每個人都可以標關係。一對一、群組和 Discord 伺服器分開看。
func PeopleTab(a *app.App) {
	a.EnsureShelf()
	type have struct{ solo, rooms, servers int }
	count := func() (n have) {
		if r := a.State.Get().Result; r != nil {
			for _, p := range r.Stats.People {
				switch {
				case say.HasChannels(&p):
					n.servers++
				case p.Room:
					n.rooms++
				default:
					n.solo++
				}
			}
		}
		return n
	}
	sameHint(a)
	ui.DynamicOn(count, func(n have) {
		var kinds, names []string
		for _, x := range []struct {
			kind string
			name func(string) string
			n    int
		}{{"solo", locales.PeoplePillSolo, n.solo}, {"room", locales.PeoplePillRoom, n.rooms}, {"server", locales.PeoplePillServer, n.servers}} {
			if x.n > 0 {
				kinds, names = append(kinds, x.kind), append(names, x.name(fmt.Sprint(x.n)))
			}
		}
		if len(kinds) == 0 {
			look.Para(locales.PeopleAllTooFew()).Style(look.Muted)
			fewOnly(a)
			olderPeople(a)
			return
		}
		at := ui.NewSignal(max(0, slices.Index(kinds, a.Server.Tab)))
		if len(kinds) > 1 {
			ui.Row().Style(s.Margin(0, 0, -20, 0)).Children(func() { look.Pills(at, locales.PeoplePillsLabel(), names) })
		}
		ui.DynamicOn(at.Get, func(i int) {
			if a.Server.Tab = kinds[i]; a.Server.Tab == "server" {
				serversTab(a)
				return
			}
			peopleTable(a, a.Server.Tab == "room")
		})
	})
	notCounted(a)
	otherVoices(a)
}

func peopleTable(a *app.App, room bool) {
	all := func() []tone.Person {
		if r := a.State.Get().Result; r != nil {
			return askPartner(a, slices.DeleteFunc(slices.Clone(r.Stats.People), func(p tone.Person) bool { return p.Room != room || say.HasChannels(&p) }))
		}
		return nil
	}
	cols, title, what, first := personCols, locales.PeopleTitle, locales.PeopleTitleWhat, locales.PeopleHeadPerson
	placeholder, searchLabel := locales.PeopleFindName, locales.PeopleFindNameLabel
	if room {
		cols, title, what, first = roomCols, locales.PeopleRoomTitle, locales.PeopleRoomTitleWhat, locales.PeopleHeadRoom
		placeholder, searchLabel = locales.PeopleFindRoom, locales.PeopleFindRoomLabel
	}
	ui.Column().Style(s.Gap(16)).Children(func() {
		by := ui.NewSignal(0)
		q := ui.NewSignal("")
		limit := ui.NewSignal(40)
		fewOpen := ui.NewSignal(false)
		who := s.Of(s.Width(118), s.NoShrink(true))
		tie := s.Of(s.Width(100), s.MinWidth(0), s.NoShrink(true))
		col := func(i int) s.Attr {
			g := float32(1)
			if !room {
				g = []float32{1.35, 1.45, 1.15, 0.85, 0.95, 1.25, 0.85}[i]
			}
			return s.Of(s.Grow(g), s.Basis(0), s.MinWidth(0))
		}
		shown := func() []tone.Person {
			c, out := cols[by.Get()], all()
			slices.SortStableFunc(out, func(a, b tone.Person) int { return cmp.Compare(c.get(b), c.get(a)) })
			if k := strings.ToLower(strings.TrimSpace(q.Get())); k != "" {
				return slices.DeleteFunc(out, func(p tone.Person) bool { return !strings.Contains(strings.ToLower(p.Name), k) })
			}
			return out[:min(len(out), limit.Get())]
		}
		ui.Column().Children(func() {
			ui.Row().Style(s.Gap(20), s.Align(s.End), s.Padding(0, 0, 10, 0)).Children(func() {
				ui.Column().Style(look.Rest, s.Gap(1)).Children(func() {
					ui.Text(title()).Style(look.H2)
					ui.Text(what()).Style(look.Muted, s.FontSize(13), s.LineHeight(1.5))
				})
				ui.SearchField(q).Placeholder(placeholder()).Label(searchLabel()).
					Style(s.Width(210), s.NoShrink(true), s.Background(look.Them), s.BorderWidth(0), s.Radius(8))
			})
			ui.Row().Style(s.Gap(6), s.Padding(0, 0, 8, 0), s.FontSize(13), s.LineHeight(1.5)).Children(func() {
				ui.Text(func() string { return locales.PeopleColNow(cols[by.Get()].name()) }).Style(s.NoShrink(true), s.TextColor(look.MeText), look.Bold)
				ui.Text(func() string { return cols[by.Get()].what() }).Style(look.Rest)
			})
			ui.Row().Style(s.Gap(6), s.Height(34), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), look.Line).Children(func() {
				ui.Text(first()).Style(who, look.Muted, look.Tiny)
				for i, c := range cols {
					ui.ButtonBase().Style(col(i), s.Direction(s.Horizontal), s.Justify(s.Start), s.Gap(1), s.Align(s.Center), look.Muted, look.Tiny, s.Height(30), s.Hover(s.TextColor(s.Palette.Text)), s.When(func() bool { return by.Get() == i }, s.Of(s.TextColor(look.MeText), look.Bold))).
						Label(locales.PeopleSortBy(c.name())).Tooltip(c.what()).OnClick(func() { by.Set(i); limit.Set(40) }).Children(func() {
						ui.Text(c.name()).Style(s.SingleLine(true), s.NoShrink(true))
						ui.Show(func() bool { return by.Get() == i }, func() { look.Icon("chevron-down", 12) })
					})
				}
				ui.Text(locales.PeopleHeadTie()).Style(tie, look.Muted, look.Tiny)
			})
			ui.For(shown, func(p tone.Person) string { return fmt.Sprint(p.ID, p.Mine, p.Theirs, p.Maybe > 0) }, func(p tone.Person) {
				ui.Row().Style(s.Gap(6), s.Height(50), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), look.Line, look.Glide).Children(func() {
					ui.Row().Role(ui.RoleButton).Focusable().Label(locales.PeopleVoiceOf(p.Name)).OnClick(func() { a.OpenMate(p.ID) }).
						Style(look.Rest, s.Height(s.Fill), s.Gap(6), s.Align(s.Center), s.Hover(s.Background(look.Hover))).Children(func() {
						ui.Row().Style(who, s.Gap(9), s.Align(s.Center)).Children(func() {
							look.Avatar(p.Room, p.ID, p.Name, 30)
							ui.Column().Style(look.Rest).Children(func() {
								ui.Text(p.Name).Style(look.One, s.FontWeight(s.Medium))
								if p.OnlyMe() {
									ui.Text(locales.PeopleOnlyYou()).Style(look.Muted, look.Tiny, look.One)
								} else if p.Maybe > 0 {
									ui.Text(locales.PeopleMaybePartner()).Style(look.Muted, look.Tiny, look.One)
								}
							})
						})
						for i, c := range cols {
							text := func() string { // 只有「像你」要跟其他人一起看
								if c.show != nil {
									return c.show(p)
								} else if p.OnlyMe() {
									return "—"
								} else if p.Mate.Alike < 0 {
									return locales.PeopleTooFew()
								}
								_, at := alikeRank(all(), &p)
								return locales.PeopleRankAt(fmt.Sprint(at))
							}
							ui.Text(text).Style(col(i), s.FontSize(13), look.One, s.FontFeatures("tnum"), s.When(func() bool { return by.Get() == i }, s.Of(s.TextColor(look.MeText), look.Bold)))
						}
					})
					if p.Maybe > 0 {
						partnerAnswer(a, p, tie)
					} else {
						relation(a, p.ID).Style(tie, s.Height(30), s.FontSize(13))
					}
				})
			})
			ui.Show(func() bool { return strings.TrimSpace(q.Get()) != "" && len(shown()) == 0 }, func() {
				ui.Text(func() string {
					if len(fewMatching(a, room, q.Get())) > 0 {
						return locales.PeopleNoneAbove()
					}
					return locales.PeopleNoneFound()
				}).Style(look.Muted, s.FontSize(13), s.Padding(14, 4))
			})
		})
		ui.Show(func() bool { return strings.TrimSpace(q.Get()) == "" && len(all()) > 40 }, func() {
			ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Show(func() bool { return len(all()) > limit.Get() }, func() {
					ui.ButtonBase().Style(look.Small(look.Plain)).OnClick(func() { limit.Set(limit.Peek() + 40) }).Children(func() {
						ui.Text(func() string {
							return locales.PeopleShowMore(fmt.Sprint(len(all())))
						})
					})
				})
				look.Act(look.Small(look.Ghost), locales.PeopleGoFind(), "search").OnClick(a.GoFind)
			})
		})
		fewSection(a, room, q, fewOpen)
		olderPeople(a)
	})
}

// list 是用頓號接起來的幾個名稱。
func list(xs []string) (out string) {
	for i, x := range xs {
		if i == 0 {
			out = x
		} else {
			out = locales.PeopleList(out, x)
		}
	}
	return out
}

// commas 是用逗號接起來的幾段話。
func commas(xs []string) (out string) {
	for i, x := range xs {
		if i == 0 {
			out = x
		} else {
			out = locales.UiJoin(out, x)
		}
	}
	return out
}

// msgsN 是「12.5 則」這種平均值，剛好 1 的時候英文是單數。
func msgsN(v float64) string {
	n := 2
	if v == 1 {
		n = 1
	}
	return locales.UnitMsgs(n, say.Num(v))
}

// 表格和條子右邊的格子很窄，英文只寫數字（單位在標題、說明或刻度上）。
func cellMsgs(n int) string {
	if say.English() {
		return strings.TrimSpace(say.Thousands(n))
	}
	return thousandsMsgs(n)
}

func cellChars(v float64) string {
	if say.English() {
		return say.Num(v)
	}
	return locales.UnitChars(say.Num(v))
}

func barMsgs(v float64) string {
	if say.English() {
		return say.Num(v)
	}
	return msgsN(v)
}

// thousandsMsgs 是「1.2 萬 則」，表格和名單用。
func thousandsMsgs(n int) string { return locales.UnitMsgs(n, strings.TrimSpace(say.Thousands(n))) }

const askMost = 3 // 一次最多問幾個人是不是另一半

// askPartner 只留還沒標、也沒說過不是的前幾名要問的人。
func askPartner(a *app.App, ps []tone.Person) []tone.Person {
	no, folk := a.Settings.Get().NotPartner, a.Folk.Get()
	if a.State.Peek().Target != "" {
		folk = nil
	}
	var ask []int
	for i, p := range ps {
		ps[i].Maybe = 0
		if w := app.FindPerson(folk, p.ID); p.Maybe > 0 && w != nil && w.Relation == "" && !slices.Contains(no, p.ID) {
			ask = append(ask, i)
			ps[i].Maybe = p.Maybe
		}
	}
	slices.SortStableFunc(ask, func(i, j int) int { return cmp.Compare(ps[i].Maybe, ps[j].Maybe) })
	for _, i := range ask[min(len(ask), askMost):] {
		ps[i].Maybe = 0
	}
	return ps
}

// partnerAnswer 放在關係那一欄：是就標上，不是就記住不再問。
func partnerAnswer(a *app.App, p tone.Person, cell s.Attr) {
	ui.Row().Style(cell, s.Gap(6)).Children(func() {
		look.Act(look.Small(look.Plain), locales.PeopleYes(), "").Style(look.Rest, s.Padding(0)).Label(locales.PeopleIsPartner(p.Name)).OnClick(func() { a.Tag(p.ID, chat.Partner) })
		look.Act(look.Small(look.Ghost), locales.PeopleNo(), "").Style(look.Rest, s.Padding(0)).Label(locales.PeopleNotPartner(p.Name)).OnClick(func() {
			if err := a.Core.NotPartner(p.ID); err != nil {
				a.Err.Set(locales.PeopleSaveFailed(say.Err(err)))
			}
			a.Settings.Set(a.Core.Settings())
		})
	})
}

// notCounted 是標成私密的人和整個不算的群組。
func notCounted(a *app.App) {
	private := func() []store.Person {
		return slices.DeleteFunc(slices.Clone(a.Folk.Get()), func(p store.Person) bool { return p.Relation != chat.Private })
	}
	ui.Show(func() bool { return len(private()) > 0 }, func() {
		ui.Column().Children(func() {
			ui.Dynamic(func() {
				name := locales.PeoplePrivate()
				if slices.ContainsFunc(private(), func(p store.Person) bool { return p.Room }) {
					name = locales.PeopleSkippedAll()
					if !slices.ContainsFunc(private(), func(p store.Person) bool { return !p.Room }) {
						name = locales.PeopleSkippedRooms()
					}
				}
				charts.Section(name, locales.PeopleSkippedWhat())
			})
			ui.For(private, func(p store.Person) string { return p.ID }, func(p store.Person) {
				ui.Row().Style(s.Gap(11), s.Height(50), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
					look.Avatar(p.Room, p.ID, p.Name, 30)
					ui.Text(p.Name).Style(look.Rest, look.One, s.FontWeight(s.Medium))
					look.Act(s.Of(look.Plain, s.Height(30), s.FontSize(13)), locales.PeopleRestore(), "undo-2").OnClick(func() { a.Tag(p.ID, "") })
				})
			})
		})
	})
}

// otherVoices 是做過的別人的語氣。
func otherVoices(a *app.App) {
	ui.Show(func() bool { return len(a.Mates.Get()) > 0 }, func() {
		ui.Column().Children(func() {
			charts.Section(locales.PeopleOthersVoices(), locales.PeopleOthersVoicesWhat())
			ui.For(a.Mates, func(m app.Saved) string { return m.Target + m.Name }, func(m app.Saved) {
				ui.Row().Style(s.Gap(11), s.Height(50), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
					look.Face(m.Target, m.Name, 30)
					ui.Text(m.Name).Style(look.Rest, look.One, s.FontWeight(s.Medium))
					look.Act(s.Of(look.Ghost, s.Height(30), s.FontSize(13)), locales.PeopleDelete(), "").OnClick(func() {
						a.Sure.Set(&app.Confirm{Title: locales.PeopleDeleteAsk(m.Name), Text: locales.PeopleDeleteWhat(), Yes: locales.PeopleDelete(), Danger: true, Do: func() {
							if err := a.Core.Drop(m.Target); err != nil {
								a.Err.Set(say.Err(err))
							}
							a.Mates.Set(a.Core.Targets())
						}})
					})
					look.Act(s.Of(look.Plain, s.Height(30), s.FontSize(13)), locales.PeopleOpen(), "").OnClick(func() { a.Become(m.Target) })
				})
			})
		})
	})
}

// AddDialog 讓使用者自己找一段對話加進去給 AI 學。
func AddDialog(a *app.App, box s.Attr) {
	ui.Dialog(a.Adding, func(panel ui.Element) {
		panel.Label(locales.PeopleAddChat()).Style(box, s.Width(600), s.MaxWidth(600), s.Height(620), look.Low)
		ui.Row().Children(func() {
			ui.Column().Style(look.Rest, s.Gap(2)).Children(func() {
				ui.Text(locales.PeopleAddHead()).Style(look.H1, s.FontSize(18))
				ui.Text(locales.PeopleAddWhat()).Style(look.Muted, s.FontSize(13))
			})
			look.Tool(locales.UiClose(), "x").OnClick(func() { a.Adding.Set(false) })
		})
		q, got, looking := ui.NewSignal(""), ui.NewSignalFunc[[]tone.Pair](nil, nil), ui.NewSignal(true)
		ui.SearchField(q).Placeholder(locales.PeopleSaidSearch()).Label(locales.PeopleSaidLabel()).Style(s.Width(s.Fill)).Focus()
		var wait func()
		check := func() {
			st, text := a.State.Peek(), q.Peek()
			go func() {
				ps, err := a.Core.Search(st, text, 60)
				a.Post(func() {
					if text != q.Peek() {
						return
					}
					looking.Set(false)
					if got.Set(ps); err != nil {
						a.Err.Set(say.Err(err))
						a.Adding.Set(false)
					}
				})
			}()
		}
		check()
		ui.Watch(q.Get, func(_, _ string) {
			if wait != nil {
				wait()
			}
			wait = a.C.After(180*time.Millisecond, check)
		})
		ui.Show(func() bool { return len(got.Get()) == 0 }, func() {
			ui.Column().Style(look.Rest, s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(func() string {
					if looking.Get() {
						return locales.PeopleSearching()
					}
					return locales.PeopleSearchNone()
				}).Style(look.Muted)
			})
		}, func() {
			ui.List(got, func(p tone.Pair) string { return p.ID }, func(p tone.Pair, _ ui.ListRow) { addRow(a, p) }).EstimatedRowHeight(130).Style(look.Rest)
		})
	})
}

func addRow(a *app.App, p tone.Pair) {
	in := func() bool {
		st := a.State.Get()
		return slices.Contains(st.Pins, p.ID) || slices.ContainsFunc(st.Examples(), func(x tone.Pair) bool { return x.ID == p.ID })
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Align(s.Center), s.Padding(14, 4), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
		ui.Column().Style(look.Rest, s.Gap(6)).Children(func() {
			ui.Text(locales.UiJoin(say.Place(&p), say.Day(p.T))).Style(look.Muted, look.Tiny, look.One)
			last := p.Context[len(p.Context)-1]
			ui.Column().Style(s.Gap(3), s.Align(s.Start)).Children(func() {
				privacy.SentText(a, strings.Join(last.Msgs, "\n"), false, nil).Style(look.Bub, s.FontSize(14))
			})
			ui.Column().Style(s.Gap(3), s.Align(s.End)).Children(func() {
				privacy.SentText(a, strings.Join(p.Reply, "\n"), true, nil).Style(look.BubMe, s.FontSize(14))
			})
		})
		ui.Box().Style(s.Width(78), s.NoShrink(true), s.Align(s.End)).Children(func() {
			ui.Show(in, func() { ui.Text(locales.PeopleAiSees()).Style(look.Muted, s.FontSize(13)) }, func() {
				look.Act(look.Plain, locales.PeopleAdd(), "").Label(locales.PeopleAddLabel(commas(p.Reply))).OnClick(func() { pin(a, p) })
			})
		})
	})
}

// pin 把一段對話加進範例，重算之後也會留著。
func pin(a *app.App, p tone.Pair) {
	a.Edit(func(s *app.Saved) {
		s.SkipPairs = app.Without(s.SkipPairs, p.ID)
		s.Pins = append(slices.Clone(s.Pins), p.ID)
		r := *s.Result
		r.Examples = append(slices.Clone(r.Examples), p)
		s.Result = &r
	})
}
