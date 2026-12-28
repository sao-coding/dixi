package core_test

// 換成固定代號之前的存檔（習慣用中文名稱認）讀進來要能接著用。資料全是虛構的。

import (
	"maps"
	"os"
	"path/filepath"
	"testing"

	"dixi/internal/core"
)

const oldState = `{
 "stillUse": {"k:笑死": true, "k:XD": true, "k:哈哈哈": false, "p:啦": true, "w:好喔": true, "e:🥺": true,
   "k:沒看過的": true, "亂寫的鍵": true, "k:一長串哈": false, "k:laugh.haha-long": true},
 "joined": [{"target": "a", "stillUse": {"k:哈哈": true, "k:沒看過的": true},
   "joined": [{"target": "b", "stillUse": {"k:^^": true}}]}],
 "result": {
  "lang": "zh-Hant",
  "habits": {"gone": [{"key": "k:笑死", "show": "笑死"}, {"key": "p:啦", "show": "句尾的「啦」"}]},
  "profile": {"rates": [{"name": " emoji ", "me": 1, "others": 2}, {"name": "句尾「欸」", "me": 3, "others": 4}, {"name": "以後才有的", "me": 5, "others": 6}], "byLen": [{"name": "逗號"}]},
  "stats": {"version": 22, "change": {"trends": [{"name": "一則幾個字"}, {"name": "夾英文"}]}, "pics": [{"name": "貼圖", "me": 1}]}
 }
}`

func TestOldKeys(t *testing.T) {
	dir := t.TempDir()
	c, err := core.Open(dir)
	must(t, err)
	must(t, os.WriteFile(filepath.Join(dir, "state.json"), []byte(oldState), 0o600))
	want := map[string]bool{"k:laugh.xiaosi": true, "k:laugh.xd": true, "k:laugh.haha3": false, "p:啦": true, "w:好喔": true, "e:🥺": true,
		"k:沒看過的": true, "亂寫的鍵": true, "k:laugh.haha-long": true} // 新舊都有的以新的為準
	check := func(when string) *core.State {
		t.Helper()
		s, _, err := c.Load("")
		must(t, err)
		if !maps.Equal(s.StillUse, want) {
			t.Errorf("%s：%v", when, s.StillUse)
		}
		if len(s.Joined) != 1 || !maps.Equal(s.Joined[0].StillUse, map[string]bool{"k:laugh.haha": true, "k:沒看過的": true}) ||
			len(s.Joined[0].Joined) != 1 || !maps.Equal(s.Joined[0].Joined[0].StillUse, map[string]bool{"k:face.caret": true}) {
			t.Errorf("%s 合併的那幾份：%+v", when, s.Joined)
		}
		r := s.Result
		got := []string{r.Habits.Gone[0].Key, r.Habits.Gone[1].Key, r.Profile.Rates[0].ID, r.Profile.Rates[1].ID, r.Profile.Rates[2].ID,
			r.Profile.ByLen[0].ID, r.Stats.Change.Trends[0].ID, r.Stats.Change.Trends[1].ID, r.Stats.Pics[0].ID}
		ids := []string{"k:laugh.xiaosi", "p:啦", "emoji", "end:欸", "", "punct.comma", "len", "mix-latin", "pic.sticker"}
		for i := range ids {
			if got[i] != ids[i] {
				t.Errorf("%s 第 %d 個代號是 %q，要 %q", when, i, got[i], ids[i])
			}
		}
		// 取消勾選的舊習慣要繼續留著
		if gone := s.Habits().Gone; len(gone) != 0 {
			t.Errorf("%s：使用者說還會用的又被當成戒掉了 %v", when, gone)
		}
		if name := r.Profile.Rates[2].Name; name != "以後才有的" {
			t.Errorf("%s：不認得的名稱要原樣留著，得到 %q", when, name)
		}
		return s
	}
	s := check("第一次讀")
	must(t, c.Save(s))
	s = check("存檔再讀")
	must(t, c.Save(s))
	check("再轉一次")
}
