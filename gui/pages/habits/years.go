package habits

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"dixi/gui/app"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/core"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 做人格時，每一年算多少。畫面上只有四個檔位：核心、中、少、不採用；長條是算出來每一年占幾成。

var (
	amber     = s.LightDark(s.Hex("#8a5a00"), s.Hex("#e2b355"))
	yearOrder = []tone.Level{tone.LevelCore, tone.LevelMid, tone.LevelLittle, tone.LevelNone}
)

// internal/tone 說的整句：年份的提醒、每一年的特色，還有送給 AI 前給你看的幾件事實。
var _ = say.Hear(
	say.As("你的紀錄大多是 %d 到 %d 年的，做出來的口吻會比較像那時候的你。", func(v []string) string { return locales.YearsMostlySpan(v[0], v[1]) }),
	say.As("你的紀錄大多是 %d 年的，做出來的口吻會比較像那時候的你。", func(v []string) string { return locales.YearsMostly(v[0]) }),
	say.As("一則 %d 字・常用%s結尾", func(v []string) string { return locales.YearsTraitOftenEnd(v[0], strings.Trim(v[1], "「」")) }),
	say.As("一則 %d 字・少用%s結尾", func(v []string) string { return locales.YearsTraitRareEnd(v[0], strings.Trim(v[1], "「」")) }),
	say.As("一則 %d 字・常打%s", func(v []string) string { return locales.YearsTraitOften(v[0], say.NameIn(v[1])) }),
	say.As("一則 %d 字・很少打%s", func(v []string) string { return locales.YearsTraitRare(v[0], say.NameIn(v[1])) }),
	say.As("一則 %d 字", func(v []string) string { return locales.YearsTrait(v[0]) }),
	say.As("一則訊息大約 %d 個字", func(v []string) string { return locales.YearsFactLen(v[0]) }),
	say.As("九成不超過 %d 個字。跟你聊天的人大約 %d 個字。", func(v []string) string { return locales.YearsFactLenSub(v[0], v[1]) }),
	say.As("每 10 次回話，約 %.0f 次會連發好幾則", func(v []string) string { return locales.YearsFactBurst(v[0]) }),
	say.As("你習慣把一句話拆開送，不是打成一大段。", say.Just(locales.YearsFactBurstSub)),
	say.As("通常一次只回一則", say.Just(locales.YearsFactOne)),
	say.As("連發好幾則的情況只有 %.0f%%。", func(v []string) string { return locales.YearsFactOneSub(v[0] + "%") }),
	say.As("每 100 則，你有 %s 則，別人平均 %s 則。", func(v []string) string { return locales.YearsFactPer(v[0], v[1]) }),
	say.As("你用%s的次數是別人的 %.1f 倍", func(v []string) string { return locales.YearsFactTimes(say.NameOf(v[0]), v[1]) }),
	say.As("你幾乎不用%s", func(v []string) string { return locales.YearsFactNever(say.NameOf(v[0])) }),
	say.As("你會用%s，別人幾乎不用", func(v []string) string { return locales.YearsFactOnlyYou(say.NameOf(v[0])) }),
	say.As("你比別人少用%s", func(v []string) string { return locales.YearsFactLess(say.NameOf(v[0])) }),
)

// showHabit 把習慣的寫法（資料，也寫進 SKILL.md）換成畫面上的字。
func showHabit(show string) string {
	if w, ok := strings.CutPrefix(show, "句尾的「"); ok {
		return locales.YearsEnding(strings.TrimSuffix(w, "」"))
	}
	if w, ok := strings.CutPrefix(show, "「"); ok {
		return locales.ToneQuoted(strings.TrimSuffix(w, "」"))
	}
	return say.NameOf(show)
}

func showHabits(shows []string) (out []string) {
	for _, x := range shows {
		out = append(out, showHabit(x))
	}
	return out
}

func levelName(l tone.Level) string {
	return locales.YearsLevel([]string{"none", "little", "mid", "core"}[min(max(l, 0), tone.LevelCore)])
}

// yearsBlock 是「這一年算多少」。
func yearsBlock(a *app.App, r *tone.Result) {
	if r == nil || len(r.Years) == 0 {
		return
	}
	if a.YearsOpen == nil {
		a.YearsOpen = ui.NewSignal(false)
	}
	start := map[int]tone.Level{}
	for _, y := range r.Years {
		start[y.Year] = a.LevelOf(y)
	}
	levels := ui.NewSignalFunc(start, maps.Equal[map[int]tone.Level, map[int]tone.Level])
	now := func(lv map[int]tone.Level) []tone.YearPart {
		out := slices.Clone(r.Years)
		for i := range out {
			out[i].Level = lv[out[i].Year]
		}
		return out
	}
	// set 改幾年的檔位，長條馬上動，背景再重算
	set := func(change map[int]tone.Level) {
		n := maps.Clone(levels.Peek())
		maps.Copy(n, change)
		levels.Set(n)
		a.ChangeYears(func(s *core.Settings) {
			m := maps.Clone(s.YearLevels)
			if m == nil {
				m = map[int]tone.Level{}
			}
			maps.Copy(m, change)
			s.YearLevels = m
		})
	}
	touched := func() bool {
		lv := levels.Get()
		return slices.ContainsFunc(r.Years, func(y tone.YearPart) bool { return lv[y.Year] != y.Suggested })
	}
	restore := func() {
		n := map[int]tone.Level{}
		for _, y := range r.Years {
			n[y.Year] = y.Suggested
		}
		levels.Set(n)
		a.ChangeYears(func(s *core.Settings) { s.YearLevels, s.Years = nil, 0 })
	}

	// 設定從別的地方改了（例如「改成看全部」），這裡也要跟著
	ui.Watch(func() string { return fmt.Sprint(a.Settings.Get().YearLevels) }, func(_, _ string) {
		n := maps.Clone(levels.Peek())
		for y, l := range a.Settings.Peek().YearLevels {
			if _, ok := n[y]; ok {
				n[y] = l
			}
		}
		levels.Set(n)
	})

	box := ui.Column().Style(s.Width(s.Fill), s.Gap(18)).Children(func() {
		ui.Row().Style(s.Gap(16), s.Align(s.Start)).Children(func() {
			ui.Column().Style(look.Rest, s.Gap(1)).Children(func() {
				ui.Text(locales.YearsTitle()).Style(look.H2)
				ui.Text(locales.YearsSub()).Style(look.Muted, s.FontSize(13), s.LineHeight(1.5))
			})
			if a.State.Peek().Target == "" {
				birthField(a)
			}
		})
		if r.Note != "" {
			ui.Text(say.Ours(r.Note)).Style(s.Padding(10, 14), s.Radius(10), s.Background(look.Side), s.FontSize(13), s.LineHeight(1.6))
		}
		yearChart(r.Years, levels, now)
		ui.Column().Children(func() {
			for i := len(r.Years) - 1; i >= 0; i-- {
				yearRow(a, r.Years[i], levels, set)
			}
		})
		ui.Show(a.YearsOpen.Get, func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center), look.Unfold).Children(func() {
				ui.Text(locales.YearsCutoff()).Style(look.Muted, s.FontSize(13))
				names := []string{""}
				for _, y := range r.Years[1:] {
					names = append(names, strconv.Itoa(y.Year))
				}
				at := ui.NewSignal("")
				ui.Watch(at.Get, func(v, _ string) {
					from, err := strconv.Atoi(v)
					if err != nil {
						return
					}
					change := map[int]tone.Level{}
					for _, y := range r.Years {
						if y.Year < from {
							change[y.Year] = tone.LevelNone
						}
					}
					set(change)
				})
				ui.SelectNamed(at, names, func(n string) string {
					if n == "" {
						return locales.YearsPickYear()
					}
					return locales.YearsBefore(n)
				}).Label(locales.YearsCutoff()).Style(s.Width(150), s.Height(32), s.FontSize(13))
			})
		})
		ui.Row().Style(s.Gap(12), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), look.Line, s.Padding(14, 0, 0, 0)).Children(func() {
			used := func() int {
				n, lv := 0, levels.Get()
				for _, y := range r.Years {
					if lv[y.Year] > tone.LevelNone {
						n += y.Turns
					}
				}
				return n
			}
			ui.Column().Style(look.Rest, s.Gap(1)).Children(func() {
				ui.Text(func() string {
					if used() == 0 {
						return locales.YearsNone()
					}
					return locales.YearsUsing(used(), say.Thousands(used()))
				}).Style(look.Bold, s.FontFeatures("tnum"))
				ui.Show(func() bool { return used() < tone.FewTurns }, func() {
					ui.Text(func() string {
						if used() == 0 {
							return locales.YearsNothing()
						}
						return locales.YearsFew()
					}).Style(s.TextColor(amber), s.FontSize(13))
				})
			})
			ui.Show(touched, func() { look.Act(look.Small(look.Ghost), locales.YearsRestore(), "").OnClick(restore) })
			look.Act(look.Small(look.Plain), "", "").Label(locales.YearsAdjust()).OnClick(func() { a.YearsOpen.Set(!a.YearsOpen.Peek()) }).Children(func() {
				ui.Text(func() string {
					if a.YearsOpen.Get() {
						return locales.YearsCollapse()
					}
					return locales.YearsAdjust()
				})
			})
		})
	})
	a.YearsBox = box
	if a.ToYears {
		a.ToYears = false
		a.C.After(60*look.Ms, func() {
			if box.Valid() {
				box.ScrollIntoView(ui.ScrollIntoViewOptions{})
			}
		})
	}
}

// birthField 是出生年，選填。
func birthField(a *app.App) {
	at := ""
	if b := a.Settings.Peek().Birth; b > 0 {
		at = strconv.Itoa(b)
	}
	value := ui.NewSignal(at)
	ui.Watch(value.Get, func(v, _ string) {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		ok := err == nil && n >= 1920 && n <= time.Now().Year()
		if v == "" {
			n, ok = 0, true
		}
		if ok && n != a.Settings.Peek().Birth {
			a.ChangeYears(func(s *core.Settings) { s.Birth = n })
		}
	})
	ui.Column().Style(s.Gap(3), s.NoShrink(true), s.Align(s.End)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(locales.YearsBirth()).Style(s.FontSize(13))
			ui.TextInput(value).Placeholder(locales.YearsOptional()).Label(locales.YearsBirth()).Style(s.Width(76), s.Height(30), s.FontSize(13))
		})
		ui.Text(locales.YearsBirthNote()).Style(look.Muted, look.Tiny)
	})
}

// yearChart 是每一年占幾成的直條圖。
func yearChart(years []tone.YearPart, levels *ui.Signal[map[int]tone.Level], now func(map[int]tone.Level) []tone.YearPart) {
	const h = float32(132)
	share := func() []float64 { return tone.Shares(now(levels.Get())) }
	topOf := func(v []float64) float32 { // 縱軸最上面：20% 的倍數
		return float32(max(1, math.Ceil(slices.Max(v)*100/20)) * 20)
	}
	top := func() float32 { return topOf(share()) }
	k := look.Grow()
	tall := make([]*ui.Animated, len(years))
	for i := range years {
		tall[i] = ui.NewAnimated(0, ui.Animation{Duration: 420 * look.Ms})
	}
	aim := func(v []float64) {
		for i := range tall {
			tall[i].Set(float32(v[i]*100) / topOf(v))
		}
	}
	ui.Watch(func() string { return fmt.Sprint(share()) }, func(_, _ string) { aim(tone.Shares(now(levels.Peek()))) })
	aim(tone.Shares(now(levels.Peek())))
	age := slices.ContainsFunc(years, func(y tone.YearPart) bool { return y.Age >= 0 })

	row := ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Start)).Children(func() {
		ui.Box().Style(s.Width(34), s.Height(h+22), s.NoShrink(true)).Children(func() {
			for i := range 3 {
				ui.Text(func() string { return fmt.Sprintf("%.0f%%", top()*float32(2-i)/2) }).
					Style(s.Position(s.Absolute), s.Right(0), s.Top(14+h*float32(i)/2), look.Muted, look.Tiny, s.FontFeatures("tnum"), s.NoWrap(true))
			}
		})
		ui.Box().Style(look.Rest).Children(func() {
			for i := range 3 {
				ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(22+h*float32(i)/2), s.Height(1), s.Background(s.Palette.Border))
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Start)).Children(func() {
				for i, y := range years {
					ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Align(s.Center)).Label(locales.YearsYear(fmt.Sprint(y.Year))).Children(func() {
						ui.Box().Style(s.Width(s.Fill), s.Height(h+23)).Children(func() {
							ui.Box().Style(s.Position(s.Absolute), s.Bottom(0), s.Left(s.Percent(22)), s.Right(s.Percent(22)), s.Height(h), s.Radius(3, 3, 0, 0), s.Background(look.Me),
								ui.LivePose(func() s.Transform {
									return s.Transform{ScaleY: max(tall[i].Get()*look.Part(k.Get(), i, len(years)), 0.001), OriginY: s.Frac(1)}
								}))
							ui.Text(func() string {
								if v := share()[i]; v > 0 {
									return fmt.Sprintf("%.0f%%", max(1, v*100))
								}
								return ""
							}).Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.TextAlign(s.Center), look.Tiny, look.Bold, s.TextColor(look.MeText), s.FontFeatures("tnum"), s.NoWrap(true),
								ui.LivePose(func() s.Transform {
									return s.Transform{Y: -h*tall[i].Get()*look.Part(k.Get(), i, len(years)) - 2}
								}))
						})
						ui.Text(func() string {
							if len(years) > 12 {
								return fmt.Sprintf("'%02d", y.Year%100)
							}
							return strconv.Itoa(y.Year)
						}).Style(look.Tiny, s.Margin(6, 0, 0, 0), s.FontFeatures("tnum"), s.NoWrap(true))
						if age {
							ui.Text(func() string {
								if y.Age < 0 {
									return " "
								}
								if len(years) > 12 {
									return locales.YearsAge(fmt.Sprint(y.Age))
								}
								return locales.YearsAgeLong(fmt.Sprint(y.Age))
							}).Style(look.Tiny, look.Muted, s.NoWrap(true))
						}
					})
				}
			})
		})
	})
	look.WhenSeen(row, k)
}

// yearRow 是一年的樣子：最常用的、一句特徵；打開「調整各年」時可以換檔位。
func yearRow(a *app.App, y tone.YearPart, levels *ui.Signal[map[int]tone.Level], set func(map[int]tone.Level)) {
	lv := func() tone.Level { return levels.Get()[y.Year] }
	ui.Row().Style(s.Width(s.Fill), s.MinHeight(36), s.Gap(12), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
		ui.Text(strconv.Itoa(y.Year)).Style(s.Width(40), s.NoShrink(true), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.NoWrap(true))
		ui.Show(func() bool { return !a.YearsOpen.Get() }, func() {
			ui.Text(func() string { return levelName(lv()) }).Style(s.Width(52), s.NoShrink(true), s.FontSize(13), s.NoWrap(true), s.When(func() bool { return lv() == tone.LevelNone }, look.Muted))
		}, func() {
			// 內建的分段按鈕在深色下看不出選哪個，所以自己畫：選到的那格反白（橘色只代表你，這裡不用）
			ui.Row().Role(ui.RoleRadioGroup).Label(locales.YearsHowMuch(fmt.Sprint(y.Year))).Style(s.Gap(2), s.Padding(2), s.Radius(9), s.Background(look.Them), s.NoShrink(true)).Children(func() {
				for _, l := range yearOrder {
					on := func() bool { return lv() == l }
					ui.ButtonBase().Role(ui.RoleRadio).Label(locales.YearsYearLevel(fmt.Sprint(y.Year), levelName(l))).Checked(on).
						Style(s.Height(24), s.Padding(0, 10), s.Radius(7), s.Align(s.Center), s.Justify(s.Center), s.FontSize(12), look.Muted, look.Press, s.Hover(s.TextColor(s.Palette.Text)),
							s.When(on, s.Of(s.Background(s.Palette.Text), s.TextColor(s.Palette.Background), s.FontWeight(s.Semibold), s.Hover(s.TextColor(s.Palette.Background))))).
						OnClick(func() {
							if !on() {
								set(map[int]tone.Level{y.Year: l})
							}
						}).Children(func() { ui.Text(levelName(l)).Style(s.NoWrap(true)) })
				}
			})
		})
		if y.Thin() {
			ui.Text(locales.YearsThin()).Style(look.Rest, look.Muted, s.FontSize(13), look.One)
		} else {
			ui.Text(strings.Join(showHabits(y.Top), "  ")).Style(s.Width(120), s.MinWidth(0), s.NoShrink(false), s.FontSize(13), look.One)
			ui.Text(say.Ours(y.Trait)).Style(look.Rest, s.FontSize(13), look.One)
		}
		ui.Text(locales.YearsTurns(y.Turns, say.Thousands(y.Turns))).Style(look.Muted, look.Tiny, s.NoShrink(true), s.FontFeatures("tnum"), s.NoWrap(true))
	})
}

// HabitCard 是送出前讓使用者看的：以前常打、現在幾乎不打的。勾著的會寫進「不要這樣」。
func HabitCard(a *app.App) {
	st := a.State.Peek()
	if st.Result == nil {
		return
	}
	h := st.Result.Habits
	skipped := func(x tone.Habit) bool { return st.SkipWords[x.Word] }
	gone := slices.DeleteFunc(slices.Clone(h.Gone), skipped)
	if len(gone) == 0 {
		return
	}
	ui.Column().Style(s.Padding(12, 14), s.Gap(8), s.Radius(10), s.Background(look.Side)).Children(func() {
		ui.Column().Style(s.Gap(1)).Children(func() {
			ui.Text(locales.YearsGoneTitle()).Style(look.Bold)
			ui.Text(locales.YearsGoneSub()).Style(look.Muted, look.Tiny)
		})
		a.Neutral(func() {
			for i := 0; i < len(gone); i += 2 { // 兩欄，項目多的時候視窗小也放得下
				ui.Row().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
					for j := i; j < i+2; j++ {
						ui.Box().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(26), s.Justify(s.Center)).Children(func() {
							if j >= len(gone) {
								return
							}
							x := gone[j]
							on := ui.NewSignal(!st.StillUse[x.Key])
							ui.Checkbox(on, showHabit(x.Show)).OnChange(func() {
								still := !on.Peek()
								a.Edit(func(s *app.Saved) {
									m := maps.Clone(s.StillUse)
									if m == nil {
										m = map[string]bool{}
									}
									m[x.Key] = still
									s.StillUse = m
								})
							})
						})
					}
				})
			}
		})
	})
}
