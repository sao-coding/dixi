package review

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"dixi/gui/app"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/locales"
)

// ---------- 月份回顧與年／月共用元件 ----------

// reviewLook 把年度與月份共用的遮名與文字過濾收在這裡，避免兩邊重寫一次。
type reviewLook struct {
	a     *app.App
	print float32
	mask  bool
	words bool
	alias map[string]string
}

func (l *reviewLook) name(id, name string, room bool) string {
	if !l.mask {
		return name
	}
	if l.alias == nil {
		l.alias = map[string]string{}
	}
	if l.alias[id] == "" {
		n := 0
		for k := range l.alias {
			if strings.HasPrefix(k, "room:") == room {
				n++
			}
		}
		x := locales.ReviewSomeone()
		if room {
			x = locales.ReviewSomeGroup()
		}
		if n < 26 {
			x = string(rune('A' + n))
		}
		if room {
			l.alias["room:"+id] = x
			if n < 26 {
				l.alias[id] = locales.ReviewAliasGroup(x)
			} else {
				l.alias[id] = x
			}
			return l.alias[id]
		}
		l.alias[id] = x
	}
	return l.alias[id]
}

func (l *reviewLook) talkName(t tone.YearTalk) string {
	n := l.name(t.Person, t.Name, t.Room)
	if t.Channel != "" && !l.mask {
		n += " #" + t.Channel
	}
	return n
}

func (l *reviewLook) face(id, name string, room bool, size float32) {
	n := l.name(id, name, room)
	if l.mask && room {
		n = l.alias["room:"+id] // 頭像只放那個字母
	}
	look.Avatar(room, id, n, size)
}

func (l *reviewLook) memberName(name string, me bool) string {
	if me {
		return locales.NameYou()
	}
	if !l.mask {
		return name
	}
	return l.name("m:"+name, name, false)
}

func (l *reviewLook) channelName(i int, c tone.Channel) string {
	if !l.mask {
		return say.ChanName(&c)
	}
	return locales.ReviewAliasChannel(say.AliasLabel(i))
}

func collectHiddenNames(a *app.App, people, rooms []tone.YearPerson, spree *tone.YearSpree, nights []tone.YearNight, busy int, talks [][]tone.YearTalk, talkers []tone.Talker, scopeName string) []string {
	var out []string
	if scopeName != "" {
		out = append(out, scopeName)
	}
	for _, p := range people {
		out = append(out, p.Name)
	}
	for _, r := range rooms {
		out = append(out, r.Name)
	}
	if spree != nil {
		out = append(out, spree.Name)
	}
	for _, n := range nights {
		out = append(out, n.Talk.Name)
	}
	if busy >= 0 && busy < len(talks) {
		for _, t := range talks[busy] {
			out = append(out, t.Name)
		}
	}
	for _, t := range talkers {
		if !t.Me && t.Name != "" {
			out = append(out, t.Name)
		}
	}
	if a != nil {
		for _, f := range a.Folk.Peek() {
			out = append(out, f.Name)
		}
	}
	return out
}

func isStickerID(raw string) bool {
	if raw == "" {
		return true
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return false
		}
	}
	return true
}

func filterReviewStickers(a *app.App, media tone.YearMedia, print float32, mask bool, hidden []string) (tone.Count, bool) {
	if len(media.Stickers) == 0 {
		return tone.Count{}, false
	}
	st := a.State.Peek()
	var hasName func(string) bool
	if mask {
		hasName = tone.NewNameFilter(hidden)
	}
	for _, c := range media.Stickers {
		if isStickerID(c.Word) || st.SkipWords[c.Word] {
			continue
		}
		if print > 0 && (chat.ApplyMasks(c.Word, st.Masks) != c.Word || tone.IsSensitive(c.Word)) {
			continue
		}
		if hasName != nil && hasName(c.Word) {
			continue
		}
		return c, true
	}
	return tone.Count{}, false
}

func filterReviewWords(a *app.App, words []tone.YearWord, print float32, mask bool, hidden []string) []tone.YearWord {
	st := a.State.Peek()
	var hasName func(string) bool
	if mask {
		hasName = tone.NewNameFilter(hidden)
	}
	return slices.DeleteFunc(slices.Clone(words), func(w tone.YearWord) bool {
		if st.SkipWords[w.Word] {
			return true
		}
		if print > 0 && (chat.ApplyMasks(w.Word, st.Masks) != w.Word || tone.IsSensitive(w.Word)) {
			return true
		}
		return hasName != nil && hasName(w.Word)
	})
}

func scopeChipLabel(sc tone.ReviewScope, name, kind string, mask bool) string {
	if sc.Empty() {
		return ""
	}
	if !mask {
		return scopeTitle(sc, name, kind)
	}
	switch kind {
	case "source":
		return scopeTitle(sc, name, kind)
	case "server":
		return locales.ReviewSomeServer()
	case "channel":
		return locales.ReviewSomeChannel()
	case "group":
		return locales.ReviewSomeRoom()
	default:
		return locales.ReviewSomePerson()
	}
}

// scopeTitle 是範圍在畫面上的名字。整個平台的要換成介面語言的平台名，人和群組照原樣。
func scopeTitle(sc tone.ReviewScope, name, kind string) string {
	if kind == "source" && name != "" {
		return say.SourceName(sc.Source)
	}
	return name
}

// monthLong 是「3 月」，英文寫全名。
func monthLong(y, m int) string {
	t := time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.Local)
	if say.English() {
		return t.Format("January")
	}
	return say.MonthName(t)
}

// gap 是兩個完整句子中間要不要空一格。
func gap() string {
	if say.English() {
		return " "
	}
	return ""
}

// compared 把「這一期比上一期」分成句子要的代號和數字。
func compared(now, then int) (dir, v string) {
	switch r := float64(now) / float64(then); {
	case r >= 2:
		return "much", say.Num(r)
	case r >= 1.03:
		return "more", fmt.Sprintf("%.0f", (r-1)*100)
	case r > 0.97:
		return "same", ""
	default:
		return "less", fmt.Sprintf("%.0f", (1-r)*100)
	}
}

// unbroken 讓「27 days」這種數字和單位不會被拆到兩行。中文本來的空白不動，測試和朗讀讀到的字才不會變。
func unbroken(x string) string {
	if say.English() {
		return strings.ReplaceAll(x, " ", "\u00a0")
	}
	return x
}
