package tone

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"dixi/internal/chat"
	"dixi/internal/lang"
)

// 做人格時要分清楚對象、排除不是你平常口氣的話。統計頁面照舊算全部，只有送給 AI 的那些看這裡。

// Persona 是這次做人格略過了什麼、有哪幾週可以選擇不用。
type Persona struct {
	Pasted  int    `json:"pasted,omitempty"`  // 略過幾則貼上的長文
	Partner int    `json:"partner,omitempty"` // 標了另一半的有幾個
	Foreign int    `json:"foreign,omitempty"` // 整段用外語聊的對話有幾個
	Moods   []Mood `json:"moods,omitempty"`
	// Back 是本來該拿掉、但紀錄太少只好算回來的：Partner、Work、ForeignTalk。
	Back []string `json:"back,omitempty"`
}

// SayPartner 是 Result.Rel 裡「把對另一半的口氣寫進檔案」的那一份，使用者打開開關才有。
const (
	SayPartner = "say:partner"
	AppPrefix  = "app:"
	LangPrefix = "lang:"
)

// Skip 決定做人格時哪些不算。
type Skip struct {
	over    int
	main    Script
	typed   map[string]bool
	weeks   map[string]bool
	foreign map[string]Script // 對話的 ID
	lp      *lang.Pack
}

// NewSkip 看過全部紀錄，定出你的主要語言和長文的門檻。
func NewSkip(lib *chat.Library, o Options) *Skip {
	var cs []*chat.Conv
	for _, c := range lib.Convs {
		if c.Relation != chat.Private {
			cs = append(cs, c)
		}
	}
	k := &Skip{over: pasteOver(cs), main: mainScript(cs), typed: o.Typed, weeks: o.SkipWeeks, foreign: map[string]Script{}, lp: langOf(lib)}
	for _, c := range cs {
		if s, ok := foreignTalk(c, k.main); ok {
			k.foreign[c.ID] = s
		}
	}
	return k
}

// Pasted 是你說的這一則是貼上的長文，而且使用者沒有說是自己打的。
func (k *Skip) Pasted(c *chat.Conv, m *chat.Msg) bool {
	return m.Me && m.Kind == chat.Text && (forwarded(m) || pasted(m, k.over)) && !k.typed[pasteKey(c, m)]
}

// Out 是你說的這一則做人格時不算：貼上的，或在使用者不要用的那幾週。
func (k *Skip) Out(c *chat.Conv, m *chat.Msg) bool {
	return m.Me && (k.Pasted(c, m) || len(k.weeks) > 0 && k.weeks[weekKey(m.T)])
}

// without 把不算的訊息拿掉。沒有要拿掉的對話原樣用，不複製。
func without(cs []*chat.Conv, out func(*chat.Conv, *chat.Msg) bool) []*chat.Conv {
	res := make([]*chat.Conv, len(cs))
	parallel(len(cs), func(i int) {
		c := cs[i]
		res[i] = c
		for j := range c.Msgs {
			if !out(c, &c.Msgs[j]) {
				continue
			}
			x := *c
			x.Msgs = slices.Clone(c.Msgs[:j])
			for ; j < len(c.Msgs); j++ {
				if !out(c, &c.Msgs[j]) {
					x.Msgs = append(x.Msgs, c.Msgs[j])
				}
			}
			res[i] = &x
			break
		}
	})
	return res
}

// Clean 只拿掉不算的訊息，對話都留著。
func (k *Skip) Clean(cs []*chat.Conv) []*chat.Conv { return without(cs, k.Out) }

// everyday 是平常口氣的對話：沒有另一半、長輩／工作、整段外語的。
func (k *Skip) everyday(cs []*chat.Conv) []*chat.Conv {
	keep := func(drop ...string) []*chat.Conv {
		return slices.DeleteFunc(slices.Clone(cs), func(c *chat.Conv) bool {
			_, f := k.foreign[c.ID]
			return slices.Contains(drop, c.Relation) || f && len(drop) > 1
		})
	}
	// 拿掉之後幾乎沒有你的話（例如紀錄全是跟另一半的），就退一步，不然整個做不出來
	for _, x := range [][]*chat.Conv{keep(chat.Partner, chat.Work), keep(chat.Partner)} {
		if mineAtLeast(x, minEveryday) {
			return x
		}
	}
	return cs
}

const minEveryday = 50

// ForeignTalk 在 Persona.Back 裡代表整段外語的對話。
const ForeignTalk = "foreign"

func mineAtLeast(cs []*chat.Conv, n int) bool {
	for _, c := range cs {
		for i := range c.Msgs {
			if m := &c.Msgs[i]; m.Me && m.Kind == chat.Text {
				if n--; n <= 0 {
					return true
				}
			}
		}
	}
	return false
}

// voice 是某一組統計要學哪些話。rel 空的是全部。
func (k *Skip) voice(rel string, cs []*chat.Conv) []*chat.Conv {
	switch rel {
	case chat.Work, chat.Partner: // 就是要看跟他們怎麼講
	case chat.Friend, chat.Family:
		cs = slices.DeleteFunc(slices.Clone(cs), func(c *chat.Conv) bool { _, f := k.foreign[c.ID]; return f })
	default:
		cs = k.everyday(cs)
	}
	return k.Clean(cs)
}

// Example 是這組對話可不可以拿來當範例和考題。
func (k *Skip) Example(p *Pair) bool {
	if p.Relation == chat.Partner {
		return false
	}
	if p.conv == nil {
		return true
	}
	if _, f := k.foreign[p.conv.ID]; f {
		return false
	}
	for i := p.from; i <= p.to && i < len(p.conv.Msgs); i++ {
		if m := &p.conv.Msgs[i]; m.T >= p.T && k.Out(p.conv, m) {
			return false
		}
	}
	return true
}

// summary 算出這次略過了什麼。cs 是所有能用的對話。
func (k *Skip) summary(cs []*chat.Conv, since int64) Persona {
	var out Persona
	partner, foreign := map[string]bool{}, map[string]bool{}
	for _, c := range cs {
		if c.Relation == chat.Partner {
			partner[c.Person] = true
		}
		if _, ok := k.foreign[c.ID]; ok {
			foreign[c.ID] = true
		}
		for i := range c.Msgs {
			if m := &c.Msgs[i]; m.T >= since && k.Pasted(c, m) {
				out.Pasted++
			}
		}
	}
	out.Partner, out.Foreign = len(partner), len(foreign)
	// 週列表不能先拿掉使用者不要的週，不然關掉之後就看不到、開不回來
	every := k.everyday(cs)
	out.Moods = moods(without(every, k.Pasted), since)
	back := map[string]bool{}
	for _, c := range every {
		if c.Relation == chat.Partner || c.Relation == chat.Work {
			back[c.Relation] = true
		}
		if _, ok := k.foreign[c.ID]; ok {
			back[ForeignTalk] = true
		}
	}
	for _, x := range []string{chat.Partner, chat.Work, ForeignTalk} {
		if back[x] {
			out.Back = append(out.Back, x)
		}
	}
	return out
}

// PastedList 是被當成貼上的訊息，新的在前面。使用者放回去的也列出來，可以反悔。
func (k *Skip) PastedList(lib *chat.Library, o Options, since int64) []PastedMsg {
	var out []PastedMsg
	for _, c := range usable(lib, o) {
		for i := range c.Msgs {
			m := &c.Msgs[i]
			if !m.Me || m.Kind != chat.Text || m.T < since || !forwarded(m) && !pasted(m, k.over) {
				continue
			}
			key := pasteKey(c, m)
			out = append(out, PastedMsg{Key: key, With: c.Name, Text: m.Text, T: m.T, Fwd: forwarded(m), Typed: k.typed[key]})
		}
	}
	slices.SortStableFunc(out, func(a, b PastedMsg) int { return cmp.Compare(b.T, a.T) })
	return out
}

// sent 讓給 AI 的「回話開頭、反問、貼圖」和說話習慣頁上的字數分布，跟 p 算的是同一批話。
// said 是 spoken 另外量的那一份，沒另外量就是 nil。
func (k *Skip) sent(p *Profile, st, said *Stats) {
	from := *st
	if said != nil {
		from = *said
		st.Len, st.Burst = from.Len, from.Burst
	}
	p.Openers, p.AskBack, p.Pics = from.Openers, from.AskMe, from.Pics
}

// spoken 只量做人格用的那批話。跟全部一樣就不用另外量。
func (k *Skip) spoken(all, voice []*chat.Conv, names *chat.Names, mx *chat.MentionIndex, since int64) *Stats {
	if slices.Equal(all, voice) {
		return nil
	}
	st, _, _, _ := statsOfWith(k.lp, byPerson(voice), names, since, false, true, mx)
	return &st
}

// finish 在統計算完之後補上略過了什麼、多幾份統計、可能是另一半的人。
func (k *Skip) finish(res *Result, convs []*chat.Conv, o Options, names *chat.Names, mx *chat.MentionIndex, since int64) {
	res.Persona = k.summary(convs, since)
	ranks := maybePartner(k.lp, convs, since)
	for i := range res.Stats.People {
		res.Stats.People[i].Maybe = ranks[res.Stats.People[i].ID]
	}
	k.extra(res, convs, o, names, mx, since)
}

// extra 把依平台、外語、對另一半的那幾份放進 Result.Rel。
func (k *Skip) extra(res *Result, convs []*chat.Conv, o Options, names *chat.Names, mx *chat.MentionIndex, since int64) {
	add := func(key string, x *Slice) {
		if res.Rel == nil {
			res.Rel = map[string]*Slice{}
		}
		res.Rel[key] = x
	}
	if x := res.Rel[chat.Partner]; x != nil && o.PartnerVoice {
		add(SayPartner, x)
	}

	apps := map[string][]*chat.Conv{}
	for _, c := range k.voice("", convs) {
		apps[platform(c.Source)] = append(apps[platform(c.Source)], c)
	}
	if len(apps) > 1 {
		for app, cs := range apps {
			people := byPerson(cs)
			if p := buildProfileWith(k.lp, people, nil, names, o.levels, mx); p.Mine >= Enough {
				add(AppPrefix+app, &Slice{People: len(people), Profile: p})
			}
		}
	}

	type talk struct {
		lens   []int
		people map[string]bool
	}
	langs := map[Script]*talk{}
	for _, c := range convs {
		s, ok := k.foreign[c.ID]
		if !ok || c.Relation == chat.Partner {
			continue
		}
		t := langs[s]
		if t == nil {
			t = &talk{people: map[string]bool{}}
			langs[s] = t
		}
		for i := range c.Msgs {
			if m := &c.Msgs[i]; m.T >= since && m.Me && m.Kind == chat.Text && !k.Out(c, m) && lean(m.Text, k.main) < 0 {
				t.lens = append(t.lens, chat.RuneLen(m.Text))
				t.people[c.Person] = true
			}
		}
	}
	for s, t := range langs {
		if len(t.lens) >= foreignLeast {
			add(LangPrefix+ScriptKey[s], &Slice{People: len(t.people), Profile: Profile{Mine: len(t.lens), Len: quantile(t.lens, .5), People: len(t.people)}})
		}
	}
}

// AppOrder 是平台的固定順序，同一個 App 只列一次。
func AppOrder() (out []chat.Info) {
	seen := map[string]bool{}
	for _, x := range chat.Sources() {
		if !seen[x.App] {
			seen[x.App] = true
			out = append(out, x)
		}
	}
	return out
}

// ---------- 可能是另一半 ----------

// 只用彙總數字猜，不自動標。暱稱的寫法在語言包（lang.Pack.Pet）。

const (
	lateTo     = 5   // 0 點到 5 點算深夜
	topChats   = 3   // 聊天量排前幾名
	enoughChat = 300 // 兩邊加起來至少幾則才猜
	maybeMost  = 6   // 多留幾個，使用者說不是的拿掉之後才補得上
)

// maybePartner 找看起來像另一半的一對一對象：聊天量前幾名、深夜比你平常高很多、常叫暱稱，三個有兩個。
// 回傳對象編號到第幾名（從 1 開始）。已經標過關係的不猜。
func maybePartner(lp *lang.Pack, convs []*chat.Conv, since int64) map[string]int {
	type tally struct {
		id, rel              string
		all, mine, late, pet int
	}
	at := map[string]*tally{}
	var list []*tally
	mine, late := 0, 0
	for _, c := range convs {
		if c.Room() || c.OnlyMe {
			continue
		}
		t := at[c.Person]
		if t == nil {
			t = &tally{id: c.Person, rel: c.Relation}
			at[c.Person] = t
			list = append(list, t)
		}
		for i := range c.Msgs {
			m := &c.Msgs[i]
			if m.T < since || m.Kind != chat.Text {
				continue
			}
			t.all++
			if strings.ContainsAny(m.Text, lp.PetFirst) && lp.Pet.MatchString(m.Text) {
				t.pet++
			}
			if m.Me {
				t.mine, mine = t.mine+1, mine+1
				if time.UnixMilli(m.T).Hour() < lateTo {
					t.late, late = t.late+1, late+1
				}
			}
		}
	}
	slices.SortStableFunc(list, func(a, b *tally) int { return cmp.Compare(b.all, a.all) })
	share := func(a, b int) float64 { return float64(a) / float64(max(1, b)) * 100 }
	type found struct {
		id          string
		hits, total int
	}
	var out []found
	for i, t := range list {
		if t.rel != "" || t.all < enoughChat {
			continue
		}
		hits := 0
		if i < topChats {
			hits++
		}
		// 跟「其他人」比，不然聊很多的那個人會把平均拉到跟自己一樣
		if usual, his := share(late-t.late, mine-t.mine), share(t.late, t.mine); t.mine >= 50 && his >= 8 && his >= usual*1.5 && his-usual >= 6 {
			hits++
		}
		if t.pet >= 10 && share(t.pet, t.all) >= 1 {
			hits++
		}
		if hits >= 2 {
			out = append(out, found{t.id, hits, t.all})
		}
	}
	slices.SortStableFunc(out, func(a, b found) int { return cmp.Or(cmp.Compare(b.hits, a.hits), cmp.Compare(b.total, a.total)) })
	ranks := map[string]int{}
	for i, f := range out[:min(len(out), maybeMost)] {
		ranks[f.id] = i + 1
	}
	return ranks
}
