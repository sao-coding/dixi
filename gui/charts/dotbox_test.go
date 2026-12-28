package charts

import "testing"

// 外圈和點一定同心，而且都落在整數像素上。
func TestDotBoxConcentric(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, d := range []float32{5, 9} {
			for c := float32(100); c < 102; c += 0.13 {
				r := DotBox(scale, c, c, d)
				o := Around(r, 4)
				if l, w := r.X-o.X, o.X+o.W-r.X-r.W; l-w > 0.001 || w-l > 0.001 {
					t.Fatalf("scale %v d %v：左邊 %v 右邊 %v", scale, d, l, w)
				}
				if off := r.X + r.W/2 - c; off > 1/scale || off < -1/scale {
					t.Fatalf("scale %v d %v：偏了 %v", scale, d, off)
				}
			}
		}
	}
}
