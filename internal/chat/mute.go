package chat

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
)

// Line 是完整對話裡的一則，只在本機顯示，不會送出去。
type Line struct {
	Me   bool   `json:"me"`
	T    int64  `json:"t"`
	Who  string `json:"who,omitempty"` // 很多人一起聊時才有
	Text string `json:"text"`
	Hit  bool   `json:"hit,omitempty"` // 屬於會送出的那一段
}

// Rule 是使用者自己加的：有這段字的訊息都不算。Whole 是整則一樣才算符合。
type Rule struct {
	Text  string `json:"text"`
	Whole bool   `json:"whole,omitempty"`
}

// Mute 是哪些訊息不算講話。每個人的自動回覆都不一樣，所以認錯和漏掉的都能自己改。
type Mute struct {
	Rules []Rule   `json:"rules,omitempty"`
	Keep  []string `json:"keep,omitempty"` // 自動認出來，但使用者說要算的（Muted.ID）
}

// Muted 是一種不算講話的訊息。
type Muted struct {
	ID      string
	Why     string // 為什麼認得出來，使用者自己加的是空的
	Text    string
	N, Mine int
	Rule    *Rule
	Kept    bool // 使用者說這種要算
}

// flat 是比對用的樣子：不管大小寫、空白和換行。
func flat(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, s)
}

// matcher 把規則先整理好，一次比很多則。回傳符合第幾條，沒有就是 -1。空的規則不會符合任何訊息。
func matcher(rules []Rule) func(string) int {
	keys := make([]string, len(rules))
	for i, r := range rules {
		keys[i] = flat(r.Text)
	}
	if !slices.ContainsFunc(keys, func(k string) bool { return k != "" }) {
		return func(string) int { return -1 }
	}
	return func(s string) int {
		s = flat(s)
		for i, k := range keys {
			if k != "" && (s == k || !rules[i].Whole && strings.Contains(s, k)) {
				return i
			}
		}
		return -1
	}
}

// Same 是兩條規則會不會去掉一樣的東西。
func (r Rule) Same(o Rule) bool { return r.Whole == o.Whole && flat(r.Text) == flat(o.Text) }

// Match 是一條規則會多去掉哪些訊息。
type Match struct {
	N, Mine int
	Samples []Line // 幾種不一樣的寫法，新的在前面
}

func (lib *Library) Match(r Rule) (out Match) {
	is, seen := matcher([]Rule{r}), map[string]Line{}
	for _, c := range lib.Convs {
		for _, m := range c.Msgs {
			if m.Kind != Text || is(m.Text) < 0 {
				continue
			}
			out.N++
			if m.Me {
				out.Mine++
			}
			if x := seen[m.Text]; m.T > x.T {
				seen[m.Text] = Line{Me: m.Me, T: m.T, Who: m.Who, Text: m.Text}
			}
		}
	}
	for _, l := range seen {
		out.Samples = append(out.Samples, l)
	}
	slices.SortFunc(out.Samples, func(a, b Line) int { return cmp.Or(cmp.Compare(b.T, a.T), cmp.Compare(a.Text, b.Text)) })
	out.Samples = out.Samples[:min(len(out.Samples), 4)]
	return out
}

// Repeats 找出你一字不差傳過很多次的句子，可能是沒認出來的自動回覆。keep 是問過、說不是的。
func (lib *Library) Repeats(keep []string) []Muted {
	const times, most = 3, 6
	type found struct {
		Muted
		fast int
	}
	at := map[string]*found{}
	for _, c := range lib.Convs {
		if c.Source == DiscordSource {
			continue
		}
		for i, m := range c.Msgs {
			if !m.Me || m.Kind != Text || !wordy(m.Text, 16, 6) {
				continue
			}
			k := template(c, m.Text)
			if !wordy(k, 16, 6) {
				continue
			}
			x := at[k]
			if x == nil {
				x = &found{Muted: Muted{ID: Hash("|" + k), Text: Gist(c, m.Text)}}
				at[k] = x
			}
			x.N++
			if i > 0 && !c.Coarse() && c.Msgs[i-1].Who != m.Who && m.T-c.Msgs[i-1].T <= autoGap {
				x.fast++
			}
		}
	}
	var fs []*found
	for _, x := range at {
		if x.Mine = x.N; x.N >= times && !slices.Contains(keep, x.ID) {
			fs = append(fs, x)
		}
	}
	slices.SortFunc(fs, func(a, b *found) int {
		return cmp.Or(cmp.Compare(b.fast, a.fast), cmp.Compare(b.N, a.N), cmp.Compare(a.Text, b.Text))
	})
	var out []Muted
	for _, x := range fs[:min(len(fs), most)] {
		out = append(out, x.Muted)
	}
	return out
}

// Gist 是一則訊息裡每次都一樣的那一段：去掉第一行的帳號，再從對方的名字切開，留最長的。
func Gist(c *Conv, s string) string {
	if _, rest, ok := strings.Cut(s, "\n"); ok && long(rest) {
		s = rest
	}
	parts := []string{s}
	for _, n := range append([]string{c.Title}, c.People...) {
		if RuneLen(n) < 2 {
			continue
		}
		var next []string
		for _, p := range parts {
			next = append(next, strings.Split(p, n)...)
		}
		parts = next
	}
	best := slices.MaxFunc(parts, func(a, b string) int { return cmp.Compare(len(strings.TrimSpace(a)), len(strings.TrimSpace(b))) })
	if best = strings.TrimSpace(best); best == "" {
		return strings.TrimSpace(s)
	}
	return best
}
