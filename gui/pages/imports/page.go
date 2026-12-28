// Package imports 是第一次打開、換聊天紀錄、教人怎麼下載、問哪個是你。
package imports

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"dixi/gui/app"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/locales"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 第一次打開、換聊天紀錄 ----------

// Welcome 是第一次打開的畫面。東西要少到最小的視窗也放得下，不能捲。
func Welcome(a *app.App) {
	ui.Column().Style(look.Fill).Children(func() {
		ui.Row().DragWindow().Style(s.Height(40), s.NoShrink(true))
		a.Notice()
		ui.Column().Style(look.Rest, s.Align(s.Center), s.Justify(s.Center), s.Padding(0, 24, 40, 24)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(440), s.Gap(24)).Children(func() {
				ui.Column().Style(s.Gap(6)).Children(func() {
					ui.Box().Style(s.Margin(0, 0, 22, 0)).Children(func() { charts.Wordmark(68) })
					ui.Text(locales.ImportTitle()).Style(look.H1, s.FontSize(22))
					look.Para(locales.ImportMotto()).Style(look.Muted, s.FontSize(15))
				})
				picker(a)
				ui.Text(locales.ImportLocal()).Style(look.Muted, s.FontSize(13))
			})
		})
	})
}

// export 是同一個平台的紀錄，不管分成幾個檔案都算一列。
type export struct {
	name  string
	files []string
}

func byService(paths []string) []export {
	var out []export
	apps := chat.Apps()
	for _, x := range apps {
		out = append(out, export{name: x.Name})
	}
	for _, p := range paths {
		if k := slices.IndexFunc(apps, func(x chat.Info) bool { return x.ID == chat.AppOf(p) }); k >= 0 {
			out[k].files = append(out[k].files, filepath.Base(p))
		}
	}
	ours := export{name: locales.ImportOurs()} // 裡面可以是任何平台
	for _, p := range paths {
		if chat.AppOf(p) == "" {
			ours.files = append(ours.files, filepath.Base(p))
		}
	}
	return slices.DeleteFunc(append(out, ours), func(e export) bool { return len(e.files) == 0 })
}

// supported 是支援哪些平台。
func supported() string {
	var names []string
	for _, x := range chat.Apps() {
		names = append(names, x.Name+say.Ours(x.Note))
	}
	return list(names)
}

// list 把名稱接成「甲、乙 和 丙」。
func list(names []string) string {
	n := len(names) - 1
	if n < 1 {
		return strings.Join(names, "")
	}
	return locales.ShellListLast(strings.Join(names[:n], locales.ShellListSep()), names[n])
}

// fileTypes 是選檔案視窗上寫的那一串。
func fileTypes(label string) string {
	ts := strings.Split(label, "、")
	for i := range ts {
		ts[i] = say.Ours(ts[i])
	}
	return strings.Join(ts, locales.ShellListSep())
}

// picker 是找到的紀錄和選檔案的按鈕，也可以把檔案拖進來。
func picker(a *app.App) {
	over := ui.NewSignal(false)
	ui.Show(func() bool { return a.Busy.Get() == "" }, func() {
		ui.Column().Style(s.Gap(14), s.Width(s.Fill)).OnFileDragOver(over.Set).OnFileDrop(func(fs []string) { a.Analyze(fs, nil) }).Children(func() {
			if len(a.Found) > 0 {
				ui.Text(locales.ImportFound()).Style(look.Bold)
			}
			ui.Column().Style(s.Radius(12), s.BorderWidth(1), look.Line, s.Overflow(s.Clip), s.When(over.Get, s.Of(s.BorderColor(look.Me), s.Background(look.Seen)))).Children(func() {
				for i, e := range byService(a.Found) {
					ui.Row().Tooltip(strings.Join(e.files, "\n")).Style(s.Gap(12), s.Align(s.Center), s.Height(46), s.Padding(0, 16), s.When(i > 0, s.Of(s.BorderWidth(1, 0, 0, 0), look.Line))).Children(func() {
						look.Icon("check", 17).Style(s.TextColor(look.MeText))
						ui.Text(e.name).Style(s.FontWeight(s.Medium), look.Rest)
						ui.Text(locales.ImportFiles(len(e.files))).Style(look.Muted, s.FontSize(13))
					})
				}
				if len(a.Found) == 0 {
					ui.Column().Style(s.Padding(32, 20), s.Align(s.Center), s.Gap(6)).Children(func() {
						look.Icon("folder-open", 24).Style(look.Muted)
						ui.Text(locales.ImportDrop()).Style(look.Bold, s.Margin(6, 0, 0, 0))
						ui.Text(locales.ImportSupports(supported())).Style(look.Muted, s.FontSize(13))
					})
				}
			})
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				if len(a.Found) > 0 {
					look.Act(look.Solid, locales.ImportStart(), "").OnClick(func() { a.Analyze(a.Found, nil) })
				}
				look.Act(look.Plain, locales.ImportFolder(), "").OnClick(func() { choose(a, true) })
				look.Act(look.Plain, locales.ImportFile(), "").OnClick(func() { choose(a, false) })
				ui.Box().Style(look.Rest)
				look.Act(look.Ghost, locales.ImportHow(), "").OnClick(func() { a.Howto.Set(true) })
			})
		})
	}, a.Working)
}

func choose(a *app.App, dir bool) {
	o := mygo.OpenDialogOptions{Title: locales.ImportPick(), Directory: dir, Multiple: true}
	if !dir {
		label, exts := chat.FileTypes()
		o.Filters = []mygo.FileFilter{{Name: locales.ImportFilter(fileTypes(label)), Extensions: exts}}
	}
	go func() {
		ps, err := mygo.Dialog.Open(o)
		a.Post(func() {
			if err != nil {
				a.Err.Set(say.Err(err))
			} else if len(ps) > 0 {
				a.Analyze(ps, nil)
			}
		})
	}()
}

func Page(a *app.App) {
	a.Head(true, func() {
		look.Heading(locales.ImportHead(), func() string { return locales.ImportHeadSub() })
	})
	a.Sheet(true, func() {
		ui.ScrollView().Style(look.Rest).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(720), s.Padding(28, 32, 40, 32), s.Gap(28)).Children(func() {
				ui.DynamicOn(func() *tone.Result { return a.State.Get().Result }, func(r *tone.Result) { sources(a, r) })
				picker(a)
			})
		})
	})
}

func sources(a *app.App, r *tone.Result) {
	if r == nil {
		return
	}
	month := func(ms int64) string { return say.Dated(time.UnixMilli(ms), "2006年1月", "Jan 2006") }
	ui.Column().Style(s.Gap(14)).Children(func() {
		for _, x := range r.Sources {
			ui.Row().Style(s.Gap(16), s.Align(s.Center)).Children(func() {
				ui.Column().Style(look.Rest, s.Gap(2)).Children(func() {
					ui.Text(say.SourceName(x.Name)).Style(look.H2)
					unit := "chat"
					if chat.InfoOf(x.Name).Unit == "個頻道" {
						unit = "channel"
					}
					ui.Text(locales.ImportSummary(x.Msgs, say.Thousands(x.Msgs), x.Convs, fmt.Sprint(x.Convs), unit, month(x.From), month(x.To))).Style(look.Muted)
					if r.Me[x.Name] == "" {
						ui.Text(locales.ImportNoMe()).Style(s.TextColor(look.MeText), s.FontSize(13))
					} else {
						ui.Text(locales.ImportUsed(x.Used, say.Thousands(x.Used), x.Alone, say.Thousands(x.Alone))).Style(look.Muted, s.FontSize(13))
					}
				})
				ui.Text(locales.ImportYouAre()).Style(look.Muted)
				whoAmI(a, r, x.Name).Style(s.Width(180))
			})
		}
		sealed := slices.ContainsFunc(r.Sources, func(x tone.Source) bool { return x.Name == chat.SealedSource })
		if i := slices.IndexFunc(r.Sources, func(x tone.Source) bool { return x.Name != chat.SealedSource && chat.InfoOf(x.Name).App == "messenger" }); i >= 0 && !sealed && time.Since(time.UnixMilli(r.Sources[i].To)) > 90*24*time.Hour {
			ui.Row().Style(s.Gap(14), s.Align(s.Center), s.Padding(12, 14), s.Radius(10), s.Background(look.Side)).Children(func() {
				look.Para(locales.ImportSealed(month(r.Sources[i].To))).Style(look.Rest, s.FontSize(13))
				look.Act(look.Plain, locales.ImportHowGet(), "").OnClick(func() { a.Howto.Set(true) })
			})
		}
		ui.Row().Style(s.Gap(16), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), look.Line, s.Padding(18, 0, 0, 0)).Children(func() {
			ui.Column().Style(look.Rest, s.Gap(2)).Children(func() {
				ui.Text(locales.ImportYears()).Style(look.H2)
				ui.Text(locales.ImportYearsSub()).Style(look.Muted, s.FontSize(13))
			})
			look.Act(look.Plain, locales.ImportAdjust(), "").Label(locales.ImportAdjustLabel()).OnClick(a.ShowYears)
		})
		ui.Row().Style(s.Gap(16), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), look.Line, s.Padding(18, 0, 0, 0)).Children(func() {
			ui.Column().Style(look.Rest, s.Gap(2)).Children(func() {
				ui.Text(locales.ImportMuted()).Style(look.H2)
				ui.Text(locales.ImportMutedSub()).Style(look.Muted, s.FontSize(13))
			})
			look.Act(look.Plain, locales.ImportManage(), "").Label(locales.ImportManageLabel()).OnClick(func() { a.OpenMute("") })
		})
	})
}
