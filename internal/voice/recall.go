package voice

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"slices"
	"sort"
	"strings"

	"dixi/internal/chat"
	"dixi/internal/tone"
)

// Index 找「對方說了類似的話時，你以前怎麼回」。用字詞片段比對，全部在本機算。
type Index struct {
	pairs []tone.Pair
	post  map[string][]int
	size  []int
	avg   float64
}

// bits 把一句話拆成中文兩字片段和英文單字。
func bits(s string) []string {
	var out []string
	for _, h := range tone.PhraseRun.FindAllString(s, -1) {
		r := []rune(h)
		for i := range r {
			if i+2 <= len(r) {
				out = append(out, string(r[i:i+2]))
			}
		}
		if len(r) == 1 {
			out = append(out, h)
		}
	}
	for _, w := range chat.LatinRE.FindAllString(s, -1) {
		out = append(out, strings.ToLower(w))
	}
	return out
}

// NewIndex 只能放給 AI 學的那一邊，不能放考題。
func NewIndex(pairs []tone.Pair) *Index {
	x := &Index{pairs: pairs, post: map[string][]int{}}
	total := 0
	for i, p := range pairs {
		bs := bits(strings.Join(p.Context[len(p.Context)-1].Msgs, " "))
		for _, b := range bs {
			x.post[b] = append(x.post[b], i)
		}
		x.size = append(x.size, len(bs))
		total += len(bs)
	}
	x.avg = max(float64(total)/float64(max(1, len(pairs))), 1)
	return x
}

// Find 回傳最像的 n 段（BM25）。沒有真的像的就不硬湊。
func (x *Index) Find(they string, n int) []tone.Pair {
	score, hits := map[int]float64{}, map[int]int{}
	asked := map[string]bool{}
	for _, b := range bits(they) {
		if asked[b] {
			continue
		}
		asked[b] = true
		tf := map[int]int{}
		for _, i := range x.post[b] {
			tf[i]++
		}
		idf := math.Log(1 + (float64(len(x.pairs))-float64(len(tf))+0.5)/(float64(len(tf))+0.5))
		for i, f := range tf {
			score[i] += idf * float64(f) * 2.2 / (float64(f) + 1.2*(0.25+0.75*float64(x.size[i])/x.avg))
			hits[i]++
		}
	}
	var ids []int
	for i := range score {
		if hits[i]*4 >= len(asked) { // 至少四分之一對得上
			ids = append(ids, i)
		}
	}
	sort.Slice(ids, func(a, b int) bool {
		if score[ids[a]] != score[ids[b]] {
			return score[ids[a]] > score[ids[b]]
		}
		return x.pairs[ids[a]].T > x.pairs[ids[b]].T
	})
	var out []tone.Pair
	seen := map[string]bool{}
	for _, i := range ids {
		if k := strings.Join(x.pairs[i].Reply, "|"); !seen[k] {
			seen[k] = true
			if out = append(out, x.pairs[i]); len(out) == n {
				break
			}
		}
	}
	return out
}

// RecallText 把找到的過去回覆寫成給 AI 的參考，放在這句話前面。
func RecallText(ps []tone.Pair, ms []chat.Mask) string {
	if len(ps) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("（參考：你以前遇到類似的話是這樣回的。學語氣就好，內容不要照搬，也不要提到這段。\n")
	for _, p := range ps {
		fmt.Fprintf(&b, "對方：%s\n你：%s\n", chat.ApplyMasks(strings.Join(p.Context[len(p.Context)-1].Msgs, "／"), ms), chat.ApplyMasks(strings.Join(p.Reply, "／"), ms))
	}
	b.WriteString("）\n")
	return b.String()
}

// Search 用字找對話，對象、上文、回覆都找，新的在前面。
func Search(pairs []tone.Pair, q string, n int) []tone.Pair {
	q = strings.ToLower(strings.TrimSpace(q))
	var out []tone.Pair
	for _, p := range pairs {
		all := p.Partner + "\n" + strings.Join(p.Reply, "\n")
		for _, t := range p.Context {
			all += "\n" + strings.Join(t.Msgs, "\n")
		}
		if strings.Contains(strings.ToLower(all), q) {
			out = append(out, p)
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].T > out[b].T })
	return out[:min(len(out), n)]
}

type chatMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// WriteTraining 把對話寫成微調用的格式，一行一筆。只有前文和你的回覆，沒有名字和時間。
func WriteTraining(w io.Writer, pairs []tone.Pair, ms []chat.Mask) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	for _, p := range pairs {
		who := chat.RelationWho(p.Relation)
		if who == "" {
			who = "朋友"
		}
		where := "你在用手機跟" + who + "聊天。"
		if p.Room {
			where = "你在用手機跟一群" + who + "在群組裡聊天，甲、乙、丙是不同的人。"
		}
		msgs := []chatMsg{{"system", where + "照你平常的語氣回，一行一則。"}}
		add := func(role string, lines []string) {
			text := chat.ApplyMasks(strings.Join(lines, "\n"), ms)
			if last := &msgs[len(msgs)-1]; last.Role == role {
				last.Content += "\n" + text
			} else if role == "user" || len(msgs) > 1 { // 要從對方的話開始
				msgs = append(msgs, chatMsg{role, text})
			}
		}
		tag := tags(p.Context)
		for _, t := range p.Context {
			if t.Who != "" {
				t.Msgs = slices.Clone(t.Msgs)
				for i, m := range t.Msgs {
					t.Msgs[i] = tag(t) + "：" + m
				}
			}
			add(map[bool]string{true: "assistant", false: "user"}[t.Me], t.Msgs)
		}
		add("assistant", p.Reply)
		if err := enc.Encode(map[string]any{"messages": msgs}); err != nil {
			return err
		}
	}
	return nil
}
