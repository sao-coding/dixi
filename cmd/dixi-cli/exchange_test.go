package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShare(t *testing.T) {
	b := setup(t)
	b.ok("import", b.src)
	b.ok("tag", "阿公", "私密")
	zip := filepath.Join(t.TempDir(), "a.zip")
	b.fails("沒有繼續", "export", "--format", "dixi-chat", "--out", zip)
	b.has(b.ok("export", "--format", "dixi-chat", "--out", zip, "--yes"), "存好了")
	b.has(b.ok("validate", zip), "dixi-chat", "格式正確")
	_, log, _ := b.try("export", "--format", "dixi-chat", "--out", filepath.Join(t.TempDir(), "b.zip"), "--yes")
	b.has(log, "沒有加密", "1 個標成私密")
	b.fails("已經有檔案", "export", "--format", "dixi-chat", "--out", zip, "--yes")
	b.fails("--private", "export", "--format", "chatlab", "--who", "阿公", "--yes")
	b.fails("只能是", "export", "--format", "word")
	b.fails("一起用", "export", "--who", "阿公")

	lab := filepath.Join(t.TempDir(), "a.json")
	b.stdin = "y\n"
	_, log, err := b.try("export", "--format", "chatlab", "--who", "阿公", "--private", "--out", lab)
	if err != nil {
		t.Fatal(err)
	}
	b.has(log, "ChatLab 放不下這些")
	b.has(b.ok("validate", lab), "ChatLab，1 個聊天")
	b.has(b.ok("import", zip), "加了 0 個對話、0 則")
	b.has(b.ok("import", lab), "加了 0 個對話、0 則")

	// 壞掉的地方要說在哪裡，但不能印出內容
	bad := filepath.Join(t.TempDir(), "x.jsonl")
	os.WriteFile(bad, []byte(`{"id":"1","time":"2025-01-01T00:00:00Z","from":"a","text":"祕密內容"}`+"\n"+`{"id":"2","time":"祕密內容","from":"a","text":"祕密內容"}`+"\n"), 0o644)
	out, log, err := b.try("validate", bad)
	if err == nil || !strings.Contains(out, "第 2 行") || strings.Contains(out+log+err.Error(), "祕密") {
		t.Errorf("%v\n%s%s", err, out, log)
	}
}
