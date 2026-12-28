// Package privacy 是AI 看不到的東西：遮字和預覽。
package privacy

import (
	"slices"
	"strings"

	"dixi/gui/app"
	"dixi/gui/look"
	"dixi/internal/chat"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Panel 是右邊那欄：哪些字 AI 看不到。
func Panel(a *app.App) {
	word := ui.NewSignal("")
	refused := ui.NewSignal(false) // 打了只有一個字的
	sure := ui.NewSignal("")       // 很常見、按過一次在等第二次的字
	typed := func() string { return strings.TrimSpace(word.Get()) }
	add := func() {
		w := strings.TrimSpace(word.Peek())
		refused.Set(oneChar(w))
		if w == "" || oneChar(w) { // 不收的話字留著，方便接著打完
			return
		}
		if slices.ContainsFunc(a.State.Peek().Masks, func(m chat.Mask) bool { return m.Word == w }) {
			word.Set("")
			return
		}
		if sure.Peek() != w && hitsOf(a, w).common {
			sure.Set(w)
			return
		}
		a.Edit(func(s *app.Saved) { s.Masks = append(slices.Clone(s.Masks), chat.Mask{Word: w, Label: "［某人］"}) })
		word.Set("")
		sure.Set("")
	}
	a.Panel(locales.PrivacyTitle(), func() {
		look.Para(locales.PrivacyAuto()).Style(look.Muted)
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.Text(locales.PrivacyMore()).Style(look.Bold)
			look.Para(locales.PrivacyHow()).Style(look.Muted, s.FontSize(13))
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.TextInput(word).Placeholder(locales.PrivacyPlaceholder()).OnSubmit(add).Style(look.Rest, s.Height(34))
				look.Act(look.Plain, locales.PrivacyHide(), "").OnClick(add)
			})
			ui.Show(func() bool { return refused.Get() && oneChar(word.Get()) }, func() {
				look.Para(locales.MaskOneCharWhy()).Style(s.FontSize(13), look.HintIn)
			})
			ui.Show(func() bool { return sure.Get() != "" && sure.Get() == typed() }, func() {
				ui.Column().Style(look.WarnBox, look.Unfold, s.Gap(10), s.Padding(12)).Children(func() {
					look.Para(locales.PrivacyCommon()).Style(look.Bold, s.FontSize(13))
					ui.Row().Style(look.Wrap).Children(func() {
						look.Act(s.Of(look.Plain, s.Height(30), s.FontSize(13)), locales.PrivacySure(), "").OnClick(add)
						look.Act(s.Of(look.Ghost, s.Height(30), s.FontSize(13)), locales.PrivacyKeep(), "").OnClick(func() { word.Set(""); sure.Set("") })
					})
				})
			})
			ui.DynamicOn(func() string {
				if w := typed(); !oneChar(w) {
					return w
				}
				return ""
			}, func(w string) {
				if w != "" {
					maskPreview(a, w)
				}
			})
			oneCharList(a)
			ui.Show(func() bool { _, more := splitMasks(a.State.Get().Masks); return len(more) > 0 }, func() {
				ui.Row().Style(look.Wrap).Children(func() {
					ui.For(func() []chat.Mask { _, more := splitMasks(a.State.Get().Masks); return more }, func(m chat.Mask) string { return m.Word }, func(m chat.Mask) {
						ui.ButtonBase().Label(locales.MaskRestoreWord(m.Word)).Tooltip(locales.PrivacyRestoreTip()).Style(look.Chip).OnClick(func() { unmask(a, m.Word) }).Children(func() {
							ui.Text(m.Word)
							look.Icon("x", 13).Style(look.Muted)
						})
					})
				})
			})
		})
		ui.Show(func() bool { return len(a.State.Get().Suspects()) > 0 }, func() {
			ui.Column().Style(s.Gap(10)).Children(func() {
				ui.Text(locales.PrivacySuspects()).Style(look.Bold)
				ui.Row().Style(look.Wrap).Children(func() {
					ui.For(func() []string { return a.State.Get().Suspects() }, func(w string) string { return w }, func(w string) {
						ui.ButtonBase().Label(locales.PrivacyLook(w)).Style(look.Chip).OnClick(func() { word.Set(w); sure.Set("") }).Children(func() { ui.Text(w) })
					})
				})
			})
		})
	}, func() {
		look.Act(look.Plain, locales.PrivacyRaw(), "file-text").Style(look.Rest).OnClick(func() { a.Raw.Set(true) })
	})
}

func unmask(a *app.App, w string) {
	a.Edit(func(s *app.Saved) {
		s.Masks = slices.DeleteFunc(slices.Clone(s.Masks), func(m chat.Mask) bool { return m.Word == w })
	})
}
