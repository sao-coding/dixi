package tone_test

import (
	"encoding/json"
	"testing"

	"dixi/internal/lang"
	"dixi/internal/tone"
)

func TestWilsonAndClassify(t *testing.T) {
	cases := []struct {
		name      string
		hits, tot int
		wantEnd   tone.End
		wantCert  tone.Certainty
	}{
		{"樣本太少就算零次也不判定", 0, 50, tone.EndUnknown, tone.CertUndetermined},
		{"樣本剛好少一則仍不判定", 0, tone.EndMinN - 1, tone.EndUnknown, tone.CertUndetermined},
		{"樣本夠多且全無判定為幾乎不用", 0, tone.EndMinN, tone.EndNever, tone.CertRare},
		{"大樣本極低比例判定為幾乎不用", 27, 2675, tone.EndNever, tone.CertRare},
		{"大樣本跨過兩趴邊界不判定", 70, 4246, tone.EndUnknown, tone.CertUndetermined},
		{"兩百則只出現一次仍跨邊界不判定", 1, 200, tone.EndUnknown, tone.CertUndetermined},
		{"明確落在中間", 300, 2675, tone.EndMiddle, tone.CertEstimable},
		{"兩百則一半仍落在中間", 100, 200, tone.EndMiddle, tone.CertEstimable},
		{"兩百則一九零次判定幾乎總是", 190, 200, tone.EndAlways, tone.CertEstimable},
		{"兩百則一八五次跨過九十趴邊界不判定", 185, 200, tone.EndUnknown, tone.CertUndetermined},
		{"大樣本九成二判定幾乎總是", 920, 1000, tone.EndAlways, tone.CertEstimable},
		{"樣本為零不判定", 0, 0, tone.EndUnknown, tone.CertUndetermined},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lo, hi := tone.Wilson(c.hits, c.tot)
			if lo < 0 || hi > 1 || lo > hi {
				t.Fatalf("Wilson(%d, %d) 區間不合理：[%v, %v]", c.hits, c.tot, lo, hi)
			}
			end, cert := tone.Classify(c.hits, c.tot)
			if end != c.wantEnd || cert != c.wantCert {
				t.Errorf("Classify(%d, %d) = (%s, %s)，要 (%s, %s)；CI=[%.4f, %.4f]",
					c.hits, c.tot, end, cert, c.wantEnd, c.wantCert, lo, hi)
			}
		})
	}
}

func TestHabitStatJSONAndGroup(t *testing.T) {
	h := tone.JudgeHabit(lang.Emoji, " emoji ", 0, 500)
	if h.Name != "emoji" || h.Hits != 0 || h.Total != 500 || h.End != tone.EndNever || h.Certainty != tone.CertRare {
		t.Fatalf("JudgeHabit 結果不對：%+v", h)
	}
	b, err := json.Marshal(h)
	if err != nil {
		t.Fatal(err)
	}
	var got tone.HabitStat
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got != h {
		t.Errorf("JSON 往返後不一致：%+v != %+v", got, h)
	}
	for id, want := range map[string]string{
		lang.Period:          tone.HabitFormat,
		lang.Haha:            tone.HabitLaugh,
		lang.Xiaosi:          tone.HabitLaugh,
		lang.LaughXD:         tone.HabitLaugh,
		lang.LaughWWW:        tone.HabitLaugh,
		lang.LaughHHH:        tone.HabitLaugh,
		lang.Emoji:           tone.HabitEmoji,
		lang.EndPrefix + "啦": tone.HabitParticle,
	} {
		if g := tone.HabitGroup(id); g != want {
			t.Errorf("HabitGroup(%q) = %q，要 %q", id, g, want)
		}
	}
}
