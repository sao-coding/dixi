package studio

import (
	"fmt"
	"os"
	"slices"

	"dixi/gui/app"
	"dixi/gui/look"
	"dixi/gui/pages/privacy"
	"dixi/gui/say"
	"dixi/internal/core"
	"dixi/internal/voice"
	"dixi/locales"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 成品 ----------

// 版本的由來會存進進度，所以存原本的中文，顯示時才換。
var _ = say.Hear(
	say.As("第一次做", say.Just(locales.FileWhyFirst)),
	say.As("重新做", say.Just(locales.FileWhyAgain)),
	say.As("照差距改的", say.Just(locales.FileWhyFix)),
	say.As("之前做的", say.Just(locales.FileWhyOld)),
	say.As("自動改得更像", say.Just(locales.FileWhyAuto)),
)

func FilePage(a *app.App) {
	text := ui.NewSignal(a.State.Peek().Skill)
	c := a.C
	ui.Row().Style(look.Rest, s.Align(s.Stretch)).Children(func() {
		ui.Column().Style(look.Rest).Children(func() {
			a.Head(false, func() {
				look.Heading(locales.FileTitle(), func() string { return locales.FileSub() })
				look.Act(look.Ghost, locales.FileCopy(), "copy").OnClick(func() { c.WriteClipboard(privacy.Outgoing(a, text.Peek())); a.Say(locales.FileCopied()) })
				look.Act(look.Solid, locales.FileSaveFile(), "").OnClick(func() { a.Export.Set(true) })
			})
			a.Sheet(false, func() {
				ui.TextArea(text).Label(locales.FileContent()).Style(look.Rest, s.Width(s.Fill), s.Padding(24, 32), s.LineHeight(1.75), s.FontSize(15), s.BorderWidth(0), s.Radius(0), s.Background(s.Palette.Background)).FocusRing(false)
			})
		})
		a.Panel(locales.FileVersions(), func() { versions(a) }, func() {
			look.Act(s.Of(look.Plain, s.Grow(1)), locales.FileCopyPlain(), "copy").Tooltip(locales.FileCopyPlainTip()).OnClick(func() {
				c.WriteClipboard(voice.SystemPrompt(privacy.Outgoing(a, text.Peek())))
				a.Say(locales.FileCopiedPlain())
			})
		})
	})
	ui.Watch(text.Get, func(now, _ string) { a.SetSkill(now) })
	ui.Watch(func() string { return a.State.Get().Skill }, func(now, _ string) { // 自動改版、換回舊版
		if now != text.Peek() {
			text.Set(now)
		}
	})
}

// versions 列出做過的每一版，可以換回去。
func versions(a *app.App) {
	look.Para(locales.FileVersionsSub()).Style(look.Muted, s.FontSize(13))
	ui.Show(func() bool { return a.State.Get().BatchNo() > 1 }, func() {
		look.Para(locales.FileBatchNote()).Style(look.Muted, s.FontSize(13))
	})
	ui.Show(a.Tune.Get, func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			ui.ProgressBar(-1.0).Label(locales.FileChecking())
			ui.Text(locales.FileCheckingSub()).Style(look.Muted, s.FontSize(13))
		})
	})
	ui.Column().Children(func() {
		type row struct {
			core.Version
			no   int
			now  bool
			many bool // 換過題目，每個分數都要說是第幾批
		}
		ui.For(func() []row {
			st := a.State.Get()
			var out []row
			for i, v := range slices.Backward(st.Versions) {
				v.Skill, v.Answers, v.Guesses, v.Examples = "", nil, nil, nil
				out = append(out, row{v, i + 1, v.T == st.Now, st.BatchNo() > 1})
			}
			return out
		}, func(r row) string { return fmt.Sprint(r.T, r.now, r.many, r.Batch, len(r.Past), r.Off, r.N, r.Fooled) }, func(r row) {
			ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Padding(12, 0), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
				ui.Column().Style(look.Rest, s.Gap(1)).Children(func() {
					ui.Text(locales.FileVersion(fmt.Sprint(r.no), say.Ours(r.Why))).Style(s.FontWeight(s.Medium), look.One)
					if r.Of != "" {
						ui.Text(locales.FileFromAccount()).Style(look.Muted, look.Tiny, look.One)
					}
					if r.T > 1 {
						ui.Text(say.When(r.T)).Style(look.Muted, look.Tiny, look.One)
					}
					score := func(batch int, off float64, n, fooled int) {
						var facts []string
						if off >= 0 {
							facts = append(facts, locales.FileGap(say.Num(off)))
						}
						if n > 0 {
							facts = append(facts, locales.FileGuess(n, fmt.Sprint(n), fmt.Sprint(fooled)))
						}
						if len(facts) == 0 {
							return
						}
						if r.many { // 加上批次一行放不下，每個數字一行
							facts[0] = locales.FileBatch(fmt.Sprint(batch), facts[0])
							for _, f := range facts {
								ui.Text(f).Style(look.Muted, look.Tiny, look.One)
							}
							return
						}
						line := facts[0]
						for _, f := range facts[1:] {
							line = locales.FileFacts(line, f)
						}
						ui.Text(line).Style(look.Muted, look.Tiny, look.One)
					}
					score(r.BatchNo(), r.Off, r.N, r.Fooled)
					for _, p := range slices.Backward(r.Past) {
						score(p.Batch, p.Off, p.N, p.Fooled)
					}
				})
				if r.now {
					ui.Text(locales.FileInUse()).Style(s.TextColor(look.MeText), look.Bold, s.FontSize(13))
				} else {
					look.Act(s.Of(look.Plain, s.Height(30), s.FontSize(13)), locales.FileRestore(), "").OnClick(func() { a.Restore(r.T) })
				}
			})
		})
	})
}

func ExportDialog(a *app.App, box, right s.Attr) {
	ui.Dialog(a.Export, func(panel ui.Element) {
		panel.Label(locales.FileSaveFile()).Style(box, s.Width(500), look.Low)
		ui.Text(locales.FileAsk()).Style(look.H1, s.FontSize(18))
		row := func(name, text string, do func()) {
			ui.Row().Role(ui.RoleButton).Focusable().Label(name).OnClick(func() { a.Export.Set(false); do() }).
				Style(s.Padding(14, 16), s.Gap(12), s.Align(s.Center), s.Radius(12), s.BorderWidth(1), look.Line, s.Hover(s.Background(look.Hover)), look.Press, look.Focus).Children(func() {
				ui.Column().Style(look.Rest, s.Gap(2)).Children(func() {
					ui.Text(name).Style(look.Bold)
					look.Para(text).Style(look.Muted, s.FontSize(13))
				})
				look.Icon("download", 17).Style(look.Muted)
			})
		}
		ui.Column().Style(s.Gap(8)).Children(func() {
			row("SKILL.md", locales.FileSkillText(), func() {
				text := privacy.Outgoing(a, a.State.Peek().Skill) // 內容在主執行緒先拿好，背景只管寫
				a.SaveAs("SKILL.md", func(p string) error { return writeFile(p, text) })
			})
			row(locales.FileFolder(), locales.FileFolderText(a.SkillFolder()), a.ExportSkillFolder)
			row(locales.FilePlain(), locales.FilePlainText(), func() {
				text := voice.SystemPrompt(privacy.Outgoing(a, a.State.Peek().Skill))
				a.SaveAs("system-prompt.md", func(p string) error { return writeFile(p, text) })
			})
			row(locales.FileTraining(), locales.FileTrainingText(), func() { exportTraining(a) })
		})
		ui.Row().Style(right).Children(func() { look.Act(look.Plain, locales.FileCancel(), "").OnClick(func() { a.Export.Set(false) }) })
	})
}

func exportTraining(a *app.App) {
	st := a.State.Peek()
	app.Saving.Go(func() {
		ps, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: locales.FileTrainingWhere(), Directory: true, CreateDirectories: true})
		if err != nil || len(ps) == 0 {
			a.Saved("", err)
			return
		}
		train, eval, err := a.Core.ExportTraining(st, ps[0])
		a.Post(func() {
			if err != nil {
				a.Err.Set(locales.FileNotSaved(say.Err(err)))
				return
			}
			a.Say(locales.FileTrainingDone(train, fmt.Sprint(train), fmt.Sprint(eval)))
		})
	})
}

func writeFile(p, text string) error { return os.WriteFile(p, []byte(text), 0o644) }
