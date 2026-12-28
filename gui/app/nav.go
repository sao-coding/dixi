package app

import (
	"slices"

	"dixi/gui/say"
	"dixi/internal/store"
	"dixi/internal/tone"
	"dixi/locales"
)

// Person 是一個聊天對象，和從他那裡挑出來的對話。
type Person struct {
	ID, Name string
	Room     bool        // 群組
	Pairs    []tone.Pair // 由舊到新
}

func PeopleOf(st *Saved) []Person {
	if st.Result == nil {
		return nil
	}
	at := map[string]int{}
	var ps []Person
	for _, p := range st.Result.Examples {
		i, ok := at[p.PartnerID]
		if !ok {
			i = len(ps)
			at[p.PartnerID] = i
			ps = append(ps, Person{ID: p.PartnerID, Name: p.Partner, Room: p.Room})
		}
		ps[i].Pairs = append(ps[i].Pairs, p)
	}
	for _, p := range ps {
		slices.SortFunc(p.Pairs, func(a, b tone.Pair) int { return int((a.T - b.T) / 1000) })
	}
	slices.SortStableFunc(ps, func(a, b Person) int { return int((b.Last().T - a.Last().T) / 1000) })
	return ps
}

// ExamplePeopleCount 數出範例來自幾個人。
func ExamplePeopleCount(exs []tone.Pair) int {
	seen := map[string]bool{}
	for _, p := range exs {
		seen[p.PartnerID] = true
	}
	return len(seen)
}

func (p Person) Last() tone.Pair { return p.Pairs[len(p.Pairs)-1] }

func UsedOf(st *Saved, p Person) (n int) {
	for _, x := range p.Pairs {
		if !st.SkipPairs[x.ID] && !st.SkipPeople[p.ID] {
			n++
		}
	}
	return n
}

// Open 打開跟某個人的對話；沒指定就開最上面那個。
func (a *App) Open(id string) {
	if ps := PeopleOf(a.State.Peek()); id == "" && len(ps) > 0 {
		id = ps[0].ID
	}
	a.Err.Set("")
	a.Who.Set(id)
	a.Page.Set("talk")
}

// DotsOf 是這份結果裡的點。只看朋友或家人時，只留跟那些人說的。
func (a *App) DotsOf(r *tone.Result) []tone.Dot {
	all, whole := a.Dots.Peek(), a.State.Peek().Result
	if whole == nil || a.Kind.Peek() == "" {
		return all
	}
	to := map[int]int{}
	for i, id := range r.DotIDs {
		for k := range whole.DotIDs { // 伺服器的每個頻道編號都一樣，所以要連名稱一起看
			if whole.DotIDs[k] == id && whole.DotNames[k] == r.DotNames[i] {
				to[k] = i
			}
		}
	}
	var out []tone.Dot
	for _, d := range all {
		if i, ok := to[d.Who]; ok {
			d.Who = i
			out = append(out, d)
		}
	}
	return out
}

// Around 打開點到的那一則前後的對話。
func (a *App) Around(person string, d tone.Dot) {
	target := a.State.Peek().Target
	go func() {
		p, err := a.Core.Around(target, person, d)
		a.Post(func() {
			if err != nil {
				a.Say(say.Err(err))
				return
			}
			a.Full.Set(p)
		})
	}()
}

func (a *App) OpenMate(id string) {
	r := a.State.Peek().Result
	if ServerOf(r, id) != nil { // 伺服器有自己的畫面
		a.OpenServer(id, "")
		return
	}
	if i := slices.IndexFunc(r.Stats.People, func(p tone.Person) bool { return p.ID == id }); i >= 0 && r.Stats.Version == tone.StatsVersion {
		a.Mate.Set(&r.Stats.People[i])
		return
	}
	if w := a.PersonOf(id); w != nil && w.Room {
		a.Say(locales.NavNotInGroup())
		return
	}
	a.Say(locales.NavTooLittle())
}

func (a *App) OpenShare(w *store.Person) { a.Share.Set(&Sharing{w}) }

func (a *App) OpenMute(text string) { a.Mute.Set(&Muting{text}) }
