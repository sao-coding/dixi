package tone

import (
	"slices"
	"strings"

	"dixi/internal/chat"
)

// ContrastPair 是一組「別人怎麼回 vs 我怎麼回」的學習用對比樣本（不含聯絡方式、不碰驗證與考試）。
type ContrastPair struct {
	Room   bool
	They   []string
	Others []string
	Mine   []string
}

// ContrastCandidates 從學習用的往來裡找「別人對同類話怎麼回」與「我怎麼回」的對比。
// 會優先挑群組裡回同一則的情況，不夠再用其他對話裡上文相似的回覆補齊。
// 絕對不碰驗證集、考試集、已出過題的對話，也不含聯絡方式。
func ContrastCandidates(lib *chat.Library, o Options, limit int) []ContrastPair {
	if lib == nil || limit <= 0 {
		return nil
	}
	pl := planOf(lib, o)
	cs := usable(lib, o)
	ids := map[string]bool{}
	for _, id := range o.Asked {
		ids[id] = true
	}
	asked := map[string]bool{}
	allTurns := make([][]turn, len(cs))
	for i, c := range cs {
		ts := turnsOf(c)
		allTurns[i] = ts
		for j := 1; j < len(ts); j++ {
			r := ts[j]
			if !r.me {
				continue
			}
			id := chat.Hash(c.ID + "|" + int64Text(r.msgs[0].T) + "|" + r.msgs[0].Text)
			if ids[id] {
				asked[r.session] = true
			}
		}
	}

	okTurn := func(t turn) ([]string, bool) {
		if t.msgs[0].T < pl.since || pl.levels[yearOf(t.msgs[0].T)] == LevelNone || !allText(t.msgs) {
			return nil, false
		}
		if asked[t.session] || isTest(t.session) || isValid(t.session) {
			return nil, false
		}
		tx := texts(t.msgs)
		if len(tx) == 0 || len(tx) > 6 || chat.RuneLen(strings.Join(tx, "")) > 120 {
			return nil, false
		}
		if chat.Contact(strings.Join(tx, "\n")) {
			return nil, false
		}
		return tx, true
	}

	type replySample struct {
		they  []string
		reply []string
		who   string
		g     map[string]bool
	}
	var out []ContrastPair
	var minePool, otherPool []replySample
	seenOut := map[string]bool{}
	add := func(cp ContrastPair) bool {
		if len(out) >= limit {
			return false
		}
		key := strings.Join(cp.They, "|") + "=>" + strings.Join(cp.Others, "|") + "=>" + strings.Join(cp.Mine, "|")
		if seenOut[key] {
			return false
		}
		seenOut[key] = true
		out = append(out, cp)
		return true
	}

	for i, c := range cs {
		ts := allTurns[i]
		// 群組內：記錄同一輪 p 收到誰的回覆
		type replyRef struct {
			me   bool
			who  string
			text []string
		}
		byTarget := map[int][]replyRef{}
		for j := 1; j < len(ts); j++ {
			r := ts[j]
			rText, ok := okTurn(r)
			if !ok {
				continue
			}
			q := answering(c, ts, j)
			if q == lost && !c.Room() {
				q = j - 1
			}
			if q < 0 {
				continue
			}
			p := ts[q]
			if p.session != r.session || p.who == r.who {
				continue
			}
			if c.Room() && !linked(r) && r.msgs[0].T-p.msgs[len(p.msgs)-1].T > roomGap.Milliseconds() {
				continue
			}
			pText, ok := okTurn(p)
			if !ok {
				continue
			}
			if c.Room() {
				byTarget[q] = append(byTarget[q], replyRef{me: r.me, who: r.who, text: rText})
			}
			g := grams(strings.Join(pText, " "))
			if r.me {
				minePool = append(minePool, replySample{they: pText, reply: rText, who: "me", g: g})
			} else if !p.me && len(g) >= 2 {
				otherPool = append(otherPool, replySample{they: pText, reply: rText, who: c.Person + ":" + r.who, g: g})
			} else if p.me && len(g) >= 2 {
				// 別人回我的話也算「別人對這句話的回法」
				otherPool = append(otherPool, replySample{they: pText, reply: rText, who: c.Person + ":" + r.who, g: g})
			}
		}
		if c.Room() {
			for q, refs := range byTarget {
				var mine, other *replyRef
				for k := range refs {
					if refs[k].me && mine == nil {
						mine = &refs[k]
					} else if !refs[k].me && other == nil {
						other = &refs[k]
					}
				}
				if mine != nil && other != nil && !slices.Equal(mine.text, other.text) {
					if pText, ok := okTurn(ts[q]); ok {
						add(ContrastPair{Room: true, They: pText, Others: other.text, Mine: mine.text})
					}
				}
			}
		}
	}

	if len(out) >= limit {
		return out
	}

	// 不夠的話，從學習集裡找「上文相似」的一對（別人回 vs 我回）
	usedMine := map[int]bool{}
	usedOther := map[int]bool{}
	for oi, ot := range otherPool {
		if len(out) >= limit || usedOther[oi] {
			continue
		}
		bestMI := -1
		bestScore := 0.25 // 至少要有點相似才算同類話
		for mi, mn := range minePool {
			if usedMine[mi] || len(mn.g) < 2 || slices.Equal(mn.reply, ot.reply) {
				continue
			}
			if sc := near(mn.g, ot.g); sc > bestScore {
				bestScore = sc
				bestMI = mi
			}
		}
		if bestMI >= 0 {
			usedOther[oi] = true
			usedMine[bestMI] = true
			add(ContrastPair{Room: false, They: minePool[bestMI].they, Others: ot.reply, Mine: minePool[bestMI].reply})
		}
	}
	return out
}

func int64Text(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
