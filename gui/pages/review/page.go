// Package review 是年度和月份回顧，和它們的長圖。
package review

import (
	"context"
	"fmt"
	"slices"
	"time"

	"dixi/gui/app"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 年度回顧：一整年你怎麼聊天，一張往下看的長頁 ----------

// loadYear 在背景算出想看的那一年或那一個月。算好之前畫面留著上一份；算好後順便把相鄰期間也算起來，下次換就不用等。
func loadYear(a *app.App) {
	b := a.Annual
	if b.Stop != nil {
		b.Stop()
	}
	b.Run++
	run, mode, sc, y, ym, st := b.Run, b.Mode.Peek(), b.Scope.Peek(), b.Want.Peek(), b.WantYM.Peek(), a.State.Peek()
	hide := map[string]bool{} // 剛標成私密、還沒存好的，也要馬上拿掉
	for _, p := range a.Folk.Peek() {
		if p.Relation == chat.Private {
			hide[p.ID] = true
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	b.Stop = cancel
	a.C.After(200*look.Ms, func() {
		if run == b.Run && ctx.Err() == nil {
			b.Slow.Set(true)
		}
	})
	go func() {
		defer cancel()
		scopes, _ := a.Core.ReviewScopes(ctx, st, hide)
		if ctx.Err() != nil {
			return
		}
		if mode == 1 {
			r, yms, err := a.Core.Month(ctx, st, hide, ym, sc)
			if err == nil && r == nil && ym > 0 && len(yms) > 0 {
				r, yms, err = a.Core.Month(ctx, st, hide, 0, sc)
			}
			// 從「年」切到「月」時如果還沒指定月份，盡量先落到原本所在年份裡最新有資料的月份
			if err == nil && r != nil && ym == 0 && y > 0 && r.Year != y {
				for _, cand := range yms {
					if cand/100 == y {
						if r2, yms2, err2 := a.Core.Month(ctx, st, hide, cand, sc); err2 == nil && r2 != nil {
							r, yms = r2, yms2
						}
						break
					}
				}
			}
			if ctx.Err() != nil {
				return
			}
			a.Post(func() {
				if run != b.Run {
					return
				}
				b.Run++
				b.Slow.Set(false)
				b.Scopes.Set(slices.Clone(scopes))
				if err != nil {
					a.Err.Set(say.Err(err))
					return
				}
				b.Yms.Set(slices.Clone(yms))
				b.None.Set(r == nil)
				if r != nil {
					b.WantYM.Set(tone.YM(r.Year, r.Month))
				} else {
					b.WantYM.Set(0)
				}
				b.GotM.Set(r)
			})
			if r != nil {
				cur := tone.YM(r.Year, r.Month)
				if idx := slices.Index(yms, cur); idx >= 0 {
					for _, adj := range []int{idx - 1, idx + 1} {
						if adj >= 0 && adj < len(yms) {
							a.Core.Month(ctx, st, hide, yms[adj], sc)
						}
					}
				}
			}
			return
		}

		r, list, err := a.Core.YearScoped(ctx, st, hide, y, sc)
		if err == nil && r == nil && y > 0 && len(list) > 0 {
			r, list, err = a.Core.YearScoped(ctx, st, hide, 0, sc)
		}
		if ctx.Err() != nil {
			return
		}
		a.Post(func() {
			if run != b.Run {
				return
			}
			b.Run++ // 上面那個「正在整理」不用再出現
			b.Slow.Set(false)
			b.Scopes.Set(slices.Clone(scopes))
			if err != nil {
				a.Err.Set(say.Err(err))
				return
			}
			b.List.Set(slices.Clone(list))
			b.None.Set(r == nil)
			if r != nil {
				b.Want.Set(r.Year)
			} else {
				b.Want.Set(0)
			}
			b.Got.Set(r)
		})
		if r != nil {
			for _, n := range []int{r.Year - 1, r.Year + 1} {
				if slices.Contains(list, n) {
					a.Core.YearScoped(ctx, st, hide, n, sc)
				}
			}
		}
	}()
}

func toYear(a *app.App, y int) {
	b := a.Annual
	if y == b.Want.Peek() || !slices.Contains(b.List.Peek(), y) {
		return
	}
	b.Want.Set(y)
	b.Over = ui.NewScrollState()
	loadYear(a)
}

func goMonth(a *app.App, ym int) {
	b := a.Annual
	if ym == b.WantYM.Peek() || !slices.Contains(b.Yms.Peek(), ym) {
		return
	}
	b.WantYM.Set(ym)
	b.Over = ui.NewScrollState()
	loadYear(a)
}

func setScope(a *app.App, sc tone.ReviewScope) {
	b := a.Annual
	if sc == b.Scope.Peek() {
		return
	}
	b.Scope.Set(sc)
	b.Over = ui.NewScrollState()
	loadYear(a)
}

func Page(a *app.App) {
	b := a.Annual
	a.C.Post(func() { loadYear(a) })
	ui.OnCleanup(func() {
		if b.Stop != nil {
			b.Stop()
		}
		b.Run++
		b.Got.Set(nil) // 回來時從記著的拿，中間標成私密的才不會閃一下
		b.GotM.Set(nil)
		b.Slow.Set(false)
		b.Day.Set(nil)
		b.Shot.Set(nil)
		b.MShot.Set(nil)
	})
	ui.Watch(a.Calc.Get, func(on, _ bool) { // 合併了誰、改了哪些不算，換成新的
		if !on {
			loadYear(a)
		}
	})
	ui.Watch(b.Mode.Get, func(mode, prev int) {
		if mode == prev {
			return
		}
		if mode == 0 {
			if ym := b.WantYM.Peek(); ym > 0 {
				b.Want.Set(ym / 100)
			}
		} else {
			if ym := b.WantYM.Peek(); ym > 0 && ym/100 != b.Want.Peek() {
				b.WantYM.Set(0)
			}
		}
		b.Over = ui.NewScrollState()
		loadYear(a)
	})

	a.Head(true, func() {
		ui.Column().Style(look.Rest, s.Gap(0)).Children(func() {
			ui.Text(func() string {
				if b.Mode.Get() == 1 {
					return locales.ReviewMonthTitle()
				}
				return locales.ReviewYearTitle()
			}).Style(look.H2, look.One)
			ui.Text(func() string {
				switch {
				case a.Calc.Get():
					return locales.ReviewRecalc()
				case b.Slow.Get():
					return locales.ReviewReading()
				}
				if b.Mode.Get() == 1 {
					r := b.GotM.Get()
					if r == nil {
						return ""
					}
					t := locales.ReviewRange(say.Ymd(r.From), say.Ymd(r.To))
					if r.ScopeName != "" {
						t = scopeTitle(r.Scope, r.ScopeName, r.ScopeKind) + " · " + t
					}
					return t
				}
				r := b.Got.Get()
				if r == nil {
					return ""
				}
				t := locales.ReviewRange(say.Ymd(r.From), say.Ymd(r.To))
				if r.ScopeName != "" {
					t = scopeTitle(r.Scope, r.ScopeName, r.ScopeKind) + " · " + t
				}
				return t
			}).Style(look.Muted, look.Tiny, look.One)
		})
		ui.Show(func() bool {
			return len(b.List.Get()) > 0 || len(b.Yms.Get()) > 0 || !b.Scope.Get().Empty()
		}, func() {
			look.Pills(b.Mode, locales.ReviewByMonthOrYear(), []string{locales.ReviewTabYear(), locales.ReviewTabMonth()})
			look.Act(look.Solid, locales.ReviewSaveImage(), "").Tooltip(locales.ReviewSaveTip()).Disabled(func() bool {
				if b.Mode.Get() == 1 {
					return b.GotM.Get() == nil
				}
				return b.Got.Get() == nil
			}).OnClick(func() {
				if b.Mode.Peek() == 1 {
					shootMonth(a, nil)
				} else {
					shootYear(a, nil)
				}
			})
		})
	})
	a.Sheet(true, func() {
		ui.Show(func() bool {
			return len(b.List.Get()) > 0 || len(b.Yms.Get()) > 0 || !b.Scope.Get().Empty()
		}, func() {
			ui.Row().Style(s.Height(50), s.NoShrink(true), s.Padding(0, 20), s.Gap(8), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), look.Line).Children(func() {
				ui.Show(func() bool { return b.Mode.Get() == 0 }, func() {
					next := func(d int) (int, bool) { // d 是 1 就往新的走。中間沒說話的年份跳過去
						l := b.List.Get()
						i := slices.Index(l, b.Want.Get()) - d
						if i < 0 || i >= len(l) {
							return 0, false
						}
						return l[i], true
					}
					step := func(label, ic string, d int) {
						look.Tool(label, ic).Disabled(func() bool { _, ok := next(d); return !ok }).Style(s.Disabled(s.Opacity(0.3))).OnClick(func() {
							if y, ok := next(d); ok {
								toYear(a, y)
							}
						})
					}
					ui.Row().Style(s.Gap(2), s.Align(s.Center), s.NoShrink(true)).Children(func() {
						step(locales.ReviewPrevYear(), "arrow-left", -1)
						pick := ui.NewSignal(fmt.Sprint(b.Want.Peek()))
						ui.Watch(b.Want.Get, func(y, _ int) { pick.Set(fmt.Sprint(y)) })
						ui.Watch(pick.Get, func(v, _ string) {
							y := 0
							fmt.Sscan(v, &y)
							toYear(a, y)
						})
						ui.Select(pick, func() (out []string) {
							for _, y := range b.List.Get() {
								out = append(out, fmt.Sprint(y))
							}
							return out
						}).Label(locales.ReviewWhichYear()).Style(s.Width(92), s.FontFeatures("tnum"))
						step(locales.ReviewNextYear(), "arrow-right", 1)
					})
				}, func() {
					nextM := func(d int) (int, bool) {
						l := b.Yms.Get()
						i := slices.Index(l, b.WantYM.Get()) - d
						if i < 0 || i >= len(l) {
							return 0, false
						}
						return l[i], true
					}
					stepM := func(label, ic string, d int) {
						look.Tool(label, ic).Disabled(func() bool { _, ok := nextM(d); return !ok }).Style(s.Disabled(s.Opacity(0.3))).OnClick(func() {
							if ym, ok := nextM(d); ok {
								goMonth(a, ym)
							}
						})
					}
					ui.Row().Style(s.Gap(2), s.Align(s.Center), s.NoShrink(true)).Children(func() {
						stepM(locales.ReviewPrevMonth(), "arrow-left", -1)
						pickOpen := ui.NewSignal(false)
						btnLabel := ui.ButtonBase().Label(locales.ReviewWhichMonth()).Style(look.Plain, s.Height(34), s.Padding(0, 10, 0, 12), s.FontSize(13), s.FontFeatures("tnum")).
							Disabled(func() bool { return len(b.Yms.Get()) == 0 }).
							OnClick(func() { pickOpen.Set(!pickOpen.Peek()) }).Children(func() {
							ui.Text(func() string {
								ym := b.WantYM.Get()
								if ym <= 0 {
									return locales.ReviewPickMonth()
								}
								y, m := tone.SplitYM(ym)
								return say.MonthYear(time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.Local))
							}).Style(s.NoWrap(true))
							look.Icon("chevron-down", 14).Style(look.Muted)
						})
						ui.Popover(btnLabel, pickOpen, func(p ui.Element) { monthPickPopover(a, p, pickOpen) })
						stepM(locales.ReviewNextMonth(), "arrow-right", 1)
					})
				})
				ui.Box().Style(look.Rest)
				scopeOpen := ui.NewSignal(false)
				scopeBtn := ui.ButtonBase().Label(locales.ReviewScopeLabel()).Style(look.Plain, s.Height(34), s.Padding(0, 9, 0, 12), s.FontSize(13), s.FontWeight(s.Regular), s.MaxWidth(240), s.MinWidth(92), s.When(func() bool { return !b.Scope.Get().Empty() }, look.Bold)).
					OnClick(func() { scopeOpen.Set(!scopeOpen.Peek()) }).Children(func() {
					ui.Text(func() string {
						sc := b.Scope.Get()
						if sc.Empty() {
							return locales.ReviewAllChats()
						}
						for _, o := range b.Scopes.Get() {
							if o.Scope == sc {
								return scopeTitle(o.Scope, o.Name, o.Kind)
							}
						}
						if sc.Source != "" {
							return say.SourceName(sc.Source)
						}
						return locales.ReviewScopeChosen()
					}).Style(look.Rest, look.One)
					look.Icon("chevron-down", 14).Style(look.Muted)
				})
				ui.Popover(scopeBtn, scopeOpen, func(p ui.Element) { scopePickPopover(a, p, scopeOpen) }, ui.Placement{Align: s.End})
				ui.Show(func() bool { return !b.Scope.Get().Empty() }, func() {
					look.Tool(locales.ReviewClearScope(), "x").OnClick(func() { setScope(a, tone.ReviewScope{}) })
				})
			})
		})

		ui.DynamicOn(func() int { return b.Mode.Get() }, func(mode int) {
			if mode == 1 {
				ui.DynamicOn(b.GotM.Get, func(r *tone.MonthReview) {
					if r == nil {
						ui.Column().Style(look.Rest, s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(14)).Children(func() {
							ui.Show(b.None.Get, func() {
								ui.Text(func() string {
									if !b.Scope.Get().Empty() {
										return locales.ReviewNoneScoped()
									}
									return locales.ReviewNoneAll()
								}).Style(look.Muted)
							})
							ui.Show(b.Slow.Get, func() {
								ui.Spinner()
								ui.Text(locales.ReviewReading()).Style(look.Muted)
							})
						})
						return
					}
					ui.ScrollView().TrackScroll(b.Over).Style(look.Rest, look.PageIn).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.MaxWidth(900), s.AlignSelf(s.Center), s.Padding(30, 32, 56, 32), s.Gap(56)).Children(func() {
							(&monthView{MonthReview: r, reviewLook: reviewLook{a: a, words: true}}).draw()
						})
					})
				})
				return
			}
			ui.DynamicOn(b.Got.Get, func(r *tone.Year) {
				if r == nil {
					ui.Column().Style(look.Rest, s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(14)).Children(func() {
						ui.Show(b.None.Get, func() {
							ui.Text(func() string {
								if !b.Scope.Get().Empty() {
									return locales.ReviewNoneScoped()
								}
								return locales.ReviewNoneAll()
							}).Style(look.Muted)
						})
						ui.Show(b.Slow.Get, func() {
							ui.Spinner()
							ui.Text(locales.ReviewReading()).Style(look.Muted)
						})
					})
					return
				}
				ui.ScrollView().TrackScroll(b.Over).Style(look.Rest, look.PageIn).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.MaxWidth(900), s.AlignSelf(s.Center), s.Padding(30, 32, 56, 32), s.Gap(56)).Children(func() {
						(&yearView{a: a, Year: r, words: true}).draw()
					})
				})
			})
		})
		yearDayDialog(a)
		yearShotDialog(a)
		monthShotDialog(a)
	})
}

// openTalk 打開那天的對話，按返回會回到這一頁。
func openTalk(a *app.App, t tone.YearTalk) {
	a.Annual.Day.Set(nil)
	a.OpenRecord(t.ID, t.T, t.Start)
}

// ---------- 那一天 ----------

// yearDayDialog 那天跟好幾個人說過話，先挑要看哪一段。
func yearDayDialog(a *app.App) {
	ui.DialogFor(a.Annual.Day, func(d *app.YearDay, panel ui.Element) {
		n := 0
		for _, t := range d.Talks {
			n += t.N
		}
		panel.Label(say.FullDay(d.At)).Style(look.Pop, s.Width(460), s.Radius(16), look.Low)
		ui.Row().Style(s.Padding(18, 14, 12, 22), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.Column().Style(look.Rest).Children(func() {
				ui.Text(say.FullDay(d.At)).Style(look.H1, s.FontSize(18))
				ui.Text(locales.ReviewDayIn(len(d.Talks), say.Msgs(n))).Style(look.Muted, s.FontSize(13))
			})
			look.Tool(locales.UiClose(), "x").OnClick(func() { a.Annual.Day.Set(nil) })
		})
		ui.ScrollView().Style(s.MinHeight(0), s.Grow(0)).Children(func() {
			ui.Column().Style(s.Padding(0, 12, 14, 12)).Children(func() {
				for _, t := range d.Talks {
					name := t.Name
					if t.Channel != "" {
						name += " #" + t.Channel
					}
					from, to := say.Clock(time.UnixMilli(t.T)), say.Clock(time.UnixMilli(t.End))
					if from != to {
						from = locales.UnitFromTo(from, to)
					}
					ui.ButtonBase().Label(locales.UiJoin(name, say.Msgs(t.N))).Style(s.Direction(s.Horizontal), s.AlignSelf(s.Stretch), s.Gap(12), s.Align(s.Center), s.Height(52), s.Padding(0, 10), s.Radius(10), s.NoShrink(true), look.Press, s.Hover(s.Background(look.Hover))).
						OnClick(func() { openTalk(a, t) }).Children(func() {
						look.Avatar(t.Room, t.Person, t.Name, 34)
						ui.Column().Style(look.Rest, s.Align(s.Start)).Children(func() {
							ui.Text(name).Style(look.One, s.FontWeight(s.Medium))
							ui.Text(from).Style(look.Muted, look.Tiny, s.FontFeatures("tnum"))
						})
						ui.Text(say.Msgs(t.N)).Style(look.Bold, s.TextColor(look.MeText), s.FontFeatures("tnum"), s.NoShrink(true))
					})
				}
			})
		})
	})
}
