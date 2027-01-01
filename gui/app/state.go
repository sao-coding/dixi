package app

import (
	"image"
	"strings"

	"dixi/internal/store"
	"dixi/internal/tone"

	"github.com/egoist/mygo/ui"
)

// Lit 是點圖上要亮起來的那些點。空的就是全部都亮。
type Lit struct {
	Word     string // 訊息裡有這個詞
	Name     string // 這一項紀錄叫什麼
	From, To int64
	Nights   bool
}

func (l Lit) Has(d tone.Dot) bool {
	switch {
	case l.Word != "":
		return strings.Contains(strings.ToLower(d.Text), strings.ToLower(l.Word))
	case l.Nights:
		return tone.IsNight(d.T)
	}
	return d.T >= l.From && d.T <= l.To
}

// PairShot 是要存的雙人關係長圖與它的預覽選項。
type PairShot struct {
	Person            *tone.Person
	Journey           *tone.Journey
	Extra             tone.PairCard
	Mask, Years, Dark *ui.Signal[bool]
	Img               *image.RGBA
	Bmp               *ui.Signal[*ui.Bitmap]
}

// RoomShot 是要存的群組或 Discord 伺服器長圖與它的預覽選項。
type RoomShot struct {
	Person                     *tone.Person
	Card                       tone.RoomCard
	Ranks                      *tone.Ranks // 排行；只有你的紀錄、或還沒算好是 nil
	Usual                      tone.Usual  // 你平常一對一的樣子，拿來比
	Mask, Members, Years, Dark *ui.Signal[bool]
	All                        *ui.Signal[bool] // 名單全部列出
	Img                        *image.RGBA
	Bmp                        *ui.Signal[*ui.Bitmap]
}

// Card 是要存的「你的語氣」長圖與它的預覽狀態。
type Card struct {
	St    *Saved
	Dots  []tone.Dot
	Extra tone.VoiceCard
	Dark  *ui.Signal[bool]
	Img   *image.RGBA
	Bmp   *ui.Signal[*ui.Bitmap]
}

// YearShot 是要存的那張長圖和它的選項。
type YearShot struct {
	Year               *tone.Year
	Names, Words, Dark *ui.Signal[bool]
	Img                *image.RGBA
	Bmp                *ui.Signal[*ui.Bitmap]
}

type MonthShot struct {
	Month              *tone.MonthReview
	Names, Words, Dark *ui.Signal[bool]
	Img                *image.RGBA
	Bmp                *ui.Signal[*ui.Bitmap]
}

// Joining 是打開「兩個帳號」視窗的方式：pick 是直接自己挑，first 是已經挑好的那一個。
type Joining struct {
	Pick  bool
	First string
}

type TwinNote struct {
	Text string
	Undo func()
}

// Past 是點開一個對象時才去翻的紀錄。人有 journey，群組有 ranks。
type Past struct {
	Journey *tone.Journey
	Ranks   *tone.Ranks
	Err     string
}

type Pasting struct {
	List    *ui.Signal[[]tone.PastedMsg]
	Loading *ui.Signal[bool]
}

// Sharing 是正在選要怎麼存。who 是只存某個人、群組或伺服器，nil 是全部。
type Sharing struct{ Who *store.Person }

// Muting 是正在看「不算進來的訊息」。text 是先填好要找的字。
type Muting struct{ Text string }
