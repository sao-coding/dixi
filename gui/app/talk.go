package app

import (
	"context"
	"log"
	"slices"
	"strings"
	"time"

	"dixi/gui/say"
	"dixi/internal/ai"
	"dixi/internal/chat"
	"dixi/internal/core"
	"dixi/internal/tone"
	"dixi/internal/voice"
	"dixi/locales"

	"github.com/egoist/mygo/ui"
)

var _ = say.Hear(
	say.As("這個對象不能拿來試聊。", say.Just(locales.ChatCannotPretend)),
)

// ---------- 試聊 ----------

func (a *App) CloseSession() {
	a.renew = false
	if s := a.sess; s != nil {
		a.sess = nil
		go s.Close()
	}
}

// NewSession 讓下一句話用新的內容重新開始，正在等的這一句先講完。
func (a *App) NewSession() {
	a.RenewPen()
	if a.Replying.Peek() {
		a.renew = true
		return
	}
	a.CloseSession()
}

func (a *App) ResetChat() {
	a.CloseSession()
	a.pending = ""
	a.Chat.Set(nil)
	a.Replying.Set(false)
}

func (a *App) NewBubble(mine bool, text, they string) *Bubble {
	a.nextID++
	return &Bubble{ID: a.nextID, Mine: mine, Text: ui.NewSignal(text), Done: ui.NewSignal(mine), They: they, Fixed: ui.NewSignal(false), At: time.Now()}
}

// pickCritiqueRefs 挑出給批改迴圈當標準的原話：優先用這一句挑出的參考，沒有就用已審過的範例。
func pickCritiqueRefs(st *Saved, near, plain []tone.Pair) []tone.Pair {
	if len(near) > 0 || len(plain) > 0 {
		out := make([]tone.Pair, 0, len(near)+len(plain))
		out = append(out, near...)
		out = append(out, plain...)
		return out
	}
	return st.Examples()
}

func (a *App) Send() {
	text := strings.TrimSpace(a.Draft.Peek())
	st := a.State.Peek()
	if text == "" || a.Replying.Peek() || st.Skill == "" {
		return
	}
	var history []tone.Turn
	for _, b := range a.Chat.Peek() {
		history = append(history, tone.Turn{Me: !b.Mine, Msgs: strings.Split(b.Text.Peek(), "\n")})
	}
	reply := a.NewBubble(false, "", text)
	a.Chat.Update(func(bs []*Bubble) []*Bubble { return append(slices.Clone(bs), a.NewBubble(true, text, ""), reply) })
	a.Draft.Set("")
	a.Err.Set("")
	a.Replying.Set(true)
	sess, pending, rel, pretendID, set := a.sess, a.pending, a.Rel.Peek(), a.Pretend.Peek(), a.Settings.Peek()
	a.pending = ""
	go func() {
		timeout := 90 * time.Second
		if set.Critique {
			timeout = 150 * time.Second
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		var err error
		var near, plain []tone.Pair
		msg := text
		if pretendID != "" {
			var pTurns []tone.Turn
			var pRel string
			pTurns, pRel, err = a.Core.PretendHistory(st, pretendID, core.PretendTurns)
			if err == nil {
				if pRel != "" {
					rel = pRel
				} else {
					rel = chat.Friend
				}
				if sess == nil && len(pTurns) > 0 {
					history = append(pTurns, history...)
				}
			}
		}
		if err == nil && set.Recall {
			var rerr error
			near, plain, rerr = a.Core.Recall(st, text, rel, 5, 10)
			if rerr != nil {
				log.Print(rerr) // 找不到參考就照常聊
			}
			msg = voice.RecallText(near, plain, st.Masks) + msg
		}
		if err == nil {
			if sh, serr := a.Core.Shape(st); serr != nil {
				log.Print(serr) // 拿不到形狀表就照常聊
			} else {
				msg += voice.CapNote(sh.Draw(rel, voice.Seed(text)), st.WritingLang())
			}
		}
		if err == nil {
			if msg = chat.ApplyMasks(pending+msg, st.Masks); sess == nil {
				for i := range history {
					history[i].Msgs = slices.Clone(history[i].Msgs)
					for j, m := range history[i].Msgs {
						history[i].Msgs[j] = chat.ApplyMasks(m, st.Masks)
					}
				}
				msg = voice.ChatPrompt(chat.ApplyMasks(st.Skill, st.Masks), rel, history, msg, st.WritingLang())
				if sess, err = set.Provider().Start(set.ChatterModel(), ai.NoTools); err == nil {
					s := sess
					a.Post(func() { a.sess = s })
				}
			}
		}
		var out string
		if err == nil {
			out, err = sess.Ask(ctx, msg, func(t string) { a.Post(func() { reply.Text.Set(clean(t)) }) })
		}
		var style *tone.Style
		if st.Result != nil {
			style = &st.Result.Writing.Style
		}
		rewrote := false
		if err == nil {
			out = voice.Tidy(out, style, st.AvoidWords(), st.WritingLang(), true)
			if set.Critique {
				before := out
				refs := pickCritiqueRefs(st, near, plain)
				askOnce := func(ctx context.Context, prompt string) (string, error) {
					return ai.Once(ctx, set.Provider(), set.ChatterModel(), prompt, nil)
				}
				next, used, cerr := voice.CritiqueLoop(ctx, askOnce, text, out, refs, st.Masks, st.WritingLang(), voice.MaxCritiqueRounds)
				if cerr != nil {
					log.Print(cerr) // 批改失敗就保留原本那句回覆
				}
				out = voice.Tidy(next, style, st.AvoidWords(), st.WritingLang(), true)
				if used > 0 && out != before {
					rewrote = true
				}
			}
		}
		a.Post(func() {
			if !slices.Contains(a.Chat.Peek(), reply) { // 中途按了重新開始
				return
			}
			a.Replying.Set(false)
			if err != nil {
				a.CloseSession()
				a.Chat.Update(func(bs []*Bubble) []*Bubble { return slices.Clone(bs[:len(bs)-2]) })
				a.Draft.Set(text)
				a.Err.Set(say.Err(err))
				return
			}
			reply.Text.Set(out)
			reply.Done.Set(true)
			if a.renew || rewrote {
				a.CloseSession()
			}
		})
	}()
}

// clean 去掉空行，一行就是一則訊息。
func clean(s string) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

func (a *App) Fix(b *Bubble, mine string) {
	if mine = clean(mine); mine == "" {
		return
	}
	f := voice.Fix{They: b.They, Mine: mine}
	a.Edit(func(s *Saved) {
		s.Fixes = append(slices.Clone(s.Fixes), f)
		s.Skill = voice.AddFix(s.Skill, f)
	})
	b.Text.Set(mine)
	b.Fixed.Set(true)
	a.Fixing.Set(nil)
	a.RenewPen()
	a.pending += "（剛才對方說「" + f.They + "」時，你真正會回的是：" + strings.ReplaceAll(mine, "\n", "／") + "。之後照這個語氣。）\n"
	a.Say(locales.AppRemembered())
}
