package app

import (
	"dixi/locales"
	"maps"
	"slices"

	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/tone"

	"github.com/egoist/mygo/ui"
)

// Server 是伺服器那一頁的狀態。去看完整對話再回來，還在同一個頻道、同一個位置。
type Server struct {
	Tab  string             // 「對象」選了哪一種，回來時還在那裡
	ID   *ui.Signal[string] // 哪個伺服器
	Ch   *ui.Signal[string] // 哪個頻道，空的是整個伺服器
	Got  *ui.Signal[*ServerSpot]
	Slow *ui.Signal[bool]
	Off  *ui.Signal[map[string]bool] // 剛按的開關，重算好之前先照這個畫
	List *ui.ScrollState
	Body *ui.ScrollState
	keep map[string]*ServerSpot // 看過的頻道，紀錄一變就丟掉
	of   *tone.Result
	Run  int
}

// ServerSpot 是算好的一個頻道。channel 是清單上的那一個，整個伺服器就是空的。
type ServerSpot struct {
	Key     string
	Server  *tone.Person
	Channel tone.Channel
	*tone.Spot
	Of  *tone.Result // 照哪一次的結果算的
	Err string
}

func newGuild() *Server {
	return &Server{ID: ui.NewSignal(""), Ch: ui.NewSignal(""), Got: ui.NewSignal[*ServerSpot](nil), Slow: ui.NewSignal(false), Off: ui.NewSignalFunc(map[string]bool{}, nil),
		List: ui.NewScrollState(), Body: ui.NewScrollState()}
}

func ServerOf(r *tone.Result, id string) *tone.Person {
	if r != nil {
		for i := range r.Stats.People {
			if p := &r.Stats.People[i]; p.ID == id && say.HasChannels(p) {
				return p
			}
		}
	}
	return nil
}

// OpenServer 打開伺服器的一個頻道，channel 空的是整個伺服器。
func (a *App) OpenServer(id, channel string) {
	g := a.Server
	if g.ID.Peek() != id {
		g.List = ui.NewScrollState()
	}
	g.Tab = "server"
	g.ID.Set(id)
	a.Mate.Set(nil)
	a.ToChannel(channel)
	a.Err.Set("")
	a.Page.Set("server")
}

// ToChannel 換到另一個頻道。
func (a *App) ToChannel(channel string) {
	g := a.Server
	g.Ch.Set(channel)
	if x := g.Got.Peek(); x == nil || x.Key != g.Key() {
		g.Got.Set(nil)
		g.Body = ui.NewScrollState()
	}
	if a.Page.Peek() == "server" {
		a.LoadSpot()
	}
}

func (g *Server) Key() string { return g.ID.Peek() + "/" + g.Ch.Peek() }

// CountChannel 決定一個頻道要不要算進統計。
func (a *App) CountChannel(c tone.Channel, count bool) {
	g := a.Server
	n := maps.Clone(g.Off.Peek())
	n[c.ID] = !count
	g.Off.Set(n)
	a.Recount(func() error { return a.Core.Channel(c.ID, !count) })
	if count {
		a.Say(locales.ServerBackIn(say.ChanName(&c)))
	} else {
		a.Say(locales.ServerLeftOut(say.ChanName(&c)))
	}
}

// LoadSpot 在背景算現在這個頻道。重算的時候先留著舊的，算好才換。
func (a *App) LoadSpot() {
	g, st := a.Server, a.State.Peek()
	g.Run++
	run, key, channel := g.Run, g.Key(), g.Ch.Peek()
	p := ServerOf(st.Result, g.ID.Peek())
	if p == nil {
		return
	}
	if g.of != st.Result {
		g.of, g.keep = st.Result, map[string]*ServerSpot{}
	}
	if x := g.keep[key]; x != nil {
		g.Slow.Set(false)
		g.Got.Set(x)
		a.Settled()
		return
	}
	x := &ServerSpot{Key: key, Server: p, Of: st.Result}
	if channel != "" {
		i := slices.IndexFunc(p.Channels, func(c tone.Channel) bool { return c.ID == channel })
		if i < 0 {
			a.ToChannel("")
			return
		}
		x.Channel = p.Channels[i]
	}
	a.C.After(200*look.Ms, func() { // 一下子就好的不用說
		if run == g.Run {
			g.Slow.Set(true)
		}
	})
	go func() {
		r, err := a.Core.Spot(st.Target, p.ID, channel, st.Result.Since)
		if x.Spot = r; err != nil {
			x.Err = locales.ServerRecordFail(say.Err(err))
		}
		a.Post(func() {
			if run != g.Run {
				return
			}
			g.Run++ // 上面那個「正在翻」不用再出現
			g.Slow.Set(false)
			if err == nil {
				g.keep[key] = x
			}
			g.Got.Set(x)
			a.Settled()
		})
	}()
}

// Settled 在畫面換成重算好的結果之後，就不用再記著剛按的開關。
// 早一步丟掉的話，「關掉了」那塊會閃一下不見。
func (a *App) Settled() {
	if x := a.Server.Got.Peek(); !a.Calc.Peek() && x != nil && x.Of == a.State.Peek().Result {
		a.Server.Off.Set(map[string]bool{})
	}
}
