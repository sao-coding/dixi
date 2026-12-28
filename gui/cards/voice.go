package cards

import (
	"cmp"
	"dixi/locales"
	"fmt"
	"image"
	"slices"
	"strings"
	"time"

	"dixi/gui/app"
	"dixi/gui/charts"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/lang"
	"dixi/internal/tone"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 「你的語氣」直式分享長圖 ----------

// voiceView 把你自己的整體說話習慣畫成直式分享長圖（不含任何人名與整句對話）。
type voiceView struct {
	a     *app.App
	st    *app.Saved
	dots  []tone.Dot
	extra tone.VoiceCard
	print float32
}

func (v *voiceView) draw() {
	part := func(f func()) { ui.Column().Style(s.Width(s.Fill)).Children(f) }
	part(v.hero)
	v.words()
	v.pace()
	v.long()
	v.media()
	v.hours()
	v.spree()
}

func (v *voiceView) periodText() string {
	var fromMs, toMs int64
	if len(v.dots) > 0 {
		fromMs, toMs = v.dots[0].T, v.dots[len(v.dots)-1].T
	} else if ms := v.st.Result.Stats.Months; len(ms) > 0 {
		fromMs, toMs = ms[0].T, ms[len(ms)-1].T
	} else {
		fromMs, toMs = v.st.Result.Since, v.st.Result.Since
	}
	if fromMs <= 0 {
		return ""
	}
	a, b := time.UnixMilli(fromMs), time.UnixMilli(toMs)
	switch {
	case a.Year() == b.Year() && a.Month() == b.Month():
		return say.MonthYear(a)
	case a.Year() == b.Year():
		return locales.CardMonthsSameYear(fmt.Sprint(a.Year()), say.MonthName(a), say.MonthName(b))
	default:
		return say.MonthYear(a) + " – " + say.MonthYear(b)
	}
}

func (v *voiceView) hero() {
	r := v.st.Result
	p, stats := v.st.Profile(), r.Stats
	avgLen := stats.Usual.Len
	if avgLen == 0 {
		avgLen = float64(p.Len)
	}
	ui.Row().Style(s.Gap(14), s.Align(s.Center), s.Margin(0, 0, 14, 0)).Children(func() {
		look.MyFace(42)
		ui.Column().Style(look.Rest, s.Gap(2)).Children(func() {
			ui.Text(locales.CardYourVoice()).Style(s.FontSize(26), s.FontWeight(s.Bold), s.LineHeight(1.25))
			if period := v.periodText(); period != "" {
				ui.Text(period).Style(look.Muted, s.FontSize(13), s.FontFeatures("tnum"))
			}
		})
	})
	hot, darkBold := s.Of(s.TextColor(look.MeText), s.FontWeight(s.Bold)), s.FontWeight(s.Bold)
	marks := []mark{{say.Msgs(stats.Total), hot}, {say.DaysOf(stats.Days), darkBold}, {locales.CardCharsEach(say.Num(avgLen)), hot}}
	text := func(m []string) string { return locales.CardVoiceHero(m[0], m[1], m[2]) }
	if stats.WaitMe > 0 {
		marks = append(marks, mark{say.Span(stats.WaitMe), hot})
		text = func(m []string) string { return locales.CardVoiceHeroWait(m[0], m[1], m[2], m[3]) }
	}
	rich(text, marks...).Style(s.FontSize(18), s.LineHeight(1.6), s.FontWeight(s.Medium), s.Margin(0, 0, 16, 0))
	ui.Row().Style(s.Gap(14), s.Padding(10, 0), s.BorderWidth(1, 0, 1, 0), look.Line, s.FontFeatures("tnum")).Children(func() {
		stat := func(label, val string, c s.Attr) {
			ui.Column().Style(look.Rest, s.Gap(2)).Children(func() {
				ui.Text(label).Style(look.Muted, look.Tiny)
				ui.Text(val).Style(look.Bold, s.FontSize(14), c)
			})
		}
		stat(locales.CardSaid(), say.Msgs(stats.Total), s.TextColor(look.MeText))
		stat(locales.CardAvgChars(), locales.CardChars(say.Num(avgLen)), s.Of())
		if stats.WaitMe > 0 {
			stat(locales.CardReplyIn(), say.Span(stats.WaitMe), s.Of())
		} else {
			stat(locales.CardActiveDays(), say.DaysOf(stats.Days), s.Of())
		}
	})
}

// wordGuard 擋掉遮字詞包含／被包含的詞，以及任何一對一聊天對象的名字。
func (v *voiceView) wordGuard() func(string) bool {
	var names []string
	for _, p := range v.st.Result.Stats.People {
		if !p.Room {
			names = append(names, p.Name)
		}
	}
	inNames := tone.NewNameFilter(names)
	return func(w string) bool {
		return !tone.Allowed(w, v.st.Masks) || inNames(w)
	}
}

func (v *voiceView) words() {
	p, stats := v.st.Profile(), v.st.Result.Stats
	guard := v.wordGuard()

	var rawPhrases []string
	for _, x := range p.Phrases {
		rawPhrases = append(rawPhrases, x.Word)
	}
	phrases := filterCardWords(v.st, rawPhrases, guard)
	phrases = phrases[:min(len(phrases), 8)]

	type endRow struct {
		name string
		me   float64
	}
	var ends []endRow
	for _, x := range p.Rates {
		if w := strings.TrimPrefix(x.Name, "句尾"); strings.HasPrefix(x.ID, lang.EndPrefix) && x.Me > 0 && len(filterCardWords(v.st, []string{w}, guard)) > 0 {
			ends = append(ends, endRow{name: w, me: x.Me})
		}
	}
	slices.SortStableFunc(ends, func(a, b endRow) int { return cmp.Compare(b.me, a.me) })
	ends = ends[:min(len(ends), 5)]

	emojis := stats.Emoji
	if len(emojis) == 0 && len(p.Emoji) > 0 {
		for _, e := range p.Emoji {
			emojis = append(emojis, tone.Count{Word: e})
		}
	}
	emojis = emojis[:min(len(emojis), 6)]
	if len(phrases)+len(ends)+len(emojis) == 0 {
		return
	}

	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		charts.Section(locales.CardHabits(), locales.CardHabitsSub())
		ui.Column().Style(s.Gap(18)).Children(func() {
			if len(phrases) > 0 {
				ui.Column().Style(s.Gap(8)).Children(func() {
					ui.Text(locales.CardPhrases()).Style(s.FontWeight(s.Medium), s.FontSize(14))
					ui.Row().Style(look.Wrap).Children(func() {
						for _, w := range phrases {
							ui.Text(w).Style(s.Padding(5, 11), s.Radius(8), s.Background(look.Seen), s.TextColor(look.MeText), look.Bold)
						}
					})
				})
			}
			if len(ends) > 0 {
				top := max(ends[0].me, 0.1)
				ui.Column().Style(s.Gap(8)).Children(func() {
					ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
						ui.Text(locales.CardEndings()).Style(s.FontWeight(s.Medium), s.FontSize(14))
						ui.Text(locales.CardPer100()).Style(look.Muted, look.Tiny)
					})
					for _, e := range ends {
						ui.Row().Label(locales.CardEndingTell(e.name, say.Num(e.me))).Style(s.Gap(10), s.Align(s.Center), s.Height(24)).Children(func() {
							ui.Text(e.name).Style(s.Width(58), s.NoShrink(true), look.One, s.FontSize(14))
							ui.Box().Style(look.Rest, s.Height(10), s.Radius(3), s.Background(look.Them)).Children(func() {
								ui.Box().Style(s.Width(s.Percent(float32(max(e.me/top*100, 2)))), s.Height(10), s.Radius(3), s.Background(look.Me))
							})
							ui.Text(locales.CardPer(say.Num(e.me))).Style(s.Width(64), s.NoShrink(true), s.TextAlign(s.End), s.FontSize(13), look.Bold, s.TextColor(look.MeText), s.FontFeatures("tnum"))
						})
					}
				})
			}
			if len(emojis) > 0 {
				ui.Column().Style(s.Gap(8)).Children(func() {
					ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
						ui.Text(locales.CardEmoji()).Style(s.FontWeight(s.Medium), s.FontSize(14))
						if emojis[0].N > 0 {
							ui.Text(locales.CardEmojiUses()).Style(look.Muted, look.Tiny)
						}
					})
					ui.Row().Style(look.Wrap).Children(func() {
						for _, e := range emojis {
							ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(6, 11), s.Radius(8), s.Background(look.Side), s.BorderWidth(1), look.Line).Children(func() {
								ui.Text(e.Word).Style(s.FontSize(16))
								if e.N > 0 {
									ui.Text(say.TimesOf(e.N)).Style(look.Muted, look.Tiny, s.FontFeatures("tnum"))
								}
							})
						}
					})
				})
			}
		})
	})
}

func (v *voiceView) pace() {
	st := v.st.Result.Stats
	if st.Friends == 0 {
		if st.Usual.N == 0 {
			return
		}
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			charts.Section(locales.CardPace(), locales.CardNoPeers())
			ui.Row().Style(s.Gap(12), s.Padding(12, 14), s.Radius(10), s.Background(look.Side), s.BorderWidth(1), look.Line, s.FontFeatures("tnum")).Children(func() {
				cell := func(label, val string) {
					ui.Column().Style(look.Rest, s.Gap(2)).Children(func() {
						ui.Text(label).Style(look.Muted, look.Tiny)
						ui.Text(val).Style(look.Bold, s.FontSize(14), s.TextColor(look.MeText))
					})
				}
				cell(locales.CardPerMsg(), locales.CardChars(say.Num(st.Usual.Len)))
				cell(locales.CardDoubles(), say.Pct(st.Usual.Burst))
				cell(locales.CardWithEmoji(), say.Pct(st.Usual.Emoji))
			})
		})
		return
	}
	rows := charts.PaceRows(st.Rhythm[0], st.Rhythm[1])
	if len(rows) == 0 {
		return
	}
	slices.SortStableFunc(rows, func(a, b charts.PaceRow) int { return cmp.Compare(b.Off, a.Off) })
	picked := rows[:min(len(rows), 5)]
	title := charts.ClueText(charts.PaceClues(picked), locales.CardEveryone(), locales.CardSameAsAll())
	sub := locales.CardDotsSub(st.Friends, say.Commas(float64(st.Friends)))

	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		charts.Section(title, sub)
		ui.Row().Style(s.Justify(s.End), s.Margin(-6, 0, 6, 0)).Children(func() { charts.Legend(locales.NameYou(), locales.CardAllAvg()) })
		k, n := charts.GrowIn(v.print), len(picked)
		for i, r := range picked {
			said := func(val float64) string {
				if val < 0 {
					return "—"
				}
				return r.Show(val)
			}
			ui.Row().Label(locales.CardPaceAvgTell(r.Title(), said(r.Me), said(r.Them))).Style(s.Gap(12), s.Align(s.Center), s.Padding(8, 0), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
				ui.Column().Style(s.Width(152), s.NoShrink(true), s.Gap(1)).Children(func() {
					ui.Text(r.Title()).Style(s.FontWeight(s.Medium), look.One)
					ui.Text(r.What).Style(look.Muted, look.Tiny) // 別的語言較長，放不下就換行，不切字
				})
				charts.Dumbbell(r, k, i, n)
				ui.Column().Style(s.Width(96), s.NoShrink(true), s.FontSize(12), s.LineHeight(1.45), s.FontFeatures("tnum")).Children(func() {
					ui.Text(locales.CardYouVal(said(r.Me))).Style(look.Bold, s.TextColor(look.MeText), look.One)
					ui.Text(locales.CardAvgVal(said(r.Them))).Style(look.Muted, look.One)
				})
			})
		}
	})
}

func (v *voiceView) long() {
	l := v.st.Result.Stats.Long
	if l.Texts == 0 {
		return
	}
	w := &v.st.Result.Writing
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		charts.Section(say.LongTitle(l, w), locales.CardLongSub(tone.LongChars, say.Msgs(l.N)))
		longPct := float64(l.N) / float64(max(1, l.Texts)) * 100
		bar := func(name, what string, val float64) {
			ui.Row().Label(name+" "+say.Num(val)+"%").Style(s.Gap(12), s.Align(s.Center), s.Padding(8, 0), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
				ui.Column().Style(s.Width(148), s.NoShrink(true), s.Gap(1)).Children(func() {
					ui.Text(name).Style(s.FontWeight(s.Medium), look.One)
					ui.Text(what).Style(look.Muted, look.Tiny)
				})
				ui.Box().Style(look.Rest, s.Height(10), s.Radius(3), s.Background(look.Them)).Children(func() {
					ui.Box().Style(s.Width(s.Percent(charts.BarAt(val, 100))), s.Height(10), s.Radius(3), s.Background(look.Me))
				})
				ui.Text(say.Num(val)+"%").Style(s.Width(60), s.NoShrink(true), s.TextAlign(s.End), look.Bold, s.TextColor(look.MeText), s.FontSize(13), s.FontFeatures("tnum"))
			})
		}
		bar(locales.CardLongShare(), locales.CardOfTyped(), longPct)
		if l.N > 0 {
			bar(locales.CardBreaks(), locales.CardOfBreaks(), float64(l.Lines)/float64(l.N)*100)
			if l.Items > 0 {
				bar(locales.CardLists(), locales.CardOfLists(), float64(l.Items)/float64(l.N)*100)
			}
		}
		ui.Row().Style(s.Gap(12), s.Height(18), s.Margin(2, 0, 0, 0), look.Muted, look.Tiny).Children(func() {
			ui.Box().Style(s.Width(148), s.NoShrink(true))
			ui.Box().Style(look.Rest, s.Height(18)).Children(func() {
				charts.RulerMarks([]charts.Mark{{At: 0, Text: "0"}, {At: 0.5, Text: "50%"}, {At: 1, Text: "100%"}}, "")
			})
			ui.Box().Style(s.Width(60), s.NoShrink(true))
		})
		if l.N > 0 || w.Found > 0 {
			ui.Row().Style(s.Gap(12), s.Margin(10, 0, 0, 0), s.FontFeatures("tnum")).Children(func() {
				cardBox := func(label, val, sub string) {
					ui.Column().Style(look.Rest, s.Padding(10, 12), s.Radius(8), s.Background(look.Side), s.BorderWidth(1), look.Line, s.Gap(2)).Children(func() {
						ui.Text(label).Style(look.Muted, look.Tiny)
						ui.Text(val).Style(look.Bold, s.FontSize(14), s.TextColor(look.MeText))
						if sub != "" {
							ui.Text(sub).Style(look.Muted, look.Tiny)
						}
					})
				}
				if l.N > 0 {
					cardBox(locales.CardLongAvg(), locales.CardChars(say.Num(l.Len)), locales.CardTrimmed())
				}
				if w.Found > 0 {
					cardBox(locales.CardParas(), locales.CardParasN(w.Found, say.Commas(float64(w.Found))), locales.CardRuns(say.Commas(float64(w.Runs))))
				}
			})
		}
	})
}

func (v *voiceView) media() {
	m := v.st.Result.Stats.NonText
	if len(m.Items) == 0 || m.Me == 0 {
		return
	}
	var items []tone.MediaItem
	for _, x := range m.Items {
		if x.Me > 0 {
			items = append(items, x)
		}
	}
	if len(items) == 0 {
		return
	}
	items = items[:min(len(items), 6)]
	hasOthers := v.st.Result.Stats.Friends > 0
	top := 0.1
	for _, x := range items {
		top = max(top, x.MeRate)
		if hasOthers {
			top = max(top, x.OthersRate)
		}
	}
	top, ticks := charts.Scale(top, 100)

	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		charts.Section(say.MediaConclusion(m), locales.CardMediaSub(say.Msgs(m.Me), say.WholePct(m.Me, m.MeAll)))
		if hasOthers {
			ui.Row().Style(s.Justify(s.End), s.Align(s.Center), s.Gap(16), s.Margin(-6, 0, 8, 0), look.Muted, look.Tiny).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() { charts.Dot(true).Style(s.Width(8), s.Height(8)); ui.Text(locales.NameYou()) })
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Width(2), s.Height(12), s.Radius(1), s.Background(s.Palette.Text))
					ui.Text(locales.CardOthersAvg())
				})
			})
		}
		nameCol := s.Of(s.Width(82), s.NoShrink(true), look.One)
		numCol := s.Of(s.Width(118), s.NoShrink(true), s.NoWrap(true), s.TextAlign(s.End), s.FontSize(13), s.FontFeatures("tnum"))
		for _, x := range items {
			txt := locales.CardCountPct(say.Commas(float64(x.Me)), say.Num(x.MeRate))
			ui.Row().Label(locales.ServerColon(say.NameOf(x.Name), txt)).Style(s.Gap(10), s.Align(s.Center), s.Height(30)).Children(func() {
				ui.Text(say.NameOf(x.Name)).Style(nameCol, s.FontSize(14))
				ui.Box().Style(look.Rest, s.Height(12), s.Radius(3), s.Background(look.Them)).Children(func() {
					ui.Box().Style(s.Width(s.Percent(max(charts.BarAt(x.MeRate, top), 1.5))), s.Height(12), s.Radius(3), s.Background(look.Me))
					if hasOthers && x.OthersRate > 0 {
						ui.Box().Style(s.Position(s.Absolute), s.Left(s.Percent(charts.BarAt(x.OthersRate, top)*0.99)), s.Top(-3), s.Width(2), s.Height(18), s.Radius(1), s.Background(s.Palette.Text))
					}
				})
				ui.Text(txt).Style(numCol, look.Bold, s.TextColor(look.MeText))
			})
		}
		ui.Row().Style(s.Gap(10), s.Height(18), s.Margin(4, 0, 0, 0), look.Muted, look.Tiny).Children(func() {
			ui.Box().Style(nameCol)
			ui.Box().Style(look.Rest, s.Height(18)).Children(func() { charts.RulerMarks(ticks, "%") })
			ui.Box().Style(numCol)
		})
	})
}

// hours 畫出聊天時段：跨年夠兩年時放「這幾年時間怎麼變」熱度條，否則畫 24 小時分布。
func (v *voiceView) hours() {
	stats := v.st.Result.Stats
	var hours [24]int
	for d := range stats.Week {
		for h, n := range stats.Week[d] {
			hours[h] += n
		}
	}
	peakH, peakN := 0, 0
	for h, n := range hours {
		if n > peakN {
			peakH, peakN = h, n
		}
	}
	ys := tone.ComparableYearHours(stats.YearHours, tone.MinYearHourMsgs)
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		if len(ys) >= 2 {
			title := say.HoursConclusion(ys)
			if title == "" {
				title = locales.CardHoursChange()
			}
			sub := locales.CardYearsSub()
			if peakN > 0 {
				sub = locales.UiThen(locales.CardOverall(peakWhen(peakH), say.Msgs(peakN)), sub)
			}
			charts.DrawYearHoursSection(charts.YearHoursSpec{Ys: ys, OnlyMe: true, Title: title, Sub: sub, Print: v.print})
		} else {
			HoursCard(hours, [24]int{}, "")
		}
		if stats.Records.Nights > 0 {
			ui.Text(locales.CardNights(stats.Records.Nights, say.Commas(float64(stats.Records.Nights)))).Style(look.Muted, look.Tiny, s.Margin(6, 0, 0, 0))
		}
	})
}

func (v *voiceView) spree() {
	if sp := v.extra.Spree; sp != nil {
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			spreeCard(sp, 0, 0, 0, "them")
		})
		return
	}
	if b := v.st.Result.Stats.Records.Busiest; b.N > 0 {
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			spreeCard(nil, b.From, b.N, b.N, "")
		})
	}
}

// voiceImage 把「你的語氣」畫成直式分享長圖，並裁掉底部多餘背景。
func voiceImage(a *app.App, st *app.Saved, dots []tone.Dot, extra tone.VoiceCard, dark bool) *image.RGBA {
	const pad = 36
	return RenderLongCard(dark, 32, func() {
		(&voiceView{a: a, st: st, dots: dots, extra: extra, print: YearW - pad*2}).draw()
		LongCardFooter(locales.CardStatsOnly())
	})
}

func MakeCard(a *app.App) {
	st, dots := a.State.Peek(), a.Dots.Peek()
	if st == nil || st.Result == nil {
		return
	}
	extra, err := a.Core.VoiceCard(st)
	if err != nil {
		extra = tone.VoiceCard{}
	}
	k := &app.Card{
		St:    st,
		Dots:  dots,
		Extra: extra,
		Dark:  ui.NewSignal(a.C.Theme().Dark),
		Bmp:   ui.NewSignal[*ui.Bitmap](nil),
	}
	renderCard(a, k)
}

func renderCard(a *app.App, k *app.Card) {
	if k == nil || k.St == nil || k.St.Result == nil {
		return
	}
	a.C.Post(func() {
		k.Img = voiceImage(a, k.St, k.Dots, k.Extra, k.Dark.Peek())
		k.Bmp.Set(ui.NewBitmap(k.Img))
		a.Card.Set(k)
	})
}

func CardDialog(a *app.App) {
	ui.DialogFor(a.Card, func(k *app.Card, panel ui.Element) {
		LongShotDialog(panel, LongShotDialogOpts{
			PreviewLabel: locales.CardVoicePreview(),
			Bmp:          k.Bmp,
			Controls: func() {
				ui.Checkbox(k.Dark, locales.CardDark())
				ui.Watch(k.Dark.Get, func(_, _ bool) { renderCard(a, k) })
			},
			Note: func() string {
				return locales.CardVoiceNote()
			},
			OnClose: func() { a.Card.Set(nil) },
			OnSave:  func() { saveVoiceCard(a, k) },
		})
	})
}

func saveVoiceCard(a *app.App, k *app.Card) {
	name := locales.CardVoiceFile()
	if k.St.Target != "" {
		name = locales.CardVoiceFileOf(SafeFileName(k.St.Name))
	}
	SaveLongCard(a, k.Img, name, func() { a.Card.Set(nil) })
}
