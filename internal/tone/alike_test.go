package tone

import (
	"math/rand"
	"strings"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/tonetest"
)

func alikeStats(t *testing.T) (map[string]Person, *chat.Library) {
	t.Helper()
	dir := t.TempDir()
	if err := tonetest.WriteAlike(dir); err != nil {
		t.Fatal(err)
	}
	lib, err := chat.Load([]string{dir}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Analyze(lib, Options{Years: AllYears})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]Person{}
	for _, p := range r.Stats.People {
		out[p.Name] = p
	}
	return out, lib
}

func names(rs []Rate) string {
	s := ""
	for _, r := range rs {
		s += strings.TrimSpace(r.Name) + " "
	}
	return s
}

// 話很少又看不出差別的人，不可以排在話多而且真的像的人前面。
func TestAlikeRank(t *testing.T) {
	ps, _ := alikeStats(t)
	few, best, old := ps["江過客"], ps["許小晴"], ps["柯子安"]
	if few.Mine != 91 || few.Theirs != 50 || few.Mate.Alike != -1 || len(few.Mate.Same) > 0 || len(few.Mate.Diffs) > 0 {
		t.Errorf("只有幾十則的人不該比：%+v", few.Mate)
	}
	if few.Mate.Stories != 12 || best.Mate.Stories != 0 {
		t.Errorf("回限時動態應該有 12 則：%d", few.Mate.Stories)
	}
	for name, p := range ps {
		if name != "許小晴" && name != "柯子安" && p.Mate.Alike >= min(best.Mate.Alike, old.Mate.Alike) {
			t.Errorf("%s %v 不該比真的像的 %v、%v 還高", name, p.Mate.Alike, best.Mate.Alike, old.Mate.Alike)
		}
		for _, r := range p.Mate.Same {
			if strings.Contains(names(p.Mate.Diffs), strings.TrimSpace(r.Name)) || min(r.Me, r.Others) < 2 {
				t.Errorf("%s 的「%s」不算像：%+v", name, r.Name, r)
			}
		}
	}
	if s := names(best.Mate.Same); !strings.Contains(s, "哈哈") || !strings.Contains(s, "句尾「啦」") || !strings.Contains(names(best.Mate.Diffs), "emoji") {
		t.Errorf("像 %s，不像 %s", s, names(best.Mate.Diffs))
	}
	if w := best.Mate.Both; len(w) == 0 || !strings.Contains(w[0].Word, "太神") || w[0].Me < 4 || w[0].Others < 4 {
		t.Errorf("都常說的詞：%+v", w)
	}
	// 兩邊都沒有習慣的，不是像
	if p := ps["羅平平"].Mate; p.Alike > 5 || len(p.Same) > 0 {
		t.Errorf("兩邊都什麼也不用，卻算成像：%+v", p)
	}
}

// 同一個人的話變少，分數不可以變高。
func TestAlikeFewer(t *testing.T) {
	_, lib := alikeStats(t)
	var pairs [][2][]string
	var all [][2][]float64
	for _, c := range lib.Convs {
		var x [2][]string
		for _, m := range c.Msgs {
			if m.Kind == chat.Text && m.Me {
				x[0] = append(x[0], m.Text)
			} else if m.Kind == chat.Text {
				x[1] = append(x[1], m.Text)
			}
		}
		if len(x[1]) >= MinAlike {
			pairs, all = append(pairs, x), append(all, [2][]float64{rates(defaultLang(), x[0]), rates(defaultLang(), x[1])})
		}
	}
	rare, r := rareness(defaultLang(), all), rand.New(rand.NewSource(1))
	of := func(x [2][]string) float64 {
		v, _ := score(defaultLang(), rates(defaultLang(), x[0]), rates(defaultLang(), x[1]), rare, float64(len(x[0])), float64(len(x[1])))
		return v
	}
	for i, x := range pairs {
		last := of(x)
		for _, n := range []int{250, 100, 40} {
			sum := 0.0
			for range 40 {
				var y [2][]string
				for k := range x {
					for _, j := range r.Perm(len(x[k]))[:n] {
						y[k] = append(y[k], x[k][j])
					}
				}
				sum += of(y) / 40
			}
			if sum > last+0.05 {
				t.Errorf("第 %d 個人只剩 %d 則，分數從 %.1f 變成 %.1f", i, n, last, sum)
			}
			last = sum
		}
	}
}

// 兩邊都不用的習慣不加分；大家都有的習慣，像了也比不上少見的。
func TestAlikeUnused(t *testing.T) {
	n := len(defaultLang().Features)
	flat := func(v float64) []float64 {
		out := make([]float64, n)
		for i := range out {
			out[i] = v
		}
		return out
	}
	if v, same := score(defaultLang(), flat(0), flat(0), flat(1), 5000, 5000); v != 0 || len(same) > 0 {
		t.Errorf("兩邊都不用，卻有 %v 分、%v", v, same)
	}
	a, b := flat(0), flat(0)
	a[0], b[0] = 30, 30
	one, _ := score(defaultLang(), a, b, flat(1), 5000, 5000)
	common := flat(1)
	common[0] = 0.1
	if two, _ := score(defaultLang(), a, b, common, 5000, 5000); one <= two || two <= 0 {
		t.Errorf("少見的 %v 分，人人都有的 %v 分", one, two)
	}
	a[1], b[1] = 0.1, 0 // 幾乎不用
	if v, _ := score(defaultLang(), a, b, flat(1), 5000, 5000); v > one {
		t.Errorf("多一個幾乎不用的習慣，分數從 %v 變成 %v", one, v)
	}
}
