package voice

import (
	"fmt"
	"strings"

	"dixi/internal/lang"
	"dixi/internal/tone"
)

// CapText 把抽出來的上限寫成一句給 AI 看的提示。只給上限不給下限。
// 支援繁體中文（預設，lang.Default）、簡體中文（lang.ZhHans）與英文（"en"、"en-*"）。
// 上限無效（任一欄位 <= 0）時回傳空字串。
func CapText(c tone.Cap, langID string) string {
	if c.Lines <= 0 || c.Chars <= 0 {
		return ""
	}
	id := strings.ToLower(strings.TrimSpace(langID))
	switch {
	case id == strings.ToLower(lang.ZhHans):
		return fmt.Sprintf("这次最多 %d 条、共 %d 个字，需要的话可以写长。", c.Lines, c.Chars)
	case id == "en" || strings.HasPrefix(id, "en-"):
		msgs, chars := "messages", "characters"
		if c.Lines == 1 {
			msgs = "message"
		}
		if c.Chars == 1 {
			chars = "character"
		}
		return fmt.Sprintf("At most %d %s and %d %s total this time; write longer if needed.", c.Lines, msgs, c.Chars, chars)
	default:
		return fmt.Sprintf("這次最多 %d 則、共 %d 個字，需要的話可以寫長。", c.Lines, c.Chars)
	}
}

// CapNote 是附在這一輪訊息後面的那一行：上限的句子加上括號，中文用全形、英文用半形。沒有上限就是空的。
func CapNote(c tone.Cap, langID string) string {
	s := CapText(c, langID)
	switch id := strings.ToLower(strings.TrimSpace(langID)); {
	case s == "":
		return ""
	case id == "en" || strings.HasPrefix(id, "en-"):
		return "\n(" + s + ")"
	default:
		return "\n（" + s + "）"
	}
}
