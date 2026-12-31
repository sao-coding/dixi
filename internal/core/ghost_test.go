package core_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"dixi/internal/core"
	"dixi/internal/testhome"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
	"dixi/internal/voice"
)

// 設了 TONE_FAKE_* 時，這個測試程式自己扮演 agy 或 claude，不會真的連到 AI。
func TestMain(m *testing.M) {
	switch {
	case os.Getenv("TONE_FAKE_CLAUDE") != "" && slices.Contains(os.Args, "--safe-mode"):
		tonetest.FakeClaude()
	case os.Getenv("TONE_FAKE_AGY") != "":
		tonetest.FakeAgy()
	default:
		remove := testhome.Isolate()
		code := m.Run()
		remove()
		os.Exit(code)
	}
}

const learned = "---\nname: my-tone\n---\n\n# 說話方式\n- 不打句號\n\n# 寫文章時\n- 先講發生什麼事\n"

func teller(t *testing.T, use string) (*core.Core, *core.State, string) {
	t.Helper()
	src, log := t.TempDir(), filepath.Join(t.TempDir(), "sent.txt")
	if err := tonetest.WriteTeller(src); err != nil {
		t.Fatal(err)
	}
	exe, _ := os.Executable()
	for _, k := range []string{"TONE_AGY", "TONE_CLAUDE"} {
		t.Setenv(k, exe)
	}
	for _, k := range []string{"TONE_FAKE_AGY", "TONE_FAKE_CLAUDE"} {
		t.Setenv(k, log)
	}
	c, err := core.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	c.UseAI(use)
	if _, err := c.Import([]string{filepath.Join(src, "instagram-teller")}, nil); err != nil {
		t.Fatal(err)
	}
	s := &core.State{}
	r, err := c.Analyze(s)
	if err != nil {
		t.Fatal(err)
	}
	s.Take(r)
	s.Skill = learned
	return c, s, log
}

// 代筆整套，兩種 AI 都要能跑：先問、寫、檢查、只改抓到的句子。
func TestWriting(t *testing.T) {
	for _, use := range []string{"agy", "claude"} {
		t.Run(use, func(t *testing.T) {
			c, s, log := teller(t, use)
			j := core.Job{Place: tone.PlaceOf("fb"), Msg: voice.GhostMsg{Text: "寫一篇露營的心得"}}
			qs, err := c.AskFirst(t.Context(), s, j)
			if err != nil || len(qs) < 2 || len(qs) > 3 || strings.HasPrefix(qs[0], "1") {
				t.Fatalf("先問：%q %v", qs, err)
			}
			var steps []int
			d, err := c.Ghost(t.Context(), s, j, func(n int) { steps = append(steps, n) })
			if err != nil {
				t.Fatal(err)
			}
			if d.First != tonetest.AIPost || len(steps) == 0 || d.Rounds > core.PolishRounds {
				t.Errorf("初稿或輪數不對：%v %d", steps, d.Rounds)
			}
			if tone.Smelly(d.Left) >= tone.Smelly(d.Found) || len(d.Changes) == 0 {
				t.Errorf("沒有變少：%d → %d", tone.Smelly(d.Found), tone.Smelly(d.Left))
			}
			for _, keep := range []string{"2 小時", "露營", "帳篷"} {
				if !strings.Contains(d.Text, keep) {
					t.Errorf("改完不見了：%s\n%s", keep, d.Text)
				}
			}
			for _, no := range []string{"不是逃離生活", "——", "歡迎在底下留言"} {
				if strings.Contains(d.Text, no) {
					t.Errorf("還留著「%s」：\n%s", no, d.Text)
				}
			}
			sent, _ := os.ReadFile(log)
			if strings.Contains(string(sent), "這次最多 ") || strings.Contains(string(sent), "这次最多 ") {
				t.Error("代筆不該加上聊天條數／字數上限")
			}
			for _, no := range []string{tonetest.TellerSaid, tonetest.TellerPlace} {
				if strings.Contains(string(sent), no) {
					t.Errorf("送出了不該送的：%s", no)
				}
			}
		})
	}
}

// 代筆會跑 Tidy(chat=false)：不切行、不刪句尾句號，但會清掉外層引號與避開清單上的 AI 腔。
func TestPolishTidiesProse(t *testing.T) {
	c, s, _ := teller(t, "agy")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	first := "「好的，昨天去了 2 小時.\n\n回程覺得不錯呢～\n參考 https://example.com/a」"
	s.Caught = []tone.AIWord{{Word: "好的", Hits: 3}, {Word: "呢", Hits: 3}, {Word: "～", Hits: 3}}
	d, _ := c.Polish(ctx, s, first, core.Job{Place: tone.PlaceOf("fb")}, nil)
	want := "昨天去了 2 小時。\n\n回程覺得不錯\n參考 https://example.com/a"
	if d.Text != want {
		t.Errorf("文章收尾不符：\n得到：%q\n預期：%q", d.Text, want)
	}
	if d.First != first {
		t.Errorf("First 不該被改掉：%q", d.First)
	}
}

// 檔案裡沒有「寫文章時」，就是做成品時沒送過那些段落，代筆也不能偷偷帶上。
func TestTellingsNeedConsent(t *testing.T) {
	_, s, _ := teller(t, "agy")
	if len(s.Pen(tone.PlaceOf("fb")).Tellings) == 0 {
		t.Error("學過寫文章的沒有帶段落")
	}
	s.Skill = "# 說話方式\n- 不打句號\n"
	if len(s.Pen(tone.PlaceOf("fb")).Tellings) != 0 {
		t.Error("沒答應過的段落被帶上了")
	}
}

// 修改時斷掉，初稿還在。
func TestPolishKeepsDraft(t *testing.T) {
	c, s, _ := teller(t, "agy")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	d, err := c.Polish(ctx, s, tonetest.AIPost, core.Job{Place: tone.PlaceOf("fb")}, nil)
	if err == nil || !strings.Contains(d.Text, "帳篷") || d.First != tonetest.AIPost {
		t.Errorf("%v：%q", err, d.Text)
	}
}

func TestTrial(t *testing.T) {
	c, s, log := teller(t, "agy")
	j := core.Job{Place: tone.PlaceOf("fb"), Msg: voice.GhostMsg{Text: "寫一篇露營的心得"}}
	left := map[bool]bool{}
	for range 12 {
		m, err := c.Trial(t.Context(), s, j)
		if err != nil {
			t.Fatal(err)
		}
		left[m.Left] = true
		if !strings.Contains(m.Plain, "一般 AI 寫的") || strings.Contains(m.Dixi.Text, "一般 AI 寫的") || len(m.PlainSmells) <= len(m.Dixi.Left) {
			t.Fatalf("兩篇不對：%d %d", len(m.PlainSmells), len(m.Dixi.Left))
		}
		if len(left) == 2 {
			s.Judge(m, "fb", core.PickDixi)
			s.Judge(m, "fb", core.PickPlain)
			s.Judge(m, "fb", core.PickSame)
			s.Judge(m, "fb", core.PickDixi)
			break
		}
	}
	if len(left) != 2 {
		t.Error("左右沒有隨機")
	}
	if d, p, n := s.Score(); d != 2 || p != 1 || n != 1 {
		t.Errorf("累計：%d %d %d", d, p, n)
	}
	// 一般 AI 那篇不能拿到語氣檔案和段落
	sent, _ := os.ReadFile(log)
	_, plain, _ := strings.Cut(string(sent), "請幫我寫一篇要發在")
	plain, _, _ = strings.Cut(plain, "你要替下面這份檔案描述的人代筆")
	if strings.Contains(plain, "寫文章時") || strings.Contains(plain, "先講發生什麼事") {
		t.Error("一般 AI 也拿到語氣檔案")
	}
	// 存起來再讀，累計還在
	if err := errors.Join(c.Save(s)); err != nil {
		t.Fatal(err)
	}
	if got, _, err := c.Load(""); err != nil || len(got.Trials) != 4 {
		t.Errorf("存檔後不見了：%v", err)
	}
}
