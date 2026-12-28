package look

import (
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
)

func lum(c s.Color) float64 {
	f := func(b uint8) float64 {
		v := float64(b) / 255
		if v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*f(c.R) + 0.7152*f(c.G) + 0.0722*f(c.B)
}

// 每一種文字和底色的組合都要看得清楚。
func TestContrast(t *testing.T) {
	check := func(what, fg, bg string) {
		x, y := lum(s.Hex(fg))+0.05, lum(s.Hex(bg))+0.05
		if r := max(x, y) / min(x, y); r < 4.5 {
			t.Errorf("%s：%s 在 %s 上對比只有 %.2f", what, fg, bg, r)
		}
	}
	for name, c := range map[string]map[string]string{"淺色": LightC, "深色": DarkC} {
		check(name+"泡泡", "#ffffff", c["me"])
		for _, bg := range []string{"base", "bg", "side", "them", "hover", "pick"} {
			check(name+"文字", c["text"], c[bg])
		}
		for _, bg := range []string{"base", "bg", "side", "hover", "pick"} {
			check(name+"次要文字", c["muted"], c[bg])
		}
		check(name+"強調文字", c["meText"], c["bg"])
	}
	for _, f := range faces {
		check("頭像", "#ffffff", f)
	}
}
