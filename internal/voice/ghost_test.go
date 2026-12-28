package voice_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/voice"
)

func TestGhostPrompt(t *testing.T) {
	ms := []chat.Mask{{Word: "阿土", Label: "［某人］"}}
	first := voice.GhostMessage(voice.GhostMsg{Text: "幫我寫給阿土的話", Files: []voice.Attach{{Name: "阿土.md", Text: "阿土喜歡爬山\n"}}}, ms)
	got := voice.GhostPrompt(voice.Pen{Skill: "---\nname: x\n---\n\n# 說話方式\n- 常叫阿土\n", Place: tone.PlaceOf("fb"), Masks: ms}, []voice.GhostMsg{{Text: "阿土的生日"}, {AI: true, Text: "阿土生快"}}, first)
	for _, want := range []string{"代筆", "要發在哪裡：Facebook", "就是他本人", "不要使用任何工具", "不要編", "只輸出成品", "# 說話方式", "【檔案開始：［某人］.md】\n［某人］喜歡爬山\n【檔案結束：［某人］.md】", "你寫的：\n［某人］生快", "本人說：\n幫我寫給［某人］的話"} {
		if !strings.Contains(got, want) {
			t.Errorf("沒有「%s」：\n%s", want, got)
		}
	}
	if strings.Contains(got, "阿土") || strings.Contains(got, "name: x") || strings.Contains(got, "傳來的訊息。只輸出你要回的") {
		t.Errorf("不該出現的東西：\n%s", got)
	}
}

func TestReadTextFile(t *testing.T) {
	dir := t.TempDir()
	read := func(name, body string) (voice.Attach, error) {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return voice.ReadTextFile(p)
	}
	if f, err := read("a.txt", "\ufeff嗨"); err != nil || f.Text != "嗨" || f.Name != "a.txt" || f.Size != 6 {
		t.Errorf("%+v %v", f, err)
	}
	if _, err := read("max.txt", strings.Repeat("a", voice.MaxFile)); err != nil {
		t.Error(err)
	}
	for name, x := range map[string]struct{ body, why string }{
		"big.txt": {strings.Repeat("a", voice.MaxFile+1), "太大了"}, "bin.go": {"a\x00b", "不是純文字"},
		"big5.txt": {"\xa4\xa4\xa4\xe5", "不是純文字"}, "doc.pdf": {"%PDF-1.4\nhello", "不是純文字"}, "empty.md": {" \n", "空的"},
	} {
		if _, err := read(name, x.body); err == nil || !strings.Contains(err.Error(), x.why) {
			t.Errorf("%s 要說「%s」，得到 %v", name, x.why, err)
		}
	}
	if _, err := voice.ReadTextFile(dir); err == nil {
		t.Error("資料夾不該收")
	}
}
