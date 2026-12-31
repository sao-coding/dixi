package studio

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"

	"dixi/gui/app"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/pages/privacy"
	"dixi/gui/say"
	"dixi/internal/core"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 猜猜看 ----------

func byIndex(by string) int {
	if by == core.ByFriend {
		return 1
	}
	return 0
}

func indexBy(i int) string {
	if i == 1 {
		return core.ByFriend
	}
	return core.ByMe
}

func responderPills(a *app.App, onSwitch func(string)) {
	at := ui.NewSignal(byIndex(a.QuizBy.Peek()))
	ui.Watch(a.QuizBy.Get, func(now, _ string) {
		if want := byIndex(now); at.Peek() != want {
			at.Set(want)
		}
	})
	ui.Watch(at.Get, func(now, prev int) {
		if now == prev {
			return
		}
		if want := indexBy(now); want != a.QuizBy.Peek() {
			onSwitch(want)
		}
	})
	look.Pills(at, locales.QuizByLabel(), []string{locales.QuizByMe(), locales.QuizByFriend()})
}

func QuizPage(a *app.App) {
	ui.Column().Style(look.Rest, s.Width(s.Fill)).Children(func() {
		ui.Dynamic(func() {
			st := a.State.Get()
			qs := st.Quiz()
			i := a.QuizAt.Get()
			by := a.QuizBy.Get()
			switch {
			case a.QuizBusy.Get():
				quizIntro(a, locales.QuizMaking(), locales.QuizHalfMinute(), func() {
					ui.Box().Style(s.Width(240)).Children(func() { ui.ProgressBar(-1.0).Label(locales.QuizMakingBar()) })
				})
			case len(qs) == 0:
				n, batch := max(st.BatchNo(), 1), ""
				if n > 1 {
					batch = fmt.Sprint(n)
				}
				quizIntro(a, locales.QuizCanYou(), locales.QuizIntro(n, batch), func() {
					ui.Column().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
						responderPills(a, func(who string) { a.QuizBy.Set(who) })
						ui.Text(func() string {
							if a.QuizBy.Get() == core.ByFriend {
								return locales.QuizFriendTip()
							}
							return locales.QuizSelfNote()
						}).Style(look.Muted, s.FontSize(13), s.TextAlign(s.Center))
					})
					look.Act(look.Solid, locales.QuizBegin(), "").OnClick(func() { a.PrepareQuiz(false) })
				})
			case i >= len(qs):
				score(a, st, qs, by)
			default:
				question(a, st, qs, i, by)
			}
		})
	})
}

func quizIntro(a *app.App, name, text string, more func()) {
	a.Head(true, func() { look.Heading(locales.QuizTitle(a.MeCode(), a.Whose()), locales.QuizTitleSub) })
	a.Sheet(true, func() {
		ui.Column().Style(look.Rest, s.Align(s.Center), s.Justify(s.Center), s.Padding(24)).Children(func() {
			ui.Column().Style(s.MaxWidth(400), s.Align(s.Center), s.Gap(18)).Children(func() {
				ui.Column().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Text(name).Style(look.H1)
					look.Para(text).Style(look.Muted, s.TextAlign(s.Center))
				})
				more()
			})
		})
	})
}

// track 是每一題的結果：橘色是被騙、灰色是答對。
func track(gs map[string]core.Guess, qs []tone.Pair, at int) {
	ui.Row().Style(s.Gap(3), s.Width(s.Fill)).Children(func() {
		for i, p := range qs {
			c, name := look.Them, "none"
			if g, ok := gs[p.ID]; ok && g.Right {
				c, name = s.Palette.TextMuted, "right"
			} else if ok {
				c, name = look.MeText, "wrong"
			} else if i == at {
				c, name = s.Palette.Text, "now"
			}
			ui.Box().Tooltip(locales.QuizDot(fmt.Sprint(i+1), name)).Style(s.Grow(1), s.Basis(0), s.Height(4), s.Radius(2), s.Background(c))
		}
	})
}

func question(a *app.App, st *app.Saved, qs []tone.Pair, i int, by string) {
	p := qs[i]
	in := s.Of()
	if a.QuizSeen != p.ID { // 換題才滑進來，答完重畫時不動
		a.QuizSeen, in = p.ID, look.SlideIn(1)
	}
	opts := [][]string{p.Reply, st.Answers[p.ID]}
	// 用題目的 id 決定左右，重新整理也不會換邊
	seed := uint64(0)
	for _, c := range p.ID {
		seed = seed*31 + uint64(c)
	}
	first := rand.New(rand.NewPCG(seed, 9)).IntN(2)
	gs := st.GuessesOf(by)
	g, answered := gs[p.ID]
	next := func() { a.QuizAt.Set(i + 1) }
	a.Head(true, func() {
		look.Avatar(p.Room, p.PartnerID, p.Partner, 32)
		look.Heading(say.With1(&p), func() string { return locales.UiJoin(say.When(p.T), say.SourceName(p.Source)) })
		b, batch := max(st.BatchNo(), 1), ""
		if b > 1 {
			batch = fmt.Sprint(b)
		}
		no := locales.QuizNo(b, batch, fmt.Sprint(i+1), fmt.Sprint(len(qs)))
		ui.Text(no).Style(look.Muted, s.FontSize(13), s.NoShrink(true))
	})
	a.Sheet(true, func() {
		privacy.OneCharReminder(a)
		ui.Row().Style(s.Padding(10, 20, 0, 20), s.Gap(10), s.Align(s.Center), s.Wrap(true), s.NoShrink(true)).Children(func() {
			responderPills(a, a.StartQuizAs)
			if by == core.ByMe {
				ui.Text(locales.QuizSelfNote()).Style(look.Muted, look.Tiny, look.Rest)
			} else {
				ui.Text(locales.QuizFriendTip()).Style(look.Muted, look.Tiny, look.Rest)
			}
		})
		ui.Box().Style(s.Padding(10, 20, 0, 20), s.NoShrink(true)).Children(func() { track(gs, qs, i) })
		mid := s.Of(s.Width(s.Fill), s.MaxWidth(680), s.AlignSelf(s.Center), s.Padding(20, 24))
		// 上文一開始就停在最後面，要回的那一句一定看得到
		talk, more := ui.NewScrollState(), ui.NewScrollState()
		var said []ui.Reader[bool]
		inView := ui.InViewOptions{Amount: 0.6, Margin: s.Edges{Bottom: -36}}
		look.Scroller(talk, s.Of(s.Grow(1), s.Basis(0), s.MinHeight(150), in), func(sv ui.Element) {
			sv.FollowEnd().Children(func() {
				ui.Column().Style(mid, s.Gap(10), s.MinHeight(s.Fill), s.Justify(s.End)).Children(func() {
					for _, t := range p.Context {
						ui.Column().Style(s.Gap(3), s.Align(s.Start), s.When(t.Me, s.Of(s.Align(s.End)))).Children(func() {
							if t.Who != "" && !t.Me { // 群組要看得出是誰說的
								ui.Text(t.Who).Style(look.Muted, look.Tiny, s.Padding(0, 0, 0, 14))
							}
							for _, m := range t.Msgs {
								said = append(said, ui.Text(m).Style(look.Bub, s.When(t.Me, look.BubMe)).InView(inView))
							}
						})
					}
				})
			})
		}, func() {
			look.MorePill(talk, func() string { return look.MoreText(look.HiddenBelow(said)) })
		})
		ui.Column().Style(mid, s.Gap(14), s.MinHeight(0), s.Padding(16, 24, 22, 24), in).Children(func() {
			shown := ui.Keyframes([]ui.Keyframe{{At: 0, Value: 0}, {At: 260 * look.Ms, Value: 1, Ease: ui.EaseOut}}, ui.KeyframeOptions{NonMotion: true})
			ask := ui.Text(func() string {
				switch {
				case !answered:
					return locales.QuizWhich()
				case g.Right:
					return locales.QuizRight()
				}
				return locales.QuizFooled()
			}).Style(look.H2)
			if answered && !g.Right {
				ask.Style(s.TextColor(look.MeText))
			}
			if answered {
				ask.Style(ui.LiveOpacity(shown))
			}
			var seen [2][]ui.Reader[bool]
			look.Scroller(more, s.Of(s.MinHeight(104), s.Shrink(1)), func(sv ui.Element) {
				sv.Children(func() {
					ui.Row().Style(s.Gap(12), s.Align(s.Stretch), s.Shrink(0)).Children(func() {
						for k := range 2 {
							which := (k + first) % 2
							el := ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.MinHeight(104), s.Gap(4), s.Padding(14, 16), s.Radius(14), s.BorderWidth(1), look.Line, s.Background(look.Side), s.Align(s.Start), look.Press)
							if answered {
								el.Style(s.When(which == 0, s.Of(s.BorderColor(look.MeText))), s.When(which == 1, s.Of(s.Opacity(0.7))))
								if which == 0 { // 正確答案輕輕彈一下
									el.Style(ui.LivePose(func() s.Transform { x := shown.Get(); return s.Transform{Scale: 1 + 0.08*x*(1-x)} }))
								}
							} else {
								pick := func() { a.Guess(p.ID, which == 0) }
								el.Style(s.Hover(s.Background(look.Hover), s.BorderColor(s.Palette.TextMuted)), look.Focus).Role(ui.RoleButton).Focusable().
									Label(locales.QuizPick([]string{"left", "right"}[k], strings.Join(opts[which], locales.QuizListSep()))).OnClick(pick).OnShortcut(0, []ui.Key{ui.Key1, ui.Key2}[k], pick)
							}
							el.Children(func() {
								label := locales.QuizPress(fmt.Sprint(k + 1))
								if answered {
									label = []string{locales.QuizYourReply(), locales.QuizAiReply()}[which]
								}
								if n := len(opts[which]); n > 1 { // 兩邊長短不一樣時看得出來
									label = locales.UiJoin(label, locales.QuizTotal(n, fmt.Sprint(n)))
								}
								tag := ui.Text(label).Style(look.Muted, look.Tiny)
								if answered {
									tag.Style(ui.LiveOpacity(shown))
								}
								for _, m := range opts[which] {
									seen[k] = append(seen[k], ui.Text(m).Style(s.FontSize(17), s.FontWeight(s.Medium), s.LineHeight(1.5)).InView(inView))
								}
							})
						}
					})
				})
			}, func() {
				// 左右各一顆，放在自己那張卡片下面
				ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
					for k := range 2 {
						ui.Row().Style(s.Grow(1), s.Basis(0), s.Justify(s.Center)).Children(func() {
							ui.Show(func() bool { return look.HiddenBelow(seen[k]) > 0 || look.HiddenBelow(seen[1-k]) == 0 }, func() {
								look.MorePill(more, func() string { return look.MoreText(look.HiddenBelow(seen[k])) })
							})
						})
					}
				})
			})
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Height(34)).Children(func() {
				if answered {
					look.Act(look.Solid, locales.QuizNext(), "").OnClick(next).OnShortcut(0, ui.KeyEnter, next)
					look.Act(look.Ghost, locales.QuizFull(), "eye").OnClick(func() { a.Full.Set(&p) })
				} else {
					if st.Result.More {
						look.Act(look.Ghost, locales.QuizNewBatch(), "").Tooltip(locales.QuizNewBatchTip()).OnClick(a.NewQuestions)
					}
					ui.Box().Style(look.Rest)
					look.Act(look.Ghost, locales.QuizSkip(), "").OnClick(next)
				}
			})
		})
	})
}

func score(a *app.App, st *app.Saved, qs []tone.Pair, by string) {
	meN, meFooled, frN, frFooled := st.TallySplit()
	n, fooled := meN, meFooled
	if by == core.ByFriend {
		n, fooled = frN, frFooled
	}
	gs := st.GuessesOf(by)
	a.Head(true, func() {
		look.Heading(locales.QuizTitle(a.MeCode(), a.Whose()), locales.QuizTitleSub)
		look.Act(look.Solid, locales.QuizGoChat(), "").OnClick(func() { a.Page.Set("chat") })
	})
	a.Sheet(true, func() {
		ui.ScrollView().Style(look.Rest).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(940), s.AlignSelf(s.Center), s.Padding(30, 32, 40, 32), s.Gap(26)).Children(func() {
				// 次要的按鈕放在分數下面：都擠標題列的話，英文小視窗的標題會被截掉
				again := func() {
					ui.Row().Style(s.Gap(8), s.Wrap(true), s.Margin(10, 0, 0, 0)).Children(func() {
						if by == core.ByMe && frN < len(qs) {
							look.Act(look.Plain, locales.QuizSwitchFriend(), "").OnClick(func() { a.StartQuizAs(core.ByFriend) })
						} else if by == core.ByFriend && meN < len(qs) {
							look.Act(look.Plain, locales.QuizSwitchMe(), "").OnClick(func() { a.StartQuizAs(core.ByMe) })
						}
						if st.Result.More {
							look.Act(look.Plain, locales.QuizNewBatch(), "").Tooltip(locales.QuizNewBatchTip()).OnClick(a.NewQuestions)
						}
						look.Act(look.Plain, locales.QuizAiAgain(), "rotate-ccw").OnClick(func() { a.PrepareQuiz(false) })
					})
				}
				scoreLine := func(who string, cnt, fld int) string {
					if who == core.ByFriend {
						return locales.QuizScoreFriend(cnt, fmt.Sprint(cnt), fmt.Sprint(fld))
					}
					return locales.QuizScore(cnt, fmt.Sprint(cnt), fmt.Sprint(fld))
				}
				ui.Column().Style(s.Gap(10)).Children(func() {
					about := locales.QuizBatch(map[bool]string{true: "yes", false: "other"}[st.Result.More], fmt.Sprint(st.BatchNo()))
					ui.Text(about).Style(look.Muted, s.FontSize(13))
					if meN > 0 && frN > 0 {
						ui.Row().Style(s.Gap(12), s.Wrap(true), s.Align(s.Stretch)).Children(func() {
							for _, card := range []struct {
								who      string
								cnt, fld int
							}{{core.ByFriend, frN, frFooled}, {core.ByMe, meN, meFooled}} {
								active := by == card.who
								ui.Column().Role(ui.RoleButton).Focusable().Label(locales.QuizScoreBy(card.who)).OnClick(func() { a.QuizBy.Set(card.who) }).
									Style(s.Grow(1), s.Basis(0), s.MinWidth(220), s.Gap(4), s.Padding(14, 16), s.Radius(12), s.BorderWidth(1), look.Line, s.Background(look.Side), look.Press, look.Focus,
										s.Hover(s.Background(look.Hover)), s.When(active, s.Of(s.BorderColor(s.Palette.Text)))).Children(func() {
									ui.Text(locales.QuizScoreBy(card.who)).Style(look.Muted, look.Tiny, look.Bold)
									ui.Text(scoreLine(card.who, card.cnt, card.fld)).Style(look.H1, s.FontSize(16))
									if card.who == core.ByMe {
										ui.Text(locales.QuizSelfNote()).Style(look.Muted, look.Tiny)
									} else {
										ui.Text(locales.QuizNotDoneCount(card.cnt, fmt.Sprint(card.cnt))).Style(look.Muted, look.Tiny)
									}
								})
							}
						})
					} else if n == 0 {
						if by == core.ByFriend {
							ui.Text(locales.QuizSkippedAllFriend()).Style(look.H1)
						} else {
							ui.Text(locales.QuizSkippedAll()).Style(look.H1)
						}
						again()
						return
					} else {
						ui.Text(locales.QuizScoreBy(by)).Style(look.Muted, look.Tiny, look.Bold)
						ui.Text(scoreLine(by, n, fooled)).Style(look.H1, s.FontSize(24))
						if by == core.ByMe {
							ui.Text(locales.QuizSelfNote()).Style(look.Muted, s.FontSize(13))
						}
					}
					if n > 0 {
						msg := locales.QuizEasy()
						if by == core.ByFriend {
							msg = locales.QuizEasyFriend()
						}
						switch pct := fooled * 100 / n; {
						case n < 8:
							msg = locales.QuizFew()
						case pct >= 40:
							msg = locales.QuizNearChance()
						case pct >= 20:
							msg = locales.QuizSomewhat()
						}
						look.Para(msg).Style(look.Muted, s.FontSize(15))
					}
					again()
				})
				track(gs, qs, -1)
				var rs []charts.Rank
				for i, v := range st.Versions {
					// 不同批題目的分數不能比；另一個帳號帶來的，考的是別的題目；自己跟朋友也不能混在一起比
					if v.T == st.Now || v.Of != "" || v.BatchNo() != st.BatchNo() {
						continue
					}
					vn, vf := v.N, v.Fooled
					if by == core.ByFriend {
						vn, vf = v.FriendN, v.FriendFooled
					}
					if vn >= 8 {
						rs = append(rs, charts.Rank{Name: locales.QuizVersion(fmt.Sprint(i + 1)), Me: float64(vf * 100 / vn), Others: 50})
					}
				}
				if len(rs) > 0 && n > 0 {
					ui.Column().Children(func() {
						sub := locales.QuizTrendSub()
						if by == core.ByFriend {
							sub = locales.QuizTrendSubFriend()
							if st.BatchNo() > 1 {
								sub = locales.QuizTrendSubFriendBatch(fmt.Sprint(st.BatchNo()))
							}
						} else if st.BatchNo() > 1 {
							sub = locales.QuizTrendSubBatch(fmt.Sprint(st.BatchNo()))
						}
						charts.Section(locales.QuizTrend(), sub)
						charts.Ranks(locales.QuizTrendWhat(), locales.QuizTrendFooled(), locales.QuizTrendChance(), "%", append(rs, charts.Rank{Name: locales.QuizThisVersion(), Me: float64(fooled * 100 / n), Others: 50}))
					})
				}
				gapTable(a, st)
				ui.Column().Children(func() {
					who, col := s.Of(s.Width(170), s.NoShrink(true)), s.Of(look.Rest, s.Basis(0), s.SingleLine(true))
					ui.Row().Style(s.Gap(16), s.Height(32), s.Align(s.Center), look.Muted, look.Tiny, s.BorderWidth(0, 0, 1, 0), look.Line, s.Padding(0, 8)).Children(func() {
						ui.Text(locales.QuizColWho()).Style(who)
						ui.Text(locales.QuizYourReply()).Style(col)
						ui.Text(locales.QuizAiReply()).Style(col)
						ui.Text(locales.QuizColResult()).Style(s.Width(resultWidth()), s.NoShrink(true))
					})
					for _, p := range qs {
						g, ok := gs[p.ID]
						ui.Row().Role(ui.RoleButton).Focusable().Label(locales.QuizSeeChat(p.Partner)).OnClick(func() { a.Full.Set(&p) }).
							Style(s.Gap(16), s.Height(52), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), look.Line, s.Padding(0, 8), s.Hover(s.Background(look.Hover)), look.Press).Children(func() {
							ui.Row().Style(who, s.Gap(10), s.Align(s.Center)).Children(func() {
								look.Avatar(p.Room, p.PartnerID, p.Partner, 28)
								ui.Column().Style(look.Rest).Children(func() {
									ui.Text(p.Partner).Style(look.One)
									ui.Text(say.Day(p.T)+say.InChannel(&p, locales.QuizListSep())).TooltipTruncated().Style(look.Muted, look.Tiny, look.One)
								})
							})
							ui.Text(strings.Join(p.Reply, locales.ChatLineSep())).Style(col)
							ui.Text(strings.Join(st.Answers[p.ID], locales.ChatLineSep())).Style(col, look.Muted)
							switch {
							case !ok:
								ui.Text(locales.QuizSkipped()).Style(s.Width(resultWidth()), s.NoShrink(true), look.Muted)
							case g.Right:
								ui.Text(locales.QuizSpotted()).Style(s.Width(resultWidth()), s.NoShrink(true), look.Muted)
							default:
								ui.Text(locales.QuizWasFooled()).Style(s.Width(resultWidth()), s.NoShrink(true), s.TextColor(look.MeText), look.Bold)
							}
						})
					}
				})
			})
		})
	})
}

// resultWidth 是清單最後一欄「結果」的寬度，英文的字比較長。
func resultWidth() float32 {
	if say.English() {
		return 60
	}
	return 48
}

// gapTable 用同一套算法量你和 AI 的回覆，列出哪裡還不像。
func gapTable(a *app.App, st *app.Saved) {
	gs := st.Gaps()
	ui.Column().Children(func() {
		ui.Row().Style(s.Gap(16), s.Align(s.Start)).Children(func() {
			ui.Box().Style(look.Rest).Children(func() {
				charts.Section(locales.QuizGapTitle(), locales.QuizGapSub(len(st.Quiz()), fmt.Sprint(len(st.Quiz()))))
			})
			words := st.TopAIWords()
			if gs[0].Off() >= 1 || len(core.Unwritten(st.Skill, words)) > 0 {
				look.Act(look.Solid, locales.QuizRevise(), "").Disabled(func() bool { return a.Busy.Get() != "" }).OnClick(a.Revise)
			}
		})
		k := look.Grow()
		look.WhenSeen(ui.Row().Style(s.Padding(0, 0, 10, 0)).Children(func() { charts.Legend(locales.NameYou(), "AI") }), k)
		top := gs[:min(len(gs), 7):min(len(gs), 7)]
		for _, g := range gs[len(top):] { // 量用字的三列不能因為排後面就看不到
			if tone.IsWordGap(g.ID) {
				top = append(top, g)
			}
		}
		gs = top
		for i, g := range gs {
			top := max(g.Me, g.AI, 0.1)
			ui.Row().Style(s.Gap(16), s.Height(48), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
				ui.Text(say.Ours(say.NameOf(g.Name))).Style(s.Width(170), s.NoShrink(true))
				ui.Column().Style(look.Rest, s.Gap(4)).Children(func() {
					ui.Box().Style(s.Height(8), s.Radius(2), s.Width(s.Percent(float32(max(g.Me/top*100, 0.6)))), s.Background(look.Me), look.Reach(k, i, len(gs), 0))
					ui.Box().Style(s.Height(8), s.Radius(2), s.Width(s.Percent(float32(max(g.AI/top*100, 0.6)))), s.Background(s.Palette.BorderStrong), look.Reach(k, i, len(gs), 0))
				})
				unit := ""
				if g.Percent {
					unit = "%"
				}
				ui.Text(locales.QuizGapValue(say.Num(g.Me)+unit, say.Num(g.AI)+unit)).Style(s.Width(150), s.NoShrink(true), s.TextAlign(s.End), s.FontFeatures("tnum"))
				state := ui.Text(map[bool]string{true: locales.QuizNeedsFix(), false: locales.QuizClose()}[g.Off() >= 1]).Style(s.Width(48), s.NoShrink(true), look.Muted)
				if g.Off() >= 1 {
					state.Style(s.TextColor(look.MeText), look.Bold)
				}
			})
		}
		aiLine(a, st)
	})
}

// aiLine 列出 AI 愛講、你幾乎不講的詞。
func aiLine(a *app.App, st *app.Saved) {
	ws := st.SaidByAI()
	if len(ws) == 0 {
		return
	}
	done, section := "yes", core.AvoidSection(st.Skill)
	if slices.ContainsFunc(ws, func(w string) bool { return !strings.Contains(section, w) }) {
		done = "other"
	}
	look.Para(locales.QuizAiWords(done, strings.Join(ws, locales.WriteListSep()))).Style(look.Muted, s.FontSize(13), s.Padding(12, 0, 0, 0), s.BorderWidth(1, 0, 0, 0), look.Line)
}
