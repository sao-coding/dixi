package studio

import (
	"fmt"
	"slices"
	"strings"

	"dixi/gui/app"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/pages/privacy"
	"dixi/internal/core"
	"dixi/internal/tone"
	"dixi/internal/voice"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 代筆寫出來的一篇：成品、抓到什麼 AI 味、改了哪些、初稿；還有先問的問題和盲測。

var paper = s.Of(s.MaxWidth(640), s.Radius(14), s.BorderWidth(1), look.Line, s.Background(look.Side))

// spots 是幾處，同一句有好幾種毛病只算一處。
func spots(text string, xs []tone.Smell) int { return len(voice.Targets(text, xs)) }

func pieceView(a *app.App, b *app.Bubble) {
	p := b.Piece
	ui.Dynamic(func() {
		m := p.Match.Get()
		switch text := b.Text.Get(); {
		case b.Done.Get() && len(p.Asks) > 0:
			askCard(a, b)
		case m != nil && m.Pick.Get() == "":
			ui.Column().Style(paper, s.Padding(14, 16), s.Gap(12), s.Align(s.Start)).Children(func() {
				ui.Text(locales.WriteBothDone()).Style(look.H2)
				look.Act(look.Plain, locales.WritePickOne(), "").OnClick(func() { a.Pen.Trial.Set(m) })
			})
		case text == "":
			look.Typing()
			if t := p.Doing.Get(); t != "" {
				ui.Text(t).Style(look.Muted, s.FontSize(13), s.Margin(6, 0, 0, 0))
			}
		default:
			ui.Column().Style(paper).Children(func() {
				ui.Text(b.Text).Selectable().Style(s.Padding(12, 16), s.FontSize(15), s.LineHeight(1.65))
				ui.Show(func() bool { return p.Doing.Get() != "" }, func() {
					ui.Text(p.Doing).Style(look.Muted, s.FontSize(13), s.Padding(0, 16, 12, 16))
				})
				ui.Show(b.Done, func() { pieceFoot(a, b, m) })
			})
		}
	})
}

// askCard 是寫之前先問的那幾題。
func askCard(a *app.App, b *app.Bubble) {
	ui.Column().Style(paper, s.Padding(14, 16), s.Gap(10)).Children(func() {
		ui.Text(locales.WriteAsksTitle()).Style(look.H2)
		for i, q := range b.Piece.Asks {
			ui.Row().Style(s.Gap(9)).Children(func() {
				ui.Text(fmt.Sprint(i+1)).Style(look.Muted, s.LineHeight(1.55), s.NoShrink(true), s.FontFeatures("tnum"))
				ui.Text(q).Selectable().Style(look.Rest, s.LineHeight(1.55), s.FontSize(15))
			})
		}
		ui.Show(func() bool { return asked(a.Pen, a.Pen.Chat.Get()) == b }, func() {
			ui.Row().Style(s.Margin(2, 0, 0, 0)).Children(func() {
				look.Act(s.Of(look.Plain, s.Height(30), s.FontSize(13)), locales.WriteSkip(), "").OnClick(func() { sendPen(a, locales.WriteSkip(), b.Piece.Versus) })
			})
		})
	})
}

// pieceFoot 是成品下面那一條：抓到幾處、看初稿、複製。
func pieceFoot(a *app.App, b *app.Bubble, m *app.Contest) {
	p := b.Piece
	d := p.Draft.Peek()
	btn := s.Of(look.Ghost, s.Height(30), s.FontSize(13))
	if d != nil && len(d.Found) > 0 {
		n, left := spots(d.First, d.Found), spots(d.Text, d.Left)
		text := locales.WriteFoundAll(n, fmt.Sprint(n))
		if left > 0 {
			text = locales.WriteFoundLeft(n, fmt.Sprint(n), fmt.Sprint(left))
		}
		ui.Column().Style(s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
			ui.ButtonBase().Label(text).Style(btn, s.Width(s.Fill), s.Height(36), s.Radius(0), s.Padding(0, 10, 0, 16), s.Justify(s.Start)).OnClick(func() { p.Open.Set(!p.Open.Peek()) }).Children(func() {
				ui.Text(text).Style(look.Rest, look.One)
				ui.Dynamic(func() { look.Icon(map[bool]string{true: "chevron-up", false: "chevron-down"}[p.Open.Get()], 15) })
			})
			ui.Show(p.Open, func() { smellList(d) })
		})
	}
	ui.Row().Style(s.Padding(4, 8), s.Gap(2), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
		note := ""
		switch {
		case m != nil:
			note = map[string]string{core.PickDixi: locales.WritePickedDixi(), core.PickPlain: locales.WritePickedPlain(), core.PickSame: locales.WritePickedSame()}[m.Pick.Peek()]
		case d != nil && len(d.Found) == 0:
			note = locales.WriteClean()
		}
		ui.Text(note).Style(look.Rest, look.Muted, s.FontSize(13), look.One, s.Padding(0, 8))
		if d != nil && d.First != d.Text {
			ui.ButtonBase().Style(btn).OnClick(func() {
				p.Raw.Set(!p.Raw.Peek())
				b.Text.Set(map[bool]string{true: d.First, false: d.Text}[p.Raw.Peek()])
			}).Children(func() {
				ui.Text(func() string {
					return map[bool]string{true: locales.WriteShowFixed(), false: locales.WriteShowDraft()}[p.Raw.Get()]
				})
			})
		}
		look.Act(btn, locales.UiCopy(), "copy").OnClick(func() {
			a.C.WriteClipboard(privacy.Outgoing(a, b.Text.Peek()))
			a.Say(locales.UiCopied())
		})
	})
}

// smellList 是改了哪些、還留著哪些。
func smellList(d *voice.Draft) {
	small := s.Of(s.FontSize(13), s.LineHeight(1.6))
	item := func(rules []string, was, now string) {
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text(ruleList(rules)).Style(look.Tiny, look.Bold)
			ui.Text(was).Selectable().Style(small, look.Muted)
			if now != "" {
				ui.Text(now).Selectable().Style(small)
			}
		})
	}
	ui.Column().Style(s.Padding(4, 16, 14, 16), s.Gap(12)).Children(func() {
		for _, x := range d.Changes {
			item(x.Rules, locales.WriteWas(x.Was), map[bool]string{true: locales.WriteNow(x.Now), false: locales.WriteDropped()}[x.Now != ""])
		}
		if d.Marks > 0 {
			ui.Text(locales.WriteMarks(d.Marks, fmt.Sprint(d.Marks))).Style(small, look.Muted)
		}
		for _, t := range voice.Targets(d.Text, d.Left) {
			item(t.Rules, locales.WriteStillThere(strings.TrimSpace(t.Text)), "")
		}
	})
}

// ---------- 盲測 ----------

// judge 記下你選了哪一篇，Dixi 那篇留在對話裡可以繼續改。
func judge(a *app.App, m *app.Contest, pick string) {
	if m.Pick.Peek() != "" {
		return
	}
	a.Edit(func(s *app.Saved) { s.Judge(m.Match, m.Place.ID, pick) })
	d := m.Dixi
	m.Reply.Piece.Draft.Set(&d)
	m.Reply.Text.Set(d.Text)
	m.Pick.Set(pick)
}

func TrialDialog(a *app.App) {
	ui.DialogFor(a.Pen.Trial, func(m *app.Contest, panel ui.Element) {
		panel.Label(locales.WriteBlind()).Style(look.Pop, s.Padding(20, 22), s.Gap(14), s.Radius(16), s.Width(func() s.Length { return s.Px(min(980, a.C.Size().Get().Width-48)) }), s.MaxWidth(980),
			s.Height(func() s.Length { return s.Px(min(700, a.C.Size().Get().Height-48)) }))
		ui.Row().Style(s.Gap(10), s.Align(s.Start), s.NoShrink(true)).Children(func() {
			ui.Column().Style(look.Rest, s.Gap(2)).Children(func() {
				ui.Text(locales.WriteWhichTitle()).Style(look.H1, s.FontSize(18))
				ui.Text(locales.WriteWhichSub()).Style(look.Muted, s.FontSize(13), s.LineHeight(1.5))
			})
			look.Tool(locales.UiClose(), "x").OnClick(func() { a.Pen.Trial.Set(nil) })
		})
		ui.Row().Style(look.Rest, s.Gap(14), s.Align(s.Stretch)).Children(func() {
			for i := range 2 {
				trialSide(a, m, i, (i == 0) == m.Left)
			}
		})
		ui.Show(func() bool { return m.Pick.Get() == "" }, func() {
			ui.Row().Style(s.Justify(s.Center), s.NoShrink(true)).Children(func() {
				look.Act(look.Ghost, locales.WriteCantTell(), "").OnClick(func() { judge(a, m, core.PickSame) })
			})
		}, func() {
			ui.Row().Style(s.Gap(16), s.Align(s.End), s.NoShrink(true)).Children(func() {
				ui.Column().Style(look.Rest).Children(func() { trialScore(a) })
				look.Act(look.Plain, locales.WriteDone(), "").OnClick(func() { a.Pen.Trial.Set(nil) })
			})
		})
	})
}

// trialSide 是其中一篇。選之前看不出是誰寫的，連 AI 味幾處也先不說。
func trialSide(a *app.App, m *app.Contest, i int, dixi bool) {
	text, n, who, pick := m.Plain, spots(m.Plain, m.PlainSmells), locales.WriteByPlain(), core.PickPlain
	smells := m.PlainSmells
	if dixi {
		text, n, who, pick, smells = m.Dixi.Text, spots(m.Dixi.Text, m.Dixi.Left), locales.WriteByDixi(), core.PickDixi, m.Dixi.Left
	}
	side := []string{"left", "right"}[i]
	ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.MinHeight(0), s.Radius(12), s.BorderWidth(1), look.Line).Children(func() {
		ui.ScrollView().Style(look.Rest).Children(func() {
			ui.Text(text).Selectable().Style(s.Padding(14, 16), s.FontSize(15), s.LineHeight(1.65))
		})
		ui.Column().Style(s.Padding(10, 14), s.NoShrink(true), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
			ui.Show(func() bool { return m.Pick.Get() == "" }, func() {
				look.Act(s.Of(look.Plain, s.Width(s.Fill)), locales.WriteSoundsMe(), "").Label(locales.WriteSoundsMeSide(side)).OnClick(func() { judge(a, m, pick) })
			}, func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					charts.Dot(dixi).Style(s.NoShrink(true))
					name := who
					if m.Pick.Peek() == pick {
						name = locales.WriteYouPicked(who)
					}
					ui.Text(name).Style(look.Bold, look.Rest, look.One)
					look.Act(s.Of(look.Ghost, s.Height(28), s.FontSize(13)), locales.UiCopy(), "copy").Label(locales.WriteCopySide(side)).OnClick(func() { a.C.WriteClipboard(privacy.Outgoing(a, text)); a.Say(locales.UiCopied()) })
				})
				about := locales.WriteClean()
				if n > 0 {
					var rules []string
					for _, x := range smells {
						if !slices.Contains(rules, x.Rule) {
							rules = append(rules, x.Rule)
						}
					}
					about = locales.WriteTells(n, fmt.Sprint(n), ruleList(rules))
				}
				ui.Text(about).TooltipTruncated().Style(look.Muted, s.FontSize(13), look.One)
			})
		})
	})
}

// trialScore 是做過的盲測加起來：你選了幾次 Dixi。
func trialScore(a *app.App) {
	dixi, plain, same := a.State.Peek().Score()
	n := dixi + plain + same
	if n == 0 {
		return
	}
	tied := ""
	if same > 0 {
		tied = fmt.Sprint(same)
	}
	text := locales.WriteScore(n, fmt.Sprint(n), fmt.Sprint(dixi), fmt.Sprint(plain), same, tied)
	ui.Text(text).Style(s.FontWeight(s.Medium), s.LineHeight(1.5))
	k := look.Grow()
	look.WhenSeen(ui.Row().Style(s.Width(s.Fill), s.MaxWidth(420), s.Height(10), s.Gap(2), s.Margin(6, 0, 4, 0), look.Reach(k, 0, 1, 0)).Children(func() {
		for i, v := range []int{dixi, same, plain} {
			if v > 0 {
				ui.Box().Style(s.Grow(float32(v)), s.Basis(0), s.Height(10), s.Radius(3), s.Background([]s.Color{look.Me, look.Them, s.Palette.TextMuted}[i]))
			}
		}
	}), k)
}
