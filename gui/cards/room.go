package cards

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"dixi/gui/app"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/parts"
	"dixi/gui/say"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
)

// ---------- 群組／Discord 伺服器分享長圖 ----------

// roomView 把群組或 Discord 伺服器畫成直式分享長圖。
type roomView struct {
	a       *app.App
	person  *tone.Person
	card    tone.RoomCard
	print   float32
	mask    bool
	members bool
	years   bool
	compact int
	alias   map[string]string
	ranks   *tone.Ranks
	usual   tone.Usual
	all     bool
}

// opts 是共用段落要的：名單要不要全列、名字要不要換成代號。
func (v *roomView) opts() parts.Opts {
	o := parts.Opts{Print: v.print, All: v.all}
	if v.mask {
		o.Name = v.memberName
	}
	return o
}

// where 是頁面上說法的代號：group 或 server。
func (v *roomView) where() string {
	if v.card.Server {
		return "server"
	}
	return "group"
}

func (v *roomView) roomName() string {
	if !v.mask {
		return v.person.Name
	}
	if v.card.Server {
		return locales.CardSomeServer()
	}
	return locales.CardSomeGroup()
}

func (v *roomView) memberName(name string, me bool) string {
	if me {
		return locales.NameYou()
	}
	if !v.mask {
		return name
	}
	if v.alias == nil {
		v.alias = map[string]string{}
	}
	if got := v.alias[name]; got != "" {
		return got
	}
	n := len(v.alias)
	lbl := say.AliasLabel(n)
	if n >= 26 {
		lbl = locales.CardMember(lbl)
	}
	v.alias[name] = lbl
	return lbl
}

func (v *roomView) channelName(i int, c tone.Channel) string {
	if !v.mask {
		return say.ChanName(&c)
	}
	return locales.CardChannelAlias(say.AliasLabel(i))
}

// other 是另一邊的代號，只有你的紀錄就是空的。
func (v *roomView) other() string {
	if v.card.OnlyMe {
		return ""
	}
	return "others"
}

// kind 是句子裡挑說法用的代號。
func (v *roomView) kind() string {
	if v.card.Server {
		return "server"
	}
	return "room"
}

func (v *roomView) draw() {
	if v.mask {
		for _, t := range v.card.Talk {
			if !t.Me {
				v.memberName(t.Name, false)
			}
		}
	}
	part := func(f func()) { ui.Column().Style(s.Width(s.Fill)).Children(f) }
	part(v.hero)
	part(v.timeline)
	if v.card.Mine+v.card.Theirs >= charts.MinCardHourMsgs {
		part(v.hours)
	}
	if v.card.Server && len(v.card.Channels) > 0 {
		part(v.channels)
	}
	if !v.card.OnlyMe && len(v.card.Talk) > 1 {
		part(v.talkers)
	}
	if !v.card.OnlyMe && v.card.Topics != nil && v.card.Topics.Total > 0 {
		part(v.topics)
	}
	if v.card.Spree != nil || v.card.BestDayN > 0 {
		part(v.spree)
	}
	if r := v.ranks; r != nil && !v.card.OnlyMe {
		if t := r.Topics; t != nil && len(t.ByCount) > 0 {
			part(func() { parts.TopicCountRank(t, v.opts()) })
			part(func() { parts.TopicRateRank(t, v.opts()) })
		}
		part(func() { parts.NightOwls(r, v.opts()) })
		part(func() { parts.Lurkers(r, v.where(), v.opts()) })
		part(func() { parts.Answers(r, v.opts()) })
	}
	if v.usual.N >= parts.MinCompare {
		part(func() { parts.RoomDiffs(v.person, v.usual, parts.Solo, v.print) })
	}
	part(v.words)
}

func (v *roomView) hero() {
	rc := v.card
	total := rc.Mine + rc.Theirs
	if total <= 0 {
		return
	}
	ui.Row().Style(s.Gap(14), s.Align(s.Center), s.Margin(0, 0, 14, 0)).Children(func() {
		look.Avatar(true, v.person.ID, v.roomName(), 44)
		ui.Column().Style(look.Rest, s.Gap(2)).Children(func() {
			ui.Text(v.roomName()).Style(s.FontSize(26), s.FontWeight(s.Bold), s.LineHeight(1.25))
			ui.Text(locales.CardDateRange(say.ShortDay(rc.First), say.ShortDay(rc.Last))).Style(look.Muted, s.FontSize(13), s.FontFeatures("tnum"))
		})
	})
	hot, darkBold := s.Of(s.TextColor(look.MeText), s.FontWeight(s.Bold)), s.FontWeight(s.Bold)
	span, days := mark{say.Lasted(rc.First, rc.Last), darkBold}, mark{say.DaysOf(rc.Days), darkBold}
	text, marks := func(m []string) string { return locales.CardRoomHeroMine(m[0], m[1], m[2]) }, []mark{span, days, {say.Msgs(rc.Mine), hot}}
	if !rc.OnlyMe {
		text = func(m []string) string { return locales.CardRoomHero(m[0], m[1], m[2], m[3], m[4], m[5]) }
		marks = []mark{span, days, {locales.CardPeople(rc.Members), darkBold}, {say.Msgs(total), darkBold}, {locales.CardYouSentIn(say.Msgs(rc.Mine)), hot}, {say.Msgs(rc.Theirs), darkBold}}
	}
	rich(text, marks...).Style(s.FontSize(18), s.LineHeight(1.6), s.FontWeight(s.Medium), s.Margin(0, 0, 16, 0))
	totalSub := ""
	if !rc.OnlyMe && rc.Members > 0 {
		totalSub = locales.CardPeople(rc.Members)
	}
	ui.Column().Style(s.Gap(10)).Children(func() {
		CardShareStats(rc.Mine, rc.Theirs, otherName(v.other()), totalSub)
	})
}

func (v *roomView) timeline() {
	timelineCard(v.card.First, v.card.MineMonths, v.card.TheirMonths, v.other())
}

func (v *roomView) hours() {
	rc := v.card
	onlyMe := rc.OnlyMe || rc.Theirs == 0
	ys := tone.ComparableYearHours(rc.YearHours, tone.MinYearHourMsgs)
	var allSum tone.YearHours
	allSum.N = rc.Mine + rc.Theirs
	for h := range 24 {
		allSum.Hours[h] = rc.MineHours[h] + rc.TheirHours[h]
	}
	allPeakH, _ := allSum.PeakHour()
	where, kind := say.AtRoom, v.kind()
	if rc.Server {
		where = say.AtServer
	}
	if onlyMe {
		where = ""
	}
	busiest := kind
	if onlyMe {
		busiest = "me"
	}
	title := locales.CardWhereBusiest(busiest, say.ClockHour(allPeakH))
	if len(ys) >= 2 {
		if c := say.RoomHoursConclusion(ys, where); c != "" {
			title = c
		}
	}
	sub := locales.CardRoomHoursSub(kind)
	if rc.OnlyMe {
		sub = locales.CardRoomHoursMine()
	} else if rc.Theirs == 0 {
		sub = locales.CardRoomHoursQuiet()
	}
	charts.Section(title, sub)

	if onlyMe {
		charts.Draw24hSummaryBars([]charts.SummaryBarRow{{Name: locales.NameYou(), Mine: true, Data: allSum}}, "", v.print, v.compact)
	} else {
		charts.Draw24hSummaryBars([]charts.SummaryBarRow{{Name: locales.CardEveryMember(), Mine: false, Data: allSum}}, locales.CardEveryMember(), v.print, v.compact)
	}

	if v.members && !onlyMe && len(rc.MemberHours) > 0 {
		var mapped []tone.MemberHours
		var mRows []charts.SummaryBarRow
		for _, mh := range rc.MemberHours {
			name := v.memberName(mh.Name, mh.Me)
			mapped = append(mapped, tone.MemberHours{Name: name, N: mh.N, Hours: mh.Hours, Me: mh.Me})
			mRows = append(mRows, charts.SummaryBarRow{Name: name, Mine: mh.Me, Data: tone.YearHours{N: mh.N, Hours: mh.Hours}})
		}
		ui.Column().Style(s.Gap(2), s.Margin(14, 0, 6, 0)).Children(func() {
			ui.Text(locales.CardMemberHours()).Style(s.FontSize(13), look.Bold)
			if cmp := say.MemberHoursConclusion(mapped); cmp != "" {
				ui.Text(cmp).Style(look.Muted, look.Tiny)
			}
		})
		charts.Draw24hSummaryBars(mRows, locales.CardOtherMembers(), v.print, v.compact)
	}

	if v.years && len(ys) >= 2 {
		charts.DrawCardYearHeatmap(ys, rc.MineSummary(), where, onlyMe, v.print, v.compact)
	}
}

func (v *roomView) channels() {
	cs := v.card.Channels
	if len(cs) == 0 {
		return
	}
	shown := cs[:min(len(cs), parts.TopRows)]
	if v.all {
		shown = cs
	}
	totalMine := 0
	for _, c := range cs {
		totalMine += c.Mine
	}
	firstName := v.channelName(0, cs[0])
	title := locales.CardOnlyIn(say.Brief(firstName))
	if len(cs) > 1 {
		title = locales.CardMostIn(say.Brief(firstName),
			strings.TrimSuffix(say.ShareText(float64(cs[0].Mine)/float64(max(1, totalMine))*100), "%"))
	}
	sub := locales.CardChannelsSub()
	if len(cs) > len(shown) {
		sub = locales.CardChannelsTop(len(shown))
	}
	charts.Section(title, sub)
	ts := chart.NewLinear(0, max(float64(shown[0].Mine), 1)).Nice(3).Ticks(3)
	topVal := ts[len(ts)-1].Value
	var ticks []charts.Mark
	for _, t := range ts {
		if t.Value <= topVal {
			ticks = append(ticks, charts.Mark{At: float32(t.Value / topVal), Text: say.Count(t.Value)})
		}
	}
	// 單位字比較長的語言（英文），刻度最後兩個會疊在一起，少標倒數第二個
	if len(ticks) > 3 && utf8.RuneCountInString(locales.UnitMsgsAxis()) > 2 {
		ticks = slices.Delete(ticks, len(ticks)-2, len(ticks)-1)
	}
	const leftW, numW = 148, 72
	for i, c := range shown {
		chName := v.channelName(i, c)
		allText := locales.CardAllMsgs(say.Msgs(c.All))
		if c.OnlyMe() {
			allText = locales.CardOnlyYou()
		}
		ui.Row().Label(locales.CardChannelTell(chName, say.Msgs(c.Mine), allText)).
			Style(s.Gap(12), s.Align(s.Center), s.Padding(8, 0), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
			ui.Row().Style(s.Width(leftW), s.NoShrink(true), s.Gap(8), s.Align(s.Center)).Children(func() {
				look.Icon(say.ChanIcon(c.Type), 15).Style(look.Muted)
				ui.Column().Style(look.Rest, s.Gap(1)).Children(func() {
					ui.Text(chName).Style(s.FontWeight(s.Medium), look.One)
					ui.Text(allText).Style(look.Muted, look.Tiny, look.One)
				})
			})
			ui.Box().Style(look.Rest, s.Height(10), s.Radius(3), s.Background(look.Them)).Children(func() {
				ui.Box().Style(s.Width(s.Percent(charts.BarAt(float64(c.Mine), topVal))), s.MinWidth(3), s.Height(10), s.Radius(3), s.Background(look.Me))
			})
			ui.Text(say.Commas(float64(c.Mine))+locales.UnitMsgsAxis()).Style(s.Width(numW), s.NoShrink(true), s.TextAlign(s.End), s.FontSize(13), s.FontFeatures("tnum"), s.TextColor(look.MeText), look.Bold, look.One)
		})
	}
	ui.Row().Style(s.Gap(12), s.Height(18), s.Margin(2, 0, 0, 0), look.Muted, look.Tiny).Children(func() {
		ui.Box().Style(s.Width(leftW), s.NoShrink(true))
		ui.Box().Style(look.Rest, s.Height(18)).Children(func() { charts.RulerMarks(ticks, locales.UnitMsgsAxis()) })
		ui.Box().Style(s.Width(numW), s.NoShrink(true))
	})
}

func (v *roomView) talkers() {
	talk := v.card.Talk
	if len(talk) <= 1 {
		return
	}
	textTotal := 0
	for _, t := range talk {
		textTotal += t.N
	}
	c := charts.TopList{
		What:  locales.CardEachSaid(),
		Unit:  locales.UnitMsgsAxis(),
		Top:   parts.TopRows,
		Print: v.print,
	}
	if v.all {
		c.Top = len(talk)
	}
	for i, t := range talk {
		name := v.memberName(t.Name, t.Me)
		id := name
		if !v.mask {
			id = t.Name
		}
		at := i + 1
		if t.Me && v.card.Rank > 0 {
			at = v.card.Rank
		}
		c.Rows = append(c.Rows, charts.TopRow{ID: id, Name: name, V: float64(t.N), Mine: t.Me, At: at})
	}
	var tiedNames []string
	for _, r := range c.Rows {
		if r.V == c.Rows[0].V {
			tiedNames = append(tiedNames, say.Brief(r.Name))
		}
	}
	switch {
	case len(tiedNames) == 2:
		c.Title = locales.CardTiedTwo(tiedNames[0], tiedNames[1], say.Msgs(int(c.Rows[0].V)))
	case len(tiedNames) > 2:
		c.Title = locales.CardTiedMany(len(tiedNames), say.Msgs(int(c.Rows[0].V)))
	default:
		c.Title = locales.CardTopTalker(say.Brief(c.Rows[0].Name),
			strings.TrimSuffix(say.ShareText(c.Rows[0].V/float64(max(1, textTotal))*100), "%"))
	}
	c.Sub = locales.CardSpeakers(v.card.Speakers)
	c.Draw()
}

func (v *roomView) topics() {
	t := v.card.Topics
	if t == nil || t.Total == 0 {
		return
	}
	charts.Section(say.TopicConclusion(t, v.kind()), say.TopicRuleText(t))
	if t.Others.People > 0 {
		ui.Row().Style(s.Justify(s.End), s.Margin(-6, 0, 8, 0)).Children(func() { charts.Legend(locales.NameYou(), locales.CardKindAvg(v.kind())) })
	}
	if t.Mine.N > 0 && t.Mine.N < tone.MinTopicRank {
		ui.Text(locales.CardFewTopics(tone.MinTopicRank)).Style(look.Muted, s.FontSize(13), s.Margin(0, 0, 8, 0))
	}
	k := charts.GrowIn(v.print)
	otherOpen := -1.0
	if t.Others.People > 0 {
		otherOpen = t.Others.Opens
	}
	ui.Column().Style(s.Padding(10, 0, 12, 0), s.BorderWidth(1, 0, 0, 0), look.Line, s.Gap(6)).Children(func() {
		ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			ui.Text(locales.CardTopicCount()).Style(s.FontWeight(s.Medium))
			ui.Text(locales.CardTopicTotal(say.TimesOf(t.Total))).Style(look.Muted, look.Tiny, s.FontFeatures("tnum"))
		})
		top, ticks := charts.Scale(max(float64(t.Mine.N), otherOpen), math.Inf(1))
		charts.Versus(k, float64(t.Mine.N), otherOpen, top, func(val float64) string { return locales.CardTimes(say.Commas(val)) })
		charts.Ruler(ticks, locales.CardTimesAxis())
	})

	myRate, othRate := -1.0, -1.0
	if t.Mine.N > 0 {
		myRate = t.Mine.Rate()
	}
	if t.Others.N > 0 {
		othRate = t.Others.Rate()
	}
	if myRate >= 0 || othRate >= 0 {
		replyWin := locales.CardReplyWin(t.ReplyMax)
		if t.ReplyMin != t.ReplyMax {
			replyWin = locales.CardReplyWinRange(fmt.Sprint(t.ReplyMin), fmt.Sprint(t.ReplyMax))
		}
		ui.Column().Style(s.Padding(10, 0, 8, 0), s.BorderWidth(1, 0, 0, 0), look.Line, s.Gap(6)).Children(func() {
			ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
				ui.Text(locales.CardAnswered()).Style(s.FontWeight(s.Medium))
				ui.Text(replyWin).Style(look.Muted, look.Tiny)
			})
			charts.Versus(k, myRate, othRate, 100, say.Pct)
			charts.Ruler([]charts.Mark{{At: 0, Text: "0"}, {At: 0.5, Text: "50%"}, {At: 1, Text: "100%"}}, "")
		})
	}
	parts.TopicWait(t, v.print)

	if t.Mine.Answered > 0 || t.Others.Answered > 0 {
		note := ""
		switch {
		case t.Mine.Answered > 0 && t.Others.Answered > 0:
			note = locales.CardRepliesBoth(say.Num(t.Mine.Replies), say.Num(t.Others.Replies))
		case t.Mine.Answered > 0:
			note = locales.CardRepliesMine(say.Num(t.Mine.Replies))
		default:
			note = locales.CardRepliesAll(say.Num(t.Others.Replies))
		}
		ui.Text(note).Style(look.Muted, s.FontSize(13), s.Padding(8, 0, 0, 0), s.BorderWidth(1, 0, 0, 0), look.Line)
	}
}

func (v *roomView) spree() {
	spreeCard(v.card.Spree, v.card.BestDay, v.card.BestDayN, v.card.BestDayMe, v.other())
}

func (v *roomView) words() {
	var hasName func(string) bool
	if v.mask {
		hasName = tone.NewNameFilter(v.card.HiddenNames)
	}
	st := v.a.State.Peek()
	m := v.person.Mate
	ours := filterCardWords(st, m.Ours, hasName)
	oursName := locales.CardRoomOnly(v.kind())
	if len(ours) == 0 && len(m.Both) > 0 {
		var both []string
		for _, b := range m.Both {
			both = append(both, b.Word)
		}
		if ours = filterCardWords(st, both, hasName); len(ours) > 0 {
			oursName = locales.CardAllSay()
		}
	}
	wordsCard(locales.CardRoomWords(v.kind()), []cardWordGroup{
		{oursName, ours, false},
		{locales.CardYouHere(), filterCardWords(st, m.Mine, hasName), true},
		{locales.CardRestHere(), filterCardWords(st, m.Theirs, hasName), false},
	})
}

// roomImage 把群組或 Discord 伺服器畫成直式分享長圖，並裁掉底部多餘背景。
func roomImage(a *app.App, k *app.RoomShot, mask, members, years, all, dark bool) *image.RGBA {
	p, rc := k.Person, k.Card
	const pad = 36
	return RenderFitLongCard(dark, func(compact int) {
		(&roomView{a: a, person: p, card: rc, print: YearW - pad*2, mask: mask, members: members, years: years, compact: compact, ranks: k.Ranks, usual: k.Usual, all: all}).draw()
		kind := "plain"
		if mask {
			kind = "room"
			if rc.Server {
				kind = "server"
			}
		}
		LongCardFooter(locales.CardRoomNote(kind))
	})
}

// ShootRoom 打開群組或 Discord 伺服器分享長圖的預覽。k 是 nil 時預設顯示真名、加上成員各自時段、不加每年熱度圖、底色跟著現在畫面。
func ShootRoom(a *app.App, p *tone.Person, k *app.RoomShot) {
	if k == nil {
		if p == nil {
			return
		}
		rc, err := a.Core.RoomCard(a.State.Peek().Target, p.ID)
		if err != nil {
			a.Err.Set(locales.ServerRecordFail(say.Err(err)))
			return
		}
		st := a.State.Peek()
		var ranks *tone.Ranks
		if !rc.OnlyMe && st.Result != nil {
			if ranks, err = a.Core.Ranks(st.Target, p.ID, st.Result.Since); err != nil {
				a.Err.Set(locales.ServerRecordFail(say.Err(err)))
				return
			}
		}
		var usual tone.Usual
		if st.Result != nil {
			if r := st.Result.Rel[tone.Solo]; r != nil {
				usual = r.Stats.Usual
			}
		}
		k = &app.RoomShot{
			Person: p, Card: rc,
			Ranks: ranks, Usual: usual,
			All:     ui.NewSignal(false),
			Mask:    ui.NewSignal(false),
			Members: ui.NewSignal(true),
			Years:   ui.NewSignal(false),
			Dark:    ui.NewSignal(a.C.Theme().Dark),
			Bmp:     ui.NewSignal[*ui.Bitmap](nil),
		}
	}
	if k.Person == nil {
		return
	}
	a.C.Post(func() {
		k.Img = roomImage(a, k, k.Mask.Peek(), k.Members.Peek(), k.Years.Peek(), k.All.Peek(), k.Dark.Peek())
		k.Bmp.Set(ui.NewBitmap(k.Img))
		a.RoomShot.Set(k)
	})
}

func RoomShotDialog(a *app.App) {
	ui.DialogFor(a.RoomShot, func(k *app.RoomShot, panel ui.Element) {
		previewLabel, kind := locales.CardGroupPreview(), "room"
		if k.Card.Server {
			previewLabel, kind = locales.CardServerPreview(), "server"
		}
		hasMembers := !k.Card.OnlyMe && k.Card.Theirs > 0 && len(k.Card.MemberHours) > 0
		hasYears := len(tone.ComparableYearHours(k.Card.YearHours, tone.MinYearHourMsgs)) >= 2
		LongShotDialog(panel, LongShotDialogOpts{
			PreviewLabel: previewLabel,
			Bmp:          k.Bmp,
			Controls: func() {
				ui.Checkbox(k.Mask, locales.CardMaskNames())
				if hasMembers {
					ui.Checkbox(k.Members, locales.CardAddMembers())
				}
				if hasYears {
					ui.Checkbox(k.Years, locales.CardAddYears())
				}
				ui.Checkbox(k.All, locales.CardAllRows())
				ui.Checkbox(k.Dark, locales.CardDark())
				ui.Watch(func() string {
					return fmt.Sprint(k.Mask.Get(), k.Members.Get(), k.Years.Get(), k.All.Get(), k.Dark.Get())
				}, func(_, _ string) { ShootRoom(a, k.Person, k) })
			},
			Note: func() string {
				if k.Mask.Get() {
					return locales.CardRoomMasked(kind)
				}
				return locales.CardRoomNamed(kind)
			},
			OnClose: func() { a.RoomShot.Set(nil) },
			OnSave:  func() { saveRoom(a, k) },
		})
	})
}

func saveRoom(a *app.App, k *app.RoomShot) {
	name := locales.CardRoomFile(SafeFileName(k.Person.Name))
	if k.Mask.Peek() {
		kind := "room"
		if k.Card.Server {
			kind = "server"
		}
		name = locales.CardRoomFileMasked(kind)
	}
	SaveLongCard(a, k.Img, name, func() { a.RoomShot.Set(nil) })
}
