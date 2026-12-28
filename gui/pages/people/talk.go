package people

import (
	"fmt"
	"slices"
	"time"

	"dixi/gui/app"
	"dixi/gui/look"
	"dixi/gui/pages/privacy"
	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 真實的對話 ----------

type TalkRow struct {
	Key  string
	Kind int // 0 時間、1 AI 看得到的標頭、2 一則訊息、3 AI 看得到的結尾、4 不分區的訊息
	p    tone.Pair
	L    chat.Line
	Near bool // 跟上一則是同一個人講的
	quiz bool
}

func TalkPage(a *app.App, id string) {
	st := a.State.Peek()
	ps := app.PeopleOf(st)
	i := slices.IndexFunc(ps, func(p app.Person) bool { return p.ID == id })
	if i < 0 {
		return
	}
	p := ps[i]
	var rows []TalkRow
	var marks []int // 每一段 AI 看得到的對話從第幾列開始
	for _, x := range p.Pairs {
		in := false
		for j, l := range x.Full {
			if j == 0 || l.T-x.Full[j-1].T > 3600e3 {
				if in {
					rows, in = append(rows, TalkRow{Key: fmt.Sprint(x.ID, "e", j), Kind: 3, p: x}), false
				}
				rows = append(rows, TalkRow{Key: fmt.Sprint(x.ID, "t", j), p: x, L: l})
			}
			if l.Hit && !in {
				marks = append(marks, len(rows))
				rows, in = append(rows, TalkRow{Key: fmt.Sprint(x.ID, "h", j), Kind: 1, p: x}), true
			} else if !l.Hit && in {
				rows, in = append(rows, TalkRow{Key: fmt.Sprint(x.ID, "e", j), Kind: 3, p: x}), false
			}
			prev := rows[len(rows)-1]
			rows = append(rows, TalkRow{Key: fmt.Sprint(x.ID, "m", j), Kind: 2, p: x, L: l, Near: prev.Kind == 2 && prev.L.Me == l.Me && prev.L.Who == l.Who})
		}
		if in {
			rows = append(rows, TalkRow{Key: x.ID + "e", Kind: 3, p: x})
		}
	}
	var list *ui.ListElement[TalkRow, string]
	at := ui.NewSignal(len(marks) - 1)
	jump := func(d int) func() {
		return func() {
			if n := at.Peek() + d; n >= 0 && n < len(marks) {
				at.Set(n)
				list.ScrollTo(max(0, marks[n]-2), s.Start)
			}
		}
	}
	allOff := func() bool { return a.State.Get().SkipPeople[p.ID] }
	kind := map[bool]string{true: "room", false: "person"}[p.Room]
	ui.Row().Style(look.Rest, s.Align(s.Stretch)).Children(func() {
		ui.Column().Style(look.Rest).Children(func() {
			a.Head(false, func() {
				look.Avatar(p.Room, p.ID, p.Name, 32)
				look.Heading(p.Name, func() string {
					src := say.SourceName(p.Last().Source)
					sub := locales.TalkAllHidden(src)
					if n := app.UsedOf(a.State.Get(), p); n > 0 {
						sub = locales.TalkSeen(src, n)
					}
					if rel := say.RelationName(a.RelNow(p.ID)); rel != "" {
						return locales.UiJoin(rel, sub)
					}
					return sub
				})
			})
			a.Sheet(false, func() {
				// 操作自己一列：中間這欄窄，跟名字擠同一列的話，名字下面的小字會被截掉
				ui.Row().Style(s.Height(44), s.NoShrink(true), s.Gap(4), s.Align(s.Center), s.Padding(0, 14, 0, 12), s.BorderWidth(0, 0, 1, 0), look.Line).Children(func() {
					if len(marks) > 1 {
						look.Tool(locales.TalkPrev(), "chevron-up").OnClick(jump(-1))
						look.Tool(locales.TalkNext(), "chevron-down").OnClick(jump(1))
					}
					ui.Box().Style(look.Rest)
					ui.Show(allOff, func() {
						look.Act(look.Plain, locales.TalkRestoreAll(kind), "undo-2").OnClick(func() { a.Edit(func(s *app.Saved) { s.SkipPeople = app.Without(s.SkipPeople, p.ID) }) })
					}, func() {
						look.Act(look.Ghost, locales.TalkSkipAll(kind), "ban").OnClick(func() { a.Edit(func(s *app.Saved) { s.SkipPeople = app.With(s.SkipPeople, p.ID) }) })
					})
				})
				list = ui.List(rows, func(r TalkRow) string { return r.Key }, func(r TalkRow, _ ui.ListRow) { ShowTalkRow(a, r) })
				list.Style(look.Rest)
				a.C.After(30*time.Millisecond, func() {
					if list.Valid() && len(marks) > 0 {
						list.ScrollTo(max(0, marks[len(marks)-1]-2), s.Start)
					}
				})
			})
		})
		privacy.Panel(a)
	})
}

func ShowTalkRow(a *app.App, r TalkRow) {
	off := func() bool { st := a.State.Get(); return st.SkipPairs[r.p.ID] || st.SkipPeople[r.p.PartnerID] }
	band := s.Of(s.Background(look.Seen), s.When(off, s.Of(s.Background(look.Hover))))
	in := s.Of(s.Width(s.Fill), s.Padding(0, 12))
	switch r.Kind {
	case 0:
		when := say.When(r.L.T)
		if r.p.Channel != "" {
			when = locales.UiJoin(when, "#"+r.p.Channel)
		}
		ui.Text(when).Style(s.Width(s.Fill), s.TextAlign(s.Center), look.Muted, look.Tiny, s.Padding(22, 0, 12, 0))
	case 1:
		ui.Box().Style(in, s.Padding(10, 12, 0, 12)).Children(func() {
			ui.Row().Style(s.Height(44), s.Padding(0, 6, 0, 14), s.Radius(12, 12, 0, 0), s.Align(s.Center), band).Children(func() {
				ui.Text(func() string {
					switch {
					case off():
						return locales.TalkOff()
					case r.quiz:
						return locales.TalkQuiz()
					case slices.Contains(a.State.Get().Pins, r.p.ID):
						return locales.TalkPinned()
					}
					return locales.TalkLearns()
				}).Style(look.Rest, look.One, look.Tiny, look.Bold, s.TextColor(look.MeText), s.When(off, look.Muted))
				ui.Show(func() bool { return !a.State.Get().SkipPeople[r.p.PartnerID] }, func() {
					ui.Show(func() bool { return a.State.Get().SkipPairs[r.p.ID] }, func() {
						look.Act(s.Of(look.Ghost, s.Height(30), s.FontSize(13)), locales.TalkRestore(), "").OnClick(func() { a.Edit(func(s *app.Saved) { s.SkipPairs = app.Without(s.SkipPairs, r.p.ID) }) })
					}, func() {
						look.Act(s.Of(look.Ghost, s.Height(30), s.FontSize(13)), locales.TalkSkip(), "").OnClick(func() {
							a.Edit(func(s *app.Saved) {
								s.SkipPairs = app.With(s.SkipPairs, r.p.ID)
								s.Pins = slices.DeleteFunc(slices.Clone(s.Pins), func(id string) bool { return id == r.p.ID })
							})
						})
					})
				})
			})
		})
	case 3:
		ui.Box().Style(in, s.Padding(0, 12, 10, 12)).Children(func() { ui.Box().Style(s.Height(12), s.Radius(0, 0, 12, 12), band) })
	default:
		gap := float32(8)
		if r.Near {
			gap = 2
		}
		ui.Box().Style(in).Children(func() {
			if r.L.Who != "" && !r.Near {
				ui.Text(r.L.Who).Style(s.Width(s.Fill), look.Muted, look.Tiny, s.Padding(10, 28, 0, 28), s.When(r.L.Hit, band))
				gap = 2
			}
			ui.Row().Style(s.Width(s.Fill), s.Padding(gap, 14, 0, 14), s.When(r.L.Me, s.Of(s.Justify(s.End))), s.When(r.L.Hit, band)).Children(func() {
				var said ui.Element
				if r.Kind == 2 && r.L.Hit { // AI 會看到的那幾句，標出送出去會換掉的字
					said = privacy.SentText(a, r.L.Text, r.L.Me, off)
				} else {
					said = ui.Text(r.L.Text)
				}
				said.Style(look.Bub, s.When(r.L.Me, look.BubMe), s.When(r.Kind == 2 && !r.L.Hit, s.Of(s.Opacity(0.7))), s.When(func() bool { return r.Kind == 2 && off() }, s.Of(s.Opacity(0.5))))
			})
		})
	}
}
