package chat

import (
	"encoding/json/jsontext"
	"slices"
	"sort"
	"strings"
)

// Field 是匯出檔裡沒見過的欄位。Meta 改格式時，這裡會先看得出來。
type Field struct {
	Name string
	N    int
}

// Unknown 列出訊息裡沒見過的欄位，只看欄位名稱，不看內容。沒有列出認得哪些欄位的平台不看。
func Unknown(paths []string) ([]Field, error) {
	n := map[string]int{}
	for _, p := range paths {
		files, done, err := entries(p)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			w := whose(f)
			if w == nil || w.About().Fields == "" {
				continue
			}
			known := strings.Fields(w.About().Fields)
			var ms []map[string]jsontext.Value
			if !f.Get("messages", &ms) {
				continue
			}
			for _, m := range ms {
				for k := range m {
					if !slices.Contains(known, k) {
						n[k]++
					}
				}
			}
			f.body, f.top = nil, nil
		}
		done()
	}
	var out []Field
	for k, c := range n {
		out = append(out, Field{k, c})
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].N != out[b].N {
			return out[a].N > out[b].N
		}
		return out[a].Name < out[b].Name
	})
	return out, nil
}
