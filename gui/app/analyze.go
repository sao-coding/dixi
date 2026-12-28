package app

import (
	"context"
	"errors"
	"log"
	"slices"

	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/internal/store"
	"dixi/internal/tone"
	"dixi/locales"
)

// ---------- 匯入 ----------

// Analyze 把新的紀錄加進來再算一次。me 不是 nil 時，先改「哪個是你」。
func (a *App) Analyze(paths []string, change func() error) {
	if a.Busy.Peek() != "" || len(paths) == 0 && change == nil {
		return
	}
	s := *a.State.Peek()
	old := s.Result
	a.Calm()
	a.Err.Set("")
	a.Busy.Set(locales.AppReading())
	a.Part.Set(0)
	go func() {
		var got store.Report
		var err error
		if change != nil {
			err = change()
		}
		if err == nil && len(paths) > 0 {
			got, err = a.Core.Import(paths, func(f float64) { a.Post(func() { a.Part.Set(f) }) })
		}
		var r *tone.Result
		var folk []store.Person
		if err == nil {
			a.Post(func() { a.Busy.Set(locales.AppFindingVoice()); a.Part.Set(-1) })
			if change != nil || got.Added > 0 { // 有新的東西，重新挑對話
				s.Repick()
			}
			r, err = a.Core.Analyze(&s)
			if a.Core.Stale(&s) { // 正在做的這個人剛剛自動合併了
				var now *Saved
				if now, _, err = a.Core.Load(a.Core.Settings().Current); err == nil {
					r, err = a.Core.Analyze(now)
				}
			}
			if err == nil {
				folk, err = a.Core.People()
			}
		}
		mates := a.Core.Targets()
		a.Post(func() {
			a.follow()
			a.Busy.Set("")
			a.Settings.Set(a.Core.Settings())
			a.Mates.Set(mates)
			if n := (*tone.NeedMe)(nil); errors.As(err, &n) {
				a.Need.Set(n)
				return
			}
			if n := (*chat.OnlyMine)(nil); errors.As(err, &n) { // 不是出錯，只是還不夠
				a.Sure.Set(&Confirm{Title: locales.AppNeedTheirs(), Text: say.Err(n), Yes: locales.AppHowDownload(), Do: func() { a.Howto.Set(true) }})
				return
			}
			if err != nil {
				a.Err.Set(say.Err(err))
				return
			}
			a.Folk.Set(folk)
			a.Edit(func(s *Saved) {
				for _, p := range paths {
					if !slices.Contains(s.Paths, p) {
						s.Paths = append(slices.Clone(s.Paths), p)
					}
				}
				s.Take(r)
				s.Me, s.Fresh = r.Me, false
				a.Core.Carry(s)
			})
			a.setDots(r.Dots)
			a.warm()
			a.Lit.Set(Lit{})
			a.Find.Set("")
			a.QuizAt.Set(0)
			a.Page.Set("tone")
			if a.Shelf.Peek().Data != nil || a.shelfLoading {
				a.loadShelf()
			}
			if old != nil && len(paths) > 0 {
				msg := locales.AppAdded(got.Added, say.Thousands(got.Added), got.Repeated, say.Thousands(got.Repeated))
				if got.Bad > 0 {
					msg = locales.UiThen(msg, locales.AppBadSpots(got.Bad, say.Thousands(got.Bad)))
				}
				a.Say(msg)
			}
		})
	}()
}

// Hidden 是標成私密的人。剛標、還沒存好的也算。
func (a *App) Hidden() map[string]bool {
	out := map[string]bool{}
	for _, p := range a.Folk.Peek() {
		if p.Relation == chat.Private {
			out[p.ID] = true
		}
	}
	return out
}

// warm 剛分析完，趁紀錄還在記憶體裡，在背景先算好其他頁要看的。又重新分析就換新的來。
func (a *App) warm() {
	if a.warming != nil {
		a.warming()
	}
	ctx, stop := context.WithCancel(context.Background())
	a.warming = stop
	st, hide := a.State.Peek(), a.Hidden()
	go func() {
		defer stop()
		if err := a.Core.Warm(ctx, st, hide); err != nil && !errors.Is(err, context.Canceled) {
			log.Print(err) // 打開那一頁時會再算一次
		}
	}()
}

// Recount 做一件會影響分析的事，再在背景重算。連續改好幾個人只會算一次。
func (a *App) Recount(job func() error) {
	a.jobs = append(a.jobs, job)
	if !a.Calc.Peek() {
		a.Calc.Set(true)
		a.runJobs()
	}
}

func (a *App) runJobs() {
	jobs := a.jobs
	a.jobs = nil
	go func() {
		var errs []error
		for _, j := range jobs {
			errs = append(errs, j())
		}
		folk, err := a.Core.People()
		err = errors.Join(append(errs, err)...)
		mates := a.Core.Targets()
		a.Post(func() {
			a.follow()
			a.Mates.Set(mates)
			if err != nil {
				a.Err.Set(say.Err(err))
			}
			if len(a.jobs) > 0 { // 又改了，晚點一起算
				a.runJobs()
				return
			}
			a.Folk.Set(folk)
			a.Settings.Set(a.Core.Settings())
			if err != nil {
				a.Calc.Set(false)
				return
			}
			s := a.State.Peek()
			go func() {
				r, err := a.Core.Analyze(s)
				now, bad := a.Core.People() // 讀紀錄時可能自動合併了
				a.Post(func() {
					if len(a.jobs) > 0 || a.Core.Stale(s) {
						a.runJobs()
						return
					}
					a.Calc.Set(false)
					a.Settings.Set(a.Core.Settings())
					if bad == nil && len(now) != len(a.Folk.Peek()) {
						a.Folk.Set(now)
					}
					if err != nil {
						a.Err.Set(say.Err(err))
						return
					}
					a.Edit(func(s *Saved) { s.Take(r); s.Fresh = false; a.Core.Carry(s) })
					a.QuizAt.Set(a.firstUnanswered())
					a.setDots(r.Dots)
					a.warm()
					if k := a.Kind.Peek(); k != "" && r.Only(k) == nil {
						a.Kind.Set("")
					}
					if a.Shelf.Peek().Data != nil || a.shelfLoading {
						a.loadShelf()
					}
				})
			}()
		})
	}()
}
