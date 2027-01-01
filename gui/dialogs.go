package gui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"dixi/gui/app"
	"dixi/gui/cards"
	"dixi/gui/look"
	"dixi/gui/pages/habits"
	"dixi/gui/pages/imports"
	"dixi/gui/pages/people"
	"dixi/gui/pages/settings"
	"dixi/gui/pages/studio"
	"dixi/gui/say"
	"dixi/internal/ai"
	"dixi/internal/chat"
	"dixi/internal/core"
	"dixi/internal/tone"
	"dixi/internal/voice"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 對話框 ----------

func dialogs(a *app.App) {
	box := s.Of(s.Padding(22), s.Gap(14), s.Radius(16), look.Pop)
	right := s.Of(s.Gap(8), s.Justify(s.End), s.Margin(4, 0, 0, 0))
	imports.HowtoDialog(a, box, right)
	studio.ExportDialog(a, box, right)
	settings.ShareDialog(a, box, right)
	people.AddDialog(a, box)
	people.JoinDialog(a, box)
	sureDialog(a, box, right)
	settings.MuteDialog(a, box)
	imports.NeedDialog(a, box, right)

	ui.Dialog(a.Asking, func(panel ui.Element) {
		st := a.State.Peek()
		panel.Label(locales.AiBefore()).Style(box, s.Width(440), look.Low)
		ui.Text(locales.AiAsk()).Style(look.H1, s.FontSize(18))
		set := a.Settings.Peek()
		use := set.Provider()
		model := "Gemini"
		if use.ID() == ai.Claude || strings.HasPrefix(set.WriterModel(), "claude") {
			model = "Claude"
		}
		look.Para(locales.AiWhatGoes(use.Name(), len(st.Examples())+len(st.Questions()), len(st.Writing().Tellings), // Tellings 是寫文章用的，只有你說的話
			use.Maker(), model, a.MeCode(), a.Whose()))
		if a.Settings.Peek().Recall {
			look.Para(locales.AiRecallOn())
		}
		if !set.NoCheck {
			look.Para(locales.AiBuildRounds(fmt.Sprint(core.BuildMinCalls), fmt.Sprint(core.BuildMaxCalls))).Style(look.Muted)
		}
		look.Para(locales.AiAvoided()).Style(look.Muted)
		habits.HabitCard(a)
		if a.NoYears() {
			look.Para(locales.AiNoYears()).Style(s.TextColor(s.Palette.Danger))
		}
		missing := use.Find() == ""
		if missing {
			why := locales.AiMissingSettings
			if use.ID() == ai.Claude {
				why = locales.AiMissingBack
			}
			look.Para(why(say.Err(use.Missing()))).Style(s.TextColor(s.Palette.Danger))
		}
		ui.Row().Style(right).Children(func() {
			look.Act(look.Plain, locales.AiPreview(), "").OnClick(func() { a.Asking.Set(false); a.Open("") })
			look.Act(look.Solid, locales.AiSend(), "").Disabled(func() bool { return missing || a.NoYears() || a.Calc.Get() }).OnClick(a.Produce)
		})
	})

	ui.Dialog(a.Raw, func(panel ui.Element) {
		panel.Label(locales.AiRawLabel()).Style(box, s.Width(760), s.MaxWidth(760), s.Height(620), look.Low)
		ui.Text(locales.AiRawTitle()).Style(look.H1, s.FontSize(18))
		st := a.State.Peek()
		text := ui.NewSignal(st.Prompt() + "\n\n" + locales.AiRawSecond() + "\n\n" + voice.QuizPrompt(locales.AiRawPlace()+"\n", st.Questions(), st.Masks, st.WritingLang()))
		ui.TextArea(text).ReadOnly(true).Label(locales.AiRawLabel()).Style(look.Rest, s.Width(s.Fill))
		ui.Row().Style(right).Children(func() { look.Act(look.Plain, locales.UiClose(), "").OnClick(func() { a.Raw.Set(false) }) })
	})

	studio.TrialDialog(a)
	people.MateDialog(a)
	cards.CardDialog(a)
	cards.PairShotDialog(a)
	cards.RoomShotDialog(a)
	ui.DialogFor(a.Full, func(p *tone.Pair, panel ui.Element) {
		panel.Label(locales.TalkFull()).Style(box, s.Width(640), s.MaxWidth(640), s.Height(640), look.Low, s.Padding(0), s.Gap(0))
		ui.Row().Style(s.Padding(14, 14, 14, 20), s.Gap(10), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), look.Line, s.NoShrink(true)).Children(func() {
			look.Avatar(p.Room, p.PartnerID, p.Partner, 32)
			look.Heading(say.With1(p), func() string { return locales.UiJoin(say.When(p.T), say.SourceName(p.Source)) })
			if g := p.Gist(); g != "" && len(p.Reply) == 0 { // 從點圖點過來的，標出來的就是那一則
				look.Act(look.Small(look.Plain), locales.TalkNotThis(), "").OnClick(func() { a.Full.Set(nil); a.OpenMute(g) })
			}
			look.Act(look.Small(look.Plain), locales.TalkSeeAll(), "").OnClick(func() {
				t, start := p.T, ""
				if i := slices.IndexFunc(p.Full, func(l chat.Line) bool { return l.Hit }); i >= 0 {
					t, start = p.Full[i].T, p.Full[i].Text
				}
				a.OpenRecord(p.PartnerID, t, start)
			})
			look.Tool(locales.UiClose(), "x").OnClick(func() { a.Full.Set(nil) })
		})
		var rows []people.TalkRow
		at := 0
		for i, l := range p.Full {
			if i == 0 || l.T-p.Full[i-1].T > 3600e3 {
				rows = append(rows, people.TalkRow{Key: fmt.Sprint("t", i), L: l})
			}
			if l.Hit && at == 0 {
				at = len(rows)
			}
			l.Hit = l.Hit && len(p.Reply) == 0 // 從點圖點過來的，標出是哪一則
			rows = append(rows, people.TalkRow{Key: fmt.Sprint("m", i), Kind: 4, L: l, Near: rows[len(rows)-1].Kind == 4 && rows[len(rows)-1].L.Me == l.Me && rows[len(rows)-1].L.Who == l.Who})
		}
		list := ui.List(rows, func(r people.TalkRow) string { return r.Key }, func(r people.TalkRow, _ ui.ListRow) { people.ShowTalkRow(a, r) })
		list.Style(look.Rest)
		a.C.After(30*time.Millisecond, func() {
			if list.Valid() {
				list.ScrollTo(max(0, at-2), s.Start)
			}
		})
	})

	ui.DialogFor(a.Fixing, func(b *app.Bubble, panel ui.Element) {
		panel.Label(locales.TalkFixLabel()).Style(box, s.Width(440))
		mine := ui.NewSignal("")
		ui.Text(locales.TalkFixTitle()).Style(look.H1, s.FontSize(18))
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text(locales.TalkTheySaid(b.They)).Style(look.Muted)
			ui.Text(locales.TalkAiSaid(strings.ReplaceAll(b.Text.Peek(), "\n", " / "))).Style(look.Muted)
		})
		ui.TextArea(mine).Lines(2, 6).Placeholder(locales.TalkFixHint()).Label(locales.TalkFixField()).Style(s.Width(s.Fill)).Focus()
		ui.Row().Style(right).Children(func() {
			look.Act(look.Plain, locales.UiCancel(), "").OnClick(func() { a.Fixing.Set(nil) })
			look.Act(look.Solid, locales.TalkRemember(), "").Disabled(func() bool { return strings.TrimSpace(mine.Get()) == "" }).OnClick(func() { a.Fix(b, mine.Peek()) })
		})
	})
}

func sureDialog(a *app.App, box, right s.Attr) {
	ui.DialogFor(a.Sure, func(q *app.Confirm, panel ui.Element) {
		panel.Label(q.Title).Style(box, s.Width(440))
		ui.Text(q.Title).Style(look.H1, s.FontSize(18))
		look.Para(q.Text)
		ok := ui.NewSignal(q.Agree == "")
		if q.Agree != "" {
			ui.Checkbox(ok, q.Agree)
		}
		ui.Row().Style(right).Children(func() {
			look.Act(look.Plain, locales.UiCancel(), "").OnClick(func() { a.Sure.Set(nil) })
			attr := look.Solid
			if q.Danger {
				attr = s.Of(look.Btn, s.Background(s.Palette.Danger), s.TextColor(s.Hex("#ffffff")))
			}
			look.Act(attr, q.Yes, "").Disabled(func() bool { return !ok.Get() }).OnClick(func() { a.Sure.Set(nil); q.Do() })
		})
	})
}
