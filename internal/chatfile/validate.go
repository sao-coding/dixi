package chatfile

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Report 是檢查的結果，裡面沒有任何訊息內容或人名。
type Report struct {
	ChatLab  bool // 是 ChatLab 的檔案
	Chats    int
	People   int
	Messages int // 讀得進來的則數
	Issues   Issues
}

// OK 代表沒有錯誤，可能還有一些建議。
func (r *Report) OK() bool { return r.Issues.Errors == 0 }

// Validate 把整份資料讀過一遍，回報哪個檔、第幾行、哪裡不對。
// 回傳的 err 是整份都打不開，或中途取消。
func Validate(ctx context.Context, name string, lim Limits) (*Report, error) {
	a, err := OpenPath(ctx, name, lim)
	if err != nil {
		return nil, err
	}
	defer a.Close()
	return a.Validate(ctx)
}

var decimal = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

// Validate 檢查已經打開的資料。
func (a *Archive) Validate(ctx context.Context) (*Report, error) {
	r := &Report{ChatLab: a.lab != nil, Chats: len(a.chats), Issues: a.issues}
	r.Issues.List = slices.Clone(r.Issues.List)
	ids := map[string]bool{}
	c := checker{file: "people.jsonl", issues: &r.Issues}
	for p, err := range a.People(ctx, &r.Issues) {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			break // 已經記在 Issues
		}
		r.People++
		ids[p.ID] = true
		if a.people != "" {
			c.item = "第 " + fmt.Sprint(r.People) + " 個帳號的 "
			c.person(p)
		}
	}
	c = checker{file: "manifest.json", issues: &r.Issues}
	if a.lab == nil && a.man.Format != "" {
		if a.man.Version == "" {
			c.add(Error, "version", "沒有填")
		}
		c.unknown("", a.man.Unknown)
		c.extra("", a.man.Extra)
		c.time("exported", a.man.Exported)
	}
	chats := map[string]bool{}
	for _, ch := range a.chats {
		chats[ch.ID] = true
	}
	if a.lab == nil && a.man.Format != "" {
		for i := range a.chats {
			c.chat(fmt.Sprintf("chats[%d].", i), &a.chats[i], ids, chats, a.people != "")
		}
	}

	res := ReadChats(ctx, a, a.chats, 0, func(ctx context.Context, ch Chat, s *Stream) (int, error) {
		n := 0
		var last time.Time
		late := false
		s.look = func(m *Message) {
			c := checker{issues: &s.Issues, file: s.file, line: s.line, at: s.item}
			if m.Time.Before(last) && !late {
				late = true
				c.add(Warn, "time", "比前一則早，訊息最好照時間排（同一個檔只提醒一次）")
			}
			last = m.Time
			if !a.man.Exported.IsZero() && m.Time.After(a.man.Exported.Add(48*time.Hour)) {
				c.add(Warn, "time", "比匯出的時間還晚")
			}
			if a.lab != nil {
				c.chatlab(m)
				return
			}
			if m.From != "" && a.people != "" && !ids[m.From] {
				c.add(Error, "from", "people.jsonl 裡沒有這個帳號")
			}
			c.message("", m)
		}
		for _, err := range s.All() {
			if err != nil {
				return n, err
			}
			n++
		}
		if n == 0 && s.file != "" {
			s.Issues.add(Issue{Level: Warn, File: s.file, Text: "一則可以用的訊息都沒有"})
		}
		return n, nil
	})
	for _, x := range res {
		r.Messages += x.Value
		r.Issues.merge(x.Issues)
	}
	return r, ctx.Err()
}

type checker struct {
	issues   *Issues
	file     string
	line, at int
	item     string
}

func (c *checker) add(lv Level, field, text string) {
	c.issues.add(Issue{Level: lv, File: c.file, Line: c.line, Item: c.at, Field: c.item + field, Text: text})
}

func (c *checker) unknown(at string, v []byte) {
	if len(v) > 0 {
		c.add(Warn, strings.TrimSuffix(at, "."), "有不認得的欄位，會原樣留著；平台專用的請放 extra.<平台>")
	}
}

func (c *checker) extra(at string, e Extra) {
	for k := range e {
		if k == "" || k != strings.ToLower(k) || strings.ContainsAny(k, " /") {
			c.add(Warn, at+"extra", "第一層要是小寫的平台代號")
			return
		}
	}
}

// kind 檢查種類：共同的，或是 平台.名稱。
func (c *checker) kind(field, v string, list []string) {
	if v == "" {
		c.add(Error, field, "沒有填")
		return
	}
	before, after, dotted := strings.Cut(v, ".")
	if !known(list, v) && !(dotted && before != "" && after != "") {
		c.add(Warn, field, "不是共同的種類；自訂的要加平台前綴，例如 wechat.solitaire")
	}
}

func (c *checker) time(field string, t time.Time) {
	if !t.IsZero() && !saneTime(t) {
		c.add(Warn, field, "時間不合理（要在 1970 到 2100 年之間）")
	}
}

func (c *checker) platform(field, v string) {
	if v == "" || v == "unknown" {
		c.add(Error, field, "沒有填")
	} else if v != strings.ToLower(v) || strings.ContainsAny(v, " ") {
		c.add(Warn, field, "要用小寫、不含空白的代號")
	}
}

func (c *checker) precision(field, v string) {
	if v != "" && !known(Precisions, v) {
		c.add(Warn, field, "要是 day、minute、second、ms 或 us")
	}
}

func (c *checker) person(p *Person) {
	c.platform("platform", p.Platform)
	if p.Type != "" {
		c.kind("type", p.Type, PersonTypes)
	}
	for i, id := range p.IDs {
		if id.Type == "" || id.Value == "" {
			c.add(Error, fmt.Sprintf("ids[%d]", i), "type 和 value 都要填")
		}
		c.unknown(fmt.Sprintf("ids[%d]", i), id.Unknown)
	}
	c.extra("", p.Extra)
	c.unknown("", p.Unknown)
}

func (c *checker) chat(at string, ch *Chat, people, chats map[string]bool, hasPeople bool) {
	c.platform(at+"platform", ch.Platform)
	c.kind(at+"kind", ch.Kind, ChatKinds)
	c.precision(at+"precision", ch.Precision)
	if !SafeID(ch.ID) {
		c.add(Error, at+"id", "只能用英數字、底線、減號，最長 80 個字，因為它也是檔名")
	}
	if ch.Parent != "" && !chats[ch.Parent] {
		c.add(Warn, at+"parent", "找不到這個聊天")
	}
	if hasPeople {
		for i, id := range ch.Me {
			if !people[id] {
				c.add(Error, fmt.Sprintf("%sme[%d]", at, i), "people.jsonl 裡沒有這個帳號")
			}
		}
		for i, m := range ch.Members {
			if !people[m.Person] {
				c.add(Error, fmt.Sprintf("%smembers[%d].person", at, i), "people.jsonl 裡沒有這個帳號")
			}
			c.unknown(fmt.Sprintf("%smembers[%d]", at, i), m.Unknown)
		}
	}
	for i, m := range ch.Missing {
		f := fmt.Sprintf("%smissing[%d].", at, i)
		c.kind(f+"type", m.Type, MissingTypes)
		c.time(f+"from", m.From)
		c.time(f+"to", m.To)
		c.unknown(f, m.Unknown)
	}
	c.extra(at, ch.Extra)
	c.unknown(at, ch.Unknown)
}

func (c *checker) message(at string, m *Message) {
	c.precision(at+"precision", m.Precision)
	c.time(at+"expires", m.Expires)
	c.unknown(at, m.Unknown)
	c.extra(at, m.Extra)
	if m.Text == "" && (len(m.Parts) > 0 || m.Event != nil) {
		c.add(Warn, at+"text", "沒有填，看不懂這種內容的軟體會不知道這則是什麼")
	}
	if m.Text == "" && len(m.Parts) == 0 && m.Event == nil && m.Recalled == nil {
		c.add(Warn, at, "這一則是空的")
	}
	if m.As != nil {
		c.unknown(at+"as", m.As.Unknown)
	}
	if r := m.ReplyTo; r != nil {
		c.kind(at+"reply_to.type", or(r.Type, "message"), ReplyTypes)
		if r.ID != "" && r.ID == m.ID {
			c.add(Warn, at+"reply_to.id", "回覆的是自己這一則")
		}
		c.unknown(at+"reply_to", r.Unknown)
	}
	if o := m.ForwardedFrom; o != nil {
		c.time(at+"forwarded_from.time", o.Time)
		c.unknown(at+"forwarded_from", o.Unknown)
	}
	if e := m.Event; e != nil {
		c.kind(at+"event.type", e.Type, EventTypes)
		c.unknown(at+"event", e.Unknown)
	}
	for i, x := range m.Mentions {
		c.kind(fmt.Sprintf("%smentions[%d].type", at, i), x.Type, MentionTypes)
		c.unknown(fmt.Sprintf("%smentions[%d]", at, i), x.Unknown)
	}
	for i, x := range m.Reactions {
		if x.Emoji == "" && x.ID == "" {
			c.add(Error, fmt.Sprintf("%sreactions[%d]", at, i), "emoji 和 id 至少要有一個")
		}
		if x.Count != nil && *x.Count < 0 {
			c.add(Error, fmt.Sprintf("%sreactions[%d].count", at, i), "不能是負的")
		}
		c.unknown(fmt.Sprintf("%sreactions[%d]", at, i), x.Unknown)
	}
	if x := m.Edited; x != nil {
		c.time(at+"edited.at", x.At)
		c.unknown(at+"edited", x.Unknown)
	}
	if x := m.Recalled; x != nil {
		c.time(at+"recalled.at", x.At)
		c.unknown(at+"recalled", x.Unknown)
	}
	for i := range m.Parts {
		c.part(fmt.Sprintf("%sparts[%d].", at, i), &m.Parts[i])
	}
}

func (c *checker) part(at string, p *Part) {
	c.kind(at+"type", p.Type, PartTypes)
	c.unknown(at, p.Unknown)
	if p.Type == "money" {
		c.kind(at+"kind", p.Kind, MoneyKinds)
		if p.Amount != "" && !decimal.MatchString(p.Amount) {
			c.add(Error, at+"amount", "只能是數字，例如 88.88；看不到金額就不要填")
		}
		if p.Amount != "" && p.Currency == "" {
			c.add(Warn, at+"currency", "有金額但沒有寫是哪種錢")
		}
	}
	if p.Seconds != nil && *p.Seconds < 0 || p.Size != nil && *p.Size < 0 || p.Width < 0 || p.Height < 0 {
		c.add(Error, strings.TrimSuffix(at, "."), "長度或大小不能是負的")
	}
	if p.Lat != nil && (*p.Lat < -90 || *p.Lat > 90) || p.Lon != nil && (*p.Lon < -180 || *p.Lon > 180) {
		c.add(Error, strings.TrimSuffix(at, "."), "座標超出範圍")
	}
	if p.Type == "forward" && len(p.Messages) == 0 && p.Text == "" {
		c.add(Warn, at+"messages", "合併轉發是空的")
	}
	for i := range p.Messages {
		c.message(fmt.Sprintf("%smessages[%d].", at, i), &p.Messages[i])
	}
}

func (c *checker) chatlab(m *Message) {
	if m.From == "" {
		c.add(Error, "sender", "沒有填")
	}
	if len(m.Parts) > 0 && strings.HasPrefix(m.Parts[0].Type, "chatlab.") {
		c.add(Warn, "type", "不在 ChatLab 的對照表裡，會原樣留著")
	}
}
