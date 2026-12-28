package chat

import (
	"bytes"
	"cmp"
	"encoding/csv"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"
)

// discordPackage 是 Discord 官方的資料包（package.zip）。裡面只有你自己說的話，所以每一則都標成 Msg.Lone。
//
//	Account/user.json              你是誰
//	Messages/index.json            頻道編號 → 名稱
//	Messages/c<編號>/channel.json   種類、伺服器、一對一的對方編號
//	Messages/c<編號>/messages.json  你說的話；2024 年以前是 messages.csv
//
// 最外層資料夾的名稱會跟著 Discord 的語言變，所以只看裡面的檔名。再舊一點的，編號前面沒有 c。
type discordPackage struct{}

var (
	packChat  = regexp.MustCompile(`(?i)(?:^|/)c?(\d{15,22})/(channel\.json|messages\.(?:json|csv))$`)
	packIndex = regexp.MustCompile(`(?i)(?:^|/)index\.json$`)
	packUser  = regexp.MustCompile(`(?i)(?:^|/)user\.json$`)
	packLog   = regexp.MustCompile(`(?i)(?:^|/)events-\d[^/]*\.json$`)
)

func (discordPackage) About() About {
	return About{
		Sources: []Info{discordInfo},
		Ext:     ".json .csv",
		File:    regexp.MustCompile(`(?i)^package(?:[ _(-]*\d+\)?)?(?:\.zip)?$`),
		Peek:    true,
		Guide: &Guide{
			Tab: "Discord", Name: "官方資料包", Brief: "只有你說的話，帳號沒有風險",
			Steps: []string{"在 Discord 打開「使用者設定」，點「資料與隱私」。",
				"找到「要求您的資料」，只勾「帳號」和「訊息」就夠了。手機版只能全部一起要。",
				"等 Discord 寄信，最久要等 30 天。信裡的連結 30 天內有效。",
				"下載 package.zip，不用解開，再回到這裡。"},
			Notes: []Note{{Title: "拿得到什麼", Text: "裡面沒有對方的話，所以只用來看你的用字，和你每個月說了幾則。算不出多久回，也不會拿去教 AI 怎麼回話。"}},
			Link:  Web{"看 Discord 的官方說明", "https://support.discord.com/hc/articles/360004027692"},
		},
	}
}

// Skip 是活動紀錄，常常有好幾 GB，跟聊天無關，不要打開。
func (discordPackage) Skip(name string) bool { return packLog.MatchString(name) }

func (discordPackage) Match(f *Entry) bool {
	switch {
	case packChat.MatchString(f.Name):
		return true
	case packIndex.MatchString(f.Name):
		return f.packNames() != nil
	case packUser.MatchString(f.Name):
		id, _ := f.packOwner()
		return id != ""
	}
	return false
}

// pack 是從資料包的一個檔案讀到的，全部讀完才拼得起來，見 joinPacks。
type pack struct {
	at    string            // 屬於哪個資料夾：對話和目錄是放訊息的那個，帳號是整個資料包
	names map[string]string // 頻道編號 → 名稱
	owner string            // 你的帳號編號
	label string            // 你的名字
	json  string
	// 下面是對話才有的
	id, name     string
	guild, space string
	with         []string // 一對一的兩個帳號
}

func (f *Entry) up(n int) string {
	p := strings.ReplaceAll(f.Full, `\`, "/")
	for range n {
		p = path.Dir(p)
	}
	return p
}

func (f *Entry) packNames() map[string]string {
	var out map[string]string
	if json.Unmarshal(f.Bytes(), &out, loose) != nil {
		return nil
	}
	for k := range out {
		if snowflake(k) == 0 {
			return nil
		}
	}
	return out
}

func (f *Entry) packOwner() (id, label string) {
	var u struct{ id, name, global string }
	for k, v := range map[string]*string{"id": &u.id, "username": &u.name, "global_name": &u.global} {
		*v = idText(f.Top()[k])
	}
	if snowflake(u.id) == 0 || u.name == "" {
		return "", ""
	}
	return u.id, (&discordUser{Name: u.name, Nickname: u.global}).label()
}

func (discordPackage) Read(f *Entry) *Part {
	switch {
	case packIndex.MatchString(f.Name):
		return &Part{pack: &pack{at: f.up(1), names: f.packNames()}}
	case packUser.MatchString(f.Name):
		id, label := f.packOwner()
		o := fields{"ids": []any{object{"type": "username", "value": idText(f.Top()["username"])}}, "type": "human"}
		return &Part{pack: &pack{at: f.up(2), owner: id, label: label, json: o.text("discord", nil)}}
	}
	m := packChat.FindStringSubmatch(f.Name)
	if m == nil || strings.EqualFold(m[2], "channel.json") { // 跟訊息一起讀
		return nil
	}
	c := f.packConv(m[1])
	if c == nil || len(c.Msgs) == 0 {
		return nil
	}
	return &Part{Conv: c, pack: c.pack}
}

// packTypes 把資料包寫的種類換成 DiscordChatExporter 的說法。以前是寫數字。
var packTypes = map[string]string{
	"0": "GuildTextChat", "GUILD_TEXT": "GuildTextChat", "1": aloneDM, "DM": aloneDM, "2": "GuildVoiceChat", "GUILD_VOICE": "GuildVoiceChat",
	"3": groupDM, "GROUP_DM": groupDM, "5": "GuildNews", "GUILD_ANNOUNCEMENT": "GuildNews", "GUILD_NEWS": "GuildNews",
	"10": "GuildNewsThread", "ANNOUNCEMENT_THREAD": "GuildNewsThread", "11": "GuildPublicThread", "PUBLIC_THREAD": "GuildPublicThread",
	"12": "GuildPrivateThread", "PRIVATE_THREAD": "GuildPrivateThread", "13": "GuildStageVoice", "GUILD_STAGE_VOICE": "GuildStageVoice",
	"15": "GuildForum", "GUILD_FORUM": "GuildForum", "16": "GuildMedia", "GUILD_MEDIA": "GuildMedia",
}

type packMsg struct{ id, at, text, files string }

func (f *Entry) packConv(id string) *Conv {
	ch := &Entry{Name: path.Join(path.Dir(f.Name), "channel.json"), fsys: f.fsys}
	x := &pack{at: f.up(2), id: id, name: idText(ch.Top()["name"])}
	kind := idText(ch.Top()["type"])
	c := &Conv{Source: DiscordSource, Type: cmp.Or(packTypes[kind], "GuildTextChat"), OnlyMe: true, pack: x}
	var guild struct {
		ID   jsontext.Value `json:"id"`
		Name string         `json:"name"`
	}
	var with []jsontext.Value
	ch.Get("guild", &guild)
	ch.Get("recipients", &with)
	x.guild, x.space = idText(guild.ID), guild.Name
	if x.guild == "" && len(with) > 0 && c.Type != groupDM {
		c.Type = aloneDM
	}
	if c.Type == aloneDM { // 自己是哪一個要等讀到帳號才知道
		for _, v := range with {
			if id := idText(v); snowflake(id) != 0 { // 刪掉的帳號不是編號
				x.with = append(x.with, id)
			}
		}
	}

	var ms []packMsg
	if hasExt(f.Name, ".csv") {
		ms = packCSV(f.Bytes())
	} else {
		var rows []map[string]jsontext.Value
		if json.Unmarshal(f.Bytes(), &rows, loose) != nil {
			return nil
		}
		for _, r := range rows {
			ms = append(ms, packMsg{idText(r["ID"]), idText(r["Timestamp"]), idText(r["Contents"]), idText(r["Attachments"])})
		}
	}
	for _, m := range ms {
		t := packTime(m.id, m.at)
		if t == 0 {
			continue
		}
		o := fields{}
		text := strings.TrimSpace(norm.NFC.String(packText(m.text, o)))
		var parts []any
		for _, u := range strings.Fields(m.files) {
			name, _, _ := strings.Cut(u, "?")
			name = path.Base(name)
			parts = append(parts, object{"type": mediaType(name), "name": name, "url": u})
		}
		o.put("parts", parts)
		k, pic := Text, NoPic
		switch {
		case len(parts) > 0:
			k = Media
			if first, ok := parts[0].(object); ok {
				if name, _ := first["name"].(string); name != "" {
					pic = picOfFile(name)
				}
			}
			if pic == NoPic {
				pic = Photo
			}
		case botCommand.MatchString(text):
			k = System
		case text == "": // 貼圖之類的，資料包沒有寫是什麼
			k = Media
		}
		c.Msgs = append(c.Msgs, Msg{T: t, Text: text, Kind: k, Pic: pic, Lone: true, More: &More{ID: m.id, JSON: o.text("discord", object{"package": true})}})
	}
	return c
}

// packCSV 讀舊版的 messages.csv。一則可以有好幾行；某一列壞掉就跳過那一列。
func packCSV(b []byte) (out []packMsg) {
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(b, []byte("\ufeff"))))
	r.FieldsPerRecord, r.LazyQuotes = -1, true
	at := map[string]int{}
	for {
		row, err := r.Read()
		if row == nil && err != nil {
			if _, bad := err.(*csv.ParseError); bad {
				continue
			}
			return out
		}
		if len(at) == 0 {
			for i, n := range row {
				at[strings.TrimSpace(n)] = i
			}
			continue
		}
		get := func(name string) string {
			if i, ok := at[name]; ok && i < len(row) {
				return row[i]
			}
			return ""
		}
		out = append(out, packMsg{get("ID"), get("Timestamp"), get("Contents"), get("Attachments")})
	}
}

// snowflake 是 Discord 編號裡藏的時間，毫秒。不是編號就是 0。
func snowflake(id string) int64 {
	if len(id) < 15 {
		return 0
	}
	n, err := strconv.ParseUint(id, 10, 64)
	if err != nil {
		return 0
	}
	return int64(n>>22) + 1420070400000
}

// packTime 是一則的時間。新版只寫到秒，而且沒寫是哪個時區（其實是 UTC）；編號裡的準到毫秒，跟 DiscordChatExporter 寫的一樣。
func packTime(id, at string) int64 {
	said := int64(0)
	for _, f := range []string{"2006-01-02 15:04:05.999999999Z07:00", "2006-01-02 15:04:05.999999999", time.RFC3339Nano, "2006-01-02T15:04:05.999999999"} {
		if t, err := time.Parse(f, strings.TrimSpace(at)); err == nil {
			said = t.UnixMilli()
			break
		}
	}
	if t := snowflake(id); t != 0 && (said == 0 || max(t-said, said-t) < 2000) {
		return t
	}
	return said
}

var packMark = regexp.MustCompile(`<(a?:\w+:|@!?|@&|#)(\d{15,22})>`)

// packText 把原始的寫法換成看得懂的字，跟 DiscordChatExporter 匯出的差不多。提到誰記在 o 裡。
func packText(s string, o fields) string {
	var who []any
	s = packMark.ReplaceAllStringFunc(s, func(x string) string {
		switch m := packMark.FindStringSubmatch(x); {
		case strings.HasSuffix(m[1], ":"):
			return strings.TrimPrefix(m[1], "a")
		case m[1] == "#":
			return "#頻道"
		case m[1] == "@&":
			return "@身分組"
		default:
			who = append(who, object{"type": "person", "id": m[2]})
			return "@某人"
		}
	})
	o.put("mentions", who)
	return s
}

// ---------- 拼起來 ----------

// packNobody 是資料包裡沒有帳號資料時，先用的名字。
const packNobody = "你的 Discord 帳號"

// unknownSpace 是資料包沒有寫伺服器編號的頻道，通常是你已經退出那個伺服器。
const unknownSpace = serverID + "?"

var noTag = regexp.MustCompile(`#0+$`)

// joinPacks 把資料包的帳號、目錄和對話拼起來。
func joinPacks(parts []*Part) {
	names, owners := map[string]map[string]string{}, map[string]*pack{}
	for _, p := range parts {
		switch {
		case p == nil || p.pack == nil:
		case p.pack.owner != "":
			owners[p.pack.at] = p.pack
			p.Accounts = []Account{{Source: DiscordSource, ID: p.pack.owner, Name: p.pack.label, JSON: p.pack.json}}
			p.Self = p.pack.owner
		case p.Conv == nil:
			names[p.pack.at] = p.pack.names
		}
	}
	for _, p := range parts {
		if p == nil || p.pack == nil || p.Conv == nil {
			continue
		}
		c, x := p.Conv, p.pack
		who, me := packNobody, owners[path.Dir(x.at)]
		if me != nil {
			who = me.label
			at := int64(0)
			for _, m := range c.Msgs {
				at = max(at, m.T)
			}
			p.Accounts = append(p.Accounts, Account{Source: DiscordSource, ID: me.owner, Name: who, Seen: at, JSON: me.json})
		}
		for i := range c.Msgs {
			c.Msgs[i].Who = who
			if me != nil {
				c.Msgs[i].More.By = me.owner
			}
		}
		title := noTag.ReplaceAllString(names[x.at][x.id], "") // 新的帳號沒有後面那四個數字，會寫成 #0
		if title == "None" {                                   // 沒有取名字的
			title = ""
		}
		o := fields{"missing": []any{object{"type": "others"}}}
		switch c.Type {
		case aloneDM:
			c.ID = "discord-dm:" + x.id
			// 「Direct Message with 某某」，這句話也會跟著 Discord 的語言變
			c.Title = title
			if _, n, ok := strings.Cut(title, "Direct Message with "); ok {
				if c.Title = strings.TrimSpace(n); strings.HasPrefix(c.Title, "Unknown") || strings.HasPrefix(c.Title, "Deleted User") {
					c.Title = ""
				}
			}
			c.Title = cmp.Or(c.Title, "Discord 私訊 "+tailOf(x.id))
			c.People = []string{c.Title, who}
			for _, id := range x.with {
				if me != nil && id != me.owner {
					p.Accounts = append(p.Accounts, Account{Source: DiscordSource, ID: id, Name: c.Title}) // 資料包沒有對方的話，別的檔案寫的名字比較準
				}
			}
			p.Names = append(p.Names, c.Title)
		case groupDM:
			c.ID, c.Title, c.People = "discord-dm:"+x.id, cmp.Or(x.name, title, "Discord 群組 "+tailOf(x.id)), []string{who}
		default:
			ch, space := x.name, x.space
			if i := strings.LastIndex(title, " in "); i > 0 { // 「頻道 in 伺服器」
				if ch == "" && !strings.HasPrefix(title, "Unknown channel") {
					ch = title[:i]
				}
				space = cmp.Or(space, title[i+4:])
			}
			c.Channel, c.Title, c.People = cmp.Or(ch, "頻道 "+tailOf(x.id)), cmp.Or(space, "不知道名稱的伺服器"), []string{who}
			c.Parent = serverID + x.guild
			if x.guild == "" {
				c.Parent = unknownSpace + Hash(space)
			}
			c.ID = c.Parent + "/" + x.id
		}
		c.JSON = o.text("discord", object{"package": true})
	}
}

func tailOf(id string) string { return id[max(0, len(id)-4):] }

// Homes 是哪個頻道在哪個伺服器，用 Conv.ID 認。ids 是所有知道的對話。
type Homes map[string]string

func (h Homes) Add(id string) {
	if space, ch, ok := strings.Cut(id, "/"); ok && strings.HasPrefix(space, serverID) && !strings.HasPrefix(space, unknownSpace) {
		h[ch] = space
	}
}

// Find 幫資料包裡不知道伺服器編號的頻道找到真的編號：別的檔案有同一個頻道就知道了，同一個伺服器的其他頻道也跟著知道。
// 回傳要換掉的 Conv.ID。兩邊匯入的先後不一樣，結果也會一樣。
func (h Homes) Find(ids []string) map[string]string {
	near := map[string]string{}
	for _, id := range ids {
		if space, ch, ok := strings.Cut(id, "/"); ok && h[ch] != "" && strings.HasPrefix(space, unknownSpace) && space != unknownSpace+Hash("") {
			if near[space] == "" || h[ch] < near[space] {
				near[space] = h[ch]
			}
		}
	}
	out := map[string]string{}
	for _, id := range ids {
		space, ch, _ := strings.Cut(id, "/")
		if !strings.HasPrefix(space, unknownSpace) {
			continue
		}
		if to := cmp.Or(h[ch], near[space]); to != "" {
			out[id] = to + "/" + ch
		}
	}
	return out
}

// Rehouse 換掉對話的編號。
func (lib *Library) Rehouse(to map[string]string) {
	for _, c := range lib.Convs {
		if id := to[c.ID]; id != "" {
			c.ID = id
			c.Parent, _, _ = strings.Cut(id, "/")
		}
	}
}

// housed 讓同一次讀進來的檔案互相對伺服器編號。
func housed(parts []*Part) {
	home, ids, lib := Homes{}, []string{}, &Library{}
	for _, p := range parts {
		if p != nil && p.Conv != nil && p.Conv.Source == DiscordSource {
			home.Add(p.Conv.ID)
			ids, lib.Convs = append(ids, p.Conv.ID), append(lib.Convs, p.Conv)
		}
	}
	lib.Rehouse(home.Find(ids))
}

// ---------- 只有你說的話 ----------

// Msg.Lone 的意思是：這一則是你說的，但不知道對方說了什麼。不是對方沒有回。
// 有一則是這樣，就不能拿它算多久回、誰先開口、連傳幾則、話量比例，也不能當成給 AI 看的對話。
// 所以把它們從原本的對話拆出來，另外放一個 OnlyMe 的，後面每一種統計只要看整段就好。

// split 拆開只有你說的話。做幾次都一樣。
func (lib *Library) split() {
	var out []*Conv
	for _, c := range lib.Convs {
		n := 0
		for i := range c.Msgs {
			if c.Msgs[i].Lone {
				n++
			}
		}
		c.OnlyMe = n > 0 && n == len(c.Msgs)
		out = append(out, c)
		if n == 0 || c.OnlyMe {
			continue
		}
		x := *c
		x.OnlyMe, x.Msgs, x.People, x.nicks = true, make([]Msg, 0, n), slices.Clone(c.People), nil
		both := make([]Msg, 0, len(c.Msgs)-n)
		for _, m := range c.Msgs {
			if m.Lone {
				x.Msgs = append(x.Msgs, m)
			} else {
				both = append(both, m)
			}
		}
		c.Msgs = both
		out = append(out, &x)
	}
	lib.Convs = out
}

// Together 是有對方的那些對話。
func Together(cs []*Conv) []*Conv {
	return slices.DeleteFunc(slices.Clone(cs), func(c *Conv) bool { return c.OnlyMe })
}

// OnlyMine 是存好的紀錄全都只有你說的話，還算不出你怎麼回話。
type OnlyMine struct{ N int }

func (e *OnlyMine) Error() string {
	return fmt.Sprintf("Discord 官方資料包裡只有你說的話，一共 %d 則。要有對方的話，才看得出你怎麼回。再加上 Instagram、Messenger、LINE 或 DiscordChatExporter 的紀錄，就會一起算。", e.N)
}
