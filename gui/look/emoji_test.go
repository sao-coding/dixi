package look

import (
	"image"
	"runtime"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// colored 數有顏色的點。字的顏色設成跟背景一樣，所以黑白字和方框完全看不見，只有彩色字形畫得出來。
func colored(img *image.RGBA) (n int) {
	for i := 0; i < len(img.Pix); i += 4 {
		p := img.Pix[i : i+3]
		if max(p[0], p[1], p[2])-min(p[0], p[1], p[2]) > 25 {
			n++
		}
	}
	return n
}

// 新舊 emoji 在介面用的字型下都要畫成彩色的。
func TestEmojiColor(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Linux 用系統的字型")
	}
	theme, _ := Themes()
	for _, e := range []string{"🥹", "🥲", "🫠", "🫶", "🫶🏻", "🩷", "🫱🏻‍🫲🏿", "😂", "👍", "❤️"} {
		img := ui.Render(func() {
			ui.Themed(theme).Style(s.Width(80), s.Height(60), s.Background(s.Hex("#ffffff"))).Children(func() {
				ui.Text(e).Style(s.FontSize(32), s.TextColor(s.Hex("#ffffff")))
			})
		}, 80, 60, 1)
		if n := colored(img); n < 40 {
			t.Errorf("%q 沒有畫成彩色（%d 點）", e, n)
		}
	}
}
