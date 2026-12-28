package tone

import (
	"cmp"
	"fmt"
	"slices"

	"dixi/internal/chat"
	"dixi/internal/lang"
)

// 說話習慣可以只看其中一種。跟朋友、家人、同事一樣放在 Result.Rel 裡，兩種都有才會出現。
const (
	Solo  = "solo"
	Rooms = "rooms"
)

// Usual 是你在這份結果裡平均怎麼講話，算法跟 Person 的一樣。
type Usual struct {
	N     int     `json:"n"`
	Len   float64 `json:"len"`
	Burst float64 `json:"burst"`
	Emoji float64 `json:"emoji"`
}

// Older 是分析範圍以外、更早的文字訊息，沒有算進來。
type Older struct {
	People int `json:"people,omitempty"` // 有幾個對象只在更早以前聊過，畫面上完全看不到
	Mine   int `json:"mine,omitempty"`
	All    int `json:"all,omitempty"` // 包含你說的
}

// RoomInfo 是群組才有的。
type RoomInfo struct {
	Members  int       `json:"members,omitempty"`  // 有幾個人，包含你。伺服器只算說過話的
	Rank     int       `json:"rank,omitempty"`     // 你的話量排第幾
	Speakers int       `json:"speakers,omitempty"` // 這段時間有幾個人說過話
	Talk     []Talker  `json:"talk,omitempty"`     // 話多的在前面，最多 maxTalk 個，你一定在裡面
	Channels []Channel `json:"channels,omitempty"`
}

const maxTalk = 30

type Talker struct {
	Name string `json:"name"`
	N    int    `json:"n"`
	Me   bool   `json:"me,omitempty"`
}

// Channel 是伺服器裡的一個頻道。
type Channel struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Folder string `json:"folder,omitempty"` // 分類，討論串是它所在的頻道
	Type   string `json:"type,omitempty"`
	Mine   int    `json:"mine"`
	All    int    `json:"all"`
	Off    bool   `json:"off,omitempty"`
	Alone  int    `json:"alone,omitempty"` // Mine 裡有幾則不知道別人說了什麼
	Lost   bool   `json:"lost,omitempty"`  // 匯入時還沒有記名稱，Name 是編號
}

// Share 是整個群組的話裡，你佔百分之幾。只有你說的話不算，那不是別人沒說話。
func (p Person) Share() float64 { return percent(p.Mine-p.Alone, p.Mine-p.Alone+p.Theirs) }

// OnlyMe 是這個對象只有你說的話，沒有對方的。
func (p Person) OnlyMe() bool { return p.Theirs == 0 && p.Alone > 0 && p.Alone == p.Mine }

// OnlyMe 是這個頻道只有你說的話。
func (c Channel) OnlyMe() bool { return c.Alone > 0 && c.Alone == c.All }

const perRoom = 10

// speakers 決定「別人」怎麼分：一個人算一份，不管在幾個群組遇到，也不管是不是另外有一對一。
// 群組不是一個人，所以拆開來算，而且每個群組只取話最多的幾個，免得一個大伺服器蓋過所有認識的人。
// 回傳空字串的就不拿來比。
func speakers(convs [][]*chat.Conv) func(c *chat.Conv, who string) string {
	owner := map[string]string{} // 在一對一裡出現過的，用那個人的編號
	for _, cs := range convs {
		for _, c := range cs {
			if c.Room() {
				continue
			}
			for i, m := range c.Msgs {
				if !m.Me && m.Who != "" && (i == 0 || c.Msgs[i-1].Who != m.Who) {
					owner[c.Source+"|"+m.Who] = c.Person
				}
			}
		}
	}
	key := func(c *chat.Conv, who string) string {
		k := c.Source + "|" + who
		if p := owner[k]; p != "" {
			return p
		}
		return k
	}
	loud := map[string]map[string]bool{}
	for _, cs := range convs {
		if !cs[0].Room() {
			continue
		}
		n := map[string]int{}
		for _, c := range cs {
			for _, m := range c.Msgs {
				if !m.Me && m.Kind == chat.Text && m.Who != "" {
					n[key(c, m.Who)]++
				}
			}
		}
		top := map[string]bool{}
		for _, k := range chat.ByCount(n)[:min(len(n), perRoom)] {
			top[k] = true
		}
		loud[cs[0].Person] = top
	}
	return func(c *chat.Conv, who string) string {
		if !c.Room() {
			return c.Person
		}
		if k := key(c, who); who != "" && loud[c.Person][k] {
			return k
		}
		return ""
	}
}

const myself = "\x00" // 你。兩個平台上你的名字可能不一樣，所以不用名字

// rank 照每個人說了幾則排名次。
func (r *RoomInfo) rank(who map[string]int, c *chat.Conv) {
	r.Speakers = len(who)
	for k, n := range chat.ByCount(who) {
		t := Talker{Name: c.Nick(n), N: who[n]}
		if n == myself {
			t.Name, t.Me, r.Rank = "你", true, k+1
		}
		if len(r.Talk) < maxTalk || t.Me {
			r.Talk = append(r.Talk, t)
		}
	}
}

// fillRooms 補上群組才有的數字、更早還有幾則沒算，和你在群組跟平常一對一差在哪。
// all 包含使用者關掉的頻道；solo 是只看一對一的結果，沒有就是 nil。
func (st *Stats) fillRooms(lp *lang.Pack, all [][]*chat.Conv, me map[string]string, since int64, solo *Slice) {
	at := map[string]int{}
	for i, p := range st.People {
		at[p.ID] = i
	}
	for _, cs := range all {
		c := cs[0]
		var old Older
		var media, sys int
		who := map[string]int{} // 每個人說了幾則
		var info RoomInfo
		members := map[string]bool{}
		off := 0
		for k, c := range cs {
			ch := Channel{ID: c.ID, Name: c.Channel, Folder: c.Folder, Type: c.Type, Off: c.Off, Lost: c.Channel == ""}
			if ch.Lost {
				ch.Name = fmt.Sprintf("頻道 %d", k+1)
			}
			for _, m := range c.Msgs {
				if m.T >= since && !c.Off {
					switch m.Kind {
					case chat.Media:
						media++
					case chat.System:
						sys++
					}
				}
				if m.Kind != chat.Text {
					continue
				}
				if !c.Off {
					if old.All++; m.Me {
						old.Mine++
					}
				}
				if m.T < since {
					continue
				}
				if ch.All++; m.Me {
					ch.Mine++
				}
				if c.OnlyMe {
					ch.Alone++
					continue
				}
				if !c.Off && c.Room() {
					if m.Me { // 兩個平台上你的名字可能不一樣
						who[myself]++
					} else {
						who[m.Who]++ // Discord 的暱稱會撞名，所以用全名分開算
					}
				}
			}
			for _, p := range c.People {
				if members[p] = true; p == me[c.Source] {
					delete(members, p)
					members[myself] = true
				}
			}
			if c.Off {
				off++
			}
			if i := slices.IndexFunc(info.Channels, func(x Channel) bool { return x.ID == ch.ID }); i >= 0 { // 同一個頻道，拆成有別人和只有你的兩段
				x := &info.Channels[i]
				x.Mine, x.All, x.Alone = x.Mine+ch.Mine, x.All+ch.All, x.Alone+ch.Alone
			} else if c.Server() {
				info.Channels = append(info.Channels, ch)
			}
		}
		i, ok := at[c.Person]
		if !ok && off > 0 { // 頻道全關掉了也要留在畫面上，才開得回來
			i, ok = len(st.People), true
			st.People = append(st.People, Person{ID: c.Person, Name: c.Name, Source: c.Source, Room: true, Wait: -1, Start: -1, Mate: Mate{Alike: -1, TheirWait: -1}})
		}
		if !ok {
			if old.Mine >= minPerson || c.Room() && old.Mine > 0 {
				st.Older.People++
				st.Older.Mine, st.Older.All = st.Older.Mine+old.Mine, st.Older.All+old.All
			}
			continue
		}
		p := &st.People[i]
		p.Media, p.System = media, sys
		if p.Older = (Older{Mine: old.Mine - p.Mine, All: old.All - p.Mine - p.Theirs}); !p.Room {
			continue
		}
		slices.SortStableFunc(info.Channels, func(a, b Channel) int { return cmp.Or(cmp.Compare(b.Mine, a.Mine), cmp.Compare(b.All, a.All)) })
		info.Members = len(members)
		info.rank(who, cs[0])
		p.RoomInfo = info
		if solo == nil || p.Mine < minMate || solo.Stats.Usual.N < minMate {
			continue
		}
		usual := make([]float64, len(solo.Profile.Rates))
		for f, r := range solo.Profile.Rates {
			usual[f] = r.Me
		}
		p.Mate.Diffs, _ = differ(lp, p.Mate.rates, usual, float64(p.Mine), float64(solo.Profile.Mine))
	}
}
