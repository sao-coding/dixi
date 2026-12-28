package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dixi/internal/core"
)

func TestExamplesAndAB(t *testing.T) {
	b := setup(t)
	log, exe := filepath.Join(t.TempDir(), "sent.txt"), os.Args[0]
	t.Setenv("TONE_AGY", exe)
	t.Setenv("TONE_FAKE_AGY", log)
	b.ok("import", filepath.Join(b.src, "instagram-test"))
	b.ok("skill", "--yes") // 先有一版正在用的，連答案和紀錄
	saved := func() string {
		var all strings.Builder
		for _, f := range []string{"state.json", "settings.json", "dots.json"} {
			x, err := os.ReadFile(filepath.Join(b.dir, f))
			if err != nil && f != "settings.json" {
				t.Fatal(err)
			}
			all.Write(x)
		}
		return all.String()
	}
	before := saved()
	sent := func() []string {
		x, _ := os.ReadFile(log)
		os.Remove(log)
		if len(x) == 0 {
			return nil
		}
		return strings.Split(strings.TrimSuffix(string(x), "\n=====\n"), "\n=====\n")
	}
	sent()

	out := filepath.Join(t.TempDir(), "五個")
	b.fails("要是 1 以上", "skill", "--examples", "0", "--out", out)
	b.fails("要用 --out", "skill", "--examples", "5", "--yes")
	b.fails("沒有繼續", "skill", "--examples", "5", "--out", out)
	b.has(b.ok("skill", "--examples", "5", "--preview"), "放大約 5 個範例（2 到 8）")
	if x := sent(); x != nil {
		t.Fatal("不該送出的送出去了")
	}
	b.has(b.ok("skill", "--examples", "5", "--out", out, "--yes"), "沒有換掉")
	if x := sent(); len(x) != 1 || !strings.Contains(x[0], "放大約 5 個範例（2 到 8）") {
		t.Errorf("應該只送一次、不自動考試：%d 次", len(x))
	}
	if _, log, _ := b.try("skill", "--examples", "999", "--preview"); !strings.Contains(log, "範例數改成") {
		t.Errorf("超過時沒有提醒：%s", log)
	}
	made := filepath.Join(out, "SKILL.md")
	if _, err := os.Stat(made); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	plain, better := filepath.Join(dir, "a.md"), filepath.Join(dir, "b.md")
	os.WriteFile(plain, []byte("---\nname: x\n---\n\n第甲版"), 0o600)
	os.WriteFile(better, []byte("---\nname: x\n---\n\n改過的第二版"), 0o600) // 假 AI 看到這句會答得比較像
	b.fails("--rounds", "ab", plain, better, "--rounds", "0")
	b.fails("沒有繼續", "ab", plain, better)
	if x := sent(); x != nil {
		t.Fatal("還沒答應就送出去了")
	}
	res := b.ok("ab", plain, better, "--yes")
	b.has(res, "A：a.md", "B：b.md", "個字", "項目：本人／A／B", "一則幾個字：", "結論：B 比較像", "每一輪都是 B 比較小")
	x := sent()
	if len(x) != 6 {
		t.Fatalf("3 輪兩份應該送 6 次：%d", len(x))
	}
	for i, p := range x {
		if strings.Contains(p, "改過的第二版") != (i%2 == 1) {
			t.Errorf("第 %d 次的順序不對，應該 a、b 交錯", i+1)
		}
	}
	var r core.ABResult
	if err := json.Unmarshal([]byte(b.ok("ab", better, better, "--rounds", "2", "--yes", "--json")), &r); err != nil || len(r.A) != 2 || len(r.B) != 2 || !strings.HasPrefix(r.Verdict, "看不出差別") {
		t.Errorf("同一份比自己：%v %+v", err, r)
	}
	if saved() != before {
		t.Error("存著的進度被改到了")
	}
}
