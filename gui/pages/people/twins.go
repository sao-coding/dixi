package people

import (
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"
	"time"

	"dixi/gui/app"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/internal/core"
	"dixi/internal/store"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 同一個人的兩個帳號 ----------

// 可能是同一個人的理由，internal/tone/twin.go 寫的是繁中，這裡換成介面的語言。長的寫前面。
var _ = say.Hear(
	say.As("兩邊的名字一樣", say.Just(locales.TwinSameName)),
	say.As("中文名字一樣", say.Just(locales.TwinChinese)),
	say.As("英文名字一樣", say.Just(locales.TwinEnglish)),
	say.As("名字只是前後順序不同", say.Just(locales.TwinOrder)),
	say.As("「%s」去掉姓就是「%s」", func(v []string) string { return locales.TwinGiven(v[0], v[1]) }),
	say.As("「%s」可能是「%s」的小名", func(v []string) string { return locales.TwinNick(v[0], v[1]) }),
	say.As("「%s」唸起來就是「%s」", func(v []string) string { return locales.TwinSounds(v[0], v[1]) }),
	say.As("名字裡都有「%s」", func(v []string) string { return locales.TwinShared(v[0]) }),
	say.As("你在 %s 叫過「%s」", func(v []string) string { return locales.TwinCalled(say.NameOf(v[0]), v[1]) }),
	say.As("你在叫過「%s」", func(v []string) string { return locales.TwinCalledHere(v[0]) }),
	say.As("對方打字的習慣很像，都常打%s", func(v []string) string {
		return locales.TwinStyleWords(strings.NewReplacer("」「", "” “", "「", "“", "」", "”").Replace(v[0]))
	}),
	say.As("對方打字的習慣很像", say.Just(locales.TwinStyle)),
	// internal/core/join.go 自動合併不了的理由
	say.As("名字一樣，但加密前有 %d 個、加密後有 %d 個", func(v []string) string { return locales.TwinSealedBoth(v[0], v[1]) }),
	say.As("名字一樣，但加密後有 %d 個", func(v []string) string { return locales.TwinSealedAfter(v[0]) }),
	say.As("名字一樣，但加密前有 %d 個", func(v []string) string { return locales.TwinSealedBefore(v[0]) }),
)

const twinsAtOnce = 4 // 一次最多攤開幾組，按完一組才補下一組

func twinKey(a, b string) string { return min(a, b) + "|" + max(a, b) }

// findTwins 在背景猜，不會卡住畫面。
func findTwins(a *app.App) {
	a.TwinRun++
	run := a.TwinRun
	go func() {
		t, err := a.Core.Twins()
		if err != nil { // 還沒有聊天紀錄，或正在換資料夾，下次人物有變會再算
			log.Print(err)
			t = &core.Twins{}
		}
		a.Post(func() {
			if run == a.TwinRun {
				a.Twins.Set(t)
			}
		})
	}()
}

// pairsNow 是還沒回答的配對。nil 是還在找。
func pairsNow(a *app.App) []core.Twin {
	t, done := a.Twins.Get(), a.TwinDone.Get()
	if t == nil {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(t.Pairs), func(p core.Twin) bool { return done[twinKey(p.A.ID, p.B.ID)] })
}

func answered(a *app.App, k string, yes bool) {
	a.TwinDone.Update(func(m map[string]bool) map[string]bool {
		m = maps.Clone(m)
		if delete(m, k); yes {
			m[k] = true
		}
		return m
	})
}

// offer 說剛剛做了什麼，可以復原。視窗開著就寫在視窗下面，跳出來的提示會蓋住標題。
func offer(a *app.App, msg string, undo func()) {
	if a.Join.Peek() != nil {
		a.TwinNote.Set(&app.TwinNote{Text: msg, Undo: undo})
		return
	}
	a.C.AddToast(ui.Toast{ID: "say", Title: msg, Timeout: 8 * time.Second, Action: locales.TwinUndo(), OnAction: undo})
}

// merge 把 from 併進 into，畫面先改，再到背景重算。按錯了可以馬上復原。
func merge(a *app.App, into, from store.Person) {
	k := twinKey(into.ID, from.ID)
	a.Mate.Set(nil)
	a.Leave(from.ID)
	answered(a, k, true)
	a.Folk.Update(func(ps []store.Person) []store.Person {
		ps = slices.DeleteFunc(slices.Clone(ps), func(p store.Person) bool { return p.ID == from.ID })
		for i := range ps {
			if p := &ps[i]; p.ID == into.ID {
				p.Accounts, p.Msgs = slices.Concat(p.Accounts, from.Accounts), p.Msgs+from.Msgs
				if p.Relation == "" || from.Relation == chat.Private {
					p.Relation = from.Relation
				}
			}
		}
		return ps
	})
	// 其中一個說過不要給 AI 看，合併後也不要
	skipped := a.State.Peek().SkipPeople
	carry := skipped[from.ID] && !skipped[into.ID]
	if carry {
		a.Edit(func(s *app.Saved) { s.SkipPeople = app.With(s.SkipPeople, into.ID) })
	}
	both := made(a, into.ID) && made(a, from.ID)
	private := from.Relation == chat.Private || into.Relation == chat.Private
	if private {
		a.Edit(func(s *app.Saved) { s.Without(into.ID); s.Without(from.ID) })
		a.Leave(into.ID)
	}
	var undo func() error
	a.Recount(func() (err error) {
		undo, err = a.Core.Merge(into.ID, from.ID)
		if err != nil {
			undo = nil
			a.Post(func() { answered(a, k, false) })
		}
		return err
	})
	msg := locales.TwinMerged(into.Name)
	if both {
		msg = locales.TwinMergedBoth()
	}
	offer(a, msg, func() {
		answered(a, k, false)
		if carry {
			a.Edit(func(s *app.Saved) { s.SkipPeople = app.Without(s.SkipPeople, into.ID) })
		}
		a.Recount(func() error {
			if undo == nil { // 本來就沒有合併成功
				return nil
			}
			return undo()
		})
	})
}

// made 是做過這個人的語氣。
func made(a *app.App, id string) bool {
	return slices.ContainsFunc(a.Mates.Peek(), func(m app.Saved) bool { return m.Target == id })
}

func notSame(a *app.App, x, y store.Person) {
	k := twinKey(x.ID, y.ID)
	save := func(yes bool, do func(a, b string) error) {
		answered(a, k, yes)
		go func() {
			err := do(x.ID, y.ID)
			set := a.Core.Settings()
			a.Post(func() {
				a.Settings.Set(set)
				if err != nil {
					a.Err.Set(locales.PeopleSaveFailed(say.Err(err)))
				}
			})
		}()
	}
	save(true, a.Core.NotSame)
	offer(a, locales.TwinRemembered(), func() { save(false, a.Core.Unsure) })
}

// split 拆開合併過的人。
func split(a *app.App, p store.Person) {
	a.Mate.Set(nil)
	a.Recount(func() error { return a.Core.Split(p.ID) })
	if a.Join.Peek() != nil {
		a.TwinNote.Set(&app.TwinNote{Text: locales.TwinSplit(p.Name)})
		return
	}
	a.Say(locales.TwinSplit(p.Name))
}

func isServer(p store.Person) bool { return p.Room }

func sourcesOf(p store.Person) string {
	var ss []string
	for _, c := range p.Accounts {
		if n := say.SourceName(c.Source); !slices.Contains(ss, n) {
			ss = append(ss, n)
		}
	}
	return list(ss)
}

// sameHint 是「對象」分頁最上面的入口。
func sameHint(a *app.App) {
	if a.State.Peek().Target != "" {
		return
	}
	if a.Twins.Peek() == nil {
		findTwins(a)
	}
	ui.Row().Style(s.Padding(14, 16, 14, 18), s.Gap(14), s.Align(s.Center), s.Radius(12), s.Background(look.Side)).Children(func() {
		ui.Column().Style(look.Rest, s.Gap(1)).Children(func() {
			ui.Text(locales.TwinHint()).Style(look.H2)
			ui.Text(func() string {
				n, auto := len(pairsNow(a)), autoJoined(a)
				switch {
				case a.Twins.Get() == nil:
					return locales.TwinHintLooking()
				case n > 0 && auto > 0:
					return locales.TwinHintFoundAuto(n, fmt.Sprint(auto))
				case n > 0:
					return locales.TwinHintFound(n)
				}
				if auto > 0 {
					return locales.TwinHintAuto(fmt.Sprint(auto))
				}
				return locales.TwinHintPick()
			}).Style(look.Muted, s.FontSize(13), look.One)
		})
		look.Act(look.Plain, locales.TwinSee(), "").OnClick(func() { a.Join.Set(&app.Joining{}) })
	})
}

func JoinDialog(a *app.App, _ s.Attr) {
	ui.Effect(func() {
		if a.Folk.Get(); a.Twins.Peek() != nil { // 打開過才需要跟著更新
			findTwins(a)
		}
	})
	ui.DialogFor(a.Join, func(j *app.Joining, panel ui.Element) {
		if a.Twins.Peek() == nil {
			findTwins(a)
		}
		a.C.Post(func() { a.TwinNote.Set(nil) })
		pick := ui.NewSignal(j.Pick)
		left, right := ui.NewSignal(j.First), ui.NewSignal("")
		panel.Label(locales.TwinDialog()).Style(look.Pop, s.Padding(0), s.Gap(0), s.Radius(16), s.Width(720), s.MaxWidth(720), s.Height(660), s.MaxHeight(s.Percent(92)))
		ui.Row().Style(s.Padding(14, 14, 14, 24), s.Gap(10), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), look.Line, s.NoShrink(true)).Children(func() {
			ui.Column().Style(look.Rest).Children(func() {
				ui.Text(func() string {
					if pick.Get() {
						return locales.TwinPickHead()
					}
					return locales.TwinGuessHead()
				}).Style(look.H2, s.SingleLine(true))
				ui.Text(func() string {
					n := len(pairsNow(a))
					switch {
					case pick.Get():
						return locales.TwinPickWhat()
					case a.Twins.Get() == nil:
						return locales.PeopleSearching()
					case n == 0:
						return locales.TwinNoneLeft()
					}
					return locales.TwinLeft(fmt.Sprint(n))
				}).Style(look.Muted, look.Tiny, s.SingleLine(true))
			})
			look.Tool(locales.UiClose(), "x").OnClick(func() { a.Join.Set(nil) })
		})
		ui.Show(pick.Get, func() { pickTwins(a, left, right) }, func() { guessedTwins(a) })
		ui.Row().Style(s.Padding(12, 24), s.Gap(12), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), look.Line, s.NoShrink(true)).Children(func() {
			ui.Row().Style(look.Rest, s.Gap(12), s.Align(s.Center)).Children(func() {
				ui.Text(func() string {
					if n := a.TwinNote.Get(); n != nil {
						return n.Text
					}
					if pick.Get() {
						return ""
					}
					return locales.TwinPickOwn()
				}).Style(s.FontSize(13), look.One, s.When(func() bool { return a.TwinNote.Get() == nil }, look.Muted))
				ui.Show(func() bool { n := a.TwinNote.Get(); return n != nil && n.Undo != nil }, func() {
					look.Act(s.Of(look.Plain, s.Height(30), s.FontSize(13)), locales.TwinUndo(), "undo-2").OnClick(func() {
						n := a.TwinNote.Peek()
						a.TwinNote.Set(nil)
						n.Undo()
					})
				})
			})
			ui.Show(pick.Get, func() {
				look.Act(look.Plain, locales.TwinSeeGuesses(), "").OnClick(func() { pick.Set(false) })
			}, func() {
				look.Act(look.Plain, locales.TwinPickTwo(), "").OnClick(func() { left.Set(""); right.Set(""); pick.Set(true) })
			})
		})
	})
}

// guessedTwins 是猜到的配對，和已經合併過的人。
func guessedTwins(a *app.App) {
	joined := func() []store.Person {
		return slices.DeleteFunc(slices.Clone(a.Folk.Get()), func(p store.Person) bool { return len(p.Accounts) < 2 }) // 伺服器永遠只有一個帳號
	}
	ui.ScrollView().Style(look.Rest).Children(func() {
		ui.Column().Style(s.Padding(20, 24, 24, 24), s.Gap(14)).Children(func() {
			ui.Show(func() bool { return a.Twins.Get() != nil && len(pairsNow(a)) == 0 }, func() {
				look.Para(locales.TwinDone()).Style(look.Muted)
			})
			ui.For(func() []core.Twin { ps := pairsNow(a); return ps[:min(len(ps), twinsAtOnce)] },
				func(t core.Twin) string { return twinKey(t.A.ID, t.B.ID) },
				func(t core.Twin) {
					twinCard(a, t.A, t.B, t.Why, func() {
						look.Act(look.Ghost, locales.PeopleNo(), "").Label(locales.TwinNotSameLabel(t.A.Name, t.B.Name)).OnClick(func() { notSame(a, t.A, t.B) })
					}, nil)
				})
			ui.Show(func() bool { return len(joined()) > 0 }, func() {
				ui.Column().Style(s.Margin(14, 0, 0, 0)).Children(func() {
					charts.Section(locales.TwinJoined(), locales.TwinJoinedWhat())
					ui.For(joined, func(p store.Person) string { return fmt.Sprint(p.ID, len(p.Accounts)) }, func(p store.Person) {
						ui.Row().Style(s.Gap(11), s.Height(52), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
							look.Avatar(p.Room, p.ID, p.Name, 32)
							ui.Column().Style(look.Rest).Children(func() {
								ui.Text(p.Name).Style(look.One, s.FontWeight(s.Medium))
								ui.Text(func() string {
									if a.Settings.Get().IsAuto(p) {
										if len(p.Accounts) == 2 {
											return locales.TwinAuto()
										}
										return locales.TwinAutoWith(accountsOf(p))
									}
									return accountsOf(p)
								}).Style(look.Muted, look.Tiny, look.One)
							})
							look.Act(s.Of(look.Plain, s.Height(30), s.FontSize(13)), locales.TwinUnmerge(), "").Label(locales.TwinUnmergeLabel(p.Name)).OnClick(func() { split(a, p) })
						})
					})
				})
			})
		})
	})
}

// autoJoined 是有幾個人或群組是加密前後同名，自動合併的。
func autoJoined(a *app.App) (n int) {
	set := a.Settings.Get()
	for _, p := range a.Folk.Get() {
		if set.IsAuto(p) {
			n++
		}
	}
	return n
}

// accountsOf 是合併了哪些帳號：平台和那邊的名字。
func accountsOf(p store.Person) string {
	var ss []string
	for _, c := range p.Accounts {
		ss = append(ss, locales.TwinAccount(say.SourceName(c.Source), c.Title))
	}
	return commas(ss)
}

// twinCard 把兩個帳號並排，讓人一眼認出是不是同一個人。no 是左邊那顆按鈕，then 是合併之後要做的事。
func twinCard(a *app.App, x, y store.Person, why []string, no, then func()) {
	first := 0
	if core.Better(y, x) {
		first = 1
	}
	keep := ui.NewSignal(first) // 用誰的名字
	ui.Column().Style(look.Unfold, s.Padding(16, 18, 14, 18), s.Gap(14), s.Radius(14), s.Background(look.Side), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Gap(24), s.Align(s.Start)).Children(func() {
			twinSide(a, x)
			twinSide(a, y)
		})
		if len(why) > 0 {
			ui.Row().Style(s.Gap(10), s.FontSize(13), s.LineHeight(1.5)).Children(func() {
				ui.Text(locales.TwinWhy()).Style(look.Muted, s.NoShrink(true))
				ui.Column().Style(look.Rest, s.Gap(2)).Children(func() {
					for _, w := range why {
						ui.Text(say.Ours(w)).TooltipTruncated().Style(look.One)
					}
				})
			})
		}
		if x.Relation == chat.Private || y.Relation == chat.Private {
			ui.Text(locales.TwinPrivateNote()).Style(look.Muted, s.FontSize(13), look.One)
		}
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Row().Style(look.Rest, s.Gap(10), s.Align(s.Center)).Children(func() {
				if x.Name != y.Name {
					ui.Text(locales.TwinNameAs()).Style(look.Muted, s.FontSize(13), s.NoShrink(true))
					names := ui.SegmentedBase(keep)
					names.Group.Label(locales.TwinNameAs()).Style(look.Rest, s.Gap(6)).Children(func() {
						for i, n := range []string{x.Name, y.Name} {
							names.Segment().Label(locales.TwinNameAsWho(n)).Style(look.Chip, s.Height(32), s.Padding(0, 10), s.MaxWidth(190), s.Background(s.Color{}), look.Muted, s.Checked(s.Background(look.OnC), s.TextColor(s.Palette.Text))).Children(func() {
								ui.Show(func() bool { return keep.Get() == i }, func() { look.Icon("check", 14) })
								ui.Text(n).Style(look.One, s.FontSize(13))
							})
						}
					})
				}
			})
			no()
			look.Act(look.Plain, map[bool]func() string{true: locales.TwinSameRoom, false: locales.TwinSamePerson}[x.Room](), "").Label(locales.TwinSameLabel(x.Name, y.Name)).OnClick(func() {
				if keep.Peek() == 0 {
					merge(a, x, y)
				} else {
					merge(a, y, x)
				}
				if then != nil {
					then()
				}
			})
		})
	})
}

func twinSide(a *app.App, p store.Person) {
	peek := func() core.Glance {
		if t := a.Twins.Get(); t != nil {
			return t.Glance[p.ID]
		}
		return core.Glance{}
	}
	ui.Column().Style(look.Rest, s.Basis(0), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Gap(11), s.Align(s.Center)).Children(func() {
			look.Avatar(p.Room, p.ID, p.Name, 38)
			ui.Column().Style(look.Rest).Children(func() {
				ui.Text(p.Name).Style(look.Bold, look.One)
				ui.Text(locales.TwinSide(sourcesOf(p), say.MsgsRound(p.Msgs))).Style(look.Muted, look.Tiny, look.One)
				ui.Text(func() string {
					if t := peek().Last; t > 0 {
						return locales.TwinLast(say.MonthDay(t))
					}
					return " "
				}).Style(look.Muted, look.Tiny, look.One)
			})
		})
		if p.Relation == chat.Private {
			ui.Text(locales.TwinPrivateSide()).Style(look.Muted, s.FontSize(13), look.One)
			return
		}
		ui.Column().Style(s.Gap(4), s.Align(s.Start), s.Width(s.Fill)).Children(func() {
			ui.For(func() []string { return peek().Says }, func(t string) string { return t }, func(t string) {
				ui.Box().Style(look.Bub, s.Padding(6, 12), s.MaxWidth(s.Percent(100))).Children(func() { ui.Text(t).Style(s.FontSize(13), look.One) })
			})
		})
	})
}

// pickTwins 讓使用者左右各挑一個帳號。兩個都挑好了，就換成並排的卡片來確認。
func pickTwins(a *app.App, left, right *ui.Signal[string]) {
	both := func() bool { return left.Get() != "" && right.Get() != "" }
	side := func(at, other *ui.Signal[string], name string, first bool) {
		q := ui.NewSignal("")
		ui.Column().Style(look.Rest, s.Basis(0), s.Height(s.Fill), s.Gap(10)).Children(func() {
			f := ui.SearchField(q).Placeholder(name).Label(name).Style(s.Width(s.Fill), s.Background(look.Them), s.BorderWidth(0), s.Radius(8))
			if first {
				f.Focus()
			}
			ui.List(func() []store.Person {
				k := strings.ToLower(strings.TrimSpace(q.Get()))
				return slices.DeleteFunc(slices.Clone(a.Folk.Get()), func(x store.Person) bool {
					return x.ID == other.Get() || isServer(x) || !strings.Contains(strings.ToLower(x.Name), k)
				})
			}, func(x store.Person) string { return x.ID }, func(x store.Person, _ ui.ListRow) {
				ui.Row().Role(ui.RoleButton).Focusable().Label(locales.TwinPickRow(name, x.Name)).OnClick(func() { at.Set(x.ID) }).
					Style(s.Width(s.Fill), s.Height(52), s.Gap(11), s.Padding(0, 8), s.Radius(8), s.Align(s.Center), s.Hover(s.Background(look.Hover)), s.When(func() bool { return at.Get() == x.ID }, s.Of(s.Background(look.OnC)))).Children(func() {
					look.Face(x.ID, x.Name, 32)
					ui.Column().Style(look.Rest).Children(func() {
						ui.Text(x.Name).Style(look.One, s.FontWeight(s.Medium))
						ui.Text(locales.TwinSide(sourcesOf(x), say.MsgsRound(x.Msgs))).Style(look.Muted, look.Tiny, look.One)
					})
				})
			}).EstimatedRowHeight(52).Style(look.Rest)
		})
	}
	ui.Show(both, func() {
		x, y := a.PersonOf(left.Peek()), a.PersonOf(right.Peek())
		if x == nil || y == nil {
			return
		}
		ui.Column().Style(look.Rest, s.Padding(20, 24)).Children(func() {
			twinCard(a, *x, *y, nil, func() {
				look.Act(look.Ghost, locales.TwinRepick(), "").OnClick(func() { right.Set("") })
			}, func() { left.Set(""); right.Set("") })
		})
	}, func() {
		ui.Row().Style(look.Rest, s.Padding(16, 24, 0, 24), s.Gap(20)).Children(func() {
			side(left, right, locales.TwinFirst(), left.Peek() == "")
			side(right, left, locales.TwinSecond(), left.Peek() != "")
		})
	})
}
