package voice_test

// 給 AI 的提示的基準，存在 testdata/。分析搬家時提示一個字都不能變。故意要改時用 TONE_GOLDEN=1 重寫。
// 固定了時區（UTC+8）和 Options.Now，沒有排除任何內容。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
	"dixi/internal/voice"
)

func goldenText(t *testing.T, name, got string) {
	t.Helper()
	file := filepath.Join("testdata", name+".txt")
	if os.Getenv("TONE_GOLDEN") == "1" {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	// git 在 Windows 可能把換行改掉
	want := strings.ReplaceAll(string(b), "\r\n", "\n")
	if want == got {
		return
	}
	a, c := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := range min(len(a), len(c)) {
		if a[i] != c[i] {
			t.Fatalf("%s 第 %d 行不一樣：\n基準：%s\n現在：%s", name, i+1, a[i], c[i])
		}
	}
	t.Fatalf("%s 行數不一樣：%d → %d", name, len(a), len(c))
}

func TestGoldenPrompts(t *testing.T) {
	old := time.Local
	time.Local = time.FixedZone("golden", 8*3600)
	t.Cleanup(func() { time.Local = old })
	for _, c := range []struct {
		name  string
		write func(string) error
		me    map[string]string
	}{
		{"teller", tonetest.WriteTeller, nil},
		{"years", tonetest.WriteYears, nil},
		{"groups", tonetest.WriteGroups, map[string]string{"discord": tonetest.DiscordMe}},
	} {
		dir := t.TempDir()
		if err := c.write(dir); err != nil {
			t.Fatal(err)
		}
		lib, err := chat.Load([]string{dir}, c.me, nil)
		if err != nil {
			t.Fatal(err)
		}
		r, err := tone.Analyze(lib, tone.Options{Now: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)})
		if err != nil {
			t.Fatal(err)
		}
		b := voice.Brief{Profile: r.Profile, Examples: r.Examples, Habits: r.Habits, Writing: r.Writing, Rel: map[string]tone.Profile{}}
		for k, x := range r.Rel {
			b.Rel[k] = x.Profile
		}
		skill := voice.SkillPrompt(b)
		goldenText(t, c.name+"-skill", skill)

		pen := voice.Pen{Skill: "---\nname: x\n---\n說話很短\n", Place: tone.PlaceOf("blog"), Style: &r.Writing.Style, Tellings: r.Writing.Tellings}
		goldenText(t, c.name+"-ghost", voice.GhostPrompt(pen, []voice.GhostMsg{{Text: "寫露營"}, {AI: true, Text: "好"}}, "再短一點"))

		k := tone.Look{Style: pen.Style, Place: pen.Place}
		ts := voice.Targets(tonetest.AIPost, tone.Sniff(tonetest.AIPost, k))
		fix := voice.FixPrompt(pen, tonetest.AIPost, ts)
		// 沒有基準的人走另一條路
		bare := voice.Pen{Place: pen.Place, Style: &tone.Style{}}
		fix += "\n=====\n" + voice.FixPrompt(bare, tonetest.AIPost, voice.Targets(tonetest.AIPost, tone.Sniff(tonetest.AIPost, tone.Look{Place: pen.Place})))
		goldenText(t, c.name+"-fix", fix)
	}
}
