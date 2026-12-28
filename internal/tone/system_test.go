package tone_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/tonetest"
)

// Messenger 寫的遊戲、群組、通話、提醒都不算人講的話；長得像但是人打的要留著。
func TestSystemLines(t *testing.T) {
	d := t.TempDir()
	if err := tonetest.WriteSystem(d); err != nil {
		t.Fatal(err)
	}
	paths := []string{filepath.Join(d, "facebook-system")}
	raw, err := chat.Read(paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]chat.Kind{} // 匯入時的 Kind 是去重用的，加規則不能改到
	for _, c := range raw.Convs {
		for _, m := range c.Msgs {
			kinds[m.Text] = m.Kind
		}
	}
	lib, err := chat.Load(paths, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	system := slices.Clone(tonetest.SystemMine)
	for _, who := range []string{"趙一一", "Fake Chen"} {
		for _, s := range tonetest.SystemTheirs {
			system = append(system, strings.ReplaceAll(s, "%s", who))
		}
	}
	seen := map[string]bool{}
	for _, c := range lib.Convs {
		for _, m := range c.Msgs {
			seen[m.Text] = true
			if bad := slices.Contains(system, m.Text); bad != (m.Kind == chat.System) {
				t.Errorf("判錯（%v）：%q", m.Kind, m.Text)
			}
		}
	}
	for _, s := range slices.Concat(system, tonetest.SystemTyped) {
		if !seen[s] {
			t.Errorf("沒有測到 %q", s)
		}
		if kinds[s] != chat.Text {
			t.Errorf("匯入時就不是文字了，這句測不到新規則：%q", s)
		}
	}
	got := map[string]chat.Muted{}
	for _, x := range lib.Muted {
		got[x.Why] = x
	}
	if len(got) != 5 {
		t.Errorf("分類 %+v", got)
	}
	for why, mine := range map[string]int{"遊戲的通知": 4, "群組變動的通知": 9, "通話的通知": 2, "提醒的通知": 2, "其他系統提示": 3} {
		if x := got[why]; x.Mine != mine || x.N <= mine && why != "提醒的通知" {
			t.Errorf("%s：你 %d 則，共 %d 則", why, x.Mine, x.N)
		}
	}
	// 說這一種要算，就整種放回去
	lib, err = chat.Read(paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	lib.Settle(nil)
	lib.Quiet(chat.Mute{Keep: []string{"遊戲的通知"}})
	for _, c := range lib.Convs {
		for _, m := range c.Msgs {
			if strings.Contains(m.Text, "剛剛玩了遊戲") && m.Kind != chat.Text {
				t.Errorf("說要算的還是沒算：%q", m.Text)
			}
		}
	}
}
