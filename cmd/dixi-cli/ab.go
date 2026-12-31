package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

// ab 讓兩份 SKILL.md 考同一批題目，比哪份比較像。不改任何存著的進度。
func (c *cli) ab() error {
	rounds := 3
	if c.rounds != "" {
		n, err := strconv.Atoi(c.rounds)
		if err != nil || n < 1 || n > 10 {
			return errors.New("--rounds 要是 1 到 10")
		}
		rounds = n
	}
	var files [2]string
	for i, p := range c.args {
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if strings.TrimSpace(string(b)) == "" {
			return fmt.Errorf("%s 是空的", p)
		}
		files[i] = string(b)
	}
	s, err := c.state()
	if err != nil {
		return err
	}
	n := len(s.Questions())
	if n == 0 {
		return errors.New("沒有可以出題的對話")
	}
	model := c.Settings().ChatterModel()
	if !c.yes {
		p := c.Settings().Provider()
		c.note("會把 %d 題考題和兩份檔案經過 %s 送給 %s 的模型（%s），兩份各考 %d 輪，一共送 %d 次。電話、網址這類聯絡方式已經避開。", n, p.Name(), p.Maker(), model, rounds, rounds*2)
		if w := s.Suspects(); len(w) > 0 {
			c.note("這些可能是漏掉的名字，要遮的話到桌面程式裡遮：%s", strings.Join(w, "、"))
		}
		if err := c.ask("送出？"); err != nil {
			return err
		}
	}
	r, err := c.AB(c.ctx, s, files[0], files[1], rounds, func(round int, which string) {
		c.note("第 %d／%d 輪，考 %s", round, rounds, which)
	})
	if err != nil {
		return err
	}
	if c.json {
		e := json.NewEncoder(c.out)
		e.SetEscapeHTML(false)
		e.SetIndent("", "  ")
		return e.Encode(r)
	}
	for i, name := range []string{"A", "B"} {
		c.say("%s：%s，%d 個字", name, filepath.Base(c.args[i]), letters(files[i]))
	}
	c.say("\n考了 %d 題 × %d 輪。總差距越小越像", r.Questions, rounds)
	for i, x := range [][]float64{r.A, r.B} {
		var each []string
		for _, v := range x {
			each = append(each, fmt.Sprintf("%.1f", v))
		}
		c.say("%s：平均 %.1f（每輪 %s）", []string{"A", "B"}[i], []float64{r.AvgA, r.AvgB}[i], strings.Join(each, "、"))
	}
	for i, got := range r.Answered {
		if got < r.Questions {
			c.say("第 %d 輪只有 %d 題兩份都答到，其他的不算", i+1, got)
		}
	}
	c.say("\n項目：本人／A／B")
	for _, x := range r.Items {
		unit := ""
		if x.Percent {
			unit = "%"
		}
		c.say("%s：%.1f%s／%.1f%s／%.1f%s", x.Name, x.Me, unit, x.A, unit, x.B, unit)
	}
	c.say("\n結論：%s", r.Verdict)
	return nil
}

// letters 是檔案有幾個字，空白和換行不算。
func letters(s string) (n int) {
	for _, r := range s {
		if !unicode.IsSpace(r) {
			n++
		}
	}
	return n
}
