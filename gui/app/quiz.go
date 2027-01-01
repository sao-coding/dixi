package app

import (
	"context"
	"errors"

	"dixi/gui/say"
	"dixi/internal/core"
	"dixi/locales"
)

// ---------- 猜猜看 ----------

func (a *App) firstUnanswered() int {
	s := a.State.Peek()
	q := s.Quiz()
	gs := s.GuessesOf(a.QuizBy.Peek())
	for i, p := range q {
		if _, ok := gs[p.ID]; !ok {
			return i
		}
	}
	return len(q)
}

// StartQuizAs 切換作答者並跳到該作答者第一題還沒答的地方。
func (a *App) StartQuizAs(by string) {
	if by != core.ByFriend {
		by = core.ByMe
	}
	a.QuizBy.Set(by)
	a.QuizAt.Set(a.firstUnanswered())
}

// PrepareQuiz 請 AI 回答考題。check 是接著在背景自動檢查、改得更像。
func (a *App) PrepareQuiz(check bool) {
	s := a.State.Peek()
	if a.QuizBusy.Peek() || s.Skill == "" || len(s.Questions()) == 0 {
		return
	}
	a.Calm()
	a.QuizBusy.Set(true)
	go func() {
		ans, err := a.Core.Answer(context.Background(), s, s.Skill)
		words := a.caught(s, ans)
		a.Post(func() {
			a.QuizBusy.Set(false)
			if now := a.State.Peek(); now.Now != s.Now || now.BatchNo() != s.BatchNo() { // 這段時間換了一版或換了一批題目
				return
			}
			if err != nil {
				a.Err.Set(say.Err(err))
				return
			}
			a.Edit(func(s *Saved) { s.Answered(ans); s.Catch(words) })
			a.QuizAt.Set(0)
			if check {
				a.Improve(1)
			}
		})
	}()
}

// NewQuestions 換一批沒出過的題目，挑好接著請 AI 回答。原本那批的猜測和分數留著。
func (a *App) NewQuestions() {
	s := a.State.Peek()
	if a.Busy.Peek() != "" || a.QuizBusy.Peek() || a.Calc.Peek() || s.Result == nil {
		a.Say(locales.AppBusyWait())
		return
	}
	a.Calm()
	a.QuizBusy.Set(true)
	go func() {
		r, err := a.Core.NewQuestions(s)
		a.Post(func() {
			a.QuizBusy.Set(false)
			if a.State.Peek().Result != s.Result { // 這段時間重算過
				return
			}
			if errors.Is(err, core.ErrNoMore) {
				a.Edit(func(s *Saved) { n := *s.Result; n.More = false; s.Result = &n })
			}
			if err != nil {
				a.Err.Set(say.Err(err))
				return
			}
			a.Edit(func(s *Saved) { s.NewBatch(r) })
			a.QuizAt.Set(0)
			a.PrepareQuiz(false)
		})
	}()
}

func (a *App) Guess(id string, right bool) {
	a.Calm()
	by := a.QuizBy.Peek()
	a.Edit(func(s *Saved) {
		s.RecordGuess(id, by, right)
	})
}
