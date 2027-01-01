// Package guitest 是畫面測試共用的東西：開一個假的視窗、按按鈕、找字、截圖。
//
// 它不可以引用 dixi/gui，不然每一頁自己的測試都會變成循環引用。整個視窗由各套件的 main_test.go 傳進來。
package guitest

import (
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/gui/app"
	"dixi/internal/store"
	"dixi/internal/testhome"
	"dixi/internal/tone"
	"dixi/internal/tonetest"

	"github.com/egoist/mygo/ui"
)

// view 是整個視窗，Main 收下來的。
var view func(*app.App)

// Main 給每個套件的 TestMain 叫，v 一律是 gui.View。
// 設了 TONE_FAKE_AGY 時，這個測試程式自己扮演 agy，不會真的連到 AI。
func Main(m *testing.M, v func(*app.App)) {
	view = v
	if os.Getenv("TONE_FAKE_AGY") != "" {
		tonetest.FakeAgy()
		return
	}
	remove := testhome.Isolate()
	os.Setenv("MYGO_LOCALE", Lang()) // 沒有視窗、直接叫函式的測試也用同一種語言
	code := m.Run()
	remove()
	os.Exit(code)
}

// Rig 是開著的程式。
type Rig struct {
	*testing.T
	Win tester
	App *app.App
}

// Start 打開 dir 裡的資料。
func Start(t *testing.T, dir string) *Rig {
	a := app.New(dir, dir)
	w, h := float32(1200), float32(800)
	if os.Getenv("TONE_SMALL") != "" { // 截圖時看最小的視窗
		w, h = 960, 600
	}
	tt := NewTester(func() { view(a) }, w, h)
	tt.SetTitleBar(ui.TitleBar{Height: 32, Right: 138, Bottom: 32}) // 正式版右上角的三顆視窗按鈕會佔掉這麼寬
	t.Cleanup(func() { a.CloseSession(); tt.Close(); a.Core.Quit() })
	return &Rig{t, tt, a}
}

func (r *Rig) Click(s string) {
	r.Helper()
	if err := r.Win.Click(s); err != nil {
		r.Fatalf("按不到「%s」：%v\n畫面：%q", s, err, r.Win.Texts())
	}
	r.Win.Advance(300 * time.Millisecond)
}

func (r *Rig) Wait(what string, ok func() bool) {
	r.Helper()
	r.WaitUpTo(8*time.Second, what, ok)
}

// WaitUpTo 跟 Wait 一樣，只是可以等比較久：整套建檔這種一次問 AI 很多輪的流程，電腦忙的時候 8 秒不夠。
func (r *Rig) WaitUpTo(d time.Duration, what string, ok func() bool) {
	r.Helper()
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if r.Win.Frame(); ok() {
			r.Win.Advance(300 * time.Millisecond)
			return
		}
	}
	r.Fatalf("等不到：%s\n畫面：%q", what, r.Win.Texts())
}

func (r *Rig) See(ss ...string) {
	r.Helper()
	for _, s := range ss {
		if !r.Win.HasText(s) {
			r.Errorf("畫面上沒有「%s」：%q", s, r.Win.Texts())
		}
	}
}

func (r *Rig) Shot(name string) {
	d := os.Getenv("TONE_SHOTS")
	if d == "" {
		return
	}
	r.Win.Advance(1200 * time.Millisecond)     // 等圖表長完
	for _, dark := range []bool{false, true} { // 深色、淺色各一張
		r.Win.SetDark(dark)
		r.Win.Advance(300 * time.Millisecond)
		f, _ := os.Create(filepath.Join(d, name+map[bool]string{true: "-dark"}[dark]+".png"))
		png.Encode(f, r.Win.Image())
		f.Close()
	}
	r.Win.SetDark(false)
}

// Ready 是已經匯入 IG 和加密聊天的 app。log 是送給假 AI 的內容。
func Ready(t *testing.T) (r *Rig, dir, log string) {
	dir = t.TempDir()
	if err := tonetest.WriteFixture(dir); err != nil {
		t.Fatal(err)
	}
	if err := tonetest.WriteSealed(dir); err != nil {
		t.Fatal(err)
	}
	log = filepath.Join(t.TempDir(), "sent.txt")
	exe, _ := os.Executable()
	t.Setenv("TONE_AGY", exe)
	t.Setenv("TONE_FAKE_AGY", log)
	r = Start(t, dir)
	r.Click("用這些開始")
	r.Wait("分析完成", func() bool { return r.App.State.Peek().Result != nil })
	return r, dir, log
}

func (r *Rig) Folk(name string) store.Person {
	r.Helper()
	ps := r.App.Folk.Peek()
	i := slices.IndexFunc(ps, func(p store.Person) bool { return p.Name == name })
	if i < 0 {
		r.Fatalf("沒有 %s", name)
	}
	return ps[i]
}

func (r *Rig) Settle() {
	r.Helper()
	r.Wait("重算完", func() bool { return !r.App.Calc.Peek() })
}

// Reach 在視窗裡往下捲，看得到才按。
func (r *Rig) Reach(label string) {
	r.Helper()
	at := ui.Point{X: 600, Y: 350}
	r.Win.Scroll(at, 0, -9000)
	for range 40 {
		r.Win.Advance(100 * time.Millisecond)
		if r.Win.Click(label) == nil {
			r.Win.Advance(300 * time.Millisecond)
			return
		}
		r.Win.Scroll(at, 0, 60)
	}
	r.Fatalf("捲到底也按不到「%s」", label)
}

// Texts 是畫面上所有的字接在一起，標出來的字會被切成好幾段，所以不能一句一句比。
func (r *Rig) Texts() string { return strings.Join(r.Win.Texts(), "") }

// 捲到看得見某段字，截圖用
func (r *Rig) ScrollTo(s string) {
	r.Helper()
	for range 60 {
		if f, ok := r.Win.Find(s); ok && f.Y > 100 && f.Y < 240 {
			break
		} else if ok && f.Y <= 100 {
			r.Win.Scroll(ui.Point{X: 600, Y: 400}, 0, -60)
		} else {
			r.Win.Scroll(ui.Point{X: 600, Y: 400}, 0, 120)
		}
		r.Win.Advance(100 * time.Millisecond)
	}
	r.Win.Advance(1500 * time.Millisecond)
}

func (r *Rig) Person(name string) *tone.Person {
	r.Helper()
	ps := r.App.State.Peek().Result.Stats.People
	i := slices.IndexFunc(ps, func(p tone.Person) bool { return p.Name == name })
	if i < 0 {
		r.Fatalf("沒有 %s", name)
	}
	return &ps[i]
}

func (r *Rig) Down(y float32) {
	x := float32(580)
	if os.Getenv("TONE_SMALL") != "" {
		x = 460
	}
	r.Win.Scroll(ui.Point{X: x, Y: 350}, 0, y)
	r.Win.Advance(300 * time.Millisecond)
}

func (r *Rig) Idle() {
	r.Helper()
	r.Wait("算完", func() bool { return !r.App.Calc.Peek() && r.App.Busy.Peek() == "" })
}

func Center(all []ui.AccessInfo, prefix string) ui.Point {
	for _, x := range all {
		if strings.HasPrefix(x.Name, prefix) {
			return ui.Point{X: x.Bounds.X + x.Bounds.W/2, Y: x.Bounds.Y + x.Bounds.H/2}
		}
	}
	return ui.Point{}
}

// Root 是專案的資料夾。測試在自己的資料夾裡跑，要讀別的地方的檔案時從這裡算。
func Root() string {
	d, err := os.Getwd()
	for ; err == nil; d = filepath.Dir(d) {
		if _, e := os.Stat(filepath.Join(d, "go.mod")); e == nil {
			return d
		}
		if d == filepath.Dir(d) {
			break
		}
	}
	panic("找不到 go.mod")
}

// Steady 按下去之後一格一格看，at 這幾塊的字不可以中途變淡或不見。只在淺色畫面用：深的是字。
func (r *Rig) Steady(press func(), at map[string]ui.Rect) {
	r.Helper()
	ink := func() map[string]int {
		m, out := r.Win.Image(), map[string]int{}
		for name, b := range at {
			dark := 255
			for y := int(b.Y); y < int(b.Y+b.H); y++ {
				for x := int(b.X); x < int(b.X+b.W); x++ {
					c := color.GrayModel.Convert(m.At(x, y)).(color.Gray)
					dark = min(dark, int(c.Y))
				}
			}
			out[name] = dark
		}
		return out
	}
	before := ink()
	press()
	var steps []map[string]int
	for range 30 {
		steps = append(steps, ink())
		r.Win.Advance(16 * time.Millisecond)
	}
	after := ink()
	for name := range at {
		for i, x := range steps {
			if lim := max(before[name], after[name]) + 12; x[name] > lim {
				r.Errorf("「%s」在第 %d 毫秒變淡了：%d，前後是 %d 和 %d", name, i*16, x[name], before[name], after[name])
				break
			}
		}
	}
}
