// Package app 是整個程式的狀態和流程：匯入、重算、做 AI、聊天、猜題，還有每一頁共用的標題列。畫面在 pages/，這裡不可以引用它們。
package app

import (
	"context"
	"errors"
	"log"
	"maps"
	"time"

	"dixi/gui/say"
	"dixi/internal/ai"
	"dixi/internal/chat"
	"dixi/internal/core"
	"dixi/internal/store"
	"dixi/internal/tone"
	"dixi/internal/voice"
	"dixi/locales"

	"github.com/egoist/mygo/ui"
)

type (
	Saved = core.State
	Guess = core.Guess
)

type Bubble struct {
	ID    int
	Mine  bool // 使用者打的字（扮演朋友）
	Text  *ui.Signal[string]
	Done  *ui.Signal[bool]
	Files []voice.Attach             // 代筆時附的檔案
	Pages *ui.Signal[[]voice.Attach] // 代筆時貼的網址讀到什麼
	Piece *Piece                     // 代筆才有：檢查了什麼、改了什麼
	They  string                     // 這則是在回哪一句
	Fixed *ui.Signal[bool]
	At    time.Time
}

// Confirm 是要再確認一次才做的事。agree 不是空的時候，要先勾選那一句。
type Confirm struct {
	Title, Text, Yes, Agree string
	Danger                  bool
	Do                      func()
}

// App 是整個程式的狀態。signal 只在主執行緒改；背景工作用 post 回來。
type App struct {
	Core      *core.Core
	downloads string
	C         *ui.Context
	Splash    *ui.Signal[bool] // 正在播開場動畫

	Page     *ui.Signal[string]
	Who      *ui.Signal[string] // 正在看跟誰的對話
	Query    *ui.Signal[string] // 找人
	Busy     *ui.Signal[string] // 正在做什麼，空字串是沒事
	Part     *ui.Signal[float64]
	Err      *ui.Signal[string]
	State    *ui.Signal[*Saved]
	Settings *ui.Signal[core.Settings]
	Folk     *ui.Signal[[]store.Person] // 所有聊天對象，包含私密的
	Mates    *ui.Signal[[]Saved]        // 做過誰的語氣
	Found    []string
	Dots     *ui.Signal[[]tone.Dot] // 每一則訊息一點
	Tab      *ui.Signal[int]        // 說話習慣的分頁
	Kind     *ui.Signal[string]     // 說話習慣只看哪種關係
	Lit      *ui.Signal[Lit]        // 點圖上亮起來的
	Find     *ui.Signal[string]     // 在點圖上找的詞
	Over     *ui.ScrollState        // 說話習慣捲到哪裡

	YearsOpen *ui.Signal[bool] // 「這一年算多少」有沒有打開調整
	ToYears   bool             // 畫面出來後捲到那一塊
	YearsBox  ui.Element
	Mate      *ui.Signal[*tone.Person]
	Twins     *ui.Signal[*core.Twins]     // 可能是同一個人的帳號，nil 是還沒找過
	TwinDone  *ui.Signal[map[string]bool] // 剛剛回答過的配對，不用等重算就先拿掉
	TwinNote  *ui.Signal[*TwinNote]       // 剛剛做了什麼，寫在視窗下面，可以復原
	TwinRun   int
	Card      *ui.Signal[*Card]
	PairShot  *ui.Signal[*PairShot]
	RoomShot  *ui.Signal[*RoomShot]
	Need      *ui.Signal[*tone.NeedMe] // 還不知道哪個是你，要先問

	Calc *ui.Signal[bool] // 人物改了，正在背景重算
	jobs []func() error

	Howto        *ui.Signal[bool] // 教人怎麼下載聊天紀錄
	Asking       *ui.Signal[bool] // 送出前的確認
	Raw          *ui.Signal[bool] // 看完整送出內容
	Export       *ui.Signal[bool]
	Adding       *ui.Signal[bool] // 自己加範例
	Sure         *ui.Signal[*Confirm]
	Join         *ui.Signal[*Joining] // 正在合併同一個人的帳號
	Full         *ui.Signal[*tone.Pair]
	Pasted       *ui.Signal[*Pasting] // 看做人格時略過的長文
	Mute         *ui.Signal[*Muting]  // 哪些訊息不算
	Share        *ui.Signal[*Sharing] // 正在選怎麼把聊天紀錄存出去
	Hunt         *Hunt                // 找訊息的條件
	Shelf        *ui.Signal[shelfState]
	shelfTarget  string
	shelfLoading bool
	shelfSeq     int
	Annual       *yearBook // 年度回顧
	Server       *Server   // Discord 伺服器那一頁
	cancel       context.CancelFunc
	warming      context.CancelFunc // 停掉 warm

	Chat     *ui.Signal[[]*Bubble]
	Draft    *ui.Signal[string]
	Rel      *ui.Signal[string] // 你扮演它的誰
	Pretend  *ui.Signal[string] // 試聊假裝在跟哪位對象聊，空的是一般朋友
	Replying *ui.Signal[bool]
	sess     ai.Session
	renew    bool   // 檔案換了，下一句重新開始對話
	pending  string // 下一句要一起告訴 AI 的糾正
	nextID   int
	Fixing   *ui.Signal[*Bubble]
	Pen      *Pen // 代筆

	QuizBusy *ui.Signal[bool]
	QuizAt   *ui.Signal[int]
	QuizBy   *ui.Signal[string] // 猜題誰在作答：core.ByMe 或 core.ByFriend
	QuizSeen string             // 畫面上是哪一題
	Tune     *ui.Signal[bool]   // 正在背景改得更像
	TuneStep *ui.Signal[string] // 背景建檔／自動檢查現在做到哪一步
	OneSeen  *ui.Signal[bool]   // 一個字的遮字提醒過了
	untune   *context.CancelFunc
}

func New(dir, downloads string) *App {
	k, err := core.Open(dir)
	if k == nil {
		log.Fatal(err)
	}
	a := &App{
		Core: k, downloads: downloads,
		Splash: ui.NewSignal(false),
		Page:   ui.NewSignal("tone"), Who: ui.NewSignal(""), Query: ui.NewSignal(""), Busy: ui.NewSignal(""), Part: ui.NewSignal(-1.0), Err: ui.NewSignal(""),
		Howto: ui.NewSignal(false), Asking: ui.NewSignal(false), Raw: ui.NewSignal(false), Export: ui.NewSignal(false), Adding: ui.NewSignal(false),
		Sure: ui.NewSignal[*Confirm](nil), Join: ui.NewSignal[*Joining](nil), Twins: ui.NewSignal[*core.Twins](nil), TwinDone: ui.NewSignalFunc(map[string]bool{}, nil), TwinNote: ui.NewSignal[*TwinNote](nil), Full: ui.NewSignal[*tone.Pair](nil), Pasted: ui.NewSignal[*Pasting](nil), Mute: ui.NewSignal[*Muting](nil), Share: ui.NewSignal[*Sharing](nil), Hunt: NewHunt(), Shelf: ui.NewSignalFunc(shelfState{}, nil), Annual: newYearBook(), Server: newGuild(),
		Chat: ui.NewSignalFunc[[]*Bubble](nil, nil), Draft: ui.NewSignal(""), Rel: ui.NewSignal(chat.Friend), Pretend: ui.NewSignal(""), Replying: ui.NewSignal(false), Fixing: ui.NewSignal[*Bubble](nil),
		State: ui.NewSignalFunc(&Saved{}, nil), Settings: ui.NewSignalFunc(k.Settings(), nil), Folk: ui.NewSignalFunc[[]store.Person](nil, nil), Mates: ui.NewSignalFunc[[]Saved](nil, nil),
		Dots: ui.NewSignalFunc[[]tone.Dot](nil, nil), Tab: ui.NewSignal(0), Kind: ui.NewSignal(""), Calc: ui.NewSignal(false),
		Lit: ui.NewSignal(Lit{}), Find: ui.NewSignal(""), Over: ui.NewScrollState(), Mate: ui.NewSignal[*tone.Person](nil), Card: ui.NewSignal[*Card](nil), PairShot: ui.NewSignal[*PairShot](nil), RoomShot: ui.NewSignal[*RoomShot](nil), Need: ui.NewSignal[*tone.NeedMe](nil),
		QuizBusy: ui.NewSignal(false), QuizAt: ui.NewSignal(0), QuizBy: ui.NewSignal(core.ByMe), Tune: ui.NewSignal(false), TuneStep: ui.NewSignal(""), OneSeen: ui.NewSignal(false),
		Pen: newPen(k.Settings().Place),
	}
	a.Load(k.Settings().Current)
	if a.State.Peek().Target != "" && a.State.Peek().Result == nil { // 那個人的進度不見了
		a.Load("")
	}
	if err != nil {
		a.Err.Set(say.Err(err))
	}
	a.Found = chat.FindExports(downloads)
	a.Mates.Set(k.Targets())
	return a
}

// Load 換成某個人的進度，空的是自己。
func (a *App) Load(target string) {
	s, dots, err := a.Core.Load(target)
	if err != nil {
		a.Err.Set(say.Err(err))
	}
	a.shelfTarget = target
	a.shelfLoading = false
	a.shelfSeq++
	a.Shelf.Set(shelfState{})
	a.State.Set(s)
	a.Dots.Set(dots)
	a.Tab.Set(0)
	a.Kind.Set("")
	a.Lit.Set(Lit{})
	a.Find.Set("")
	a.Page.Set("tone")
	if s.Skill != "" {
		a.Page.Set("chat")
	}
	a.Pretend.Set("")
	a.QuizAt.Set(a.firstUnanswered())
}

// Whose 是現在做的是誰的語氣，放在句子裡用。
func (a *App) Whose() string {
	if s := a.State.Peek(); s.Target != "" {
		return s.Name
	}
	return "我"
}

func (a *App) setDots(d []tone.Dot) {
	a.Dots.Set(d)
	if err := a.Core.SaveDots(a.State.Peek().Target, d); err != nil {
		log.Print(err)
	}
}

// old 是現在這份的統計要重算才能看：算法改了，或帳號合併過。
func (a *App) old() bool {
	r := a.State.Peek().Result
	return r != nil && (r.Stats.Version != tone.StatsVersion || len(a.Dots.Peek()) == 0)
}

// follow 在帳號合併或拆開之後，換成搬過去的那一份進度。
func (a *App) follow() {
	if !a.Core.Stale(a.State.Peek()) {
		return
	}
	page := a.Page.Peek()
	a.Calm()
	a.ResetChat()
	a.ResetPen()
	a.Load(a.Core.Settings().Current)
	if a.State.Peek().Target != "" && a.State.Peek().Result == nil { // 拆開後，那份進度跟著另一個帳號走了
		a.Setting(func(s *core.Settings) { s.Current = "" })
		a.Load("")
	}
	if page == "settings" {
		a.Page.Set(page)
	}
}

// Refresh 在打開程式時，把舊進度補算到新版。做好的 AI 和猜題都留著。
func (a *App) Refresh() {
	s := a.State.Peek()
	if s.Result == nil {
		return
	}
	stale := a.old() || !a.Core.Settings().Paired // 還沒找過加密前後同名的，也要重算一次
	go func() {
		empty := a.Core.Empty()
		if !empty && !stale {
			folk, err := a.Core.People()
			a.Post(func() {
				if a.Folk.Set(folk); err != nil {
					a.Err.Set(say.Err(err))
				}
			})
			return
		}
		a.Post(func() {
			a.Recount(func() error {
				if !empty {
					return nil
				}
				if len(s.Me) > 0 { // 以前存在進度裡
					if err := a.Core.SetSettings(func(x *core.Settings) { x.Me = s.Me }); err != nil {
						return err
					}
				}
				if _, err := a.Core.Import(s.Paths, nil); err != nil {
					log.Print(err)
					return errors.New(locales.AppRecordsMoved())
				}
				return nil
			})
		})
	}()
}

func (a *App) Post(fn func()) { a.C.Post(fn) }

type shelfState struct {
	Target string
	Data   *core.Shelf
}

// EnsureShelf 確保目前這個對象的全量對話名單已經在背景讀好。
func (a *App) EnsureShelf() {
	if a.State.Peek().Result == nil {
		return
	}
	target := a.State.Peek().Target
	if cur := a.Shelf.Peek(); a.shelfTarget == target && (cur.Data != nil && cur.Target == target || a.shelfLoading) {
		return
	}
	a.loadShelf()
}

func (a *App) loadShelf() {
	if a.State.Peek().Result == nil {
		return
	}
	target := a.State.Peek().Target
	a.shelfTarget = target
	a.shelfLoading = true
	a.shelfSeq++
	seq := a.shelfSeq
	go func() {
		x, err := a.Core.Shelf(target)
		a.Post(func() {
			if seq != a.shelfSeq {
				return
			}
			a.shelfLoading = false
			if err != nil {
				if !errors.Is(err, chat.ErrNoChats) && !errors.Is(err, context.Canceled) {
					log.Print(err)
				}
				return
			}
			a.Shelf.Set(shelfState{Target: target, Data: &x})
		})
	}()
}

// Edit 改狀態並存檔。每次都換一份新的 saved，讀的人才會更新。
func (a *App) Edit(fn func(*Saved)) {
	n := *a.State.Peek()
	fn(&n)
	err := a.Core.Save(&n)
	a.State.Set(&n)
	if err != nil {
		log.Print(err)
		a.Err.Set(locales.AppSaveFailed(say.Err(err)))
	}
}

func (a *App) Setting(fn func(*core.Settings)) {
	err := a.Core.SetSettings(fn)
	a.Settings.Set(a.Core.Settings())
	if err != nil {
		a.Err.Set(locales.AppSettingFailed(say.Err(err)))
	}
}

func With(m map[string]bool, k string) map[string]bool {
	n := maps.Clone(m)
	if n == nil {
		n = map[string]bool{}
	}
	n[k] = true
	return n
}

func Without(m map[string]bool, k string) map[string]bool {
	n := maps.Clone(m)
	delete(n, k)
	return n
}
