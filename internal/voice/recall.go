package voice

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"math/rand/v2"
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
	med   int // 本人回覆字數中位數，用來挑「平淡」的往來
}

// replyLen 算本人回覆的總字數（不含每則前後空白）。
func replyLen(p tone.Pair) int {
	n := 0
	for _, m := range p.Reply {
		n += chat.RuneLen(strings.TrimSpace(m))
	}
	return n
}

// Seed 用一句話的內容雜湊產生穩定的隨機種子，讓同一句重算結果一樣。
func Seed(they string) *rand.Rand {
	h := fnv.New64a()
	_, _ = h.Write([]byte(they))
	s1 := h.Sum64()
	_, _ = h.Write([]byte("|mix"))
	s2 := h.Sum64()
	return rand.New(rand.NewPCG(s1, s2))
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
	lens := make([]int, 0, len(pairs))
	for i, p := range pairs {
		bs := bits(strings.Join(p.Context[len(p.Context)-1].Msgs, " "))
		for _, b := range bs {
			x.post[b] = append(x.post[b], i)
		}
		x.size = append(x.size, len(bs))
		total += len(bs)
		lens = append(lens, replyLen(p))
	}
	x.avg = max(float64(total)/float64(max(1, len(pairs))), 1)
	if len(lens) > 0 {
		sort.Ints(lens)
		x.med = lens[len(lens)/2]
	}
	return x
}

// isPlain 判斷這段往來算不算「平淡」：本人回覆總字數落在全體中位數附近，
// 下限 max(2, med/2)、上限 max(12, med*2)，排除太短（單字敷衍）和太長（長篇說明）。
func (x *Index) isPlain(p tone.Pair) bool {
	n := replyLen(p)
	lo := max(2, x.med/2)
	hi := max(12, x.med*2)
	return n >= lo && n <= hi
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
		if x.pairs[ids[a]].T != x.pairs[ids[b]].T {
			return x.pairs[ids[a]].T > x.pairs[ids[b]].T
		}
		return x.pairs[ids[a]].ID < x.pairs[ids[b]].ID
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

// Mix 先用 Find 找 near 則相近的往來，再從同一種關係隨機挑 plain 則「平淡」往來（不重複、排除已選與太長太短）。
// 回傳把兩段接在一起的清單（相近的在前、平常的在後）。要分開加標題請用 MixSplit。
func (x *Index) Mix(they, rel string, near, plain int, r *rand.Rand) []tone.Pair {
	like, calm := x.MixSplit(they, rel, near, plain, r)
	return append(like, calm...)
}

// MixSplit 跟 Mix 相同，但分開回傳「相近的」和「平常的」兩段，讓 RecallText 可以各加標題。
//
// 「平淡」用簡單規則：本人回覆總字數在全體中位數附近（見 isPlain），排除太短或太長。
// 優先挑同一種關係（rel 為空時不限）；同關係不夠 plain 則時，再用其他關係裡平淡的往來補齊。
// r 為 nil 時用 they 的內容雜湊當隨機種子。
func (x *Index) MixSplit(they, rel string, near, plain int, r *rand.Rand) (like, calm []tone.Pair) {
	if x == nil || len(x.pairs) == 0 {
		return nil, nil
	}
	if near > 0 {
		like = x.Find(they, near)
	}
	if plain <= 0 {
		return like, nil
	}
	if r == nil {
		r = Seed(they)
	}
	seenID := make(map[string]bool, len(like)+plain)
	seenReply := make(map[string]bool, len(like)+plain)
	mark := func(p tone.Pair) {
		if p.ID != "" {
			seenID[p.ID] = true
		}
		seenReply[strings.Join(p.Reply, "|")] = true
	}
	dup := func(p tone.Pair) bool {
		return p.ID != "" && seenID[p.ID] || seenReply[strings.Join(p.Reply, "|")]
	}
	for _, p := range like {
		mark(p)
	}
	var same, other []int
	for i, p := range x.pairs {
		if dup(p) || !x.isPlain(p) {
			continue
		}
		pRel := p.Relation
		if pRel == "" {
			pRel = chat.Friend
		}
		if rel == "" || pRel == rel {
			same = append(same, i)
		} else {
			other = append(other, i)
		}
	}
	pick := func(ids []int) {
		r.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
		for _, i := range ids {
			if len(calm) >= plain {
				return
			}
			p := x.pairs[i]
			if dup(p) {
				continue
			}
			mark(p)
			calm = append(calm, p)
		}
	}
	pick(same)
	if len(calm) < plain {
		pick(other)
	}
	return like, calm
}

// RecallText 把找到的過去回覆寫成給 AI 的參考，放在這句話前面。
// near 是跟對方說法相近的往來，plain 是同關係隨機挑的平常往來，兩段分開標標題。
// 跟 package voice 其他給 AI 看的文字一樣，不隨介面語言翻譯。
func RecallText(near, plain []tone.Pair, ms []chat.Mask) string {
	if len(near) == 0 && len(plain) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("（參考：下面是你以前的對話。學語氣就好，內容不要照搬，也不要提到這段。\n")
	write := func(title string, ps []tone.Pair) {
		if len(ps) == 0 {
			return
		}
		b.WriteString(title + "\n")
		for _, p := range ps {
			fmt.Fprintf(&b, "對方：%s\n你：%s\n", chat.ApplyMasks(strings.Join(p.Context[len(p.Context)-1].Msgs, "／"), ms), chat.ApplyMasks(strings.Join(p.Reply, "／"), ms))
		}
	}
	write("相近的往來：", near)
	write("平常的往來：", plain)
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
