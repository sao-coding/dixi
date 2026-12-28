package chat

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"dixi/internal/chatfile"

	"golang.org/x/text/unicode/norm"
)

// 這個檔案把存著的紀錄換成 dixi-chat 的寫法，讀回來的在 import_dixichat.go。
//
// Dixi 自己才用得到的放在 extra.dixi：原本的對話編號，和從共同欄位推不回來的東西。
// 每一則寫好都會先照讀的方式讀一次，不一樣的才寫，所以大部分的訊息都沒有這一段。

const dixi = "dixi" // extra 裡的名字

type (
	chatNote struct {
		ID     string `json:"id"`
		Source string `json:"source"`
		Type   string `json:"type,omitzero"`
		Parent string `json:"parent,omitzero"`
		Title  string `json:"title,omitzero"`
		Folder string `json:"folder,omitzero"`
	}
	personNote struct {
		Seen int64  `json:"seen,omitzero"`
		Name string `json:"name,omitzero"`
	}
	sayNote struct {
		Kind *Kind   `json:"kind,omitzero"`
		Pic  *Pic    `json:"pic,omitzero"`
		Text *string `json:"text,omitzero"` // 有看不見的字，所以寫成 "\x00" 這樣
		Who  *string `json:"who,omitzero"`
		Lone bool    `json:"lone,omitzero"` // 只有你說的話，見 Msg.Lone
	}
)

// Pack 把對話和訊息換成 dixi-chat 的寫法，順便記下用到的帳號。可以同時處理好幾個對話。
type Pack struct {
	folk  *Folk
	plain bool // 給 ChatLab 用的，不寫 extra.dixi
	old   map[*Account][]string

	mu     sync.Mutex
	people map[string]*chatfile.Person
}

// NewPack 開始一次匯出。plain 是只寫共同的欄位。
func NewPack(f *Folk, plain bool) *Pack {
	if f == nil {
		f = &Folk{}
	}
	f.labels()
	p := &Pack{folk: f, plain: plain, old: map[*Account][]string{}, people: map[string]*chatfile.Person{}}
	for k, as := range f.used {
		for _, a := range as {
			if k[1] != a.Name {
				p.old[a] = append(p.old[a], k[1])
			}
		}
	}
	return p
}

// People 是到目前為止用到的帳號，編號 → 帳號。
func (p *Pack) People() map[string]*chatfile.Person {
	p.mu.Lock()
	defer p.mu.Unlock()
	return maps.Clone(p.people)
}

// Key 用來認出 c 是不是檔案裡的某個聊天。
func (p *Pack) Key(c *Conv) chatfile.ChatKey {
	x, _ := p.Chat(c, "")
	p.mu.Lock()
	defer p.mu.Unlock()
	return chatfile.KeyOf(x, p.people)
}

// ChatID 是一個對話在檔案裡的編號，也是檔名，看不出是誰。
func ChatID(source, id string) string { return chatfile.NewID(InfoOf(source).App, id) }

// Made 是我們自己算出來的編號，不是平台給的。
func Made(id string) bool { return ourOwn.MatchString(id) }

// Mine 是你在這個對話裡的名字，me 是在這個平台上的。
func (c *Conv) Mine(me string) string { return c.self(me) }

// Discord 的名字存成「暱稱（帳號）」，寫到檔案裡時分開。
func withUser(source, name, user string) string {
	switch {
	case source != DiscordSource || user == "" || name == user || strings.HasSuffix(name, "（"+user+"）"):
		return name
	case name == "":
		return user
	}
	return name + "（" + user + "）"
}

func withoutUser(source, name, user string) string {
	if source != DiscordSource || user == "" {
		return name
	}
	return strings.TrimSuffix(name, "（"+user+"）")
}

func username(ids []chatfile.Identifier) string {
	for _, x := range ids {
		if x.Type == "username" {
			return x.Value
		}
	}
	return ""
}

func (p *Pack) keep(x *chatfile.Person) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.people[x.ID] = x
}

func (p *Pack) has(id string) *chatfile.Person {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.people[id]
}

// account 是一個有編號的帳號在檔案裡的編號。
func (p *Pack) account(a *Account) string {
	app := InfoOf(a.Source).App
	id := chatfile.NewID(app, "person", a.ID)
	if p.has(id) != nil {
		return id
	}
	x := &chatfile.Person{}
	if a.JSON != "" && json.Unmarshal([]byte(seen(a.JSON)), x, loose) != nil {
		x = &chatfile.Person{}
	}
	x.ID, x.Platform = id, app
	x.IDs = slices.DeleteFunc(x.IDs, func(i chatfile.Identifier) bool { return i.Type == "" || i.Value == "" })
	if !slices.ContainsFunc(x.IDs, func(i chatfile.Identifier) bool { return i.Value == a.ID }) {
		x.IDs = append([]chatfile.Identifier{{Type: "id", Value: a.ID}}, x.IDs...)
	}
	user := username(x.IDs)
	x.Name = withoutUser(a.Source, a.Name, user)
	for _, n := range p.old[a] {
		if n = withoutUser(a.Source, n, user); n != x.Name && !slices.Contains(x.OldNames, n) {
			x.OldNames = append(x.OldNames, n)
		}
	}
	slices.Sort(x.OldNames)
	if onDisk.MatchString(x.Avatar) {
		x.Avatar = ""
	}
	cleanExtra(x.Extra)
	if !p.plain {
		n := personNote{Seen: a.Seen}
		if withUser(a.Source, x.Name, user) != a.Name {
			n.Name = a.Name
		}
		chatfile.SetExtra(&x.Extra, dixi, n)
	}
	p.keep(x)
	return id
}

// ref 是對話裡叫這個名字的人。平台有給編號就用帳號；沒有的話，不同對話的同名分開算，不能確定是同一個人。
func (p *Pack) ref(c *Conv, who string) string {
	if a := p.folk.at[[2]string{c.Source, p.folk.ID(c.Source, p.folk.Now(c.Source, who))}]; a != nil {
		return p.account(a)
	}
	app := InfoOf(c.Source).App
	id := chatfile.NewID(app, "name", c.ID, who)
	if p.has(id) == nil {
		p.keep(&chatfile.Person{ID: id, Platform: app, Name: who})
	}
	return id
}

// whom 把存著的帳號編號或名字換成檔案裡的編號。
func (p *Pack) whom(c *Conv) func(string) string {
	return func(s string) string {
		if a := p.folk.at[[2]string{c.Source, s}]; a != nil {
			return p.account(a)
		}
		return p.ref(c, s)
	}
}

// Chat 是一個對話。c.Msgs 只拿來看哪些只有你說的話；整個都是的，c.OnlyMe 要先填好。me 是你在裡面的名字，不知道就空著。shelves 是它上面的伺服器和分類，只有名字，沒有訊息。
func (p *Pack) Chat(c *Conv, me string) (out chatfile.Chat, shelves []chatfile.Chat) {
	if c.JSON != "" && json.Unmarshal([]byte(seen(c.JSON)), &out, loose) != nil {
		out = chatfile.Chat{}
	}
	app, whom := InfoOf(c.Source).App, p.whom(c)
	out.ID, out.Platform, out.Kind, out.Name, out.Precision, out.Parent, out.Me = ChatID(c.Source, c.ID), app, c.Form(), c.Title, c.Precision, "", nil
	if c.Precision == "" && c.Source == LineSource {
		out.Precision = Minute
	}
	if c.Server() {
		space, _, _ := strings.Cut(c.ID, "/")
		root := chatfile.Chat{ID: ChatID(c.Source, space), Platform: app, Kind: "space", Name: c.Title}
		shelves = append(shelves, root)
		out.Name, out.Parent = c.Channel, root.ID
		up := c.Parent
		if (up == "" || up == space) && c.Folder != "" {
			up = space + "/#" + c.Folder
		}
		if up != "" && up != space {
			up := chatfile.Chat{ID: ChatID(c.Source, up), Platform: app, Kind: KindCategory, Name: c.Folder, Parent: root.ID}
			if out.Kind == KindThread { // 它的頻道沒有一起匯出時才用得到
				up.Kind = KindForum
			}
			shelves = append(shelves, up)
			out.Parent = up.ID
		}
	}
	if me != "" {
		out.Me = []string{whom(me)}
	}
	at := map[string]int{}
	list := out.Members
	out.Members = nil
	for _, w := range c.People {
		if id := p.ref(c, w); at[id] == 0 {
			out.Members = append(out.Members, chatfile.Member{Person: id})
			at[id] = len(out.Members)
		}
	}
	for _, m := range list {
		if m.Person = whom(m.Person); at[m.Person] > 0 {
			out.Members[at[m.Person]-1] = m
		} else {
			out.Members = append(out.Members, m)
			at[m.Person] = len(out.Members)
		}
	}
	cleanExtra(out.Extra)
	if !p.plain {
		whole := func(m chatfile.Missing) bool { return m.Type == "others" && m.From.IsZero() && m.To.IsZero() }
		if !c.OnlyMe { // 後來又匯入了有對方的那份
			out.Missing = slices.DeleteFunc(out.Missing, whole)
		}
		if m, ok := c.lone(); ok && !slices.ContainsFunc(out.Missing, whole) {
			out.Missing = append(out.Missing, m)
		}
		if !slices.ContainsFunc(out.Missing, func(m chatfile.Missing) bool { return m.Type == "media" }) {
			out.Missing = append(out.Missing, chatfile.Missing{Type: "media"}) // Dixi 只記有照片，沒有存照片
		}
		n := chatNote{ID: c.ID, Source: c.Source, Type: c.Type}
		if c.Server() {
			n.Parent, n.Title, n.Folder = c.Parent, c.Title, c.Folder
		}
		chatfile.SetExtra(&out.Extra, dixi, n)
	}
	return out, shelves
}

// lone 說明少了對方說的話。整個聊天都是的不寫起訖，只有一部分的寫那一段。
func (c *Conv) lone() (out chatfile.Missing, ok bool) {
	out.Type = "others"
	if c.OnlyMe {
		return out, true
	}
	for _, m := range c.Msgs {
		if t := time.UnixMilli(m.T).UTC(); m.Lone && m.T > 0 && t.Year() <= 2100 {
			if !ok || t.Before(out.From) {
				out.From = t
			}
			if t.After(out.To) {
				out.To = t
			}
			ok = true
		}
	}
	return out, ok
}

// Message 是一則訊息。時間不合理、格式放不進去的回傳 nil。
func (p *Pack) Message(c *Conv, m Msg) *chatfile.Message {
	at := time.UnixMilli(m.T).UTC()
	if m.T <= 0 || at.Year() > 2100 {
		return nil
	}
	x := m.More
	if x == nil {
		x = &More{}
	}
	out := &chatfile.Message{}
	if x.JSON != "" && json.Unmarshal([]byte(seen(x.JSON)), out, loose) != nil {
		out = &chatfile.Message{}
	}
	eachRef(out, p.whom(c))
	cleanMessage(out)
	out.ID, out.Time, out.Text = x.ID, at, visible(m.Text)
	if x.Edited > 0 && out.Edited == nil {
		out.Edited = &chatfile.Change{At: time.UnixMilli(x.Edited).UTC()}
	}
	if x.Reply != "" {
		if out.ReplyTo == nil {
			out.ReplyTo = &chatfile.Reply{}
		}
		out.ReplyTo.ID = x.Reply
	}

	// 是誰說的
	a := p.folk.at[[2]string{c.Source, x.By}]
	if a == nil {
		a = p.folk.at[[2]string{c.Source, p.folk.ID(c.Source, p.folk.Now(c.Source, m.Who))}]
	}
	who := m.Who
	switch {
	case a != nil:
		out.From = p.account(a)
		if user := username(p.has(out.From).IDs); m.Who != a.Name {
			out.As = cmp.Or(out.As, &chatfile.As{})
			out.As.Name = withoutUser(c.Source, m.Who, user)
			who = withUser(c.Source, out.As.Name, user)
		}
	case m.Who != "" || m.Kind != System: // 沒有名字的是刪掉的帳號；系統訊息本來就沒有人說
		out.From = p.ref(c, m.Who)
	}

	// 說了什麼
	if len(out.Parts) == 0 {
		if y := stand(m.Kind, m.Pic, m.Text); y != nil {
			out.Parts = []chatfile.Part{*y}
		}
	}
	if k, _, _ := sayOf(c.Source, out); m.Kind == System && k != System && out.Event == nil && !botCommand.MatchString(m.Text) {
		out.Event = &chatfile.Event{Type: "unknown"}
	}
	if out.Text == "" {
		out.Text = spoken(out)
	}
	if !p.plain {
		n := sayNote{Lone: m.Lone && !c.OnlyMe} // 整個都是的，寫在聊天的 missing
		k, pic, text := sayOf(c.Source, out)
		if k != m.Kind {
			n.Kind = &m.Kind
		}
		if pic != m.Pic {
			n.Pic = &m.Pic
		}
		if text != m.Text {
			n.Text = new(strconv.QuoteToASCII(m.Text))
		}
		if who != m.Who || visible(who) != who {
			n.Who = new(strconv.QuoteToASCII(m.Who))
		}
		if n != (sayNote{}) {
			chatfile.SetExtra(&out.Extra, dixi, n)
		}
	}
	return out
}

// visible 拿掉看不見的控制字元和壞掉的字，檔案裡不能有。
func visible(s string) string {
	bad := func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' }
	if utf8.ValidString(s) && !strings.ContainsFunc(s, bad) {
		return s
	}
	return strings.Map(func(r rune) rune {
		if bad(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, "\ufffd"))
}

var hidden = regexp.MustCompile(`\\[bf]|\\u00(?:0[0-8bcef]|1[0-9a-f]|7f|[89][0-9a-f])|[\x{7f}-\x{9f}]`)

// seen 把 JSON 裡每一段字都拿掉看不見的控制字元。大部分都沒有，先看一眼就好。
func seen(s string) string {
	if utf8.ValidString(s) && !hidden.MatchString(s) {
		return s
	}
	var x any
	if json.Unmarshal([]byte(s), &x, loose) != nil {
		return ""
	}
	var walk func(any) any
	walk = func(x any) any {
		switch x := x.(type) {
		case string:
			return visible(x)
		case []any:
			for i := range x {
				x[i] = walk(x[i])
			}
		case object:
			for k, y := range x {
				x[k] = walk(y)
			}
		}
		return x
	}
	b, _ := json.Marshal(walk(x), json.Deterministic(true))
	return string(b)
}

// eachRef 把一則訊息裡提到的每個帳號（說話的人除外）換成別的寫法。
func eachRef(m *chatfile.Message, fn func(string) string) {
	set := func(s *string) {
		if *s != "" {
			*s = fn(*s)
		}
	}
	all := func(l []string) {
		for i := range l {
			set(&l[i])
		}
	}
	for i := range m.Reactions {
		all(m.Reactions[i].By)
	}
	for i := range m.Mentions {
		if m.Mentions[i].Type == "person" {
			set(&m.Mentions[i].ID)
		}
	}
	if m.Event != nil {
		set(&m.Event.By)
		all(m.Event.To)
	}
	if m.Edited != nil {
		set(&m.Edited.By)
	}
	if m.Recalled != nil {
		set(&m.Recalled.By)
	}
	if m.ReplyTo != nil {
		set(&m.ReplyTo.From)
	}
	if m.ForwardedFrom != nil {
		set(&m.ForwardedFrom.From)
	}
	for i := range m.Parts {
		x := &m.Parts[i]
		set(&x.Person)
		all(x.To)
		for k := range x.Options {
			all(x.Options[k].By)
		}
		for k := range x.Messages {
			set(&x.Messages[k].From)
			eachRef(&x.Messages[k], fn)
		}
	}
}

// ---------- 不該帶出去的 ----------

// leaky 是可能有電腦上的位置或上網位置的資料。先看一眼，大部分都不用解開。
var (
	leaky = regexp.MustCompile(`(?i)"ip(?:_?addr(?:ess)?)?"\s*:|"(?:[a-z]:(?:\\\\|/)|\\\\\\\\|file:|/(?:users|home|mnt|media|volumes|tmp|var)/)`)
	ipKey = regexp.MustCompile(`(?i)^ip(?:_?addr(?:ess)?)?$`)
)

func cleanValue(v *jsontext.Value) {
	if len(*v) == 0 || !leaky.Match(*v) {
		return
	}
	var x any
	if json.Unmarshal(*v, &x, loose) != nil {
		*v = nil
		return
	}
	var walk func(any) any
	walk = func(x any) any {
		switch x := x.(type) {
		case string:
			if onDisk.MatchString(x) {
				return x[strings.LastIndexAny(x, `/\`)+1:]
			}
		case []any:
			for i := range x {
				x[i] = walk(x[i])
			}
		case object:
			for k, y := range x {
				if ipKey.MatchString(k) {
					delete(x, k)
				} else {
					x[k] = walk(y)
				}
			}
		}
		return x
	}
	*v, _ = json.Marshal(walk(x), json.Deterministic(true), jsontext.AllowInvalidUTF8(true))
}

func cleanExtra(e chatfile.Extra) {
	for k, v := range e {
		cleanValue(&v)
		e[k] = v
	}
}

func cleanMessage(m *chatfile.Message) {
	cleanExtra(m.Extra)
	cleanValue(&m.Unknown)
	m.Reactions = slices.DeleteFunc(m.Reactions, func(r chatfile.Reaction) bool { return r.Emoji == "" && r.ID == "" })
	for i := range m.Parts {
		x := &m.Parts[i]
		x.Path = "" // 沒有把檔案一起放進去
		if onDisk.MatchString(x.URL) {
			x.URL = ""
		}
		cleanValue(&x.Raw)
		cleanValue(&x.Unknown)
		for k := range x.Messages {
			cleanMessage(&x.Messages[k])
		}
	}
}

// ---------- 訊息的種類 ----------

// stand 是只知道有一張照片、一個貼圖，沒有其他資料時的寫法。文字訊息是 nil。
func stand(k Kind, p Pic, text string) *chatfile.Part {
	x := &chatfile.Part{Type: map[Pic]string{Sticker: "sticker", Photo: "photo", Video: "video", Gif: "photo", Audio: "voice", Link: "link", Call: "call", File: "file"}[p]}
	if p == Gif {
		x.Mime = "image/gif"
	}
	if p == Link && lineLink.MatchString(text) {
		x.URL = visible(text)
	}
	if x.Type == "" {
		if k != Media {
			return nil
		}
		x.Type = "unknown"
	}
	if text == "" {
		x.Text = spokenPart(x)
	}
	return x
}

var partNames = map[string]string{"photo": "照片", "video": "影片", "voice": "語音", "audio": "音檔", "file": "檔案", "sticker": "貼圖", "emoji": "表情", "link": "連結",
	"location": "位置", "contact": "名片", "call": "通話", "poll": "投票", "money": "轉帳", "poke": "拍一拍", "card": "分享", "interactive": "卡片", "forward": "聊天記錄", "dice": "骰子"}

func spokenPart(x *chatfile.Part) string {
	if x.Mime == "image/gif" {
		return "[GIF]"
	}
	return "[" + cmp.Or(partNames[x.Type], "不是文字的訊息") + "]"
}

// spoken 是沒有文字的訊息怎麼用一句話說，看不懂種類的軟體才有東西可以顯示。
func spoken(m *chatfile.Message) string {
	if x := mainOf(m); x != nil {
		return spokenPart(x)
	}
	switch {
	case m.Recalled != nil:
		return "[已收回]"
	case m.Event != nil:
		return "[系統訊息]"
	}
	return "[空的訊息]"
}

// mainOf 是第一塊不是文字的內容。文字裡夾的小表情還是文字。
func mainOf(m *chatfile.Message) *chatfile.Part {
	for i := range m.Parts {
		if x := &m.Parts[i]; x.Type != "text" && (x.Type != "emoji" || len(m.Parts) == 1) {
			return x
		}
	}
	return nil
}

// stamp1 是軟體寫的「[照片]」，不是人打的。
var stamp1 = regexp.MustCompile(`^\[[^\[\]\n]{1,24}\]$`)

// sayOf 看一則 dixi-chat 的訊息是人打的字、圖片貼圖，還是平台自己寫的。
func sayOf(source string, m *chatfile.Message) (k Kind, p Pic, text string) {
	text = strings.TrimSpace(norm.NFC.String(m.Text))
	if x := mainOf(m); x != nil {
		k = Media
		switch x.Type {
		case "sticker", "emoji", "dice":
			p = Sticker
		case "photo":
			if p = Photo; x.Mime == "image/gif" {
				p = Gif
			}
		case "video":
			p = Video
		case "voice", "audio":
			p = Audio
		case "file":
			p = File
		case "link", "card":
			p = Link
		case "call":
			if p = Call; source == LineSource {
				k = System
			}
		case "money", "poll", "interactive":
			k = System
		}
	}
	switch {
	case m.Event != nil || m.Recalled != nil || m.Auto: // 收回的不想讓人看到，自動回覆不是他說的
		k = System
	case k == Text && (text == "" || text == "[空的訊息]"):
		k, text = Media, ""
	case k != Text:
	case InfoOf(source).App == "messenger" || source == "instagram":
		if isSystem(text) {
			k = System
		}
	case source == DiscordSource && botCommand.MatchString(text):
		k = System
	}
	if k != Text && stamp1.MatchString(text) {
		text = ""
	}
	return k, p, text
}
