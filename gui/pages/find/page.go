// Package find 是找訊息，和翻整段對話。
package find

import (
	"context"
	"dixi/locales"
	"errors"
	"fmt"
	"time"

	"dixi/gui/app"
	"dixi/gui/look"
	"dixi/gui/say"
	"dixi/internal/core"
	"dixi/internal/tone"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- 找訊息：左邊是找到的，右邊是整段對話 ----------

// findSet 是一次搜尋的結果和當時的條件。
type findSet struct {
	tone.Found
	mark tone.Finder
	old  bool
	err  string
}

// findRecord 是打開的一段對話。
type findRecord struct {
	*tone.Thread
	app.Want
	at    *ui.Signal[int]       // 標出來的是第幾則，-1 是沒有
	marks *ui.Signal[findMarks] // 符合的
	list  *ui.ListElement[int, int]
}

type findMarks struct {
	find tone.Finder
	at   []int // 第幾則，由舊到新
}

// finding 是找訊息那一頁。離開就整個丟掉，不會一直佔著記憶體。
type finding struct {
	*app.Hunt
	a       *app.App
	got     *ui.Signal[*findSet]
	rec     *ui.Signal[*findRecord]
	shelf   *ui.Signal[*core.Shelf]
	private *ui.Signal[bool] // 標成私密的也找，離開這一頁就關掉
	slow    *ui.Signal[bool]
	fail    *ui.Signal[string]
	gone    bool
	stop    func()    // 停掉還在找的
	last    *tone.Hit // 最後點的那一則
	run     int
	opening int
	asked   string // 最後要打開的是哪一段
}

const recordMin = 860 // 放得下結果和對話兩欄的寬度，再窄就一次看一邊

func Page(a *app.App) {
	h := a.Hunt
	if t := a.State.Peek().Target; h.Target != t { // 換成做別人的語氣了，「你」不是同一個人
		w := h.Want
		h = app.NewHunt()
		h.Target, h.Want = t, w
		a.Hunt = h
	}
	f := &finding{Hunt: h, a: a, got: ui.NewSignal[*findSet](nil), rec: ui.NewSignal[*findRecord](nil), shelf: ui.NewSignal[*core.Shelf](nil),
		private: ui.NewSignal(false), slow: ui.NewSignal(false), fail: ui.NewSignal("")}
	h.Open = f.openThread
	ui.OnCleanup(func() {
		f.gone, h.Open, h.Focus = true, nil, nil
		if f.stop != nil {
			f.stop()
		}
	})
	f.stock()
	if w := h.Want; w != nil {
		h.Want = nil
		f.openThread(*w)
	} else if w := h.Where.Peek(); w.ID != "" && f.blank() {
		f.openThread(app.Want{ID: w.ID})
	}
	f.look()

	var wait func()
	later := func(d time.Duration) {
		if wait != nil {
			wait()
		}
		wait = a.C.After(d, f.look)
	}
	ui.Watch(h.Text.Get, func(_, _ string) {
		if !f.blank() && !f.wide() { // 只放得下一邊，打字是想看新的結果
			f.rec.Set(nil)
		}
		later(70 * look.Ms)
	})
	ui.Watch(func() string {
		return fmt.Sprint(h.By.Get(), h.Source.Get(), h.Days.Get(), f.private.Get())
	}, func(_, _ string) { later(0) })
	ui.Watch(h.Where.Get, func(w, _ app.FindPlace) {
		if w.ID != "" && w.ID != f.asked && f.blank() { // 沒打字就挑人，是想直接翻那段對話。剛進來時已經在開的不用再開一次
			if r := f.rec.Peek(); r == nil || r.Thread.ID != w.ID && r.Person != w.ID {
				f.openThread(app.Want{ID: w.ID})
			}
		}
		later(0)
	})
	ui.Watch(h.Old.Get, func(old, _ bool) {
		if g := f.got.Peek(); g != nil {
			n := *g
			n.old = old
			f.got.Set(&n)
		}
	})
	ui.Watch(a.Calc.Get, func(on, _ bool) { // 改了哪些不算、合併了誰，換成新的紀錄
		if on {
			return
		}
		f.stock()
		f.look()
		if r := f.rec.Peek(); r != nil {
			w := r.Want
			w.ID, w.Hit, w.Top = r.Thread.ID, nil, 0
			if i := r.at.Peek(); i >= 0 {
				x := r.Said(i)
				w.T, w.Start = x.T, x.Text
			}
			if r.list != nil && r.list.Valid() {
				w.Top, _ = r.list.Visible()
			}
			f.openThread(w)
		}
	})

	a.Head(true, func() {
		in := ui.SearchField(h.Text).Placeholder(locales.FindPlaceholder())
		in.Label(locales.FindText())
		in.Style(look.Rest, s.Height(36), s.FontSize(15), s.Background(look.Them), s.BorderWidth(0), s.Radius(9), s.LineHeight(1.4))
		in.OnSubmit(f.next)
		h.Focus = func() {
			in.Focus()
			in.SetTextSelection(0, len([]rune(h.Text.Peek())))
		}
		if f.rec.Peek() == nil {
			in.Focus()
		}
	})
	f.filters()
	ui.Row().Style(look.Rest, s.Width(s.Fill), s.Align(s.Stretch)).Children(func() {
		type panes struct{ list, rec, wide bool }
		ui.DynamicOn(func() panes {
			rec, wide := f.rec.Get() != nil, f.wide()
			return panes{list: !f.blankNow() && (wide || !rec), rec: rec, wide: wide}
		}, func(l panes) {
			switch {
			case !l.list && !l.rec:
				a.Sheet(true, f.idle)
				return
			case l.list && l.wide:
				ui.Column().Style(s.Width(384), s.NoShrink(true), s.Height(s.Fill)).Children(f.results)
			case l.list:
				a.Sheet(true, f.results)
				return
			}
			a.Sheet(true, func() {
				ui.DynamicOn(f.rec.Get, func(r *findRecord) {
					if r != nil {
						f.record(r)
						return
					}
					ui.Column().Style(look.Fill, s.Align(s.Center), s.Justify(s.Center), s.Padding(24)).Children(func() {
						ui.Text(locales.FindClickHint()).Style(look.Muted)
					})
				})
			})
		})
	})
}

func (f *finding) wide() bool { return f.a.C.Size().Get().Width-276 >= recordMin }

func (f *finding) blank() bool { return tone.NewFinder(f.Text.Peek()).Empty() }

func (f *finding) blankNow() bool { return tone.NewFinder(f.Text.Get()).Empty() }

// back 在背景做完之後回到畫面。頁面已經關掉就不用了。
func (f *finding) back(fn func()) {
	f.a.Post(func() {
		if !f.gone {
			fn()
		}
	})
}

// stock 讀出有哪些對話可以挑。
func (f *finding) stock() {
	go func() {
		x, err := f.a.Core.Shelf(f.Target)
		f.back(func() {
			if err != nil {
				f.fail.Set(say.Err(err))
				return
			}
			f.fail.Set("")
			f.shelf.Set(&x)
		})
	}()
}

// look 照現在的條件找一次，還沒找完的舊查詢直接作廢。
func (f *finding) look() {
	if f.gone {
		return
	}
	if f.stop != nil {
		f.stop()
	}
	f.run++
	run, q, mark := f.run, f.Query(f.private.Peek()), tone.NewFinder(f.Text.Peek())
	ctx, cancel := context.WithCancel(context.Background())
	f.stop = cancel
	rec := f.rec.Peek()
	if mark.Empty() {
		f.slow.Set(false)
		f.got.Set(nil)
		if rec != nil {
			rec.marks.Set(findMarks{})
		}
		return
	}
	f.a.C.After(250*look.Ms, func() { // 一下子就好的不用說
		if run == f.run && !f.gone && (f.got.Peek() == nil || ctx.Err() == nil) {
			f.slow.Set(true)
		}
	})
	target := f.Target
	go func() {
		defer cancel()
		got, err := f.a.Core.Hunt(ctx, target, q)
		var in []int
		if err == nil && rec != nil {
			in, err = rec.Marks(ctx, q)
		}
		if errors.Is(err, context.Canceled) {
			return
		}
		f.back(func() {
			if run != f.run {
				return
			}
			f.run++ // 上面那個「正在找」不用再出現
			f.slow.Set(false)
			g := &findSet{Found: got, mark: mark, old: f.Old.Peek()}
			if err != nil {
				g.err = say.Err(err)
			}
			f.got.Set(g)
			if rec != nil {
				rec.marks.Set(findMarks{mark, in})
			}
		})
	}()
}

// openThread 打開一段對話。
func (f *finding) openThread(w app.Want) {
	f.opening++
	f.asked = w.ID
	n, q, mark, target := f.opening, f.Query(f.private.Peek()), tone.NewFinder(f.Text.Peek()), f.Target
	go func() {
		th, in, err := f.a.Core.Record(context.Background(), target, w.ID, w.T, q)
		f.back(func() {
			if n != f.opening {
				return
			}
			if err != nil {
				f.rec.Set(nil)
				f.a.Say(say.Err(err))
				return
			}
			r := &findRecord{Thread: th, Want: w, at: ui.NewSignal(-1), marks: ui.NewSignalFunc(findMarks{mark, in}, nil)}
			switch {
			case w.Hit != nil && th.Place(*w.Hit) >= 0:
				r.at.Set(th.Place(*w.Hit))
			case w.T != 0:
				r.at.Set(th.Near(w.T, w.Start))
			}
			f.rec.Set(r)
		})
	}()
}

func (f *finding) openHit(g *findSet, i int) {
	h, x := g.Hits[i], g.At(i)
	if r := f.rec.Peek(); r != nil && r.Thread.ID == x.ID { // 已經開著，捲過去就好
		if k := r.Place(h); k >= 0 {
			r.jump(k)
			return
		}
	}
	f.openThread(app.Want{ID: x.ID, T: h.T, Hit: &h})
}

// next 是在搜尋欄按 Enter：打開下一個結果。
func (f *finding) next() {
	g := f.got.Peek()
	if g == nil || len(g.Hits) == 0 {
		return
	}
	step, i := -1, len(g.Hits)-1
	if g.old {
		step, i = 1, 0
	}
	if r := f.rec.Peek(); r != nil && r.at.Peek() >= 0 {
		if k := g.Place(r.Thread.Hit(r.at.Peek())); k >= 0 {
			i = k + step
		}
	}
	if i >= 0 && i < len(g.Hits) {
		f.openHit(g, i)
	}
}
