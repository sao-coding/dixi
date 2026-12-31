package tone

import (
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"dixi/internal/chat"
	"dixi/internal/lang"
)

// StatsVersion 變大時，舊的進度會自動重新計算一次。
// 13：多了寫文章用的段落和寫作基準（Result.Writing），舊的進度沒有這一份，要重算才有。
// 14：Person 多了沒算進文字數的媒體（Media）和系統／自動回覆（System），對象頁才能看得出略過幾則。
// 15：Person 和 Stats 多了說話節奏（Beat、Rhythm），Stats 多了長訊息怎麼寫（Long）。
// 16：Stats 多了群組開話題次數與被接次數（TopicOpens、TopicReplied）。
// 17：Stats 和 Person 多了非文字訊息明細（NonText）、貼圖排行與影片細分。
// 18：Stats 和 Person 多了每一年 24 小時與星期幾傳訊息的分布（YearHours）。
// 19：Person.YearHours 改算全部成員／雙方，並新增 Person.MyYearHours 記錄你本人每年時段分布。
// 20：算詞前移除各平台的 @標註與 Discord 資料包標記，並將被標註過的名字與 Discord 成員暱稱／帳號排除於詞表外。
// 21：敏感的事、地址和可疑的名字也認簡體寫法，舊的要重挑範例。
// 22：寫簡體的人改用簡中那一套規則（習慣、AI 味、情境、用詞），分析結果多記用了哪一包（lang）。
// 23：習慣、情境、講事情的種類改認固定代號，不再認中文名稱。
// 24：簡體的平台句子、進出群組、貼上的長文、另一半暱稱、刪掉的帳號、簡繁寫法不同的名字都認得，舊的要重算。
// 25：Discord 按了「回覆」的照回覆的對象算，不再猜是回前一個人，範例和接話都要重算。
// 26：三份切割（學習／驗證／考試）、挑往來只擋聯絡方式不再看人名和敏感詞、習慣多記兩端判定（ends），範例和習慣都要重算。
const StatsVersion = 26

// Stats 是給人看的分析，只留在本機。Me 和 Others 都是百分比，Others 是每位聊天對象各算一次再平均。
type Stats struct {
	Version int      `json:"version"`
	Total   int      `json:"total"`
	Days    int      `json:"days"` // 有傳訊息的天數
	Len     Compared `json:"len"`  // 一則幾個字：1 到 LenBins-1，最後一格是更長的
	Burst   Compared `json:"burst"`
	Reply   Compared `json:"reply"` // 照 ReplyBins 分
	// 對方問問題時，先用問句回的百分比。
	AskMe, AskOthers float64
	// 多久才回，中位數，秒。
	WaitMe, WaitOthers int
	Week               [7][24]int     `json:"week"` // 星期日是 0
	Months             []Month        `json:"months"`
	Emoji              []Count        `json:"emoji"`
	Laugh              [LaughBins]int `json:"laugh"` // 「哈」連打幾個，最後一格是更多
	Openers            []Phrase       `json:"openers"`
	People             []Person       `json:"people"`
	Records            Records        `json:"records"`
	Change             Change         `json:"change"`
	Pics               []Rate         `json:"pics"`  // 每 100 則有幾則是貼圖、照片這些
	Rooms              int            `json:"rooms"` // 裡面有幾個群組，0 就是全部一對一
	Usual              Usual          `json:"usual"`
	Older              Older          `json:"older"`
	// Rhythm 是說話節奏，[0] 是你跟一個人聊的時候，[1] 是跟你一對一的人各算一次再平均。Friends 是平均了幾個人。
	Rhythm       [2]Rhythm   `json:"rhythm"`
	Friends      int         `json:"friends"`
	Long         Long        `json:"long"`
	TopicOpens   int         `json:"topicOpens,omitempty"`
	TopicReplied int         `json:"topicReplied,omitempty"`
	NonText      MediaStats  `json:"nonText,omitempty"`
	LineOld      bool        `json:"lineOld,omitempty"` // 以前匯入的 LINE 紀錄沒有分出影片
	YearHours    []YearHours `json:"yearHours,omitempty"`
}

const (
	LenBins   = 21
	BurstBins = 5
	LaughBins = 8
)

var ReplyBins = []struct {
	Name string
	Max  int // 秒
}{{"1 分內", 60}, {"5 分內", 300}, {"30 分內", 1800}, {"2 小時內", 7200}, {"更久", 1 << 30}}

type Compared struct {
	Me     []float64 `json:"me"`
	Others []float64 `json:"others"`
}

type Month struct {
	T      int64 `json:"t"` // 那個月的第一天
	Me     int   `json:"me"`
	Others int   `json:"others"`          // 只算一對一，群組是很多人加起來，不能跟你一個人比
	Alone  int   `json:"alone,omitempty"` // Me 裡有幾則是只有你說的話，不能跟 Others 比
}

type Count struct {
	Word string `json:"word"`
	N    int    `json:"n"`
}

// Person 是你對某一個人講話的樣子。
type Person struct {
	ID          string      `json:"id"` // 同 Pair.PartnerID
	Name        string      `json:"name"`
	Source      string      `json:"source"`
	Mine        int         `json:"mine"`
	Theirs      int         `json:"theirs"`
	Media       int         `json:"media,omitempty"`  // 沒算進文字數的貼圖、照片、通話等
	System      int         `json:"system,omitempty"` // 系統通知或自動回覆
	Alone       int         `json:"alone,omitempty"`  // Mine 裡有幾則不知道對方說了什麼，見 Msg.Lone
	Room        bool        `json:"room"`             // 群組或伺服器：「對方」其實是很多人，RoomInfo 才有東西
	Len         float64     `json:"len"`              // 平均一則幾個字，最長的 5% 不算
	Burst       float64     `json:"burst"`            // 連發的百分比
	Emoji       float64     `json:"emoji"`            // 每 100 則
	Wait        int         `json:"wait"`             // 多久才回，中位數，秒；次數太少或是伺服器就是 -1
	Start       float64     `json:"start"`            // 隔很久沒講話之後，由你先開口的百分比；算不準就是 -1
	Mate        Mate        `json:"mate"`
	Beat        Beat        `json:"beat"` // 跟他聊的時候，群組沒有
	Older       Older       `json:"older"`
	Maybe       int         `json:"maybe,omitempty"` // 看起來可能是另一半的第幾名，0 是不像
	NonText     MediaStats  `json:"nonText,omitempty"`
	YearHours   []YearHours `json:"yearHours,omitempty"`
	MyYearHours []YearHours `json:"myYearHours,omitempty"`
	RoomInfo
}

// MyHourSummary 回傳你在這個對象／群組跨所有年份合計的時段與星期幾分布。
func (p Person) MyHourSummary() YearHours { return SumYearHours(p.MyYearHours) }

// Dot 是你說過的一則訊息，另外存一個檔，只在本機的圖上用。
type Dot struct {
	T    int64  `json:"t"`
	Who  int    `json:"w"` // Result.DotNames 的位置。Discord 伺服器是一個頻道一個
	Text string `json:"x"`
}

// tally 累積一個人講話的分布。
type tally struct {
	n, turns, asked, askBack int
	sizes                    []int // 每一則幾個字
	lens                     [LenBins]float64
	burst                    [BurstBins]float64
	reply                    [5]float64
	waits                    []int
	emoji                    int
	media                    [chat.NumPics]int
	stickers                 map[string]int
	all                      int // 包含貼圖和照片
	said                     beatCount
	counting                 bool // 要不要數節奏。每則多看幾眼，只有用得到的才數
}

// 給 AI 參考的 Pics 順序（通話不算）。
var picList = []chat.Pic{chat.Sticker, chat.Photo, chat.Video, chat.Gif, chat.Audio, chat.Link, chat.File}

// add 加進一輪話。prev 是同一段對話的上一輪，room 是很多人一起聊的。
func (t *tally) add(lp *lang.Pack, x turn, prev *turn, room bool) {
	n := 0
	for _, m := range x.msgs {
		if m.Kind == chat.Text || (m.Kind == chat.Media && m.Pic != chat.Call) {
			t.all++
			if m.Kind == chat.Media {
				k := m.Pic
				if int(k) >= chat.NumPics {
					k = chat.NoPic
				}
				t.media[k]++
				if k == chat.Sticker && m.Sticker != "" && t.stickers != nil {
					t.stickers[m.Sticker]++
				}
			}
		}
		if m.Kind != chat.Text {
			continue
		}
		n++
		l := chat.RuneLen(m.Text)
		t.sizes = append(t.sizes, l)
		t.lens[min(max(l, 1), LenBins)-1]++
		if lang.HasEmoji(m.Text) {
			t.emoji++
		}
		if t.counting {
			t.said.add(lp, m.Text)
		}
	}
	t.n += n
	if n > 0 && !x.conv.OnlyMe { // 對方可能在中間說了話，不能當成連發
		t.turns++
		t.burst[min(n, BurstBins)-1]++
	}
	if prev == nil || room || x.conv.OnlyMe { // 群組裡接在誰後面，不一定是在回他
		return
	}
	last := prev.msgs[len(prev.msgs)-1]
	// 自己隔幾分鐘又補一句，不是在回對方
	if prev.me == x.me {
		return
	}
	wait := x.conv.Gap(last.T, x.msgs[0].T)
	t.waits = append(t.waits, wait)
	for i, b := range ReplyBins {
		if wait <= b.Max {
			t.reply[i]++
			break
		}
	}
	if last.Kind == chat.Text && x.msgs[0].Kind == chat.Text && lp.Asks(last.Text) {
		t.asked++
		if lp.Asks(x.msgs[0].Text) {
			t.askBack++
		}
	}
}

func share(xs []float64) []float64 {
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	out := make([]float64, len(xs))
	for i, x := range xs {
		if sum > 0 {
			out[i] = x / sum * 100
		}
	}
	return out
}

// meanLen 是平均一則幾個字。最長的 5% 不算，免得一篇長文就把平均拉高好幾倍。
func meanLen(sizes []int) float64 {
	a := slices.Clone(sizes)
	slices.Sort(a)
	a = a[:len(a)-len(a)/20]
	sum := 0
	for _, n := range a {
		sum += n
	}
	return round1(float64(sum) / float64(max(1, len(a))))
}

const (
	minTimes  = 10 // 回覆或開口至少幾次，才說得出通常是怎樣
	minPerson = 20 // 一個人至少說過幾則，才拿來比
)

// waitOf 是通常多久才回；次數太少就是 -1。
func (t *tally) waitOf() int {
	if len(t.waits) < minTimes {
		return -1
	}
	return quantile(t.waits, .5)
}

// quietBefore 看這個時間之前，跟這個人是不是真的隔很久沒講話。合併過的人要所有帳號一起看。
func quietBefore(cs []*chat.Conv) func(int64) bool {
	if len(cs) < 2 {
		return func(int64) bool { return true }
	}
	var ts []int64
	for _, c := range cs {
		for _, m := range c.Msgs {
			if m.Kind != chat.System {
				ts = append(ts, m.T)
			}
		}
	}
	slices.Sort(ts)
	return func(t int64) bool {
		i, _ := slices.BinarySearch(ts, t)
		return i == 0 || t-ts[i-1] >= sessionGap.Milliseconds()
	}
}

func percent(a, b int) float64 { return round1(float64(a) / float64(max(1, b)) * 100) }

func buildStatsWith(lp *lang.Pack, convs [][]*chat.Conv, names *chat.Names, since int64, mates bool, mx *chat.MentionIndex) (Stats, []Dot, []string, []string) {
	return statsOfWith(lp, convs, names, since, mates, false, mx)
}

// statsOfWith 的 brief 只算字數和連發的分布、開頭、反問、貼圖：做人格時另外量一次用的，不用整份重做。
func statsOfWith(lp *lang.Pack, convs [][]*chat.Conv, names *chat.Names, since int64, mates, brief bool, mx *chat.MentionIndex) (Stats, []Dot, []string, []string) {
	if mx == nil {
		var flat []*chat.Conv
		for _, cs := range convs {
			flat = append(flat, cs...)
		}
		mx = chat.NewMentionIndexWith(flat, nil, nil, nil)
	}
	st := Stats{Version: StatsVersion}
	me := tally{stickers: map[string]int{}}
	each, order, unit := map[string]*tally{}, []string{}, speakers(convs) // 每個跟你聊天的人各算一次
	var dots []Dot
	var dotClean []string
	var who, ids []string
	months, days, emoji := map[string]*Month{}, map[string]bool{}, map[string]int{}
	openers := map[string]*phraseCount{}
	myTurns, theirTurns := 0, 0 // 只數有機會算開頭的，不然比例會偏低
	open := func(x turn, id string) {
		if x.msgs[0].Kind != chat.Text || isTest(x.session) { // 會送給 AI，所以不能碰測試組
			return
		}
		if x.me {
			myTurns++
		} else {
			theirTurns++
		}
		t0 := strings.TrimSpace(mx.Strip(x.conv, &x.msgs[0]))
		r := []rune(PhraseRun.FindString(t0))
		if len(r) == 0 || !strings.HasPrefix(t0, string(r)) {
			return
		}
		w := string(r[:min(2, len(r))])
		if openers[w] == nil {
			openers[w] = &phraseCount{}
		}
		if x.me {
			openers[w].me++
			openers[w].who.add(id)
		} else {
			openers[w].others++
		}
	}
	var vs []voices
	var solo tally       // 你在一對一裡說的
	var friends []*tally // 一對一的對方，每人一份
	var long longTally
	myHours := hourTally{}
	for _, cs := range convs {
		personHours := hourTally{}
		personMyHours := hourTally{}
		allOnlyMe := len(chat.Together(cs)) == 0
		c := cs[0]
		if c.Room() {
			st.Rooms++
			if !brief {
				opens, replied := mineTopics(chat.Together(cs), since)
				st.TopicOpens += opens
				st.TopicReplied += replied
			}
		}
		a, b := tally{counting: !brief}, tally{counting: !brief}
		var mine, theirs, mineClean, theirsClean []string
		alone := 0
		at := map[string]int{} // 伺服器的每個頻道分開記，才說得出是在哪個頻道說的
		spot := func(c *chat.Conv) *chat.Conv {
			if c.Server() {
				return c
			}
			return cs[0]
		}
		room, quiet := c.Room(), func(int64) bool { return false }
		if !room {
			quiet = quietBefore(cs)
		}
		starts, opens := 0, 0
		last, stories := int64(0), 0
		ts := turnsAll(cs)
		for i, x := range ts {
			if x.msgs[0].T < since {
				continue
			}
			var prev *turn
			if i > 0 && ts[i-1].session == x.session {
				prev = &ts[i-1]
			}
			if !x.conv.OnlyMe && (prev == nil || prev.me != x.me) {
				open(x, c.Person)
			}
			if prev == nil && !x.conv.OnlyMe && quiet(x.msgs[0].T) {
				if opens++; x.me {
					starts++
				}
			}
			if x.me {
				a.add(lp, x, prev, room)
				me.add(lp, x, prev, room)
			} else {
				b.add(lp, x, prev, room)
				if k := unit(x.conv, x.who); k != "" {
					if each[k] == nil {
						each[k] = &tally{}
						order = append(order, k)
					}
					each[k].add(lp, x, prev, room)
				}
			}
			if brief {
				continue
			}
			for idxMsg := range x.msgs {
				m := x.msgs[idxMsg]
				if !x.conv.OnlyMe {
					last = max(last, m.T)
				}
				if m.Story(x.conv) {
					stories++
				}
				t := time.UnixMilli(m.T)
				k := t.Format("2006-01")
				if months[k] == nil {
					months[k] = &Month{T: time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.Local).UnixMilli()}
				}
				if m.Pic != chat.Call && (allOnlyMe || !x.conv.OnlyMe) {
					personHours.add(t)
					if m.Me {
						personMyHours.add(t)
					}
				}
				if !m.Me {
					if !room {
						months[k].Others++
					}
					if m.Kind == chat.Text {
						theirs = append(theirs, m.Text)
						theirsClean = append(theirsClean, mx.Strip(x.conv, &m))
					}
					continue
				}
				months[k].Me++
				if x.conv.OnlyMe {
					months[k].Alone++
				}
				days[t.Format("2006-01-02")] = true
				st.Week[t.Weekday()][t.Hour()]++
				if m.Pic != chat.Call {
					myHours.add(t)
				}
				if m.Kind != chat.Text {
					continue
				}
				idx, ok := at[spot(x.conv).ID]
				if !ok {
					idx = len(who)
					at[spot(x.conv).ID] = idx
					who, ids = append(who, placeName(spot(x.conv))), append(ids, c.Person)
				}
				if x.conv.OnlyMe {
					alone++
				}
				clean := mx.Strip(x.conv, &m)
				if room || !x.conv.OnlyMe { // 跟一個人比像不像，只能用兩邊都有的
					mine = append(mine, m.Text)
					mineClean = append(mineClean, clean)
				}
				text := []rune(m.Text)
				if len(text) > st.Records.Longest.N {
					st.Records.Longest = Record{len(text), m.T, m.T, idx}
				}
				if len(text) > 1000 { // 貼上來的長文，點開才看全部
					text = append(text[:1000:1000], '…')
					clean = string([]rune(clean)[:min(len([]rune(clean)), 1000)])
				}
				dots = append(dots, Dot{m.T, idx, string(text)})
				dotClean = append(dotClean, clean)
				long.add(lp, m.Text)
				lang.Emojis(m.Text, func(e string) { emoji[e]++ })
				for _, h := range lp.LaughRun.FindAllString(lp.NotLaugh.ReplaceAllString(m.Text, ""), -1) {
					st.Laugh[min(chat.RuneLen(h), LaughBins)-1]++
				}
			}
		}
		if brief {
			continue
		}
		if !room {
			solo.merge(&a)
		}
		for _, x := range ts {
			if idx, ok := at[spot(x.conv).ID]; ok && x.me && !x.conv.OnlyMe && x.msgs[0].T >= since && len(x.msgs) > st.Records.Burst.N {
				st.Records.Burst = Record{len(x.msgs), x.msgs[0].T, x.msgs[len(x.msgs)-1].T, idx}
			}
		}
		if a.n >= minPerson || room && a.n > 0 { // 群組很容易潛水，講過話就列出來
			if mates && (!room || len(mine) >= minMate && len(theirs) >= minMate) {
				vs = append(vs, newVoices(mine, theirs, mineClean, theirsClean))
			} else {
				vs = append(vs, voices{mine: mine})
			}
			p := Person{ID: c.Person, Name: c.Name, Source: c.Source, Room: room, Mine: a.n, Theirs: b.n, Alone: alone,
				Len: meanLen(a.sizes), Burst: percent(a.turns-int(a.burst[0]), a.turns), Emoji: percent(a.emoji, a.n),
				Wait: a.waitOf(), Start: -1, Mate: Mate{TheirLen: meanLen(b.sizes), TheirWait: b.waitOf(), TheirBurst: percent(b.turns-int(b.burst[0]), b.turns), Last: last, Stories: stories},
				NonText: buildPersonMedia(&a, &b, c.OnlyMe), YearHours: personHours.sorted(), MyYearHours: personMyHours.sorted()}
			if room { // 很多人一起聊，誰先開口、多久才回都不是兩個人之間的事
				p.Wait, p.Mate.TheirWait = -1, -1
			} else {
				p.Beat, p.Mate.TheirBeat = a.beat(), b.beat()
				if b.n >= minPerson {
					friends = append(friends, &b)
				}
			}
			if !room && opens >= minTimes {
				p.Start = percent(starts, opens)
			}
			st.People = append(st.People, p)
		}
	}
	var others []*tally
	for _, k := range order {
		if each[k].n >= minPerson {
			others = append(others, each[k])
		}
	}
	avg := func(get func(*tally) []float64) []float64 {
		var sum []float64
		n := 0.0
		for _, o := range others {
			xs := get(o)
			if !slices.ContainsFunc(xs, func(x float64) bool { return x > 0 }) { // 只在群組裡聊的人沒有回覆時間
				continue
			}
			n++
			for j, v := range share(xs) {
				if j == len(sum) {
					sum = append(sum, 0)
				}
				sum[j] += v
			}
		}
		for j := range sum {
			sum[j] /= n
		}
		return sum
	}
	compare := func(get func(*tally) []float64) Compared {
		c := Compared{share(get(&me)), avg(get)}
		if c.Others == nil {
			c.Others = make([]float64, len(c.Me))
		}
		for i := range c.Me {
			c.Me[i], c.Others[i] = round1(c.Me[i]), round1(c.Others[i])
		}
		return c
	}
	st.Total, st.Days = me.n, len(days)
	st.Rhythm, st.Friends, st.Long = [2]Rhythm{solo.rhythm(), average(friends)}, len(friends), long.done()
	st.Usual = Usual{me.n, meanLen(me.sizes), percent(me.turns-int(me.burst[0]), me.turns), percent(me.emoji, me.n)}
	st.Len = compare(func(t *tally) []float64 { return t.lens[:] })
	st.Burst = compare(func(t *tally) []float64 { return t.burst[:] })
	st.Reply = compare(func(t *tally) []float64 { return t.reply[:] })
	st.AskMe, st.WaitMe = percent(me.askBack, me.asked), quantile(me.waits, .5)
	var waits []int
	asked, back := 0, 0
	for _, o := range others {
		if len(o.waits) > 0 {
			waits = append(waits, quantile(o.waits, .5))
		}
		asked, back = asked+o.asked, back+o.askBack
	}
	st.WaitOthers, st.AskOthers = quantile(waits, .5), percent(back, asked)
	for _, k := range picList {
		r := Rate{ID: picID(k), Name: PicName(k), Me: round1(float64(me.media[k]) / float64(max(1, me.all)) * 100)}
		for _, o := range others {
			r.Others += float64(o.media[k]) / float64(max(1, o.all)) * 100 / float64(len(others))
		}
		if r.Others = round1(r.Others); r.Me > 0 || r.Others > 0 {
			st.Pics = append(st.Pics, r)
		}
	}
	st.NonText = buildMediaStats(&me, others, me.stickers)
	st.YearHours = myHours.sorted()

	if brief {
		st.Openers = openersOf(openers, names, len(convs), myTurns, theirTurns)
		return st, nil, nil, nil
	}
	for _, m := range months {
		st.Months = append(st.Months, *m)
	}
	sort.Slice(st.Months, func(a, b int) bool { return st.Months[a].T < st.Months[b].T })
	for w, n := range emoji {
		st.Emoji = append(st.Emoji, Count{w, n})
	}
	sort.Slice(st.Emoji, func(a, b int) bool {
		if x, y := st.Emoji[a], st.Emoji[b]; x.N != y.N {
			return x.N > y.N
		} else {
			return x.Word < y.Word
		}
	})
	st.Emoji = st.Emoji[:min(len(st.Emoji), 8)]
	st.Openers = openersOf(openers, names, len(convs), myTurns, theirTurns)
	var side sync.WaitGroup // 跟下面的幾項互不相干，一起跑
	if mates {
		side.Go(func() {
			matesOf(lp, vs, st.People, names)
			sort.SliceStable(st.People, func(a, b int) bool { return st.People[a].Mine > st.People[b].Mine })
		})
	} else {
		sort.SliceStable(st.People, func(a, b int) bool { return st.People[a].Mine > st.People[b].Mine })
	}
	orderIdx := make([]int, len(dots))
	for i := range orderIdx {
		orderIdx[i] = i
	}
	slices.SortFunc(orderIdx, func(a, b int) int { return int(min(max(dots[a].T-dots[b].T, -1), 1)) })
	sortedDots := make([]Dot, len(dots))
	sortedClean := make([]string, len(dots))
	for i, k := range orderIdx {
		sortedDots[i] = dots[k]
		sortedClean[i] = dotClean[k]
	}
	dots = sortedDots
	dayRecords(dots, &st.Records)
	whole, first := slices.Clone(dots), map[string]int{} // 看有幾個對象聽過一個詞時，整個伺服器算一個
	for i := range whole {
		id := ids[whole[i].Who]
		if _, ok := first[id]; !ok {
			first[id] = whole[i].Who
		}
		whole[i].Who = first[id]
	}
	st.Change = changeOf(lp, whole, sortedClean, names)
	side.Wait()
	return st, dots, who, ids
}

// openersOf 挑出回話時常用的開頭。
func openersOf(openers map[string]*phraseCount, names *chat.Names, people, myTurns, theirTurns int) []Phrase {
	var st Stats
	for w, c := range openers {
		if c.who.n >= min(3, people) && c.me >= 5 && !names.Private(w) {
			st.Openers = append(st.Openers, Phrase{w, percent(c.me, myTurns), percent(c.others, theirTurns)})
		}
	}
	sort.Slice(st.Openers, func(a, b int) bool {
		if x, y := st.Openers[a], st.Openers[b]; x.Me != y.Me {
			return x.Me > y.Me
		} else {
			return x.Word < y.Word
		}
	})
	st.Openers = st.Openers[:min(len(st.Openers), 8)]
	return st.Openers
}

// Gap 是同一批題目裡，你和 AI 的回覆差多少。
type Gap struct {
	ID      string
	Name    string
	Me, AI  float64
	Percent bool // 是每 100 則幾則，不是平均數
}

// Off 是差距有多明顯，1 以上值得改。
func (g Gap) Off() float64 {
	d := g.Me - g.AI
	if d < 0 {
		d = -d
	}
	if g.Percent {
		return d / 12
	}
	return d / max(1, g.Me*0.3)
}

// Distance 是整體差多少，越小越像。單一項目差太多時封頂，免得一項蓋過全部。
func Distance(gs []Gap) (sum float64) {
	for _, g := range gs {
		sum += min(g.Off(), 3)
	}
	return round1(sum)
}

// Compare 用同一套算法量你和 AI 的回覆。差最多的排前面。id 是 Result.Lang。
func Compare(mine, ai [][]string, id string) []Gap {
	rows := lang.Get(id).Compare
	measure := func(rs [][]string) (length, count float64, hits []float64) {
		n, chars := 0, 0
		hits = make([]float64, len(rows))
		for _, r := range rs {
			for _, m := range r {
				m = chat.NoCodes(m)
				n++
				chars += chat.RuneLen(m)
				for i, x := range rows {
					if x.Hit(m) {
						hits[i]++
					}
				}
			}
		}
		for i := range hits {
			hits[i] = round1(hits[i] / float64(max(1, n)) * 100)
		}
		return round1(float64(chars) / float64(max(1, n))), round1(float64(n) / float64(max(1, len(rs)))), hits
	}
	l1, c1, h1 := measure(mine)
	l2, c2, h2 := measure(ai)
	out := []Gap{{lang.Len, lang.Name(lang.Len), l1, l2, false}, {lang.Burst, lang.Name(lang.Burst), c1, c2, false}}
	for i, r := range rows {
		if h1[i] > 0 || h2[i] > 0 {
			out = append(out, Gap{r.ID, r.Name, h1[i], h2[i], true})
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Off() > out[b].Off() })
	return out
}
