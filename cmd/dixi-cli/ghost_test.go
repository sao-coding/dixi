package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dixi/internal/core"
	"dixi/internal/tonetest"
	"dixi/internal/webpage"
)

func TestGhostCommand(t *testing.T) {
	b := setup(t)
	exe, _ := os.Executable()
	log := filepath.Join(t.TempDir(), "sent.txt")
	t.Setenv("TONE_AGY", exe)
	t.Setenv("TONE_FAKE_AGY", log)
	b.fails("還沒有聊天紀錄", "ghost", "寫介紹")
	b.ok("import", filepath.Join(b.src, "instagram-test"))
	b.fails("還沒做出語氣檔案", "ghost", "寫介紹")
	c, err := core.Open(b.dir)
	if err != nil {
		t.Fatal(err)
	}
	s, _, err := c.Load("")
	if err != nil {
		t.Fatal(err)
	}
	s.Skill = "# 說話方式\n- 不打句號\n"
	if err := c.Save(s); err != nil {
		t.Fatal(err)
	}
	c.Close()
	f := filepath.Join(t.TempDir(), "a.md")
	os.WriteFile(f, []byte("素材內容"), 0o644)
	b.fails("沒有繼續", "ghost", "寫介紹")
	b.fails("打不開", "ghost", "寫介紹", "--file", f+"x", "--yes")
	b.has(b.ok("ghost", "寫介紹", "--file", f, "--yes"), "這是一個小工具啦")
	sent, _ := os.ReadFile(log)
	b.has(string(sent), "就是他本人", "【檔案開始：a.md】\n素材內容", "寫介紹")
	web := httptest.NewServer(http.NotFoundHandler())
	defer web.Close()
	webpage.AllowLocal = true
	defer func() { webpage.AllowLocal = false }()
	_, note, err := b.try("ghost", "介紹 "+web.URL+"/x", "--yes")
	if err != nil {
		t.Fatal(err)
	}
	b.has(note, "讀不到 "+web.URL+"/x", "--file")
	b.has(b.ok("help"), "ghost \"要寫的東西\"")
}

// 先問、檢查、盲測都從指令走一遍。
func TestWritingCommands(t *testing.T) {
	b := setup(t)
	if err := tonetest.WriteTeller(b.src); err != nil {
		t.Fatal(err)
	}
	exe, _ := os.Executable()
	log := filepath.Join(t.TempDir(), "sent.txt")
	t.Setenv("TONE_AGY", exe)
	t.Setenv("TONE_FAKE_AGY", log)
	b.ok("import", filepath.Join(b.src, "instagram-teller"))
	b.has(b.ok("analyze"), "寫文章的基準：看了", "挑了")
	c, err := core.Open(b.dir)
	if err != nil {
		t.Fatal(err)
	}
	s, _, err := c.Load("")
	if err != nil {
		t.Fatal(err)
	}
	s.Skill = "# 說話方式\n- 不打句號\n\n# 寫文章時\n- 先講發生什麼事\n"
	if err := c.Save(s); err != nil {
		t.Fatal(err)
	}
	c.Close()
	b.fails("--place 只能是", "ghost", "寫露營", "--place", "plurk", "--yes")

	// 確認、回答一題、跳過兩題，全部從同一個輸入讀
	b.stdin = "y\n帳篷搭到一半下雨\n\n\n"
	out, note, err := b.try("ghost", "寫一篇露營的心得", "--place", "fb")
	if err != nil {
		t.Fatal(err)
	}
	b.has(note, "段你自己講一件事的話", "1. ", "抓到", "改完剩")
	b.has(out, "帳篷")
	if strings.Contains(out, "不是逃離生活") || strings.Contains(out, "抓到") {
		t.Errorf("成品不對：%s", out)
	}
	sent, _ := os.ReadFile(log)
	b.has(string(sent), "1. 帳篷搭到一半下雨", "Facebook")
	b.has(b.ok("ghost", "寫一篇露營的心得", "--place", "fb", "--no-check", "--yes"), "不是逃離生活")

	b.stdin = "\n"
	b.fails("沒有選", "trial", "寫一篇露營的心得", "--yes")
	b.stdin = "0\n"
	b.has(b.ok("trial", "寫一篇露營的心得", "--place", "fb", "--yes"), "【第 1 篇】", "【第 2 篇】", "是 Dixi 寫的", "做過 1 次", "分不出來 1 次")
	b.stdin = "1\n"
	b.has(b.ok("trial", "寫一篇露營的心得", "--place", "fb", "--yes"), "做過 2 次")
}
