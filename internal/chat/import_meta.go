package chat

import (
	"encoding/json/jsontext"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// metaExport 是 Meta 帳號管理中心的匯出：Instagram，和 Messenger 加密以前的聊天。
type metaExport struct{}

const metaTab = "Instagram 和 Messenger"

func (metaExport) About() About {
	return About{
		Sources: []Info{
			{ID: "instagram", Name: "Instagram", App: "instagram", Unit: "個對話", MeLast: true},
			{ID: "facebook", Name: "Messenger", App: "messenger", Unit: "個對話", MeLast: true},
			{ID: "messenger", Name: "Messenger", App: "messenger", Unit: "個對話", MeLast: true, Note: "（包含加密聊天）"},
		},
		Ext:  ".json",
		File: regexp.MustCompile(`(?i)^(?:facebook|instagram|messenger)`),
		Hint: "Instagram 和 Messenger 匯出時，格式要選 JSON，不是 HTML。",
		Guide: &Guide{
			Tab:   metaTab,
			Steps: []string{"打開帳號管理中心，Instagram 和 Messenger 都在這裡。", "點「你的資訊和權限」，再點「匯出你的資訊」。", "只勾「訊息」，格式選 JSON，日期選「所有時間」。", "等通知說準備好了，下載下來，再回到這裡。"},
			Link:  Web{"打開帳號管理中心", "https://accountscenter.facebook.com/info_and_permissions"},
		},
		Fields: `sender_name timestamp_ms content is_unsent missed photos videos audio_files gifs sticker share files call_duration
			reactions type ip users bumped_message_metadata is_geoblocked_for_viewer is_unsent_image_by_messenger_kid_parent magic_words`,
	}
}

// folks 是 Meta 兩種匯出都有的名單：一般匯出是 {"name": …}，加密聊天直接是名字。
func (f *Entry) folks() (list []jsontext.Value, plain bool) {
	if g := f.Top()["guild"]; g != nil && g.Kind() != 'n' || !f.Get("participants", &list) || len(list) == 0 {
		return nil, false
	}
	return list, list[0].Kind() == '"'
}

func (metaExport) Match(f *Entry) bool {
	list, plain := f.folks()
	return len(list) > 0 && !plain
}

type metaMsg struct {
	Sender  string `json:"sender_name"`
	T       int64  `json:"timestamp_ms"`
	Content string `json:"content"`
	Unsent  bool   `json:"is_unsent"`
	Missed  bool   `json:"missed"`

	Photos    jsontext.Value `json:"photos"`
	Videos    jsontext.Value `json:"videos"`
	Audio     jsontext.Value `json:"audio_files"`
	Gifs      jsontext.Value `json:"gifs"`
	Sticker   jsontext.Value `json:"sticker"`
	Share     jsontext.Value `json:"share"`
	Files     jsontext.Value `json:"files"`
	Call      jsontext.Value `json:"call_duration"`
	Reactions jsontext.Value `json:"reactions"`

	Geo  skip           `json:"is_geoblocked_for_viewer"`
	Kid  skip           `json:"is_unsent_image_by_messenger_kid_parent"`
	IP   skip           `json:"ip"` // 上網的位置，跟聊天無關又很私人，不留
	Rest jsontext.Value `json:",embed"`
}

func (m *metaMsg) pic() Pic {
	switch {
	case m.Missed || m.Call != nil:
		return Call
	case m.Sticker != nil:
		return Sticker
	case m.Photos != nil:
		return Photo
	case m.Videos != nil:
		return Video
	case m.Gifs != nil:
		return Gif
	case m.Audio != nil:
		return Audio
	case m.Share != nil:
		return Link
	case m.Files != nil:
		return File
	}
	return NoPic
}

func (m *metaMsg) stickerName() string {
	if o, _ := tidy(m.Sticker, fixText).(object); o != nil {
		if uri, _ := o["uri"].(string); uri != "" {
			return cleanStickerName(uri)
		}
	}
	return ""
}

func (metaExport) Read(f *Entry) *Part {
	var ms []metaMsg
	var title string
	if !f.Get("messages", &ms) || len(ms) == 0 || !f.Get("title", &title) {
		return nil
	}
	src, dir := sourceOf(f.Full), strings.Split(path.Dir(f.Name), "/")
	c := &Conv{ID: src + ":" + strings.Join(dir[max(0, len(dir)-2):], "/"), Source: src, Title: fixText(title)}
	list, _ := f.folks()
	c.People = metaNames(list, fixText)
	app := InfoOf(src).App
	more := object{}
	for k, v := range f.Top() {
		if k != "messages" && k != "participants" && k != "title" {
			fields(more).put(k, tidy(v, fixText))
		}
	}
	c.JSON = fields{}.text(app, more)
	for i := range ms {
		m := &ms[i]
		if m.Unsent || m.T == 0 {
			continue
		}
		x := metaSay(fixText(m.Sender), m.T, fixText(m.Content), m.pic())
		if x.Pic == Sticker {
			x.Sticker = m.stickerName()
		}
		if s := m.more(app); s != "" {
			x.More = &More{JSON: s}
		}
		c.Msgs = append(c.Msgs, x)
	}
	oldFirst(c.Msgs)
	return &Part{Conv: c}
}

// metaSay 分出這則是人打的字、圖片貼圖，還是平台自己寫的。加密前後一樣的規則。
func metaSay(who string, t int64, text string, pic Pic) Msg {
	m := Msg{Who: who, T: t, Text: strings.TrimSpace(norm.NFC.String(text)), Pic: pic}
	if m.Text == "" || pic != NoPic {
		m.Kind = Media
	} else if isSystem(m.Text) {
		m.Kind = System
	}
	return m
}

// oldFirst：檔案內是新到舊就先反轉，同一毫秒的訊息才不會顛倒。
func oldFirst(ms []Msg) {
	if len(ms) > 1 && ms[0].T > ms[len(ms)-1].T {
		slices.Reverse(ms)
	}
}

func metaNames(list []jsontext.Value, fix func(string) string) (out []string) {
	for _, p := range list {
		var name string
		switch x := tidy(p, nil).(type) {
		case string:
			name = x
		case object:
			name, _ = x["name"].(string)
		}
		// 刪掉的帳號沒有名字。三個人以上的時候要留著，才知道是群組
		if name = strings.TrimSpace(fix(name)); (name != "" || len(list) > 2) && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

// more 是統計用不到的：照片的檔名、連結、通話多久、誰按了表情。
func (m *metaMsg) more(app string) string {
	var parts []any
	each := func(v jsontext.Value, kind, mime string) {
		x := tidy(v, fixText)
		list, ok := x.([]any)
		if !ok && x != nil {
			list = []any{x}
		}
		for _, x := range list {
			o, _ := x.(object)
			p := fields{"type": kind}
			uri, _ := o["uri"].(string)
			p.put("name", uri[strings.LastIndex(uri, "/")+1:])
			p.put("mime", mime)
			p.put("raw", x)
			parts = append(parts, object(p))
		}
	}
	each(m.Photos, "photo", "")
	each(m.Videos, "video", "")
	each(m.Audio, "audio", "")
	each(m.Gifs, "photo", "image/gif")
	each(m.Files, "file", "")
	each(m.Sticker, "sticker", "")
	if s, _ := tidy(m.Share, fixText).(object); s != nil {
		p := fields{"type": "link"}
		p.put("url", s["link"])
		p.put("text", s["share_text"])
		delete(s, "link")
		delete(s, "share_text")
		p.put("raw", s)
		parts = append(parts, object(p))
	}
	if m.Call != nil || m.Missed {
		p := fields{"type": "call"}
		p.put("seconds", tidy(m.Call, nil))
		if m.Missed {
			p["status"] = "missed"
		}
		parts = append(parts, object(p))
	}
	if parts == nil && m.Reactions == nil && m.Rest == nil {
		return ""
	}
	extra, _ := tidy(m.Rest, fixText).(object)
	if extra == nil {
		extra = object{}
	}
	o := fields{}
	o.put("parts", parts)
	if raw, ok := extra["mentions"]; ok {
		if ms := promoteMentions(raw); len(ms) > 0 {
			o.put("mentions", ms)
		}
		delete(extra, "mentions")
	}
	o.put("reactions", metaReactions(m.Reactions, fixText, extra))
	return o.text(app, extra)
}

// metaReactions 一種表情一筆，by 是名字，因為 Meta 沒有給帳號編號。有寫時間的，原本的樣子也留在 extra。
func metaReactions(v jsontext.Value, fix func(string) string, extra object) []any {
	list, _ := tidy(v, fix).([]any)
	var out []any
	at, timed := map[string]object{}, false
	for _, x := range list {
		o, _ := x.(object)
		e, _ := o["reaction"].(string)
		who, _ := o["actor"].(string)
		r := at[e]
		if r == nil {
			r = object{"count": 0}
			fields(r).put("emoji", e)
			at[e] = r
			out = append(out, r)
		}
		r["count"] = r["count"].(int) + 1
		if who != "" {
			by, _ := r["by"].([]string)
			r["by"] = append(by, who)
		}
		timed = timed || o["timestamp"] != nil || o["sticker_reaction"] != nil
	}
	if timed {
		extra["reactions"] = list
	}
	return out
}

// fixText 修 Meta 的亂碼：UTF-8 的每個位元組被當成一個 Latin-1 字元。
func fixText(s string) string {
	plain := true
	for i := 0; i < len(s) && plain; i++ {
		plain = s[i] < 0x80
	}
	if plain {
		return s
	}
	b := make([]byte, 0, len(s))
	for _, r := range s {
		if r > 0xff {
			return s
		}
		b = append(b, byte(r))
	}
	if !utf8.Valid(b) {
		return s
	}
	return string(b)
}

func sourceOf(full string) string {
	l := strings.ToLower(strings.ReplaceAll(full, `\`, "/"))
	i, f := strings.LastIndex(l, "instagram"), max(strings.LastIndex(l, "facebook"), strings.LastIndex(l, "messenger"))
	switch {
	case i < 0 && f < 0:
		return "messenger"
	case i > f:
		return "instagram"
	}
	return "facebook"
}

var ThreadNo = regexp.MustCompile(`_\d+$`)
