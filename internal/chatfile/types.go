// Package chatfile 讀、寫、檢查 dixi-chat 聊天格式，也能跟 ChatLab 0.0.2 互轉。
//
// 這個套件不依賴 Dixi 的其他部分，可以單獨拿去用。格式說明在 docs/format.md。
//
// 檔案都當成別人給的、不可信的東西：有大小、長度、層數的上限，不會照著檔案
// 裡寫的路徑去開別的檔案，也不會連到任何網址。回報的問題只說哪個檔、第幾行、
// 哪個欄位，不會帶出訊息內容或人名。
package chatfile

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"strings"
	"time"
)

const (
	// Format 是 manifest.json 裡 format 的固定值。
	Format = "dixi-chat"
	// Version 是這個套件寫出的格式版本：「大版本.小版本」。
	Version = "1.0"

	major = 1
)

// 建議的平台代號。沒列到的平台用自己的小寫英文名字就好，不必改版本。
var Platforms = []string{
	"wechat", "wecom", "qq", "dingtalk", "feishu", "douyin", "xiaohongshu", "weibo", "bilibili",
	"line", "lineworks", "kakaotalk", "band", "zalo", "viber", "imo", "vk",
	"instagram", "messenger", "threads", "x", "snapchat", "tiktok", "whatsapp", "telegram", "signal",
	"imessage", "sms", "discord", "slack", "teams", "googlechat", "matrix", "skype",
	"threema", "session", "wire", "reddit", "linkedin", "mastodon", "bluesky", "tinder", "bumble", "hinge",
	"steam", "twitch", "roblox", "zoom", "webex", "mattermost", "rocketchat", "guilded", "stoat",
}

// 共同的種類。別的種類要加平台前綴，例如 wechat.solitaire。
var (
	ChatKinds   = []string{"self", "direct", "group", "channel", "forum", "thread", "broadcast", "space", "category", "unknown"}
	PersonTypes = []string{"human", "bot", "official", "webhook", "system", "unknown"}
	PartTypes   = []string{"text", "photo", "video", "voice", "audio", "file", "sticker", "emoji", "link", "location", "contact",
		"call", "poll", "money", "poke", "card", "interactive", "forward", "dice", "unknown"}
	EventTypes   = []string{"join", "leave", "invite", "remove", "rename", "avatar", "pin", "unpin", "role", "create", "settings", "unknown"}
	MoneyKinds   = []string{"red_packet", "transfer", "gift", "invoice"}
	MentionTypes = []string{"person", "all", "role", "channel"}
	ReplyTypes   = []string{"message", "story"}
	Precisions   = []string{"day", "minute", "second", "ms", "us"}
	MissingTypes = []string{"others", "media", "reactions", "members"}
)

// Extra 放平台專用的資料，第一層的名字一定是平台代號。
type Extra map[string]jsontext.Value

// Manifest 是 manifest.json。
type Manifest struct {
	Format    string    `json:"format"`
	Version   string    `json:"version"`
	Exported  time.Time `json:"exported,omitzero"`
	Generator string    `json:"generator,omitzero"`
	Chats     []Chat    `json:"chats"`
	Extra     Extra     `json:"extra,omitzero"`
	// Unknown 是這個版本不認得的欄位，寫出時會原樣放回去。以下各型別都一樣。
	Unknown jsontext.Value `json:",embed"`
}

// Chat 是一個聊天。訊息在 chats/<id>.jsonl。
type Chat struct {
	ID        string         `json:"id"`
	Platform  string         `json:"platform"`
	Kind      string         `json:"kind"`
	Name      string         `json:"name,omitzero"`
	Parent    string         `json:"parent,omitzero"`
	Me        []string       `json:"me,omitzero"`
	Precision string         `json:"precision,omitzero"`
	Timezone  string         `json:"timezone,omitzero"`
	Missing   []Missing      `json:"missing,omitzero"`
	Members   []Member       `json:"members,omitzero"`
	Extra     Extra          `json:"extra,omitzero"`
	Unknown   jsontext.Value `json:",embed"`
}

// Missing 說明這份資料少了什麼，可以附上起訖。
type Missing struct {
	Type    string         `json:"type"`
	From    time.Time      `json:"from,omitzero"`
	To      time.Time      `json:"to,omitzero"`
	Unknown jsontext.Value `json:",embed"`
}

// Member 是某個人在這個聊天裡的樣子。
type Member struct {
	Person  string         `json:"person"`
	Nick    string         `json:"nick,omitzero"`
	Roles   []string       `json:"roles,omitzero"`
	Title   string         `json:"title,omitzero"`
	Unknown jsontext.Value `json:",embed"`
}

// Person 是一個平台上的一個帳號，不是一個自然人。
type Person struct {
	ID       string         `json:"id"`
	Platform string         `json:"platform,omitzero"`
	IDs      []Identifier   `json:"ids,omitzero"`
	Name     string         `json:"name,omitzero"`
	OldNames []string       `json:"old_names,omitzero"`
	Remark   string         `json:"remark,omitzero"`
	Avatar   string         `json:"avatar,omitzero"`
	Type     string         `json:"type,omitzero"`
	Person   string         `json:"person,omitzero"`
	Extra    Extra          `json:"extra,omitzero"`
	Unknown  jsontext.Value `json:",embed"`
}

// Identifier 是平台自己的編號，例如 {wxid, wxid_abc}。
type Identifier struct {
	Type    string         `json:"type"`
	Value   string         `json:"value"`
	Unknown jsontext.Value `json:",embed"`
}

// Message 是一則訊息，只有 Time 必填（合併轉發裡面的訊息可以沒有）。
type Message struct {
	ID            string         `json:"id,omitzero"`
	From          string         `json:"from,omitzero"`
	As            *As            `json:"as,omitzero"`
	Out           *bool          `json:"out,omitzero"`
	Time          time.Time      `json:"time,omitzero"`
	Precision     string         `json:"precision,omitzero"`
	Text          string         `json:"text,omitzero"`
	Parts         []Part         `json:"parts,omitzero"`
	Thread        string         `json:"thread,omitzero"`
	ReplyTo       *Reply         `json:"reply_to,omitzero"`
	ForwardedFrom *Origin        `json:"forwarded_from,omitzero"`
	Event         *Event         `json:"event,omitzero"`
	Mentions      []Mention      `json:"mentions,omitzero"`
	Reactions     []Reaction     `json:"reactions,omitzero"`
	Edited        *Change        `json:"edited,omitzero"`
	Recalled      *Change        `json:"recalled,omitzero"`
	Auto          bool           `json:"auto,omitzero"`
	Via           string         `json:"via,omitzero"`
	Expires       time.Time      `json:"expires,omitzero"`
	Extra         Extra          `json:"extra,omitzero"`
	Unknown       jsontext.Value `json:",embed"`
}

// As 是發這則訊息當時的名字和頭銜。
type As struct {
	Name    string         `json:"name,omitzero"`
	Title   string         `json:"title,omitzero"`
	Unknown jsontext.Value `json:",embed"`
}

// Reply 是回覆或引用的對象。
type Reply struct {
	Type    string         `json:"type,omitzero"`
	ID      string         `json:"id,omitzero"`
	From    string         `json:"from,omitzero"`
	Text    string         `json:"text,omitzero"`
	Unknown jsontext.Value `json:",embed"`
}

// Origin 是單則轉發的來源。
type Origin struct {
	From    string         `json:"from,omitzero"`
	Name    string         `json:"name,omitzero"`
	Chat    string         `json:"chat,omitzero"`
	ID      string         `json:"id,omitzero"`
	Time    time.Time      `json:"time,omitzero"`
	Unknown jsontext.Value `json:",embed"`
}

// Event 是系統訊息，例如誰加入、改群名。
type Event struct {
	Type    string         `json:"type"`
	By      string         `json:"by,omitzero"`
	To      []string       `json:"to,omitzero"`
	Name    string         `json:"name,omitzero"`
	Unknown jsontext.Value `json:",embed"`
}

// Mention 是訊息裡提到的人、全體、身分組或頻道。
type Mention struct {
	Type    string         `json:"type"`
	ID      string         `json:"id,omitzero"`
	Name    string         `json:"name,omitzero"`
	Unknown jsontext.Value `json:",embed"`
}

// Reaction 是一種表情回應。
type Reaction struct {
	Emoji   string         `json:"emoji,omitzero"`
	ID      string         `json:"id,omitzero"`
	Count   *int64         `json:"count,omitzero"`
	By      []string       `json:"by,omitzero"`
	Unknown jsontext.Value `json:",embed"`
}

// Change 是編輯或收回；不知道時間或是誰就留空。
type Change struct {
	At      time.Time      `json:"at,omitzero"`
	By      string         `json:"by,omitzero"`
	Unknown jsontext.Value `json:",embed"`
}

// Part 是訊息裡的一塊內容，用得到哪些欄位看 Type。
type Part struct {
	Type string         `json:"type"`
	Text string         `json:"text,omitzero"`
	Once bool           `json:"once,omitzero"`
	Raw  jsontext.Value `json:"raw,omitzero"`

	// 照片、影片、語音、檔案、貼圖
	Name    string   `json:"name,omitzero"`
	Mime    string   `json:"mime,omitzero"`
	Seconds *float64 `json:"seconds,omitzero"`
	Size    *int64   `json:"size,omitzero"`
	Width   int64    `json:"width,omitzero"`
	Height  int64    `json:"height,omitzero"`
	SHA256  string   `json:"sha256,omitzero"`
	Path    string   `json:"path,omitzero"`
	URL     string   `json:"url,omitzero"`

	// 貼圖、自訂表情、骰子
	Emoji string `json:"emoji,omitzero"`
	ID    string `json:"id,omitzero"`
	Pack  string `json:"pack,omitzero"`
	Value string `json:"value,omitzero"`

	// 連結、卡片、投票、合併轉發
	Title    string       `json:"title,omitzero"`
	App      string       `json:"app,omitzero"`
	Options  []PollOption `json:"options,omitzero"`
	Messages []Message    `json:"messages,omitzero"`

	// 位置、聯絡人、拍一拍
	Lat     *float64 `json:"lat,omitzero"`
	Lon     *float64 `json:"lon,omitzero"`
	Address string   `json:"address,omitzero"`
	Person  string   `json:"person,omitzero"`
	Phone   string   `json:"phone,omitzero"`
	To      []string `json:"to,omitzero"`

	// 錢、通話
	Kind     string `json:"kind,omitzero"`
	Amount   string `json:"amount,omitzero"`
	Currency string `json:"currency,omitzero"`
	Status   string `json:"status,omitzero"`
	Note     string `json:"note,omitzero"`

	Unknown jsontext.Value `json:",embed"`
}

// PollOption 是投票的一個選項。
type PollOption struct {
	ID      string         `json:"id,omitzero"`
	Text    string         `json:"text,omitzero"`
	Votes   *int64         `json:"votes,omitzero"`
	By      []string       `json:"by,omitzero"`
	Unknown jsontext.Value `json:",embed"`
}

// SetExtra 把 v 放進 extra.<平台>。
func SetExtra(e *Extra, platform string, v any) error {
	b, err := json.Marshal(v, json.Deterministic(true), jsontext.AllowInvalidUTF8(true))
	if err != nil {
		return err
	}
	if *e == nil {
		*e = Extra{}
	}
	(*e)[platform] = b
	return nil
}

// NewID 用平台和原始編號算出固定的安全編號。同樣的輸入永遠得到同樣的結果，
// 可以直接當檔名，也看不出原本的編號或名字。
func NewID(platform string, native ...string) string {
	h := sha256.New()
	for _, s := range append([]string{platform}, native...) {
		var n [8]byte
		binary.LittleEndian.PutUint64(n[:], uint64(len(s)))
		h.Write(n[:])
		h.Write([]byte(s))
	}
	return idPrefix(platform) + hex.EncodeToString(h.Sum(nil)[:12])
}

func idPrefix(platform string) string {
	p := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, strings.ToLower(platform))
	if p == "" {
		p = "chat"
	}
	return p[:min(len(p), 24)] + "-"
}

// SafeID 說明這個編號能不能直接當檔名：只有英數字、底線、減號，最長 80 個字，
// 而且不是 Windows 保留的名字。
func SafeID(id string) bool {
	if id == "" || len(id) > 80 {
		return false
	}
	for _, c := range []byte(id) {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return false
		}
	}
	switch u := strings.ToUpper(id); u {
	case "CON", "PRN", "AUX", "NUL":
		return false
	default:
		return !(len(u) == 4 && (u[:3] == "COM" || u[:3] == "LPT") && u[3] >= '0' && u[3] <= '9')
	}
}
