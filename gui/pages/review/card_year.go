package review

import (
	"fmt"
	"image"

	"dixi/gui/app"
	"dixi/gui/cards"
	"dixi/internal/tone"
	"dixi/locales"

	"github.com/egoist/mygo/ui"
)

// ---------- 存成圖片 ----------

// yearImage 把一年畫成一張長圖。
func yearImage(a *app.App, r *tone.Year, names, words, dark bool) *image.RGBA {
	const pad = 36
	return cards.RenderLongCard(dark, 34, func() {
		(&yearView{a: a, Year: r, print: cards.YearW - pad*2, mask: !names, words: words}).draw()
		note := locales.ReviewCardNote()
		if r.Media.Total > 0 {
			note = locales.ReviewCardNoteYear()
		}
		if !names {
			note = locales.UiThen(note, locales.ReviewCardLetters())
		}
		cards.LongCardFooter(note)
	})
}

// shootYear 打開預覽。k 是 nil 就用預設的選項：遮掉名字、顏色跟現在的畫面一樣。
func shootYear(a *app.App, k *app.YearShot) {
	if k == nil {
		k = &app.YearShot{Year: a.Annual.Got.Peek(), Names: ui.NewSignal(false), Words: ui.NewSignal(true), Dark: ui.NewSignal(a.C.Theme().Dark), Bmp: ui.NewSignal[*ui.Bitmap](nil)}
	}
	if k.Year == nil {
		return
	}
	a.C.Post(func() {
		k.Img = yearImage(a, k.Year, k.Names.Peek(), k.Words.Peek(), k.Dark.Peek())
		k.Bmp.Set(ui.NewBitmap(k.Img))
		a.Annual.Shot.Set(k)
	})
}

func yearShotDialog(a *app.App) {
	ui.DialogFor(a.Annual.Shot, func(k *app.YearShot, panel ui.Element) {
		cards.LongShotDialog(panel, cards.LongShotDialogOpts{
			PreviewLabel: locales.ReviewPreviewYear(fmt.Sprint(k.Year.Year)),
			Bmp:          k.Bmp,
			Controls: func() {
				ui.Checkbox(k.Names, locales.ReviewShowNames())
				if len((&yearView{a: a, Year: k.Year, print: 1}).fresh()) > 0 {
					ui.Checkbox(k.Words, locales.ReviewAddWordsYear())
				}
				ui.Checkbox(k.Dark, locales.ReviewDarkBg())
				ui.Watch(func() string { return fmt.Sprint(k.Names.Get(), k.Words.Get(), k.Dark.Get()) }, func(_, _ string) { shootYear(a, k) })
			},
			Note: func() string {
				if k.Names.Get() {
					return locales.ReviewNamesWarn()
				}
				return locales.ReviewNamesHidden()
			},
			OnClose: func() { a.Annual.Shot.Set(nil) },
			OnSave:  func() { saveYear(a, k) },
		})
	})
}

func saveYear(a *app.App, k *app.YearShot) {
	name := locales.ReviewFileYear(fmt.Sprint(k.Year.Year))
	cards.SaveLongCard(a, k.Img, name, func() { a.Annual.Shot.Set(nil) })
}
