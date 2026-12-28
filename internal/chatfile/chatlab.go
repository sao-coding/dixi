package chatfile

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// 這個檔案讀 ChatLab 0.0.2。ChatLab 有、我們沒有的東西放在 extra.chatlab，
// 寫回 ChatLab 時會放回原位。

const clVersion = "0.0.2"

// ChatLab 的訊息種類編號。
const (
	clText      = 0
	clImage     = 1
	clVoice     = 2
	clVideo     = 3
	clFileType  = 4
	clEmoji     = 5
	clLink      = 7
	clLocation  = 8
	clRedPacket = 20
	clTransfer  = 21
	clPoke      = 22
	clCall      = 23
	clShare     = 24
	clReply     = 25
	clForward   = 26
	clContact   = 27
	clSystem    = 80
	clRecall    = 81
	clOther     = 99
)

// flexString 也收數字：有些工具會把編號寫成數字，照原樣留下每一位數。
type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && (b[0] == '-' || b[0] >= '0' && b[0] <= '9') {
		*f = flexString(b)
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s, jsontext.AllowInvalidUTF8(true)); err != nil {
		return err
	}
	*f = flexString(s)
	return nil
}

type clHeader struct {
	Type    string         `json:"_type,omitzero"`
	Chatlab clInfo         `json:"chatlab"`
	Meta    clMeta         `json:"meta"`
	Unknown jsontext.Value `json:",embed"`
}

type clInfo struct {
	Version     string         `json:"version"`
	ExportedAt  int64          `json:"exportedAt"`
	Generator   string         `json:"generator,omitzero"`
	Description string         `json:"description,omitzero"`
	Unknown     jsontext.Value `json:",embed"`
}

type clMeta struct {
	Name        string         `json:"name"`
	Platform    string         `json:"platform"`
	Type        string         `json:"type"`
	GroupID     flexString     `json:"groupId,omitzero"`
	GroupAvatar string         `json:"groupAvatar,omitzero"`
	OwnerID     flexString     `json:"ownerId,omitzero"`
	Unknown     jsontext.Value `json:",embed"`
}

type clMember struct {
	Type          string         `json:"_type,omitzero"`
	PlatformID    flexString     `json:"platformId"`
	AccountName   string         `json:"accountName"`
	GroupNickname string         `json:"groupNickname,omitzero"`
	Aliases       []string       `json:"aliases,omitzero"`
	Avatar        string         `json:"avatar,omitzero"`
	Roles         []clRole       `json:"roles,omitzero"`
	Unknown       jsontext.Value `json:",embed"`
}

type clRole struct {
	ID      string         `json:"id"`
	Name    string         `json:"name,omitzero"`
	Unknown jsontext.Value `json:",embed"`
}

type clMessage struct {
	Type          string         `json:"_type,omitzero"`
	MessageID     flexString     `json:"platformMessageId,omitzero"`
	Sender        flexString     `json:"sender"`
	AccountName   string         `json:"accountName"`
	GroupNickname string         `json:"groupNickname,omitzero"`
	Timestamp     *float64       `json:"timestamp"`
	Kind          *int           `json:"type"`
	Content       *string        `json:"content"`
	ReplyTo       flexString     `json:"replyToMessageId,omitzero"`
	Unknown       jsontext.Value `json:",embed"`
}

// extra.chatlab 的內容。
type (
	clChatExtra struct {
		GroupID     string         `json:"groupId,omitzero"`
		OwnerID     string         `json:"ownerId,omitzero"`
		GroupAvatar string         `json:"groupAvatar,omitzero"`
		Description string         `json:"description,omitzero"`
		Top         jsontext.Value `json:"top,omitzero"`     // 最外層不認得的欄位
		Chatlab     jsontext.Value `json:"chatlab,omitzero"` // chatlab 裡不認得的欄位
		Meta        jsontext.Value `json:"meta,omitzero"`    // meta 裡不認得的欄位
	}
	clPersonExtra struct {
		PlatformID string         `json:"platformId"`
		Aliases    []string       `json:"aliases,omitzero"` // 超過一個別名才有
		Roles      []clRole       `json:"roles,omitzero"`   // 角色有自己的名稱才有
		Unknown    jsontext.Value `json:",embed"`
	}
	clMessageExtra struct {
		Type          *int           `json:"type,omitzero"` // 從內容推不回原本的種類才有
		GroupNickname string         `json:"groupNickname,omitzero"`
		Content       jsontext.Value `json:"content,omitzero"` // 原本是 null 或空的，text 是我們補的說明
		Unknown       jsontext.Value `json:",embed"`
	}
)

// clFile 是一個打開的 ChatLab 檔案。
type clFile struct {
	jsonl    bool
	precise  bool // 平台有真正的帳號編號，不是拿名字充當
	chat     Chat
	persons  map[string]string // platformId → 我們的帳號編號
	names    map[string]string // platformId → 成員清單裡的名字
	nicks    map[string]string
	platform string
}

// strangers 交出不在成員清單裡、但說過話的人（例如已經退群的）。要把訊息看過
// 一遍才知道，所以真的要人物清單時才做。
func (l *clFile) strangers(ctx context.Context, a *Archive, yield func(*Person, error) bool) {
	name := a.files[l.chat.ID]
	seen := map[string]bool{"": true}
	var people []Person
	err := l.collect(ctx, a, name, func(m *clMessage) {
		id := string(m.Sender)
		if seen[id] || l.persons[id] != "" {
			return
		}
		seen[id] = true
		p := Person{ID: l.personID(l.chat.ID, id), Platform: l.platform, Name: m.AccountName}
		if l.precise {
			p.IDs = []Identifier{{Type: "id", Value: id}}
		}
		if SetExtra(&p.Extra, "chatlab", clPersonExtra{PlatformID: id}) == nil {
			people = append(people, p)
		}
	})
	if err != nil {
		yield(nil, err)
		return
	}
	for i := range people {
		if !yield(&people[i], nil) {
			return
		}
	}
}

func (a *Archive) isChatLab(name string) (bool, error) {
	f, err := a.open(name)
	if err != nil {
		return false, err
	}
	defer f.Close()
	l := newLines(f, a.lim.Line)
	for {
		line, err := l.next()
		if err != nil {
			return false, nil
		}
		if line[0] == '#' {
			continue
		}
		var h struct {
			Type    string         `json:"_type"`
			Chatlab jsontext.Value `json:"chatlab"`
		}
		_, err = decode(line, &h, a.lim)
		return err == nil && h.Type == "header" && h.Chatlab.Kind() == '{', nil
	}
}

func (a *Archive) openChatLab(ctx context.Context, name string, jsonl bool) error {
	f, err := a.open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	lab := &clFile{jsonl: jsonl, persons: map[string]string{}, names: map[string]string{}, nicks: map[string]string{}}
	label := a.labels[name]
	var head clHeader
	var members []clMember
	bad := func(line, item int, field, text string) {
		a.issues.add(Issue{Level: Error, File: label, Line: line, Item: item, Field: field, Text: text})
	}
	if jsonl {
		l := newLines(&bounded{f, a.lim.File}, a.lim.Line)
		for headed := false; ; {
			line, ok, err := nextLine(ctx, l, label, &a.issues)
			if err != nil || !ok {
				break
			}
			if line[0] == '#' {
				continue
			}
			if !headed {
				if !decodeLine(line, &head, a.lim, label, l.n, &a.issues) {
					return ErrFormat
				}
				headed = true
				continue
			}
			kind := lineType(line)
			if kind == "message" {
				break
			}
			var m clMember
			if kind == "member" && decodeLine(line, &m, a.lim, label, l.n, &a.issues) {
				members = append(members, m)
			}
		}
	} else {
		w := newWalker(ctx, f, a.lim)
		fields := map[string]jsontext.Value{}
		err := w.object(func(key string) error {
			switch key {
			case "members":
				return w.array(func(i int, v jsontext.Value) error {
					var m clMember
					if decodeLine(v, &m, a.lim, label, w.line(), &a.issues) {
						members = append(members, m)
					}
					return nil
				})
			case "messages":
				if len(fields["meta"]) > 0 && len(fields["chatlab"]) > 0 && members != nil {
					return errStop // 通常前面都有了，不必把整個檔案讀完
				}
				return w.skip()
			}
			v, err := w.value()
			fields[key] = v.Clone()
			return err
		})
		if err != nil && !errors.Is(err, errStop) {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if len(fields["chatlab"]) == 0 {
				return ErrFormat
			}
			bad(w.line(), 0, "", "檔案從這裡開始壞掉，後面沒有讀")
		}
		if len(fields["chatlab"]) == 0 {
			return ErrFormat
		}
		b, err := json.Marshal(fields, json.Deterministic(true), jsontext.AllowInvalidUTF8(true))
		if err != nil {
			return ErrFormat
		}
		if _, err := decode(b, &head, a.lim); err != nil {
			field, text := explain(err)
			bad(0, 0, field, text)
			return ErrFormat
		}
		scrubAny(&head)
	}
	if v := head.Chatlab.Version; !strings.HasPrefix(v, "0.0.") {
		a.issues.add(Issue{Level: Warn, File: label, Field: "chatlab.version", Text: "不是 0.0.x，可能有些內容讀不到"})
	}

	// 有些平台沒有帳號編號，匯出工具會拿名字充當。
	senders := map[string]bool{}
	for _, m := range members {
		lab.precise = lab.precise || string(m.PlatformID) != m.AccountName
		senders[string(m.PlatformID)] = true
	}
	if len(members) == 0 {
		// 沒有成員清單就要從訊息收集，順便看編號是不是名字。
		if err := lab.collect(ctx, a, name, func(m *clMessage) {
			id := string(m.Sender)
			if m.Kind != nil && *m.Kind == clSystem {
				return
			}
			lab.precise = lab.precise || id != m.AccountName
			if !senders[id] {
				senders[id] = true
				members = append(members, clMember{PlatformID: m.Sender, AccountName: m.AccountName, GroupNickname: m.GroupNickname})
			}
		}); err != nil {
			return err
		}
	}

	platform := or(strings.ToLower(strings.TrimSpace(head.Meta.Platform)), "unknown")
	lab.platform = platform
	key := ChatKey{Platform: platform, Kind: "group", Group: string(head.Meta.GroupID), Name: head.Meta.Name}
	if head.Meta.Type == "private" {
		key.Kind, key.Group = "direct", ""
	}
	if lab.precise {
		key.People = slices.Sorted(maps.Keys(senders))
		key.Me = string(head.Meta.OwnerID)
	}
	c := Chat{ID: key.ID(), Platform: platform, Kind: key.Kind, Name: head.Meta.Name, Precision: "second"}
	ex := clChatExtra{GroupID: string(head.Meta.GroupID), OwnerID: string(head.Meta.OwnerID), GroupAvatar: head.Meta.GroupAvatar,
		Description: head.Chatlab.Description, Top: head.Unknown, Chatlab: head.Chatlab.Unknown, Meta: head.Meta.Unknown}
	if err := SetExtra(&c.Extra, "chatlab", ex); err != nil {
		return ErrFormat
	}
	seen := map[string]bool{}
	for i, m := range members {
		id := string(m.PlatformID)
		if id == "" || seen[id] {
			bad(0, 0, fmt.Sprintf("members[%d].platformId", i), "沒有填或跟前面重複，已略過")
			continue
		}
		seen[id] = true
		p := Person{ID: lab.personID(c.ID, id), Platform: platform, Name: m.AccountName, Avatar: m.Avatar}
		lab.persons[id], lab.names[id], lab.nicks[id] = p.ID, m.AccountName, m.GroupNickname
		if lab.precise {
			p.IDs = []Identifier{{Type: "id", Value: id}}
		}
		px := clPersonExtra{PlatformID: id, Unknown: m.Unknown}
		if len(m.Aliases) > 0 {
			p.Remark = m.Aliases[0]
			if len(m.Aliases) > 1 || m.Aliases[0] == "" {
				px.Aliases = m.Aliases
			}
		}
		mem := Member{Person: p.ID, Nick: m.GroupNickname}
		for _, r := range m.Roles {
			mem.Roles = append(mem.Roles, r.ID)
			if r.Name != "" || len(r.Unknown) > 0 {
				px.Roles = m.Roles
			}
		}
		if err := SetExtra(&p.Extra, "chatlab", px); err != nil {
			continue
		}
		c.Members = append(c.Members, mem)
		a.found = append(a.found, p)
	}
	if o := string(head.Meta.OwnerID); o != "" {
		c.Me = []string{lab.personID(c.ID, o)}
	}
	lab.chat = c
	a.lab, a.chats = lab, []Chat{c}
	a.files[c.ID] = name
	a.man = Manifest{Format: Format, Version: Version, Generator: head.Chatlab.Generator}
	if t := time.Unix(head.Chatlab.ExportedAt, 0).UTC(); saneTime(t) {
		a.man.Exported = t
	}
	return nil
}

// personID：編號可靠時，同一個帳號在哪個檔案都一樣；只有名字時，不同聊天的
// 同名分開算。
func (l *clFile) personID(chat, id string) string {
	if p := l.persons[id]; p != "" {
		return p
	}
	if l.precise {
		return NewID(l.platform, "person", id)
	}
	return NewID(l.platform, "name", chat, id)
}

func lineType(line []byte) string {
	var t struct {
		Type string `json:"_type"`
	}
	json.Unmarshal(line, &t, jsontext.AllowInvalidUTF8(true))
	return t.Type
}

// collect 把每則訊息都看過一次。
func (l *clFile) collect(ctx context.Context, a *Archive, name string, fn func(*clMessage)) error {
	s := &Stream{a: a, ctx: ctx, file: a.labels[name]}
	// 讀到一半壞掉就用讀得到的部分，真正讀訊息時會再回報。
	l.each(s, name, func(_ []byte, m *clMessage) bool { fn(m); return true }, func(error) {})
	return ctx.Err()
}

func (l *clFile) read(s *Stream, name string, emit func([]byte, *Message) bool, yield func(*Message, error) bool) {
	l.each(s, name, func(raw []byte, cm *clMessage) bool {
		m, field, text := l.message(s, cm)
		if m == nil {
			s.report(Error, field, text+"，這一則略過")
			return true
		}
		return emit(raw, m)
	}, func(err error) { yield(nil, err) })
}

// each 逐則交出 ChatLab 的訊息，.json 也不會整個放進記憶體。
func (l *clFile) each(s *Stream, name string, fn func([]byte, *clMessage) bool, fatal func(error)) {
	f, err := s.a.open(name)
	if err != nil {
		s.Issues.add(Issue{Level: Error, File: s.file, Text: "檔案打不開"})
		fatal(err)
		return
	}
	defer f.Close()
	lim := s.a.lim
	if l.jsonl {
		in := newLines(&bounded{f, lim.File}, lim.Line)
		for {
			line, ok, err := nextLine(s.ctx, in, s.file, &s.Issues)
			if err != nil {
				fatal(err)
				return
			}
			if !ok {
				return
			}
			if line[0] == '#' {
				continue
			}
			s.line = in.n
			m := new(clMessage)
			if !bytes.Contains(line, []byte(`"message"`)) || !decodeClean(line, m, lim) || m.Type != "message" {
				switch lineType(line) {
				case "header", "member":
				case "message":
					decodeLine(line, m, lim, s.file, in.n, &s.Issues)
				default:
					s.report(Error, "_type", "不是 header、member 或 message，這一行略過")
				}
				continue
			}
			if mayHaveControls(line) && scrubAny(m) {
				s.report(Warn, "", "有看不見的控制字元，已拿掉")
			}
			if !fn(line, m) {
				return
			}
		}
	}
	w := newWalker(s.ctx, f, lim)
	stop := false
	err = w.object(func(key string) error {
		if key != "messages" {
			return w.skip()
		}
		return w.array(func(i int, v jsontext.Value) error {
			s.line, s.item = w.line(), i+1
			m := new(clMessage)
			before := len(s.Issues.List)
			ok := decodeLine(v, m, lim, s.file, s.line, &s.Issues)
			for j := before; j < len(s.Issues.List); j++ {
				s.Issues.List[j].Item = s.item
			}
			if ok && !fn(v, m) {
				stop = true
				return errStop
			}
			return nil
		})
	})
	if err != nil && !stop {
		if s.ctx.Err() == nil {
			s.report(Error, "", "檔案從這裡開始壞掉，後面沒有讀")
			err = fmt.Errorf("第 %d 行之後讀不出來", w.line())
		}
		fatal(err)
	}
}

func decodeClean(b []byte, v any, lim Limits) bool {
	replaced, err := decode(b, v, lim)
	return err == nil && !replaced
}

func (l *clFile) message(s *Stream, cm *clMessage) (m *Message, field, text string) {
	if cm.Timestamp == nil {
		return nil, "timestamp", "沒有填"
	}
	ts := *cm.Timestamp
	if ts >= 1e11 && ts < 1e14 {
		s.report(Warn, "timestamp", "要用秒，這裡是毫秒，已換算")
		ts /= 1000
	}
	if math.Abs(ts) > 1e11 {
		return nil, "timestamp", "時間不合理（要在 1970 到 2100 年之間）"
	}
	sec, frac := math.Modf(ts)
	at := time.Unix(int64(sec), int64(math.Round(frac*1e6))*1000).UTC()
	if !saneTime(at) || ts <= 0 {
		return nil, "timestamp", "時間不合理（要在 1970 到 2100 年之間）"
	}
	m = &Message{ID: string(cm.MessageID), Time: at}
	id := string(cm.Sender)
	kind := clOther
	if cm.Kind != nil {
		kind = *cm.Kind
	} else {
		s.report(Warn, "type", "沒有填，當成其他")
	}
	if id != "" {
		m.From = l.personID(l.chat.ID, id)
	}
	if name, listed := l.names[id]; cm.AccountName != "" && (!listed || name != cm.AccountName) {
		m.As = &As{Name: cm.AccountName}
	}
	if cm.Content != nil {
		m.Text = *cm.Content
	}
	if cm.ReplyTo != "" {
		m.ReplyTo = &Reply{Type: "message", ID: string(cm.ReplyTo)}
	}
	fromChatLab(m, kind)
	ex := clMessageExtra{Unknown: cm.Unknown}
	if say := placeholder(kind); m.Text == "" && (cm.Content == nil || say != "") {
		m.Text = say
		ex.Content = jsontext.Value(`""`)
		if cm.Content == nil {
			ex.Content = jsontext.Value("null")
		}
	}
	if cm.GroupNickname != l.nicks[id] {
		ex.GroupNickname = cm.GroupNickname
	}
	if toChatLab(m) != kind {
		ex.Type = &kind
	}
	if ex.Type != nil || ex.GroupNickname != "" || len(ex.Unknown) > 0 || len(ex.Content) > 0 {
		if err := SetExtra(&m.Extra, "chatlab", ex); err != nil {
			return nil, "", "內容讀不出來"
		}
	}
	return m, "", ""
}

// placeholder 是沒有內容時的說明，讓只看 text 的軟體知道這則是什麼。
func placeholder(kind int) string {
	switch kind {
	case clText, clReply:
		return ""
	case clImage:
		return "[照片]"
	case clVoice:
		return "[語音]"
	case clVideo:
		return "[影片]"
	case clFileType:
		return "[檔案]"
	case clEmoji:
		return "[貼圖]"
	case clLink:
		return "[連結]"
	case clLocation:
		return "[位置]"
	case clRedPacket:
		return "[紅包]"
	case clTransfer:
		return "[轉帳]"
	case clPoke:
		return "[拍一拍]"
	case clCall:
		return "[通話]"
	case clShare:
		return "[分享]"
	case clForward:
		return "[聊天記錄]"
	case clContact:
		return "[名片]"
	case clSystem:
		return "[系統訊息]"
	case clRecall:
		return "[已收回]"
	}
	return "[其他]"
}

// fromChatLab 依 ChatLab 的種類補上 parts、event 或 recalled。
func fromChatLab(m *Message, kind int) {
	part := func(typ string) { m.Parts = []Part{{Type: typ, Text: m.Text}} }
	switch kind {
	case clText, clReply:
	case clImage:
		part("photo")
	case clVoice:
		part("voice")
	case clVideo:
		part("video")
	case clFileType:
		part("file")
	case clEmoji:
		part("sticker")
	case clLink:
		part("link")
	case clLocation:
		part("location")
	case clRedPacket:
		part("money")
		m.Parts[0].Kind = "red_packet"
	case clTransfer:
		part("money")
		m.Parts[0].Kind = "transfer"
	case clPoke:
		part("poke")
	case clCall:
		part("call")
	case clShare:
		part("card")
	case clForward:
		part("forward")
	case clContact:
		part("contact")
	case clSystem:
		m.Event = &Event{Type: "unknown"}
	case clRecall:
		m.Recalled = &Change{}
	case clOther:
		part("unknown")
	default:
		part("chatlab.type_" + strconv.Itoa(kind))
	}
}

// toChatLab 決定一則訊息在 ChatLab 是哪一種。
func toChatLab(m *Message) int {
	if m.Recalled != nil {
		return clRecall
	}
	if m.Event != nil {
		return clSystem
	}
	p := mainPart(m)
	if p == nil {
		if m.ReplyTo != nil && m.ReplyTo.ID != "" && m.ReplyTo.Type != "story" {
			return clReply
		}
		return clText
	}
	switch p.Type {
	case "photo":
		return clImage
	case "voice", "audio":
		return clVoice
	case "video":
		return clVideo
	case "file":
		return clFileType
	case "sticker", "emoji", "dice":
		return clEmoji
	case "link":
		return clLink
	case "location":
		return clLocation
	case "money":
		if p.Kind == "red_packet" {
			return clRedPacket
		}
		return clTransfer
	case "poke":
		return clPoke
	case "call":
		return clCall
	case "card":
		return clShare
	case "forward":
		return clForward
	case "contact":
		return clContact
	}
	if n, ok := strings.CutPrefix(p.Type, "chatlab.type_"); ok {
		if k, err := strconv.Atoi(n); err == nil {
			return k
		}
	}
	return clOther
}

// mainPart 是第一塊不是文字的內容。文字裡夾的小表情不算，那還是一則文字。
func mainPart(m *Message) *Part {
	for i := range m.Parts {
		switch p := &m.Parts[i]; p.Type {
		case "text":
		case "emoji":
			if len(m.Parts) == 1 {
				return p
			}
		default:
			return p
		}
	}
	return nil
}

var errStop = errors.New("stop")

// walker 逐項走過一個很大的 JSON，任何一項都不能超過上限。
type walker struct {
	ctx   context.Context
	d     *jsontext.Decoder
	in    *meter
	lim   Limits
	count int
}

// meter 限制還沒處理完的位元組數，並記住換行在哪裡，好算出行號。
type meter struct {
	r        io.Reader
	read     int64 // 已經讀進來的
	allow    int64 // 最多可以讀到哪裡
	newlines []int64
	passed   int
}

func (m *meter) Read(p []byte) (int, error) {
	if m.read >= m.allow {
		return 0, ErrTooBig
	}
	n, err := m.r.Read(p[:min(int64(len(p)), m.allow-m.read)])
	for i := 0; i < n; {
		j := bytes.IndexByte(p[i:n], '\n')
		if j < 0 {
			break
		}
		m.newlines = append(m.newlines, m.read+int64(i+j))
		i += j + 1
	}
	m.read += int64(n)
	return n, err
}

func newWalker(ctx context.Context, r io.Reader, lim Limits) *walker {
	br := bufio.NewReader(&bounded{r, lim.File})
	if b, _ := br.Peek(3); string(b) == "\ufeff" {
		br.Discard(3)
	}
	w := &walker{ctx: ctx, in: &meter{r: br}, lim: lim}
	w.d = jsontext.NewDecoder(w.in, jsontext.AllowInvalidUTF8(true))
	w.step()
	return w
}

// step 在讀下一項之前把額度補滿，順便看有沒有取消。
func (w *walker) step() error {
	off := w.d.InputOffset()
	w.in.allow = off + int64(w.lim.Line) + 1<<20
	n := 0
	for n < len(w.in.newlines) && w.in.newlines[n] < off {
		n++
	}
	w.in.passed += n
	w.in.newlines = w.in.newlines[:copy(w.in.newlines, w.in.newlines[n:])]
	if w.count++; w.count%256 == 0 {
		return w.ctx.Err()
	}
	return nil
}

// line 是剛讀完的那一項在第幾行結束。
func (w *walker) line() int {
	n := w.in.passed + 1
	for _, at := range w.in.newlines {
		if at < w.d.InputOffset() {
			n++
		}
	}
	return n
}

func (w *walker) value() (jsontext.Value, error) {
	if err := w.step(); err != nil {
		return nil, err
	}
	return w.d.ReadValue()
}

func (w *walker) token() (jsontext.Token, error) {
	if err := w.step(); err != nil {
		return jsontext.Token{}, err
	}
	return w.d.ReadToken()
}

// skip 跳過一整項，不管多大都不會放進記憶體。
func (w *walker) skip() error {
	base := w.d.StackDepth()
	for {
		if _, err := w.token(); err != nil {
			return err
		}
		if w.d.StackDepth() <= base {
			return nil
		}
	}
}

func (w *walker) object(fn func(key string) error) error {
	if t, err := w.token(); err != nil {
		return err
	} else if t.Kind() != '{' {
		return ErrFormat
	}
	for {
		t, err := w.token()
		if err != nil {
			return err
		}
		if t.Kind() == '}' {
			return nil
		}
		if err := fn(t.String()); err != nil {
			return err
		}
	}
}

func (w *walker) array(fn func(i int, v jsontext.Value) error) error {
	if w.d.PeekKind() != '[' {
		return w.skip()
	}
	if _, err := w.token(); err != nil {
		return err
	}
	for i := 0; ; i++ {
		if err := w.step(); err != nil {
			return err
		}
		if w.d.PeekKind() == ']' {
			_, err := w.d.ReadToken()
			return err
		}
		v, err := w.d.ReadValue()
		if err != nil {
			return err
		}
		if err := fn(i, v); err != nil {
			return err
		}
	}
}
