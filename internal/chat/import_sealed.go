package chat

import (
	"encoding/json/jsontext"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// SealedSource 是 Messenger 加密聊天那一份匯出的來源名稱。
const SealedSource = "sealed"

// sealedExport 是 Messenger 加密聊天，要另外下載。文字已經是正常的 UTF-8，不能再套一次亂碼還原，會弄壞真的有重音的字。
type sealedExport struct{}

func (sealedExport) About() About {
	return About{
		Sources: []Info{{ID: SealedSource, Name: "Messenger 加密聊天", App: "messenger", Unit: "個對話"}},
		Ext:     ".json",
		File:    regexp.MustCompile(`(?i)^(?:messages|secure)`),
		Guide: &Guide{Tab: metaTab, Notes: []Note{{
			"Messenger 的加密聊天要另外下載",
			"一般的匯出只有加密以前的訊息。打開下面這一頁，按下載，等幾分鐘它會自己存成 zip，中間不要關掉。",
			Web{"打開加密聊天下載頁", "https://www.facebook.com/secure_storage/dyi"},
		}}},
		Fields: `senderName timestamp text isUnsent media reactions type messageId bumpedMessageId`,
	}
}

func (sealedExport) Match(f *Entry) bool {
	_, plain := f.folks()
	return plain
}

type sealedMsg struct {
	Sender string         `json:"senderName"`
	Time   jsontext.Value `json:"timestamp"`
	Text   string         `json:"text"`
	Unsent bool           `json:"isUnsent"`
	ID     jsontext.Value `json:"messageId"`
	Type   string         `json:"type"`
	Media  []struct {
		URI string `json:"uri"`
	} `json:"media"`
	Reactions jsontext.Value `json:"reactions"`
	Rest      jsontext.Value `json:",embed"`
}

func (m *sealedMsg) pic() Pic {
	if len(m.Media) == 0 {
		return NoPic
	}
	u := m.Media[0].URI
	if strings.HasPrefix(u, "Failed to download") {
		return NoPic
	}
	switch strings.ToLower(path.Ext(u)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".heic":
		return Photo
	case ".mp4", ".mov", ".webm", ".mkv", ".avi":
		return Video
	case ".gif":
		return Gif
	case ".mp3", ".wav", ".ogg", ".aac", ".m4a", ".opus":
		return Audio
	}
	return File
}

func (sealedExport) Read(f *Entry) *Part {
	var ms []sealedMsg
	var thread string
	if !f.Get("messages", &ms) || len(ms) == 0 || !f.Get("threadName", &thread) {
		return nil
	}
	id := thread
	if id == "" {
		id = strings.TrimSuffix(path.Base(f.Name), ".json")
	}
	c := &Conv{ID: SealedSource + ":" + id, Source: SealedSource, Title: ThreadNo.ReplaceAllString(thread, "")}
	list, _ := f.folks()
	c.People = metaNames(list, func(s string) string { return s })
	for i := range ms {
		m := &ms[i]
		t, _ := strconv.ParseInt(string(m.Time), 10, 64)
		if m.Unsent || t == 0 {
			continue
		}
		x := metaSay(m.Sender, t, m.Text, m.pic())
		x.More = &More{ID: idText(m.ID), JSON: m.more()}
		c.Msgs = append(c.Msgs, x)
	}
	oldFirst(c.Msgs)
	return &Part{Conv: c}
}

func (m *sealedMsg) more() string {
	odd := m.Type != "" && m.Type != "text" && m.Type != "media" && m.Type != "link"
	if len(m.Media) == 0 && len(m.Reactions) <= len("[]") && m.Rest == nil && !odd {
		return ""
	}
	o, extra := fields{}, object{}
	if x, _ := tidy(m.Rest, nil).(object); x != nil {
		extra = x
	}
	var parts []any
	for _, x := range m.Media {
		name := x.URI[strings.LastIndex(x.URI, "/")+1:]
		p := fields{"type": mediaType(name)}
		p.put("name", name)
		parts = append(parts, object(p))
	}
	o.put("parts", parts)
	if raw, ok := extra["mentions"]; ok {
		if ms := promoteMentions(raw); len(ms) > 0 {
			o.put("mentions", ms)
		}
		delete(extra, "mentions")
	}
	o.put("reactions", metaReactions(m.Reactions, nil, extra))
	if odd {
		extra["type"] = m.Type
	}
	return o.text("messenger", extra)
}

// idText 是編號的字。有些檔案寫成數字，一律當成字，太大的數字才不會不準。
func idText(v jsontext.Value) string {
	if v.Kind() == '"' {
		b, err := jsontext.AppendUnquote(nil, v)
		if err == nil {
			return string(b)
		}
	}
	if v.Kind() == '0' {
		return string(v)
	}
	return ""
}
