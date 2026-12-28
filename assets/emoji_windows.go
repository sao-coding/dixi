package assets

import _ "embed"

// Emoji 只裝 Windows 10 畫不出來的那些 emoji，是 tools/emoji 做出來的。
//
//go:embed emoji/DixiEmoji.ttf
var Emoji []byte
