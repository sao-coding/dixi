package studio

import (
	"context"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"dixi/gui/app"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/ai"
	"dixi/internal/core"
	"dixi/internal/tone"
	"dixi/internal/voice"
	"dixi/internal/webpage"
	"dixi/locales"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 代筆：你就是本人，叫 AI 用你的語氣幫你寫東西。跟試聊各有各的對話。

const maxFiles = 5 // 一次最多附幾個檔案

// ghostOn 是現在是不是在代筆。學別人語氣時只有試聊。
func ghostOn(a *app.App) bool { return a.Pen.Mode.Get() == 1 && a.State.Get().Target == "" }

// pickFiles 開視窗選檔案。
func pickFiles(a *app.App) {
	go func() {
		ps, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: locales.WritePickTitle(), Multiple: true, Filters: []mygo.FileFilter{
			{Name: locales.WriteTextFiles(), Extensions: []string{"md", "txt", "go", "json", "csv", "yaml", "yml", "toml", "js", "ts", "py", "html", "css", "log"}},
			{Name: locales.WriteAllFiles(), Extensions: []string{"*"}},
		}})
		a.Post(func() {
			if err != nil {
				a.Err.Set(locales.WritePickFailed(say.Err(err)))
				return
			}
			addFiles(a, ps)
		})
	}()
}

// addFiles 把檔案加到待送出的清單；不能收的說明原因，其他照收。
func addFiles(a *app.App, paths []string) {
	fs := slices.Clone(a.Pen.Files.Peek())
	var why []string
	for _, p := range paths {
		f, err := voice.ReadTextFile(p)
		switch {
		case err != nil:
			why = append(why, say.Err(err))
		case len(fs) >= maxFiles:
			why = append(why, locales.WriteMaxFiles(maxFiles, fmt.Sprint(maxFiles)))
		default:
			fs = append(fs, f)
		}
	}
	a.Pen.Files.Set(fs)
	a.Err.Set(strings.Join(slices.Compact(why), locales.WriteWhySep()))
}

// WriteFor 送出代筆的要求。
func WriteFor(a *app.App) { askPen(a, false) }

// askPen 送出去寫。第一次附檔案送出前先提醒。versus 是要做盲測。
func askPen(a *app.App, versus bool) {
	p := a.Pen
	if p.Replying.Peek() || a.State.Peek().Skill == "" || strings.TrimSpace(p.Draft.Peek()) == "" && len(p.Files.Peek()) == 0 {
		return
	}
	if len(p.Files.Peek()) > 0 && !p.Told {
		a.Sure.Set(&app.Confirm{Title: locales.WriteSendsFiles(), Text: locales.WriteSendsFilesText(), Yes: locales.WriteSendOk(), Do: func() {
			p.Told = true
			sendPen(a, "", versus)
		}})
		return
	}
	sendPen(a, "", versus)
}

// asked 是最後一則正在等你回答的問題，沒有就是 nil。
func asked(p *app.Pen, bs []*app.Bubble) *app.Bubble {
	if n := len(bs); n > 0 && bs[n-1].Piece != nil && len(bs[n-1].Piece.Asks) > 0 {
		return bs[n-1]
	}
	return nil
}

// ghostMsg 是一則往來要給 AI 看的樣子。
func ghostMsg(b *app.Bubble) voice.GhostMsg {
	m := voice.GhostMsg{AI: !b.Mine, Text: b.Text.Peek(), Files: b.Files}
	if b.Mine {
		m.Files = slices.Concat(b.Files, b.Pages.Peek())
		if b.Piece != nil {
			m.Text = b.Piece.Said
		}
	} else if b.Piece != nil {
		m.Ask = len(b.Piece.Asks) > 0
		if d := b.Piece.Draft.Peek(); d != nil { // 正在看初稿也一樣，接下去的是改好的那一版
			m.Text = d.Text
		}
	}
	return m
}

// filesOnly 是只附檔案、沒打字時替你說的話。它會送給 AI，所以保持原樣，畫面上才換字。
const filesOnly = "照附的檔案寫。"

// sendPen 送出一輪。skip 不是空的，就是按了「跳過」：畫面上顯示它，不動輸入框。
func sendPen(a *app.App, skip string, versus bool) {
	p := a.Pen
	st := a.State.Peek()
	draft, files := p.Draft.Peek(), p.Files.Peek()
	text := strings.TrimSpace(draft)
	if skip != "" {
		text, files = skip, nil
	} else if text == "" {
		if len(files) == 0 {
			return
		}
		text = filesOnly
	}
	job := core.Job{Place: p.Where()}
	for _, b := range p.Chat.Peek() {
		job.History = append(job.History, ghostMsg(b))
	}
	if q := asked(p, p.Chat.Peek()); q != nil {
		versus = versus || q.Piece.Versus // 問之前就說要盲測的
	}
	ask := a.NewBubble(true, text, "")
	ask.Files = files
	urls := webpage.Find(text)
	loading := make([]voice.Attach, len(urls))
	for i, u := range urls {
		loading[i] = voice.Attach{Name: u, Web: true, Size: -1} // -1 是還在讀
	}
	ask.Pages = ui.NewSignalFunc(loading, nil)
	if skip != "" {
		ask.Piece = &app.Piece{Said: voice.SkipAsk}
	} else {
		p.Draft.Set("")
		p.Files.Set(nil)
	}
	reply := a.NewBubble(false, "", "")
	reply.Piece = app.NewPiece()
	reply.Piece.Versus = versus
	if versus {
		reply.Piece.Doing.Set(locales.WriteBoth())
	}
	p.Chat.Update(func(bs []*app.Bubble) []*app.Bubble { return append(slices.Clone(bs), ask, reply) })
	p.Replying.Set(true)
	a.Err.Set("")
	sess, set := p.Sess, a.Settings.Peek()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	p.Cancel = cancel
	p.Fixing = false
	p.Run++
	run := p.Run
	// 這一輪還算不算數：按了停止或重新開始就不算。
	live := func() bool { return p.Run == run }
	// end 是這一輪有結果了。出錯就收回來，打的字放回去。
	end := func(err error, ok func()) {
		a.Post(func() {
			if !live() {
				return
			}
			p.Replying.Set(false)
			if err != nil {
				a.ClosePen()
				a.UnsendPen(draft, files)
				a.Err.Set(say.Err(err))
				return
			}
			ok()
			reply.Piece.Doing.Set("")
			reply.Done.Set(true)
			if p.Renew {
				a.ClosePen()
			}
		})
	}
	go func() {
		defer cancel()
		var err error
		var pages []voice.Attach
		for _, u := range urls {
			pages = append(pages, webpage.Read(ctx, u))
		}
		if len(pages) > 0 {
			a.Post(func() { ask.Pages.Set(pages) })
		}
		job.Msg = voice.GhostMsg{Text: text, Files: slices.Concat(files, pages)}
		if skip != "" {
			job.Msg.Text = voice.SkipAsk
		}
		if len(job.History) == 0 && voice.Thin(job.Msg, job.Place, st.WritingLang()) { // 只有題目：先問出只有本人知道的事
			qs, err := a.Core.AskFirst(ctx, st, job)
			end(err, func() {
				reply.Piece.Asks = qs
				reply.Text.Set(strings.Join(qs, "\n"))
			})
			return
		}
		if versus {
			m, err := a.Core.Trial(ctx, st, job)
			end(err, func() {
				a.ClosePen() // 盲測是另外開的對話，下一句從頭帶起
				reply.Piece.Match.Set(&app.Contest{Match: m, Place: job.Place, Reply: reply, Pick: ui.NewSignal("")})
				p.Trial.Set(reply.Piece.Match.Peek())
			})
			return
		}
		recall := ""
		if set.Recall {
			near, plain, err := a.Core.Recall(st, job.Msg.Text, "", 5, 10)
			if err != nil {
				log.Print(err) // 找不到參考就照常寫
			}
			recall = voice.GhostRecallText(near, plain, st.Masks)
		}
		msg := recall + voice.GhostMessage(job.Msg, st.Masks)
		if sess == nil {
			msg = st.Opening(job, recall)
			if sess, err = set.Provider().Start(set.WriterModel(), ai.NoTools); err == nil {
				x := sess
				a.Post(func() {
					if live() {
						p.Sess = x
					} else {
						go x.Close()
					}
				})
			}
		}
		var out string
		if err == nil {
			out, err = sess.Ask(ctx, msg, func(t string) {
				a.Post(func() {
					if live() {
						reply.Text.Set(strings.TrimSpace(t))
					}
				})
			})
		}
		if err != nil {
			end(err, nil)
			return
		}
		a.Post(func() {
			if live() {
				p.Fixing = true
				reply.Text.Set(strings.TrimSpace(out))
			}
		})
		d, err := a.Core.Polish(ctx, st, out, job, func(n int) {
			a.Post(func() {
				if live() {
					reply.Piece.Doing.Set(locales.WriteFixing(n, fmt.Sprint(n)))
				}
			})
		})
		if err != nil {
			log.Print(err) // 沒改成，初稿照樣能用
		}
		end(nil, func() {
			p.Fixing = false
			reply.Piece.Draft.Set(&d)
			reply.Text.Set(d.Text)
			if d.Text != d.First { // 那段連線只看過初稿，下一句要拿改好的這一版接下去
				a.ClosePen()
			}
		})
	}()
}

// ---------- 畫面 ----------

// modeRow 是試聊和代筆的切換，旁邊一句話講現在這個是做什麼的。
func modeRow(a *app.App) {
	ui.Show(func() bool { return a.State.Get().Target == "" }, func() {
		ui.Row().Style(s.Padding(10, 20), s.Gap(12), s.Align(s.Center), s.NoShrink(true), s.BorderWidth(0, 0, 1, 0), look.Line).Children(func() {
			look.Pills(a.Pen.Mode, locales.WriteMode(), []string{locales.WriteModeChat(), locales.WriteModeWrite()}, "message-circle", "pen-line")
			ui.Text(func() string {
				if a.Pen.Mode.Get() == 1 {
					return locales.WriteModeWriteTip()
				}
				return locales.WriteModeChatTip()
			}).Style(look.Rest, look.Muted, s.FontSize(13), s.LineHeight(1.5))
		})
	})
}

// placePick 是要發在哪裡，一開始就先選。
func placePick(a *app.App) {
	p := a.Pen
	ui.Row().Role(ui.RoleRadioGroup).Label(locales.WriteWhere()).Style(look.Wrap, s.Justify(s.Center), s.MaxWidth(440), s.Margin(14, 0, 0, 0)).Children(func() {
		for _, x := range tone.Places {
			on := func() bool { return p.Place.Get() == x.ID }
			look.Act(s.Of(look.Chip, s.When(on, s.Of(s.Background(s.Palette.Text), s.TextColor(s.Palette.Background), s.Hover(s.Background(s.Palette.Text))))), placeName(x), "").OnClick(func() { p.Place.Set(x.ID) })
		}
	})
	ui.Text(func() string { return placeAbout(tone.PlaceOf(p.Place.Get())) }).Style(look.Muted, s.FontSize(13), s.LineHeight(1.5), s.TextAlign(s.Center), s.Margin(8, 0, 0, 0))
}

func writeRoom(a *app.App) {
	p := a.Pen
	ui.Watch(p.Place.Get, func(now, _ string) {
		a.Setting(func(x *core.Settings) { x.Place = now })
		a.RenewPen()
	})
	var list *ui.ListElement[*app.Bubble, int]
	ui.Show(func() bool { return len(p.Chat.Get()) == 0 }, func() {
		ui.Column().Style(look.Rest, s.Align(s.Center), s.Justify(s.Center), s.Gap(4), s.Padding(12, 24)).Children(func() {
			ui.Box().Style(s.Margin(0, 0, 10, 0)).Children(func() { look.MyFace(56) })
			ui.Text(locales.WriteAsk()).Style(look.H1)
			look.Para(locales.WriteAskSub()).Style(look.Muted, s.TextAlign(s.Center))
			placePick(a)
			ui.Show(func() bool { st := a.State.Get(); return !voice.HasWriting(st.Skill) && len(st.Writing().Tellings) > 0 }, func() {
				look.Para(locales.WriteNoTellings()).Style(look.Muted, look.Tiny, s.TextAlign(s.Center), s.MaxWidth(400), s.Margin(12, 0, 0, 0))
			})
		})
	}, func() {
		list = ui.List(p.Chat, func(b *app.Bubble) int { return b.ID }, func(b *app.Bubble, _ ui.ListRow) { penRow(a, b) }).RowStyle(s.Padding(8, 20)).Style(look.Rest)
		l := list
		a.C.After(30*time.Millisecond, func() { // 切回來時停在最下面
			if n := len(p.Chat.Peek()); n > 0 && l.Valid() {
				l.ScrollTo(n-1, s.End)
			}
		})
	})
	ui.Watch(func() string { // 有新內容就捲到最下面
		bs := p.Chat.Get()
		if len(bs) == 0 {
			return ""
		}
		return fmt.Sprint(len(bs), len(bs[len(bs)-1].Text.Get()), bs[len(bs)-1].Done.Get())
	}, func(_, _ string) {
		if n := len(p.Chat.Peek()); n > 0 && list != nil && list.Valid() {
			list.ScrollTo(n-1, s.End)
		}
	})
	composer(a)
}

// fileCard 是一個附檔：名稱、大小；remove 不是 nil 就可以拿掉。
func fileCard(f voice.Attach, remove func()) {
	ui.Row().Style(s.Gap(9), s.Align(s.Center), s.Padding(6, 6, 6, 11), s.Radius(10), s.BorderWidth(1), look.Line, s.Background(s.Palette.Background), s.MaxWidth(260)).Children(func() {
		ui.Box().Style(look.Muted, s.NoShrink(true)).Children(func() { look.Icon("file-text", 18) })
		ui.Column().Style(s.MinWidth(0), s.Padding(0, 6, 0, 0)).Children(func() {
			ui.Text(f.Name).Style(look.One, look.Bold, s.FontSize(13), s.LineHeight(1.45))
			ui.Text(say.Ours(voice.SizeName(f.Size))).Style(look.Muted, look.Tiny)
		})
		if remove != nil {
			ui.ButtonBase().Label(locales.WriteRemoveNamed(f.Name)).Tooltip(locales.WriteRemove()).Style(look.Ghost, s.Width(28), s.Height(28), s.Padding(0)).OnClick(remove).Children(func() { look.Icon("x", 15) })
		}
	})
}

// pageCard 是貼的網址有沒有讀到。讀不到要明講，不能讓人以為 AI 看過了。
func pageCard(p voice.Attach) {
	_, short, _ := strings.Cut(p.Name, "://")
	if p.Why != "" {
		ui.Column().Style(look.WarnBox, s.Gap(2), s.Padding(9, 13), s.MaxWidth(440)).Children(func() {
			ui.Text(locales.WriteUrlFailed()).Style(look.Bold, s.FontSize(13))
			ui.Text(short).Style(look.Muted, look.Tiny, look.One)
			ui.Text(locales.WriteUrlWhy(say.Ours(p.Why))).Style(s.FontSize(13), s.LineHeight(1.55))
		})
		return
	}
	ui.Row().Style(s.Gap(7), s.Align(s.Center), s.MaxWidth(440), look.Muted, look.Tiny).Children(func() {
		look.Icon("link", 13)
		if p.Size < 0 {
			ui.Text(locales.WriteUrlReading(short)).Style(look.One)
		} else {
			ui.Text(locales.WriteUrlRead(short, say.Ours(voice.SizeName(p.Size)))).Style(look.One)
		}
	})
}

// composer 是代筆的輸入框：可以打很多行、貼長文、加檔案。
func composer(a *app.App) {
	p := a.Pen
	empty := func() bool {
		return p.Replying.Get() || strings.TrimSpace(p.Draft.Get()) == "" && len(p.Files.Get()) == 0
	}
	ui.Column().Style(s.Padding(8, 16, 16, 16), s.NoShrink(true)).Children(func() {
		ui.Column().Style(s.Radius(18), s.Background(look.Them), s.Padding(10, 10, 8, 10), s.Gap(6)).Children(func() {
			ui.Show(func() bool { return len(p.Files.Get()) > 0 }, func() {
				ui.Row().Style(look.Wrap, s.Padding(0, 2)).Children(func() {
					ui.Dynamic(func() {
						for i, f := range p.Files.Get() {
							fileCard(f, func() { p.Files.Set(slices.Delete(slices.Clone(p.Files.Peek()), i, i+1)) })
						}
					})
				})
			})
			in := ui.TextAreaBase(p.Draft)
			in.Placeholder(func() string {
				bs := p.Chat.Get()
				if n := len(bs); n > 0 {
					bs[n-1].Done.Get() // 問題是後來才到的，到了要跟著換
				}
				if asked(p, bs) != nil {
					return locales.WriteHintAnswer()
				}
				if len(bs) > 0 {
					return locales.WriteHintRevise()
				}
				return placeHint(tone.PlaceOf(p.Place.Get()))
			}).Lines(1, 6).OnTextKey(func(k ui.TextKey) bool {
				if k.Key != ui.KeyEnter || k.Mods != 0 {
					return false
				}
				WriteFor(a)
				return true
			})
			in.Label(locales.WriteInput())
			in.Style(s.Width(s.Fill), s.FontSize(15), s.LineHeight(1.5), s.Padding(2, 8), s.Background(s.Transparent))
			in.Focus()
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ids := make([]string, len(tone.Places))
				for i, x := range tone.Places {
					ids[i] = x.ID
				}
				ui.SelectNamed(p.Place, ids, func(id string) string { return placeName(tone.PlaceOf(id)) }).Label(locales.WriteWhere()).Style(s.Width(112), s.Height(30), s.FontSize(13), s.NoShrink(true))
				ui.Show(func() bool { return a.C.Size().Get().Width >= 1100 }, func() {
					look.Act(s.Of(look.Ghost, s.Height(30), s.FontSize(13)), locales.WriteAddFile(), "plus").OnClick(func() { pickFiles(a) })
				}, func() {
					look.Tool(locales.WriteAddFile(), "plus").Style(s.Width(30), s.Height(30)).OnClick(func() { pickFiles(a) })
				})
				look.Act(s.Of(look.Ghost, s.Height(30), s.FontSize(13)), locales.WriteBlind(), "").Tooltip(locales.WriteBlindTip()).Disabled(empty).OnClick(func() { askPen(a, true) })
				ui.Box().Style(look.Rest)
				ui.Show(p.Replying, func() {
					look.Act(s.Of(look.Ghost, s.Height(30), s.FontSize(13)), locales.WriteStop(), "").OnClick(a.StopPen)
				})
				ui.ButtonBase().Label(locales.WriteSend()).Tooltip(locales.WriteSendTip()).Disabled(empty).OnClick(func() { WriteFor(a) }).Style(s.Width(34), s.Height(34), s.Radius(17), s.NoShrink(true), s.Background(s.Palette.Text), s.TextColor(s.Palette.Background), s.Align(s.Center), s.Justify(s.Center), look.Press).Children(func() { look.Icon("arrow-up", 18) })
			})
		})
	})
}

// asShown 是你交代的那一則在畫面上的樣子：程式替你說的那兩句跟著介面語言。
func asShown(b *app.Bubble) string {
	switch t := b.Text.Get(); {
	case b.Piece != nil:
		return locales.WriteSkip()
	case t == filesOnly:
		return locales.WriteFilesOnly()
	default:
		return t
	}
}

func penRow(a *app.App, b *app.Bubble) {
	in := s.Of()
	if time.Since(b.At) < time.Second {
		in = look.BubbleIn
	}
	if b.Mine { // 你交代的事
		ui.Column().Style(in, s.Width(s.Fill), s.Align(s.End), s.Gap(6)).Children(func() {
			for _, f := range b.Files {
				fileCard(f, nil)
			}
			ui.Text(func() string { return asShown(b) }).Selectable().Style(look.Bub)
			ui.Dynamic(func() {
				for _, p := range b.Pages.Get() {
					pageCard(p)
				}
			})
		})
		return
	}
	// 成品是一張紙，不是聊天泡泡：長文章整片橘色沒辦法讀，橘色留給旁邊的你。
	ui.Row().Style(in, s.Width(s.Fill), s.Gap(10), s.Align(s.Start)).Children(func() {
		ui.Box().Style(s.Padding(5, 0, 0, 0)).Children(func() { look.MyFace(28) })
		ui.Column().Style(look.Rest, s.Align(s.Start)).Children(func() {
			pieceView(a, b)
		})
	})
}
