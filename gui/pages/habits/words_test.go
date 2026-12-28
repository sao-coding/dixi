package habits

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dixi/internal/core"
	"dixi/internal/tonetest"
)

// 標點字數都像，但用了本人不用的 AI 腔，也要改一版。
func TestBetterWords(t *testing.T) {
	src, dir := t.TempDir(), t.TempDir()
	if err := tonetest.WriteFixture(src); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(dir, "agy.log")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TONE_AGY", self)
	t.Setenv("TONE_FAKE_AGY", log)
	c, err := core.Open(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Import([]string{filepath.Join(src, "instagram-test")}, nil); err != nil {
		t.Fatal(err)
	}
	s := &core.State{}
	if s.Result, err = c.Analyze(s); err != nil {
		t.Fatal(err)
	}
	ans := map[string][]string{}
	for i, q := range s.Questions() {
		ans[q.ID] = append([]string(nil), q.Reply...)
		if i < 3 {
			ans[q.ID][0] += "～"
		}
	}
	s.Answers = ans
	for _, g := range s.Gaps() {
		if g.Off() >= 1 {
			t.Fatalf("表面差距應該很小：%+v", g)
		}
	}
	const skill = "---\nname: my-tone\n---\n\n## 不要這樣\n- 不打句號\n\n## 範例\n> 蛤～\n"
	if _, _, _, err := c.Better(context.Background(), s, skill, ans); err != nil {
		t.Fatal(err)
	}
	sent, _ := os.ReadFile(log)
	if !strings.Contains(string(sent), "# AI 這次用了、我幾乎不用的詞\n- ～（AI 用在 3 題") {
		t.Errorf("沒有照 AI 腔改一版：%s", sent)
	}
	if len(s.Caught) != 0 {
		t.Error("Better 不該改呼叫的人的進度")
	}
	os.Remove(log)
	if _, _, _, err := c.Better(context.Background(), s, strings.Replace(skill, "- 不打句號", "- 不用～〔依據：x〕", 1), ans); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(log); err == nil {
		t.Error("檔案已經寫了，不用再改")
	}
}
