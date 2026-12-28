package chatfile

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Loss 是寫成 ChatLab 會少掉的一種東西。
type Loss struct {
	Code  string // 固定的代號，例如 reactions
	Text  string // 給人看的說明
	Count int    // 幾則訊息、幾個人，或 1（整個聊天的設定）
}

var losses = []struct{ code, text string }{
	{"parts", "一則裡的好幾張照片或檔案，只會留下第一個的種類"},
	{"media", "照片、影片、檔案的名稱、大小和長度"},
	{"url", "連結和檔案的網址"},
	{"money", "紅包、轉帳的金額和狀態"},
	{"poll", "投票的選項和票數"},
	{"call", "通話多久、有沒有接"},
	{"place", "位置的座標、聯絡人的電話"},
	{"other", "ChatLab 沒有的種類，會變成「其他」"},
	{"forward", "合併轉發會攤平成一段文字"},
	{"once", "只能看一次的記號"},
	{"raw", "平台的原始內容"},
	{"quote", "引用的原文、回覆的限時動態"},
	{"origin", "從哪裡轉發來的"},
	{"thread", "屬於哪個討論串"},
	{"mentions", "提到了誰"},
	{"reactions", "表情回應"},
	{"event", "系統訊息是哪一種、跟誰有關"},
	{"edited", "編輯過的記號"},
	{"recalled", "收回的時間、是誰收回的"},
	{"auto", "自動發送的記號"},
	{"via", "用哪種管道傳的（簡訊、RCS 等）"},
	{"expires", "訊息的到期時間"},
	{"title", "發訊息當時的頭銜"},
	{"subsecond", "不到一秒的時間"},
	{"precision", "時間只準到哪裡"},
	{"sender", "不知道是誰發的，會寫成「系統」或「不明」"},
	{"extra", "平台專用的資料"},
	{"person", "帳號的舊名字、種類和其他編號"},
	{"chat", "聊天的種類、上層、時區和缺漏說明"},
}

// ChatLabPlan 是寫成 ChatLab 之前先算好的結果。
type ChatLabPlan struct {
	Losses   []Loss // 會少掉什麼，沒有就是空的
	Messages int    // 總共幾則

	head    clHeader
	members []clMember
	ids     map[string]string // 我們的帳號編號 → platformId
	names   map[string]string
	nicks   map[string]string
	me      string
	last    time.Time
}

// PlanChatLab 把訊息看過一遍，算出寫成 ChatLab 會少掉什麼。people 是帳號編號 →
// 帳號，可以用 PeopleMap 取得。
func PlanChatLab(ctx context.Context, c Chat, people map[string]*Person, msgs Messages) (*ChatLabPlan, error) {
	p := &ChatLabPlan{ids: map[string]string{}, names: map[string]string{}, nicks: map[string]string{}}
	count := map[string]int{}
	used := map[string]bool{}
	add := func(id string, m Member) {
		if _, ok := p.ids[id]; ok || id == "" {
			return
		}
		who := people[id]
		native := platformID(who, id)
		if used[native] {
			native = id
		}
		used[native] = true
		cm := clMember{PlatformID: flexString(native), AccountName: native, GroupNickname: m.Nick}
		var ex clPersonExtra
		if who != nil {
			cm.AccountName = or(who.Name, native)
			cm.Avatar = who.Avatar
			if strings.HasPrefix(cm.Avatar, "media/") {
				cm.Avatar = ""
			}
			if who.Remark != "" {
				cm.Aliases = []string{who.Remark}
			}
			lab := json.Unmarshal(who.Extra["chatlab"], &ex) == nil
			if len(ex.Aliases) > 0 {
				cm.Aliases = ex.Aliases
			}
			cm.Unknown = without(ex.Unknown, "_type", "platformId", "accountName", "groupNickname", "aliases", "avatar", "roles")
			if len(who.OldNames) > 0 || who.Type != "" && who.Type != "human" || who.Person != "" || len(who.IDs) > 1 ||
				strings.HasPrefix(who.Avatar, "media/") || len(who.Unknown) > 0 || len(who.Extra) > 1 || len(who.Extra) == 1 && !lab || m.Title != "" {
				count["person"]++
			}
		}
		for _, r := range m.Roles {
			role := clRole{ID: r}
			for _, old := range ex.Roles {
				if old.ID == r {
					role = old
				}
			}
			if role.Name == "" && r != "owner" && r != "admin" {
				role.Name = r // ChatLab 規定自訂角色要有名稱
			}
			cm.Roles = append(cm.Roles, role)
		}
		p.ids[id], p.names[id], p.nicks[id] = native, cm.AccountName, m.Nick
		p.members = append(p.members, cm)
	}
	for _, m := range c.Members {
		add(m.Person, m)
	}
	for _, id := range c.Me {
		add(id, Member{})
	}
	if len(c.Me) > 0 {
		p.me = c.Me[0]
	}
	ghost := map[string]bool{}
	for m, err := range msgs {
		if err != nil {
			return nil, err
		}
		if p.Messages++; p.Messages%256 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if m.Time.After(p.last) {
			p.last = m.Time
		}
		from := p.sender(m)
		if from == ghostSystem || from == ghostUnknown {
			ghost[from] = true
		} else {
			add(from, Member{})
		}
		for code := range lost(m) {
			count[code]++
		}
		if from == ghostSystem || from == ghostUnknown {
			count["sender"]++
		}
	}
	for _, g := range []string{ghostSystem, ghostUnknown} {
		if ghost[g] {
			p.members = append(p.members, clMember{PlatformID: flexString(g[1:]), AccountName: ghostName(g)})
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	key := KeyOf(c, people)
	h := &p.head
	h.Chatlab.Version = clVersion
	h.Meta = clMeta{Name: c.Name, Platform: c.Platform, Type: "group"}
	var ex clChatExtra
	lab := json.Unmarshal(c.Extra["chatlab"], &ex) == nil
	if key.Kind == "direct" {
		h.Meta.Type = "private"
		if h.Meta.Name == "" {
			for _, m := range p.members {
				if string(m.PlatformID) != p.ids[p.me] {
					h.Meta.Name = m.AccountName
					break
				}
			}
		}
	} else {
		h.Meta.GroupID = flexString(key.Group)
	}
	h.Meta.Name = or(h.Meta.Name, "未命名")
	h.Meta.OwnerID = flexString(p.ids[p.me])
	h.Meta.GroupAvatar = ex.GroupAvatar
	h.Meta.Unknown = without(ex.Meta, "name", "platform", "type", "groupId", "groupAvatar", "ownerId")
	h.Chatlab.Description = ex.Description
	h.Chatlab.Unknown = without(ex.Chatlab, "version", "exportedAt", "generator", "description")
	h.Unknown = without(ex.Top, "_type", "chatlab", "meta", "members", "messages")
	if c.Kind != "direct" && c.Kind != "group" || c.Parent != "" || c.Timezone != "" || len(c.Missing) > 0 || len(c.Me) > 1 ||
		len(c.Unknown) > 0 || len(c.Extra) > 1 || len(c.Extra) == 1 && !lab {
		count["chat"] = 1
	}
	if c.Precision == "day" || c.Precision == "minute" {
		count["precision"] = max(count["precision"], p.Messages)
	}
	for _, l := range losses {
		if n := count[l.code]; n > 0 {
			p.Losses = append(p.Losses, Loss{l.code, l.text, n})
		}
	}
	return p, nil
}

// ChatLab 每一則都要有發送者。前面的 \x00 讓它不會跟真的帳號編號撞在一起。
const (
	ghostSystem  = "\x00system"
	ghostUnknown = "\x00unknown"
)

func ghostName(id string) string {
	if id == ghostSystem {
		return "系統"
	}
	return "不明"
}

// sender 決定這則算誰的；回傳我們的帳號編號，或下面兩個假帳號。
func (p *ChatLabPlan) sender(m *Message) string {
	switch {
	case m.From != "":
		return m.From
	case m.Out != nil && *m.Out && p.me != "":
		return p.me
	case m.Event != nil && m.Event.By != "":
		return m.Event.By
	case m.Recalled != nil && m.Recalled.By != "":
		return m.Recalled.By
	case m.Event != nil || m.Recalled != nil:
		return ghostSystem
	}
	return ghostUnknown
}

// lost 列出這則訊息寫成 ChatLab 會少掉哪幾種東西。
func lost(m *Message) map[string]bool {
	out := map[string]bool{}
	set := func(code string, is bool) {
		if is {
			out[code] = true
		}
	}
	blocks := 0
	for i := range m.Parts {
		p := &m.Parts[i]
		if p.Type != "text" && p.Type != "emoji" {
			blocks++
		}
		set("media", p.Name != "" || p.Mime != "" || p.Size != nil || p.Width != 0 || p.Height != 0 || p.SHA256 != "" || p.Path != "" ||
			p.Pack != "" || p.ID != "" && p.Type != "poll" || p.Type != "call" && p.Seconds != nil || p.Title != "" || p.App != "" || p.Value != "")
		set("url", p.URL != "" && !strings.Contains(m.Text, p.URL))
		set("money", p.Amount != "" || p.Currency != "" || p.Type == "money" && (p.Status != "" || p.Note != "" || p.Kind != "red_packet" && p.Kind != "transfer"))
		set("poll", len(p.Options) > 0)
		set("call", p.Type == "call" && (p.Seconds != nil || p.Status != "" || p.Kind != ""))
		set("place", p.Lat != nil || p.Lon != nil || p.Address != "" || p.Phone != "" || p.Person != "" || len(p.To) > 0)
		set("forward", len(p.Messages) > 0)
		set("once", p.Once)
		set("raw", len(p.Raw) > 0)
		set("extra", len(p.Unknown) > 0)
	}
	set("parts", blocks > 1)
	if p := mainPart(m); p != nil {
		set("other", toChatLab(m) == clOther && p.Type != "unknown")
	}
	if r := m.ReplyTo; r != nil {
		set("quote", r.Text != "" || r.ID == "" || r.Type == "story")
		set("extra", len(r.Unknown) > 0)
	}
	set("origin", m.ForwardedFrom != nil)
	set("thread", m.Thread != "")
	set("mentions", len(m.Mentions) > 0)
	set("reactions", len(m.Reactions) > 0)
	if e := m.Event; e != nil {
		set("event", e.Type != "unknown" || e.By != "" && e.By != m.From || len(e.To) > 0 || e.Name != "" || len(e.Unknown) > 0)
	}
	set("edited", m.Edited != nil)
	set("recalled", m.Recalled != nil && (!m.Recalled.At.IsZero() || m.Recalled.By != ""))
	set("auto", m.Auto)
	set("via", m.Via != "")
	set("expires", !m.Expires.IsZero())
	set("title", m.As != nil && m.As.Title != "")
	set("subsecond", m.Time.Nanosecond() != 0)
	set("precision", m.Precision == "day" || m.Precision == "minute")
	_, lab := m.Extra["chatlab"]
	set("extra", len(m.Unknown) > 0 || len(m.Extra) > 1 || len(m.Extra) == 1 && !lab)
	return out
}

// without 拿掉一段物件裡的幾個欄位，避免跟正式欄位撞名。
func without(v jsontext.Value, names ...string) jsontext.Value {
	if len(v) == 0 {
		return nil
	}
	m := map[string]jsontext.Value{}
	if json.Unmarshal(v, &m, jsontext.AllowInvalidUTF8(true)) != nil {
		return nil
	}
	for _, n := range names {
		delete(m, n)
	}
	if len(m) == 0 {
		return nil
	}
	b, _ := json.Marshal(m, writeOptions)
	return b
}

func (p *ChatLabPlan) message(m *Message) (*clMessage, error) {
	from := p.sender(m)
	id, ok := p.ids[from]
	name := p.names[from]
	if !ok {
		if from != ghostSystem && from != ghostUnknown {
			return nil, errors.New("訊息跟計算時不一樣，請重算一次")
		}
		id, name = from[1:], ghostName(from)
	}
	kind := toChatLab(m)
	var ex clMessageExtra
	if json.Unmarshal(m.Extra["chatlab"], &ex) == nil && ex.Type != nil {
		kind = *ex.Type
	}
	secs := float64(m.Time.Unix())
	out := &clMessage{MessageID: flexString(m.ID), Sender: flexString(id), AccountName: name, Timestamp: &secs, Kind: &kind,
		GroupNickname: or(ex.GroupNickname, p.nicks[from]),
		Unknown:       without(ex.Unknown, "_type", "platformMessageId", "sender", "accountName", "groupNickname", "timestamp", "type", "content", "replyToMessageId")}
	if m.As != nil && m.As.Name != "" {
		out.AccountName = m.As.Name
	}
	text := m.Text
	for i := range m.Parts {
		if len(m.Parts[i].Messages) > 0 {
			text = flatten(text, m.Parts[i].Messages, p.names)
		}
	}
	if text != "" || kind == clText || kind == clReply {
		out.Content = &text
	}
	if len(ex.Content) > 0 {
		out.Content = nil
		if string(ex.Content) == `""` {
			out.Content = new(string)
		}
	}
	if r := m.ReplyTo; r != nil && r.Type != "story" {
		out.ReplyTo = flexString(r.ID)
	}
	return out, nil
}

// flatten 把合併轉發攤成一行一則。
func flatten(text string, list []Message, names map[string]string) string {
	var b strings.Builder
	b.WriteString(text)
	var walk func([]Message, string)
	walk = func(list []Message, indent string) {
		for i := range list {
			m := &list[i]
			name := or(names[m.From], m.From)
			if m.As != nil && m.As.Name != "" {
				name = m.As.Name
			}
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(indent + or(name, ghostName(ghostUnknown)) + "：" + m.Text)
			for _, p := range m.Parts {
				walk(p.Messages, indent+"　")
			}
		}
	}
	walk(list, "")
	return b.String()
}

// ChatLabOptions 是寫 ChatLab 檔案的設定。
type ChatLabOptions struct {
	Exported  time.Time // 匯出時間；不填就用最後一則訊息的時間，寫幾次都一樣
	Generator string
	Replace   bool // 已經有這個檔案時換掉
}

// WriteChatLab 把一個聊天寫成 ChatLab 0.0.2。dest 要以 .json 或 .jsonl 結尾。
// plan 要用同樣的聊天和訊息算出來。先寫暫存檔，全部成功才換上。
func WriteChatLab(ctx context.Context, dest string, plan *ChatLabPlan, msgs Messages, opt ChatLabOptions) (err error) {
	ext := strings.ToLower(filepath.Ext(dest))
	if ext != ".json" && ext != ".jsonl" {
		return errors.New("ChatLab 的檔名要以 .json 或 .jsonl 結尾")
	}
	if plan.Messages == 0 {
		return errors.New("這個聊天沒有訊息，ChatLab 至少要有一則")
	}
	free := func() error {
		if info, err := os.Lstat(dest); err == nil && (!opt.Replace || !info.Mode().IsRegular()) {
			return ErrExists
		}
		return nil
	}
	if err := free(); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(dest), ".dixi-chat-*")
	if err != nil {
		return quiet(err)
	}
	defer func() {
		f.Close()
		os.Remove(f.Name())
	}()

	head := plan.head
	at := opt.Exported
	if at.IsZero() {
		at = plan.last
	}
	head.Chatlab.ExportedAt = at.Unix()
	head.Chatlab.Generator = opt.Generator
	lineMode := ext == ".jsonl"
	out := bufio.NewWriterSize(f, 256<<10)
	n := 0
	put := func(v any) error { // 一筆一行；.json 的清單每筆之間加逗號
		b, err := json.Marshal(v, writeOptions)
		if err != nil {
			return errors.New("內容寫不出來")
		}
		if !lineMode && n > 0 {
			out.WriteString(",\n")
		}
		n++
		out.Write(b)
		if lineMode {
			out.WriteByte('\n')
		}
		return nil
	}
	if lineMode {
		head.Type = "header"
		if err := put(&head); err != nil {
			return err
		}
	} else {
		b, err := json.Marshal(&head, writeOptions)
		if err != nil {
			return errors.New("內容寫不出來")
		}
		out.Write(b[:len(b)-1])
		out.WriteString(",\n\"members\":[\n")
	}
	for _, m := range plan.members {
		if lineMode {
			m.Type = "member"
		}
		if err := put(&m); err != nil {
			return err
		}
	}
	if !lineMode {
		out.WriteString("\n],\n\"messages\":[\n")
		n = 0
	}
	count := 0
	for m, err := range msgs {
		if err != nil {
			return err
		}
		if count++; count%256 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		cm, err := plan.message(m)
		if err != nil {
			return fmt.Errorf("第 %d 則：%w", count, err)
		}
		if lineMode {
			cm.Type = "message"
		}
		if err := put(cm); err != nil {
			return fmt.Errorf("第 %d 則：%w", count, err)
		}
	}
	if count != plan.Messages {
		return errors.New("訊息跟計算時不一樣，請重算一次")
	}
	if !lineMode {
		out.WriteString("\n]}\n")
	}
	if err := cmp.Or(out.Flush(), f.Sync(), f.Close(), ctx.Err()); err != nil {
		return quiet(err)
	}
	if err := free(); err != nil {
		return err
	}
	return linkErr(rename(f.Name(), dest))
}

// PeopleMap 讀完所有帳號，整理成編號 → 帳號。
func PeopleMap(ctx context.Context, a *Archive) (map[string]*Person, Issues, error) {
	var issues Issues
	out := map[string]*Person{}
	for p, err := range a.People(ctx, &issues) {
		if err != nil {
			return out, issues, err
		}
		out[p.ID] = p
	}
	return out, issues, nil
}

func known(list []string, v string) bool { return slices.Contains(list, v) }
