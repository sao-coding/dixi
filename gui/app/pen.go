package app

import (
	"context"
	"slices"

	"dixi/internal/ai"
	"dixi/internal/core"
	"dixi/internal/tone"
	"dixi/internal/voice"

	"github.com/egoist/mygo/ui"
)

// Pen 是代筆那一邊的狀態。signal 只在主執行緒改。
type Pen struct {
	Mode     *ui.Signal[int] // 0 試聊，1 代筆
	Chat     *ui.Signal[[]*Bubble]
	Draft    *ui.Signal[string]
	Files    *ui.Signal[[]voice.Attach] // 還沒送出的檔案
	Replying *ui.Signal[bool]
	Place    *ui.Signal[string]   // 要發在哪裡，見 tone.Places
	Trial    *ui.Signal[*Contest] // 正在選的那場盲測
	Run      int                  // 第幾次送出。按了停止或重新開始就加一，舊的回來時不算
	Fixing   bool                 // 初稿寫好了，正在改抓到的句子
	Sess     ai.Session
	Renew    bool // 語氣檔案換了，下一句重新開始
	Told     bool // 「檔案內容會送給 AI」這次開著提醒過了
	Cancel   context.CancelFunc
}

func newPen(place string) *Pen {
	return &Pen{Mode: ui.NewSignal(0), Chat: ui.NewSignalFunc[[]*Bubble](nil, nil), Draft: ui.NewSignal(""), Files: ui.NewSignalFunc[[]voice.Attach](nil, nil), Replying: ui.NewSignal(false), Place: ui.NewSignal(tone.PlaceOf(place).ID), Trial: ui.NewSignal[*Contest](nil)}
}

// Where 是現在選的平台。
func (p *Pen) Where() tone.Place { return tone.PlaceOf(p.Place.Peek()) }

func (a *App) ClosePen() {
	a.Pen.Renew = false
	if x := a.Pen.Sess; x != nil {
		a.Pen.Sess = nil
		go x.Close()
	}
}

// RenewPen 讓代筆的下一句用新的內容重新開始，正在寫的這一份先寫完。
func (a *App) RenewPen() {
	if a.Pen.Replying.Peek() {
		a.Pen.Renew = true
		return
	}
	a.ClosePen()
}

func (a *App) ResetPen() {
	if a.Pen.Cancel != nil {
		a.Pen.Cancel()
	}
	a.ClosePen()
	a.Pen.Run++
	a.Pen.Trial.Set(nil)
	a.Pen.Chat.Set(nil)
	a.Pen.Draft.Set("")
	a.Pen.Files.Set(nil)
	a.Pen.Replying.Set(false)
}

// UnsendPen 把最後一輪收回來，打的字和檔案放回輸入框。
func (a *App) UnsendPen(draft string, files []voice.Attach) {
	a.Pen.Chat.Update(func(bs []*Bubble) []*Bubble { return slices.Clone(bs[:len(bs)-2]) })
	a.Pen.Draft.Set(draft)
	a.Pen.Files.Set(files)
}

func (a *App) StopPen() {
	bs := a.Pen.Chat.Peek()
	if !a.Pen.Replying.Peek() || len(bs) < 2 {
		return
	}
	ask, reply := bs[len(bs)-2], bs[len(bs)-1]
	a.Pen.Run++
	a.Pen.Cancel()
	a.ClosePen()
	a.Pen.Replying.Set(false)
	if a.Pen.Fixing { // 初稿已經寫好了，停下來就用初稿
		a.Pen.Fixing = false
		reply.Piece.Doing.Set("")
		reply.Done.Set(true)
		return
	}
	draft := ask.Text.Peek()
	if ask.Piece != nil { // 按「跳過」送出的，沒有打字
		draft = a.Pen.Draft.Peek()
	}
	a.UnsendPen(draft, ask.Files)
}

// Piece 是代筆那一則多出來的東西。signal 只在主執行緒改。
type Piece struct {
	Said   string   // 你按「跳過」時，實際跟 AI 說的話
	Asks   []string // 不是空的，這一則就是在問你
	Versus bool     // 這一輪是盲測
	Doing  *ui.Signal[string]
	Draft  *ui.Signal[*voice.Draft]
	Match  *ui.Signal[*Contest]
	Raw    *ui.Signal[bool] // 正在看初稿
	Open   *ui.Signal[bool] // 看改了哪些
}

func NewPiece() *Piece {
	return &Piece{Doing: ui.NewSignal(""), Draft: ui.NewSignal[*voice.Draft](nil), Match: ui.NewSignal[*Contest](nil), Raw: ui.NewSignal(false), Open: ui.NewSignal(false)}
}

// Contest 是一場盲測。pick 空的是還沒選。
type Contest struct {
	*core.Match
	Place tone.Place
	Reply *Bubble
	Pick  *ui.Signal[string]
}
