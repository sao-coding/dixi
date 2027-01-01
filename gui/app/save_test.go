package app_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dixi/gui/app"
	"dixi/gui/guitest"
	"dixi/internal/chat"
	"dixi/internal/voice"
)

func TestSaveFiles(t *testing.T) {
	r, _, _ := guitest.Ready(t)
	const skill = "---\nname: my-tone\ndescription: 用我的語氣回訊息\n---\n\n# 怎麼講話\n\n- 常約火鍋，一次回一到三則〔依據：12 則〕\n- 句尾常用「啦」，很少打句號\n"
	r.App.Edit(func(s *app.Saved) { s.Skill, s.Masks = skill, []chat.Mask{{Word: "火鍋", Label: "〇〇"}} })
	r.App.Page.Set("file")
	r.Win.Advance(1500 * 1e6)
	r.Shot("s1-file")

	oldSave, oldFolder := app.PickSave, app.PickFolder
	t.Cleanup(func() { app.PickSave, app.PickFolder = oldSave, oldFolder })
	out := t.TempDir()
	cancel := false
	app.PickSave = func(name string) (string, error) {
		if cancel {
			return "", nil
		}
		return filepath.Join(out, name), nil
	}
	app.PickFolder = func(string) (string, error) {
		if cancel {
			return "", nil
		}
		return out, nil
	}
	read := func(p ...string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(p...))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	masked := strings.ReplaceAll(skill, "火鍋", "〇〇")
	choose := func(row string) {
		t.Helper()
		r.Click("存成檔案")
		r.Click(row)
	}
	saved := func(p string) {
		t.Helper()
		r.Wait("存好的訊息", func() bool { return r.Win.HasText("已存到 " + p) })
	}

	r.Click("存成檔案")
	r.See("語氣分身資料夾", "純文字版", "微調資料集", "取消")
	r.Shot("s2-export")
	r.Click("取消")

	choose("純文字版")
	saved(filepath.Join(out, "system-prompt.md"))
	if got := read(out, "system-prompt.md"); got != voice.SystemPrompt(masked) {
		t.Errorf("純文字版內容不對：%q", got)
	}

	// 語氣分身資料夾：跟 Core.ExportPack 寫出來的一樣
	dir := filepath.Join(out, "dixi-my-tone")
	choose("語氣分身資料夾")
	saved(dir)
	r.Shot("s3-saved")
	want := t.TempDir()
	if _, err := r.App.Core.ExportPack(r.App.State.Peek(), want); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"SKILL.md", "AGENTS.md", "system-prompt.md", filepath.Join("data", "exchanges.jsonl"), filepath.Join("data", "style.json"), filepath.Join("data", "shape.json"), filepath.Join("data", "errors.md")} {
		if got := read(dir, f); got != read(want, f) || strings.Contains(got, "火鍋") {
			t.Errorf("%s 內容不對：%q", f, got)
		}
	}

	// 裡面已經有檔案：先問；取消就不動
	os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("舊的"), 0o644)
	os.WriteFile(filepath.Join(dir, "other.txt"), []byte("別的"), 0o644)
	choose("語氣分身資料夾")
	r.Wait("詢問覆蓋", func() bool { return r.App.Sure.Peek() != nil })
	r.See("覆蓋原本的檔案？")
	r.Shot("s4-overwrite")
	r.Click("取消")
	if read(dir, "SKILL.md") != "舊的" {
		t.Error("按了取消還是蓋掉了")
	}
	choose("語氣分身資料夾")
	r.Wait("詢問覆蓋", func() bool { return r.App.Sure.Peek() != nil })
	r.Click("覆蓋")
	// 上一次存好的訊息可能還在畫面上，要等檔案真的換掉
	r.Wait("覆蓋完成", func() bool { b, _ := os.ReadFile(filepath.Join(dir, "SKILL.md")); return string(b) != "舊的" })
	saved(dir)
	if !strings.Contains(read(dir, "SKILL.md"), "〇〇") || strings.Contains(read(dir, "SKILL.md"), "火鍋") {
		t.Errorf("覆蓋後 SKILL.md 內容不對：%q", read(dir, "SKILL.md"))
	}
	if read(dir, "other.txt") != "別的" {
		t.Error("覆蓋後刪掉了其他檔案")
	}

	// 在系統視窗按取消：什麼都不做，也不報錯
	cancel = true
	for _, row := range []string{"純文字版", "語氣分身資料夾"} {
		choose(row)
		app.Saving.Wait() // 背景真的問完了，下面才能把 cancel 改回來
		r.Win.Frame()
		if e := r.App.Err.Peek(); e != "" {
			t.Errorf("%s 取消後報錯：%s", row, e)
		}
	}

	// 存不進去：用白話說原因
	cancel = false
	app.PickSave = func(string) (string, error) {
		return filepath.Join(out, "沒有這個資料夾", "system-prompt.md"), nil
	}
	choose("純文字版")
	r.Wait("失敗訊息", func() bool { return r.App.Err.Peek() != "" })
	r.See("沒有存成功：找不到那個資料夾，可能被搬走或拔掉了。")
	r.Shot("s5-failed")
	if got := app.WhyNotSaved(&fs.PathError{Op: "open", Path: "x", Err: fs.ErrPermission}); !guitest.SaysPart(got, "沒有權限") {
		t.Errorf("權限的說法不對：%s", got)
	}
	if got := app.WhyNotSaved(errors.New("怪事")); got != "怪事" {
		t.Errorf("認不出來的要照原樣：%s", got)
	}
}
