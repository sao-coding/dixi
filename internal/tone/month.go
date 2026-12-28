package tone

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"

	"dixi/internal/chat"
)

// MinMonthHourMsgs 是單月至少這麼多則訊息，才畫進時段分布與跟上個月比較。
// MinMonthEnough 是預設挑選最近一個月時，至少要有這麼多則才當成代表月（剛開始的月初只有幾則就先看上個月）。
const (
	MinMonthHourMsgs = 15
	MinMonthEnough   = 30
	monthSample      = 30
	monthWordSample  = 60
)

// ReviewScope 是年度／月份回顧要看哪一個範圍。三個欄位都空的是「全部」。
type ReviewScope struct {
	Source string // 平台代號（以 InfoOf(src).App 為準，Messenger 加密前後算同一個）
	Person string // 某一個人、群組、或整個 Discord 伺服器
	Thread string // 某一個 Discord 頻道或討論串（搭配 Person）
}

func (s ReviewScope) Empty() bool {
	return s.Source == "" && s.Person == "" && s.Thread == ""
}

func (s ReviewScope) Key() string {
	return s.Source + "|" + s.Person + "|" + s.Thread
}

// ScopeOption 是範圍選單裡可以挑的一個項目。
type ScopeOption struct {
	Scope   ReviewScope
	Kind    string // "source", "solo", "group", "server", "channel"
	Name    string // 顯示名稱；頻道不含伺服器前綴時可看 Sub
	Sub     string // 輔助說明，例如「Discord 伺服器」「一對一 · Instagram」
	Channel string // Discord 頻道名稱（Kind == "channel"）
	Folder  string // Discord 分類
	Type    string // Discord 頻道類型
	Sources []string
	Mine    int
	All     int
}

func scopeConvs(lib *chat.Library, skip map[string]bool, scope ReviewScope) []*chat.Conv {
	cs := yearConvs(lib, skip)
	if scope.Empty() {
		return cs
	}
	var out []*chat.Conv
	for _, c := range cs {
		if scope.Match(c) {
			out = append(out, c)
		}
	}
	return out
}

// Match 判斷一段對話是不是在這個範圍裡面。
func (s ReviewScope) Match(c *chat.Conv) bool {
	if s.Source != "" && platform(c.Source) != s.Source {
		return false
	}
	if s.Person != "" && c.Person != s.Person {
		return false
	}
	if s.Thread != "" && threadOf(c) != s.Thread {
		return false
	}
	return true
}

// ReviewScopes 列出這個資料庫裡所有可選的回顧範圍（平台、一對一、群組、Discord 伺服器與頻道）。
func ReviewScopes(lib *chat.Library, skip map[string]bool) []ScopeOption {
	cs := yearConvs(lib, skip)
	if len(cs) == 0 {
		return nil
	}
	type srcAcc struct {
		mine, all int
	}
	srcMap := map[string]*srcAcc{}
	type personAcc struct {
		kind    string
		name    string
		sources []string
		mine    int
		all     int
		chans   []ScopeOption
	}
	pOrder := []string{}
	pMap := map[string]*personAcc{}

	for _, c := range cs {
		app := platform(c.Source)
		sa := srcMap[app]
		if sa == nil {
			sa = &srcAcc{}
			srcMap[app] = sa
		}
		mine, all := 0, 0
		for i := range c.Msgs {
			if c.Msgs[i].Kind == chat.Text {
				all++
				if c.Msgs[i].Me {
					mine++
				}
			}
		}
		if mine == 0 {
			continue
		}
		sa.mine += mine
		sa.all += all

		pa := pMap[c.Person]
		if pa == nil {
			kind := "solo"
			if c.Server() {
				kind = "server"
			} else if c.Group {
				kind = "group"
			}
			pa = &personAcc{kind: kind, name: c.Name}
			pMap[c.Person] = pa
			pOrder = append(pOrder, c.Person)
		}
		pa.mine += mine
		pa.all += all
		if !slices.Contains(pa.sources, app) {
			pa.sources = append(pa.sources, app)
		}
		if c.Server() {
			chName := c.Channel
			if chName == "" {
				chName = "頻道"
			}
			sub := "頻道"
			if c.Folder != "" {
				sub = c.Folder
			}
			if idx := slices.IndexFunc(pa.chans, func(x ScopeOption) bool { return x.Scope.Thread == threadOf(c) }); idx >= 0 {
				pa.chans[idx].Mine += mine
				pa.chans[idx].All += all
			} else {
				pa.chans = append(pa.chans, ScopeOption{
					Scope:   ReviewScope{Person: c.Person, Thread: threadOf(c)},
					Kind:    "channel",
					Name:    c.Name + " #" + chName,
					Sub:     sub,
					Channel: chName,
					Folder:  c.Folder,
					Type:    c.Type,
					Sources: []string{app},
					Mine:    mine,
					All:     all,
				})
			}
		}
	}

	var out []ScopeOption
	for _, app := range chat.Apps() {
		if sa := srcMap[app.ID]; sa != nil && sa.mine > 0 {
			out = append(out, ScopeOption{
				Scope: ReviewScope{Source: app.ID},
				Kind:  "source",
				Name:  app.Name,
				Sub:   "整個平台",
				Mine:  sa.mine,
				All:   sa.all,
			})
			delete(srcMap, app.ID)
		}
	}
	for _, appID := range slices.Sorted(maps.Keys(srcMap)) {
		if sa := srcMap[appID]; sa.mine > 0 {
			out = append(out, ScopeOption{
				Scope: ReviewScope{Source: appID},
				Kind:  "source",
				Name:  chat.SourceName(appID),
				Sub:   "整個平台",
				Mine:  sa.mine,
				All:   sa.all,
			})
		}
	}

	var people []ScopeOption
	for _, pid := range pOrder {
		pa := pMap[pid]
		if pa.mine == 0 {
			continue
		}
		var srcs []string
		for _, a := range pa.sources {
			srcs = append(srcs, chat.SourceName(a))
		}
		sub := "一對一"
		switch pa.kind {
		case "group":
			sub = "群組"
		case "server":
			sub = "Discord 伺服器"
		}
		if len(srcs) > 0 && pa.kind != "server" {
			sub += " · " + strings.Join(srcs, "、")
		}
		people = append(people, ScopeOption{
			Scope:   ReviewScope{Person: pid},
			Kind:    pa.kind,
			Name:    pa.name,
			Sub:     sub,
			Sources: pa.sources,
			Mine:    pa.mine,
			All:     pa.all,
		})
	}
	slices.SortStableFunc(people, func(a, b ScopeOption) int {
		return cmp.Or(cmp.Compare(b.All, a.All), cmp.Compare(b.Mine, a.Mine), cmp.Compare(a.Name, b.Name))
	})
	for _, p := range people {
		out = append(out, p)
		if p.Kind == "server" {
			pa := pMap[p.Scope.Person]
			slices.SortStableFunc(pa.chans, func(a, b ScopeOption) int {
				return cmp.Or(cmp.Compare(b.Mine, a.Mine), cmp.Compare(b.All, a.All), cmp.Compare(a.Channel, b.Channel))
			})
			out = append(out, pa.chans...)
		}
	}
	return out
}

// YM 把年和月編成 YYYYMM 整數。
func YM(y, m int) int { return y*100 + m }

// SplitYM 把 YYYYMM 拆成年和月。
func SplitYM(ym int) (y, m int) { return ym / 100, ym % 100 }

// MyMonths 回傳指定範圍裡你說過話的所有月份（YYYYMM，新的在前面）與各月則數。
func MyMonths(lib *chat.Library, skip map[string]bool, scope ReviewScope) (yms, counts []int) {
	cs := scopeConvs(lib, skip, scope)
	if len(cs) == 0 {
		return nil, nil
	}
	tally := map[int]int{}
	for _, c := range cs {
		for i := range c.Msgs {
			m := &c.Msgs[i]
			if m.Me && m.Kind == chat.Text {
				t := time.UnixMilli(m.T)
				tally[YM(t.Year(), int(t.Month()))]++
			}
		}
	}
	if len(tally) == 0 {
		return nil, nil
	}
	yms = make([]int, 0, len(tally))
	for ym := range tally {
		yms = append(yms, ym)
	}
	slices.SortFunc(yms, func(a, b int) int { return cmp.Compare(b, a) })
	counts = make([]int, len(yms))
	for i, ym := range yms {
		counts[i] = tally[ym]
	}
	return yms, counts
}

// MyYearsScoped 回傳指定範圍裡你說過話的年份（新的在前面）與各年則數。
func MyYearsScoped(lib *chat.Library, skip map[string]bool, scope ReviewScope) (years, counts []int) {
	if scope.Empty() {
		return MyYears(lib, skip)
	}
	cs := scopeConvs(lib, skip, scope)
	if len(cs) == 0 {
		return nil, nil
	}
	tally := map[int]int{}
	for _, c := range cs {
		for i := range c.Msgs {
			m := &c.Msgs[i]
			if m.Me && m.Kind == chat.Text {
				tally[time.UnixMilli(m.T).Year()]++
			}
		}
	}
	if len(tally) == 0 {
		return nil, nil
	}
	years = make([]int, 0, len(tally))
	for y := range tally {
		years = append(years, y)
	}
	slices.SortFunc(years, func(a, b int) int { return cmp.Compare(b, a) })
	counts = make([]int, len(years))
	for i, y := range years {
		counts[i] = tally[y]
	}
	return years, counts
}

// MonthReview 是一個月的回顧。第幾天從 0 開始，0 是那個星期的 1 號（即 1 日）。
type MonthReview struct {
	Year, Month   int
	PrevYear      int
	PrevMonth     int
	Scope         ReviewScope
	ScopeName     string
	ScopeKind     string // "", "source", "solo", "group", "server", "channel"
	From, To      time.Time
	Short         []Cover
	Mine          int
	InRooms       int
	All           int // 單一對象／群組／頻道時，雙方或全部成員的文字則數
	Days          []int
	Active        int
	Streak        [2]int
	Talks         [][]YearTalk
	People        []YearPerson
	Alone         int
	Rooms         []YearPerson
	Speakers      int       // 單一群組／伺服器／頻道時：這個月說過話的人數
	Rank          int       // 單一群組／伺服器／頻道時：你的話量排第幾
	Talk          []Talker  // 單一群組／伺服器／頻道時：成員發言排行
	Channels      []Channel // 單一 Discord 伺服器時：各頻道發言統計
	Busy          int
	BusyAt        []int64
	Nights        []YearNight
	Latest        int
	Spree         *YearSpree
	Words         []YearWord
	WordsCompared bool // true 表示跟上個月比的新詞；false 表示上個月資料不夠，直接列出這個月常說的詞
	Before        *Before
	Media         YearMedia
	Hours         []YearHours // 最多兩筆：前一個月（若達門檻）與這個月
	HoursYM       []int       // 與 Hours 對應的 YYYYMM
	TopicOpens    int
	TopicReplied  int
	WordsEnough   bool // 見 WordsOK
}

// WordsOK 表示這個月的話夠多，可以顯示用詞卡片。
func (m *MonthReview) WordsOK() bool { return m.WordsEnough }

// ReviewMonth 算出指定年月與範圍的月份回顧。
func ReviewMonth(lib *chat.Library, y, mo int, skip map[string]bool, scope ReviewScope) *MonthReview {
	start := time.Date(y, time.Month(mo), 1, 0, 0, 0, 0, time.Local)
	end := start.AddDate(0, 1, 0)
	prevStart := start.AddDate(0, -1, 0)
	n := end.AddDate(0, 0, -1).Day()
	out := &MonthReview{
		Year:      y,
		Month:     mo,
		PrevYear:  prevStart.Year(),
		PrevMonth: int(prevStart.Month()),
		Scope:     scope,
		Days:      make([]int, n),
		Talks:     make([][]YearTalk, n),
		Busy:      -1,
		Latest:    -1,
	}
	cs := scopeConvs(lib, skip, scope)
	out.ScopeKind, out.ScopeName = describeScope(lib, cs, skip, scope)

	w := collectWindow(cs, prevStart.UnixMilli(), start.UnixMilli(), end.UnixMilli(), prevStart.Year(), y)
	out.Media = w.media
	prevYM, curYM := YM(out.PrevYear, out.PrevMonth), YM(y, mo)
	if w.prevH.N >= MinMonthHourMsgs && w.curH.N >= MinMonthHourMsgs {
		out.Hours = []YearHours{w.prevH, w.curH}
		out.HoursYM = []int{prevYM, curYM}
	} else if w.curH.N >= MinMonthHourMsgs {
		out.Hours = []YearHours{w.curH}
		out.HoursYM = []int{curYM}
	}

	out.Nights, out.Latest = collectNights(w.mine, y, mo)
	mine := w.mine[:w.last]

	bounds := make([]int64, n+1)
	for d := range bounds {
		bounds[d] = time.Date(y, time.Month(mo), 1+d, 0, 0, 0, 0, time.Local).UnixMilli()
	}
	dayOf := func(t int64) int {
		d, ok := slices.BinarySearch(bounds, t)
		if !ok {
			d--
		}
		return min(max(d, 0), n-1)
	}

	out.Mine, out.InRooms, out.Alone, out.Active, out.Busy, out.Streak, out.BusyAt = tallyDays(mine, dayOf, out.Days, out.Talks, nil, nil)
	out.People, out.Rooms, _ = collectPeople(cs, start.UnixMilli(), end.UnixMilli(), dayOf, out.Talks, nil)
	if scope.Person != "" {
		out.All, out.Speakers, out.Rank, out.Talk, out.Channels = collectRoomBreakdown(cs, start.UnixMilli(), end.UnixMilli(), scope)
	}
	out.Spree = collectSpree(cs, start.UnixMilli(), end.UnixMilli())
	out.TopicOpens, out.TopicReplied = mineTopicsRange(cs, start.UnixMilli(), end.UnixMilli())
	out.From, out.To, out.Short, out.Before = coverMonth(lib, cs, scope, prevStart, start, end, w.before, mine)
	out.Words, out.WordsCompared, out.WordsEnough = collectMonthWords(lib, w.before, mine, len(out.People)+len(out.Rooms))
	out.Media.finish(out.Mine)
	return out
}

func describeScope(lib *chat.Library, cs []*chat.Conv, skip map[string]bool, scope ReviewScope) (kind, name string) {
	if scope.Empty() {
		return "", ""
	}
	if scope.Person == "" && scope.Source != "" {
		return "source", chat.SourceName(scope.Source)
	}
	var c *chat.Conv
	if len(cs) > 0 {
		c = cs[0]
	} else if lib != nil {
		for _, x := range yearConvs(lib, skip) {
			if scope.Match(x) {
				c = x
				break
			}
		}
	}
	if c == nil {
		if scope.Source != "" {
			return "source", chat.SourceName(scope.Source)
		}
		return "", ""
	}
	switch {
	case scope.Thread != "" && c.Server():
		if c.Channel != "" {
			return "channel", c.Name + " #" + c.Channel
		}
		return "channel", c.Name
	case c.Server():
		return "server", c.Name
	case c.Group:
		return "group", c.Name
	default:
		return "solo", c.Name
	}
}

type windowData struct {
	mine   []mark
	before []mark
	last   int
	prevH  YearHours
	curH   YearHours
	media  YearMedia
}

func collectWindow(cs []*chat.Conv, prevStartMs, startMs, endMs int64, prevY, curY int) windowData {
	var out windowData
	out.prevH = YearHours{Year: prevY}
	out.curH = YearHours{Year: curY}
	for _, c := range cs {
		a, b := withinRange(c, prevStartMs, endMs+lateEnd*3600e3)
		for i := a; i < b; i++ {
			m := &c.Msgs[i]
			if !m.Me {
				continue
			}
			if chatted(m) && m.T < endMs {
				t := time.UnixMilli(m.T)
				dst := &out.curH
				if m.T < startMs {
					dst = &out.prevH
				}
				dst.N++
				dst.Hours[t.Hour()]++
				dst.Week[t.Weekday()]++
			}
			switch {
			case m.Kind == chat.Text && m.T < startMs:
				out.before = append(out.before, mark{m.T, c, i})
			case m.Kind == chat.Text:
				out.mine = append(out.mine, mark{m.T, c, i})
			case m.Kind == chat.Media && m.T >= startMs && m.T < endMs:
				out.media.add(m)
			}
		}
	}
	slices.SortStableFunc(out.mine, func(a, b mark) int { return cmp.Compare(a.t, b.t) })
	out.last, _ = slices.BinarySearchFunc(out.mine, endMs, func(m mark, t int64) int { return cmp.Compare(m.t, t) })
	return out
}

func tallyDays(mine []mark, dayOfIdx func(int64) int, days []int, talks [][]YearTalk, months *[12]int, monthOf []int) (total, inRooms, alone, active, busy int, streak [2]int, busyAt []int64) {
	busy = -1
	for _, m := range mine {
		d := dayOfIdx(m.t)
		total++
		days[d]++
		if months != nil && monthOf != nil {
			months[monthOf[d]]++
		}
		if m.c.Room() {
			inRooms++
		} else if m.c.OnlyMe {
			alone++
		}
		id := threadOf(m.c)
		if i := slices.IndexFunc(talks[d], func(x YearTalk) bool { return x.ID == id }); i >= 0 {
			talks[d][i].N++
			talks[d][i].End = m.t
		} else {
			talks[d] = append(talks[d], m.talk())
		}
	}
	run := 0
	for d, k := range days {
		slices.SortStableFunc(talks[d], func(a, b YearTalk) int { return cmp.Compare(b.N, a.N) })
		if k == 0 {
			run = 0
			continue
		}
		if active++; busy < 0 || k > days[busy] {
			busy = d
		}
		if run++; run > streak[1]-streak[0]+1 || active == 1 {
			streak = [2]int{d - run + 1, d}
		}
	}
	for _, m := range mine {
		if dayOfIdx(m.t) == busy {
			busyAt = append(busyAt, m.t)
		}
	}
	return total, inRooms, alone, active, busy, streak, busyAt
}

func collectPeople(cs []*chat.Conv, startMs, endMs int64, dayOfIdx func(int64) int, talks [][]YearTalk, monthOf []int) (people, rooms []YearPerson, tops [12]int) {
	at := map[string]*YearPerson{}
	var order []*YearPerson
	for _, c := range cs {
		a, b := withinRange(c, startMs, endMs)
		for i := a; i < b; i++ {
			m := &c.Msgs[i]
			if m.Kind != chat.Text || c.OnlyMe && !c.Room() {
				continue
			}
			p := at[c.Person]
			if p == nil {
				p = &YearPerson{ID: c.Person, Name: c.Name, Room: c.Room()}
				at[c.Person] = p
				order = append(order, p)
			}
			if p.All++; m.Me {
				p.Mine++
			}
			if monthOf != nil {
				p.Months[monthOf[dayOfIdx(m.T)]]++
			}
		}
	}
	best := map[string]int{}
	for _, ts := range talks {
		for _, t := range ts {
			if at[t.Person] != nil && t.N > best[t.Person] {
				best[t.Person] = t.N
				at[t.Person].T, at[t.Person].Start = t.T, t.Start
			}
		}
	}
	for _, p := range order {
		switch {
		case p.Mine == 0:
		case p.Room:
			rooms = append(rooms, *p)
		default:
			people = append(people, *p)
		}
	}
	slices.SortStableFunc(people, func(a, b YearPerson) int { return cmp.Or(cmp.Compare(b.All, a.All), cmp.Compare(a.ID, b.ID)) })
	slices.SortStableFunc(rooms, func(a, b YearPerson) int { return cmp.Or(cmp.Compare(b.Mine, a.Mine), cmp.Compare(a.ID, b.ID)) })
	for k := range tops {
		tops[k] = -1
		for i, p := range people {
			if p.Months[k] >= monthTalk && (tops[k] < 0 || p.Months[k] > people[tops[k]].Months[k]) {
				tops[k] = i
			}
		}
	}
	return people, rooms, tops
}

func collectRoomBreakdown(cs []*chat.Conv, startMs, endMs int64, scope ReviewScope) (all, speakers, rank int, talk []Talker, channels []Channel) {
	if len(cs) == 0 {
		return 0, 0, 0, nil, nil
	}
	who := map[string]int{}
	isRoom := cs[0].Room()
	for k, c := range cs {
		ch := Channel{ID: c.ID, Name: c.Channel, Folder: c.Folder, Type: c.Type, Off: c.Off, Lost: c.Channel == ""}
		if ch.Lost {
			ch.Name = "頻道"
			if len(cs) > 1 {
				ch.Name = "頻道 " + string(rune('A'+k%26))
			}
		}
		a, b := withinRange(c, startMs, endMs)
		for i := a; i < b; i++ {
			m := &c.Msgs[i]
			if m.Kind != chat.Text {
				continue
			}
			all++
			if ch.All++; m.Me {
				ch.Mine++
			}
			if c.OnlyMe {
				ch.Alone++
				continue
			}
			if isRoom {
				if m.Me {
					who[myself]++
				} else if m.Who != "" {
					who[m.Who]++
				}
			}
		}
		if c.Server() && scope.Thread == "" && ch.All > 0 {
			if idx := slices.IndexFunc(channels, func(x Channel) bool { return x.ID == ch.ID }); idx >= 0 {
				x := &channels[idx]
				x.Mine, x.All, x.Alone = x.Mine+ch.Mine, x.All+ch.All, x.Alone+ch.Alone
			} else {
				channels = append(channels, ch)
			}
		}
	}
	slices.SortStableFunc(channels, func(a, b Channel) int {
		return cmp.Or(cmp.Compare(b.Mine, a.Mine), cmp.Compare(b.All, a.All))
	})
	if isRoom && len(who) > 0 {
		var info RoomInfo
		info.rank(who, cs[0])
		speakers, rank, talk = info.Speakers, info.Rank, info.Talk
	}
	return all, speakers, rank, talk, channels
}

func collectSpree(cs []*chat.Conv, from, to int64) *YearSpree {
	run, name, order := map[string][]saidAt{}, map[string]string{}, []string{}
	for _, c := range cs {
		if c.Room() || c.OnlyMe {
			continue
		}
		a, b := withinRange(c, from, to)
		for i := a; i < b; i++ {
			if m := &c.Msgs[i]; chatted(m) {
				if _, ok := run[c.Person]; !ok {
					order, name[c.Person] = append(order, c.Person), c.Name
				}
				run[c.Person] = append(run[c.Person], saidAt{m.T, m.Me})
			}
		}
	}
	var best *YearSpree
	for _, id := range order {
		ms := run[id]
		slices.SortStableFunc(ms, func(a, b saidAt) int { return cmp.Compare(a.t, b.t) })
		if p := longestSpree(ms); p != nil && (best == nil || p.To-p.From > best.To-best.From) {
			best = &YearSpree{Spree: *p, ID: id, Name: name[id]}
		}
	}
	return best
}

// collectNights 找出每個晚上你最後說的一句。month 為 0 時算整年（Day 是 0-indexed YearDay）；不然算該月（Day 是 0-indexed 月內第幾天）。
func collectNights(mine []mark, year, month int) (nights []YearNight, latest int) {
	latest = -1
	up := false
	at := map[int]int{}
	for k, m := range mine {
		t := time.UnixMilli(m.t)
		h, eve := t.Hour(), t
		switch {
		case h >= lateEnd && h < lateStart:
			up = false
			continue
		case h < lateEnd:
			eve = t.AddDate(0, 0, -1)
			if h >= upUntil && !(up && m.t-mine[k-1].t < upGap) {
				up = false
				continue
			}
		}
		up = true
		if eve.Year() != year || (month > 0 && int(eve.Month()) != month) || !m.answered() {
			continue
		}
		dayIdx := eve.YearDay() - 1
		if month > 0 {
			dayIdx = eve.Day() - 1
		}
		x := YearNight{Day: dayIdx, After: (h-lateStart+24)%24*60 + t.Minute(), Talk: m.talk()}
		if i, ok := at[x.Day]; ok {
			nights[i] = x
		} else {
			at[x.Day] = len(nights)
			nights = append(nights, x)
		}
	}
	for i, x := range nights {
		if latest < 0 || x.After > nights[latest].After {
			latest = i
		}
	}
	return nights, latest
}

// coverMonth 看這個月紀錄涵蓋哪幾天，以及能不能公平地跟上個月同一段日子比。
func coverMonth(lib *chat.Library, cs []*chat.Conv, scope ReviewScope, prevStart, start, end time.Time, before, now []mark) (from, to time.Time, short []Cover, cmpBefore *Before) {
	type span struct{ from, to int64 }
	spans := map[string]*span{}
	var all span
	for _, c := range lib.Convs {
		if len(c.Msgs) == 0 || lib.Me[c.Source] == "" {
			continue
		}
		if scope.Source != "" && platform(c.Source) != scope.Source {
			continue
		}
		a, b := c.Msgs[0].T, c.Msgs[len(c.Msgs)-1].T
		s := spans[platform(c.Source)]
		if s == nil {
			s = &span{a, b}
			spans[platform(c.Source)] = s
		}
		s.from, s.to = min(s.from, a), max(s.to, b)
		if scope.Empty() || scope.Source != "" {
			if all.to == 0 || a < all.from {
				all.from = a
			}
			all.to = max(all.to, b)
		}
	}
	if scope.Person != "" {
		// 指定單一對象／群組／伺服器時：非單一匯出的平台用平台總涵蓋日，單一匯出用該對話本身起訖
		for _, c := range cs {
			if len(c.Msgs) == 0 {
				continue
			}
			a, b := c.Msgs[0].T, c.Msgs[len(c.Msgs)-1].T
			if !chat.InfoOf(c.Source).Single {
				if ps := spans[platform(c.Source)]; ps != nil {
					a, b = ps.from, ps.to
				}
			}
			if all.to == 0 || a < all.from {
				all.from = a
			}
			all.to = max(all.to, b)
		}
	}
	from, to = start, end.AddDate(0, 0, -1)
	if all.to > 0 {
		if d := dayOf(all.from); d.After(from) {
			from = d
		}
		if d := dayOf(all.to); d.Before(to) {
			to = d
		}
	}
	if to.Before(from) {
		from, to = start, end.AddDate(0, 0, -1)
	}
	live := map[string]bool{}
	for _, ms := range [][]mark{before, now} {
		for _, m := range ms {
			live[platform(m.c.Source)] = true
		}
	}
	for _, app := range chat.Apps() {
		src := app.ID
		s := spans[src]
		if s == nil || !live[src] || app.Single {
			continue
		}
		if d := dayOf(s.to); d.AddDate(0, 0, 3).Before(to) && !d.Before(start.AddDate(0, -1, 0)) {
			short = append(short, Cover{src, d})
		}
	}

	until := end
	for src := range live {
		s := spans[src]
		if s == nil || chat.InfoOf(src).Single || !dayOf(s.from).AddDate(0, 0, -1).Before(prevStart) {
			return from, to, short, nil
		}
		if d := dayOf(s.to); d.Before(until) && d.AddDate(0, 0, 1).Before(end) {
			until = d
		}
	}
	if until.Before(start.AddDate(0, 0, 7)) {
		return from, to, short, nil
	}
	prevDays := start.AddDate(0, 0, -1).Day()
	then := start
	if !until.Equal(end) {
		d := min(until.Day()-1, prevDays)
		then = time.Date(prevStart.Year(), prevStart.Month(), 1+d, 0, 0, 0, 0, time.Local)
	}
	b := &Before{To: until.AddDate(0, 0, -1)}
	for _, m := range before {
		if m.t < then.UnixMilli() {
			b.Then++
		}
	}
	for _, m := range now {
		if m.t < until.UnixMilli() {
			b.Now++
		}
	}
	if b.Then >= monthSample {
		cmpBefore = b
	}
	return from, to, short, cmpBefore
}

func collectMonthWords(lib *chat.Library, before, now []mark, peopleRoomsCount int) (words []YearWord, compared, ok bool) {
	if len(now) < monthWordSample {
		return nil, false, false
	}
	mx := chat.NewMentionIndex(lib)
	names := lib.WordFilter()
	compared = len(before) >= monthWordSample
	type tally struct {
		n, was   int
		who, day map[string]bool
	}
	all, said := map[string]int{}, map[string]bool{}
	fresh := make([]bool, len(now))
	cleanNow := make([]string, len(now))
	for i, m := range now {
		s := m.c.Msgs[m.i].Text
		if chat.RuneLen(s) >= chat.LongLine {
			k := chat.SameLine(m.c, s)
			if said[k] {
				continue
			}
			said[k] = true
		}
		fresh[i] = true
		clean := mx.Strip(m.c, &m.c.Msgs[m.i])
		cleanNow[i] = clean
		for g := range grams(clean) {
			all[g]++
		}
	}
	least := max(4, len(now)/400)
	if compared {
		least = max(least, (3*len(now)+len(before)-1)/len(before))
	}
	maybe := map[string]*tally{}
	for g, n := range all {
		if n >= least {
			maybe[g] = &tally{n: n, who: map[string]bool{}, day: map[string]bool{}}
		}
	}
	all = nil
	if compared {
		for _, m := range before {
			for g := range grams(mx.Strip(m.c, &m.c.Msgs[m.i])) {
				if x := maybe[g]; x != nil {
					x.was++
				}
			}
		}
		for g, x := range maybe {
			if x.was*len(now)*5 > x.n*len(before) {
				delete(maybe, g)
			}
		}
	}
	for i, m := range now {
		if !fresh[i] {
			continue
		}
		var on string
		for g := range grams(cleanNow[i]) {
			if x := maybe[g]; x != nil {
				if on == "" {
					on = time.UnixMilli(m.t).Format(time.DateOnly)
				}
				x.who[m.c.Person], x.day[on] = true, true
			}
		}
	}
	needWho := max(1, min(2, peopleRoomsCount))
	for _, p := range pickPhrases(langOf(lib), func(add func(string, int, float64, Phrase)) {
		for g, x := range maybe {
			if len(x.who) >= needWho && len(x.day) >= 3 && !names.Private(g) {
				add(g, x.n, float64(x.n), Phrase{Word: g, Me: float64(x.n), Others: float64(x.was)})
			}
		}
	}, 40) {
		if len(words) == 8 || len(words) > 0 && int(p.Me)*10 < words[0].N {
			break
		}
		if slices.ContainsFunc(words, func(w YearWord) bool { return overlap(w.Word, p.Word) || overlap(p.Word, w.Word) }) {
			continue
		}
		words = append(words, YearWord{p.Word, int(p.Me), int(p.Others)})
	}
	return words, compared, true
}
