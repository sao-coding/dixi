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
	"dixi/gui/parts"
	"dixi/gui/say"
	"dixi/internal/chat"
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
		return parts.CellChars(p.Len)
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
	if p.Mine >= parts.MinCompare && usual.N >= parts.MinCompare {
		ratio := math.Log(max(p.Len, 0.1)/max(usual.Len, 0.1)) / math.Log(1.25)
		switch {
		case ratio >= 1:
			return locales.RoomLonger(who, than)
		case ratio <= -1:
			return locales.RoomShorter(who, than)
		case say.WithThem(p) < parts.MinCompare:
		case p.Burst-usual.Burst >= 10:
			return locales.RoomMoreBurst(who, than)
		case usual.Burst-p.Burst >= 10:
			return locales.RoomLessBurst(who, than)
		}
	}
	return locales.RoomShareOf(who, strings.TrimSuffix(say.ShareText(p.Share()), "%"))
}

// 兩邊都至少幾則才比，跟 tone 一樣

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
		parts.RoomDiffs(p, usual, parts.Solo, 0)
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

// drop 是整個群組都不算。
func drop(a *app.App, w store.Person) {
	a.Tag(w.ID, chat.Private)
	a.Say(locales.RoomDropped(w.Name))
}
