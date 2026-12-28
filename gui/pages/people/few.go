package people

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"dixi/gui/app"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/internal/core"
	"dixi/internal/store"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// OtherThreads 從全量對話裡篩出名字符合 q、沒被挑進上面對話、且不是私密的對象，照最後聊天時間新到舊排。
func OtherThreads(sh *core.Shelf, picked map[string]bool, q string, folk []store.Person) []tone.Thread {
	if sh == nil {
		return nil
	}
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return nil
	}
	var out []tone.Thread
	for _, t := range sh.Threads {
		if t.N == 0 || t.Private || app.RelationOf(folk, t.Person) == chat.Private {
			continue
		}
		if picked[t.ID] || picked[t.Person] {
			continue
		}
		if strings.Contains(strings.ToLower(say.ThreadName(&t)), q) {
			out = append(out, t)
		}
	}
	slices.SortStableFunc(out, func(a, b tone.Thread) int {
		return cmp.Or(cmp.Compare(b.Last, a.Last), cmp.Compare(b.N, a.N), strings.Compare(say.ThreadName(&a), say.ThreadName(&b)))
	})
	return out
}

// fewThreads 找出有對話但沒進 Stats.People、非私密的對象（一對一或群組），照最後聊天時間新到舊排。
func fewThreads(sh *core.Shelf, stats []tone.Person, room bool, q string, folk []store.Person) []tone.Thread {
	if sh == nil {
		return nil
	}
	inStats := make(map[string]bool, len(stats))
	for _, p := range stats {
		inStats[p.ID] = true
	}
	wantKind := tone.InSolo
	if room {
		wantKind = tone.InGroup
	}
	q = strings.ToLower(strings.TrimSpace(q))
	var out []tone.Thread
	for _, t := range sh.Threads {
		if t.Kind != wantKind || t.N == 0 || t.Private || app.RelationOf(folk, t.Person) == chat.Private {
			continue
		}
		if inStats[t.Person] || inStats[t.ID] {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(t.Name), q) {
			continue
		}
		out = append(out, t)
	}
	slices.SortStableFunc(out, func(a, b tone.Thread) int {
		return cmp.Or(cmp.Compare(b.Last, a.Last), cmp.Compare(b.N, a.N), strings.Compare(a.Name, b.Name))
	})
	return out
}

func fewMatching(a *app.App, room bool, q string) []tone.Thread {
	r := a.State.Get().Result
	sh := a.Shelf.Get()
	if r == nil || sh.Data == nil || sh.Target != a.State.Get().Target {
		return nil
	}
	var folk []store.Person
	if a.State.Get().Target == "" {
		folk = a.Folk.Get()
	}
	return fewThreads(sh.Data, r.Stats.People, room, q, folk)
}

func fewOnly(a *app.App) {
	q := ui.NewSignal("")
	soloOpen, roomOpen := ui.NewSignal(false), ui.NewSignal(false)
	hasAny := func() bool {
		return len(fewMatching(a, false, "")) > 0 || len(fewMatching(a, true, "")) > 0
	}
	ui.Show(hasAny, func() {
		ui.Column().Style(s.Gap(16)).Children(func() {
			ui.SearchField(q).Placeholder(locales.PeopleFindName()).Label(locales.PeopleFindNameLabel()).
				Style(s.Width(210), s.Background(look.Them), s.BorderWidth(0), s.Radius(8))
			fewSection(a, false, q, soloOpen)
			fewSection(a, true, q, roomOpen)
		})
	})
}

func fewSection(a *app.App, room bool, q *ui.Signal[string], open *ui.Signal[bool]) {
	title := locales.PeopleFewSolo
	if room {
		title = locales.PeopleFewRoom
	}
	allFew := func() []tone.Thread { return fewMatching(a, room, "") }
	matched := func() []tone.Thread { return fewMatching(a, room, q.Get()) }
	visible := func() bool {
		if len(allFew()) == 0 {
			return false
		}
		return strings.TrimSpace(q.Get()) == "" || len(matched()) > 0
	}
	expanded := func() bool {
		return strings.TrimSpace(q.Get()) != "" && len(matched()) > 0 || open.Get()
	}
	ui.Show(visible, func() {
		ui.Column().Style(s.Radius(12), s.BorderWidth(1), look.Line, s.Overflow(s.Clip)).Children(func() {
			ui.ButtonBase().Label(title()).Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Padding(14, 16), s.Gap(12), s.Align(s.Center), s.Background(look.Side), s.Hover(s.Background(look.Hover)), look.Press).
				OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
				ui.Column().Style(look.Rest, s.Gap(2), s.Align(s.Start)).Children(func() {
					ui.Text(func() string {
						n, m := len(allFew()), len(matched())
						if strings.TrimSpace(q.Get()) != "" {
							return locales.PeopleFewFound(title(), fmt.Sprint(m), fmt.Sprint(n))
						}
						return locales.PeopleFewCountAll(title(), fmt.Sprint(n))
					}).Style(look.H2)
					ui.Text(locales.PeopleFewWhat()).Style(look.Muted, s.FontSize(13))
				})
				ui.Dynamic(func() {
					look.Icon(map[bool]string{true: "chevron-up", false: "chevron-down"}[expanded()], 16).Style(look.Muted)
				})
			})
			ui.Show(expanded, func() {
				ui.List(matched, func(t tone.Thread) string {
					return fmt.Sprintf("%s:%d:%d", t.ID, t.N, t.Last)
				}, func(t tone.Thread, _ ui.ListRow) {
					fewRow(a, t)
				}).RowHeight(54).MadeWhileShown(func(tone.Thread) bool { return true }).Style(s.Width(s.Fill))
			})
		})
	})
}

// dayWidth 是名單右邊日期欄的寬度，英文的日期比較長。
func dayWidth() float32 {
	if say.English() {
		return 92
	}
	return 72
}

func fewRow(a *app.App, t tone.Thread) {
	countText := locales.PeopleFewBoth(thousandsMsgs(t.N), strings.TrimSpace(say.Thousands(t.Mine)), strings.TrimSpace(say.Thousands(t.Theirs)))
	if t.Alone == t.N {
		countText = locales.PeopleFewMine(thousandsMsgs(t.N))
	}
	ui.Row().Role(ui.RoleButton).Focusable().Label(locales.PeopleOpenChat(t.Name)).
		OnClick(func() { a.OpenIn(t.ID, 0, "", app.FindPlace{Kind: t.Kind, ID: t.ID, Name: t.Name}) }).
		Style(s.Width(s.Fill), s.Height(54), s.Padding(0, 16), s.Gap(12), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), look.Line, s.Hover(s.Background(look.Hover)), look.Press).Children(func() {
		look.Avatar(t.Kind != tone.InSolo, t.Person, t.Name, 30)
		ui.Column().Style(look.Rest, s.Gap(1)).Children(func() {
			ui.Text(t.Name).Style(look.One, s.FontWeight(s.Medium))
			ui.Text(list(say.SourceNames(t.Sources))).Style(look.Muted, look.Tiny, look.One)
		})
		ui.Text(countText).Style(look.Muted, s.FontSize(13), s.FontFeatures("tnum"), s.NoShrink(true))
		if t.Last > 0 {
			ui.Text(say.Day(t.Last)).Style(look.Muted, look.Tiny, s.Width(dayWidth()), s.TextAlign(s.End), s.FontFeatures("tnum"), s.NoShrink(true))
		}
	})
}
