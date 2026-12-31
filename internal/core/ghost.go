package core

import (
	"context"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"dixi/internal/ai"
	"dixi/internal/tone"
	"dixi/internal/voice"
)

// 代筆：不夠具體先問 → 寫初稿 → 程式找 AI 味 → 只改抓到的句子 → 再找一次。

// Job 是要寫的一件事：發在哪裡、先前的往來、這次說的話。
type Job struct {
	Place   tone.Place
	History []voice.GhostMsg
	Msg     voice.GhostMsg
}

// Pen 是用這個人的語氣代筆要的東西。
// 「講一件事的段落」只有在做成品時送過（檔案裡有「寫文章時」）才拿來用，不會多送使用者沒答應過的對話。
func (s *State) Pen(p tone.Place) voice.Pen {
	w := s.Writing()
	pen := voice.Pen{Skill: s.Skill, Place: p, Style: &w.Style, Masks: s.Masks, Lang: s.WritingLang()}
	if voice.HasWriting(s.Skill) {
		pen.Tellings = w.Tellings
	}
	return pen
}

// look 是檢查這篇時要比的東西。
func (s *State) look(j Job) tone.Look {
	w := s.Writing()
	var given strings.Builder
	for _, m := range append(slices.Clone(j.History), j.Msg) {
		if !m.AI {
			given.WriteString(voice.GhostMessage(m, s.Masks) + "\n")
		}
	}
	return tone.Look{Style: &w.Style, Place: j.Place, Given: given.String(), Lang: s.WritingLang()}
}

// Sniff 找一篇文章裡的 AI 味，只在本機數。
func (s *State) Sniff(text string, j Job) []tone.Smell { return tone.Sniff(text, s.look(j)) }

// AskFirst 問兩三個只有本人知道的細節。AI 沒回好就用現成的問題，不讓人卡在這裡。
func (c *Core) AskFirst(ctx context.Context, s *State, j Job) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	set := c.Settings()
	out, err := ai.Once(ctx, set.Provider(), set.ChatterModel(), voice.AskPrompt(j.Msg, j.Place, s.Masks, s.WritingLang()), nil)
	if err != nil {
		return nil, err
	}
	return voice.ParseAsk(out, j.Place, s.WritingLang()), nil
}

// Opening 是代筆第一次送的全部內容。recall 是找到的以前的回覆，沒有就空的。
func (s *State) Opening(j Job, recall string) string {
	return voice.GhostPrompt(s.Pen(j.Place), j.History, recall+voice.GhostMessage(j.Msg, s.Masks))
}

// PolishRounds 是抓到 AI 味最多改幾輪。
const PolishRounds = 2

// polishFrom 以上才請 AI 改；只有一個可有可無的詞就不動。
const polishFrom = 2

// Polish 檢查初稿，把抓到的句子交給 AI 改。改的時候出錯就留著手上最好的那一版，文章不會不見。
// step 會收到現在要改幾處。
func (c *Core) Polish(ctx context.Context, s *State, first string, j Job, step func(n int)) (d voice.Draft, err error) {
	k := s.look(j)
	avoid := s.AvoidWords()
	defer func() {
		if next := voice.Tidy(d.Text, k.Style, avoid, k.Lang, false); next != d.Text {
			d.Text = next
			d.Left = tone.Sniff(d.Text, k)
		}
	}()
	first = strings.TrimSpace(first)
	d = voice.Draft{First: first, Found: tone.Sniff(first, k)}
	d.Text, d.Marks = tone.FixMarks(first, k.Style, k.Lang)
	d.Left = tone.Sniff(d.Text, k)
	set := c.Settings()
	for d.Rounds < PolishRounds && tone.Smelly(d.Left) >= polishFrom {
		ts := voice.Targets(d.Text, d.Left)
		if step != nil {
			step(len(ts))
		}
		out, callErr := ai.Once(ctx, set.Provider(), set.WriterModel(), voice.FixPrompt(s.Pen(j.Place), d.Text, ts), nil)
		if callErr != nil {
			return d, callErr
		}
		d.Rounds++
		text, done := voice.ApplyFixes(d.Text, ts, voice.ParseFixes(out, len(ts)), k)
		if len(done) == 0 {
			break
		}
		text, _ = tone.FixMarks(text, k.Style, k.Lang)
		d.Text, d.Left, d.Changes = text, tone.Sniff(text, k), append(d.Changes, done...)
	}
	return d, nil
}

// Draft 寫一份初稿，不檢查。
func (c *Core) Draft(ctx context.Context, s *State, j Job) (string, error) {
	set := c.Settings()
	recall := ""
	if set.Recall {
		if near, plain, err := c.Recall(s, j.Msg.Text, "", 5, 10); err == nil { // 找不到參考就照常寫
			recall = voice.GhostRecallText(near, plain, s.Masks)
		}
	}
	return ai.Once(ctx, set.Provider(), set.WriterModel(), s.Opening(j, recall), nil)
}

// Ghost 從頭寫完一篇，給不用逐字看的地方用（指令版、盲測）。
func (c *Core) Ghost(ctx context.Context, s *State, j Job, step func(n int)) (voice.Draft, error) {
	out, err := c.Draft(ctx, s, j)
	if err != nil {
		return voice.Draft{}, err
	}
	d, err := c.Polish(ctx, s, out, j, step)
	if err != nil && ctx.Err() == nil {
		err = nil // 初稿寫好了，只是沒改成
	}
	return d, err
}

// ---------- 盲測 ----------

// 盲測選了哪一篇。
const (
	PickDixi  = "dixi"
	PickPlain = "plain"
	PickSame  = "same" // 分不出來
)

// Trial 是盲測的一次結果。只留數字，文章不存。
type Trial struct {
	T     int64  `json:"t"`
	Place string `json:"place"`
	Pick  string `json:"pick"`
	Dixi  int    `json:"dixi"` // 兩篇各抓到幾處 AI 味
	Plain int    `json:"plain"`
}

// Match 是一次盲測要比的兩篇。
type Match struct {
	Dixi        voice.Draft
	Plain       string
	PlainSmells []tone.Smell
	Left        bool // Dixi 那篇放左邊
}

// Trial 同一個題目和素材寫兩篇：一篇走代筆，一篇請一般 AI 直接寫。兩篇同時寫。
func (c *Core) Trial(ctx context.Context, s *State, j Job) (*Match, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type got struct {
		text string
		err  error
	}
	plain := make(chan got, 1)
	go func() {
		set := c.Settings()
		out, err := ai.Once(ctx, set.Provider(), set.WriterModel(), voice.PlainPrompt(j.History, j.Msg, j.Place, s.Masks, s.WritingLang()), nil)
		plain <- got{strings.TrimSpace(out), err}
	}()
	d, err := c.Ghost(ctx, s, j, nil)
	if err != nil {
		return nil, err
	}
	p := <-plain
	if p.err != nil {
		return nil, p.err
	}
	return &Match{Dixi: d, Plain: p.text, PlainSmells: s.Sniff(p.text, j), Left: rand.IntN(2) == 0}, nil
}

const keepTrials = 200

// Judge 記下選了哪一篇。
func (s *State) Judge(m *Match, place, pick string) {
	s.Trials = append(slices.Clone(s.Trials), Trial{T: time.Now().UnixMilli(), Place: place, Pick: pick, Dixi: len(voice.Targets(m.Dixi.Text, m.Dixi.Left)), Plain: len(voice.Targets(m.Plain, m.PlainSmells))})
	s.Trials = s.Trials[max(0, len(s.Trials)-keepTrials):]
}

// Score 是到目前為止各選了幾次。
func (s *State) Score() (dixi, plain, same int) {
	for _, t := range s.Trials {
		switch t.Pick {
		case PickDixi:
			dixi++
		case PickPlain:
			plain++
		default:
			same++
		}
	}
	return dixi, plain, same
}
