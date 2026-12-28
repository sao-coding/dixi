package lang

import (
	"strings"
	"testing"
	"unicode"
)

// 代號是比對和存檔用的：分類的部分不可以是中文，各包同一個名稱要用同一個代號，情境和種類要查得到名稱。
func TestIDs(t *testing.T) {
	seen := map[string]string{}
	ascii := func(where, name, id string) {
		if rest, ok := strings.CutPrefix(id, EndPrefix); ok && len([]rune(rest)) == 1 {
			id = "end"
		}
		if id == "" || strings.IndexFunc(id, func(r rune) bool { return r > unicode.MaxASCII }) >= 0 {
			t.Errorf("%s「%s」的代號是 %q", where, name, id)
		}
	}
	same := func(pack, name, id string) {
		ascii(pack, name, id)
		key := strings.TrimSpace(name)
		if old, ok := seen[key]; ok && old != id {
			t.Errorf("「%s」有兩個代號：%s、%s", key, old, id)
		}
		seen[key] = id
	}
	for _, p := range All() {
		ids := map[string]bool{}
		for _, f := range p.Features {
			same(p.ID, f.Name, f.ID)
			if ids[f.ID] {
				t.Errorf("%s 的打字習慣代號重複：%s", p.ID, f.ID)
			}
			ids[f.ID] = true
		}
		for _, f := range p.Compare {
			same(p.ID, f.Name, f.ID)
		}
		for _, m := range p.Closed {
			same(p.ID, m.Name, m.ID)
		}
		named := []string{p.DefaultKind}
		for _, k := range p.Kinds {
			named = append(named, k.ID)
		}
		for _, s := range p.Situations {
			named = append(named, s.ID)
		}
		for _, pr := range p.Slop.Probes {
			named = append(named, pr.Rule)
		}
		named = append(named, p.Slop.RegionalRule, p.Slop.ForeignRule, p.Slop.MarksRule)
		for _, id := range named {
			ascii(p.ID, Name(id), id)
			if Name(id) == id {
				t.Errorf("%s 的 %s 查不到名稱", p.ID, id)
			}
		}
	}
	if got := Name("以前存的中文"); got != "以前存的中文" {
		t.Errorf("查不到要原樣回傳，得到 %q", got)
	}
}
