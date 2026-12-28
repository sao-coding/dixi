package say

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/locales"
)

func SourceName(s string) string { return NameOf(chat.SourceName(s)) }

func AliasLabel(i int) string {
	if i < 26 {
		return string(rune('A' + i))
	}
	return fmt.Sprint(i + 1)
}

func MonthLabel(y, m int, showYear bool) string {
	t := time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.Local)
	if showYear {
		return MonthYear(t)
	}
	return MonthName(t)
}

func SourceNames(ss []string) (out []string) {
	for _, x := range ss {
		if n := SourceName(x); !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

func ThreadName(t *tone.Thread) string {
	switch {
	case t.Kind != tone.InServer:
		return t.Name
	case t.Channel == "":
		return locales.RoomThreadName(t.Name)
	}
	return t.Name + " #" + t.Channel
}

// HasChannels 是 Discord 伺服器：很多頻道的一個群組。
func HasChannels(p *tone.Person) bool { return p.Room && len(p.Channels) > 0 }

func ChanIcon(t string) string {
	switch ChanKind(t) {
	case "討論串":
		return "corner-down-right"
	case "語音", "舞台":
		return "volume-2"
	case "公告":
		return "megaphone"
	case "論壇", "媒體":
		return "messages-square"
	}
	return "hash"
}

// ChanName 是放在句子裡的名稱。
func ChanName(c *tone.Channel) string {
	if c.Lost {
		return c.Name
	}
	return "#" + c.Name
}

// ChanWhere 是頻道的種類和分類，例如「語音，社團事務」。
func ChanWhere(c *tone.Channel) string {
	kind := chanCode(ChanKind(c.Type))
	switch {
	case kind == "thread" && c.Folder != "":
		return locales.RoomChanThread(c.Folder)
	case kind != "" && c.Folder != "":
		return locales.RoomChanKindIn(kind, c.Folder)
	case kind == "thread":
		return locales.RoomChanThreadOnly()
	case kind != "":
		return locales.RoomChanKind(kind)
	}
	return c.Folder
}

// chanCode 是 ChanKind 的代號，句子用它挑說法。
func chanCode(kind string) string {
	switch kind {
	case "討論串":
		return "thread"
	case "語音":
		return "voice"
	case "舞台":
		return "stage"
	case "公告":
		return "news"
	case "論壇":
		return "forum"
	case "媒體":
		return "media"
	}
	return ""
}

// Place 是這段對話在哪裡：人名、群組名，伺服器再加上頻道。
func Place(p *tone.Pair) string {
	if p.Channel != "" {
		return p.Partner + " #" + p.Channel
	}
	return p.Partner
}

// InChannel 是 Discord 的頻道，前面加上 sep。不是伺服器就是空的。
func InChannel(p *tone.Pair, sep string) string {
	if p.Channel == "" {
		return ""
	}
	return sep + "#" + p.Channel
}

// With1 是對話視窗的標題。
func With1(p *tone.Pair) string {
	if p.Room {
		return Place(p)
	}
	return locales.PeopleWithName(p.Partner)
}

// ToWhom 是「對某人」或「在某群組」，放在句子裡。
func ToWhom(r *tone.Result, who int) string {
	name := r.DotNames[who]
	if slices.ContainsFunc(r.Stats.People, func(p tone.Person) bool { return p.Room && p.ID == r.DotIDs[who] }) {
		return locales.PeopleToWhom("in", name)
	}
	return locales.PeopleToWhom("to", name)
}

// YouAt 是現在看的是你在哪裡、對誰說的話。空的關係就是全部。
func YouAt(kind string) string {
	return locales.PeopleYouAt(KindCode(kind), RelationWho(kind))
}

// ChanKind 是頻道的種類。一般的文字頻道不用說。
func ChanKind(t string) string {
	for _, x := range [][2]string{{"Thread", "討論串"}, {"Stage", "舞台"}, {"Voice", "語音"}, {"News", "公告"}, {"Forum", "論壇"}, {"Media", "媒體"}} {
		if strings.Contains(t, x[0]) {
			return x[1]
		}
	}
	return ""
}

// WithThem 是有對方的話可以對照的部分，你說了幾則。
func WithThem(p *tone.Person) int { return p.Mine - p.Alone }

// Brief 是放在標題裡的名字，太長就切短。
func Brief(name string) string {
	if r := []rune(name); len(r) > 12 {
		return string(r[:11]) + "…"
	}
	return name
}

// LongTitle 用一句話講你長一點的事是怎麼打的。w 是寫作基準，只看一部分人的時候沒有。
func LongTitle(l tone.Long, w *tone.Writing) string {
	if l.N == 0 {
		return locales.PeopleLongNone(fmt.Sprint(tone.LongChars))
	}
	how, paras, rhythm := "block", "many", "none"
	split := float64(l.Lines) / float64(l.N)
	if w != nil && w.Runs > l.N {
		how = "split"
	} else if split >= 0.3 {
		how = "lines"
	}
	if split < 0.1 {
		paras = "few"
	}
	if w != nil && w.Style.Sents >= tone.RhythmSents {
		rhythm = "even"
		if w.Style.CV >= tone.UnevenCV {
			rhythm = "uneven"
		}
	}
	return locales.PeopleLong(how, paras, rhythm)
}

// SpreeRule 是暢聊怎麼算，寫在畫面上。
func SpreeRule() string { return locales.PeopleSpreeRule(fmt.Sprint(int(tone.SpreeGap.Minutes()))) }
