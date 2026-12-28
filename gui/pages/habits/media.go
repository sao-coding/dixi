package habits

import (
	"fmt"
	"slices"

	"dixi/gui/app"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 貼圖、照片、語音等非文字訊息的呈現 ----------

// mediaSection 是「說話習慣 → 用字」裡的非文字統計、與別人對照與最常用貼圖。
func mediaSection(a *app.App, r *tone.Result) {
	m := r.Stats.NonText
	if len(m.Items) == 0 && len(m.Stickers) == 0 {
		return
	}
	mePct := float64(m.Me) / float64(max(1, m.MeAll)) * 100
	otherPct := 0.0
	for _, x := range m.Items {
		otherPct += x.OthersRate
	}
	sub := locales.MediaSub(say.Num(mePct), say.Msgs(m.Me), say.Num(otherPct))

	ui.Column().Style(s.Gap(24)).Children(func() {
		ui.Column().Children(func() {
			charts.Section(say.MediaConclusion(m), sub)
			if r.Stats.LineOld {
				ui.Text(locales.MediaOldLine()).Style(look.Muted, look.Tiny, s.Margin(-6, 0, 12, 0))
			}
			top := 0.1
			for _, x := range m.Items {
				top = max(top, x.MeRate, x.OthersRate)
			}
			top, ticks := charts.Scale(top, 100)
			nameCol := s.Of(s.Width(96), s.NoShrink(true), look.One)
			mineCol := s.Of(s.Width(116), s.NoShrink(true), s.NoWrap(true), s.TextAlign(s.End), s.FontFeatures("tnum"))
			othCol := s.Of(s.Width(52), s.NoShrink(true), s.NoWrap(true), s.TextAlign(s.End), s.FontFeatures("tnum"))
			k := look.Grow()
			look.WhenSeen(ui.Column().Children(func() {
				ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Height(28), s.BorderWidth(0, 0, 1, 0), look.Hair, s.Margin(0, 0, 6, 0), look.Muted, look.Tiny).Children(func() {
					ui.Text(locales.ChartPer100()).Style(look.Rest, look.One)
					ui.Row().Style(mineCol, s.Gap(6), s.Align(s.Center), s.Justify(s.End)).Children(func() { charts.Dot(true).Style(s.Width(8), s.Height(8)); ui.Text(locales.MediaYouCol()) })
					ui.Row().Style(othCol, s.Gap(6), s.Align(s.Center), s.Justify(s.End)).Children(func() {
						ui.Box().Style(s.Width(2), s.Height(12), s.Radius(1), s.Background(s.Palette.Text))
						ui.Text(locales.NameOthers())
					})
				})
				for i, x := range m.Items {
					tip := locales.MediaRowTip(say.NameOf(x.Name), say.Msgs(x.Me), say.Num(x.MeRate)+"%", say.Num(x.OthersRate)+"%")
					ui.Row().Label(tip).Tooltip(tip).Style(s.Gap(10), s.Align(s.Center), s.Height(34)).Children(func() {
						ui.Text(say.NameOf(x.Name)).Style(nameCol, s.FontSize(15))
						ui.Box().Style(look.Rest, s.Height(14)).Children(func() {
							if x.Me > 0 {
								ui.Box().Style(s.Width(s.Percent(max(charts.BarAt(x.MeRate, top), 0.8))), s.Height(14), s.Radius(3), s.Background(look.Me), look.Reach(k, i, len(m.Items), 0))
							}
							if x.OthersRate > 0 {
								ui.Box().Style(s.Position(s.Absolute), s.Left(s.Percent(charts.BarAt(x.OthersRate, top)*0.99)), s.Top(-3), s.Width(2), s.Height(20), s.Radius(1), s.Background(s.Palette.Text), look.Appear(k, i, len(m.Items)))
							}
						})
						ui.Text(locales.MediaCell(say.Commas(float64(x.Me)), say.Num(x.MeRate)+"%")).Style(mineCol, look.Bold, s.TextColor(look.MeText))
						ui.Text(say.Num(x.OthersRate)+"%").Style(othCol, look.Muted)
					})
				}
				ui.Row().Style(s.Gap(10), s.Height(18), s.Margin(4, 0, 0, 0), look.Muted, look.Tiny).Children(func() {
					ui.Box().Style(nameCol)
					ui.Box().Style(look.Rest, s.Height(18)).Children(func() { charts.RulerMarks(ticks, "%") })
					ui.Box().Style(mineCol)
					ui.Box().Style(othCol)
				})
			}), k)
		})

		hasStickers := slices.ContainsFunc(m.Items, func(x tone.MediaItem) bool { return x.Kind == chat.Sticker && x.Me > 0 })
		if len(m.Stickers) > 0 {
			top := m.Stickers[:min(6, len(m.Stickers))]
			maxN := max(1, top[0].N)
			k := look.Grow()
			look.WhenSeen(ui.Column().Children(func() {
				charts.Section(locales.MediaTopStickers(say.TimesOf(top[0].N)), locales.MediaTopStickersSub())
				for i, x := range top {
					label := say.StickerLabel(x.Word)
					tip := locales.MediaStickerTip(label, say.TimesOf(x.N))
					ui.Row().Label(tip).Tooltip(tip).Style(s.Gap(10), s.Align(s.Center), s.Height(32)).Children(func() {
						ui.Text(fmt.Sprint(i+1)).Style(s.Width(20), s.NoShrink(true), s.TextAlign(s.End), look.Muted, s.FontSize(13), s.FontFeatures("tnum"))
						ui.Text(label).Style(s.Width(164), s.NoShrink(true), look.One, s.FontSize(14))
						ui.Box().Style(look.Rest, s.Height(12)).Children(func() {
							ui.Box().Style(s.Width(s.Percent(max(float32(x.N)/float32(maxN)*100, 1.5))), s.Height(12), s.Radius(3), s.Background(look.Me), look.Reach(k, i, len(top), 0))
						})
						ui.Text(say.TimesOf(x.N)).Style(s.Width(76), s.NoShrink(true), s.NoWrap(true), s.TextAlign(s.End), look.Bold, s.FontFeatures("tnum"), s.TextColor(look.MeText))
					})
				}
			}), k)
		} else if hasStickers {
			ui.Text(locales.MediaNoNames()).Style(look.Muted, look.Tiny)
		}
	})
}
