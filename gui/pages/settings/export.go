package settings

import (
	"context"
	"dixi/locales"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"dixi/gui/app"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/internal/chatfile"
	"dixi/internal/core"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 把聊天紀錄存出去 ----------

// askWhere 問要存在哪裡，沒有選就是空的。folder 是要好幾個檔案，選的是放在哪個資料夾裡。
var askWhere = func(name string, folder bool) (string, error) {
	if !folder {
		ext := strings.TrimPrefix(filepath.Ext(name), ".")
		return mygo.Dialog.Save(mygo.SaveDialogOptions{Title: locales.ExportTitle(), DefaultPath: name, Filters: []mygo.FileFilter{{Name: locales.ExportFileType(ext), Extensions: []string{ext}}}})
	}
	ps, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: locales.ExportFolder(), Directory: true, CreateDirectories: true})
	if err != nil || len(ps) == 0 {
		return "", err
	}
	to := filepath.Join(ps[0], name)
	for n := 2; ; n++ { // 同一天存過了就另外放一個，不要蓋掉
		if _, err := os.Lstat(to); err != nil {
			return to, nil
		}
		to = filepath.Join(ps[0], fmt.Sprintf("%s (%d)", name, n))
	}
}

// lossCount 是 ChatLab 會少掉多少，單位照種類。
func lossCount(l chatfile.Loss) string {
	switch l.Code {
	case "person":
		return locales.ExportAccounts(l.Count, say.Thousands(l.Count))
	case "chat":
		return locales.ExportChats(l.Count, say.Thousands(l.Count))
	}
	return say.MsgsRound(l.Count)
}

// ChatLab 存不下的東西，說明在 internal/，顯示時才換字。
var _ = say.Hear(
	say.As("一則裡的好幾張照片或檔案，只會留下第一個的種類", say.Just(locales.ExportLossParts)),
	say.As("照片、影片、檔案的名稱、大小和長度", say.Just(locales.ExportLossMedia)),
	say.As("連結和檔案的網址", say.Just(locales.ExportLossUrl)),
	say.As("紅包、轉帳的金額和狀態", say.Just(locales.ExportLossMoney)),
	say.As("投票的選項和票數", say.Just(locales.ExportLossPoll)),
	say.As("通話多久、有沒有接", say.Just(locales.ExportLossCall)),
	say.As("位置的座標、聯絡人的電話", say.Just(locales.ExportLossPlace)),
	say.As("ChatLab 沒有的種類，會變成「其他」", say.Just(locales.ExportLossOther)),
	say.As("合併轉發會攤平成一段文字", say.Just(locales.ExportLossForward)),
	say.As("只能看一次的記號", say.Just(locales.ExportLossOnce)),
	say.As("引用的原文、回覆的限時動態", say.Just(locales.ExportLossQuote)),
	say.As("從哪裡轉發來的", say.Just(locales.ExportLossOrigin)),
	say.As("屬於哪個討論串", say.Just(locales.ExportLossThread)),
	say.As("提到了誰", say.Just(locales.ExportLossMentions)),
	say.As("表情回應", say.Just(locales.ExportLossReactions)),
	say.As("系統訊息是哪一種、跟誰有關", say.Just(locales.ExportLossEvent)),
	say.As("編輯過的記號", say.Just(locales.ExportLossEdited)),
	say.As("收回的時間、是誰收回的", say.Just(locales.ExportLossRecalled)),
	say.As("自動發送的記號", say.Just(locales.ExportLossAuto)),
	say.As("用哪種管道傳的（簡訊、RCS 等）", say.Just(locales.ExportLossVia)),
	say.As("訊息的到期時間", say.Just(locales.ExportLossExpires)),
	say.As("發訊息當時的頭銜", say.Just(locales.ExportLossTitle)),
	say.As("不知道是誰發的，會寫成「系統」或「不明」", say.Just(locales.ExportLossSender)),
	say.As("只有你說的話、沒有對方那邊的記號", say.Just(locales.ExportLossLone)),
	say.As("各平台自己多記的小資料", say.Just(locales.ExportLossExtra)),
	say.As("平台原本給的樣子", say.Just(locales.ExportLossRaw)),
	say.As("是頻道還是討論串、在哪個伺服器，和少了哪些內容的說明", say.Just(locales.ExportLossChatInfo)),
	say.As("帳號以前的名字、使用者名稱", say.Just(locales.ExportLossPerson)),
	say.As("哪些時間只準到分鐘的記號", say.Just(locales.ExportLossPrecision)),
	say.As("一秒以內的先後，時間只留到秒", say.Just(locales.ExportLossSubsecond)),
)

func ShareDialog(a *app.App, box, right s.Attr) {
	ui.DialogFor(a.Share, func(x *app.Sharing, panel ui.Element) {
		panel.Label(locales.ExportTitle()).Style(box, s.Width(520), s.MaxWidth(520), look.Low)
		ps := a.Folk.Peek()
		title := locales.ExportAll()
		var who []string
		secret := false
		if w := x.Who; w != nil {
			who, secret = []string{w.ID}, w.Relation == chat.Private
			switch title = locales.ExportWith(w.Name); {
			case len(w.Channels) > 0:
				title = locales.ExportServer(w.Name)
			case w.Room:
				title = locales.ExportGroup(w.Name)
			}
		}
		format, private := ui.NewSignal(0), ui.NewSignal(secret)
		what := func(lab, private bool) core.Share { return core.Share{Who: who, Private: private, ChatLab: lab} }
		hidden := what(false, false).Sharing(ps).Private

		ctx, stop := context.WithCancel(context.Background())
		ui.OnCleanup(stop) // 關掉視窗就不用再算，也不會留下寫到一半的檔案
		part, saving, fail := ui.NewSignal(-1.0), ui.NewSignal(false), ui.NewSignal("")
		plan := ui.NewSignalFunc[*core.Shared](nil, nil)
		progress := func(f float64) {
			a.Post(func() {
				if ctx.Err() == nil {
					part.Set(f)
				}
			})
		}

		// 選 ChatLab 才要算會少掉什麼，換了條件就重算
		run, halt := 0, func() {}
		count := func() {
			halt()
			run++
			plan.Set(nil)
			fail.Set("")
			if format.Peek() == 0 {
				return
			}
			part.Set(-1)
			var c context.Context
			c, halt = context.WithCancel(ctx)
			mine, o := run, what(true, private.Peek())
			go func() {
				got, err := a.Core.PlanShare(c, o, progress)
				a.Post(func() {
					if mine != run || ctx.Err() != nil {
						return
					}
					if err != nil {
						fail.Set(say.Err(err))
						return
					}
					plan.Set(&got)
				})
			}()
		}
		ui.Watch(format.Get, func(_, _ int) { count() })
		ui.Watch(private.Get, func(_, _ bool) { count() })

		save := func() {
			o := what(format.Peek() == 1, private.Peek())
			one := o.Sharing(ps).Chats == 1
			go func() {
				to, err := askWhere(core.ShareName(o.ChatLab, one), o.ChatLab && !one)
				if to == "" && err == nil {
					return
				}
				a.Post(func() { fail.Set(""); part.Set(-1); saving.Set(true) })
				var got core.Shared
				if err == nil {
					got, err = a.Core.Share(ctx, to, o, true, progress)
				}
				a.Post(func() {
					if ctx.Err() != nil || errors.Is(err, context.Canceled) {
						return
					}
					saving.Set(false)
					if err != nil {
						fail.Set(locales.ExportFailed(say.Err(err)))
						return
					}
					a.Share.Set(nil)
					done := locales.ExportDone(say.MsgsRound(got.Msgs), to)
					if got.Skipped > 0 {
						done = locales.ExportDoneSkipped(say.MsgsRound(got.Msgs), say.MsgsRound(got.Skipped), to)
					}
					a.Say(done)
				})
			}()
		}

		ui.Text(title).Style(look.H1, s.FontSize(18), s.NoShrink(true), s.MaxLines(2))
		ui.ScrollView().Style(s.MinHeight(0), s.Shrink(1), s.Margin(0, -16, 0, 0)).Children(func() { // 右邊留給捲軸
			ui.Column().Style(s.Width(s.Fill), s.Gap(14), s.Padding(0, 16, 0, 0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
					look.Pills(format, locales.ExportWhich(), []string{locales.ExportFull(), locales.ExportLab()})
					ui.Text(func() string {
						n := what(false, private.Get()).Sharing(ps)
						if n.Chats == 1 {
							return say.MsgsRound(n.Msgs)
						}
						return locales.ExportCount(n.Chats, say.Thousands(n.Chats), say.MsgsRound(n.Msgs))
					}).Style(look.Muted, look.One)
				})
				ui.Show(func() bool { return format.Get() == 0 }, func() {
					look.Para(locales.ExportZipAbout())
				}, func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
						many := "no"
						if what(true, true).Sharing(ps).Chats > 1 {
							many = "yes"
						}
						look.Para(locales.ExportLabAbout(many, locales.ExportFull()))
						ui.DynamicOn(plan.Get, func(p *core.Shared) { losses(a, p, part, fail) })
					})
				})
				if x.Who == nil && hidden > 0 {
					ui.Row().Style(s.Gap(20), s.Align(s.Center), s.Padding(12, 0, 0, 0), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
						ui.Column().Style(look.Rest, s.Gap(1)).Children(func() {
							ui.Text(locales.ExportPrivateToo()).Style(s.FontWeight(s.Medium))
							look.Para(locales.ExportPrivateNote(hidden)).Style(look.Muted, s.FontSize(13))
						})
						ui.Switch(private, "").Label(locales.ExportPrivateToo())
					})
				}
				if secret {
					look.Para(locales.ExportSecret()).Style(look.Muted, s.FontSize(13))
				}
				look.Para(locales.ExportNoMedia()).Style(look.Muted, s.FontSize(13))
			})
		})
		look.Para(locales.ExportPlain()).Style(s.FontWeight(s.Medium), s.FontSize(13), s.NoShrink(true))
		ui.Show(func() bool { return saving.Get() }, func() {
			ui.Column().Style(s.Gap(8), s.Width(s.Fill), s.NoShrink(true)).Children(func() {
				ui.Text(locales.ExportSaving()).Style(look.Muted, s.FontSize(13))
				ui.ProgressBar(part).Label(locales.ExportProgress())
			})
		})
		ui.Show(func() bool { return fail.Get() != "" }, func() {
			ui.Text(fail).Style(s.TextColor(s.Palette.Danger), s.LineHeight(1.5), s.NoShrink(true))
		})
		ui.Row().Style(right, s.NoShrink(true)).Children(func() {
			look.Act(look.Plain, locales.UiCancel(), "").OnClick(func() { a.Share.Set(nil) })
			look.Act(look.Solid, locales.ExportGo(), "").Disabled(func() bool {
				return saving.Get() || format.Get() == 1 && plan.Get() == nil || what(false, private.Get()).Sharing(ps).Msgs == 0
			}).OnClick(save)
		})
	})
}

// losses 是存成 ChatLab 會少掉什麼，各幾則。還沒算好時是進度。
func losses(a *app.App, p *core.Shared, part *ui.Signal[float64], fail *ui.Signal[string]) {
	if p == nil {
		ui.Show(func() bool { return fail.Get() == "" }, func() {
			ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
				ui.Text(locales.ExportChecking()).Style(look.Muted, s.FontSize(13))
				ui.ProgressBar(part).Label(locales.ExportCheckingBar())
			})
		})
		return
	}
	if len(p.Losses) == 0 {
		look.Para(locales.ExportNoLoss())
		return
	}
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		ui.Text(locales.ExportLossHead()).Style(look.Bold, s.Padding(0, 0, 6, 0))
		row := func(l chatfile.Loss) {
			ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Padding(7, 0), s.Align(s.Start), s.BorderWidth(1, 0, 0, 0), look.Line, s.FontSize(13)).Children(func() {
				ui.Text(say.Ours(l.Text)).Style(look.Rest, s.LineHeight(1.5))
				ui.Text(lossCount(l)).Style(look.Muted, s.NoShrink(true), s.LineHeight(1.5))
			})
		}
		const top = 5 // 少最多的先列，其他的要看再打開
		for _, l := range p.Losses[:min(top, len(p.Losses))] {
			row(l)
		}
		if more := p.Losses[min(top, len(p.Losses)):]; len(more) > 0 {
			open := ui.NewSignal(false)
			ui.Show(open.Get, func() {
				for _, l := range slices.Clone(more) {
					row(l)
				}
			}, func() {
				ui.Row().Style(s.Margin(4, 0, 0, -9)).Children(func() {
					look.Act(look.Small(look.Ghost), locales.ExportMore(len(more)), "chevron-down").OnClick(func() { open.Set(true) })
				})
			})
		}
	})
}
