package privacy

import (
	"strings"
	"unicode/utf8"

	"dixi/gui/app"
	"dixi/gui/look"
	"dixi/internal/chat"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 遮字是看到一樣的字就換掉，只有一個字的話，很多普通的句子都會跟著壞掉。
func oneChar(w string) bool { return utf8.RuneCountInString(strings.TrimSpace(w)) == 1 }

// splitMasks 把以前存下來的一個字遮字跟其他的分開。
func splitMasks(ms []chat.Mask) (ones, rest []chat.Mask) {
	for _, m := range ms {
		if oneChar(m.Word) {
			ones = append(ones, m)
		} else {
			rest = append(rest, m)
		}
	}
	return
}

// Outgoing 是要複製、存檔帶出去的內容。
func Outgoing(a *app.App, t string) string { return chat.ApplyMasks(t, a.State.Peek().Masks) }

// oneCharList 列在「AI 看不到的東西」裡。
func oneCharList(a *app.App) {
	ui.Show(func() bool { ones, _ := splitMasks(a.State.Get().Masks); return len(ones) > 0 }, func() {
		ui.Column().Style(look.WarnBox, s.Gap(8), s.Padding(12)).Children(func() {
			ui.Text(locales.MaskOneCharTitle()).Style(look.Bold)
			look.Para(locales.MaskOneCharText()).Style(look.Muted, s.FontSize(13))
			ui.For(func() []chat.Mask { ones, _ := splitMasks(a.State.Get().Masks); return ones }, func(m chat.Mask) string { return m.Word }, func(m chat.Mask) {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(locales.MaskQuoted(m.Word)).Style(look.Rest, look.Bold, s.FontSize(15))
					look.Act(s.Of(look.Plain, s.Height(30), s.FontSize(13)), locales.MaskRestore(), "undo-2").Label(locales.MaskRestoreWord(m.Word)).OnClick(func() { unmask(a, m.Word) })
				})
			})
		})
	})
}

// OneCharReminder 在猜題頁提醒一次，按了「知道了」這次開著就不再出現。
func OneCharReminder(a *app.App) {
	ui.Show(func() bool { ones, _ := splitMasks(a.State.Get().Masks); return len(ones) > 0 && !a.OneSeen.Get() }, func() {
		ui.Row().Style(look.WarnBox, look.Unfold, s.Margin(12, 20, 0, 20), s.Padding(8, 10, 8, 14), s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.Text(func() string {
				ones, _ := splitMasks(a.State.Get().Masks)
				w := make([]string, len(ones))
				for i, m := range ones {
					w[i] = locales.MaskQuoted(m.Word)
				}
				return locales.MaskReminder(strings.Join(w, locales.ShellListSep()))
			}).Style(look.Rest, s.FontSize(13), s.LineHeight(1.5))
			look.Act(s.Of(look.Plain, s.Height(30), s.FontSize(13)), locales.MaskRestore(), "undo-2").OnClick(func() {
				ones, _ := splitMasks(a.State.Peek().Masks)
				for _, m := range ones {
					unmask(a, m.Word)
				}
			})
			look.Act(s.Of(look.Ghost, s.Height(30), s.FontSize(13)), locales.ShellGotIt(), "").OnClick(func() { a.OneSeen.Set(true) })
		})
	})
}
