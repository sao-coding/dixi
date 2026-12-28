package app

import (
	"dixi/gui/say"
	"dixi/locales"
	"strings"
	"time"

	"dixi/internal/tone"

	"github.com/egoist/mygo/ui"
)

// FindPlace 是要在哪裡找。id 空的就是那一種全部。
type FindPlace struct{ Kind, ID, Name string }

// Want 是要打開哪段對話的哪一則。
type Want struct {
	ID    string
	T     int64
	Start string    // 那一則開頭的字，同一秒有好幾則時才分得出來
	Hit   *tone.Hit // 從結果點過來的，直接就知道是哪一則
	Top   int       // 大於 0 是重新讀進來，捲回原本的位置
	From  string    // 從哪一頁過來的，可以回去
}

// Hunt 是找訊息那一頁的條件。離開再回來還在，關掉程式就沒了，不會存起來。
type Hunt struct {
	Target string
	Text   *ui.Signal[string]
	By     *ui.Signal[int]
	Where  *ui.Signal[FindPlace]
	Source *ui.Signal[string]
	Days   *ui.Signal[ui.DateRange]
	Old    *ui.Signal[bool] // 舊的排前面

	Want  *Want // 頁面打開時要先開哪段對話
	Open  func(Want)
	Focus func()
}

func NewHunt() *Hunt {
	return &Hunt{Text: ui.NewSignal(""), By: ui.NewSignal(tone.ByAll), Where: ui.NewSignal(FindPlace{}), Source: ui.NewSignal(""),
		Days: ui.NewSignal(ui.DateRange{}), Old: ui.NewSignal(false)}
}

// NextDay 是那一天結束的時候。不能直接加 24 小時，有些地方有日光節約時間。
func NextDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, time.Local)
}

func (h *Hunt) Query(private bool) tone.Query {
	w := h.Where.Peek()
	q := tone.Query{Text: h.Text.Peek(), By: h.By.Peek(), Kind: w.Kind, Where: w.ID, Source: h.Source.Peek(), Private: private}
	if d := h.Days.Peek(); !d.IsZero() {
		q.From = NextDay(d.Start.AddDate(0, 0, -1)).UnixMilli()
		q.To = NextDay(d.End).UnixMilli()
	}
	return q
}

func (h *Hunt) Filtered() bool {
	return h.By.Get() != tone.ByAll || h.Where.Get() != FindPlace{} || h.Source.Get() != "" || !h.Days.Get().IsZero()
}

func (h *Hunt) Clear() {
	h.By.Set(tone.ByAll)
	h.Where.Set(FindPlace{})
	h.Source.Set("")
	h.Days.Set(ui.DateRange{})
}

// GoFind 是 Ctrl+F：打開找訊息，游標放在搜尋欄。
func (a *App) GoFind() {
	if a.Page.Peek() == "find" && a.Hunt.Focus != nil {
		a.Hunt.Focus()
		return
	}
	a.Err.Set("")
	a.Page.Set("find")
}

// OpenRecord 打開一整段對話，停在 t 那一則。
// id 可以是人物編號（tone.Person.ID、Result.DotIDs）或對話編號（Conv.ID）；給 Discord 伺服器的編號時，會挑那個時間在講話的頻道。
// t 是毫秒，0 是最新一則；沒有剛好那個時間的就停在最近的一則。start 是那一則開頭的字，不知道就給空的。
func (a *App) OpenRecord(id string, t int64, start string) {
	a.OpenIn(id, t, start, FindPlace{})
}

// OpenIn 跟 OpenRecord 一樣，另外先挑好在哪裡找，接著打字就只找那裡。
func (a *App) OpenIn(id string, t int64, start string, where FindPlace) {
	w := Want{ID: id, T: t, Start: strings.TrimSuffix(start, "…"), From: a.Page.Peek()}
	a.Mate.Set(nil)
	a.Full.Set(nil)
	h := a.Hunt
	if w.From == "find" && h.Open != nil {
		w.From = ""
		if where != (FindPlace{}) {
			h.Text.Set("")
			h.Clear()
			h.Where.Set(where)
		}
		h.Open(w)
		return
	}
	h.Text.Set("")
	h.Clear()
	h.Where.Set(where)
	h.Want = &w
	a.Err.Set("")
	a.Page.Set("find")
}

func (w FindPlace) Title() string {
	switch {
	case w.ID != "":
		return w.Name
	case w.Kind == tone.InSolo:
		return say.NameOf("一對一")
	case w.Kind == tone.InGroup:
		return say.NameOf("群組")
	case w.Kind == tone.InServer:
		return say.NameOf("Discord 伺服器")
	}
	return locales.FindAllChats()
}
