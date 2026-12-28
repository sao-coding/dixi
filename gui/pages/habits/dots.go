package habits

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"dixi/gui/app"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 每一則訊息一點 ----------

// dotField 把你傳過的每一則訊息畫成一點。滑到哪一點就看得到是哪一句；找一個詞，講過的那幾點就亮起來。
func dotField(a *app.App, r *tone.Result) {
	dots := a.DotsOf(r)
	ui.Row().Style(s.Gap(20), s.Align(s.End), s.Padding(0, 0, 12, 0)).Children(func() {
		ui.Column().Style(look.Rest, s.Gap(1)).Children(func() {
			ui.Text(locales.ChartEveryLine(say.KindCode(a.Kind.Peek()))).Style(look.H2)
			ui.Text(locales.ChartDotsHow()).Style(look.Muted, s.FontSize(13), s.LineHeight(1.5))
		})
		f := ui.SearchField(a.Find).Placeholder(locales.ChartFindWord()).Label(locales.ChartFindWord())
		f.Style(s.Width(230), s.NoShrink(true), s.Background(look.Them), s.BorderWidth(0), s.Radius(8))
	})
	ui.Watch(a.Find.Get, func(now, _ string) {
		if w := strings.TrimSpace(now); w != "" || a.Lit.Peek().Word != "" {
			a.Lit.Set(app.Lit{Word: w})
		}
	})
	dotPlot(a, r, dots)
	if words := slices.DeleteFunc(slices.Clone(r.Profile.Phrases), func(x tone.Phrase) bool { return a.State.Peek().SkipWords[x.Word] }); len(words) > 0 {
		ui.Row().Style(look.Wrap, s.Align(s.Center), s.Margin(12, 0, 0, 0)).Children(func() {
			ui.Text(locales.ChartCatchphrases()).Style(look.Muted, s.FontSize(13), s.Margin(0, 4, 0, 0))
			for _, w := range words[:min(len(words), 7)] {
				on := func() bool { return a.Lit.Get().Word == w.Word }
				ui.ButtonBase().Style(look.Chip, s.FontSize(13), s.When(on, s.Of(s.TextColor(look.MeText), look.Bold))).OnClick(func() {
					if a.Find.Peek() == w.Word {
						a.Find.Set("")
					} else {
						a.Find.Set(w.Word)
					}
				}).Children(func() { ui.Text(w.Word) })
			}
			look.Act(look.Small(look.Ghost), locales.ChartAutoReplies(), "").OnClick(func() { a.OpenMute("") })
		})
	}
}

func dotPlot(a *app.App, r *tone.Result, dots []tone.Dot) {
	const h = float32(300)
	m := charts.MapOf(dots, 44, 22)
	size, alpha := charts.Grain(len(dots))
	hot := func(alpha float32) s.Color {
		return s.LightDark(s.Hex(look.LightC["me"]).Alpha(alpha), s.Hex(look.DarkC["meText"]).Alpha(alpha))
	}
	pick := func(l app.Lit) []tone.Dot {
		if l == (app.Lit{}) {
			return dots
		}
		var out []tone.Dot
		for _, d := range dots {
			if l.Has(d) {
				out = append(out, d)
			}
		}
		return out
	}
	show, at := pick(a.Lit.Peek()), ui.NewSignal(-1)
	var box ui.Rect
	find := func(px, py float32) int {
		if box.W <= m.Left {
			return -1
		}
		b := ui.Rect{W: box.W, H: box.H}
		per := float64(m.T1-m.T0) / float64(box.W-m.Left-6)
		reach, mid := int64(per*14), m.T0+int64(float64(px-m.Left)*per)
		best, dist := -1, float32(14*14)
		for i := sort.Search(len(show), func(i int) bool { return show[i].T >= mid-reach }); i < len(show) && show[i].T <= mid+reach; i++ {
			dx, dy := m.X(show[i].T, b)-px, m.Y(show[i].T, b)-py
			if d := dx*dx + dy*dy; d < dist {
				best, dist = i, d
			}
		}
		return best
	}
	// 沒在找東西時整張是橘的；一開始找，橘的淡掉、灰的浮上來，再冒出找到的那幾點
	all := ui.AnimateTo(func() float32 {
		if a.Lit.Get() == (app.Lit{}) {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 260 * look.Ms, NonMotion: true})
	k := look.Grow()
	layer := s.Of(s.Position(s.Absolute), s.Left(0), s.Top(0), look.Fill)
	var top ui.Element
	look.WhenSeen(ui.Box().Style(s.Width(s.Fill), s.Height(h), s.Overflow(s.Clip)).Children(func() {
		// 點只畫一次存成圖，動的是上面那塊遮板，一萬多點也不會卡
		ui.Box().Style(layer, ui.LiveOpacity(func() float32 { return 1 - all.Get() })).Draw(func(p *ui.Painter, b ui.Rect) {
			m.Paint(p, b, dots, size, s.LightDark(s.Hex("#17171a").Alpha(0.13), s.Hex("#ececef").Alpha(0.15)))
		}).Cache()
		ui.Box().Style(layer, ui.LiveOpacity(all)).Draw(func(p *ui.Painter, b ui.Rect) { m.Paint(p, b, dots, size, hot(alpha)) }).Cache()
		ui.Show(func() bool { return k.Get() < 1 }, func() {
			ui.Box().Style(layer, s.Background(s.Palette.Background), ui.LivePose(func() s.Transform { return s.Transform{XPercent: 100 * ui.EaseInOut(k.Get())} }))
		})
		ui.Box().Style(layer).Label(locales.ChartDotsLabel(len(dots), say.Commas(float64(len(dots))))).Draw(func(p *ui.Painter, b ui.Rect) {
			box = b
			m.Axes(p, b)
		})
		ui.DynamicOn(a.Lit.Get, func(l app.Lit) {
			if l == (app.Lit{}) {
				return
			}
			hits := pick(l)
			big, strong := size+3.2, float32(0.95)
			if len(hits) > 1500 {
				big, strong = size+0.6, 0.7
			}
			come := ui.Keyframes([]ui.Keyframe{{At: 0, Value: 0}, {At: 620 * look.Ms, Value: 1}})
			var ink ui.Element
			ink = ui.Box().Style(layer).Draw(func(p *ui.Painter, b ui.Rect) {
				for i, d := range hits {
					t := look.Part(come.Peek(), i, len(hits))
					if t <= 0 {
						continue
					}
					w := big * t * (1 + 2.4*(1-t)) // 冒出來時先大一點再縮回去
					p.Fill(ui.Rect{X: m.X(d.T, b) - w/2, Y: m.Y(d.T, b) - w/2, W: w, H: w}, hot(strong), w/2)
				}
			})
			ui.Watch(come.Get, func(_, _ float32) { ink.Repaint() })
		})
		top = ui.Box().Style(layer).Draw(func(p *ui.Painter, b ui.Rect) {
			if i := at.Peek(); i >= 0 && i < len(show) {
				p.Fill(ui.Rect{X: m.X(show[i].T, b) - 5, Y: m.Y(show[i].T, b) - 5, W: 10, H: 10}, s.Palette.Text, 5)
			}
		}).OnPointerMove(func(px, py float32) {
			if i := find(px, py); i != at.Peek() {
				at.Set(i)
				top.Repaint()
			}
		}).OnClick(func() {
			if i := at.Peek(); i >= 0 {
				a.Around(r.DotIDs[show[i].Who], show[i])
			}
		})
	}), k)
	ui.Watch(a.Lit.Get, func(l, _ app.Lit) {
		show = pick(l)
		at.Set(-1)
		top.Repaint()
	})
	// 位置固定留一行，滑過去不會讓版面跳動。話太長時，這塊往下蓋在別的東西上面，才看得到整句
	long := func() bool { return at.Get() >= 0 }
	ui.Box().Style(s.Width(s.Fill), s.Height(46), s.Margin(8, 0, 0, 0), s.ZIndex(2)).Children(func() {
		ui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.MinHeight(46), s.Gap(12), s.Align(s.Center), s.Padding(0, 6, 0, 14), s.Radius(10), s.Background(look.Side), s.When(long, s.Of(s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: s.RGBA(0, 0, 0, 0.16)})))).Children(func() {
			ui.Dynamic(func() {
				l, i := a.Lit.Get(), at.Get()
				now := pick(l)
				switch {
				case i >= 0 && i < len(now):
					d := now[i]
					ui.Text(d.Text).Style(look.Rest, s.TextColor(look.MeText), s.FontWeight(s.Medium), s.FontSize(15), s.LineHeight(1.5), s.Padding(11, 0), s.MaxLines(10))
					ui.Column().Style(s.NoShrink(true), s.Align(s.End), s.Padding(0, 8, 0, 0), s.Gap(0)).Children(func() {
						ui.Text(locales.UiJoin(say.ToWhom(r, d.Who), say.When(d.T))).Style(look.Muted, s.FontSize(13), s.LineHeight(1.35))
						ui.Text(locales.ChartClickDot()).Style(look.Muted, look.Tiny, s.LineHeight(1.35))
					})
				case l == (app.Lit{}):
					ui.Text(locales.ChartHoverDot()).Style(look.Muted)
				default:
					ui.Text(litSum(r, l, now)).Style(look.Rest, look.One)
					look.Act(look.Ghost, locales.UiShowAll(), "").OnClick(func() { a.Find.Set(""); a.Lit.Set(app.Lit{}) })
				}
			})
		})
	})
}

// litSum 用一句話說亮起來的是什麼。
func litSum(r *tone.Result, l app.Lit, show []tone.Dot) string {
	if len(show) == 0 {
		return locales.ChartNeverSaid(l.Word)
	}
	n := say.MsgsRound(len(show))
	if l.Word == "" {
		return locales.ChartLit(l.Name, n)
	}
	per, best := map[int]int{}, show[0].Who
	for _, d := range show {
		if per[d.Who]++; per[d.Who] > per[best] {
			best = d.Who
		}
	}
	return locales.ChartWordSum(l.Word, n, say.ToWhom(r, best), say.Day(show[len(show)-1].T))
}

// records 是你的紀錄。點一項，上面那張圖就亮起那幾點。
func records(a *app.App, r *tone.Result) {
	rec := r.Stats.Records
	span := func(x tone.Record) string {
		if a, b := say.Day(x.From), say.Day(x.To); a != b {
			return locales.UnitFromTo(a, b)
		}
		return say.Day(x.From)
	}
	to := func(x tone.Record) string {
		if x.Who < 0 || x.Who >= len(r.DotNames) {
			return say.Day(x.From)
		}
		return locales.UiJoin(say.ToWhom(r, x.Who), say.Day(x.From))
	}
	type item struct {
		name string
		unit func(n int) string // 數字後面的字，英文要看是不是一個
		note string
		n    int
		lit  app.Lit
	}
	days, msg := locales.UnitDaysWord, locales.UnitMsgsWord
	of := func(name string, unit func(int) string, note string, x tone.Record) item {
		return item{name, unit, note, x.N, app.Lit{Name: name, From: x.From, To: x.To}}
	}
	items := []item{
		of(locales.ChartStreak(), days, span(rec.Streak), rec.Streak),
		of(locales.ChartBusiest(), msg, span(rec.Busiest), rec.Busiest),
		of(locales.ChartBurst(), msg, to(rec.Burst), rec.Burst),
		of(locales.ChartLongest(), locales.UnitCharsWord, to(rec.Longest), rec.Longest),
		{locales.ChartNights(), locales.UnitNightsWord, locales.ChartNightsNote(), rec.Nights, app.Lit{Name: locales.ChartNightsLit(), Nights: true}},
		of(locales.ChartSilence(), days, span(rec.Silence), rec.Silence),
	}
	items = slices.DeleteFunc(items, func(x item) bool { return x.n == 0 })
	ui.Column().Children(func() {
		charts.Section(locales.ChartRecords(), locales.ChartRecordsHow())
		k := look.Grow()
		head := ui.Box().Style(s.Width(s.Fill), s.Height(1))
		look.WhenSeen(head, k)
		for i := 0; i < len(items); i += 3 {
			ui.Row().Style(s.Gap(28), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
				for m := range 3 {
					if i+m >= len(items) {
						ui.Box().Style(look.Rest, s.Basis(0))
						continue
					}
					x := items[i+m]
					on := func() bool { return a.Lit.Get() == x.lit }
					ui.Column().Role(ui.RoleButton).Focusable().Label(fmt.Sprintf("%s %d %s", x.name, x.n, x.unit(x.n))).Style(look.Rest, s.Basis(0), s.Padding(14, 0, 16, 0), s.Gap(1), look.Press, s.TextColor(s.Palette.Text), s.Hover(s.TextColor(look.MeText)), s.When(on, s.Of(s.TextColor(look.MeText)))).OnClick(func() {
						now := x.lit
						if a.Lit.Peek() == now {
							now = app.Lit{}
						}
						a.Lit.Set(now) // 要先亮再清搜尋字，不然清掉時會把亮點也關掉
						a.Find.Set("")
						if a.Over.Y() > 90 { // 捲回去，才看得到圖上亮了哪裡
							a.Over.ScrollTo(0, 90)
						}
					}).Children(func() {
						ui.Text(x.name).Style(look.Muted, s.FontSize(13))
						ui.Row().Style(s.Gap(6), s.Align(s.End)).Children(func() {
							ui.Text(func() string { // 數字從 0 跳上去
								return strings.TrimSpace(say.Thousands(int(math.Round(float64(x.n) * float64(look.Part(k.Get(), i+m, len(items)))))))
							}).Style(s.FontSize(30), s.LineHeight(1.25), s.FontWeight(s.Bold), s.FontFeatures("tnum"))
							ui.Text(x.unit(x.n)).Style(s.LineHeight(2.2), s.FontWeight(s.Medium))
						})
						ui.Text(x.note).Style(look.Muted, look.Tiny, look.One)
					})
				}
			})
		}
	})
}
