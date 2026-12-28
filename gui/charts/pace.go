package charts

import (
	"cmp"
	"math"
	"slices"

	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/lang"
	"dixi/internal/tone"
	"dixi/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// PaceRow 是一項節奏：你一個點、對方一個點，各用自己的尺。小於 0 是不知道。
type PaceRow struct {
	ID, What     string
	Me, Them     float64
	top          float64 // 尺的最右邊
	wait         bool    // 秒，尺是倍數的
	Off          float64 // 差多明顯，1 以上值得說
	more, less   string  // 「跟對方比，你……」後面接的話
	Show         func(float64) string
	lowEnd, high string
}

// at 是數值在尺上的位置，0 到 1。
func (r PaceRow) at(v float64) float32 {
	if r.wait {
		return WaitAt(v)
	}
	return BarAt(v, r.top) / 100
}

// 各列的代號，拿來比對；畫面上用 Title。字數用 lang.Len，emoji 用 lang.Emoji。
const (
	PaceBurst = "burst"
	PaceWait  = "wait"
	PaceShort = "short"
	PaceAsk   = "ask"
	PaceEnd   = "end"
	PacePunct = "punct"
)

var paceTitles = map[string]func() string{
	lang.Len: locales.PaceLenName, PaceBurst: locales.PaceBurstName, PaceWait: locales.PaceWaitName, PaceShort: locales.PaceShortName,
	PaceAsk: locales.PaceAskName, PaceEnd: locales.PaceEndName, PacePunct: locales.PacePunctName, lang.Emoji: locales.PaceEmojiName,
}

func (r PaceRow) Title() string {
	if f := paceTitles[r.ID]; f != nil {
		return f()
	}
	return r.ID
}

// paceWho 是灰色點代表誰。傳中文代號或已經翻好的字都可以。
func paceWho(other string) string {
	switch other {
	case "對方":
		return locales.NameThem()
	case "大家":
		return locales.PaceAll()
	}
	return other
}

// PaceRows 是兩邊的節奏，照固定的順序。要照差距排的話自己排。
func PaceRows(me, them tone.Rhythm) []PaceRow {
	ratio := func(a, b float64) float64 { return math.Abs(math.Log(max(a, 0.1) / max(b, 0.1))) }
	gap := func(a, b float64) float64 { return math.Abs(a-b) / 10 }
	share := func(id, what, more, less string, a, b float64) PaceRow {
		top, _ := Scale(max(a, b, 10), 100) // 尺至少到 10%，1% 對 0% 才不會畫成天差地遠
		return PaceRow{ID: id, What: what, Me: a, Them: b, top: top, Off: gap(a, b), more: more, less: less, Show: say.Pct, lowEnd: "0", high: say.Pct(top)}
	}
	size, _ := Scale(max(me.Len, them.Len), 100)
	rows := []PaceRow{
		{ID: lang.Len, What: locales.PaceLenWhat(), Me: me.Len, Them: them.Len, top: size, Off: ratio(me.Len, them.Len) / math.Log(1.25),
			more: locales.PaceLenMore(), less: locales.PaceLenLess(), Show: func(v float64) string { return locales.PaceChars(say.Num(v)) }, lowEnd: "0", high: locales.PaceChars(say.Num(size))},
		share(PaceBurst, locales.PaceBurstWhat(), locales.PaceBurstMore(), locales.PaceBurstLess(), me.Burst, them.Burst),
	}
	rows[1].top, rows[1].high = 100, "100%" // 連傳的尺固定到 100
	if me.Wait >= 0 || them.Wait >= 0 {
		w := PaceRow{ID: PaceWait, What: locales.PaceWaitWhat(), Me: float64(me.Wait), Them: float64(them.Wait), wait: true,
			more: locales.PaceWaitMore(), less: locales.PaceWaitLess(), Show: func(v float64) string { return say.Span(int(v)) }, lowEnd: locales.PaceWaitLow(), high: locales.PaceWaitHigh()}
		if me.Wait >= 0 && them.Wait >= 0 && max(me.Wait-them.Wait, them.Wait-me.Wait) >= 10 {
			w.Off = ratio(float64(me.Wait), float64(them.Wait)) / math.Log(1.5)
		}
		rows = append(rows, w)
	}
	rows = append(rows,
		share(PaceShort, locales.PaceShortWhat(), locales.PaceShortMore(), locales.PaceShortLess(), me.Short, them.Short),
		share(PaceAsk, locales.PaceAskWhat(), locales.PaceAskMore(), locales.PaceAskLess(), me.Ask, them.Ask),
		share(PaceEnd, locales.PaceEndWhat(), locales.PaceEndMore(), locales.PaceEndLess(), me.End, them.End),
		share(PacePunct, locales.PacePunctWhat(), locales.PacePunctMore(), locales.PacePunctLess(), me.Punct, them.Punct),
		share(lang.Emoji, locales.PaceEmojiWhat(), locales.PaceEmojiMore(), locales.PaceEmojiLess(), me.Emoji, them.Emoji),
	)
	// 兩邊都幾乎沒有的項目，畫出來只是兩個點疊在 0
	return slices.DeleteFunc(rows, func(r PaceRow) bool { return !r.wait && max(r.Me, r.Them) < 1 })
}

type Clue struct {
	Text string
	Big  float64
}

// PaceClues 是差得夠明顯的幾項。字數和短句講的是同一件事，只留字數。
func PaceClues(rows []PaceRow) (cs []Clue) {
	long := false
	for _, r := range rows {
		if r.Off < 1 || r.Me < 0 || r.Them < 0 || r.ID == PaceShort && long {
			continue
		}
		long = long || r.ID == lang.Len
		text := r.less
		if r.Me > r.Them {
			text = r.more
		}
		cs = append(cs, Clue{text, r.Off})
	}
	return cs
}

// ClueText 挑差最明顯的兩件事接成一句。
func ClueText(cs []Clue, other, same string) string {
	slices.SortStableFunc(cs, func(a, b Clue) int { return cmp.Compare(b.Big, a.Big) })
	other = say.NameIn(paceWho(other))
	switch len(cs) {
	case 0:
		return same
	case 1:
		return locales.PaceClueOne(other, cs[0].Text)
	}
	return locales.PaceClueTwo(other, cs[0].Text, cs[1].Text)
}

// PaceChart 是啞鈴圖，差最多的排最上面。other 是灰色點代表誰。
func PaceChart(rows []PaceRow, other string) {
	rows = slices.Clone(rows)
	slices.SortStableFunc(rows, func(a, b PaceRow) int { return cmp.Compare(b.Off, a.Off) })
	k, n := look.Grow(), len(rows)
	other = paceWho(other)
	look.WhenSeen(ui.Column().Children(func() {
		for i, r := range rows {
			said := func(v float64) string {
				if v < 0 {
					return "—"
				}
				return r.Show(v)
			}
			ui.Row().Label(locales.PaceRowLabel(r.Title(), said(r.Me), other, said(r.Them))).Style(s.Gap(20), s.Align(s.Center), s.Padding(9, 0), s.BorderWidth(1, 0, 0, 0), look.Line).Children(func() {
				ui.Column().Style(s.Width(172), s.NoShrink(true), s.Gap(1)).Children(func() {
					ui.Text(r.Title()).Style(s.FontWeight(s.Medium), look.One)
					ui.Text(r.What).Style(look.Muted, look.Tiny, look.One)
				})
				Dumbbell(r, k, i, n)
				ui.Column().Style(s.Width(116), s.NoShrink(true), s.FontSize(13), s.LineHeight(1.45), s.FontFeatures("tnum")).Children(func() {
					ui.Text(locales.PaceYou(said(r.Me))).Style(look.Bold, s.TextColor(look.MeText), look.One)
					ui.Text(locales.PaceThem(other, said(r.Them))).Style(look.Muted, look.One)
				})
			})
		}
	}), k)
}

// Dumbbell 是一條尺和兩個點，中間連起來。你的點從對方的位置滑到自己的位置。
func Dumbbell(r PaceRow, k *ui.Animated, i, n int) {
	both := r.Me >= 0 && r.Them >= 0
	var me, tx float32
	if r.Me >= 0 {
		me = r.at(r.Me)
	}
	if r.Them >= 0 {
		tx = r.at(r.Them)
	}
	ui.Column().Style(look.Rest, s.Gap(3)).Children(func() {
		ui.Box().Style(s.Height(12), s.Margin(0, 6)).Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(-6), s.Right(-6), s.Top(5), s.Height(2), s.Background(look.Them))
			if both {
				lo, hi := min(me, tx), max(me, tx)
				ui.Box().Style(s.Position(s.Absolute), s.Left(s.Percent(lo*100)), s.Width(s.Percent((hi-lo)*100)), s.Top(4), s.Height(4), s.Background(s.Palette.TextMuted), s.Opacity(0.5),
					look.Reach(k, i, n, map[bool]float32{true: 1}[me < tx]))
			}
			if r.Them >= 0 {
				Dot(false).Style(s.Position(s.Absolute), s.Top(0), s.Left(s.Percent(tx*100)), s.Margin(1, 0, 0, -5))
			}
			if r.Me < 0 {
				return
			}
			from := me
			if both {
				from = tx
			}
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(12), ui.LivePose(func() s.Transform {
				return s.Transform{XPercent: (from + (me-from)*look.Part(k.Get(), i, n)) * 100}
			})).Children(func() {
				ui.Box().Style(s.Position(s.Absolute), s.Left(-6), s.Top(0), s.Width(12), s.Height(12), s.Radius(6), s.Background(look.MeText))
			})
		})
		ui.Row().Style(s.Justify(s.SpaceBetween), look.Muted, s.FontSize(11), s.LineHeight(1.3), s.FontFeatures("tnum")).Children(func() {
			ui.Text(r.lowEnd)
			ui.Text(r.high)
		})
	})
}
