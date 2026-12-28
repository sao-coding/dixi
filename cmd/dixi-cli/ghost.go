package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"dixi/internal/core"
	"dixi/internal/lang"
	"dixi/internal/tone"
	"dixi/internal/voice"
	"dixi/internal/webpage"
)

// job 收好要寫的東西：讀附檔和網頁、確認送出、素材太少先問。ghost 和 trial 共用。
func (c *cli) job() (*core.State, core.Job, error) {
	var j core.Job
	s, err := c.state() // 只幫自己代筆
	if err != nil {
		return nil, j, err
	}
	if s.Skill == "" {
		return nil, j, errors.New("還沒做出語氣檔案。先執行 dixi-cli skill")
	}
	j.Place = tone.PlaceOf(tone.OtherPlace)
	if c.place != "" {
		i := slices.IndexFunc(tone.Places, func(p tone.Place) bool { return p.ID == c.place || p.Name == c.place })
		if i < 0 {
			var ids []string
			for _, p := range tone.Places {
				ids = append(ids, p.ID)
			}
			return nil, j, fmt.Errorf("--place 只能是 %s", strings.Join(ids, "、"))
		}
		j.Place = tone.Places[i]
	}
	m := voice.GhostMsg{Text: c.args[0]}
	if c.file != "" {
		f, err := voice.ReadTextFile(c.file)
		if err != nil {
			return nil, j, err
		}
		m.Files = []voice.Attach{f}
	}
	for _, u := range webpage.Find(m.Text) {
		p := webpage.Read(c.ctx, u)
		if p.Why != "" {
			c.note("讀不到 %s：%s。可以把內容用 --file 附上", u, p.Why)
		} else {
			c.note("讀到了 %s（%s）", u, voice.SizeName(p.Size))
		}
		m.Files = append(m.Files, p)
	}
	j.Msg = m
	set := c.Settings()
	if !c.yes {
		what := "你打的這段話和語氣檔案"
		if slices.ContainsFunc(m.Files, func(a voice.Attach) bool { return a.Why == "" }) {
			what = "你打的這段話、附檔和網頁的內容，以及語氣檔案"
		}
		if n := len(s.Pen(j.Place).Tellings); n > 0 {
			what += fmt.Sprintf("，再加 %d 段你自己講一件事的話", n)
		}
		if set.Recall {
			what += "，再加幾則你以前的訊息"
		}
		c.note("會把%s經過 %s 送給 AI（%s）。你設的遮字會先遮掉。", what, set.Provider().Name(), set.WriterModel())
		if err := c.ask("送出？"); err != nil {
			return nil, j, err
		}
	}
	if c.yes || c.noAsk || !voice.Thin(m, j.Place, s.WritingLang()) {
		return s, j, nil
	}
	qs, err := c.AskFirst(c.ctx, s, j)
	if err != nil {
		return nil, j, fmt.Errorf("沒有問成：%w", err)
	}
	c.note("寫之前先問你，想到什麼打什麼。直接按 Enter 就是跳過")
	var said []string
	for i, q := range qs {
		fmt.Fprintf(c.log, "%d. %s\n> ", i+1, q)
		if a := c.line(); a != "" {
			said = append(said, fmt.Sprintf("%d. %s", i+1, a))
		}
	}
	j.History = []voice.GhostMsg{m, {AI: true, Ask: true, Text: strings.Join(qs, "\n")}}
	j.Msg = voice.GhostMsg{Text: voice.SkipAsk}
	if len(said) > 0 {
		j.Msg.Text = strings.Join(said, "\n")
	}
	return s, j, nil
}

// ghost 用做好的語氣代寫一份，印出來就是成品。檢查的結果印在另一邊，不混進成品。
func (c *cli) ghost() error {
	s, j, err := c.job()
	if err != nil {
		return err
	}
	if c.noCheck {
		out, err := c.Draft(c.ctx, s, j)
		if err != nil {
			return fmt.Errorf("沒有寫出來：%w", err)
		}
		c.say("%s", out)
		return nil
	}
	d, err := c.Ghost(c.ctx, s, j, func(n int) { c.note("有 %d 處不像你寫的，正在改", n) })
	if err != nil {
		return fmt.Errorf("沒有寫出來：%w", err)
	}
	c.say("%s", d.Text)
	c.note("抓到 %d 處 AI 味，改完剩 %d 處", len(voice.Targets(d.First, d.Found)), len(voice.Targets(d.Text, d.Left)))
	for _, x := range d.Changes {
		now := x.Now
		if now == "" {
			now = "（整句拿掉）"
		}
		c.note("  %s：%s → %s", strings.Join(ruleNames(x.Rules), "、"), strings.TrimSpace(x.Was), strings.TrimSpace(now))
	}
	return nil
}

// trial 是盲測：兩篇都印出來，選完才說哪篇是誰寫的。
func (c *cli) trial() error {
	s, j, err := c.job()
	if err != nil {
		return err
	}
	c.note("一般 AI 和 Dixi 各寫一篇，大約要一兩分鐘")
	m, err := c.Trial(c.ctx, s, j)
	if err != nil {
		return fmt.Errorf("沒有寫出來：%w", err)
	}
	first, second := m.Dixi.Text, m.Plain
	if !m.Left {
		first, second = second, first
	}
	c.say("【第 1 篇】\n%s\n\n【第 2 篇】\n%s\n", first, second)
	fmt.Fprint(c.log, "哪一篇比較像你寫的？1、2，分不出來打 0：")
	pick := ""
	switch c.line() {
	case "1":
		pick = map[bool]string{true: core.PickDixi, false: core.PickPlain}[m.Left]
	case "2":
		pick = map[bool]string{true: core.PickPlain, false: core.PickDixi}[m.Left]
	case "0":
		pick = core.PickSame
	default:
		return errors.New("沒有選，這次不算")
	}
	s.Judge(m, j.Place.ID, pick)
	if err := c.keep(s); err != nil {
		return err
	}
	c.say("第 %d 篇是 Dixi 寫的", map[bool]int{true: 1, false: 2}[m.Left])
	c.say("AI 味：Dixi %d 處，一般 AI %d 處", len(voice.Targets(m.Dixi.Text, m.Dixi.Left)), len(voice.Targets(m.Plain, m.PlainSmells)))
	dixi, plain, same := s.Score()
	c.say("到目前為止做過 %d 次，選 Dixi %d 次、一般 AI %d 次、分不出來 %d 次", dixi+plain+same, dixi, plain, same)
	return nil
}

// ruleNames 是 AI 味代號的中文名稱。
func ruleNames(ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = lang.Name(id)
	}
	return out
}
