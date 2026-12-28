package tone

import (
	"math"
	"time"

	"dixi/internal/chat"
	"dixi/internal/lang"
)

// Spot 是 Discord 伺服器的一個頻道，或整個伺服器。打開時才從紀錄算出來，不會存進進度。
//
// Person 裡的則數、字數、排名只看分析範圍內的，跟別的地方一樣。頻道的 Mate.Diffs 是跟 Rest 比，Mate.Mine 是你在這裡特別常說的。
type Spot struct {
	Person
	Msgs  int      // 從頭到尾一共幾則，貼圖和照片也算。0 就沒有對話可以打開
	Rest  Usual    // 你在同一個伺服器的其他頻道怎麼講話，關掉的頻道不算
	Other int      // 其他頻道一共幾則，太少就比不出這裡特別常說什麼
	Words []string // 這裡特別常說的詞，不管是誰說的
	Months
	Ranks *Ranks // 只有你說的話時是 nil
}

// Months 是每個月幾則文字，從第一則看到最後一則，不管分析哪幾年。
type Months struct {
	From         int64 // 第一則的時間
	Mine, Theirs []int
	At           []int64 // 那個月的第一則，沒有就是 0
	Best         int     // 最熱鬧的是第幾個月；太少或分不出來是 -1
}

// monthsOf 數每個月幾則。
func monthsOf(cs []*chat.Conv) (out Months) {
	out.Best = -1
	last, total := int64(0), 0
	for _, c := range cs {
		for _, m := range c.Msgs {
			if m.Kind == chat.Text {
				if total++; out.From == 0 || m.T < out.From {
					out.From = m.T
				}
				last = max(last, m.T)
			}
		}
	}
	if total == 0 {
		return out
	}
	start := time.UnixMilli(out.From)
	at := func(t int64) int {
		d := time.UnixMilli(t)
		return (d.Year()-start.Year())*12 + int(d.Month()-start.Month())
	}
	n := at(last) + 1
	out.Mine, out.Theirs, out.At = make([]int, n), make([]int, n), make([]int64, n)
	for _, c := range cs {
		for _, m := range c.Msgs {
			if m.Kind != chat.Text {
				continue
			}
			k := at(m.T)
			if m.Me {
				out.Mine[k]++
			} else {
				out.Theirs[k]++
			}
			if out.At[k] == 0 || m.T < out.At[k] {
				out.At[k] = m.T
			}
		}
	}
	if total < bestSaid || n-countOf(out.At, 0) < 3 {
		return out
	}
	top, tie := 0, false
	for k := range out.At {
		switch v := out.Mine[k] + out.Theirs[k]; {
		case v > top:
			top, tie, out.Best = v, false, k
		case v == top:
			tie = true
		}
	}
	if tie {
		out.Best = -1
	}
	return out
}

// SpotOf 算出伺服器的一個頻道，channel 是 Conv.ID；空的是整個伺服器，不含關掉的頻道。找不到就是 nil。
func SpotOf(lib *chat.Library, server, channel string, since int64) *Spot {
	var here, rest []*chat.Conv
	for _, c := range lib.Convs {
		if c.Person != server || !c.Server() || c.Aside {
			continue
		}
		switch {
		case channel != "" && c.ID == channel, channel == "" && !c.Off:
			here = append(here, c)
		case !c.Off:
			rest = append(rest, c)
		}
	}
	if len(here) == 0 {
		return nil
	}
	whole := chat.Together(here) // 每個月誰說了幾則要拿來比，有別人的話才放在一起
	if len(whole) == 0 {
		whole = here
	}
	c := here[0]
	x := &Spot{Person: Person{ID: c.Person, Name: c.Name, Source: c.Source, Room: true, Wait: -1, Start: -1, Mate: Mate{Alike: -1, TheirWait: -1}},
		Months: monthsOf(whole), Ranks: ranksIn(lib, here, since)}
	who := map[string]int{}
	for _, c := range here {
		x.Msgs += len(c.Msgs)
		for _, m := range c.Msgs {
			switch {
			case m.Kind != chat.Text:
			case m.T < since:
				if x.Older.All++; m.Me {
					x.Older.Mine++
				}
			case m.Me:
				if x.Person.Mine++; c.OnlyMe {
					x.Person.Alone++
				} else {
					who[myself]++
				}
			default:
				x.Person.Theirs++
				who[m.Who]++
			}
		}
	}
	x.rank(who, c)

	lp := langOf(lib)
	ways, mine := waysOf(lp, here, since)
	x.Len, x.Burst, x.Emoji = ways.Len, ways.Burst, ways.Emoji
	if channel == "" {
		return x
	}
	var theirs []string
	x.Rest, theirs = waysOf(lp, rest, since)
	if len(mine) >= minMate && len(theirs) >= minMate {
		x.Mate.Diffs, _ = differ(lp, rates(lp, mine), rates(lp, theirs), float64(len(mine)), float64(len(theirs)))
	}
	x.words(lp, chat.Together(here), chat.Together(rest), since, chat.NewMentionIndex(lib), lib.WordFilter())
	return x
}

// waysOf 是你在這些頻道裡平均怎麼講話，和你說過的每一則。
func waysOf(lp *lang.Pack, cs []*chat.Conv, since int64) (Usual, []string) {
	var t tally
	var mine []string
	for _, x := range turnsAll(cs) {
		if !x.me || x.msgs[0].T < since {
			continue
		}
		t.add(lp, x, nil, true)
		for _, m := range x.msgs {
			if m.Kind == chat.Text {
				mine = append(mine, m.Text)
			}
		}
	}
	return Usual{t.n, meanLen(t.sizes), percent(t.turns-int(t.burst[0]), t.turns), percent(t.emoji, t.n)}, mine
}

// saidIn 是一個詞在幾則裡出現過。
type saidIn struct {
	all, mine int
	who       string
	many      bool // 不只一個人說過
}

// words 找出這個頻道比其他頻道多說好幾倍的詞。一樣的長句是轉貼，只算一次。
func (x *Spot) words(lp *lang.Pack, here, rest []*chat.Conv, since int64, mx *chat.MentionIndex, names *chat.Names) {
	each := func(cs []*chat.Conv, fn func(c *chat.Conv, m *chat.Msg)) (count int) {
		seen := map[string]bool{}
		for _, c := range cs {
			for i := range c.Msgs {
				m := &c.Msgs[i]
				if m.Kind != chat.Text || m.T < since {
					continue
				}
				count++
				if chat.RuneLen(m.Text) >= chat.LongLine {
					if seen[m.Text] {
						continue
					}
					seen[m.Text] = true
				}
				fn(c, m)
			}
		}
		return count
	}
	in, away := map[string]*saidIn{}, map[string]*[2]int{}
	var n, mine, restN, restMine int
	each(here, func(c *chat.Conv, m *chat.Msg) {
		if n++; m.Me {
			mine++
		}
		for g := range grams(mx.Strip(c, m)) {
			s := in[g]
			if s == nil {
				s = &saidIn{who: m.Who}
				in[g] = s
			}
			if s.all++; m.Me {
				s.mine++
			}
			s.many = s.many || s.who != m.Who
		}
	})
	for g, s := range in {
		if s.all >= minSaid { // 其他頻道只要數這些就好
			away[g] = &[2]int{}
		}
	}
	var met []string
	x.Other = each(rest, func(c *chat.Conv, m *chat.Msg) {
		if restN++; m.Me {
			restMine++
		}
		met = met[:0]
		eachGram(mx.Strip(c, m), func(g string) {
			s := away[g]
			if s == nil {
				return
			}
			for _, w := range met { // 一則裡重複的只算一次
				if w == g {
					return
				}
			}
			met = append(met, g)
			if s[0]++; m.Me {
				s[1]++
			}
		})
	})
	louder := func(n, restN int, count func(g string) (int, int)) (out []string) {
		if n < minMate || restN < minMate {
			return nil
		}
		for _, p := range pickPhrases(lp, func(add func(string, int, float64, Phrase)) {
			for g := range away {
				k, other := count(g)
				if k < minSaid {
					continue
				}
				ratio := (float64(k)/float64(n)*1000 + 0.5) / (float64(other)/float64(restN)*1000 + 0.5)
				if ratio >= 3 && (names == nil || !names.Private(g)) {
					add(g, k, ratio*math.Log(float64(k)), Phrase{Word: g})
				}
			}
		}, 8) {
			out = append(out, p.Word)
		}
		return out
	}
	x.Words = louder(n, restN, func(g string) (int, int) {
		if !in[g].many && x.Speakers > 1 { // 只有一個人在說，不是這個頻道的話
			return 0, 0
		}
		return in[g].all, away[g][0]
	})
	x.Mate.Mine = louder(mine, restMine, func(g string) (int, int) { return in[g].mine, away[g][1] })
}

const minSaid = 4 // 一個詞至少幾則裡有

// eachGram 跟 grams 切出一樣的詞，但同一個詞可能來兩次，不用每一則都配一塊記憶體。
func eachGram(s string, fn func(string)) {
	for _, h := range PhraseRun.FindAllString(s, -1) {
		var at [5]int // 最近五個字從哪裡開始
		k := 0
		for i := range h + "." {
			copy(at[:], at[1:])
			at[4] = i
			for n := 2; n <= 4 && n <= k; n++ {
				fn(h[at[4-n]:i])
			}
			k++
		}
	}
}

// placeName 是這段對話在哪裡：人名、群組名，伺服器再加上頻道。
func placeName(c *chat.Conv) string {
	if c.Server() && c.Channel != "" {
		return c.Name + " #" + c.Channel
	}
	return c.Name
}
