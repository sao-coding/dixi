package core

import (
	"errors"
	"slices"
	"sort"
	"strings"
	"time"

	"dixi/internal/chat"
	"dixi/internal/store"
	"dixi/internal/tone"
)

const (
	// PretendTurns 是試聊「假裝在跟某位朋友聊」最多帶入幾輪最近真實對話。
	PretendTurns = 40
	// PretendTurnChars 是一輪對話最多幾個字，跟 tone/pairs.go 的單輪上限一致。
	PretendTurnChars = 300
	// PretendTurnMsgs 是一輪對話最多幾則訊息。
	PretendTurnMsgs = 6
	// PretendMaxChars 是整段帶入歷史最多幾個字，避免送出太長。
	PretendMaxChars = 4000
	pretendTurnGap  = 5 * time.Minute
)

// ErrCannotPretend 是這個對象標成私密或被使用者略過，不能拿來試聊。
var ErrCannotPretend = errors.New("這個對象不能拿來試聊。")

type pretendFilter struct {
	masks     []chat.Mask
	skipWeeks map[string]bool
	manual    map[int]tone.Level
	result    *tone.Result
	skipMsgs  map[msgKey]bool
}

type msgKey struct {
	t    int64
	me   bool
	text string
}

func pretendWeekKey(t int64) string {
	d := time.UnixMilli(t)
	m := time.Date(d.Year(), d.Month(), d.Day()-(int(d.Weekday())+6)%7, 0, 0, 0, 0, d.Location())
	return m.Format(time.DateOnly)
}

func yearDisabled(y int, manual map[int]tone.Level, res *tone.Result) bool {
	if l, ok := manual[y]; ok {
		return l == tone.LevelNone
	}
	if res != nil {
		for _, yp := range res.Years {
			if yp.Year == y {
				return yp.Level == tone.LevelNone
			}
		}
	}
	return false
}

// PretendCandidates 回傳可以拿來試聊的一對一對象。
// 排除群組／伺服器、私密對象、使用者略過的對象、只有單邊發言的對話，以及正在模仿的那個人自己。
func PretendCandidates(s *State, folk []store.Person) []store.Person {
	var out []store.Person
	for _, p := range folk {
		if p.Room || p.Relation == chat.Private || p.Msgs == 0 || p.Alone >= p.Msgs {
			continue
		}
		if s != nil && (s.SkipPeople[p.ID] || (s.Target != "" && p.ID == s.Target)) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// PretendHistory 找出和某位一對一對象最近的真實對話，轉成多輪「對方／你」的 Turn。
// 標成私密或被使用者略過的對象會回傳 ErrCannotPretend；
// 會照 pairs()/usable() 的規則排除關掉的往來（SkipPairs）、略過的週（SkipWeeks）、
// 設成不採用的年份、Aside／Off 對話以及含聯絡方式的訊息，並套用使用者設定的遮字。
func (c *Core) PretendHistory(s *State, personID string, maxTurns int) ([]tone.Turn, string, error) {
	if personID == "" {
		return nil, "", nil
	}
	if s != nil && (s.SkipPeople[personID] || (s.Target != "" && personID == s.Target)) {
		return nil, "", ErrCannotPretend
	}
	target := ""
	if s != nil {
		target = s.Target
	}
	lib, err := c.from(target)
	if err != nil {
		return nil, "", err
	}
	var convs []*chat.Conv
	rel := ""
	for _, conv := range lib.Convs {
		if conv.Person != personID {
			continue
		}
		if conv.Relation == chat.Private {
			return nil, "", ErrCannotPretend
		}
		if conv.Aside || conv.Room() || conv.OnlyMe || conv.Off || lib.Me[conv.Source] == "" {
			continue
		}
		if rel == "" && conv.Relation != "" {
			rel = conv.Relation
		}
		convs = append(convs, conv)
	}
	if len(convs) == 0 {
		return nil, rel, nil
	}
	if maxTurns <= 0 {
		maxTurns = PretendTurns
	}
	set := c.Settings()
	f := pretendFilter{
		skipWeeks: set.SkipWeeks,
		manual:    set.YearLevels,
	}
	if s != nil {
		f.masks = s.Masks
		f.result = s.Result
		f.skipMsgs = skippedMsgKeys(lib, convs, s.SkipPairs)
	}
	turns := buildPretendTurns(convs, f, maxTurns)
	return turns, rel, nil
}

// skippedMsgKeys 找出使用者在 SkipPairs 關掉的往來所包含的每一則訊息。
func skippedMsgKeys(lib *chat.Library, convs []*chat.Conv, skipPairs map[string]bool) map[msgKey]bool {
	if len(skipPairs) == 0 || len(convs) == 0 {
		return nil
	}
	out := map[msgKey]bool{}
	for _, conv := range convs {
		c := conv
		if c.Relation == chat.Partner { // skip.Example 會排除另一半，但 SkipPairs 仍要比對得到
			cp := *c
			cp.Relation = chat.Friend
			c = &cp
		}
		sub := &chat.Library{
			Convs: []*chat.Conv{c},
			Me:    lib.Me,
			Names: lib.Names,
			Folk:  lib.Folk,
		}
		sp := tone.Pairs(sub, tone.Options{})
		mark := func(ps []tone.Pair) {
			for _, p := range ps {
				if !skipPairs[p.ID] {
					continue
				}
				p.Fill()
				for _, l := range p.Full {
					if l.Hit {
						out[msgKey{t: l.T, me: l.Me, text: l.Text}] = true
					}
				}
			}
		}
		mark(sp.Train)
		mark(sp.Valid)
		mark(sp.Test)
	}
	return out
}

func buildPretendTurns(convs []*chat.Conv, f pretendFilter, maxTurns int) []tone.Turn {
	var msgs []chat.Msg
	for _, conv := range convs {
		for _, m := range conv.Msgs {
			if m.Kind != chat.Text {
				continue
			}
			if strings.TrimSpace(m.Text) == "" || chat.Contact(m.Text) {
				continue
			}
			if len(f.skipWeeks) > 0 && f.skipWeeks[pretendWeekKey(m.T)] {
				continue
			}
			if yearDisabled(time.UnixMilli(m.T).Year(), f.manual, f.result) {
				continue
			}
			if len(f.skipMsgs) > 0 && f.skipMsgs[msgKey{t: m.T, me: m.Me, text: m.Text}] {
				continue
			}
			msgs = append(msgs, m)
		}
	}
	if len(msgs) == 0 {
		return nil
	}
	sort.SliceStable(msgs, func(i, j int) bool { return msgs[i].T < msgs[j].T })
	gapMS := pretendTurnGap.Milliseconds()
	var turns []tone.Turn
	var lastT int64
	for _, m := range msgs {
		text := chat.ApplyMasks(strings.TrimSpace(m.Text), f.masks)
		if text == "" {
			continue
		}
		if n := len(turns) - 1; n >= 0 && turns[n].Me == m.Me && m.T-lastT < gapMS {
			turns[n].Msgs = append(turns[n].Msgs, text)
		} else {
			turns = append(turns, tone.Turn{Me: m.Me, Msgs: []string{text}})
		}
		lastT = m.T
	}
	if len(turns) > maxTurns {
		turns = slices.Clone(turns[len(turns)-maxTurns:])
	}
	// 每輪照單輪規則截短：最多 6 則、最多 300 字。
	for i := range turns {
		turns[i].Msgs = clampTurnMsgs(turns[i].Msgs, PretendTurnMsgs, PretendTurnChars)
	}
	// 整段總字數超過上限時從最舊的開始丟，至少留最後一輪。
	total := 0
	for _, t := range turns {
		total += turnRuneLen(t)
	}
	for len(turns) > 1 && total > PretendMaxChars {
		total -= turnRuneLen(turns[0])
		turns = turns[1:]
	}
	// 如果最前面剛好是自己講的話，且後面還有別輪，從對方講的開始更自然。
	if len(turns) > 1 && turns[0].Me {
		turns = turns[1:]
	}
	return turns
}

func turnRuneLen(t tone.Turn) int {
	n := 0
	for _, m := range t.Msgs {
		n += chat.RuneLen(m)
	}
	return n
}

func clampTurnMsgs(ms []string, maxMsgs, maxChars int) []string {
	if len(ms) > maxMsgs {
		ms = ms[len(ms)-maxMsgs:]
	}
	// 先算字數，超過就從最後留下的尾端截斷並加上「…」。
	total := 0
	var out []string
	for _, m := range ms {
		l := chat.RuneLen(m)
		if total+l <= maxChars {
			out = append(out, m)
			total += l
			continue
		}
		left := maxChars - total
		if left > 1 {
			rs := []rune(m)
			out = append(out, string(rs[:left-1])+"…")
		} else if len(out) == 0 {
			rs := []rune(m)
			out = append(out, string(rs[:min(len(rs), maxChars-1)])+"…")
		}
		break
	}
	return out
}
