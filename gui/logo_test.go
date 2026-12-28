package gui

import (
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dixi/gui/guitest"

	"github.com/egoist/mygo/ui"
)

// 標誌的動畫要真的畫得出來：移上去會變、移開會回來。
func TestLogoMoves(t *testing.T) {
	r, _, _ := guitest.Ready(t)
	shot := func(name string) *image.RGBA {
		src := r.Win.Image()
		out := image.NewRGBA(image.Rect(0, 0, 160, 56))
		draw.Draw(out, out.Bounds(), src, src.Bounds().Min, draw.Src)
		if d := os.Getenv("TONE_SHOTS"); d != "" {
			f, _ := os.Create(filepath.Join(d, "logo-"+name+".png"))
			png.Encode(f, out)
			f.Close()
		}
		return out
	}
	diff := func(a, b *image.RGBA) (n int) {
		for i := 0; i < len(a.Pix); i += 4 {
			if d := int(a.Pix[i]) - int(b.Pix[i]); d > 24 || d < -24 {
				n++
			}
		}
		return n
	}
	rest := shot("rest")
	f, ok := r.Win.Find("dixi icon")
	if !ok {
		t.Fatal("找不到標誌")
	}
	r.Win.MoveTo(ui.Point{X: f.X + f.W/2, Y: f.Y + f.H/2})
	r.Win.Advance(time.Second)
	if n := diff(rest, shot("hover")); n < 60 {
		t.Errorf("滑鼠移上去只變了 %d 個點，看不出來", n)
	}
	r.Win.MoveTo(ui.Point{X: 700, Y: 500})
	r.Win.Advance(2 * time.Second)
	if n := diff(rest, shot("back")); n != 0 {
		t.Errorf("滑鼠移開沒有回到原樣，差 %d 個點", n)
	}
}

// 開場蓋住整個視窗，播完自己收掉；按一下可以跳過。
func TestSplash(t *testing.T) {
	r, _, _ := guitest.Ready(t)
	r.App.Splash.Set(true)
	for i := range 32 {
		r.Win.Advance(90 * time.Millisecond)
		if d := os.Getenv("TONE_SHOTS"); d != "" {
			f, _ := os.Create(filepath.Join(d, fmt.Sprintf("splash-%02d.png", i)))
			png.Encode(f, r.Win.Image())
			f.Close()
		}
		if i == 10 && !r.App.Splash.Peek() {
			t.Error("開場太早結束")
		}
	}
	if r.App.Splash.Peek() {
		t.Error("開場沒有結束")
	}
	r.App.Splash.Set(true)
	r.Win.Advance(300 * time.Millisecond)
	r.Win.ClickAt(ui.Point{X: 600, Y: 500})
	r.Win.Advance(700 * time.Millisecond)
	if r.App.Splash.Peek() {
		t.Error("按一下沒有跳過開場")
	}
}
