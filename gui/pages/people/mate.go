package people

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"dixi/gui/app"
	"dixi/gui/cards"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/internal/lang"
	"dixi/internal/store"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 你和某一個人 ----------

func MateDialog(a *app.App) {
	ui.DialogFor(a.Mate, func(p *tone.Person, panel ui.Element) {
		st := a.State.Peek()
		now := func() *tone.Person { // 開著的時候重算完，數字要跟著換
			if r := a.State.Get().Result; r != nil {
				if i := slices.IndexFunc(r.Stats.People, func(x tone.Person) bool { return x.ID == p.ID }); i >= 0 {
					return &r.Stats.People[i]
				}
			}
			return p
		}
		title := locales.PeopleWithName(p.Name)
		if p.Room {
			title = p.Name
		}
		panel.Label(title).Style(look.Pop, s.Padding(0), s.Gap(0), s.Radius(16), s.Width(680), s.MaxWidth(680), s.MaxHeight(func() s.Length { return s.Px(min(680, a.C.Size().Get().Height-48)) }))
		ui.Row().Style(s.Padding(14, 14, 14, 24), s.Gap(10), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), look.Line, s.NoShrink(true)).Children(func() {
			look.Avatar(p.Room, p.ID, p.Name, 32)
			look.Heading(title, func() string {
				p := now()
				if a.Calc.Get() {
					return locales.MateRecounting()
				}
				if p.Room && p.OnlyMe() {
					return locales.MateOnlyHead(roomKind(p), say.MsgsRound(p.Mine))
				} else if p.Room {
					return locales.MateRoomHead(roomKind(p), say.Headcount(p.Members), say.MsgsRound(say.WithThem(p)), say.MsgsRound(say.WithThem(p)+p.Theirs))
				}
				from := say.SourceName(p.Source)
				if w := a.PersonOf(p.ID); w != nil && len(w.Accounts) > 1 {
					from = locales.MateAccounts(len(w.Accounts), fmt.Sprint(len(w.Accounts)))
				}
				if p.OnlyMe() {
					return locales.MateOnlyHead(from, say.MsgsRound(p.Mine))
				}
				return locales.MateHead(from, say.MsgsRound(say.WithThem(p)), say.MsgsRound(p.Theirs))
			})
			if w := a.PersonOf(p.ID); w != nil && st.Target == "" {
				relation(a, p.ID).Style(s.Width(112)).Tooltip(locales.MateTieTip())
				look.Tool(locales.MateMore(), "ellipsis").PopoverMenuButton(func(m *ui.Menu) { mateMenu(a, m, *w) }, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}})
			}
			look.Tool(locales.UiClose(), "x").OnClick(func() { a.Mate.Set(nil) })
		})
		ui.ScrollView().Style(look.Rest).Children(func() {
			ui.Column().Style(s.Padding(22, 24, 28, 24), s.Gap(30)).Children(func() {
				past := pastOf(a, p)
				ui.DynamicOn(now, func(p *tone.Person) {
					ui.Column().Style(s.Gap(30)).Children(func() {
						if p.OnlyMe() {
							aloneBody(a, p)
							return
						}
						if p.Room {
							roomBody(a, p, past)
							return
						}
						m := p.Mate
						ui.Row().Style(s.Gap(16), s.Align(s.Start)).Children(func() {
							ui.Text(mateLine(p)).Style(look.Rest, look.H1, s.LineHeight(1.4))
							look.Act(look.Small(look.Plain), locales.MateShare(), "").Style(s.Margin(2, 0, 0, 0)).Tooltip(locales.MateShareTip()).Disabled(func() bool {
								x := past.Get()
								return x == nil || x.Err != "" || x.Journey == nil
							}).OnClick(func() { cards.ShootPair(a, p, past.Peek().Journey, nil) })
						})
						olderLine(a, p.Older)
						alonePart(p)
						msgShare(p)
						mateMedia(a, p)
						journey(a, p, past)
						rhythm(p)
						mateHours(a, p)
						typing(a, a.State.Peek().Result.Stats.People, p)
						mateWords(a, []wordSet{{locales.MateOurs(), m.Ours, true}, {locales.MateMine(), m.Mine, true}, {locales.MateTheirs(), m.Theirs, false}})
					})
				})
			})
		})
	})
}

type wordSet struct {
	name string
	ws   []string
	mine bool
}

// mateWords 是只有你們會講、你或對方特別常說的詞。你說的可以點，會到點圖上亮起來。
func mateWords(a *app.App, words []wordSet) {
	for _, x := range words {
		if len(x.ws) == 0 {
			continue
		}
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.Text(x.name).Style(look.H2)
			ui.Row().Style(look.Wrap).Children(func() {
				for _, w := range x.ws {
					if !x.mine {
						ui.Text(w).Style(s.Padding(5, 11), s.Radius(8), s.Background(look.Them))
						continue
					}
					myWord(a, w, "")
				}
			})
		})
	}
}

// myWord 是你說過的一個詞，點了會到點圖上亮起來。note 是後面的小字，可以不給。
func myWord(a *app.App, w, note string) {
	ui.ButtonBase().Style(look.Chip, s.TextColor(look.MeText)).Tooltip(locales.MateWordTip()).OnClick(func() {
		a.Mate.Set(nil)
		a.Page.Set("tone")
		a.Tab.Set(0)
		a.Kind.Set("")
		a.Lit.Set(app.Lit{Word: w})
		a.Find.Set(w)
	}).Children(func() {
		ui.Text(w)
		if note != "" {
			ui.Text(note).Style(look.Muted, look.Tiny)
		}
	})
}

// relation 是「對方是你的誰」的下拉選單。
func relation(a *app.App, id string) ui.Element {
	w := a.PersonOf(id)
	room := w != nil && w.Room
	at := ui.NewSignal(a.RelOf(id))
	ui.Watch(at.Get, func(now, _ string) {
		if now != a.RelOf(id) {
			a.Tag(id, now)
		}
	})
	ui.Watch(func() string { return a.RelNow(id) }, func(now, _ string) { at.Set(now) })
	return ui.SelectNamed(at, append(append([]string{""}, chat.Relations...), chat.Private), func(r string) string {
		switch r {
		case "":
			return locales.MateUntagged()
		case chat.Private:
			if room {
				return locales.MateExcludeRoom()
			}
			return locales.MateExcludePerson()
		}
		return say.RelationName(r)
	}).Label(map[bool]func() string{true: locales.MateWhoRoom, false: locales.MateWhoPerson}[room]())
}

func mateMenu(a *app.App, m *ui.Menu, w store.Person) {
	if slices.ContainsFunc(app.PeopleOf(a.State.Peek()), func(x app.Person) bool { return x.ID == w.ID }) {
		m.Item(locales.MateSeeAI()).OnClick(func() { a.Mate.Set(nil); a.Open(w.ID) })
	}
	if w.Room {
		if len(w.Accounts) > 1 {
			m.Item(locales.MateSplitRecords()).OnClick(func() { split(a, w) })
		}
		m.Item(locales.MateExport()).OnClick(func() { a.Mate.Set(nil); a.OpenShare(&w) })
		m.Item(locales.MateExcludeThis()).OnClick(func() { drop(a, w) })
		m.Separator()
		m.Item(locales.MateForgetRoom()).Danger().OnClick(func() { a.Forget(w) })
		return
	}
	m.Item(locales.MateJoinMore()).OnClick(func() { a.Mate.Set(nil); a.Join.Set(&app.Joining{Pick: true, First: w.ID}) })
	if len(w.Accounts) > 1 {
		m.Item(locales.MateSplitAccounts()).OnClick(func() { split(a, w) })
	}
	m.Item(locales.MateExport()).OnClick(func() { a.Mate.Set(nil); a.OpenShare(&w) })
	m.Separator()
	if w.Alone < w.Msgs { // 只有你說的話，沒有對方的可以學
		m.Item(locales.MateImitate()).OnClick(func() { a.Imitate(w) })
		m.Separator()
	}
	m.Item(locales.MateForget()).Danger().OnClick(func() { a.Forget(w) })
}

// mateLine 用一句話講完你們兩個差在哪，只挑差最明顯的兩件事。
func mateLine(p *tone.Person) string {
	if p.Theirs < charts.MinTheirs {
		return locales.MateTheirsTooFew()
	}
	me, them := charts.PacePair(p)
	cs := charts.PaceClues(charts.PaceRows(me, them))
	if p.Start >= 0 && math.Abs(p.Start-50) >= 10 {
		text := locales.MateStartLess()
		if p.Start > 50 {
			text = locales.MateStartMore()
		}
		cs = append(cs, charts.Clue{Text: text, Big: math.Abs(p.Start-50) / 10})
	}
	return charts.ClueText(cs, locales.MateThem(), locales.MateSameBeat())
}

// rhythm 是兩個人聊天的節奏：啞鈴圖，下面是誰先開口。
func rhythm(p *tone.Person) {
	mine, theirs := charts.PacePair(p)
	if p.Theirs < charts.MinTheirs { // 對方傳得太少，只畫你的
		theirs = tone.Rhythm{Len: -1, Burst: -1, Wait: -1, Beat: tone.Beat{Short: -1, Ask: -1, End: -1, Punct: -1, Emoji: -1}}
	}
	ui.Column().Children(func() {
		charts.MateHead(locales.MateRhythm(), locales.MateRhythmWhat(), locales.NameThem())
		charts.PaceChart(charts.PaceRows(mine, theirs), locales.NameThem())
		if p.Start >= 0 {
			charts.Metric(locales.MateWhoStarts(), locales.MateWhoStartsWhat(), func(k *ui.Animated) {
				ui.Row().Label(locales.MateStartLabel(say.Pct(p.Start), say.Pct(100-p.Start))).Style(s.Justify(s.SpaceBetween), s.Margin(0, 0, 6, 0), s.FontFeatures("tnum"), s.FontSize(13)).Children(func() {
					ui.Text(locales.MateYouStart(say.Pct(p.Start))).Style(look.Bold, s.TextColor(look.MeText))
					ui.Text(locales.MateTheyStart(say.Pct(100 - p.Start))).Style(look.Muted)
				})
				ui.Row().Style(s.Width(s.Fill), s.Height(12), s.Gap(2), look.Reach(k, 0, 1, 0)).Children(func() {
					ui.Box().Style(s.Width(s.Percent(float32(p.Start))), s.Height(12), s.Radius(3), s.Background(look.Me))
					ui.Box().Style(look.Rest, s.Height(12), s.Radius(3), s.Background(s.Palette.TextMuted))
				})
			})
		}
		if p.Wait < 0 || p.Start < 0 {
			ui.Text(locales.MateNotEnough()).Style(look.Muted, look.Tiny, s.Padding(12, 0, 0, 0))
		}
	})
}

// habit 把統計項目說成一個動作：你比對方常「在句尾加『啦』」。
func habit(r tone.Rate) string {
	how, word := "other", ""
	switch name := strings.TrimSpace(r.Name); {
	case r.ID == lang.Particles:
		how = "particles"
	case strings.HasPrefix(r.ID, lang.EndPrefix):
		how, word = "end", strings.TrimPrefix(name, "句尾")
		if say.Lang() != "zh-Hant" {
			word = strings.NewReplacer("「", "“", "」", "”").Replace(word)
		}
	case r.ID == lang.Spaces:
		how = "spaces"
	case r.ID == lang.MixLatin:
		how = "english"
	case r.ID == lang.Haha:
		how = "haha"
	case r.ID == lang.Xiaosi || r.ID == lang.LaughXD || r.ID == lang.LaughWWW || r.ID == lang.LaughHHH:
		how, word = "type", name
	case r.ID == lang.Emoji:
		how = "emoji"
	default:
		word = say.NameIn(name)
	}
	return locales.MateHabit(how, word)
}

// habitTitle 是放在開頭的說法，英文第一個字母大寫。
func habitTitle(r tone.Rate) string {
	h := habit(r)
	if say.English() && h != "" {
		return strings.ToUpper(h[:1]) + h[1:]
	}
	return h
}

// habitRows 是一項一列的對照，全部用同一把尺。
func habitRows(rs []tone.Rate) {
	top := 0.0
	for _, d := range rs {
		top = max(top, d.Me, d.Others)
	}
	top, ticks := charts.Scale(top, 100)
	k := look.Grow()
	look.WhenSeen(ui.Column().Children(func() {
		for _, d := range rs {
			ui.Row().Style(s.Gap(24), s.Align(s.Center), s.Padding(9, 0), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
				ui.Text(habitTitle(d)).TooltipTruncated().Style(s.Width(charts.MateLeft), s.NoShrink(true), look.One, s.FontWeight(s.Medium))
				ui.Column().Style(look.Rest).Children(func() {
					charts.Versus(k, d.Me, d.Others, top, barMsgs)
				})
			})
		}
		ui.Row().Style(s.Gap(24)).Children(func() {
			ui.Box().Style(s.Width(charts.MateLeft), s.NoShrink(true))
			ui.Column().Style(look.Rest).Children(func() { charts.Ruler(ticks, locales.UnitMsgsAxis()) })
		})
	}), k)
}

// sameLine 用一句話說你們最像的那一點。
func sameLine(m tone.Mate) string {
	if len(m.Same) == 0 {
		if len(m.Both) > 0 {
			return locales.MateSameWords()
		}
		return locales.MateSameNone()
	}
	r := m.Same[0]
	lo, hi := math.Round(min(r.Me, r.Others)), math.Round(max(r.Me, r.Others))
	love, much := "some", "range"
	avg := (r.Me + r.Others) / 2
	switch {
	case avg >= 10:
		love = "love"
	case avg >= 5:
		love = "often"
	}
	if hi-lo <= hi/10 {
		much = "around"
	}
	f := func(v float64) string { return fmt.Sprintf("%.0f", v) }
	return locales.MateSame(love, habit(r), much, f(avg), f(lo), f(hi))
}

// lastChat 是很久沒聊的才說上次聊是哪一年。
func lastChat(a *app.App, p *tone.Person) string {
	ms := a.State.Peek().Result.Stats.Months
	if p.Mate.Last == 0 || len(ms) == 0 || ms[len(ms)-1].T-p.Mate.Last < (365*24*time.Hour).Milliseconds() {
		return ""
	}
	return locales.MateLastChat(fmt.Sprint(time.UnixMilli(p.Mate.Last).Year()))
}

// typing 是打字哪裡像、哪裡不像，在所有對象裡排第幾像你。
func typing(a *app.App, ps []tone.Person, p *tone.Person) {
	m := p.Mate
	if m.Alike < 0 {
		mateTooFew(a, p)
		return
	}
	ui.Column().Children(func() {
		if name := sameLine(m); len(m.Same) > 0 {
			charts.MateHead(name, locales.MatePer100(), locales.NameThem())
			habitRows(m.Same)
		} else {
			ui.Text(name).Style(look.H2)
			ui.Text(locales.MateSameWhere()).Style(look.Muted, look.Tiny)
		}
		if len(m.Both) > 0 {
			ui.Text(locales.MateBothWords()).Style(s.FontWeight(s.Medium), s.Margin(14, 0, 8, 0))
			ui.Row().Style(look.Wrap).Children(func() {
				for _, w := range m.Both {
					myWord(a, w.Word, locales.MateWordNote(say.MsgsRound(w.Me), say.MsgsRound(w.Others)))
				}
			})
		}
	})
	if ds := m.Diffs; len(ds) > 0 {
		ui.Column().Children(func() {
			often := "less"
			if ds[0].Me > ds[0].Others {
				often = "more"
			}
			charts.MateHead(locales.MateUnlike(often, habit(ds[0])), locales.MatePer100(), locales.NameThem())
			habitRows(ds)
		})
	}
	n, at := alikeRank(ps, p)
	ui.Column().Children(func() {
		ui.Text(rankLine(p, n, at)).Style(look.H2)
		basis := locales.MateBasis(say.MsgsRound(say.WithThem(p)), say.MsgsRound(p.Theirs))
		if m.Stories > 0 {
			basis = locales.UiJoin(basis, locales.MateStories(say.MsgsRound(m.Stories)))
		}
		if last := lastChat(a, p); last != "" {
			basis = locales.UiThen(basis, last)
		}
		ui.Text(basis).Style(look.Muted, look.Tiny)
		if n < minRank {
			return
		}
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, x := range ps {
			if v := x.Mate.Alike; v >= 0 {
				lo, hi = min(lo, v), max(hi, v)
			}
		}
		ui.Box().Label(locales.MateRankLabel(say.Headcount(n), fmt.Sprint(at))).Style(s.Width(s.Fill), s.Height(34), s.Margin(8, 0, 0, 0)).Draw(func(q *ui.Painter, r ui.Rect) {
			y := r.Y + r.H/2
			put := func(v float64, size float32, c s.Color) {
				x := r.X + size/2 + (r.W-size)*float32((v-lo)/max(hi-lo, 0.1))
				q.Fill(ui.Rect{X: x - size/2, Y: y - size/2, W: size, H: size}, c, size/2)
			}
			q.Line(r.X, y, r.X+r.W, y, 1, s.Palette.Border)
			for _, x := range ps {
				if x.Mate.Alike >= 0 && x.ID != p.ID {
					put(x.Mate.Alike, 8, s.RGBA(140, 140, 152, 0.55))
				}
			}
			put(m.Alike, 18, s.Palette.Background)
			put(m.Alike, 14, s.Palette.Text)
		})
		ui.Row().Style(s.Justify(s.SpaceBetween), look.Muted, look.Tiny).Children(func() {
			ui.Text(locales.MateLeast())
			ui.Text(locales.MateDotsWhat())
			ui.Text(locales.MateMost())
		})
	})
}

const minRank = 5 // 只有幾個人的時候，排第幾沒有意思

// rankLine 說排第幾，理由跟上面列出來的一樣：排前半的說像在哪，後半的說差在哪。
func rankLine(p *tone.Person, n, at int) string {
	who := p.Name
	if len([]rune(who)) > 8 {
		who = locales.NameThem()
	}
	if n < minRank {
		return locales.MateFewRanked(say.Headcount(n))
	}
	names := func(rs []tone.Rate) string {
		var out []string
		for _, r := range rs[:min(2, len(rs))] {
			out = append(out, habit(r))
		}
		return list(out)
	}
	head := locales.MateRankHead(say.Headcount(n), who, fmt.Sprint(at))
	switch m := p.Mate; {
	case at*2 <= n+1 && len(m.Same) > 0:
		return locales.MateRankSame(head, names(m.Same))
	case len(m.Diffs) > 0:
		return locales.MateRankDiff(head, names(m.Diffs))
	}
	return locales.MateRankNone(head)
}

// mateTooFew 是話太少的人：說清楚還差多少，不排名。
func mateTooFew(a *app.App, p *tone.Person) {
	short := func(n int) string {
		if n >= tone.MinAlike {
			return locales.MateEnough()
		}
		return locales.MateShortBy(say.Msgs(tone.MinAlike - n))
	}
	ui.Column().Children(func() {
		what := locales.MateNeed(say.Msgs(tone.MinAlike))
		if p.Mate.Stories > 0 {
			what = locales.UiJoin(what, locales.MateStoriesShort(say.MsgsRound(p.Mate.Stories)))
		}
		if last := lastChat(a, p); last != "" {
			what = locales.UiThen(what, last)
		}
		charts.MateHead(locales.MateTooFewHead(), what, locales.NameThem())
		charts.Metric(locales.MateHowMany(), locales.MateNowHas(short(say.WithThem(p)), short(p.Theirs)), func(k *ui.Animated) {
			charts.Versus(k, float64(say.WithThem(p)), float64(p.Theirs), tone.MinAlike, func(v float64) string { return cellMsgs(int(v)) })
			charts.Ruler([]charts.Mark{{At: 0, Text: "0"}, {At: 1.0 / 3, Text: "100"}, {At: 2.0 / 3, Text: "200"}, {At: 1, Text: "300"}}, locales.UnitMsgsAxis())
		})
	})
}

// alikeRank 是比得出來的有幾個對象，這個人的打字習慣排第幾像你。
func alikeRank(ps []tone.Person, p *tone.Person) (n, at int) {
	at = 1
	for _, x := range ps {
		if x.Mate.Alike >= 0 {
			if n++; x.Mate.Alike > p.Mate.Alike {
				at++
			}
		}
	}
	return n, at
}

// msgShare 畫出你傳的、對方傳的、總共幾則文字的比例，以及略過了哪些訊息。
func msgShare(p *tone.Person) {
	mine, theirs := say.WithThem(p), p.Theirs
	total := mine + theirs
	if total <= 0 {
		return
	}
	myPct := float64(mine) / float64(total) * 100
	theirPct := 100 - myPct
	barW := float32(myPct)
	if mine > 0 && theirs > 0 {
		barW = min(max(barW, 1), 99)
	}
	k := look.Grow()
	look.WhenSeen(ui.Column().Style(s.Gap(12)).Children(func() {
		charts.MateHead(locales.MateShareTitle(say.Msgs(total), say.Pct(myPct), say.Pct(theirPct)), locales.MateShareUnit(), locales.NameThem())
		ui.Column().Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(14), s.Gap(2), look.Reach(k, 0, 1, 0)).Children(func() {
				if mine > 0 {
					ui.Box().Style(s.Width(s.Percent(barW)), s.Height(14), s.Radius(3), s.Background(look.Me))
				}
				if theirs > 0 {
					ui.Box().Style(look.Rest, s.Height(14), s.Radius(3), s.Background(s.Palette.TextMuted))
				}
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(18), s.Margin(4, 0, 0, 0), look.Muted, look.Tiny).Children(func() {
				charts.RulerMarks([]charts.Mark{{At: 0, Text: "0"}, {At: 0.5, Text: "50%"}, {At: 1, Text: "100%"}}, "")
			})
		})
		ui.Row().Style(s.Gap(16), s.Padding(10, 0), s.BorderWidth(1, 0, 1, 0), look.Line, s.FontFeatures("tnum")).Children(func() {
			stat := func(label, val string, c s.Attr) {
				ui.Column().Style(look.Rest, s.Gap(2)).Children(func() {
					ui.Text(label).Style(look.Muted, look.Tiny)
					ui.Text(val).Style(look.Bold, s.FontSize(15), c)
				})
			}
			stat(locales.MateYouSent(), locales.MateCountPct(say.Msgs(mine), say.Pct(myPct)), s.TextColor(look.MeText))
			stat(locales.MateTheySent(), locales.MateCountPct(say.Msgs(theirs), say.Pct(theirPct)), s.Of())
			stat(locales.MateTotal(), say.Msgs(total), s.Of())
		})
		if skipped := p.Media + p.System; skipped > 0 {
			var parts []string
			if p.Media > 0 {
				parts = append(parts, locales.MateMediaSkipped(say.Msgs(p.Media)))
			}
			if p.System > 0 {
				parts = append(parts, locales.MateSystemSkipped(say.Msgs(p.System)))
			}
			all := say.Msgs(p.Mine + p.Theirs + skipped)
			note := locales.MateSkipped(say.Msgs(skipped), list(parts), all)
			if p.Alone > 0 {
				note = locales.MateSkippedAlone(say.Msgs(skipped), list(parts), say.Msgs(p.Alone), all)
			}
			ui.Text(note).Style(look.Muted, s.FontSize(13), s.LineHeight(1.5))
		}
	}), k)
}

// mateMedia 在對象視窗裡顯示你們兩個各傳了多少非文字訊息。
func mateMedia(a *app.App, p *tone.Person) {
	m := p.NonText
	if len(m.Items) == 0 || m.Me+m.Others == 0 {
		return
	}
	title := locales.MediaBoth(say.Msgs(m.Me + m.Others))
	otherLabel := locales.NameThem()
	if p.Room {
		otherLabel = locales.NameTheRest()
	}
	if p.OnlyMe() {
		title = locales.MediaOnlyYou(say.Commas(float64(m.Me)))
	}
	top := 0.1
	for _, x := range m.Items {
		top = max(top, x.MeRate)
		if !p.OnlyMe() {
			top = max(top, x.OthersRate)
		}
	}
	top, ticks := charts.Scale(top, 100)
	numCol := s.Of(s.Width(116), s.NoShrink(true), s.NoWrap(true), s.TextAlign(s.End), s.FontSize(13), s.LineHeight(1.2), s.FontFeatures("tnum"))
	k := look.Grow()
	look.WhenSeen(ui.Column().Children(func() {
		if p.OnlyMe() {
			ui.Column().Style(s.Padding(0, 0, 10, 0)).Children(func() {
				ui.Text(title).Style(look.H2)
				ui.Text(locales.MediaUnit()).Style(look.Muted, look.Tiny)
			})
		} else {
			charts.MateHead(title, locales.MediaUnit(), otherLabel)
		}
		for _, x := range m.Items {
			ui.Row().Style(s.Gap(24), s.Align(s.Center), s.Padding(9, 0), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
				ui.Text(say.NameOf(x.Name)).Style(s.Width(charts.MateLeft), s.NoShrink(true), look.One, s.FontWeight(s.Medium))
				ui.Column().Style(look.Rest, s.Gap(4)).Children(func() {
					row := func(mine bool, count int, rate float64) {
						c := look.Me
						if !mine {
							c = s.Palette.TextMuted
						}
						txt := locales.MediaCell(say.Commas(float64(count)), say.Num(rate)+"%")
						ui.Row().Style(s.Gap(12), s.Height(18), s.Align(s.Center)).Children(func() {
							ui.Box().Style(look.Rest, s.Height(18), s.Justify(s.Center)).Children(func() {
								ui.Box().Style(s.Width(s.Fill), s.Height(10), s.Radius(3), s.Background(look.Them)).Children(func() {
									ui.Box().Style(s.Width(s.Percent(charts.BarAt(rate, top))), s.Height(10), s.Radius(3), s.Background(c), look.Reach(k, 0, 1, 0))
								})
							})
							ui.Text(txt).Style(numCol, look.Muted, s.When(mine, s.Of(s.TextColor(look.MeText), look.Bold)))
						})
					}
					row(true, x.Me, x.MeRate)
					if !p.OnlyMe() {
						row(false, x.Others, x.OthersRate)
					}
				})
			})
		}
		ui.Row().Style(s.Gap(24)).Children(func() {
			ui.Box().Style(s.Width(charts.MateLeft), s.NoShrink(true))
			ui.Row().Style(look.Rest, s.Gap(12), s.Height(18), s.Margin(1, 0, 0, 0), look.Muted, look.Tiny).Children(func() {
				ui.Box().Style(look.Rest, s.Height(18)).Children(func() { charts.RulerMarks(ticks, "%") })
				ui.Box().Style(numCol)
			})
		})
	}), k)
}
