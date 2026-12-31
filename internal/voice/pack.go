package voice

import (
	"bufio"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"unicode"

	"dixi/internal/chat"
	"dixi/internal/tone"
)

// PackTurn 是 data/exchanges.jsonl 裡的一輪對話，不含真實姓名。
type PackTurn struct {
	Me   bool     `json:"me"`
	Who  string   `json:"who,omitempty"`
	Msgs []string `json:"msgs"`
}

// PackExchange 是匯出資料夾 data/exchanges.jsonl 裡的一筆學習用往來。
// 保留對方原句、本人回覆、關係和時間；不放對方姓名、編號、平台和頻道。
type PackExchange struct {
	ID       string     `json:"id"`
	Relation string     `json:"relation,omitempty"`
	Room     bool       `json:"room,omitempty"`
	T        int64      `json:"t"`
	They     []string   `json:"they"`
	Reply    []string   `json:"reply"`
	Context  []PackTurn `json:"context,omitempty"`
}

// PackStyle 是 data/style.json 的內容：兩端判定、避開詞和收尾要用的標點基準。
type PackStyle struct {
	Lang   string           `json:"lang"`
	Mine   int              `json:"mine"`
	People int              `json:"people"`
	Ends   []tone.HabitStat `json:"ends,omitempty"`
	Avoid  []string         `json:"avoid,omitempty"`
	Style  *tone.Style      `json:"style,omitempty"`
}

// WritePackExchanges 把學習用往來寫成 JSONL，文字全部套用遮字，群組發言者只留甲、乙、丙代號。
func WritePackExchanges(w io.Writer, pairs []tone.Pair, ms []chat.Mask) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	for _, p := range pairs {
		if len(p.Context) == 0 || len(p.Reply) == 0 {
			continue
		}
		tag := tags(p.Context)
		ctx := make([]PackTurn, 0, len(p.Context))
		for _, t := range p.Context {
			msgs := make([]string, len(t.Msgs))
			for i, m := range t.Msgs {
				msgs[i] = chat.ApplyMasks(m, ms)
			}
			who := ""
			if !t.Me && t.Who != "" {
				who = tag(t)
			}
			ctx = append(ctx, PackTurn{Me: t.Me, Who: who, Msgs: msgs})
		}
		last := ctx[len(ctx)-1]
		they := slices.Clone(last.Msgs)
		reply := make([]string, len(p.Reply))
		for i, m := range p.Reply {
			reply[i] = chat.ApplyMasks(m, ms)
		}
		ex := PackExchange{
			ID:       p.ID,
			Relation: p.Relation,
			Room:     p.Room,
			T:        p.T,
			They:     they,
			Reply:    reply,
			Context:  ctx,
		}
		if err := enc.Encode(ex); err != nil {
			return err
		}
	}
	return nil
}

// LoadPackExchanges 讀取 data/exchanges.jsonl，轉回給 voice.NewIndex 和檢查照抄用的 tone.Pair。
func LoadPackExchanges(path string) ([]tone.Pair, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	var out []tone.Pair
	lineNo := 0
	for sc.Scan() {
		lineNo++
		raw := strings.TrimSpace(sc.Text())
		if raw == "" {
			continue
		}
		var ex PackExchange
		if err := json.Unmarshal([]byte(raw), &ex); err != nil {
			return nil, fmt.Errorf("讀不懂第 %d 行：%w", lineNo, err)
		}
		ctx := make([]tone.Turn, 0, len(ex.Context))
		for _, t := range ex.Context {
			ctx = append(ctx, tone.Turn{Me: t.Me, Who: t.Who, Msgs: t.Msgs})
		}
		if len(ctx) == 0 && len(ex.They) > 0 {
			ctx = []tone.Turn{{Me: false, Msgs: ex.They}}
		}
		if len(ctx) == 0 || len(ex.Reply) == 0 {
			continue
		}
		out = append(out, tone.Pair{
			ID:       ex.ID,
			Relation: ex.Relation,
			Room:     ex.Room,
			T:        ex.T,
			Context:  ctx,
			Reply:    ex.Reply,
		})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// LoadPackStyle 讀取 data/style.json。
func LoadPackStyle(path string) (PackStyle, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return PackStyle{}, err
	}
	var st PackStyle
	if err := json.Unmarshal(b, &st); err != nil {
		return PackStyle{}, fmt.Errorf("讀不懂 style.json：%w", err)
	}
	return st, nil
}

// LoadPackShape 讀取 data/shape.json。
func LoadPackShape(path string) (tone.Shape, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return tone.Shape{}, err
	}
	var sh tone.Shape
	if err := json.Unmarshal(b, &sh); err != nil {
		return tone.Shape{}, fmt.Errorf("讀不懂 shape.json：%w", err)
	}
	return sh, nil
}

// OverlapHit 記錄一處跟學習原話連續重疊太高的回覆。
type OverlapHit struct {
	Reply    string `json:"reply"`
	Original string `json:"original"`
	Runes    int    `json:"runes"` // 連續重疊的字數
}

// CheckResult 是 dixi-voice check 的檢查結果。
type CheckResult struct {
	Lines    int          `json:"lines"`
	Chars    int          `json:"chars"`
	Cap      tone.Cap     `json:"cap"`
	OverLine bool         `json:"overLine,omitempty"`
	OverChar bool         `json:"overChar,omitempty"`
	Overlaps []OverlapHit `json:"overlaps,omitempty"`
	Warnings []string     `json:"warnings,omitempty"`
}

// OK 回報有沒有全部過關。
func (r CheckResult) OK() bool {
	return !r.OverLine && !r.OverChar && len(r.Overlaps) == 0
}

// SplitReplyLines 把文字切成非空白的回覆則數。
func SplitReplyLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var out []string
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// CheckReply 檢查回覆有沒有超過上限，或照抄某一則學習原話。
func CheckReply(text string, cap tone.Cap, pairs []tone.Pair) CheckResult {
	lines := SplitReplyLines(text)
	chars := 0
	for _, l := range lines {
		chars += chat.RuneLen(l)
	}
	res := CheckResult{
		Lines: len(lines),
		Chars: chars,
		Cap:   cap,
	}
	if cap.Lines > 0 && len(lines) > cap.Lines {
		res.OverLine = true
		res.Warnings = append(res.Warnings, fmt.Sprintf("則數超過上限：現在 %d 則，這次最多 %d 則", len(lines), cap.Lines))
	}
	if cap.Chars > 0 && chars > cap.Chars {
		res.OverChar = true
		res.Warnings = append(res.Warnings, fmt.Sprintf("字數超過上限：現在 %d 個字，這次最多 %d 個字", chars, cap.Chars))
	}
	if len(pairs) > 0 && len(lines) > 0 {
		res.Overlaps = CheckOverlap(lines, pairs)
		for _, h := range res.Overlaps {
			res.Warnings = append(res.Warnings, fmt.Sprintf("跟以前的原話連續重疊 %d 個字，可能照抄了：「%s」／原話：「%s」", h.Runes, trimShow(h.Reply, 40), trimShow(h.Original, 40)))
		}
	}
	return res
}

func trimShow(s string, maxRunes int) string {
	rs := []rune(s)
	if len(rs) <= maxRunes {
		return s
	}
	return string(rs[:maxRunes]) + "…"
}

const (
	overlapMinOrig = 6 // 太短的常用回覆（例如「好的」「不知道」）不抓
	overlapHard    = 8 // 連續重疊 8 個字以上就提醒
)

// CheckOverlap 檢查 AI 回覆裡有沒有跟學習原話連續重疊很高的句子。
func CheckOverlap(replyLines []string, pairs []tone.Pair) []OverlapHit {
	type cand struct {
		raw  string
		norm []rune
	}
	var aiCands []cand
	addAI := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		n := normRunes(s)
		if len(n) >= overlapMinOrig && !allSameRune(n) {
			aiCands = append(aiCands, cand{raw: s, norm: n})
		}
	}
	for _, l := range replyLines {
		addAI(l)
	}
	if len(replyLines) > 1 {
		addAI(strings.Join(replyLines, ""))
	}
	if len(aiCands) == 0 {
		return nil
	}

	seenOrig := map[string]bool{}
	seenReply := map[string]bool{}
	var hits []OverlapHit

	check := func(origRaw string, origNorm []rune) {
		if len(origNorm) < overlapMinOrig || allSameRune(origNorm) {
			return
		}
		key := string(origNorm)
		if seenOrig[key] {
			return
		}
		seenOrig[key] = true
		for _, a := range aiCands {
			if seenReply[a.raw] {
				continue
			}
			lcs := longestCommonSubstr(a.norm, origNorm)
			if lcs < overlapMinOrig {
				continue
			}
			if allSameRune(commonSubstr(a.norm, origNorm, lcs)) {
				continue
			}
			shorter := min(len(a.norm), len(origNorm))
			if lcs >= overlapHard || lcs*10 >= shorter*7 {
				seenReply[a.raw] = true
				hits = append(hits, OverlapHit{
					Reply:    a.raw,
					Original: origRaw,
					Runes:    lcs,
				})
			}
		}
	}

	for _, p := range pairs {
		for _, m := range p.Reply {
			check(m, normRunes(m))
		}
		if len(p.Reply) > 1 {
			joined := strings.Join(p.Reply, "／")
			check(joined, normRunes(strings.Join(p.Reply, "")))
		}
	}

	slices.SortStableFunc(hits, func(a, b OverlapHit) int {
		return cmp.Or(cmp.Compare(b.Runes, a.Runes), cmp.Compare(a.Reply, b.Reply))
	})
	if len(hits) > 5 {
		hits = hits[:5]
	}
	return hits
}

func normRunes(s string) []rune {
	s = strings.ToLower(chat.NoCodes(s))
	var out []rune
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			continue
		}
		out = append(out, r)
	}
	return out
}

func allSameRune(rs []rune) bool {
	if len(rs) <= 1 {
		return true
	}
	for _, r := range rs[1:] {
		if r != rs[0] {
			return false
		}
	}
	return true
}

func longestCommonSubstr(a, b []rune) int {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	prev := make([]int, len(b)+1)
	curr := make([]int, len(b)+1)
	best := 0
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			if a[i-1] == b[j-1] {
				curr[j] = prev[j-1] + 1
				if curr[j] > best {
					best = curr[j]
				}
			} else {
				curr[j] = 0
			}
		}
		prev, curr = curr, prev
		clear(curr)
	}
	return best
}

func commonSubstr(a, b []rune, want int) []rune {
	if want <= 0 {
		return nil
	}
	prev := make([]int, len(b)+1)
	curr := make([]int, len(b)+1)
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			if a[i-1] == b[j-1] {
				curr[j] = prev[j-1] + 1
				if curr[j] == want {
					return a[i-want : i]
				}
			} else {
				curr[j] = 0
			}
		}
		prev, curr = curr, prev
		clear(curr)
	}
	return nil
}

// ReadPackMissingCheck 是一個小工具，用來判斷檔案是不是單純不存在。
func IsNotExist(err error) bool {
	return errors.Is(err, os.ErrNotExist)
}
