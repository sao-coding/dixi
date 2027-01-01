// Package settings 是設定：語言、AI、更新、哪些訊息不算、把聊天紀錄存出去。
package settings

import (
	"context"
	"log"
	"regexp"
	"strings"
	"time"

	"dixi/gui/app"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/core"
	"dixi/internal/release"
	"dixi/internal/voice"
	"dixi/locales"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func Page(a *app.App) {
	a.Head(true, func() { look.Heading(locales.SettingsTitle(), func() string { return locales.SettingsSub() }) })
	a.Sheet(true, func() {
		ui.ScrollView().Style(look.Rest).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(720), s.Padding(28, 32, 48, 32), s.Gap(36)).Children(func() {
				ui.Column().Children(func() {
					charts.Section(locales.LangGeneral(), "")
					langOption()
				})
				ui.Column().Children(func() {
					charts.Section("AI", locales.SettingsAiSub())
					aiOptions(a)
					toggle(a, locales.SettingsCheck(), locales.SettingsCheckSub(core.MaxRounds),
						func(x core.Settings) bool { return !x.NoCheck }, func(x *core.Settings, on bool) { x.NoCheck = !on })
					toggle(a, locales.SettingsRecall(), locales.SettingsRecallSub(),
						func(x core.Settings) bool { return x.Recall }, func(x *core.Settings, on bool) { x.Recall = on })
					toggle(a, locales.SettingsCritique(), locales.SettingsCritiqueSub(),
						func(x core.Settings) bool { return x.Critique }, func(x *core.Settings, on bool) { x.Critique = on })
				})
				ui.Column().Children(func() {
					charts.Section(locales.SettingsPersona(), locales.SettingsPersonaSub())
					voice := ui.NewSignal(a.Settings.Peek().PartnerVoice)
					look.Option(locales.SettingsPartner(), locales.SettingsPartnerSub(), func() {
						ui.Switch(voice, "").Label(locales.SettingsPartner()).OnChange(func() {
							on := voice.Peek()
							a.Recount(func() error { return a.Core.SetPartnerVoice(on) })
						})
					})
				})
				ui.Column().Children(func() {
					charts.Section(locales.SettingsData(), "")
					look.Option(locales.ImportMuted(), locales.SettingsMutedSub(), func() {
						look.Act(look.Plain, locales.ImportManage(), "").Label(locales.ImportManageLabel()).OnClick(func() { a.OpenMute("") })
					})
					name := ui.NewSignal(a.Settings.Peek().FileName())
					look.Option(locales.SettingsName(), locales.SettingsNameSub(), func() {
						save := func() {
							n := core.FileName(name.Peek())
							if n == "" {
								n = "my-tone"
							}
							name.Set(n)
							if n == a.Settings.Peek().FileName() {
								return
							}
							a.Setting(func(x *core.Settings) { x.File = n })
							if st := a.State.Peek(); st.Skill != "" {
								a.Edit(func(s *app.Saved) { s.Skill = voice.Stamp(s.Skill, n, s.Name) })
							}
							a.Say(locales.SettingsRenamed(n))
						}
						ui.TextInput(name).OnSubmit(save).Label(locales.SettingsName()).Style(s.Width(180), s.Height(34))
						look.Act(look.Plain, locales.SettingsRename(), "").OnClick(save)
					})
					look.Option(locales.SettingsExport(), locales.SettingsExportSub(), func() {
						look.Act(look.Plain, locales.SettingsSaveFile(), "download").Label(locales.SettingsExport()).Disabled(func() bool { return len(a.Folk.Get()) == 0 }).OnClick(func() { a.OpenShare(nil) })
					})
					where := a.Core.Folder()
					look.Option(locales.SettingsWhere(), locales.SettingsWhereSub(core.DataName), func() {
						look.Act(look.Plain, locales.SettingsOpenFolder(), "folder-open").OnClick(func() {
							go func() {
								if err := mygo.Shell.OpenPath(where); err != nil {
									a.Post(func() { a.Err.Set(say.Err(err)) })
								}
							}()
						})
					})
					ui.Text(where).Style(look.Muted, look.Tiny, s.Margin(-6, 0, 12, 0))
					look.Option(locales.SettingsWipe(), locales.SettingsWipeSub(), func() {
						look.Act(s.Of(look.Plain, s.TextColor(s.LightDark(s.Hex("#b3261e"), s.Hex("#ff8a80")))), locales.SettingsWipeAll(), "trash").OnClick(func() { Wipe(a) })
					})
				})
				ui.Column().Children(func() {
					charts.Section(locales.SettingsAbout(), "")
					updateOption(a)
					credits()
				})
			})
		})
	})
}

func toggle(a *app.App, name, text string, get func(core.Settings) bool, put func(*core.Settings, bool)) {
	on := ui.NewSignal(get(a.Settings.Peek()))
	look.Option(name, text, func() {
		ui.Switch(on, "").Label(name).OnChange(func() { a.Setting(func(x *core.Settings) { put(x, on.Peek()) }) })
	})
}

func Wipe(a *app.App) {
	a.Sure.Set(&app.Confirm{Title: locales.SettingsWipeTitle(), Yes: locales.SettingsWipeAll(), Danger: true, Agree: locales.SettingsWipeAgree(),
		Text: locales.SettingsWipeText(),
		Do: func() {
			if a.Busy.Peek() != "" || a.Calc.Peek() || a.QuizBusy.Peek() {
				a.Say(locales.SettingsWipeBusy())
				return
			}
			a.Calm()
			a.ResetChat()
			a.ResetPen()
			a.Busy.Set(locales.SettingsWiping())
			a.Part.Set(-1)
			a.State.Set(&app.Saved{}) // 先換成空的，刪的時候才不會又把舊的存回去
			a.Dots.Set(nil)
			a.Folk.Set(nil)
			a.Mates.Set(nil)
			a.Query.Set("")
			go func() {
				err := a.Core.Wipe()
				a.Post(func() {
					a.Busy.Set("")
					a.Settings.Set(a.Core.Settings())
					a.Load("")
					say.PickLang("")
					if err != nil {
						a.Err.Set(locales.SettingsWipeFailed(say.Err(err)))
					}
				})
			}()
		}})
}

// credits 標示用到的字型和授權。Twemoji 的 CC-BY 要求看得到出處。授權全文在 resources/licenses，打包時放在執行檔旁邊。
func credits() {
	ui.Column().Style(s.Gap(6), s.Padding(14, 0, 0, 0), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
		for _, t := range []string{
			locales.SettingsCreditFont(),
			locales.SettingsCreditEmoji(),
			locales.SettingsCreditFull(),
		} {
			look.Para(t).Style(look.Muted, look.Tiny)
		}
	})
}

// ---------- 更新 ----------

func updateOption(a *app.App) {
	v := mygo.App.Version()
	if v == "" {
		v = locales.SettingsDevBuild()
	}
	web := !mygo.Updater.Enabled()
	if web && mygo.App.Version() == "" {
		look.Option("Dixi "+v, locales.SettingsNoUpdates(), func() {})
		return
	}
	sub := locales.SettingsDaily()
	if web {
		sub = locales.SettingsDailyWeb()
	}
	doing := ui.NewSignal("")
	look.Option("Dixi "+v, sub, func() {
		ui.Text(doing).Style(look.Muted, s.FontSize(13))
		look.Act(look.Plain, locales.SettingsCheckNow(), "").Disabled(func() bool { return doing.Get() != "" }).OnClick(func() {
			doing.Set(locales.SettingsChecking())
			done := func(msg string) { doing.Set(""); a.Say(msg) }
			if web {
				checkWeb(a, done)
			} else {
				checkUpdate(a, done)
			}
		})
	})
}

// AutoUpdate 每天最多檢查一次。離線或查不到就算了，不吵人。
func AutoUpdate(a *app.App) {
	if time.Since(time.UnixMilli(a.Settings.Peek().Asked)) <= 24*time.Hour {
		return
	}
	quiet := func(msg string) { log.Print(msg) }
	switch {
	case mygo.Updater.Enabled():
		checkUpdate(a, quiet)
	case mygo.App.Version() != "": // 開發版不查
		checkWeb(a, quiet)
	}
}

func checkUpdate(a *app.App, none func(msg string)) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		up, err := mygo.Updater.Check(ctx)
		a.Post(func() {
			if err != nil {
				none(locales.SettingsCheckFailed())
				log.Print(err)
				return
			}
			a.Setting(func(x *core.Settings) { x.Asked = time.Now().UnixMilli() })
			if up == nil {
				none(locales.SettingsUpToDate())
				return
			}
			a.Sure.Set(&app.Confirm{Title: locales.SettingsNewVersion(up.Version), Yes: locales.SettingsUpdate(), Text: strings.TrimSpace(locales.SettingsUpdateText(plainNotes(up.Notes))), Do: func() {
				a.Say(locales.SettingsDownloading())
				go func() {
					err := up.Install(context.Background(), nil)
					a.Post(func() {
						if err != nil {
							a.Err.Set(locales.SettingsUpdateFailed(say.Err(err)))
							return
						}
						a.CloseSession()
						mygo.App.Relaunch()
					})
				}()
			}})
		})
	}()
}

// checkWeb 去 GitHub 看有沒有新版。有的話問要不要打開下載頁，自己下載換上。
func checkWeb(a *app.App, none func(msg string)) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		up, err := release.Check(ctx, mygo.App.Version())
		a.Post(func() {
			if err != nil {
				none(locales.SettingsCheckFailed())
				log.Print(err)
				return
			}
			a.Setting(func(x *core.Settings) { x.Asked = time.Now().UnixMilli() })
			if up == nil {
				none(locales.SettingsUpToDate())
				return
			}
			a.Sure.Set(&app.Confirm{Title: locales.SettingsNewVersion(up.Version), Yes: locales.SettingsOpenDownload(), Text: strings.TrimSpace(locales.SettingsDownloadText(plainNotes(up.Notes))), Do: func() {
				a.C.OpenURL(up.URL)
			}})
		})
	}()
}

// noteRef 是 release-please 接在每一項後面的「(#1)」「(9484e2c)」連結；noteLink 是其他 [字](網址)。
var (
	noteRef  = regexp.MustCompile(`\s*\(\[[^\]]*\]\([^)]*\)\)`)
	noteLink = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
)

// plainNotes 把改版紀錄的 Markdown 變成純文字，太長的只留前面。
func plainNotes(md string) string {
	var out []string
	for l := range strings.Lines(md) {
		if l = strings.TrimSpace(l); l == "" {
			continue
		}
		if len(out) == 12 {
			out = append(out, locales.SettingsMoreNotes())
			break
		}
		l = noteLink.ReplaceAllString(noteRef.ReplaceAllString(l, ""), "$1")
		if v, ok := strings.CutPrefix(l, "- "); ok {
			l = "・" + v
		} else if v, ok := strings.CutPrefix(l, "* "); ok {
			l = "・" + v
		}
		out = append(out, strings.TrimSpace(strings.TrimLeft(l, "# ")))
	}
	return strings.Join(out, "\n")
}
