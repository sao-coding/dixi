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

// ---------- 群組：IG、Messenger 的群組和 Discord 的多人私訊。伺服器在 server.go ----------

// InRooms 是你說過話的群組有幾個，和你總共說了幾則。
func InRooms(st *tone.Stats) (n, mine int) {
	for _, p := range st.People {
		if p.Room && p.Mine > 0 {
			n++
			mine += p.Mine
		}
	}
	return n, mine
}

// KindName 是上面那排篩選的名稱，關係後面寫有幾個。
func KindName(k string, x *tone.Slice) string {
	rooms := x.Stats.Rooms
	switch {
	case k == tone.Solo:
		return locales.NameSolo()
	case k == tone.Rooms:
		return locales.NameGroup()
	case rooms == 0:
		return locales.RoomPeople(say.RelationName(k), fmt.Sprint(x.People))
	case rooms == x.People:
		return locales.RoomGroups(say.RelationName(k), fmt.Sprint(rooms))
	}
	return locales.RoomBoth(say.RelationName(k), fmt.Sprint(x.People-rooms), fmt.Sprint(rooms))
}

// KindPicker 選只看哪一種。放得下就並排，放不下換成下拉選單，不要擠到折行。
func KindPicker(a *app.App, at *ui.Signal[int], names []string) {
	need := float32(0)
	for _, n := range names {
		need += 30
		for _, c := range n {
			if need += 8; c > 0x2000 {
				need += 6
			}
		}
	}
	fits := func() bool { return min(a.C.Size().Get().Width-276, 980)-64-216 >= need }
	ui.Show(fits, func() {
		look.Pills(at, locales.RoomFilter(), names)
	}, func() {
		pick := ui.NewSignal(names[at.Peek()])
		ui.Watch(pick.Get, func(now, _ string) { at.Set(max(0, slices.Index(names, now))) })
		ui.Text(locales.RoomOnly()).Style(look.Muted, s.FontSize(13))
		ui.Select(pick, names).Label(locales.RoomFilter()).Style(s.Width(168), s.MinWidth(0), s.Height(32), s.FontSize(13))
	})
}

// RoomRanks 是你在哪幾個群組話最多。
func RoomRanks(r *tone.Result) {
	var rs []charts.Rank
	for _, p := range r.Stats.People {
		if p.Room && p.Mine > 0 {
			rs = append(rs, charts.Rank{Name: p.Name, Me: float64(p.Mine)})
		}
	}
	charts.Section(locales.RoomMostTalk(), locales.RoomMostTalkWhat())
	charts.Ranks(locales.RoomRankWhat(), locales.NameYou(), "", "", rs[:min(len(rs), 6)])
}

// ---------- 群組的表格 ----------

// name 和 what 用到才取字，換語言才會跟著換。
type personCol struct {
	name, what func() string
	get        func(tone.Person) float64
	show       func(tone.Person) string
}

const fewWords = 20 // 不到這麼多則，平均字數沒有意思

var roomCols = []personCol{
	{locales.PeopleColRoomMine, locales.PeopleColRoomMineWhat, func(p tone.Person) float64 { return float64(p.Mine) }, func(p tone.Person) string { return cellMsgs(p.Mine) }},
	{locales.PeopleColShare, locales.PeopleColShareWhat, func(p tone.Person) float64 {
		if say.WithThem(&p) == 0 {
			return -1
		}
		return p.Share()
	}, func(p tone.Person) string {
		if say.WithThem(&p) == 0 {
			return "—"
		}
		return say.ShareText(p.Share())
	}},
	{locales.PeopleColRank, locales.PeopleColRankWhat, func(p tone.Person) float64 {
		if p.Rank == 0 {
			return -1e9
		}
		return -float64(p.Rank)
	}, func(p tone.Person) string {
		if p.Rank == 0 {
			return "—"
		}
		return locales.PeopleRankAt(fmt.Sprint(p.Rank))
	}},
	{locales.PeopleColMembers, locales.PeopleColMembersWhat, func(p tone.Person) float64 {
		if p.OnlyMe() {
			return -1
		}
		return float64(p.Members)
	}, func(p tone.Person) string {
		if p.OnlyMe() {
			return "—"
		}
		return say.Headcount(p.Members)
	}},
	{locales.PeopleColLen, locales.PeopleColLenWhat, func(p tone.Person) float64 {
		if p.Mine < fewWords {
			return -1
		}
		return p.Len
	}, func(p tone.Person) string {
		if p.Mine < fewWords {
			return "—"
		}
		return cellChars(p.Len)
	}},
}

// roomKind 是名稱下面那行小字。
func roomKind(p *tone.Person) string {
	switch {
	case p.Source == chat.DiscordSource:
		return locales.RoomDiscordGroup()
	}
	return say.SourceName(p.Source)
}

// olderPeople 說明為什麼有些人不在表格裡。
func olderPeople(a *app.App) {
	old := func() tone.Older {
		if r := a.State.Get().Result; r != nil {
			return r.Stats.Older
		}
		return tone.Older{}
	}
	ui.DynamicOn(old, func(o tone.Older) {
		if o.People > 0 {
			olderRow(a, locales.RoomOlderPeople(o.People, sinceText(a)))
		}
	})
}

// olderLine 是一個對象更早還有幾則沒算。
func olderLine(a *app.App, o tone.Older) {
	if o.All <= 0 {
		return
	}
	text := locales.RoomOlder(say.MsgsRound(o.All), sinceText(a))
	if o.Mine > 0 {
		text = locales.RoomOlderMine(say.MsgsRound(o.All), say.MsgsRound(o.Mine), sinceText(a))
	}
	olderRow(a, text)
}

func sinceText(a *app.App) string {
	return say.Dated(time.UnixMilli(a.State.Peek().Result.Since), "2006年1月", "Jan 2006")
}

func olderRow(a *app.App, text string) {
	ui.Row().Style(s.Padding(10, 12, 10, 16), s.Gap(12), s.Align(s.Center), s.Radius(10), s.Background(look.Side), s.NoShrink(true)).Children(func() {
		look.Icon("history", 16).Style(look.Muted)
		ui.Text(text).Style(look.Rest, s.FontSize(13), s.LineHeight(1.5))
		look.Act(s.Of(look.Plain, s.Height(30), s.FontSize(13)), locales.RoomSeeAll(), "").Disabled(a.Calc.Get).OnClick(func() { a.Years(tone.AllYears) })
	})
}

// ---------- 點開一個群組 ----------

// 跟什麼時候的你比：平常一對一，或在其他頻道。
const (
	usualSelf = "usual"
	elseSelf  = "elsewhere"
)

// roomLine 用一句話講完你在這個群組的樣子。than 是 usualSelf 或 elseSelf。
func roomLine(p *tone.Person, usual tone.Usual, than string) string {
	if p.Mine == 0 {
		return locales.RoomOffAll()
	}
	if p.Rank == 0 { // 只有你說的話，沒得排
		return aloneLine(p)
	}
	who := locales.RoomTop()
	if n, _ := tied(p); n > 1 && say.WithThem(p) == p.Talk[0].N {
		who = locales.RoomTied()
	} else if p.Rank > 1 {
		who = locales.RoomNth(fmt.Sprint(p.Rank))
	}
	if p.Speakers > 1 {
		who = locales.RoomOfPeople(say.Headcount(p.Speakers), who)
	}
	if p.Mine >= minCompare && usual.N >= minCompare {
		ratio := math.Log(max(p.Len, 0.1)/max(usual.Len, 0.1)) / math.Log(1.25)
		switch {
		case ratio >= 1:
			return locales.RoomLonger(who, than)
		case ratio <= -1:
			return locales.RoomShorter(who, than)
		case say.WithThem(p) < minCompare:
		case p.Burst-usual.Burst >= 10:
			return locales.RoomMoreBurst(who, than)
		case usual.Burst-p.Burst >= 10:
			return locales.RoomLessBurst(who, than)
		}
	}
	return locales.RoomShareOf(who, strings.TrimSuffix(say.ShareText(p.Share()), "%"))
}

const minCompare = 50 // 兩邊都至少幾則才比，跟 tone 一樣

func roomBody(a *app.App, p *tone.Person, past *ui.Signal[*app.Past]) {
	var usual tone.Usual
	if x := a.State.Peek().Result.Rel[tone.Solo]; x != nil {
		usual = x.Stats.Usual
	}
	ui.Row().Style(s.Gap(16), s.Align(s.Start)).Children(func() {
		ui.Text(roomLine(p, usual, usualSelf)).Style(look.Rest, look.H1, s.LineHeight(1.4))
		if p.Mine > 0 {
			look.Act(look.Small(look.Plain), locales.MateShare(), "").Style(s.Margin(2, 0, 0, 0)).Tooltip(locales.RoomShareTip()).Disabled(func() bool {
				x := past.Get()
				return x == nil || x.Err != ""
			}).OnClick(func() { cards.ShootRoom(a, p, nil) })
		}
	})
	olderLine(a, p.Older)
	alonePart(p)
	if p.Mine > 0 {
		ui.Column().Children(func() { talkers(p) })
		roomRankings(a, past)
		roomDiffs(p, usual, solo1)
		mateHours(a, p)
	}
	mateWords(a, []wordSet{{locales.RoomOurs(), p.Mate.Ours, true}, {locales.RoomMine(), p.Mate.Mine, true}, {locales.RoomTheirs(), p.Mate.Theirs, false}})
}

const fewChannels = 8

// tied 是並列第一的有幾個人，和名字。
func tied(p *tone.Person) (n int, names []string) {
	for _, t := range p.Talk {
		if t.N == p.Talk[0].N {
			n++
			names = append(names, say.Brief(say.MemberName(t.Name, t.Me)))
		}
	}
	return
}

// talkers 是誰話最多。你是橘的，其他人是灰的。
func talkers(p *tone.Person) {
	if len(p.Talk) == 0 {
		return
	}
	c := charts.TopList{What: locales.RoomTalkWhat(), Show: func(v float64) string { return say.Msgs(int(v)) }, Top: 6}
	for i, t := range p.Talk {
		at := i + 1
		if t.Me {
			at = p.Rank
		}
		c.Rows = append(c.Rows, charts.TopRow{ID: t.Name, Name: say.MemberName(t.Name, t.Me), V: float64(t.N), Mine: t.Me, At: at})
	}
	t := p.Talk[0]
	c.Title = locales.RoomTalkTitle(say.YouOr(t.Me), say.Brief(say.MemberName(t.Name, t.Me)), strings.TrimSuffix(say.ShareText(float64(t.N)/float64(max(1, say.WithThem(p)+p.Theirs))*100), "%"))
	if n, names := tied(p); n == 2 {
		c.Title = locales.RoomTalkTwo(names[0], names[1], say.Msgs(t.N))
	} else if n > 2 {
		c.Title = locales.RoomTalkMany(say.Headcount(n), say.Msgs(t.N))
	}
	if n := len(p.Talk); p.Speakers > n {
		c.More = locales.RoomTalkMore(fmt.Sprint(n))
		c.Sub = locales.RoomSpoke(say.Headcount(p.Speakers))
	}
	c.Draw()
}

// meSoft 是平常的你。一樣是你，所以是淡一點的橘色，不是別人的灰色。
var meSoft = s.LightDark(s.Hex(look.LightC["me"]).Alpha(0.38), s.Hex(look.DarkC["meText"]).Alpha(0.42))

// versusWhat 是拿你的什麼時候來比：標題，和圖例上的名稱。用到才取字。
type versusWhat struct {
	title, name, here func() string
	code              string // them 是跟某個人講話
}

var (
	solo1     = versusWhat{locales.RoomVsSolo, locales.RoomUsual, locales.RoomHere, "here"}
	elsewhere = versusWhat{locales.RoomVsElse, locales.RoomElse, locales.RoomHere, "here"}
	withThem  = versusWhat{locales.RoomVsThem, locales.RoomUsual, locales.RoomWithThem, "them"}
)

// roomDiffs 是你在這裡，跟你平常一對一或在其他頻道講話差在哪。
func roomDiffs(p *tone.Person, usual tone.Usual, than versusWhat) {
	if usual.N < minCompare {
		return // 沒有一對一可以比
	}
	ui.Column().Children(func() {
		ui.Row().Style(s.Gap(16), s.Align(s.End), s.Padding(0, 0, 10, 0)).Children(func() {
			ui.Text(than.title()).Style(look.Rest, look.H2)
			if p.Mine >= minCompare {
				ui.Row().Style(s.Gap(16), s.Align(s.Center), look.Muted, look.Tiny).Children(func() {
					for _, x := range []struct {
						name string
						c    s.Color
					}{{than.here(), look.MeText}, {than.name(), meSoft}} {
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(x.c))
							ui.Text(x.name)
						})
					}
				})
			}
		})
		if p.Mine < minCompare {
			look.Para(locales.RoomTooFewHere(than.code, fmt.Sprint(p.Mine), fmt.Sprint(minCompare))).Style(look.Muted)
			return
		}
		row := func(name, what string, here, solo, top float64, ticks []charts.Mark, unit string, show func(float64) string) {
			charts.Metric(name, what, func(k *ui.Animated) {
				charts.Lane(true, show(here), func() { charts.Strip(k, here, top, look.Me) })
				charts.Lane(false, show(solo), func() { charts.Strip(k, solo, top, meSoft) })
				charts.Ruler(ticks, unit)
			})
		}
		top, ticks := charts.Scale(max(p.Len, usual.Len), math.Inf(1))
		row(locales.RoomLenName(), locales.RoomLenWhat(), p.Len, usual.Len, top, ticks, locales.UnitCharsAxis(), cellChars)
		if say.WithThem(p) >= minCompare && usual.Burst > 0 { // 只有你說的話，不知道中間有沒有人插話
			row(locales.RoomBurstName(), locales.RoomBurstWhat(), p.Burst, usual.Burst, 100, []charts.Mark{{At: 0, Text: "0"}, {At: 0.5, Text: "50%"}, {At: 1, Text: "100%"}}, "", say.Pct)
		}
		rows := []tone.Rate{{ID: lang.Emoji, Name: "emoji", Me: p.Emoji, Others: usual.Emoji}}
		for _, d := range p.Mate.Diffs {
			if d.ID != lang.Emoji && len(rows) < 5 {
				rows = append(rows, d)
			}
		}
		most := 0.0
		for _, d := range rows {
			most = max(most, d.Me, d.Others)
		}
		top, ticks = charts.Scale(most, 100)
		for _, d := range rows {
			row(habitTitle(d), locales.RoomPer100(), d.Me, d.Others, top, ticks, locales.UnitMsgsAxis(), barMsgs)
		}
	})
}

// drop 是整個群組都不算。
func drop(a *app.App, w store.Person) {
	a.Tag(w.ID, chat.Private)
	a.Say(locales.RoomDropped(w.Name))
}
