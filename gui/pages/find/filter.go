package find

import (
	"cmp"
	"dixi/locales"
	"fmt"
	"slices"
	"strings"
	"time"

	"dixi/gui/app"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/tone"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 篩選 ----------

func (f *finding) filters() {
	pick := s.Of(s.Height(34), s.FontSize(13), s.FontWeight(s.Regular))
	drop := func(label string, text func() string, on func() bool, attr s.Attr) ui.Element {
		return ui.ButtonBase().Label(label).Style(look.Plain, pick, attr, s.Padding(0, 9, 0, 12), s.Justify(s.Start), s.When(on, look.Bold)).Children(func() {
			ui.Text(text).Style(look.Rest, look.One)
			look.Icon("chevron-down", 14).Style(look.Muted)
		})
	}
	ui.Row().Style(s.Height(52), s.NoShrink(true), s.Padding(0, 14, 0, 22), s.Gap(8), s.Align(s.Center)).Children(func() {
		look.Pills(f.By, locales.FindBy(), []string{locales.FindByAll(), locales.FindByYou(), locales.FindByOthers()})
		where := ui.NewSignal(false)
		ui.Popover(drop(locales.FindInChat(), func() string { return f.Where.Get().Title() }, func() bool { return f.Where.Get() != app.FindPlace{} }, s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0), s.MaxWidth(230))).
			OnClick(func() { where.Set(!where.Peek()) }), where, func(p ui.Element) { f.wherePick(p, where) })
		var names []string
		ui.DynamicOn(func() string { // 只有一個平台就不用選
			var out []string
			if x := f.shelf.Get(); x != nil {
				for _, t := range x.Threads {
					for _, n := range t.Sources {
						if !slices.Contains(out, n) {
							out = append(out, n)
						}
					}
				}
			}
			slices.Sort(out)
			names = out
			return strings.Join(out, "\n")
		}, func(string) {
			if len(names) > 1 {
				ui.SelectNamed(f.Source, append([]string{""}, names...), func(n string) string {
					if n == "" {
						return locales.FindAllApps()
					}
					return say.SourceName(n)
				}).Label(locales.FindWhichApp()).Style(s.Width(136), s.MinWidth(0), pick, s.NoShrink(true))
			}
		})
		when := ui.NewSignal(false)
		ui.Popover(drop(locales.FindWhen(), func() string { return spanName(f.Days.Get()) }, func() bool { return !f.Days.Get().IsZero() }, s.Of(s.MinWidth(104), s.MaxWidth(196))).
			OnClick(func() { when.Set(!when.Peek()) }), when, func(p ui.Element) { f.whenPick(p, when) }, ui.Placement{Align: s.End})
	})
}

// spanName 是日期範圍的寫法，剛好一整年就只寫那一年。
func spanName(d ui.DateRange) string {
	a, b := d.Start, d.End
	switch {
	case d.IsZero():
		return locales.FindAnyDate()
	case a.Year() == b.Year() && a.YearDay() == 1 && b.Month() == 12 && b.Day() == 31:
		return say.YearText(a.Year())
	case a.Format("20060102") == b.Format("20060102"):
		return say.Ymd(a)
	}
	return locales.FindDates(say.Ymd(a), say.Ymd(b))
}

// listOf 是幾個名稱排在一起。
func listOf(names []string) string {
	out := ""
	for i, n := range names {
		if i == 0 {
			out = n
		} else {
			out = locales.FindList(out, n)
		}
	}
	return out
}

// findSpot 是可以挑的一段對話，或 Discord 的整個伺服器。
type findSpot struct {
	app.FindPlace
	sub    string
	person string
	room   bool
	n      int
	icon   string // 只列頻道的時候，前面放的是頻道的圖示
	short  string // 這時候也不用每一列都寫伺服器名稱
}

func (f *finding) options(q, kind string) (out []findSpot) {
	x := f.shelf.Get()
	if x == nil {
		return nil
	}
	q = strings.ToLower(strings.TrimSpace(q))
	whole, all := map[string]int{}, map[string]int{} // 整個伺服器在第幾個、一共幾則
	for _, t := range x.Threads {
		if t.Private && !f.private.Get() || kind != "" && t.Kind != kind {
			continue
		}
		name := say.ThreadName(&t)
		o := findSpot{app.FindPlace{Kind: t.Kind, ID: t.ID, Name: name}, listOf(say.SourceNames(t.Sources)), t.Person, t.Kind != tone.InSolo, t.N, "", ""}
		if t.Kind == tone.InServer {
			ch := tone.Channel{Name: t.Channel, Folder: t.Folder, Type: t.Type, Lost: t.Channel == ""}
			if o.sub = say.ChanWhere(&ch); o.sub == "" {
				o.sub = say.NameOf("頻道")
			}
			if all[t.Person] += t.N; kind == tone.InServer && !ch.Lost {
				o.icon, o.short = say.ChanIcon(t.Type), ch.Name
			}
			if k, ok := whole[t.Person]; ok {
				if k >= 0 {
					out[k].n += t.N
				}
			} else {
				whole[t.Person] = -1
				if strings.Contains(strings.ToLower(t.Name), q) {
					whole[t.Person] = len(out)
					out = append(out, findSpot{app.FindPlace{Kind: t.Kind, ID: t.Person, Name: t.Name}, locales.FindWholeServer(), t.Person, true, t.N, "", ""})
				}
			}
		}
		if strings.Contains(strings.ToLower(name), q) {
			out = append(out, o)
		}
	}
	slices.SortStableFunc(out, func(a, b findSpot) int {
		if kind == tone.InServer { // 一個伺服器一個伺服器排，最上面是整個伺服器
			if a.person != b.person {
				return cmp.Or(all[b.person]-all[a.person], strings.Compare(a.person, b.person))
			}
			if (a.ID == a.person) != (b.ID == b.person) {
				return map[bool]int{true: -1, false: 1}[a.ID == a.person]
			}
		}
		return b.n - a.n
	})
	return out
}

func (f *finding) wherePick(p ui.Element, open *ui.Signal[bool]) {
	p.Label(locales.FindInChat()).Style(s.Width(340), s.Height(440), s.MaxHeight(s.Percent(76)), s.Padding(0), s.Radius(12), s.Background(s.Palette.Background), s.Gap(0))
	q := ui.NewSignal("")
	ui.Column().Style(s.Padding(12, 12, 10, 12), s.Gap(10), s.NoShrink(true), s.BorderWidth(0, 0, 1, 0), look.Line).Children(func() {
		ui.SearchField(q).Placeholder(locales.FindWhoBox()).Label(locales.FindChatBox()).Style(s.Width(s.Fill), s.Background(look.Them), s.BorderWidth(0), s.Radius(8)).Focus()
		ui.Row().Style(s.Gap(6)).Children(func() {
			for _, k := range []app.FindPlace{{}, {Kind: tone.InSolo}, {Kind: tone.InGroup}, {Kind: tone.InServer}} {
				has := func() bool {
					x := f.shelf.Get()
					return k.Kind == "" || x != nil && slices.ContainsFunc(x.Threads, func(t tone.Thread) bool { return t.Kind == k.Kind })
				}
				ui.Show(has, func() {
					look.PickChip(k.Title(), func() bool { return f.Where.Get().Kind == k.Kind }, func() {
						f.Where.Set(k)
						if k.Kind == "" {
							open.Set(false)
						}
					})
				})
			}
		})
	})
	list := func() []findSpot { return f.options(q.Get(), f.Where.Get().Kind) }
	ui.List(list, func(o findSpot) string { return o.ID }, func(o findSpot, _ ui.ListRow) {
		ui.Row().Role(ui.RoleButton).Focusable().Label(o.Name).Style(s.Width(s.Fill), s.Height(50), s.Padding(0, 10), s.Gap(11), s.Align(s.Center), s.Radius(9), s.Hover(s.Background(look.Hover)), look.Press, s.When(func() bool { return f.Where.Get().ID == o.ID }, s.Background(look.OnC))).
			OnClick(func() { f.Where.Set(o.FindPlace); open.Set(false) }).Children(func() {
			name := o.Name
			if o.icon == "" {
				look.Avatar(o.room, o.person, o.Name, 32)
			} else {
				name = o.short
				ui.Box().Style(s.Width(32), s.NoShrink(true), s.Align(s.End)).Children(func() { look.Icon(o.icon, 16).Style(look.Muted) })
			}
			ui.Column().Style(look.Rest, s.Gap(0)).Children(func() {
				ui.Text(name).Style(look.One, s.FontWeight(s.Medium))
				ui.Text(locales.UiJoin(o.sub, say.MsgsRound(o.n))).Style(look.One, look.Muted, look.Tiny)
			})
		})
	}).EstimatedRowHeight(50).RowStyle(s.Padding(0, 6)).Style(look.Rest, s.Padding(6, 0)).Children(func() {
		ui.Text(func() string {
			if f.shelf.Get() == nil {
				return locales.FindReading()
			}
			return locales.FindNoName()
		}).Style(look.Muted, s.Padding(16, 12))
	})
}

func (f *finding) whenPick(p ui.Element, open *ui.Signal[bool]) {
	p.Label(locales.FindWhen()).Style(s.Width(324), s.Padding(14), s.Gap(12), s.Radius(12), s.Background(s.Palette.Background), s.MaxHeight(s.Percent(80)), s.Overflow(s.Scroll))
	// 名單可能還在讀（紀錄放掉之後重讀要一兩秒）。讀好就重做一次，才會有年份，月曆也才開在對的月份
	ui.Show(func() bool { return f.shelf.Get() != nil }, func() { f.whenDays(open) }, func() { f.whenDays(open) })
}

func (f *finding) whenDays(open *ui.Signal[bool]) {
	ui.Row().Style(s.Wrap(true), s.Gap(6), s.NoShrink(true)).Children(func() {
		look.PickChip(locales.FindAnyDate(), func() bool { return f.Days.Get().IsZero() }, func() { f.Days.Set(ui.DateRange{}); open.Set(false) })
		if x := f.shelf.Peek(); x != nil {
			for _, y := range x.Years {
				d := ui.DateRange{Start: time.Date(y, 1, 1, 0, 0, 0, 0, time.Local), End: time.Date(y, 12, 31, 0, 0, 0, 0, time.Local)}
				look.PickChip(fmt.Sprint(y), func() bool { return spanName(f.Days.Get()) == spanName(d) }, func() { f.Days.Set(d); open.Set(false) })
			}
		}
	})
	ui.Text(locales.FindOrPick()).Style(look.Muted, look.Tiny)
	f.a.Neutral(func() {
		var at time.Time
		if f.Days.Peek().IsZero() {
			at = f.newest()
		}
		if at.IsZero() { // 選過日期就開在那裡；沒有訊息就開今天的月份
			ui.RangeCalendar(f.Days).OnChoose(func(ui.DateRange) { open.Set(false) }).Label(locales.FindRange())
			return
		}
		// 月曆只能靠給它一段日期來決定開在哪個月：先給最新那一天，做好就拿掉，畫面上不會有選起來的日子
		days := ui.NewSignal(ui.DateRange{Start: at, End: at}).OwnedWrite()
		ui.RangeCalendar(days).OnChoose(func(d ui.DateRange) { f.Days.Set(d); open.Set(false) }).Label(locales.FindRange())
		days.Set(ui.DateRange{})
	})
}

// newest 是現在挑的對話、平台、誰說的裡面，最新一則訊息的時間。一則都沒有是零值。
func (f *finding) newest() (at time.Time) {
	x := f.shelf.Peek()
	if x == nil {
		return at
	}
	w, source, by := f.Where.Peek(), f.Source.Peek(), f.By.Peek()
	var last int64
	for _, t := range x.Threads {
		if t.Private && !f.private.Peek() || w.Kind != "" && t.Kind != w.Kind || w.ID != "" && t.ID != w.ID && t.Person != w.ID {
			continue
		}
		for name, l := range t.LastBy {
			if source != "" && name != source {
				continue
			}
			if by != tone.ByThem {
				last = max(last, l[0])
			}
			if by != tone.ByMe {
				last = max(last, l[1])
			}
		}
	}
	if last > 0 {
		at = time.UnixMilli(last)
	}
	return at
}
