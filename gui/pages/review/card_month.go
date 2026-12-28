package review

import (
	"fmt"
	"image"
	"time"

	"dixi/gui/app"
	"dixi/gui/cards"
	"dixi/gui/say"
	"dixi/internal/tone"
	"dixi/locales"

	"github.com/egoist/mygo/ui"
)

// ---------- 月份分享長圖 ----------

// monthImage 把一個月的回顧畫成一張長圖。
func monthImage(a *app.App, r *tone.MonthReview, names, words, dark bool) *image.RGBA {
	const pad = 36
	return cards.RenderFitLongCard(dark, func(compact int) {
		(&monthView{
			MonthReview: r,
			reviewLook:  reviewLook{a: a, print: cards.YearW - pad*2, mask: !names, words: words},
		}).draw()
		note := locales.ReviewCardNote()
		if r.Media.Total > 0 {
			note = locales.ReviewCardNoteDays()
		}
		if !names {
			note = locales.UiThen(note, locales.ReviewCardLetters())
		}
		cards.LongCardFooter(note)
	})
}

// shootMonth 打開月份分享長圖預覽。
func shootMonth(a *app.App, k *app.MonthShot) {
	if k == nil {
		k = &app.MonthShot{
			Month: a.Annual.GotM.Peek(),
			Names: ui.NewSignal(false),
			Words: ui.NewSignal(true),
			Dark:  ui.NewSignal(a.C.Theme().Dark),
			Bmp:   ui.NewSignal[*ui.Bitmap](nil),
		}
	}
	if k.Month == nil {
		return
	}
	a.C.Post(func() {
		k.Img = monthImage(a, k.Month, k.Names.Peek(), k.Words.Peek(), k.Dark.Peek())
		k.Bmp.Set(ui.NewBitmap(k.Img))
		a.Annual.MShot.Set(k)
	})
}

func monthShotDialog(a *app.App) {
	ui.DialogFor(a.Annual.MShot, func(k *app.MonthShot, panel ui.Element) {
		wordLabel := locales.ReviewAddWordsNew()
		if !k.Month.WordsCompared {
			wordLabel = locales.ReviewAddWordsOften()
		}
		cards.LongShotDialog(panel, cards.LongShotDialogOpts{
			PreviewLabel: locales.ReviewPreviewMonth(say.MonthYear(time.Date(k.Month.Year, time.Month(k.Month.Month), 1, 0, 0, 0, 0, time.Local))),
			Bmp:          k.Bmp,
			Controls: func() {
				ui.Checkbox(k.Names, locales.ReviewShowNames())
				hasWords := len((&monthView{MonthReview: k.Month, reviewLook: reviewLook{a: a, print: 1}}).fresh()) > 0
				if hasWords {
					ui.Checkbox(k.Words, wordLabel)
				}
				ui.Checkbox(k.Dark, locales.ReviewDarkBg())
				ui.Watch(func() string { return fmt.Sprint(k.Names.Get(), k.Words.Get(), k.Dark.Get()) }, func(_, _ string) { shootMonth(a, k) })
			},
			Note: func() string {
				if k.Names.Get() {
					return locales.ReviewNamesWarn()
				}
				return locales.ReviewNamesHidden()
			},
			OnClose: func() { a.Annual.MShot.Set(nil) },
			OnSave:  func() { saveMonth(a, k) },
		})
	})
}

func saveMonth(a *app.App, k *app.MonthShot) {
	year, month := fmt.Sprint(k.Month.Year), fmt.Sprint(k.Month.Month)
	name := locales.ReviewFileMonth(year, month)
	if k.Month.ScopeName != "" && (k.Month.ScopeKind == "source" || k.Names.Peek()) {
		name = locales.ReviewFileMonthScope(year, month, cards.SafeFileName(scopeTitle(k.Month.Scope, k.Month.ScopeName, k.Month.ScopeKind)))
	}
	cards.SaveLongCard(a, k.Img, name, func() { a.Annual.MShot.Set(nil) })
}
