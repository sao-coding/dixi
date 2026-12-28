package imports

import (
	"fmt"
	"slices"
	"strings"

	"dixi/gui/app"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// HowtoDialog 教人怎麼拿到聊天紀錄。每個平台要怎麼講寫在 internal/chat 自己的檔案裡（chat.Guide）。
func HowtoDialog(a *app.App, box, right s.Attr) {
	steps := func(list ...string) {
		ui.Column().Style(s.Gap(10)).Children(func() {
			for i, t := range list {
				ui.Row().Style(s.Gap(12), s.Align(s.Start)).Children(func() {
					ui.Text(fmt.Sprint(i+1)).Style(s.Width(14), s.NoShrink(true), s.TextColor(look.MeText), look.Bold, s.LineHeight(1.6))
					look.Para(say.Ours(t)).Style(look.Rest)
				})
			}
		})
	}
	open := func(attr s.Attr, l chat.Web) {
		url := l.URL
		if say.English() { // LINE 的說明頁有英文版
			url = strings.Replace(url, "lang=zh-Hant", "lang=en", 1)
		}
		look.Act(attr, say.Ours(l.Text), "").OnClick(func() { a.C.OpenURL(url) })
	}
	var tabs []string
	var ways [][]chat.Guide // 同一個平台可能有好幾種下載方法
	for _, g := range chat.Guides() {
		i := slices.Index(tabs, g.Tab)
		if i < 0 {
			i = len(tabs)
			tabs, ways = append(tabs, g.Tab), append(ways, nil)
		}
		ways[i] = append(ways[i], g)
	}
	guide := func(g chat.Guide) {
		if g.Warn != "" {
			ui.Row().Style(s.Gap(11), s.Padding(12, 14), s.Radius(10), s.Background(look.Them)).Children(func() {
				look.Icon("ban", 17).Style(s.Margin(2, 0, 0, 0))
				ui.Column().Style(look.Rest, s.Gap(2)).Children(func() {
					ui.Text(locales.GuideRisk()).Style(look.Bold)
					look.Para(say.Ours(g.Warn)).Style(s.FontSize(13))
				})
			})
		}
		steps(g.Steps...)
		for _, n := range g.Notes {
			ui.Column().Style(s.Gap(4), s.Padding(14, 0, 0, 0), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
				ui.Text(say.Ours(n.Title)).Style(look.Bold)
				look.Para(say.Ours(n.Text)).Style(look.Muted, s.FontSize(13))
				if n.Link.URL != "" {
					ui.Row().Children(func() { open(s.Of(look.Plain, s.Margin(6, 0, 0, 0)), n.Link) })
				}
			})
		}
	}
	ui.Dialog(a.Howto, func(panel ui.Element) {
		panel.Label(locales.GuideTitle()).Style(box, s.Width(460), look.Low)
		at := ui.NewSignal(0)
		names := make([]string, len(tabs))
		for i, t := range tabs {
			names[i] = say.Ours(t)
		}
		ui.Text(locales.GuideTitle()).Style(look.H1, s.FontSize(18))
		ui.Row().Children(func() { look.Pills(at, locales.GuidePlatform(), names) })
		ui.DynamicOn(at.Get, func(k int) {
			ui.Column().Style(s.Gap(14)).Children(func() {
				way := ui.NewSignal(0)
				if len(ways[k]) > 1 {
					howtoWays(way, ways[k])
				}
				ui.DynamicOn(way.Get, func(i int) { // 視窗矮的時候只捲中間，按鈕才不會掉到外面
					fixed := float32(230)
					if len(ways[k]) > 1 {
						fixed += 78
					}
					ui.ScrollView().Style(s.MaxHeight(func() s.Length { return s.Px(max(a.C.Size().Get().Height*0.92-fixed, 160)) })).Children(func() {
						ui.Column().Style(s.Gap(14), s.NoShrink(true)).Children(func() { guide(ways[k][i]) })
					})
				})
				ui.Row().Style(right).Children(func() {
					look.Act(look.Plain, locales.UiClose(), "").OnClick(func() { a.Howto.Set(false) })
					ui.DynamicOn(way.Get, func(i int) { open(look.Solid, ways[k][i].Link) })
				})
			})
		})
	})
}

// howtoWays 選要用哪一種方法下載，差在哪直接寫在上面。
func howtoWays(at *ui.Signal[int], gs []chat.Guide) {
	g := ui.SegmentedBase(at)
	g.Group.Label(locales.GuideWay()).Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Stretch)).Children(func() {
		for _, x := range gs {
			g.Segment().Label(locales.UiJoin(say.Ours(x.Name), say.Ours(x.Brief))).Style(look.Rest, s.Basis(0), s.Direction(s.Vertical), s.Align(s.Start), s.Gap(2), s.Padding(10, 13), s.Radius(10), s.BorderWidth(1), look.Line, look.Press, look.Focus,
				s.Hover(s.Background(look.Hover)), s.Checked(s.Background(look.Them), s.BorderColor(s.Palette.TextMuted))).Children(func() {
				ui.Text(say.Ours(x.Name)).Style(look.Bold)
				ui.Text(say.Ours(x.Brief)).Style(look.Muted, s.FontSize(13), s.LineHeight(1.45))
			})
		}
	})
}
