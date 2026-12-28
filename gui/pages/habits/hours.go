package habits

import (
	"strings"

	"dixi/gui/app"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// hoursChangeBlock 是「說話習慣 → 變化」裡的跨年時段變化，全部對象與選了某個對象都只算你本人。
func hoursChangeBlock(a *app.App, r *tone.Result) {
	all := tone.ComparableYearHours(r.Stats.YearHours, tone.MinYearHourMsgs)
	people := map[string]tone.Person{}
	ids := []string{""}
	for _, p := range r.Stats.People {
		if len(p.MyYearHours) > 0 && len(ids) <= paceMost {
			people[p.ID] = p
			ids = append(ids, p.ID)
		}
	}
	if len(all) < 2 {
		ui.Column().Children(func() {
			charts.Section(locales.HoursChange(), locales.HoursOneYear())
		})
		return
	}
	at := ui.NewSignal("")
	ui.DynamicOn(at.Get, func(id string) {
		spec := charts.YearHoursSpec{
			Ys:     all,
			OnlyMe: true,
			Sub:    locales.HoursOnlyYou(),
		}
		if c := say.HoursConclusion(all); c != "" {
			spec.Title = locales.HoursYours(strings.TrimPrefix(c, "你"))
		} else {
			spec.Title = locales.HoursChange()
		}
		emptyNote := ""
		if p, ok := people[id]; ok {
			ys := tone.ComparableYearHours(p.MyYearHours, tone.MinYearHourMsgs)
			spec.Ys = ys
			spec.Sub = locales.HoursOnlyYouTo(say.Brief(p.Name))
			if p.Room {
				spec.Sub = locales.HoursOnlyYouIn(say.Brief(p.Name))
			}
			if c := say.HoursConclusion(ys); c != "" {
				spec.Title = locales.HoursYours(strings.TrimPrefix(c, "你"))
			} else {
				spec.Title = locales.HoursChange()
			}
			if len(ys) < 2 {
				emptyNote = locales.HoursTooFewIn(say.Brief(p.Name))
				if !p.Room {
					emptyNote = locales.HoursTooFewTo(say.Brief(p.Name))
				}
			}
		}
		ui.Column().Children(func() {
			ui.Row().Style(s.Gap(16), s.Align(s.Start)).Children(func() {
				ui.Box().Style(look.Rest).Children(func() { charts.Section(spec.Title, charts.HoursSubtitle(spec)) })
				if len(ids) > 1 {
					ui.SelectNamed(at, ids, func(id string) string {
						if id == "" {
							return locales.HoursEveryone()
						}
						return locales.HoursWith(say.Brief(people[id].Name))
					}).Label(locales.HoursPick()).Style(s.Width(190), s.NoShrink(true))
				}
			})
			if emptyNote != "" {
				ui.Text(emptyNote).Style(look.Muted, s.FontSize(13))
				return
			}
			charts.DrawYearHoursPrintSpec(spec)
		})
	})
}
