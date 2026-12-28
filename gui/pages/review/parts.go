package review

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
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 年度與月份共用的卡片繪製 ----------

func drawReviewMedia(period string, m tone.YearMedia, top tone.Count, hasTop bool, print float32) {
	if m.Total == 0 {
		return
	}
	type seg struct {
		kind  chat.Pic
		name  string
		n     int
		color s.Color
		tip   string
	}
	other := m.By[chat.Gif] + m.By[chat.Link] + m.By[chat.File] + m.By[chat.NoPic]
	var otherParts []string
	for _, k := range []chat.Pic{chat.Link, chat.Gif, chat.File, chat.NoPic} {
		if m.By[k] > 0 {
			otherParts = append(otherParts, locales.ReviewKindCount(say.PicName(k), say.Commas(float64(m.By[k]))))
		}
	}
	var named []seg
	for _, k := range []chat.Pic{chat.Photo, chat.Sticker, chat.Audio, chat.Video} {
		if n := m.By[k]; n > 0 {
			named = append(named, seg{kind: k, name: say.PicName(k), n: n})
		}
	}
	slices.SortStableFunc(named, func(a, b seg) int { return b.n - a.n })
	for i := range named {
		if i == 3 {
			named[i].color = s.LightDark(s.Hex(look.LightC["me"]).Alpha(0.26), s.Hex(look.DarkC["meText"]).Alpha(0.36))
		} else {
			named[i].color = charts.Tint(true, 4-i)
		}
		named[i].tip = locales.ReviewPicTip(named[i].name, say.Commas(float64(named[i].n)), say.WholePct(named[i].n, m.Total))
	}
	segs := slices.Clone(named)
	if other > 0 {
		tip := locales.ReviewPicTip(say.NameOf("其他"), say.Commas(float64(other)), say.WholePct(other, m.Total))
		if len(otherParts) > 0 {
			tip = locales.ReviewTipIncludes(tip, joinAll(otherParts, locales.ReviewList))
		}
		segs = append(segs, seg{kind: chat.NoPic, name: say.NameOf("其他"), n: other, color: s.RGBA(140, 140, 152, 0.34), tip: tip})
	}
	story := slices.Clone(named)
	if len(story) == 0 && other > 0 {
		story = segs
	}
	var bits []string
	for _, x := range story[:min(3, len(story))] {
		bits = append(bits, say.MediaCount(x.kind, x.n))
	}
	headline := locales.ReviewMediaHead(period, joinAll(bits, locales.ReviewList), say.WholePct(m.Total, m.All))
	k := charts.GrowIn(print)
	look.WhenSeen(ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		ui.Text(headline).Style(look.H2, s.LineHeight(1.45))
		ui.Column().Children(func() {
			ui.Row().Label(headline).Style(s.Width(s.Fill), s.Height(14), s.Gap(2), look.Reach(k, 0, 1, 0)).Children(func() {
				for _, sg := range segs {
					b := ui.Box().Label(sg.tip).Style(s.Grow(float32(sg.n)), s.Basis(0), s.MinWidth(3), s.Height(14), s.Radius(3), s.Background(sg.color))
					if print == 0 {
						b.Tooltip(sg.tip)
					}
				}
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(18), s.Margin(4, 0, 0, 0), look.Muted, look.Tiny).Children(func() {
				charts.RulerMarks([]charts.Mark{{At: 0, Text: "0"}, {At: 0.5, Text: "50%"}, {At: 1, Text: "100%"}}, "")
			})
		})
		ui.Row().Style(s.Gap(14), s.Wrap(true), s.Align(s.Center), s.FontSize(13)).Children(func() {
			for _, sg := range segs {
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoWrap(true)).Children(func() {
					ui.Box().Style(s.Width(8), s.Height(8), s.Radius(2), s.NoShrink(true), s.Background(sg.color))
					ui.Text(sg.name).Style(s.FontWeight(s.Medium))
					ui.Text(locales.ReviewCountPct(say.Commas(float64(sg.n)), say.WholePct(sg.n, m.Total))).Style(look.Muted, s.FontFeatures("tnum"))
				})
			}
		})
		if hasTop {
			ui.Text(locales.ReviewTopSticker(period, say.StickerLabel(top.Word), say.TimesOf(top.N))).Style(look.Muted, s.FontSize(13))
		}
	}), k)
}

func drawReviewPeople(l *reviewLook, period, scopeKind, scopeName string, mine, all, inRooms, alone int, people, rooms []tone.YearPerson, speakers, rank int, talk []tone.Talker, channels []tone.Channel) {
	switch scopeKind {
	case "group", "server", "channel":
		if len(channels) > 0 {
			shown := channels[:min(5, len(channels))]
			topVal := max(1, shown[0].Mine)
			firstName := l.channelName(0, shown[0])
			title := locales.ReviewOnlyChannel(firstName)
			if len(channels) > 1 {
				title = locales.ReviewTopChannel(period, firstName,
					strings.TrimSuffix(say.ShareText(float64(shown[0].Mine)/float64(max(1, mine))*100), "%"))
			}
			sub := locales.ReviewChannelSub()
			charts.Section(title, sub)
			k := charts.GrowIn(l.print)
			look.WhenSeen(ui.Column().Children(func() {
				for i, c := range shown {
					chName := l.channelName(i, c)
					allText := locales.ReviewChannelAll(say.Msgs(c.All))
					if c.OnlyMe() {
						allText = locales.ReviewOnlyMine()
					}
					ui.Row().Label(locales.UiJoin(chName, locales.UiJoin(locales.ReviewYouSent(say.Msgs(c.Mine)), allText))).
						Style(s.Gap(12), s.Align(s.Center), s.Padding(8, 0), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
						ui.Row().Style(s.Width(148), s.NoShrink(true), s.Gap(8), s.Align(s.Center)).Children(func() {
							look.Icon(say.ChanIcon(c.Type), 15).Style(look.Muted)
							ui.Column().Style(look.Rest, s.Gap(1)).Children(func() {
								ui.Text(chName).Style(s.FontWeight(s.Medium), look.One)
								ui.Text(allText).Style(look.Muted, look.Tiny, look.One)
							})
						})
						ui.Box().Style(look.Rest, s.Height(10), s.Radius(3), s.Background(look.Them)).Children(func() {
							if c.Mine > 0 {
								ui.Box().Style(s.Width(s.Percent(float32(c.Mine)/float32(topVal)*100)), s.MinWidth(3), s.Height(10), s.Radius(3), s.Background(look.Me), look.Reach(k, i, len(shown), 0))
							}
						})
						ui.Text(say.Msgs(c.Mine)).Style(s.Width(countWidth(72)), s.NoShrink(true), s.TextAlign(s.End), s.FontSize(13), s.FontFeatures("tnum"), s.TextColor(look.MeText), look.Bold, look.One)
					})
				}
			}), k)
			if len(talk) > 1 {
				gap := float32(34)
				if l.print > 0 {
					gap = 22
				}
				ui.Box().Style(s.Height(gap))
			}
		}
		if len(talk) > 1 {
			textTotal := 0
			for _, t := range talk {
				textTotal += t.N
			}
			c := charts.TopList{What: locales.ReviewEachSaid(), Top: 5, Print: l.print}
			for i, t := range talk {
				name := l.memberName(t.Name, t.Me)
				id := name
				if !l.mask {
					id = t.Name
				}
				at := i + 1
				if t.Me && rank > 0 {
					at = rank
				}
				c.Rows = append(c.Rows, charts.TopRow{ID: id, Name: name, V: float64(t.N), Mine: t.Me, At: at})
			}
			c.Title = locales.ReviewTopTalker(say.Brief(c.Rows[0].Name), say.ShareText(c.Rows[0].V/float64(max(1, textTotal))*100))
			c.Sub = locales.ReviewSpeakers(period, speakers)
			c.Draw()
		}
		return
	case "solo":
		if all > mine {
			other := scopeName
			if l.mask {
				other = locales.NameThem()
			}
			cards.CardShareStats(mine, all-mine, other, "")
		}
		return
	}

	const most = 5
	if len(people) > 0 {
		rows, seen := []charts.TopRow{}, map[string]tone.YearPerson{}
		for _, p := range people[:min(most, len(people))] {
			rows = append(rows, charts.TopRow{ID: p.ID, Name: l.name(p.ID, p.Name, false), V: float64(p.All)})
			seen[p.ID] = p
		}
		p := people[0]
		title := locales.ReviewTopPerson(rows[0].Name)
		if len(people) > 1 && p.All >= people[1].All*2 {
			title = locales.ReviewTopPersonDouble(rows[0].Name)
		}
		c := charts.TopList{Title: title, Sub: locales.ReviewSoloSub(period, len(people)), What: locales.ReviewBothWhat(), Rows: rows, Print: l.print}
		if alone > 0 {
			c.Sub = locales.UiThen(c.Sub, locales.ReviewAlone(say.Msgs(alone)))
		}
		if l.print == 0 {
			c.Pick = func(id string) { l.a.OpenRecord(id, seen[id].T, seen[id].Start) }
			c.Sub = locales.UiThen(c.Sub, locales.ReviewPickPerson())
		}
		c.Draw()
	}
	if len(rooms) == 0 {
		return
	}
	if len(people) > 0 {
		gap := float32(34)
		if l.print > 0 {
			gap = 22
		}
		ui.Box().Style(s.Height(gap))
	}
	rs := rooms[:min(3, len(rooms))]
	charts.Section(locales.ReviewTopRoom(l.name(rs[0].ID, rs[0].Name, true)), locales.ReviewRoomSub(say.Msgs(inRooms)))
	k := charts.GrowIn(l.print)
	look.WhenSeen(ui.Column().Children(func() {
		for i, p := range rs {
			tell := locales.UiJoin(l.name(p.ID, p.Name, true), locales.ReviewYouSent(say.Msgs(p.Mine)))
			attr := s.Of(s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center), s.AlignSelf(s.Stretch), s.Height(36))
			body := func() {
				ui.Text(fmt.Sprint(i+1)).Style(s.Width(20), s.NoShrink(true), s.TextAlign(s.End), look.Muted, s.FontSize(13), s.FontFeatures("tnum"))
				l.face(p.ID, p.Name, true, 26)
				ui.Text(l.name(p.ID, p.Name, true)).Style(look.One, s.Width(132), s.NoShrink(true), s.FontWeight(s.Medium))
				ui.Box().Style(look.Rest, s.Height(12)).Children(func() {
					ui.Box().Style(s.Width(s.Percent(float32(p.Mine)/float32(rs[0].Mine)*100)), s.MinWidth(3), s.Height(12), s.Radius(3), s.Background(charts.Tint(true, 4)), look.Reach(k, i, len(rs), 0))
				})
				ui.Text(say.Msgs(p.Mine)).Style(s.MinWidth(66), s.NoShrink(true), s.NoWrap(true), s.TextAlign(s.End), look.Bold, s.FontFeatures("tnum"), s.TextColor(look.MeText))
			}
			if l.print > 0 {
				ui.Row().Label(tell).Style(attr).Children(body)
			} else {
				ui.ButtonBase().Label(tell).Style(attr, s.Margin(0, -8), s.Padding(0, 8), s.Radius(8), look.Press, s.Hover(s.Background(look.Hover))).OnClick(func() { l.a.OpenRecord(p.ID, p.T, p.Start) }).Children(body)
			}
		}
	}), k)
}

func drawReviewTopics(period, scopeKind string, opens, replied int, print float32) {
	if opens <= 0 {
		return
	}
	where := "groups"
	if scopeKind == "server" || scopeKind == "channel" {
		where = "here"
	}
	rate := tone.TopicRate(replied, opens)
	opensText := say.Commas(float64(opens))
	var title string
	switch {
	case replied == 0:
		title = locales.ReviewTopicNone(period, where, opens, opensText)
	case opens < tone.MinTopicRank:
		title = locales.ReviewTopicSome(period, where, opens, opensText, fmt.Sprint(replied))
	case rate >= 100:
		title = locales.ReviewTopicAlways(period, where)
	default: // 幾成，分法跟 say.TopicShareText 一樣
		band := "n"
		switch {
		case rate < 5:
			band = "under"
		case rate >= 95:
			band = "over"
		}
		title = locales.ReviewTopicRate(period, where, band, fmt.Sprintf("%.0f", math.Round(rate/10)))
	}
	sub := locales.ReviewTopicSub(opens, opensText)
	charts.Section(title, sub)
	k := charts.GrowIn(print)
	barW := float32(rate)
	if replied > 0 && replied < opens {
		barW = min(max(barW, 1), 99)
	}
	look.WhenSeen(ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		answered := locales.ReviewAnswered(say.Commas(float64(replied)), say.Pct(rate))
		ignored := locales.ReviewIgnored(say.Commas(float64(opens - replied)))
		ui.Row().Label(locales.UiJoin(answered, ignored)).
			Style(s.Justify(s.SpaceBetween), s.FontSize(13), s.FontFeatures("tnum")).Children(func() {
			ui.Text(answered).Style(look.Bold, s.TextColor(look.MeText))
			ui.Text(ignored).Style(look.Muted)
		})
		ui.Column().Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(12), s.Gap(2), look.Reach(k, 0, 1, 0)).Children(func() {
				if replied > 0 {
					ui.Box().Style(s.Width(s.Percent(barW)), s.Height(12), s.Radius(3), s.Background(look.Me))
				}
				if replied < opens {
					ui.Box().Style(look.Rest, s.Height(12), s.Radius(3), s.Background(look.Them))
				}
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(18), s.Margin(4, 0, 0, 0), look.Muted, look.Tiny).Children(func() {
				charts.RulerMarks([]charts.Mark{{At: 0, Text: "0"}, {At: 0.5, Text: "50%"}, {At: 1, Text: "100%"}}, "")
			})
		})
	}), k)
}

func drawReviewBusy(l *reviewLook, d time.Time, count int, busyAt []int64, talks []tone.YearTalk) {
	var hours [24]int
	top, peak := 0, 0
	for _, t := range busyAt {
		hours[time.UnixMilli(t).Hour()]++
	}
	for h, n := range hours {
		if n > top {
			top, peak = n, h
		}
	}
	sub := locales.ReviewBusySub(say.HourMark(peak), say.Msgs(top))
	if len(talks) > 0 {
		if x := talks[0]; len(talks) == 1 {
			sub += gap() + locales.ReviewBusyAll(l.name(x.Person, x.Name, x.Room))
		} else if x.Room {
			sub += gap() + locales.ReviewBusyRoom(say.Msgs(x.N), l.talkName(x))
		} else {
			sub += gap() + locales.ReviewBusySolo(say.Msgs(x.N), l.name(x.Person, x.Name, false))
		}
	}
	charts.Section(locales.ReviewBusyTitle(say.MdWeek(d), say.Msgs(count)), sub)
	const foot = 24
	high := float32(132)
	if l.print > 0 {
		high = 112
	}
	k := charts.GrowIn(l.print)
	var plot ui.Element
	grid := func(w float32) (size float32, per int) {
		for size = 9; size > 1.5; size -= 0.5 {
			per = max(int(w/24*0.84/size), 1)
			if float32((top+per-1)/per)*size <= high {
				break
			}
		}
		return size, per
	}
	box := ui.Box().Label(locales.ReviewBusyBox(say.FullDay(d), say.HourMark(peak), say.Msgs(top))).Style(s.Width(s.Fill), s.Height(high+foot))
	look.WhenSeen(box.Children(func() {
		plot = ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), look.Fill).Draw(func(p *ui.Painter, r ui.Rect) {
			size, per := grid(r.W)
			w := r.W / 24
			base := r.Y + high
			p.Line(r.X, base+3, r.X+r.W, base+3, 1, s.Palette.BorderStrong)
			for h, n := range hours {
				if h%3 == 0 {
					l := p.ShapeText(say.HourMark(h), s.FontSize(12), 0)
					p.Text(l, r.X+float32(h)*w+w*0.08, base+8, s.Palette.TextMuted)
				}
				show := int(math.Ceil(float64(float32(n) * look.Part(k.Peek(), h, 24))))
				for i := range show {
					x := r.X + (float32(h)+0.08)*w + float32(i%per)*size
					p.Fill(ui.Rect{X: x + size*0.1, Y: base - float32(i/per+1)*size + size*0.1, W: size * 0.8, H: size * 0.8}, look.MeText, size*0.4)
				}
			}
		})
		ui.Watch(k.Get, func(_, _ float32) { plot.Repaint() })
		if l.print > 0 {
			return
		}
		ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(high)).Children(func() {
			for h, n := range hours {
				b := ui.Box().Style(look.Rest, s.Basis(0), s.Height(s.Fill))
				if n > 0 {
					b.Tooltip(locales.ReviewHourTip(say.HourMark(h), say.HourMark(h+1), say.Msgs(n))).Style(s.Radius(4), s.Hover(s.Background(s.RGBA(128, 128, 140, 0.13))))
				}
			}
		})
	}), k)
	if l.print == 0 && len(talks) > 0 {
		look.Act(look.Small(look.Plain), locales.ReviewSeeDay(), "").Style(s.AlignSelf(s.Start), s.Margin(14, 0, 0, 0)).OnClick(func() {
			if len(talks) == 1 {
				openTalk(l.a, talks[0])
			} else {
				l.a.Annual.Day.Set(&app.YearDay{At: d, Talks: talks})
			}
		})
	}
}

func drawReviewSpree(l *reviewLook, period string, p *tone.YearSpree) {
	name := l.name(p.ID, p.Name, false)
	d := time.UnixMilli(p.From)
	charts.Section(locales.ReviewSpreeTitle(period, say.SpreeLasted(&p.Spree)), locales.ReviewSpreeSub(fmt.Sprint(int(tone.SpreeGap.Minutes()))))
	ui.Row().Style(s.Gap(16), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
		l.face(p.ID, p.Name, false, 44)
		ui.Column().Style(look.Rest, s.Gap(2)).Children(func() {
			ui.Text(locales.ReviewWith(name)).Style(look.H2, look.One)
			ui.Text(locales.UiJoin(say.MdWeek(d), say.SpreeWhen(&p.Spree))).Style(look.Muted, s.FontSize(13), s.FontFeatures("tnum"), look.One)
		})
	})
	mine := float32(p.Mine) / float32(p.N) * 100
	k := charts.GrowIn(l.print)
	look.WhenSeen(ui.Column().Style(s.Margin(14, 0, 0, 0), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Justify(s.SpaceBetween), s.FontSize(13), s.FontFeatures("tnum")).Children(func() {
			ui.Text(locales.ReviewYouSentShort(p.Mine, say.Thousands(p.Mine))).Style(look.Bold, s.TextColor(look.MeText))
			ui.Text(locales.ReviewSpreeTotals(say.Thousands(p.N), say.Thousands(p.N-p.Mine))).Style(look.Muted)
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(12), s.Gap(2), look.Reach(k, 0, 1, 0)).Children(func() {
			ui.Box().Style(s.Width(s.Percent(mine)), s.Height(12), s.Radius(3), s.Background(look.Me))
			ui.Box().Style(look.Rest, s.Height(12), s.Radius(3), s.Background(s.Palette.TextMuted))
		})
	}), k)
	if l.print == 0 {
		look.Act(look.Small(look.Plain), locales.ReviewSeeSpree(), "").Style(s.AlignSelf(s.Start), s.Margin(14, 0, 0, 0)).OnClick(func() { l.a.OpenRecord(p.ID, p.From, "") })
	}
}

type nightTick struct {
	at    float32
	label string
}

func drawReviewNights(l *reviewLook, period string, nights []tone.YearNight, latest, spanDays int, dayFn func(int) time.Time, ticks []nightTick) {
	last, past := nights[latest], 0
	const midnight, all = 6 * 60, 12 * 60
	for _, x := range nights {
		if x.After >= midnight {
			past++
		}
	}
	t := last.Talk
	sub := locales.ReviewNightWith(say.Md(dayFn(last.Day)), l.name(t.Person, t.Name, t.Room))
	if t.Room {
		sub = locales.ReviewNightIn(say.Md(dayFn(last.Day)), l.talkName(t))
	}
	if past > 0 {
		sub += gap() + locales.ReviewPastMidnight(period, past)
	} else {
		sub += gap() + locales.ReviewNeverPast(period)
	}
	charts.Section(locales.ReviewLatest(say.LateClock(last.After)), sub)
	const side, foot = 62, 24
	high := float32(190)
	if l.print > 0 {
		high = 160
	}
	k, at := charts.GrowIn(l.print), ui.NewSignal(-1)
	w0 := float32(max(spanDays, 1))
	x := func(i int) float32 { return (float32(nights[i].Day) + 0.5) / w0 }
	y := func(i int) float32 { return float32(nights[i].After) / all }
	look.WhenSeen(ui.Row().Style(s.Width(s.Fill), s.Height(high+foot), s.Align(s.Stretch)).Children(func() {
		ui.Box().Style(s.Width(side), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
			for i, n := range []string{locales.ReviewAxis6pm(), locales.ReviewAxis9pm(), locales.ReviewAxis12am(), locales.ReviewAxis3am(), locales.ReviewAxis6am()} {
				lbl := p.ShapeText(n, s.FontSize(12), 0)
				p.Text(lbl, r.X, r.Y+float32(i)/4*(high-14)+7-lbl.Height/2, s.Palette.TextMuted)
			}
		})
		var plot, ring ui.Element
		box := ui.Box().Style(look.Rest)
		if l.print == 0 {
			box.Label(func() string {
				if i := at.Get(); i >= 0 {
					return locales.ReviewNightLast(say.Md(dayFn(nights[i].Day)), say.LateClock(nights[i].After))
				}
				return locales.ReviewNightsBox(len(nights), say.LateClock(last.After))
			})
		}
		spot := func(r ui.Rect, i int) (float32, float32) { return r.X + x(i)*r.W, r.Y + 7 + y(i)*(high-14) }
		box.Children(func() {
			layer := s.Of(s.Position(s.Absolute), s.Left(0), s.Top(0), look.Fill)
			plot = ui.Box().Style(layer).Draw(func(p *ui.Painter, r ui.Rect) {
				mid := r.Y + 7 + (high-14)/2
				p.Fill(ui.Rect{X: r.X, Y: mid, W: r.W, H: high/2 + 1}, s.RGBA(128, 128, 140, 0.09), 6)
				for i := range 5 {
					if gy := r.Y + 7 + float32(i)/4*(high-14); i != 2 {
						p.Line(r.X, gy, r.X+r.W, gy, 1, s.Palette.Border)
					}
				}
				p.Line(r.X, mid, r.X+r.W, mid, 1, s.Palette.BorderStrong)
				for _, tk := range ticks {
					lbl := p.ShapeText(tk.label, s.FontSize(12), 0)
					p.Text(lbl, min(r.X+tk.at*r.W, r.X+r.W-lbl.Width), r.Y+high+7, s.Palette.TextMuted)
				}
				for i, n := range nights {
					pt := look.Part(k.Peek(), n.Day, max(spanDays, 1))
					if pt <= 0 {
						continue
					}
					cx, cy := spot(r, i)
					d, col := float32(5)*pt, charts.Tint(true, 2)
					if n.After >= midnight {
						col = charts.Tint(true, 4)
					}
					if i == latest {
						d, col = 9*pt, look.MeText
					}
					dot := charts.DotBox(p.Scale(), cx, cy, d)
					if i == latest { // 外圈跟長好的點同心，點還在長的時候圈不動
						ring := charts.Around(charts.DotBox(p.Scale(), cx, cy, 9), 4)
						p.Border(ring, look.MeText, 2, ring.W/2)
					}
					p.Fill(dot, col, dot.W/2)
				}
			})
			ui.Watch(k.Get, func(_, _ float32) { plot.Repaint() })
			if l.print > 0 {
				return
			}
			ring = ui.Box().Style(layer).Draw(func(p *ui.Painter, r ui.Rect) {
				if i := at.Peek(); i >= 0 {
					cx, cy := spot(r, i)
					d := float32(5)
					if i == latest {
						d = 9
					}
					ring := charts.Around(charts.DotBox(p.Scale(), cx, cy, d), 4)
					p.Border(ring, s.Palette.Text, 2, ring.W/2)
				}
			})
			ui.Watch(at.Get, func(_, _ int) { ring.Repaint() })
			ui.DynamicOn(at.Get, func(i int) {
				if i < 0 {
					return
				}
				n := nights[i]
				charts.TipBox(x(i), 1-(7+y(i)*(high-14))/(high+foot), 12, locales.ReviewNightHead(say.FullDay(dayFn(n.Day))), locales.ReviewNightBody(say.LateClock(n.After), l.name(n.Talk.Person, n.Talk.Name, n.Talk.Room)))
			})
		})
		if l.print > 0 {
			return
		}
		open := func() {
			if i := at.Peek(); i >= 0 {
				openTalk(l.a, nights[i].Talk)
			}
		}
		box.OnPointerMove(func(px, py float32) {
			r := box.LayoutBounds()
			best, near := -1, float32(14*14)
			for i := range nights {
				dx, dy := x(i)*r.W-px, 7+y(i)*(high-14)-py
				if d := dx*dx + dy*dy; d < near {
					best, near = i, d
				}
			}
			at.Set(best)
		}).OnHover(func(in bool) {
			if !in {
				at.Set(-1)
			}
		}).OnClick(open).Style(s.Cursor(func() s.CursorShape {
			if at.Get() >= 0 {
				return s.CursorPointer
			}
			return s.CursorDefault
		})).Focusable().OnFocus(func(in bool) {
			if !in {
				at.Set(-1)
			}
		}).OnKey(func(e ui.KeyEvent) bool {
			d, ok := map[ui.Key]int{ui.KeyLeft: -1, ui.KeyRight: 1}[e.Key]
			switch {
			case e.Mods != 0:
				return false
			case e.Key == ui.KeyEnter || e.Key == ui.KeySpace:
				open()
				return true
			case !ok:
				return false
			case at.Peek() < 0:
				at.Set(latest)
			default:
				at.Set(min(max(at.Peek()+d, 0), len(nights)-1))
			}
			return true
		})
	}), k)
	if l.print == 0 {
		look.Act(look.Small(look.Plain), locales.ReviewSeeNight(), "").Style(s.AlignSelf(s.Start), s.Margin(12, 0, 0, 0)).OnClick(func() { openTalk(l.a, t) })
	}
}

func drawReviewWords(a *app.App, ws []tone.YearWord, title, sub, prevLabel string, compared bool, print float32, onPick func(string)) {
	charts.Section(title, sub)
	k := charts.GrowIn(print)
	look.WhenSeen(ui.Column().Style(s.Width(s.Fill)).Children(func() {
		for i := 0; i < len(ws); i += 4 {
			ui.Row().Style(s.Gap(16), s.Align(s.End), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
				for j := range 4 {
					if i+j >= len(ws) {
						ui.Box().Style(look.Rest, s.Basis(0))
						continue
					}
					w := ws[i+j]
					size := 20 + 14*float32(math.Sqrt(float64(w.N)/float64(ws[0].N)))
					if n := float32(len([]rune(w.Word))); print > 0 {
						size = min(size, 104/n)
					}
					was := ""
					if compared {
						was = locales.ReviewWordNever(prevLabel)
						if w.Was > 0 {
							was = locales.ReviewWordWas(prevLabel, say.Msgs(w.Was))
						}
					}
					padY := float32(16)
					if print > 0 {
						padY = 12
					}
					attr := s.Of(look.Rest, s.Basis(0), s.Direction(s.Vertical), s.Align(s.Start), s.Padding(padY, 0, padY, 0), s.Gap(3), look.Appear(k, i+j, len(ws)))
					body := func() {
						ui.Text(w.Word).Style(s.FontSize(size), s.LineHeight(1.25), s.FontWeight(s.Bold), s.TextColor(look.MeText), s.NoWrap(true))
						ui.Text(say.Msgs(w.N)).Style(s.FontSize(13), look.Bold, s.FontFeatures("tnum"))
						if was != "" {
							ui.Text(was).Style(look.Muted, look.Tiny, look.One)
						}
					}
					tell := locales.UiJoin(w.Word, say.Msgs(w.N))
					if was != "" {
						tell = locales.UiJoin(tell, was)
					}
					if print > 0 {
						ui.Column().Label(tell).Style(attr).Children(body)
						continue
					}
					ui.ButtonBase().Label(tell).Style(attr, look.Press, s.Hover(s.Opacity(0.7))).OnClick(func() { onPick(w.Word) }).Children(body)
				}
			})
		}
	}), k)
}

// findWordRange 到找訊息那一頁，帶入日期範圍和選擇的範圍。
func findWordRange(a *app.App, w string, start, end time.Time, scope tone.ReviewScope, scopeName, scopeKind string) {
	h := a.Hunt
	h.Clear()
	h.Text.Set(w)
	h.By.Set(tone.ByMe)
	h.Days.Set(ui.DateRange{Start: start, End: end})
	if scope.Source != "" && scope.Source != "messenger" {
		h.Source.Set(scope.Source)
	}
	if scope.Thread != "" {
		h.Where.Set(app.FindPlace{Kind: tone.InServer, ID: scope.Thread, Name: scopeName})
	} else if scope.Person != "" {
		k := tone.InSolo
		switch scopeKind {
		case "group":
			k = tone.InGroup
		case "server":
			k = tone.InServer
		}
		h.Where.Set(app.FindPlace{Kind: k, ID: scope.Person, Name: scopeName})
	}
	a.Page.Set("find")
}

// joinAll 用同一種接法把一串接起來，標點跟著語言。
func joinAll(xs []string, two func(a, b string) string) (out string) {
	for i, x := range xs {
		if i == 0 {
			out = x
		} else {
			out = two(out, x)
		}
	}
	return out
}

// thenSay 在說明後面再接一句；前面沒有話就只說後面那句。
func thenSay(a, b string) string {
	if a == "" {
		return b
	}
	return locales.UiThen(a, b)
}

// countWidth 是「1,234 則」那一欄的寬度，英文的 messages 比較長。
func countWidth(zh float32) float32 {
	if say.English() {
		return zh + 44
	}
	return zh
}
