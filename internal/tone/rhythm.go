package tone

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"

	"dixi/internal/chat"
	"dixi/internal/lang"
)

// ---------- 說話節奏 ----------

const (
	ShortChars = 6  // 這麼多個字以內算短句，不算標點，跟寫作基準的短句同一個算法
	LongChars  = 40 // 一則這麼多個字以上算長訊息
)

// Beat 是打字節奏裡要多數一次的幾項，都是每 100 則文字有幾則。
type Beat struct {
	Short float64 `json:"short"` // ShortChars 個字以內
	Ask   float64 `json:"ask"`   // 在問問題
	End   float64 `json:"end"`   // 句尾是啦、欸、喔這類語氣詞
	Punct float64 `json:"punct"` // 打了逗號或句號
	Emoji float64 `json:"emoji"`
}

// Rhythm 是一邊說話的節奏。
type Rhythm struct {
	Len   float64 `json:"len"`   // 平均一則幾個字，最長的 5% 不算
	Burst float64 `json:"burst"` // 開口後連傳的百分比
	Wait  int     `json:"wait"`  // 多久才回，中位數，秒；次數太少是 -1
	Beat
}

// Long 是你講長一點的事時怎麼寫。
type Long struct {
	Texts int     `json:"texts"` // 一共看了幾則文字
	N     int     `json:"n"`     // 其中幾則是長訊息
	Len   float64 `json:"len"`   // 長訊息平均幾個字，最長的 5% 不算
	Lines int     `json:"lines"` // 長訊息裡有換行分段的幾則
	Items int     `json:"items"` // 長訊息裡有條列的幾則
}

type beatCount struct{ short, ask, end, punct int }

func (c *beatCount) add(lp *lang.Pack, s string) {
	if len(s) <= 80 { // 更長的不可能是短句，不用一個字一個字數
		if n := Size(s); n > 0 && n <= ShortChars {
			c.short++
		}
	}
	if lp.Asks(s) {
		c.ask++
	}
	if t := lp.Tail(s); t != "" && strings.Contains(lp.EndWords, t) {
		c.end++
	}
	if strings.ContainsAny(s, "，。,") {
		c.punct++
	}
}

func (t *tally) beat() Beat {
	return Beat{Short: percent(t.said.short, t.n), Ask: percent(t.said.ask, t.n), End: percent(t.said.end, t.n), Punct: percent(t.said.punct, t.n), Emoji: percent(t.emoji, t.n)}
}

func (t *tally) rhythm() Rhythm {
	return Rhythm{Len: meanLen(t.sizes), Burst: percent(t.turns-int(t.burst[0]), t.turns), Wait: t.waitOf(), Beat: t.beat()}
}

// merge 把另一份併進來，省得同一批訊息再看一次。
func (t *tally) merge(o *tally) {
	t.n, t.turns, t.emoji = t.n+o.n, t.turns+o.turns, t.emoji+o.emoji
	t.sizes, t.waits = append(t.sizes, o.sizes...), append(t.waits, o.waits...)
	for i, v := range o.burst {
		t.burst[i] += v
	}
	t.said.short, t.said.ask, t.said.end, t.said.punct = t.said.short+o.said.short, t.said.ask+o.said.ask, t.said.end+o.said.end, t.said.punct+o.said.punct
}

// average 是很多人各算一次再平均。回覆次數太少的人不算在多久回裡。
func average(ts []*tally) (r Rhythm) {
	if len(ts) == 0 {
		return Rhythm{Wait: -1}
	}
	var waits []int
	for _, t := range ts {
		x := t.rhythm()
		if x.Wait >= 0 {
			waits = append(waits, x.Wait)
		}
		r.Len, r.Burst, r.Short, r.Ask = r.Len+x.Len, r.Burst+x.Burst, r.Short+x.Short, r.Ask+x.Ask
		r.End, r.Punct, r.Emoji = r.End+x.End, r.Punct+x.Punct, r.Emoji+x.Emoji
	}
	for _, p := range []*float64{&r.Len, &r.Burst, &r.Short, &r.Ask, &r.End, &r.Punct, &r.Emoji} {
		*p = round1(*p / float64(len(ts)))
	}
	r.Wait = -1
	if len(waits) > 0 {
		r.Wait = quantile(waits, .5)
	}
	return r
}

// longTally 數長訊息。
type longTally struct {
	texts, lines, items int
	sizes               []int
}

func (l *longTally) add(lp *lang.Pack, text string) {
	l.texts++
	n := chat.RuneLen(text)
	if n < LongChars {
		return
	}
	l.sizes = append(l.sizes, n)
	if strings.Contains(strings.TrimSpace(text), "\n") {
		l.lines++
		if slices.ContainsFunc(rows(lp, text), func(r row) bool { return r.kind == itemLine }) {
			l.items++
		}
	}
}

func (l *longTally) done() Long {
	out := Long{Texts: l.texts, N: len(l.sizes), Lines: l.lines, Items: l.items}
	if out.N > 0 {
		out.Len = meanLen(l.sizes)
	}
	return out
}

// ---------- 最長一次暢聊 ----------

const (
	SpreeGap   = 30 * time.Minute // 兩則之間隔超過這麼久，就算下一次聊天
	SpreeLeast = 10               // 至少幾則、兩邊都有說話，才算得上一次暢聊
)

// Spree 是兩個人一次連續聊天。貼圖和照片也算一則，通話不算。
type Spree struct {
	From, To int64
	N, Mine  int
}

// said 是算暢聊只要知道的兩件事。
type saidAt struct {
	t  int64
	me bool
}

func chatted(m *chat.Msg) bool { return m.Kind != chat.System && m.Pic != chat.Call }

// longestSpree 找聊最久的一次，一樣久就挑則數多的。ms 要照時間排好。沒有夠格的是 nil。
func longestSpree(ms []saidAt) *Spree {
	var best *Spree
	var cur Spree
	end := func() {
		if cur.N >= SpreeLeast && cur.Mine > 0 && cur.Mine < cur.N &&
			(best == nil || cmp.Or(cmp.Compare(cur.To-cur.From, best.To-best.From), cmp.Compare(cur.N, best.N)) > 0) {
			x := cur
			best = &x
		}
	}
	for i, m := range ms {
		if i == 0 || m.t-cur.To > SpreeGap.Milliseconds() {
			end()
			cur = Spree{From: m.t}
		}
		cur.To = m.t
		cur.N++
		if m.me {
			cur.Mine++
		}
	}
	end()
	return best
}

// Lasted 是聊了幾分鐘，不到一分鐘算一分鐘。
func (p *Spree) Lasted() int { return max(1, int(math.Round(float64(p.To-p.From)/60000))) }
