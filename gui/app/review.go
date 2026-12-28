package app

import (
	"context"
	"time"

	"dixi/internal/tone"

	"github.com/egoist/mygo/ui"
)

// yearBook 是年度／月份回顧這一頁的狀態。離開再回來，還在同一個模式、同一個位置。
type yearBook struct {
	Mode   *ui.Signal[int] // 0 = 年, 1 = 月（預設 0）
	Scope  *ui.Signal[tone.ReviewScope]
	Scopes *ui.Signal[[]tone.ScopeOption]
	Want   *ui.Signal[int] // 想看哪一年，0 是還沒選，挑最近話夠多的一年
	Got    *ui.Signal[*tone.Year]
	List   *ui.Signal[[]int] // 有哪幾年，新的在前面
	WantYM *ui.Signal[int]   // 想看哪個月（YYYYMM），0 是還沒選
	GotM   *ui.Signal[*tone.MonthReview]
	Yms    *ui.Signal[[]int] // 有哪幾個月（YYYYMM），新的在前面
	None   *ui.Signal[bool]  // 一年／一月都沒有
	Slow   *ui.Signal[bool]
	Day    *ui.Signal[*YearDay]
	Shot   *ui.Signal[*YearShot]
	MShot  *ui.Signal[*MonthShot]
	Over   *ui.ScrollState
	Run    int
	Stop   context.CancelFunc
}

type YearDay struct {
	At    time.Time
	Talks []tone.YearTalk
}

func newYearBook() *yearBook {
	return &yearBook{
		Mode:   ui.NewSignal(0),
		Scope:  ui.NewSignal(tone.ReviewScope{}),
		Scopes: ui.NewSignalFunc[[]tone.ScopeOption](nil, nil),
		Want:   ui.NewSignal(0),
		Got:    ui.NewSignal[*tone.Year](nil),
		List:   ui.NewSignalFunc[[]int](nil, nil),
		WantYM: ui.NewSignal(0),
		GotM:   ui.NewSignal[*tone.MonthReview](nil),
		Yms:    ui.NewSignalFunc[[]int](nil, nil),
		None:   ui.NewSignal(false),
		Slow:   ui.NewSignal(false),
		Day:    ui.NewSignal[*YearDay](nil),
		Shot:   ui.NewSignal[*YearShot](nil),
		MShot:  ui.NewSignal[*MonthShot](nil),
		Over:   ui.NewScrollState(),
	}
}
