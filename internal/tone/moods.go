package tone

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"dixi/internal/chat"
)

// 講話跟平常差很多的幾週：只看數字，不看內容。使用者可以決定那幾週做人格時不要用。

const (
	moodLeast = 30 // 那週你至少說了幾則
	maxMoods  = 8
)

// Mood 是一週。Week 是星期一的日期。
type Mood struct {
	Week string   `json:"week"`
	From int64    `json:"from"` // 星期一 0 點
	N    int      `json:"n"`
	How  []string `json:"how"` // 白話說哪裡不一樣
}

// Note 是一整句。
func (m Mood) Note() string { return strings.Join(m.How, "、") }

func monday(t int64) time.Time {
	d := time.UnixMilli(t)
	return time.Date(d.Year(), d.Month(), d.Day()-(int(d.Weekday())+6)%7, 0, 0, 0, 0, d.Location())
}

func weekKey(t int64) string { return monday(t).Format(time.DateOnly) }

type weekly struct {
	n, turns, burst, bang, ask int
	lens                       []int
}

func (w *weekly) rates() (burst, bang, ask float64) {
	per := func(a, b int) float64 { return float64(a) / float64(max(1, b)) * 100 }
	return per(w.burst, w.turns), per(w.bang, w.n), per(w.ask, w.n)
}

func moods(convs []*chat.Conv, since int64) []Mood {
	weeks := map[int64]*weekly{}
	var all weekly
	for _, c := range convs {
		for _, t := range turnsOf(c) {
			if !t.me || t.msgs[0].T < since {
				continue
			}
			k := monday(t.msgs[0].T).UnixMilli()
			w := weeks[k]
			if w == nil {
				w = &weekly{}
				weeks[k] = w
			}
			n := 0
			for _, m := range t.msgs {
				if m.Kind != chat.Text {
					continue
				}
				n++
				l := chat.RuneLen(m.Text)
				bang, ask := 0, 0
				if strings.ContainsAny(m.Text, "!！") {
					bang = 1
				}
				if strings.ContainsAny(m.Text, "?？") {
					ask = 1
				}
				for _, x := range []*weekly{w, &all} {
					x.n, x.bang, x.ask, x.lens = x.n+1, x.bang+bang, x.ask+ask, append(x.lens, l)
				}
			}
			if n > 0 && !c.OnlyMe {
				for _, x := range []*weekly{w, &all} {
					x.turns++
					if n > 1 {
						x.burst++
					}
				}
			}
		}
	}
	var counts []int
	for _, w := range weeks {
		if w.n > 0 {
			counts = append(counts, w.n)
		}
	}
	if len(counts) < 8 { // 紀錄太短，沒有「平常」可以比
		return nil
	}
	usualN := float64(max(1, quantile(counts, .5)))
	usualLen := float64(max(1, quantile(all.lens, .5)))
	burst0, bang0, ask0 := all.rates()
	type found struct {
		Mood
		score float64
	}
	var out []found
	for k, w := range weeks {
		if w.n < moodLeast {
			continue
		}
		f := found{Mood: Mood{Week: weekKey(k), From: k, N: w.n}}
		add := func(score float64, how string) { f.score, f.How = f.score+score, append(f.How, how) }
		if r := float64(w.n) / usualN; r >= 2.5 {
			add(math.Log(r), fmt.Sprintf("訊息量是平常的 %s 倍", times(r)))
		}
		burst, bang, ask := w.rates()
		mark := func(name string, now, usual float64) {
			switch r := (now + 2) / (usual + 2); {
			case r >= 2 && now-usual >= 8 && usual >= 2:
				add(math.Log(r), fmt.Sprintf("%s多 %s 倍", name, times(now/usual)))
			case r >= 2 && now-usual >= 8:
				add(math.Log(r), name+"比平常多很多")
			case r <= 0.4 && usual-now >= 8:
				add(-math.Log(r), name+"比平常少很多")
			}
		}
		mark("驚嘆號", bang, bang0)
		mark("問號", ask, ask0)
		if d := burst - burst0; math.Abs(d) >= 20 {
			add(math.Abs(d)/40, map[bool]string{true: "比平常常連發", false: "比平常少連發"}[d > 0])
		}
		if l := float64(quantile(w.lens, .5)); l >= usualLen*1.6 && l-usualLen >= 4 {
			add(math.Log(l/usualLen), fmt.Sprintf("句子變長（%.0f 字，平常 %.0f 字）", l, usualLen))
		} else if l > 0 && l <= usualLen/1.6 && usualLen-l >= 4 {
			add(math.Log(usualLen/l), fmt.Sprintf("句子變短（%.0f 字，平常 %.0f 字）", l, usualLen))
		}
		if len(f.How) >= 2 {
			out = append(out, f)
		}
	}
	slices.SortFunc(out, func(a, b found) int { return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(b.From, a.From)) })
	out = out[:min(len(out), maxMoods)]
	slices.SortFunc(out, func(a, b found) int { return cmp.Compare(b.From, a.From) })
	ms := make([]Mood, len(out))
	for i, f := range out {
		ms[i] = f.Mood
	}
	return ms
}

// times 是「幾倍」：兩倍多要看得出 2.5，三倍以上就不要小數。
func times(r float64) string {
	if r >= 3 {
		return fmt.Sprintf("%.0f", r)
	}
	return Num(math.Round(r*10) / 10)
}
