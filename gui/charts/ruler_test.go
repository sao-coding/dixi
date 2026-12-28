package charts

import (
	"math"
	"testing"

	"dixi/gui/say"
)

func TestMateScale(t *testing.T) {
	// 百分比的尺永遠是 0 到 100，52% 就畫一半
	if BarAt(52, 100) != 52 || BarAt(9, 100) != 9 || BarAt(100, 100) != 100 {
		t.Error("百分比沒有照 0 到 100 畫")
	}
	for _, v := range []float64{0, 0.4, 1, 6.3, 21.6, 40, 99, 100} {
		top, ms := Scale(v, 100)
		if top < v || top > 100 || top > max(v*3, 2) || ms[0].At != 0 || ms[len(ms)-1].At != 1 || ms[len(ms)-1].Text != say.Num(top) {
			t.Errorf("%v 的尺是 0 到 %v：%v", v, top, ms)
		}
	}
	// 一則很長時，字數可以超過 100
	if top, _ := Scale(180, 100); top < 180 {
		t.Errorf("180 個字放不進 %v 的尺", top)
	}
	if WaitAt(1) != 0 || WaitAt(6*3600) != 1 || WaitAt(60) >= WaitAt(600) || math.Abs(float64(WaitAt(50)-WaitAt(5)-(WaitAt(500)-WaitAt(50)))) > 1e-5 {
		t.Error("回覆時間的尺不對")
	}
}
