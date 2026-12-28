package chat

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"
)

// DiscordSource 是 DiscordChatExporter 匯出的來源名稱。
const DiscordSource = "discord"

// discordInfo 也用在官方資料包：兩種檔案是同一批聊天，見 discordPackage。
var discordInfo = Info{ID: DiscordSource, Name: "Discord", App: "discord", Unit: "個頻道", Ask: true}

// discordExport 是 DiscordChatExporter 匯出的 JSON，一個頻道、討論串或私訊一個檔案。
type discordExport struct{}

func (discordExport) About() About {
	return About{
		Sources: []Info{discordInfo},
		Ext:     ".json",
		File:    regexp.MustCompile(`(?i)^discord`),
		Guide: &Guide{
			Tab: "Discord", Name: "DiscordChatExporter", Brief: "有對方的話，但可能被停權",
			Warn: "這不是 Discord 做的工具。用個人帳號跑這類工具違反 Discord 的條款，有可能被停權，請自己決定要不要用。",
			Steps: []string{"到下面的網頁下載 DiscordChatExporter，照它的說明登入。登入碼等於密碼，不要給任何人。Dixi 不會跟你要。",
				"左邊選「Direct Messages」，右邊按住 Ctrl 能選好幾個人。",
				"格式選 JSON，日期不要填，全部匯出到同一個資料夾。",
				"再回到這裡，選那個資料夾。"},
			Link: Web{"打開 DiscordChatExporter 的網頁", "https://github.com/Tyrrrz/DiscordChatExporter"},
		},
	}
}

func (discordExport) Match(f *Entry) bool {
	g := f.Top()["guild"]
	return g != nil && g.Kind() == '{'
}

type discordUser struct {
	ID       jsontext.Value `json:"id"`
	Name     string         `json:"name"`
	Nickname string         `json:"nickname"`
	IsBot    bool           `json:"isBot"`
	Avatar   string         `json:"avatarUrl"`
	Color    skip           `json:"color"`
	Tag      skip           `json:"discriminator"`
	Roles    jsontext.Value `json:"roles"`
}

// label 是暱稱連帳號一起記，因為暱稱會撞名。
func (u *discordUser) label() string {
	if u.Nickname == "" || u.Nickname == u.Name {
		return u.Name
	}
	return u.Nickname + "（" + u.Name + "）"
}

type discordMsg struct {
	ID          jsontext.Value   `json:"id"`
	Type        jsontext.Value   `json:"type"`
	Time        jsontext.Value   `json:"timestamp"`
	Edited      jsontext.Value   `json:"timestampEdited"`
	Content     string           `json:"content"`
	Author      *discordUser     `json:"author"`
	Attachments []jsontext.Value `json:"attachments"`
	Stickers    []jsontext.Value `json:"stickers"`
	Mentions    []discordUser    `json:"mentions"`
	Reactions   []struct {
		Emoji struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"emoji"`
		Count int64         `json:"count"`
		Users []discordUser `json:"users"`
	} `json:"reactions"`
	Reference *struct {
		Message jsontext.Value `json:"messageId"`
	} `json:"reference"`
	Rest jsontext.Value `json:",embed"`
}

var botCommand = regexp.MustCompile(`^[!/$;.\-+?][A-Za-z]`)

// discordEvents 把 Discord 的系統訊息對到 dixi-chat 的說法。
var discordEvents = map[string]string{
	"GuildMemberJoin": "join", "RecipientAdd": "invite", "RecipientRemove": "remove", "ChannelNameChange": "rename",
	"ChannelIconChange": "avatar", "ChannelPinnedMessage": "pin", "ThreadCreated": "create",
}

// Read 讀一個頻道。機器人說的和叫機器人做事的指令不算聊天。
func (discordExport) Read(f *Entry) *Part {
	var ms []discordMsg
	var guild struct {
		ID   jsontext.Value `json:"id"`
		Name string         `json:"name"`
		Icon string         `json:"iconUrl"`
	}
	var ch struct {
		ID       jsontext.Value `json:"id"`
		Name     string         `json:"name"`
		Type     string         `json:"type"`
		Category string         `json:"category"`
		In       jsontext.Value `json:"categoryId"`
		Rest     jsontext.Value `json:",embed"`
	}
	if !f.Get("messages", &ms) || len(ms) == 0 || !f.Get("guild", &guild) || !f.Get("channel", &ch) {
		return nil
	}
	space := serverID + idText(guild.ID)
	c := &Conv{ID: space + "/" + idText(ch.ID), Source: DiscordSource, Title: guild.Name, Channel: ch.Name, Folder: ch.Category, Type: ch.Type, Parent: space}
	if in := idText(ch.In); in != "" {
		c.Parent += "/" + in
	}
	if idText(guild.ID) == "0" { // 私訊
		c.ID, c.Title, c.Channel, c.Folder, c.Parent = "discord-dm:"+idText(ch.ID), ch.Name, "", "", ""
	}
	out := &Part{}
	var made time.Time // 暱稱是匯出那時候的
	if b := f.Top()["exportedAt"]; b != nil {
		json.Unmarshal(b, &made)
	}
	seen, talked := map[string]int{}, map[string]bool{}
	var members []any
	meet := func(u *discordUser, at int64, talks bool) string { // 記得這個帳號，回傳編號
		id := idText(u.ID)
		if id == "" {
			return ""
		}
		if !talks { // 只被提到的，匯出工具不一定會寫他在這裡的暱稱，說過話的才準
			at = 0
		} else if !made.IsZero() {
			at = made.UnixMilli()
		}
		k, ok := seen[id]
		if !ok {
			k = len(out.Accounts)
			seen[id] = k
			o := fields{"ids": []any{object{"type": "username", "value": u.Name}}, "type": "human"}
			if u.IsBot {
				o["type"] = "bot"
			}
			if !onDisk.MatchString(u.Avatar) {
				o.put("avatar", u.Avatar)
			}
			out.Accounts = append(out.Accounts, Account{Source: DiscordSource, ID: id, Name: u.label(), Seen: at, JSON: o.text("discord", nil)})
		} else if a := &out.Accounts[k]; at > a.Seen {
			a.Seen, a.Name = at, u.label()
		}
		if talks && !talked[id] {
			talked[id] = true
			m := fields{"person": id}
			m.put("nick", u.Nickname)
			var roles []any
			list, _ := tidy(u.Roles, nil).([]any)
			for _, r := range list {
				if o, _ := r.(object); o["name"] != nil {
					roles = append(roles, o["name"])
				}
			}
			m.put("roles", roles)
			members = append(members, object(m))
		}
		return id
	}
	people := map[string]bool{}
	names := map[string]bool{}
	for i := range ms {
		m := &ms[i]
		var at time.Time
		if m.Author == nil || json.Unmarshal(m.Time, &at) != nil || at.IsZero() {
			continue
		}
		names[m.Author.Name], names[m.Author.Nickname] = true, true
		if m.Author.IsBot {
			continue
		}
		who := m.Author.label()
		if !people[who] {
			people[who] = true
			c.People = append(c.People, who)
		}
		t, k, pic, kind := strings.TrimSpace(norm.NFC.String(m.Content)), Text, NoPic, cmp.Or(idText(m.Type), "?")
		sticker := ""
		switch {
		case len(m.Stickers) > 0:
			k, pic = Media, Sticker
			if a, _ := tidy(m.Stickers[0], nil).(object); a != nil {
				name, _ := a["name"].(string)
				id, _ := a["id"].(string)
				sticker = cleanStickerName(cmp.Or(name, id))
			}
		case len(m.Attachments) > 0:
			k, pic = Media, Photo
			if a, _ := tidy(m.Attachments[0], nil).(object); a != nil {
				if name, _ := a["fileName"].(string); name != "" {
					pic = picOfFile(name)
				}
			}
		case kind != "Default" && kind != "Reply" || botCommand.MatchString(t):
			k = System
		case t == "":
			k = Media
		}
		x := Msg{Who: who, T: at.UnixMilli(), Text: t, Kind: k, Pic: pic, Sticker: sticker, More: &More{ID: idText(m.ID), By: meet(m.Author, at.UnixMilli(), true)}}
		m.fill(x.More, kind, func(u *discordUser) string { return meet(u, at.UnixMilli(), false) })
		c.Msgs = append(c.Msgs, x)
	}
	for n := range names {
		out.Names = append(out.Names, n)
	}
	slices.Sort(out.Names)
	if len(c.Msgs) > 0 {
		o, extra := fields{}, fields{}
		o.put("members", members)
		rest, _ := tidy(ch.Rest, nil).(object)
		extra.put("channel", rest)
		extra.put("type", ch.Type)
		if !onDisk.MatchString(guild.Icon) {
			extra.put("icon", guild.Icon)
		}
		c.JSON = o.text("discord", object(extra))
		out.Conv = c
	}
	return out
}

// fill 補上統計用不到的：附件、貼圖、提到誰、誰按了表情、回覆哪一則。
func (m *discordMsg) fill(x *More, kind string, meet func(*discordUser) string) {
	o := fields{}
	extra, _ := tidy(m.Rest, nil).(object)
	if extra == nil {
		extra = object{}
	}
	var at time.Time
	if m.Edited.Kind() == '"' && json.Unmarshal(m.Edited, &at) == nil {
		x.Edited = at.UnixMilli()
		o["edited"] = object{"at": at.Format(time.RFC3339Nano)}
	}
	if m.Reference != nil {
		if id := idText(m.Reference.Message); kind == "Reply" {
			x.Reply = id
		} else {
			fields(extra).put("reference", id)
		}
	}
	if kind != "Default" && kind != "Reply" {
		extra["type"] = kind
		o.put("event", eventOf(kind))
	}
	var parts, mentions, reactions []any
	for _, v := range m.Attachments {
		a, _ := tidy(v, nil).(object)
		name, _ := a["fileName"].(string)
		p := fields{"type": mediaType(name)}
		p.put("name", name)
		p.put("size", a["fileSizeBytes"])
		p.put("id", a["id"])
		p.put("url", a["url"])
		parts = append(parts, object(p))
	}
	for _, v := range m.Stickers {
		a, _ := tidy(v, nil).(object)
		p := fields{"type": "sticker"}
		p.put("name", a["name"])
		p.put("id", a["id"])
		p.put("url", a["sourceUrl"])
		parts = append(parts, object(p))
	}
	for i := range m.Mentions {
		u := &m.Mentions[i]
		p := fields{"type": "person"}
		p.put("id", meet(u))
		p.put("name", cmp.Or(u.Nickname, u.Name))
		mentions = append(mentions, object(p))
	}
	for _, r := range m.Reactions {
		p := fields{"count": r.Count}
		p.put("emoji", r.Emoji.Name)
		p.put("id", r.Emoji.ID)
		var by []any
		for i := range r.Users {
			if id := meet(&r.Users[i]); id != "" {
				by = append(by, id)
			}
		}
		p.put("by", by)
		reactions = append(reactions, object(p))
	}
	o.put("parts", parts)
	o.put("mentions", mentions)
	o.put("reactions", reactions)
	x.JSON = o.text("discord", extra)
}

func eventOf(kind string) any {
	if t := discordEvents[kind]; t != "" {
		return object{"type": t}
	}
	return nil
}
