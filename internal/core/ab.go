package core

// 兩份檔案比哪份比較像本人，給「範例放幾個」這類問題用數字回答。
// 這裡不寫任何東西進 State：答案和分數只放在回傳值裡。

import (
	"context"
	"fmt"
	"math"
	"slices"

	"dixi/internal/tone"
	"dixi/internal/voice"
)

// PromptShowing 是指定範例數時要送給 AI 的內容；n 是 0 時跟 Prompt 一樣。
func (s *State) PromptShowing(n int) string {
	b := s.Brief()
	b.Show = n
	return voice.SkillPrompt(b)
}

// WriteShowing 跟 Write 一樣，只是請 AI 放大約 n 個範例。
func (c *Core) WriteShowing(ctx context.Context, s *State, n int, partial func(int)) (string, error) {
	if s.Result == nil || len(s.Examples()) < MinExamples {
		return "", fmt.Errorf("留下的對話太少，至少要 %d 段才學得出來。", MinExamples)
	}
	return c.write(ctx, s, s.PromptShowing(n), partial)
}

// abClose 以下的差距當作一樣：差距的數字只到小數一位。
const abClose = 0.3

// ABItem 是一個項目各輪的平均。
type ABItem struct {
	Name    string  `json:"name"`
	Me      float64 `json:"me"`
	A       float64 `json:"a"`
	B       float64 `json:"b"`
	Percent bool    `json:"percent"`
}

// ABResult 是兩份檔案比出來的結果。A、B 是每一輪的總差距，越小越像。
type ABResult struct {
	Questions int       `json:"questions"`
	Answered  []int     `json:"answered"` // 每一輪兩份都答到的題數
	A         []float64 `json:"a"`
	B         []float64 `json:"b"`
	AvgA      float64   `json:"avgA"`
	AvgB      float64   `json:"avgB"`
	Items     []ABItem  `json:"items"`
	Verdict   string    `json:"verdict"`
}

// gaps 用考試那一套算差距，之後多量的項目會自動算進來。
func (s *State) gaps(ans map[string][]string) []tone.Gap { return s.gapsOf(ans) }

// AB 讓兩份檔案回答同一批考題，一輪 a、b、a、b 交錯，跑 rounds 輪。
// 每一輪只比兩份都答到的題目，免得一份少答幾題就佔便宜。
func (c *Core) AB(ctx context.Context, s *State, a, b string, rounds int, progress func(round int, which string)) (ABResult, error) {
	r := ABResult{Questions: len(s.Questions())}
	var items []ABItem
	at := map[string]int{}
	for round := 1; round <= rounds; round++ {
		var ans [2]map[string][]string
		for i, skill := range []string{a, b} {
			which := [2]string{"A", "B"}[i]
			if progress != nil {
				progress(round, which)
			}
			got, err := c.Answer(ctx, s, skill)
			if err != nil {
				return r, fmt.Errorf("第 %d 輪 %s 沒考完：%w", round, which, err)
			}
			ans[i] = got
		}
		for id := range ans[0] {
			if len(ans[1][id]) == 0 {
				delete(ans[0], id)
			}
		}
		for id := range ans[1] {
			if len(ans[0][id]) == 0 {
				delete(ans[1], id)
			}
		}
		if len(ans[0]) == 0 {
			return r, fmt.Errorf("第 %d 輪兩份沒有答到同樣的題目，請再試一次。", round)
		}
		r.Answered = append(r.Answered, len(ans[0]))
		me := map[string]float64{}
		for i := range ans {
			gs := s.gaps(ans[i])
			if i == 0 {
				r.A = append(r.A, tone.Distance(gs))
			} else {
				r.B = append(r.B, tone.Distance(gs))
			}
			for _, g := range gs {
				k, ok := at[g.ID]
				if !ok {
					k = len(items)
					at[g.ID] = k
					items = append(items, ABItem{Name: g.Name, Percent: g.Percent})
				}
				me[g.ID] = g.Me // 兩份考的是同一批題目，本人的數字一樣
				if i == 0 {
					items[k].A += g.AI
				} else {
					items[k].B += g.AI
				}
			}
		}
		for name, v := range me {
			items[at[name]].Me += v
		}
	}
	// 某一輪沒列出來的項目，是本人和 AI 那一輪都沒有，當 0 算
	for i := range items {
		x := &items[i]
		x.Me, x.A, x.B = tenth(x.Me/float64(rounds)), tenth(x.A/float64(rounds)), tenth(x.B/float64(rounds))
	}
	r.Items, r.AvgA, r.AvgB = items, tenth(mean(r.A)), tenth(mean(r.B))
	r.Verdict = Verdict(r.A, r.B)
	return r, nil
}

func mean(v []float64) (sum float64) {
	for _, x := range v {
		sum += x
	}
	return sum / float64(max(1, len(v)))
}

func tenth(v float64) float64 { return math.Round(v*10) / 10 }

// Verdict 用一句話說哪份比較像。兩份差不多，或同一份各輪的起伏比兩份的差距還大，就是看不出差別。
func Verdict(a, b []float64) string {
	if len(a) == 0 || len(a) != len(b) {
		return "看不出差別"
	}
	ma, mb := mean(a), mean(b)
	diff := math.Abs(ma - mb)
	swing := max(slices.Max(a)-slices.Min(a), slices.Max(b)-slices.Min(b))
	switch {
	case diff < abClose-1e-9:
		return fmt.Sprintf("看不出差別（差距 %.1f 對 %.1f，兩份差不多）", ma, mb)
	case swing > diff+1e-9:
		return fmt.Sprintf("看不出差別（差距 %.1f 對 %.1f，但同一份每輪就差到 %.1f）", ma, mb, swing)
	}
	win, x, y, wins, losses := "A", ma, mb, a, b
	if mb < ma {
		win, x, y, wins, losses = "B", mb, ma, b, a
	}
	n := 0
	for i := range wins {
		if wins[i] < losses[i] {
			n++
		}
	}
	how := fmt.Sprintf("%d 輪裡有 %d 輪是 %s 比較小", len(wins), n, win)
	switch {
	case len(wins) == 1:
		how = "只考了一輪，不知道起伏多大，建議多考幾輪"
	case n == len(wins):
		how = "每一輪都是 " + win + " 比較小"
	}
	return fmt.Sprintf("%s 比較像（差距 %.1f 對 %.1f），%s", win, x, y, how)
}
