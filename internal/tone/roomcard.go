package tone

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"dixi/internal/chat"
)

// RoomCard 是群組或 Discord 伺服器分享長圖需要的全部紀錄統計（不受分析年數限制，關掉的頻道不算）。
type RoomCard struct {
	Server      bool
	OnlyMe      bool
	Members     int
	Speakers    int
	Rank        int
	First, Last int64
	Days        int
	Mine        int
	Theirs      int
	MineMonths  []int
	TheirMonths []int
	MineHours   [24]int
	TheirHours  [24]int
	MineWeek    [7]int
	YearHours   []YearHours
	MemberHours []MemberHours
	Spree       *Spree
	BestDay     int64
	BestDayN    int
	BestDayMe   int
	Talk        []Talker
	Topics      *Topics
	Channels    []Channel
	HiddenNames []string // 遮名字時要一併過濾的群組／伺服器／頻道／成員名稱
}

// MemberHours 是一位群組成員跨所有年份合計的 24 小時訊息分布。
type MemberHours struct {
	Name  string
	N     int
	Hours [24]int
	Me    bool
}

// MineSummary 回傳你在這個群組／伺服器跨所有年份合計的 24 小時與星期幾分布。
func (r RoomCard) MineSummary() YearHours {
	return YearHours{N: r.Mine, Hours: r.MineHours, Week: r.MineWeek}
}

// RoomCardOf 算出群組或 Discord 伺服器分享長圖所需的時間、成員排行、開話題與頻道統計。
func RoomCardOf(lib *chat.Library, room string) RoomCard {
	var all []*chat.Conv
	hidden := map[string]bool{}
	addHidden := func(s string) {
		if s = strings.TrimSpace(s); s != "" {
			hidden[s] = true
		}
	}
	for _, c := range lib.Convs {
		if c.Person == room && c.Room() && !c.Aside {
			addHidden(c.Name)
			addHidden(c.Title)
			addHidden(c.Channel)
			addHidden(c.Folder)
			if !c.Off {
				all = append(all, c)
			}
		}
	}
	if len(all) == 0 {
		return RoomCard{}
	}

	var out RoomCard
	out.Server = slices.ContainsFunc(all, func(c *chat.Conv) bool { return c.Server() })
	whole := chat.Together(all)
	if len(whole) == 0 {
		out.OnlyMe = true
		whole = all
	}

	var refs []saidAt
	for _, c := range whole {
		for i := range c.Msgs {
			m := &c.Msgs[i]
			if chatted(m) {
				refs = append(refs, saidAt{t: m.T, me: m.Me})
			}
		}
	}
	if len(refs) == 0 {
		return RoomCard{}
	}
	slices.SortFunc(refs, func(a, b saidAt) int { return cmp.Compare(a.t, b.t) })
	out.First, out.Last = refs[0].t, refs[len(refs)-1].t
	if !out.OnlyMe {
		out.Spree = longestSpree(refs)
	}

	start := time.UnixMilli(out.First)
	type dayCount struct{ n, me int }
	days := map[int64]*dayCount{}
	yt := hourTally{}
	var lastDay time.Time
	for _, s := range refs {
		t := time.UnixMilli(s.t)
		yt.add(t)
		k := (t.Year()-start.Year())*12 + int(t.Month()-start.Month())
		for len(out.MineMonths) <= k {
			out.MineMonths = append(out.MineMonths, 0)
			out.TheirMonths = append(out.TheirMonths, 0)
		}
		if s.me {
			out.Mine++
			out.MineMonths[k]++
			out.MineHours[t.Hour()]++
			out.MineWeek[t.Weekday()]++
		} else {
			out.Theirs++
			out.TheirMonths[k]++
			out.TheirHours[t.Hour()]++
		}
		d := dayOf(s.t)
		if !d.Equal(lastDay) {
			lastDay = d
			out.Days++
		}
		dm := d.UnixMilli()
		dc := days[dm]
		if dc == nil {
			dc = &dayCount{}
			days[dm] = dc
		}
		dc.n++
		if s.me {
			dc.me++
		}
	}
	out.YearHours = yt.sorted()
	for d, dc := range days {
		if dc.n > out.BestDayN || dc.n == out.BestDayN && (out.BestDay == 0 || d < out.BestDay) {
			out.BestDay, out.BestDayN, out.BestDayMe = d, dc.n, dc.me
		}
	}

	who := map[string]int{}
	mHours := map[string][24]int{}
	mTotal := map[string]int{}
	names, named := map[string]string{}, map[string]int64{}
	for _, c := range whole {
		for i := range c.Msgs {
			m := &c.Msgs[i]
			if chatted(m) {
				if k := roomSpeakerKey(c, *m); k != "" {
					h := mHours[k]
					h[time.UnixMilli(m.T).Hour()]++
					mHours[k] = h
					mTotal[k]++
				}
			}
			if m.Kind != chat.Text {
				continue
			}
			k := roomSpeakerKey(c, *m)
			if k == "" {
				continue
			}
			who[k]++
			if k != myself && m.T >= named[k] {
				named[k], names[k] = m.T, c.Nick(m.Who)
			}
		}
	}
	same := map[string]int{}
	for _, v := range names {
		same[v]++
	}
	person := func(k string, n int) Talker {
		if k == myself {
			return Talker{Name: "你", N: n, Me: true}
		}
		name := names[k]
		if same[name] > 1 && name != k {
			name += "（" + k + "）"
		}
		return Talker{Name: name, N: n}
	}
	if !out.OnlyMe {
		out.Speakers = len(who)
		ranked := chat.ByCount(who)
		for idx, k := range ranked {
			t := person(k, who[k])
			if t.Me {
				out.Rank = idx + 1
			}
			if len(out.Talk) < maxTalk || t.Me {
				out.Talk = append(out.Talk, t)
			}
		}
		for _, k := range chat.ByCount(mTotal) {
			if who[k] == 0 {
				ranked = append(ranked, k)
			}
		}
		if mTotal[myself] > 0 {
			out.MemberHours = append(out.MemberHours, MemberHours{Name: "你", N: mTotal[myself], Hours: mHours[myself], Me: true})
		}
		for _, k := range ranked {
			if k == myself || mTotal[k] == 0 {
				continue
			}
			if len(out.MemberHours) >= 6 {
				break
			}
			out.MemberHours = append(out.MemberHours, MemberHours{Name: person(k, who[k]).Name, N: mTotal[k], Hours: mHours[k]})
		}
		out.Topics = topicsOf(whole, 0, roomSpeakerKey, person)
	}

	members := map[string]bool{}
	for k, c := range all {
		addHidden(c.Name)
		addHidden(c.Title)
		addHidden(c.Channel)
		addHidden(c.Folder)
		for _, p := range c.People {
			addHidden(p)
			if p == lib.Me[c.Source] {
				members[myself] = true
			} else {
				members[p] = true
			}
		}
		if !c.Server() {
			continue
		}
		ch := Channel{ID: c.ID, Name: c.Channel, Folder: c.Folder, Type: c.Type, Lost: c.Channel == ""}
		if ch.Lost {
			ch.Name = fmt.Sprintf("頻道 %d", k+1)
		}
		for i := range c.Msgs {
			m := &c.Msgs[i]
			if m.Kind != chat.Text {
				continue
			}
			if ch.All++; m.Me {
				ch.Mine++
				if c.OnlyMe {
					ch.Alone++
				}
			}
		}
		if ch.Mine == 0 {
			continue
		}
		if i := slices.IndexFunc(out.Channels, func(x Channel) bool { return x.ID == ch.ID }); i >= 0 {
			x := &out.Channels[i]
			x.Mine, x.All, x.Alone = x.Mine+ch.Mine, x.All+ch.All, x.Alone+ch.Alone
		} else {
			out.Channels = append(out.Channels, ch)
		}
	}
	slices.SortStableFunc(out.Channels, func(a, b Channel) int {
		return cmp.Or(cmp.Compare(b.Mine, a.Mine), cmp.Compare(b.All, a.All))
	})
	for _, v := range names {
		addHidden(v)
	}
	for k := range hidden {
		out.HiddenNames = append(out.HiddenNames, k)
	}
	slices.Sort(out.HiddenNames)
	out.Members = max(len(members), out.Speakers)
	return out
}

// NewNameFilter 建立可重用的名稱比對函式，避免對每個詞重複建立索引。
func NewNameFilter(targets []string) func(string) bool {
	n := chat.NewNames()
	for _, t := range targets {
		if strings.TrimSpace(t) != "" {
			n.Add(t)
		}
	}
	return n.In
}
