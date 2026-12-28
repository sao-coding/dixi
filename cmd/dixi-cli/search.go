package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"dixi/internal/tone"
)

// talk 是一段對話的名稱，Discord 的加上頻道。
func talk(t *tone.Thread) string {
	if t.Channel != "" {
		return t.Name + " #" + t.Channel
	}
	return t.Name
}

// date 讀 2024-01-31 這種寫法，next 是要那一天結束的時候。
func date(v string, next bool) (int64, error) {
	if v == "" {
		return 0, nil
	}
	t, err := time.ParseInLocation("2006-01-02", v, time.Local)
	if err != nil {
		return 0, fmt.Errorf("看不懂日期「%s」，寫法是 2024-01-31", v)
	}
	if next {
		t = t.AddDate(0, 0, 1)
	}
	return t.UnixMilli(), nil
}

// inside 用名稱或編號找一段對話。
func (c *cli) inside(name string) (string, error) {
	x, err := c.Shelf("")
	if err != nil {
		return "", err
	}
	var ids []string
	for _, t := range x.Threads {
		if t.ID == name || t.Person == name { // 編號，或整個伺服器
			return name, nil
		}
		if strings.EqualFold(talk(&t), name) {
			ids = append(ids, t.ID)
		} else if t.Kind == tone.InServer && strings.EqualFold(t.Name, name) {
			return t.Person, nil
		}
	}
	switch len(ids) {
	case 0:
		return "", fmt.Errorf("找不到「%s」。執行 dixi-cli people 看有哪些", name)
	case 1:
		return ids[0], nil
	}
	return "", fmt.Errorf("有 %d 個「%s」，請改用編號：%s", len(ids), name, strings.Join(ids, "、"))
}

func (c *cli) searchAll() error {
	q := tone.Query{Text: c.args[0], Source: c.source, Private: c.private}
	if tone.NewFinder(q.Text).Empty() {
		return errors.New("要給一段字")
	}
	switch {
	case c.mine && c.theirs:
		return errors.New("--mine 和 --theirs 只能選一個")
	case c.mine:
		q.By = tone.ByMe
	case c.theirs:
		q.By = tone.ByThem
	}
	most := 50
	var err error
	if c.limit != "" {
		if most, err = strconv.Atoi(c.limit); err != nil || most < 0 {
			return errors.New("--limit 要給 0 以上的數字")
		}
	}
	if q.From, err = date(c.from, false); err != nil {
		return err
	}
	if q.To, err = date(c.till, true); err != nil {
		return err
	}
	if c.where != "" {
		if q.Where, err = c.inside(c.where); err != nil {
			return err
		}
	}
	f, err := c.Hunt(c.ctx, "", q)
	if err != nil {
		return err
	}
	n := len(f.Hits)
	if most == 0 || most > n {
		most = n
	}
	type row struct {
		Time    string `json:"time"`
		In      string `json:"conversation"`
		ID      string `json:"id"`
		Source  string `json:"source"`
		Me      bool   `json:"me"`
		Who     string `json:"who"`
		Text    string `json:"text"`
		Counted bool   `json:"counted"` // 有沒有算進統計
	}
	rows := make([]row, most)
	for k := range rows {
		i := k
		if !c.old {
			i = n - 1 - k
		}
		x, t := f.Said(i), f.At(i)
		rows[k] = row{time.UnixMilli(x.T).Format(time.RFC3339), talk(&t), t.ID, x.Source, x.Me, x.Who, x.Text, !x.Skipped && !t.Off && !t.Private}
	}
	if c.json {
		e := json.NewEncoder(c.out)
		e.SetEscapeHTML(false)
		e.SetIndent("", "  ")
		return e.Encode(struct {
			Total   int   `json:"total"`
			Private int   `json:"private"` // 標成私密、沒有找的對象
			Rows    []row `json:"messages"`
		}{n, f.Private, rows})
	}
	for k, r := range rows {
		who, not := r.Who, ""
		if r.Me {
			who = "你"
		}
		if !r.Counted {
			not = "\t沒有算進統計"
		}
		i := k
		if !c.old {
			i = n - 1 - k
		}
		c.say("%s\t%s\t%s：%s%s", time.UnixMilli(f.Hits[i].T).Format("2006-01-02 15:04"), r.In, who, strings.Join(strings.Fields(r.Text), " "), not)
	}
	c.note("找到 %d 則，列出 %d 則", n, most)
	if f.Private > 0 {
		c.note("有 %d 個標成私密的對象沒有找，要找就加上 --private", f.Private)
	}
	return nil
}
