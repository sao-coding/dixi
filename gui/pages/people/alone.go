package people

import (
	"slices"
	"time"

	"dixi/gui/app"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/parts"
	"dixi/gui/say"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 只有你說的話 ----------
//
// Discord 官方資料包沒有對方的話。這種對象不能畫成對照，不然看起來像自言自語，或對方都不回。

// aloneLine 用一句話講完只有你說的話的地方。
func aloneLine(p *tone.Person) string {
	where := "them"
	if p.Room {
		where = "room"
	}
	if p.Mine >= fewWords {
		return locales.AloneLineLen(where, say.Msgs(p.Mine), say.Num(p.Len))
	}
	return locales.AloneLine(where, say.Msgs(p.Mine))
}

// aloneNote 說清楚為什麼這裡只有你。
func aloneNote(a *app.App, room bool) {
	text := locales.AloneNotePerson
	if room {
		text = locales.AloneNoteRoom
	}
	ui.Row().Style(s.Padding(12, 12, 12, 16), s.Gap(12), s.Align(s.Center), s.Radius(10), s.Background(look.Side), s.NoShrink(true)).Children(func() {
		ui.Column().Style(look.Rest, s.Gap(1)).Children(func() {
			ui.Text(locales.PeopleOnlyYou()).Style(look.Bold)
			ui.Text(text()).Style(look.Muted, s.FontSize(13), s.LineHeight(1.5))
		})
		look.Act(look.Small(look.Plain), locales.AloneHowto(), "").Label(locales.AloneHowtoLabel()).OnClick(func() { a.Mate.Set(nil); a.Howto.Set(true) })
	})
}

// alonePart 是有些有對方的話，有些只有你的。沒有就不顯示。
func alonePart(p *tone.Person) {
	if p.Alone <= 0 {
		return
	}
	what := "them"
	if p.Room {
		what = "room"
	}
	ui.Row().Style(s.Padding(10, 16), s.Radius(10), s.Background(look.Side), s.NoShrink(true)).Children(func() {
		ui.Text(locales.AloneMore(say.MsgsRound(p.Alone), what)).Style(look.Rest, s.FontSize(13), s.LineHeight(1.5))
	})
}

// aloneBody 是只有你說的話的對象：你每個月說了幾則、跟平常差在哪、特別常說什麼。
func aloneBody(a *app.App, p *tone.Person) {
	ui.Text(aloneLine(p)).Style(look.H1, s.LineHeight(1.4))
	aloneNote(a, p.Room)
	olderLine(a, p.Older)
	aloneMonths(a, p)
	usual, than, words := tone.Usual{}, parts.WithThem, locales.MateMine
	if r := a.State.Peek().Result; r.Rel[tone.Solo] != nil {
		usual = r.Rel[tone.Solo].Stats.Usual
	} else if r.Stats.Rooms == 0 {
		usual = r.Stats.Usual
	}
	if p.Room {
		than, words = parts.Solo, locales.RoomMine
	}
	parts.RoomDiffs(p, usual, than, 0)
	mateHours(a, p)
	mateWords(a, []wordSet{{words(), slices.Concat(p.Mate.Ours, p.Mate.Mine), true}})
}

// aloneMonths 是你每個月說了幾則。只有一兩個月就不畫。
func aloneMonths(a *app.App, p *tone.Person) {
	r := a.State.Peek().Result
	key := func(t time.Time) int { return t.Year()*12 + int(t.Month()) - 1 }
	first := map[int]int64{} // 那個月的第一則
	n := map[int]int{}
	lo, hi := 0, 0
	for _, d := range a.Dots.Peek() {
		if d.Who >= len(r.DotIDs) || r.DotIDs[d.Who] != p.ID {
			continue
		}
		k := key(time.UnixMilli(d.T))
		if n[k]++; first[k] == 0 || d.T < first[k] {
			first[k] = d.T
		}
		if lo == 0 || k < lo {
			lo = k
		}
		hi = max(hi, k)
	}
	if len(n) < 3 {
		return
	}
	mine, at, best := make([]int, hi-lo+1), make([]int64, hi-lo+1), 0
	for i := range mine {
		if mine[i], at[i] = n[lo+i], first[lo+i]; mine[i] > mine[best] {
			best = i
		}
	}
	from := time.Date(lo/12, time.Month(lo%12+1), 1, 0, 0, 0, 0, time.Local)
	ui.Column().Children(charts.MonthLine{Title: locales.AloneMonthTitle(say.MonthYear(from.AddDate(0, best, 0)), say.Msgs(mine[best])),
		Sub: locales.AloneMonthSub(), What: locales.AloneMonthWhat(), Unit: locales.UnitMsgsAxis(), From: from, Mine: mine, Height: 150,
		Pick: func(t time.Time) {
			a.OpenRecord(p.ID, nearMonth(&tone.Journey{First: tone.Said{T: from.UnixMilli()}, At: at}, t), "")
		}}.Draw)
}
