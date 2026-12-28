package app

import (
	"slices"

	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/internal/core"
	"dixi/internal/store"
	"dixi/locales"
)

// ---------- 人物 ----------

// PersonOf 和 RelOf 是現在的樣子，不會跟著更新；要跟著更新的用 RelNow。
func (a *App) PersonOf(id string) *store.Person { return FindPerson(a.Folk.Peek(), id) }

func (a *App) RelOf(id string) string { return RelationOf(a.Folk.Peek(), id) }

func (a *App) RelNow(id string) string { return RelationOf(a.Folk.Get(), id) }

func FindPerson(ps []store.Person, id string) *store.Person {
	if i := slices.IndexFunc(ps, func(p store.Person) bool { return p.ID == id }); i >= 0 {
		return &ps[i]
	}
	return nil
}

func RelationOf(ps []store.Person, id string) string {
	if p := FindPerson(ps, id); p != nil {
		return p.Relation
	}
	return ""
}

// Tag 標記關係。標成私密的立刻拿掉，不等重算。
func (a *App) Tag(id, relation string) {
	a.Folk.Update(func(ps []store.Person) []store.Person {
		ps = slices.Clone(ps)
		for i := range ps {
			if ps[i].ID == id {
				ps[i].Relation = relation
			}
		}
		return ps
	})
	if relation == chat.Private {
		a.Edit(func(s *Saved) { s.Without(id) })
		a.Mate.Set(nil)
		a.Leave(id)
	}
	a.Recount(func() error { return a.Core.Tag(id, relation) })
}

// Leave 在正看著的人被拿掉時換頁。
func (a *App) Leave(id string) {
	if a.Who.Peek() == id && a.Page.Peek() == "talk" {
		a.Page.Set("tone")
	}
}

func (a *App) Forget(p store.Person) {
	a.Sure.Set(&Confirm{Title: locales.AppForgetTitle(p.Name), Yes: locales.AppDelete(), Danger: true,
		Text: locales.AppForgetText(p.Msgs, say.Thousands(p.Msgs)),
		Do: func() {
			a.Mate.Set(nil)
			a.Edit(func(s *Saved) { s.Without(p.ID) })
			a.Leave(p.ID)
			a.Recount(func() error { _, err := a.Core.Forget(p.ID); return err })
			a.Mates.Update(func(ms []Saved) []Saved {
				return slices.DeleteFunc(slices.Clone(ms), func(m Saved) bool { return m.Target == p.ID })
			})
			a.Say(locales.AppForgot(p.Name))
		}})
}

// ---------- 做別人的語氣 ----------

// Become 換成做另一個人的語氣，空字串是回到自己。
func (a *App) Become(target string) {
	if a.Busy.Peek() != "" || a.QuizBusy.Peek() || a.Calc.Peek() {
		a.Say(locales.AppBusyWait())
		return
	}
	a.Calm()
	a.ResetChat()
	a.ResetPen()
	a.Err.Set("")
	a.Load(target)
	a.Setting(func(s *core.Settings) { s.Current = target })
	if a.old() {
		a.Recount(func() error { return nil })
	}
}

func (a *App) Imitate(p store.Person) {
	if slices.ContainsFunc(a.Mates.Peek(), func(m Saved) bool { return m.Target == p.ID }) {
		a.Mate.Set(nil)
		a.Become(p.ID)
		return
	}
	a.Sure.Set(&Confirm{Title: locales.AppImitateTitle(p.Name), Yes: locales.AppStart(), Agree: locales.AppImitateAgree(p.Name),
		Text: locales.AppImitateText(),
		Do: func() {
			a.Mate.Set(nil)
			a.Busy.Set(locales.AppFindingTheirs(p.Name))
			a.Part.Set(-1)
			a.Page.Set("chat")
			s, _, _ := a.Core.Load(p.ID) // 還沒有進度，拿到的是空的
			s.Name, s.Masks = p.Name, a.State.Peek().Masks
			go func() {
				r, err := a.Core.Analyze(s)
				if err == nil {
					s.Result = r
					if err = a.Core.Save(s); err == nil {
						err = a.Core.SaveDots(p.ID, r.Dots)
					}
				}
				mates := a.Core.Targets()
				a.Post(func() {
					a.Busy.Set("")
					if err != nil {
						a.Page.Set("tone")
						a.Err.Set(locales.AppNamedError(p.Name, say.Err(err)))
						return
					}
					a.Mates.Set(mates)
					a.Become(p.ID)
				})
			}()
		}})
}
