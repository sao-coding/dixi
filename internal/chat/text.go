package chat

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"path"
	"slices"
	"strings"
)

func Hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])[:16]
}

func RuneLen(s string) int { return len([]rune(s)) }

// ByCount 是次數多的在前面。
func ByCount(n map[string]int) []string {
	out := make([]string, 0, len(n))
	for k := range n {
		out = append(out, k)
	}
	slices.SortFunc(out, func(a, b string) int { return cmp.Or(cmp.Compare(n[b], n[a]), cmp.Compare(a, b)) })
	return out
}

func cleanStickerName(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		if i := strings.IndexByte(s, '?'); i >= 0 {
			s = s[:i]
		}
		s = path.Base(s)
	} else if i := strings.IndexByte(s, '?'); i >= 0 {
		s = s[:i]
	}
	if strings.Contains(s, "/") {
		s = path.Base(s)
	}
	for _, ext := range []string{".png", ".webp", ".gif", ".jpg", ".jpeg"} {
		if strings.HasSuffix(strings.ToLower(s), ext) {
			s = s[:len(s)-len(ext)]
			break
		}
	}
	s = strings.TrimSpace(s)
	if s == "" || s == "." || s == ".." || stamp1.MatchString(s) || len([]rune(s)) > 80 {
		return ""
	}
	return s
}
