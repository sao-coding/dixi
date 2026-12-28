package tone

import "dixi/internal/lang"

// defaultLang 是測試裡沒有另外指定時用的那一包。
func defaultLang() *lang.Pack { return lang.Get(lang.Default) }
