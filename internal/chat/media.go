package chat

import (
	"cmp"
	"encoding/json/v2"
	"strings"
)

// StickerFromMore 從資料庫存著的 more JSON 讀出貼圖名稱或編號。
func StickerFromMore(more string) string {
	if !strings.Contains(more, `"sticker"`) {
		return ""
	}
	var x struct {
		Parts []struct {
			Type  string `json:"type"`
			Name  string `json:"name"`
			Emoji string `json:"emoji"`
			ID    string `json:"id"`
		} `json:"parts"`
	}
	if json.Unmarshal([]byte(more), &x, loose) != nil {
		return ""
	}
	for _, p := range x.Parts {
		if p.Type == "sticker" {
			return cleanStickerName(cmp.Or(p.Name, p.Emoji, p.ID))
		}
	}
	return ""
}

// PicFromMore 從舊資料庫存著的 more JSON 補出更準確的媒體種類（影片或 Discord 附件）。
func PicFromMore(source, more string) Pic {
	if !strings.Contains(more, `"parts"`) {
		return Photo
	}
	var x struct {
		Parts []struct {
			Type string `json:"type"`
			Mime string `json:"mime"`
			Name string `json:"name"`
		} `json:"parts"`
	}
	if json.Unmarshal([]byte(more), &x, loose) != nil || len(x.Parts) == 0 {
		return Photo
	}
	p := x.Parts[0]
	switch p.Type {
	case "video":
		return Video
	case "audio", "voice":
		if source == DiscordSource {
			return Audio
		}
	case "file":
		if source == DiscordSource {
			return File
		}
	case "photo":
		if source == DiscordSource && (p.Mime == "image/gif" || strings.EqualFold(pathExt(p.Name), ".gif")) {
			return Gif
		}
	}
	return Photo
}
