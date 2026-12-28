// Package habits 是說話習慣那一頁，除了「對象」分頁。
package habits

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"dixi/gui/app"
	"dixi/gui/cards"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/pages/imports"
	"dixi/gui/pages/people"
	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/internal/lang"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 說話習慣 ----------

func Page(a *app.App) {
	names := []string{locales.ToneTabOverview(), locales.ToneTabWords(), locales.ToneTabPace(), locales.ToneTabChange(), locales.ToneTabPeople()}
	if a.State.Peek().Target != "" { // 別人的語氣只有你一個對象，沒什麼好比
		names = names[:4]
	}
	a.Head(true, func() {
		look.Heading(locales.ToneTitle(), func() string {
			r := a.State.Get().Result
			switch {
			case r == nil:
				return ""
			case a.Calc.Get():
				return locales.ToneRecalc()
			}
			from := time.UnixMilli(r.Since).Format(locales.ToneMonthLayout())
			k := a.Kind.Get()
			x := r.Rel[k]
			switch {
			case a.Tab.Get() == 4 || k == "" || x == nil:
				if n, mine := people.InRooms(&r.Stats); n > 0 && mine == r.Stats.Total {
					return locales.ToneHeadMine(n, say.Commas(float64(n)), from)
				}
				return locales.ToneHeadAll(r.Profile.People, say.Commas(float64(r.Profile.People)), from)
			case k == tone.Solo:
				return locales.ToneHeadSolo(x.People, say.Commas(float64(x.People)), from)
			case k == tone.Rooms:
				n, _ := people.InRooms(&x.Stats)
				return locales.ToneHeadRooms(n, say.Commas(float64(n)), from)
			}
			return locales.ToneHeadKind(say.RelationWho(k), from)
		})
		look.Act(look.Plain, locales.ToneSaveImage(), "").Tooltip(locales.ToneSaveImageTip()).OnClick(func() { cards.MakeCard(a) })
		ui.Show(func() bool { return a.State.Get().Skill == "" }, func() { a.MakeButton(look.Solid) })
	})
	// 分頁自己一列：跟標題擠同一列的話，視窗小的時候標題會被擠到看不見
	ui.Row().DragWindow().Style(s.Height(44), s.NoShrink(true), s.Align(s.Center), s.Padding(0, 0, 8, 12)).Children(func() {
		look.Tabs(a.Tab, []string{"overview", "type", "clock", "trending-up", "users"}, names)
	})
	a.Sheet(true, func() {
		was := a.Tab.Peek()
		page := s.Of(s.Width(s.Fill), s.MaxWidth(980), s.AlignSelf(s.Center), s.Padding(22, 28, 48, 28), s.Gap(44))
		ui.DynamicOn(a.Tab.Get, func(tab int) {
			dir := float32(1)
			if tab < was {
				dir = -1
			}
			if tab != was {
				a.Over = ui.NewScrollState()
			}
			was = tab
			if tab == 4 { // 標關係的時候會一直重算，這頁自己更新，不整頁重畫
				ui.ScrollView().TrackScroll(a.Over).Style(look.Rest, look.SlideIn(dir)).Children(func() { ui.Column().Style(page).Children(func() { people.PeopleTab(a) }) })
				return
			}
			type key struct {
				r    *tone.Result
				kind string
			}
			first := true
			ui.DynamicOn(func() key { return key{a.State.Get().Result, a.Kind.Get()} }, func(k key) {
				r := k.r
				if r != nil && k.kind != "" {
					r = r.Only(k.kind)
				}
				if r == nil {
					return
				}
				in := s.Of()
				if first {
					in, first = look.SlideIn(dir), false
				}
				ui.ScrollView().TrackScroll(a.Over).Style(look.Rest, in).Children(func() {
					ui.Column().Style(page).Children(func() {
						if tab > 0 && r.Stats.Version != tone.StatsVersion {
							look.Para(locales.ToneRedoing()).Style(look.Muted)
							return
						}
						imports.AskWho(a, k.r)
						kinds(a, k.r)
						switch tab {
						case 1:
							wordsTab(a, r)
						case 2:
							rhythmTab(a, r)
						case 3:
							changeTab(a, r)
						default:
							overTab(a, r)
						}
					})
				})
			})
		})
	})
}

// kinds 切換只看一對一、群組，或朋友、家人、同事。兩種都有、標過關係才會出現。
func kinds(a *app.App, r *tone.Result) {
	ids, names := []string{""}, []string{locales.ToneAll()}
	for _, k := range append([]string{tone.Solo, tone.Rooms}, chat.Relations...) {
		if x := r.Rel[k]; x != nil {
			ids, names = append(ids, k), append(names, people.KindName(k, x))
		}
	}
	at := ui.NewSignal(max(0, slices.Index(ids, a.Kind.Peek())))
	ui.Watch(at.Get, func(i, _ int) { a.Lit.Set(app.Lit{}); a.Find.Set(""); a.Kind.Set(ids[i]) })
	ui.Column().Style(s.Gap(8), s.Width(s.Fill), s.Margin(0, 0, -20, 0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
			if len(ids) > 1 {
				people.KindPicker(a, at, names)
			}
			ui.Box().Style(look.Rest)
			look.Act(look.Small(look.Plain), locales.ToneYearWeights(), "").Tooltip(locales.ToneYearWeightsTip()).OnClick(a.ShowYears)
		})
		if x := r.Rel[a.Kind.Peek()]; x != nil && x.Profile.Mine < tone.Enough {
			ui.Text(locales.ToneThinSample(x.Profile.Mine, say.Commas(float64(x.Profile.Mine)))).Style(look.Muted, s.FontSize(13))
		}
	})
}

func overTab(a *app.App, r *tone.Result) {
	p, st := r.Profile, r.Stats
	ui.RichText(func() {
		hot := s.Of(s.TextColor(look.MeText), s.FontWeight(s.Bold))
		if st.Total > 0 {
			ui.Text(locales.ToneSaidLead(say.KindCode(a.Kind.Peek())))
			ui.Text(locales.ToneSaidCount(st.Total, say.Thousands(st.Total))).Style(hot)
			if _, n := people.InRooms(&st); n > 0 && n < st.Total {
				ui.Text(locales.ToneSaidInRooms(n, say.Thousands(n)))
			}
			ui.Text(locales.ToneSaidStop())
		}
		ui.Text(locales.ToneLenLead())
		ui.Text(locales.ToneLenValue(p.Len, fmt.Sprint(p.Len))).Style(hot)
		ui.Text(locales.ToneLenOthers(p.LenOth, fmt.Sprint(p.LenOth)))
		ui.Text(locales.ToneBurstValue(fmt.Sprintf("%.0f", p.Burst/10))).Style(hot)
		ui.Text(locales.ToneBurstTail())
		if st.WaitMe > 0 {
			ui.Text(locales.ToneWaitLead())
			ui.Text(say.Span(st.WaitMe)).Style(hot)
			ui.Text(locales.ToneWaitTail())
		}
		ui.Text(locales.ToneSaidStop())
	}).Style(s.FontSize(22), s.LineHeight(1.65), s.FontWeight(s.Medium), s.MaxWidth(800))
	if st.Version == tone.StatsVersion && st.TopicOpens >= tone.MinTopicRank {
		rate := tone.TopicRate(st.TopicReplied, st.TopicOpens)
		ui.RichText(func() {
			ui.Text(locales.ToneOpenLead())
			if rate >= 100 {
				ui.Text(locales.ToneOpenAlways()).Style(s.TextColor(look.MeText), look.Bold)
				ui.Text(locales.ToneOpenAlwaysTail())
			} else {
				ui.Text(locales.ToneOpenShareLead())
				ui.Text(say.TopicShareText(rate)).Style(s.TextColor(look.MeText), look.Bold)
				ui.Text(locales.ToneOpenShareTail())
			}
		}).Style(s.FontSize(15), s.LineHeight(1.5), s.Margin(-24, 0, 0, 0)).
			Tooltip(locales.ToneOpenTip(say.Commas(float64(st.TopicOpens)), say.Commas(float64(st.TopicReplied))))
	}
	if len(a.DotsOf(r)) > 0 {
		ui.Column().Style(s.ZIndex(1)).Children(func() { dotField(a, r) })
		if st.Version == tone.StatsVersion {
			records(a, r)
		}
	}
	if rs := p.Distinct(5); len(rs) > 0 {
		versus(a, a.State.Peek(), rs)
	}
	yearsBlock(a, a.State.Peek().Result)
	personaBlock(a, a.State.Peek().Result)
}

func wordsTab(a *app.App, r *tone.Result) {
	p, st := r.Profile, r.Stats
	if rs := p.Distinct(14); len(rs) > 0 {
		versus(a, a.State.Peek(), rs)
	}
	var ends []charts.Rank
	for _, x := range p.Rates {
		if w := strings.TrimPrefix(x.Name, "句尾"); strings.HasPrefix(x.ID, lang.EndPrefix) && x.Me > 0 {
			ends = append(ends, charts.Rank{Name: locales.ToneQuoted(strings.Trim(w, "「」")), Me: x.Me, Others: x.Others})
		}
	}
	slices.SortStableFunc(ends, func(a, b charts.Rank) int { return int((b.Me - a.Me) * 10) })
	var opens, emoji []charts.Rank
	for _, x := range st.Openers {
		opens = append(opens, charts.Rank{Name: locales.ToneQuoted(x.Word), Me: x.Me, Others: x.Others})
	}
	for _, x := range st.Emoji {
		emoji = append(emoji, charts.Rank{Name: x.Word, Me: float64(x.N)})
	}
	charts.PairOf(func() {
		charts.Section(locales.ToneEndsTitle(), "")
		charts.Ranks(locales.TonePer100(), locales.NameYou(), locales.NameOthers(), "", ends[:min(8, len(ends))])
	}, func() {
		charts.Section(locales.ToneOpenersTitle(), "")
		if len(opens) == 0 {
			ui.Text(locales.ToneNoOpeners()).Style(look.Muted)
			return
		}
		charts.Ranks(locales.TonePer100Replies(), locales.NameYou(), locales.NameOthers(), "", opens)
	})
	charts.PairOf(func() {
		charts.Section(locales.ToneEmojiTitle(), "")
		if len(emoji) == 0 {
			ui.Text(locales.ToneNoEmoji()).Style(look.Muted)
			return
		}
		charts.Ranks(locales.ToneEmojiCount(), locales.NameYou(), "", "", emoji)
	}, func() {
		laugh, sum, best := tone.Compared{}, 0, 0
		for i, n := range st.Laugh {
			laugh.Me = append(laugh.Me, float64(n))
			if sum += n; n > st.Laugh[best] {
				best = i
			}
		}
		if sum == 0 {
			charts.Section(locales.ToneLaughAsk(), "")
			ui.Text(locales.ToneNoLaugh()).Style(look.Muted)
			return
		}
		name := func(i int) string {
			if i == len(st.Laugh)-1 {
				return locales.ToneLaughCountMore(fmt.Sprint(i + 1))
			}
			return locales.ToneLaughCount(fmt.Sprint(i + 1))
		}
		charts.Section(locales.ToneLaughTitle(name(best)), locales.ToneLaughSub(sum, say.Thousands(sum), fmt.Sprintf("%d%%", st.Laugh[best]*100/sum)))
		charts.Columns(laugh, charts.Bars{What: locales.ToneLaughWhat(), Height: 220, Values: true, Names: func(i int) string {
			if i == len(st.Laugh)-1 {
				return fmt.Sprintf("%d+", i+1)
			}
			return name(i)
		}, Tip: func(i int) string { return locales.ToneLaughTip(name(i), fmt.Sprint(st.Laugh[i])) }})
	})
	mediaSection(a, r)
	longBlock(a, r)
	if len(p.Phrases) > 0 && a.Kind.Peek() == "" {
		phrases(a)
	}
}

func rhythmTab(a *app.App, r *tone.Result) {
	st, short := r.Stats, max(r.Profile.Len, 1)
	within := func(v []float64, n int) (sum float64) {
		for _, x := range v[:min(n, len(v))] {
			sum += x
		}
		return sum
	}
	paceBlock(a, r)
	ui.Column().Children(func() {
		ui.Row().Style(s.Align(s.Start)).Children(func() {
			ui.Box().Style(look.Rest).Children(func() {
				charts.Section(locales.ToneShortTitle(say.Pct(within(st.Len.Me, short)), short, fmt.Sprint(short)), locales.ToneOthersShare(say.Pct(within(st.Len.Others, short))))
			})
			charts.Legend(locales.NameYou(), locales.ToneOthersAvg())
		})
		name := func(i int) string {
			if i == tone.LenBins-1 {
				return fmt.Sprintf("%d+", tone.LenBins)
			}
			return fmt.Sprint(i + 1)
		}
		charts.Columns(st.Len, charts.Bars{What: locales.ToneLenShare(), Unit: "%", Height: 230, Names: func(i int) string {
			if i%2 == 1 && i != tone.LenBins-1 {
				return ""
			}
			return locales.ToneLenAxis(name(i))
		}, Tip: func(i int) string {
			return charts.Both(locales.ToneLenTip(i+1, name(i)), st.Len.Me[i], st.Len.Others[i])
		}})
	})
	charts.PairOf(func() {
		charts.Section(locales.ToneBurstTitle(say.Pct(100-st.Burst.Me[0])), locales.ToneBurstSub(say.Pct(100-st.Burst.Others[0])))
		name := func(i int) string {
			if i == 4 {
				return locales.ToneBurstBinMore("5")
			}
			return locales.ToneBurstBin(i+1, fmt.Sprint(i+1))
		}
		charts.Columns(st.Burst, charts.Bars{What: locales.ToneReplyShare(), Unit: "%", Height: 220, Values: true, Names: name, Tip: func(i int) string { return charts.Both(name(i), st.Burst.Me[i], st.Burst.Others[i]) }})
	}, func() {
		if st.WaitMe == 0 {
			people.RoomRanks(r)
			return
		}
		what := locales.ToneReplySub(say.Span(st.WaitOthers))
		if st.Rooms > 0 {
			what = locales.ToneReplySubSolo(say.Span(st.WaitOthers))
		}
		charts.Section(locales.ToneReplyTitle(say.Span(st.WaitMe)), what)
		// tone.ReplyBins 的名稱是資料，這裡照順序換成畫面的字
		name := func(i int) string { return locales.ToneReplyBin([]string{"m1", "m5", "m30", "h2", "more"}[i]) }
		charts.Columns(st.Reply, charts.Bars{What: locales.ToneReplyShare(), Unit: "%", Height: 220, Values: true, Names: name, Tip: func(i int) string { return charts.Both(name(i), st.Reply.Me[i], st.Reply.Others[i]) }})
	})
	ui.Column().Children(func() {
		day, hour := charts.Peak(st.Week)
		charts.Section(locales.TonePeakTitle(say.WeekLong(day), say.HourMark(hour)), locales.TonePeakSub())
		charts.Punch(st.Week)
	})
	if st.WaitMe == 0 { // 只有群組，不知道誰在問誰
		return
	}
	ui.Column().Children(func() {
		what := locales.ToneAskSub(fmt.Sprintf("%.0f", st.AskOthers))
		if st.Rooms > 0 {
			what = locales.ToneAskSubSolo(fmt.Sprintf("%.0f", st.AskOthers))
		}
		charts.Section(locales.ToneAskTitle(fmt.Sprintf("%.0f", st.AskMe)), what)
	})
}

// changeTab 是你的語氣這段時間怎麼變。
func changeTab(a *app.App, r *tone.Result) {
	st := r.Stats
	c := st.Change
	hasHours := len(tone.ComparableYearHours(st.YearHours, tone.MinYearHourMsgs)) >= 2
	if len(c.Starts) == 0 && len(st.Months) < 2 && !hasHours {
		look.Para(locales.ToneTooShort()).Style(look.Muted)
		return
	}
	words := func(ps []tone.Phrase, none string) {
		if len(ps) == 0 {
			ui.Text(none).Style(look.Muted)
			return
		}
		var rs []charts.Rank
		for _, p := range ps {
			rs = append(rs, charts.Rank{Name: p.Word, Me: p.Me, Others: p.Others})
		}
		charts.Ranks(locales.TonePer1000(), locales.ToneRecent(), locales.ToneBefore(), "", rs)
	}
	if c.Split > 0 {
		since := time.UnixMilli(c.Split).Format(locales.ToneMonthLayout())
		charts.PairOf(func() {
			charts.Section(locales.ToneRising(), locales.ToneSince(since))
			words(c.Rising, locales.ToneNoRising())
		}, func() {
			charts.Section(locales.ToneFading(), locales.ToneSince(since))
			words(c.Fading, locales.ToneNoFading())
		})
	}
	if len(c.Starts) > 0 && len(c.Trends) == 0 {
		ui.Column().Children(func() {
			charts.Section(locales.ToneHabitsChange(), "")
			ui.Text(locales.ToneSteady()).Style(look.Muted)
		})
	}
	if len(c.Trends) > 0 {
		ui.Column().Children(func() {
			charts.Section(locales.ToneHabitsChange(), locales.ToneTrendHow(time.UnixMilli(c.Starts[0]).Format(locales.ToneMonthLayout()), fmt.Sprint(len(c.Starts))))
			ui.Column().Style(s.Gap(40), s.Margin(8, 0, 0, 0)).Children(func() {
				for i := 0; i < len(c.Trends); i += 2 {
					ui.Row().Style(s.Gap(48)).Children(func() {
						charts.TrendLine(c.Trends[i], c.Starts)
						if i+1 < len(c.Trends) {
							charts.TrendLine(c.Trends[i+1], c.Starts)
						} else {
							ui.Box().Style(look.Rest, s.Basis(0))
						}
					})
				}
			})
		})
	}
	hoursChangeBlock(a, r)
	if len(st.Months) > 1 {
		ui.Column().Children(func() {
			best, m2, alone := 0, tone.Compared{}, 0
			if st.Rooms == 0 { // 只有你說的話不能跟別人傳來的比
				st.Months = slices.Clone(st.Months)
				for i := range st.Months {
					m := &st.Months[i]
					alone, m.Me = alone+m.Alone, m.Me-m.Alone
				}
			}
			for i, m := range st.Months {
				if m2.Me = append(m2.Me, float64(m.Me)); st.Rooms == 0 { // 群組裡很多人在講，跟你一個人比不公平
					m2.Others = append(m2.Others, float64(m.Others))
				}
				if m.Me > st.Months[best].Me {
					best = i
				}
			}
			month := func(i int) string { return time.UnixMilli(st.Months[i].T).Format(locales.ToneMonthLayout()) }
			ui.Row().Style(s.Align(s.Start)).Children(func() {
				ui.Box().Style(look.Rest).Children(func() {
					sent := st.Months[best].Me
					sub := locales.ToneMonthSub(sent, say.Thousands(sent))
					if alone > 0 {
						sub = locales.ToneMonthSubAlone(sent, say.Thousands(sent), say.Thousands(alone))
					}
					charts.Section(locales.ToneMonthBest(month(best)), sub)
				})
				if st.Rooms == 0 {
					charts.Legend(locales.ToneMonthMine(), locales.ToneMonthOthers())
				}
			})
			step := (len(st.Months) + 7) / 8
			charts.Columns(m2, charts.Bars{What: locales.ToneMonthWhat(), Height: 230, Names: func(i int) string {
				if i%step == 0 {
					return say.MonthTick(time.UnixMilli(st.Months[i].T))
				}
				return ""
			}, Tip: func(i int) string {
				if st.Rooms > 0 {
					return locales.ToneMonthTip(month(i), st.Months[i].Me, fmt.Sprint(st.Months[i].Me))
				}
				return locales.ToneMonthTipBoth(month(i), st.Months[i].Me, fmt.Sprint(st.Months[i].Me), fmt.Sprint(st.Months[i].Others))
			}})
		})
	}
}

// versus 是你和別人的比較表。每一列都附一句你真的講過的話。
func versus(a *app.App, st *app.Saved, rs []tone.Rate) {
	var says []string
	for _, p := range append(st.Examples(), st.Questions()...) {
		says = append(says, p.Reply...)
	}
	eg := func(id string) string {
		best := ""
		for _, m := range says {
			if n := len([]rune(m)); tone.Hits(st.WritingLang(), id, m) && n >= 3 && n <= 16 && len(m) > len(best) {
				best = m
			}
		}
		return best
	}
	top := 1.0
	for _, r := range rs {
		top = max(top, r.Me, r.Others)
	}
	x := func(v float64) s.Length { return s.Percent(float32(v / top * 100)) }
	cName, cNum := s.Of(s.Width(104), s.NoShrink(true)), s.Of(s.Width(44), s.NoShrink(true), s.TextAlign(s.End), s.FontFeatures("tnum"))
	cSay := s.Of(s.Width(230), s.NoShrink(true), s.Padding(0, 0, 0, 20), s.SingleLine(true))
	ui.Column().Children(func() {
		charts.Section(locales.ToneVersusTitle(), locales.ToneVersusSub())
		head := ui.Row().Style(s.Gap(16), s.Align(s.Center), s.Height(32), look.Muted, look.Tiny, s.BorderWidth(0, 0, 1, 0), look.Line).Children(func() {
			ui.Text(locales.ToneVersusHabit()).Style(cName)
			ui.Box().Style(look.Rest)
			for i, n := range []string{locales.NameYou(), locales.NameOthers()} {
				ui.Row().Style(cNum, s.Gap(6), s.Align(s.Center), s.Justify(s.End)).Children(func() { charts.Dot(i == 0).Style(s.Width(8), s.Height(8)); ui.Text(n) })
			}
			ui.Text(locales.ToneVersusSaid()).Style(cSay)
		})
		k := look.Grow()
		look.WhenSeen(head, k)
		for i, r := range rs {
			name := say.NameOf(r.Name)
			ui.Row().Style(s.Gap(16), s.Align(s.Center), s.Height(44), s.BorderWidth(0, 0, 1, 0), look.Line).Label(locales.ToneVersusRow(name, say.Num(r.Me), say.Num(r.Others))).Children(func() {
				ui.Text(name).Style(cName)
				ui.Box().Style(look.Rest, s.Height(10), s.Margin(0, 10, 0, 0)).Children(func() {
					at := s.Of(s.Position(s.Absolute), s.Top(4), s.Height(2))
					lo, hi := min(r.Me, r.Others), max(r.Me, r.Others)
					ui.Box().Style(at, s.Left(0), s.Right(-10), s.Background(look.Them))
					ui.Box().Style(at, s.Left(x(lo)), s.Width(s.Percent(float32((hi-lo)/top*100))), s.Margin(0, 5), s.Background(s.Palette.TextMuted), s.Opacity(0.6), look.Reach(k, i, len(rs), map[bool]float32{true: 1}[r.Me < r.Others]))
					charts.Dot(false).Style(s.Position(s.Absolute), s.Top(0), s.Left(x(r.Others)))
					ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(10), ui.LivePose(func() s.Transform {
						return s.Transform{XPercent: float32((r.Others + (r.Me-r.Others)*float64(look.Part(k.Get(), i, len(rs)))) / top * 100)}
					})).Children(func() { charts.Dot(true) })
				})
				ui.Text(say.Num(r.Me)).Style(cNum, look.Bold)
				ui.Text(say.Num(r.Others)).Style(cNum, look.Muted)
				if e := eg(r.ID); r.Me >= 0.5 && e != "" {
					ui.Text(e).Style(cSay)
				} else if r.Me < r.Others {
					ui.Text(locales.ToneRarely()).Style(cSay, look.Muted)
				} else {
					ui.Box().Style(cSay)
				}
			})
		}
	})
}

func phrases(a *app.App) {
	words := func() []string {
		var out []string
		for _, x := range a.State.Get().Profile().Phrases {
			out = append(out, x.Word)
		}
		return out
	}
	ui.Column().Children(func() {
		who, self := a.Whose(), "no"
		if who == "我" {
			who, self = locales.NameYou(), "yes"
		}
		charts.Section(locales.TonePhrases(who, self), locales.TonePhrasesSub())
		ui.Row().Style(look.Wrap).Children(func() {
			ui.For(words, func(w string) string { return w }, func(w string) {
				ui.ButtonBase().Label(locales.ToneRemove(w)).Style(look.Chip).OnClick(func() {
					a.Edit(func(s *app.Saved) { s.SkipWords = app.With(s.SkipWords, w) })
					a.C.ToastAction(locales.ToneRemoved(w), locales.ToneUndo(), func() { a.Edit(func(s *app.Saved) { s.SkipWords = app.Without(s.SkipWords, w) }) })
				}).Children(func() { ui.Text(w); look.Icon("x", 13).Style(look.Muted) })
			})
		})
	})
}
