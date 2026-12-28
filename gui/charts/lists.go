package charts

import (
	"fmt"
	"math"
	"slices"

	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 排行 ----------

// TopRow 是排行裡的一個人。
type TopRow struct {
	ID, Name string // id 決定頭像的顏色
	V        float64
	Note     string // 名字下面的小字，例如「上次說話是 2025/3/2」。不需要就不給
	Mine     bool
	At       int // 第幾名。不給就照排出來的順序，只列一部分的人時才需要
}

// TopList 是誰最多的橫條排行。會自己從大排到小；你排在很後面時，也會單獨列在最下面。
type TopList struct {
	Title, Sub string
	What, Unit string // 數字是什麼，例如「半夜 12 點到 5 點說的話」。unit 接在數字後面，不給就是「則」
	Rows       []TopRow
	Top        int                  // 先列幾名，不給是 8，其他收起來
	Show       func(float64) string // 數字怎麼寫。不給就是「1,234 則」
	More       string               // 展開的按鈕寫什麼，不給是「看全部 N 個人」
	Pick       func(id string)
	Print      float32
}

func (c TopList) Draw() {
	if c.Top == 0 {
		c.Top = 8
	}
	if c.Show == nil {
		c.Show = func(v float64) string {
			if c.Unit == "" {
				return say.Msgs(int(v))
			}
			return say.Commas(v) + c.Unit
		}
	}
	rows := slices.Clone(c.Rows)
	slices.SortStableFunc(rows, func(a, b TopRow) int {
		if a.V != b.V {
			return int(math.Copysign(1, b.V-a.V))
		}
		return 0
	})
	most, val, name := 0.0, float32(0), float32(0)
	for _, r := range rows {
		most = max(most, r.V)
		val = max(val, textWide(c.Show(r.V), s.Of(s.FontSize(14), look.Bold, s.FontFeatures("tnum"))))
		name = max(name, textWide(r.Name, s.Of(s.FontSize(14), s.FontWeight(s.Medium))), textWide(r.Note, look.Tiny))
	}
	name = min(name+2, 168) // 名字短就不要留一大塊空白，很長的切掉，滑過看得到全名
	Section(c.Title, c.Sub)
	if len(rows) == 0 {
		look.Para(locales.ChartNobody()).Style(look.Muted)
		return
	}
	row := func(k *ui.Animated, i, n int, r TopRow) {
		if r.At == 0 {
			r.At = i + 1
		}
		tell := locales.ChartPlace(fmt.Sprint(r.At), say.MemberName(r.Name, r.Mine), c.Show(r.V))
		if r.Note != "" {
			tell = locales.UiJoin(tell, r.Note)
		}
		attr := s.Of(s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center), s.AlignSelf(s.Stretch), s.Height(36), s.When(r.Note != "", s.Of(s.Height(46))))
		body := func() {
			ui.Text(fmt.Sprint(r.At)).Style(s.MinWidth(20), s.NoShrink(true), s.TextAlign(s.End), look.Muted, s.FontSize(13), s.FontFeatures("tnum"))
			if r.Mine {
				look.MyFace(26)
			} else {
				look.Face(r.ID, r.Name, 26)
			}
			ui.Column().Style(s.Width(name), s.NoShrink(true)).Children(func() {
				ui.Text(r.Name).TooltipTruncated().Style(look.One, s.LineHeight(1.35), s.FontWeight(s.Medium), s.When(r.Mine, s.Of(s.TextColor(look.MeText), look.Bold)))
				if r.Note != "" {
					ui.Text(r.Note).Style(look.One, look.Muted, look.Tiny, s.LineHeight(1.35))
				}
			})
			ui.Box().Style(look.Rest, s.Height(12)).Children(func() {
				col := s.Palette.BorderStrong
				if r.Mine {
					col = look.Me
				}
				if r.V > 0 { // 再少也留一小截，才不會跟 0 一樣
					ui.Box().Style(s.Width(s.Percent(float32(r.V/max(most, 1e-9)*100))), s.MinWidth(3), s.Height(12), s.Radius(3), s.Background(col), look.Reach(k, i, n, 0))
				}
			})
			ui.Text(c.Show(r.V)).Style(s.Width(val+2), s.NoShrink(true), s.NoWrap(true), s.TextAlign(s.End), look.Bold, s.FontFeatures("tnum"), s.When(r.Mine, s.Of(s.TextColor(look.MeText))))
		}
		if c.Pick == nil || c.Print > 0 {
			ui.Row().Label(tell).Style(attr).Children(body)
			return
		}
		ui.ButtonBase().Label(tell).Style(attr, s.Margin(0, -8), s.Padding(0, 8), s.Radius(8), look.Press, s.Hover(s.Background(look.Hover))).OnClick(func() { c.Pick(r.ID) }).Children(body)
	}
	head := min(c.Top, len(rows))
	if len(rows) == head+1 { // 只多一個就不用收了
		head++
	}
	self := slices.IndexFunc(rows, func(r TopRow) bool { return r.Mine })
	open := ui.NewSignal(false)
	k := GrowIn(c.Print)
	if c.What != "" {
		ui.Text(c.What).Style(look.Muted, look.Tiny, s.Margin(0, 0, 6, 0))
	}
	look.WhenSeen(ui.Column().Children(func() {
		for i, r := range rows[:head] {
			row(k, i, head, r)
		}
		if self >= head {
			ui.Column().Hidden(open).Children(func() {
				ui.Box().Style(s.Height(1), s.Margin(6, 0), s.Background(s.Palette.Border))
				row(k, self, self+1, rows[self])
			})
		}
	}), k)
	if head == len(rows) || c.Print > 0 {
		return
	}
	ui.Show(open, func() {
		more := look.Grow()
		look.WhenSeen(ui.Column().Style(look.Unfold).Children(func() {
			for i, r := range rows[head:] {
				row(more, head+i, len(rows), r)
			}
		}), more)
	})
	more := func() string {
		if open.Get() {
			return locales.UiShowLess()
		}
		if c.More != "" {
			return c.More
		}
		return locales.ChartAllPeople(len(rows))
	}
	ui.ButtonBase().Label(more).Style(look.Small(look.Ghost), s.AlignSelf(s.Start), s.Margin(6, 0, 0, 23)).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
		ui.Text(more)
	})
}

// ---------- 誰接誰的話 ----------

// ReplyRow 是一個人最常接誰的話。
type ReplyRow struct {
	Who, To TopRow  // 只看 id、name、mine
	N, All  int     // 接這個人幾次，這個人一共接了幾次話
	Usual   float64 // 只看話量的話，本來會接幾次。給了就在條子上畫一條細線，改說「特別常接」
}

// ReplyList 一個人一行，直接寫成一句話：「阿明 最常接 小美 的話」。不畫關係網，人一多就找不到誰是誰。
type ReplyList struct {
	Title, Sub string
	Rows       []ReplyRow
	Top        int // 先列幾個人，不給是 6
	print      float32
}

func (c ReplyList) Draw() {
	if c.Top == 0 {
		c.Top = 6
	}
	if c.Sub == "" {
		c.Sub = locales.ChartReplySub()
	}
	Section(c.Title, c.Sub)
	rows := slices.DeleteFunc(slices.Clone(c.Rows), func(r ReplyRow) bool { return r.All <= 0 })
	if len(rows) == 0 {
		look.Para(locales.ChartReplyFew()).Style(look.Muted)
		return
	}
	// 你排第一個，其他照接話的次數
	slices.SortStableFunc(rows, func(a, b ReplyRow) int {
		if a.Who.Mine != b.Who.Mine {
			return map[bool]int{true: -1, false: 1}[a.Who.Mine]
		}
		return b.All - a.All
	})
	name := func(r TopRow) string { return say.MemberName(r.Name, r.Mine) }
	who := float32(0)
	for _, r := range rows {
		who = max(who, textWide(name(r.Who), s.Of(s.FontSize(14), look.Bold)), textWide(name(r.To), s.Of(s.FontSize(14), look.Bold)))
	}
	// 頭像和空隙是 112，加上句子裡的字：「最常接」「的話」。英文後面不用再接字
	how, tail := "most", locales.ChartReplyTail()
	if slices.ContainsFunc(rows, func(r ReplyRow) bool { return r.Usual > 0 }) {
		how = "extra"
	}
	wide := 112 + float32(math.Ceil(float64(textWide(locales.ChartReplyVerb(how, "they"), s.FontSize(13))+textWide(tail, s.FontSize(13)))))
	who = min(who+2, 112)
	if c.print > 0 { // 圖片比較窄，名字短一點，條子才放得下
		who = min(who, (c.print-148-wide)/2)
	}
	person := func(r TopRow, size float32) {
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.MinWidth(0)).Children(func() {
			if r.Mine {
				look.MyFace(size)
			} else {
				look.Face(r.ID, r.Name, size)
			}
			ui.Text(name(r)).TooltipTruncated().Style(look.One, s.MaxWidth(who), s.FontWeight(s.Medium), s.When(r.Mine, s.Of(s.TextColor(look.MeText), look.Bold)))
		})
	}
	row := func(k *ui.Animated, i, n int, r ReplyRow) {
		share := float32(r.N) / float32(r.All) * 100
		how, usual := "most", float32(r.Usual)/float32(r.All)*100
		if usual > 0 {
			how = "extra"
		}
		you, whole := say.YouOr(r.Who.Mine), fmt.Sprintf("%.0f", share)
		tell := locales.ChartReplyTell(name(r.Who), you, how, name(r.To), whole, say.TimesOf(r.N))
		tip := locales.ChartReplyTip(name(r.Who), say.TimesOf(r.All), say.TimesOf(r.N), name(r.To))
		if usual > 0 {
			tell = locales.UiThen(tell, locales.ChartReplyUsual(fmt.Sprintf("%.0f", usual)))
			tip = locales.UiThen(tip, locales.ChartReplyUsual(say.Commas(math.Round(r.Usual))))
		}
		ui.Row().Label(tell).Tooltip(tip).
			Style(s.Gap(16), s.Align(s.Center), s.Height(44), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
			ui.Row().Style(s.Width(who*2+wide), s.NoShrink(true), s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Row().Style(s.Width(who+34), s.NoShrink(true)).Children(func() { person(r.Who, 26) })
				ui.Text(locales.ChartReplyVerb(how, you)).Style(look.Muted, s.FontSize(13), s.NoWrap(true))
				person(r.To, 26)
				if tail != "" {
					ui.Text(tail).Style(look.Muted, s.FontSize(13), s.NoWrap(true))
				}
			})
			ui.Box().Style(look.Rest, s.Height(10), s.Radius(3), s.Background(look.Them)).Children(func() {
				col := s.Palette.TextMuted
				if r.Who.Mine {
					col = look.Me
				}
				ui.Box().Style(s.Width(s.Percent(share)), s.MinWidth(3), s.Height(10), s.Radius(3), s.Background(col), look.Reach(k, i, n, 0))
				if usual > 0 {
					ui.Box().Style(s.Position(s.Absolute), s.Left(s.Percent(usual)), s.Top(-4), s.Width(2), s.Height(18), s.Radius(1), s.Background(s.Palette.Text), look.Appear(k, i, n))
				}
			})
			ui.RichText(func() {
				ui.Text(whole).Style(look.Bold, s.When(r.Who.Mine, s.Of(s.TextColor(look.MeText))))
				ui.Text(locales.UnitTimesTail()).Style(look.Muted, s.FontSize(13))
			}).Style(s.Width(56), s.NoShrink(true), s.NoWrap(true), s.TextAlign(s.End), s.FontFeatures("tnum"))
		})
	}
	ui.Row().Style(s.Gap(16), s.Align(s.Center), s.Height(26), look.Muted, look.Tiny).Children(func() {
		if how == "extra" {
			ui.Box().Style(s.Width(2), s.Height(14), s.Radius(1), s.NoShrink(true), s.Background(s.Palette.Text), s.Margin(0, -9, 0, 0))
			ui.Text(locales.ChartReplyLine()).Style(s.NoWrap(true))
		}
		ui.Box().Style(look.Rest)
		ui.Text(locales.ChartReplyKey()).Style(s.NoWrap(true))
	})
	head := min(c.Top, len(rows))
	if len(rows) == head+1 {
		head++
	}
	k, open := GrowIn(c.print), ui.NewSignal(false)
	look.WhenSeen(ui.Column().Children(func() {
		for i, r := range rows[:head] {
			row(k, i, head, r)
		}
	}), k)
	if head == len(rows) || c.print > 0 {
		return
	}
	ui.Show(open, func() {
		more := look.Grow()
		look.WhenSeen(ui.Column().Style(look.Unfold).Children(func() {
			for i, r := range rows[head:] {
				row(more, i, len(rows)-head, r)
			}
		}), more)
	})
	more := func() string {
		if open.Get() {
			return locales.UiShowLess()
		}
		return locales.ChartAllPeople(len(rows))
	}
	ui.ButtonBase().Label(more).Style(look.Small(look.Ghost), s.AlignSelf(s.Start), s.Margin(6, 0, 0, -9)).OnClick(func() { open.Set(!open.Peek()) }).Children(func() { ui.Text(more) })
}
