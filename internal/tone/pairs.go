package tone

import (
	"math/rand/v2"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"dixi/internal/chat"
	"dixi/internal/lang"
)

const (
	sessionGap  = 6 * time.Hour
	turnGap     = 5 * time.Minute
	roomGap     = 5 * time.Minute // 很多人的頻道裡，隔太久就不一定是在回上一個人
	maxTurns    = 8               // 送給 AI 的上文最多幾輪
	maxContext  = 500             // 上文最多幾個字
	linesBefore = 60              // 只在本機顯示的前後文
	linesAfter  = 20
)

// Turn 是同一個人連續發的幾則訊息。
type Turn struct {
	Me   bool     `json:"me"`
	Who  string   `json:"who,omitempty"` // 群組裡是誰說的，只在本機顯示。送出去的只會是甲、乙、丙
	Msgs []string `json:"msgs"`
}

// Pair 是一組「前面聊了什麼 → 我怎麼回」。
type Pair struct {
	ID        string      `json:"id"`
	Partner   string      `json:"partner"` // 對方的名字，只在本機顯示
	PartnerID string      `json:"partnerId"`
	Source    string      `json:"source"`
	T         int64       `json:"t"`
	Situation string      `json:"situation"`
	Relation  string      `json:"relation,omitempty"`
	Room      bool        `json:"room,omitempty"`    // 在群組或伺服器裡說的
	Channel   string      `json:"channel,omitempty"` // Discord 的哪個頻道，只在本機顯示
	Context   []Turn      `json:"context"`
	Reply     []string    `json:"reply"`
	Full      []chat.Line `json:"full"`

	session string
	asked   bool  // 這段對話出過題
	tier    Level // 那一年算多少
	from    int   // 在對話裡的位置，挑中後才去取完整前後文
	to      int
	conv    *chat.Conv
}

type turn struct {
	me      bool
	who     string
	session string
	msgs    []chat.Msg
	from    int
	to      int
	conv    *chat.Conv
}

// turnsOf 把連續說的併成一輪。msgs 直接指著 c.Msgs，不可以改裡面的東西：
// 一次重算要跑十幾遍，每一輪都複製的話，幾十萬則的人會多佔好幾 GB。
func turnsOf(c *chat.Conv) []turn {
	n, last, who := 0, int64(-1), ""
	for i := range c.Msgs { // 先數有幾輪，一次要好空間
		m := &c.Msgs[i]
		if m.Kind == chat.System {
			continue
		}
		if last < 0 || who != m.Who || m.T-last >= min(sessionGap, turnGap).Milliseconds() {
			n++
		}
		last, who = m.T, m.Who
	}
	if n == 0 {
		return nil
	}
	ts := make([]turn, 0, n)
	session := ""
	last = -1
	for i := range c.Msgs {
		m := &c.Msgs[i]
		if m.Kind == chat.System {
			continue
		}
		if last < 0 || m.T-last >= sessionGap.Milliseconds() {
			session = chat.Hash(c.ID + "|" + strconv.FormatInt(m.T, 10))
		}
		if n := len(ts) - 1; n >= 0 && ts[n].session == session && ts[n].who == m.Who && m.T-last < turnGap.Milliseconds() {
			if x := &ts[n]; len(x.msgs) == i-x.from {
				x.msgs = c.Msgs[x.from : i+1 : i+1]
			} else { // 中間隔著系統訊息，只好另外放；上面把容量卡住了，append 不會寫到 c.Msgs
				x.msgs = append(x.msgs, *m)
			}
			ts[n].to = i
		} else {
			ts = append(ts, turn{m.Me, m.Who, session, c.Msgs[i : i+1 : i+1], i, i, c})
		}
		last = m.T
	}
	return ts
}

// linked 是這一輪有按回覆的。
func linked(t turn) bool {
	return slices.ContainsFunc(t.msgs, func(m chat.Msg) bool { return m.To != nil })
}

func texts(ms []chat.Msg) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m.Text
		if m.Kind != chat.Text {
			out[i] = "（圖片或貼圖）"
		}
	}
	return out
}

func allText(ms []chat.Msg) bool {
	for _, m := range ms {
		if m.Kind != chat.Text {
			return false
		}
	}
	return true
}

// Dropped 記下各種原因排除了幾組，給畫面和測試看。Private 現在只算含聯絡方式（網址、email、@帳號、長數字、門牌）的。
type Dropped struct {
	Media, Long, Private, Short int
	MediaBy                     [chat.NumPics]int `json:"mediaBy,omitempty"`
}

func droppedPic(r, p turn) chat.Pic {
	var best chat.Pic
	for _, ms := range [][]chat.Msg{r.msgs, p.msgs} {
		for _, m := range ms {
			if m.Kind != chat.Text {
				if m.Pic != chat.NoPic {
					return m.Pic
				}
				best = m.Pic
			}
		}
	}
	return best
}

func pairsOf(lp *lang.Pack, c *chat.Conv, _ *chat.Names, since int64, drop *Dropped) []Pair {
	if c.OnlyMe {
		return nil
	}
	ts := turnsOf(c)
	var out []Pair
	// 同一輪話是好幾組對話的上文，有沒有聯絡方式只查一次
	seen := make([]int8, len(ts))
	contact := func(k int, text string) bool {
		if seen[k] == 0 {
			seen[k] = 1
			if chat.Contact(text) {
				seen[k] = 2
			}
		}
		return seen[k] == 2
	}
	for i := 1; i < len(ts); i++ {
		r := ts[i]
		if !r.me || r.msgs[0].T < since {
			continue
		}
		q := answering(c, ts, i)
		if q == lost && !c.Room() { // 只有兩個人，不會認錯人
			q = i - 1
		}
		if q < 0 {
			continue
		}
		p := ts[q]
		if p.me || p.session != r.session || c.Room() && !linked(r) && r.msgs[0].T-p.msgs[len(p.msgs)-1].T > roomGap.Milliseconds() {
			continue
		}
		if !allText(r.msgs) || !allText(p.msgs) {
			drop.Media++
			drop.MediaBy[droppedPic(r, p)]++
			continue
		}
		reply := texts(r.msgs)
		if len(reply) > 6 || chat.RuneLen(strings.Join(reply, "")) > 120 || chat.RuneLen(strings.Join(texts(p.msgs), "")) > 300 {
			drop.Long++
			continue
		}
		if contact(i, strings.Join(reply, "\n")) || contact(q, strings.Join(texts(p.msgs), "\n")) {
			drop.Private++
			continue
		}
		// 往前補上文；碰到聯絡方式或太長就停在那裡，不把整組丟掉。
		// 回的是更早的一則時，中間別人插進來的話不放進去。
		from, size := q, chat.RuneLen(strings.Join(texts(p.msgs), ""))
		for k := q - 1; k >= 0 && q-k < maxTurns && ts[k].session == r.session; k-- {
			t := strings.Join(texts(ts[k].msgs), "\n")
			if size += chat.RuneLen(t); size > maxContext || contact(k, t) {
				break
			}
			from = k
		}
		if q-from < 1 { // 只有一輪上文，看不出在聊什麼
			drop.Short++
			continue
		}
		ctx := make([]Turn, 0, q-from+1)
		for _, t := range ts[from : q+1] {
			x := Turn{Me: t.me, Msgs: texts(t.msgs)}
			if c.Room() && !t.me {
				x.Who = c.Nick(t.who)
			}
			ctx = append(ctx, x)
		}
		out = append(out, Pair{
			ID:      chat.Hash(c.ID + "|" + strconv.FormatInt(r.msgs[0].T, 10) + "|" + r.msgs[0].Text),
			Partner: c.Name, PartnerID: c.Person, Relation: c.Relation, Room: c.Room(), Channel: c.Channel, Source: c.Source, T: r.msgs[0].T,
			Situation: situation(lp, strings.Join(texts(p.msgs), " "), strings.Join(reply, " ")), Context: ctx, Reply: reply,
			session: r.session, from: ts[from].from, to: r.to, conv: c,
		})
	}
	return out
}

// Fill 補上只在本機顯示的前後文。Pairs 給的才有，存檔讀回來的已經補過了。
func (p *Pair) Fill() {
	if p.conv == nil {
		return
	}
	ms := p.conv.Msgs
	a, b := max(0, p.from-linesBefore), min(len(ms), p.to+linesAfter+1)
	p.Full = make([]chat.Line, 0, b-a)
	for i := a; i < b; i++ {
		t := ms[i].Text
		if ms[i].Kind == chat.Media {
			t = "（圖片、貼圖或連結）"
		}
		l := chat.Line{Me: ms[i].Me, T: ms[i].T, Text: t, Hit: i >= p.from && i <= p.to && ms[i].Kind != chat.System}
		if p.conv.Room() && !l.Me {
			l.Who = p.conv.Nick(ms[i].Who)
		}
		p.Full = append(p.Full, l)
	}
}

// isTest：一整段對話固定歸在同一邊，拿來猜題的對話不會出現在給 AI 學的範例或統計裡。
func isTest(session string) bool {
	n, _ := strconv.ParseInt(chat.Hash("split|" + session)[:6], 16, 64)
	return n%10 < 2
}

// situation 照 lp.Situations 分情境，都對不上的是一般閒聊。回覆的規則只看我怎麼回，其他看對方說了什麼。
func situation(lp *lang.Pack, they, reply string) string {
	for _, x := range lp.Situations {
		if x.They != nil && x.They.MatchString(they) || x.Reply != nil && x.Reply.MatchString(reply) {
			return x.ID
		}
	}
	return lang.SitChat
}

// near 是兩句回覆有多像，0 到 1。
func near(a, b map[string]bool) float64 {
	n := 0
	for g := range a {
		if b[g] {
			n++
		}
	}
	return float64(n) / float64(max(1, len(a)+len(b)-n))
}

// typical 是一組回覆有多像平常的你：用了幾個你的招牌習慣、長度正不正常、前文好不好懂。
func typical(lp *lang.Pack, p Pair, pr *Profile) float64 {
	score := 0.0
	marks := pr.Distinct(8)
	for _, m := range p.Reply {
		for _, r := range marks {
			switch hit := hits(lp, r.ID, m); {
			case hit && r.Me > r.Others:
				score += 1 / float64(len(p.Reply))
			case hit:
				score -= 1 / float64(len(p.Reply))
			}
		}
		for _, w := range pr.Phrases {
			if strings.Contains(m, w.Word) {
				score += 0.5 / float64(len(p.Reply))
				break
			}
		}
		if l := chat.RuneLen(m); l >= 2 && l <= max(pr.Len90, 4) {
			score += 0.5 / float64(len(p.Reply))
		}
	}
	size := 0
	for _, t := range p.Context {
		size += chat.RuneLen(strings.Join(t.Msgs, ""))
	}
	if size > 200 {
		score -= 0.5
	}
	return score
}

// pick 依情境輪流挑。keep 是一定要留的（釘選的、上次挑過的），排在最前面。
// 每個情境裡，一半挑最像你的、一半隨機，這樣平淡的回覆也學得到，不會每句都是招牌。
// 單一對象不超過 8%（人很少時放寬），同一段對話只取一組，極短回覆不超過一成。
// 群組加起來不超過四分之一：聊天時多半是一對一。一對一不夠的時候才放寬。
func pick(lp *lang.Pack, pool []Pair, n int, seed uint64, pr *Profile, keep []string) []Pair {
	r := rand.New(rand.NewPCG(seed, 1))
	pool = append([]Pair(nil), pool...)
	r.Shuffle(len(pool), func(a, b int) { pool[a], pool[b] = pool[b], pool[a] })
	at := map[string]int{}
	for i, p := range pool {
		at[p.ID] = i
	}
	type group struct {
		random, best []Pair
		all, ranked  []Pair
		grams        []map[string]bool
	}
	groups, order, people, alone := map[string]*group{}, []string{}, map[string]bool{}, 0
	for _, p := range pool {
		if groups[p.Situation] == nil {
			groups[p.Situation] = &group{}
			order = append(order, p.Situation)
		}
		g := groups[p.Situation]
		g.random = append(g.random, p)
		people[p.PartnerID] = true
		if !p.Room {
			alone++
		}
	}
	for _, g := range groups {
		score := map[string]float64{}
		for _, p := range g.random {
			score[p.ID] = typical(lp, p, pr)
		}
		g.all, g.best = g.random, append([]Pair(nil), g.random...)
		sort.SliceStable(g.best, func(a, b int) bool { return score[g.best[a].ID] > score[g.best[b].ID] })
		g.ranked = append([]Pair(nil), g.best...)
	}
	limit := max(2, (n*8+99)/100, (n+len(people)-1)/max(1, len(people)))
	per, seen, used, short := map[string]int{}, map[string]bool{}, map[string]bool{}, 0
	var out []Pair
	rooms, most := 0, max(n/4, n-alone)
	loose := false // 對話不夠多的時候，像的也收
	// 範例偏向近年：八成從「核心」年份挑，其他從「中」補；「少」的前面都不夠了才用。
	core := (n*4 + 4) / 5
	room := map[Level]int{LevelCore: core, LevelMid: n - core, LevelLittle: 0, LevelNone: n}
	used2 := map[Level]int{}
	stage := 0
	take := func(p Pair, must bool) bool {
		key := strings.Join(strings.Fields(strings.Join(p.Reply, "|")), "")
		isShort := chat.RuneLen(key) <= 2
		g, gs := groups[p.Situation], grams(strings.Join(p.Reply, " "))
		if !must {
			top := limit
			if p.conv != nil && p.conv.Server() { // 整個伺服器算一個對象，但裡面有很多人
				top = max(limit, most)
			}
			if used2[p.tier] >= room[p.tier] || p.Room && rooms >= most || per[p.PartnerID] >= top || seen[key] || used[p.session] || isShort && short*10 >= n {
				return false
			}
			for _, o := range g.grams {
				if !loose && len(gs) > 0 && near(gs, o) > 0.6 {
					return false
				}
			}
		}
		per[p.PartnerID]++
		seen[key], used[p.session] = true, true
		g.grams = append(g.grams, gs)
		if isShort {
			short++
		}
		if p.Room {
			rooms++
		}
		used2[p.tier]++
		p.Fill()
		out = append(out, p)
		return true
	}
	have := map[string]bool{}
	for _, id := range keep {
		if i, ok := at[id]; ok && !have[id] {
			have[id] = true
			take(pool[i], true)
		}
	}
	for moved, turn := true, 0; len(out) < n; turn++ {
		if !moved {
			if stage < 2 { // 先放寬「核心」和「中」的比例，再放「少」的年份進來
				if stage++; stage == 1 {
					room[LevelCore], room[LevelMid] = n, n
				} else {
					room[LevelLittle] = n
				}
				for _, g := range groups {
					g.random, g.best = g.all, append([]Pair(nil), g.ranked...)
				}
				moved = true
				continue
			}
			if loose && most == n {
				break
			}
			if loose {
				most = n
			}
			loose = true
			for _, g := range groups {
				g.random, g.best = g.all, g.all
			}
		}
		moved = false
		for _, name := range order {
			g := groups[name]
			from := &g.random
			if turn%2 == 0 {
				from = &g.best
			}
			for len(*from) > 0 && len(out) < n {
				p := (*from)[0]
				*from = (*from)[1:]
				if moved = true; !have[p.ID] && take(p, false) {
					have[p.ID] = true
					break
				}
			}
		}
	}
	return out
}

// Gist 是拿這一則去找同一種訊息時要用的字。
func (p *Pair) Gist() string {
	if p.conv == nil || p.from >= len(p.conv.Msgs) {
		return ""
	}
	return chat.Gist(p.conv, p.conv.Msgs[p.from].Text)
}
