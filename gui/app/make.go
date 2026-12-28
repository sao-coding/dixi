package app

import (
	"context"
	"errors"
	"fmt"
	"log"

	"dixi/gui/say"
	"dixi/internal/core"
	"dixi/internal/tone"
	"dixi/internal/voice"
	"dixi/locales"
)

// ---------- 產生 ----------

func (a *App) Produce() {
	s := a.State.Peek()
	if a.Busy.Peek() != "" || s.Result == nil {
		return
	}
	if len(s.Examples()) < core.MinExamples {
		a.Err.Set(locales.ErrTooFew(fmt.Sprint(core.MinExamples)))
		return
	}
	a.Asking.Set(false)
	a.write(locales.AppAiReading(), map[bool]string{true: "第一次做", false: "重新做"}[s.Skill == ""], !a.Settings.Peek().NoCheck, func(ctx context.Context, partial func(int)) (string, error) {
		return a.Core.Write(ctx, s, partial)
	})
}

// Revise 把量到的差距交給 AI 改一版，再重新出題。
func (a *App) Revise() {
	s := a.State.Peek()
	if g := s.Gaps(); a.Busy.Peek() == "" && len(g) > 0 {
		a.write(locales.AppAiRevising(), "照差距改的", false, func(ctx context.Context, partial func(int)) (string, error) {
			return a.Core.Revise(ctx, s, s.Skill, g, partial)
		})
	}
}

func (a *App) write(doing, why string, check bool, do func(context.Context, func(int)) (string, error)) {
	a.Calm()
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.Err.Set("")
	a.Part.Set(-1)
	a.Busy.Set(doing)
	a.Page.Set("chat")
	go func() {
		defer cancel()
		out, err := do(ctx, func(n int) {
			a.Post(func() { a.Busy.Set(locales.AppAiWriting(n, fmt.Sprint(n))) })
		})
		a.Post(func() {
			a.Busy.Set("")
			if errors.Is(err, context.Canceled) {
				return
			}
			if err != nil {
				a.Err.Set(say.Err(err))
				return
			}
			a.Edit(func(s *Saved) { s.Adopt(out, why, a.Settings.Peek().WriterModel(), nil) })
			a.Mates.Set(a.Core.Targets())
			a.QuizAt.Set(0)
			a.ResetChat()
			a.RenewPen()
			a.Say(locales.AppMade())
			a.PrepareQuiz(check)
		})
	}()
}

func (a *App) Stop() {
	if a.cancel != nil {
		a.cancel()
	}
}

// Improve 在背景拿 AI 的答案跟本人比，不像就改一版再考一次。真的比較像才換上去。
// 使用者開始猜題、改檔案或重做時就停手。
func (a *App) Improve(round int) {
	s := a.State.Peek()
	if round > core.MaxRounds || len(s.Quiz()) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	me := &cancel
	a.untune = me
	a.Tune.Set(true)
	go func() {
		defer cancel()
		skill, ans, ok, err := a.Core.Better(ctx, s, s.Skill, s.Answers)
		var words []tone.AIWord
		if ok {
			words = a.caught(s, ans)
		}
		a.Post(func() {
			if a.untune != me { // 被叫停的，calm 已經收好了
				return
			}
			a.Tune.Set(false)
			if a.untune = nil; err != nil {
				log.Print(err) // 原本那一版還在用，不用打擾使用者
				return
			}
			if now := a.State.Peek(); !ok || now.Now != s.Now || len(now.Guesses) > 0 {
				return
			}
			a.Edit(func(s *Saved) {
				s.Catch(words)
				s.Adopt(voice.KeepFixes(skill, s.Fixes, s.Masks), "自動改得更像", a.Settings.Peek().WriterModel(), ans)
			})
			a.NewSession()
			a.Say(locales.AppImproved())
			a.Improve(round + 1)
		})
	}()
}

// caught 抓這次考卷裡的 AI 腔；抓不到不影響其他事。
func (a *App) caught(s *Saved, ans map[string][]string) []tone.AIWord {
	words, err := a.Core.Caught(s, ans)
	if err != nil {
		log.Print(err)
	}
	return words
}

// Calm 停下背景的自動修改。
func (a *App) Calm() {
	if a.untune != nil {
		(*a.untune)()
		a.untune = nil
		a.Tune.Set(false)
	}
}

func (a *App) Restore(t int64) {
	a.Calm()
	var err error
	a.Edit(func(s *Saved) { err = s.Restore(t) })
	if err != nil {
		a.Err.Set(say.Err(err))
		return
	}
	a.NewSession()
	a.QuizAt.Set(a.firstUnanswered())
	a.Say(locales.AppRestored())
}

// SetSkill 是使用者自己改檔案；下一句話會用新的內容重新開始。
func (a *App) SetSkill(text string) {
	if text == a.State.Peek().Skill {
		return
	}
	a.Calm()
	a.Edit(func(s *Saved) { s.Skill = text })
	a.NewSession()
}
