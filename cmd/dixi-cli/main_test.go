package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"dixi/internal/core"
	"dixi/internal/store"
	"dixi/internal/testhome"
	"dixi/internal/tonetest"
)

func TestMain(m *testing.M) {
	if os.Getenv("TONE_FAKE_AGY") != "" {
		tonetest.FakeAgy()
		return
	}
	remove := testhome.Isolate()
	code := m.Run()
	remove()
	os.Exit(code)
}

type box struct {
	*testing.T
	dir, src string
	stdin    string
}

func (b *box) try(args ...string) (string, string, error) {
	var out, log bytes.Buffer
	err := run(b.Context(), append(args, "--data", b.dir), strings.NewReader(b.stdin), &out, &log)
	return out.String(), log.String(), err
}

func (b *box) ok(args ...string) string {
	b.Helper()
	out, log, err := b.try(args...)
	if err != nil {
		b.Fatalf("%q：%v\n%s%s", args, err, out, log)
	}
	return out
}

func (b *box) fails(want string, args ...string) {
	b.Helper()
	if out, _, err := b.try(args...); err == nil || !strings.Contains(err.Error(), want) {
		b.Errorf("%q 應該出錯「%s」，得到 %v\n%s", args, want, err, out)
	}
}

func (b *box) has(out string, ss ...string) {
	b.Helper()
	for _, s := range ss {
		if !strings.Contains(out, s) {
			b.Errorf("沒有「%s」：\n%.1500s", s, out)
		}
	}
}

func setup(t *testing.T) *box {
	b := &box{T: t, dir: filepath.Join(t.TempDir(), "data"), src: t.TempDir()}
	if err := errors.Join(tonetest.WriteFixture(b.src), tonetest.WriteSealed(b.src)); err != nil {
		t.Fatal(err)
	}
	return b
}

func TestPeopleCommands(t *testing.T) {
	b := setup(t)
	ig, fb := filepath.Join(b.src, "instagram-test"), filepath.Join(b.src, "messenger-sealed")
	b.has(b.ok("help"), "import", "--i-have-consent")
	b.fails("沒有「nope」", "nope")
	b.fails("要給匯出檔", "import")

	b.has(b.ok("import", ig, "--dry-run"), "14 個對話", "你是「", "沒有寫入")
	if _, err := os.Stat(filepath.Join(b.dir, "dixi.db")); err == nil {
		t.Error("--dry-run 建了資料庫")
	}
	b.fails("還沒有聊天紀錄", "analyze")
	b.has(b.ok("import", ig, fb), "加了 17 個對話")
	b.has(b.ok("import", ig), "加了 0 個對話、0 則訊息")
	b.has(b.ok("me"), "Instagram（instagram）：")
	b.fails("沒有「line」這個來源", "me", "line", "我")
	b.fails("沒有「不存在」這個人", "me", "instagram", "不存在")

	people := func() []store.Person {
		c, err := core.Open(b.dir)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		ps, err := c.People()
		if err != nil {
			t.Fatal(err)
		}
		return ps
	}
	ps := people()
	count := map[string]int{}
	for _, p := range ps {
		count[p.Name]++
	}
	var one, two store.Person
	for _, p := range ps {
		if count[p.Name] > 1 {
			b.fails("請改用編號", "tag", p.Name, "朋友")
		} else if one.ID == "" {
			one = p
		} else if two.ID == "" {
			two = p
		}
	}
	if _, log, _ := b.try("people"); !strings.Contains(log, "可能是同一個人") || !strings.Contains(log, "兩邊的名字一樣") {
		t.Errorf("沒有說誰可能是同一個人：%s", log)
	}
	b.ok("tag", one.Name, "家人")
	b.has(b.ok("people"), one.ID+"\t"+one.Name+"\t家人")
	b.fails("關係只能是", "tag", one.Name, "仇人")
	b.fails("找不到「誰啊」", "split", "誰啊")
	b.ok("merge", one.ID, two.ID)
	if n := len(people()); n != len(ps)-1 {
		t.Errorf("合併後 %d 個人，原本 %d", n, len(ps))
	}
	b.ok("split", one.ID)
	if n := len(people()); n != len(ps) {
		t.Errorf("拆開後 %d 個人，原本 %d", n, len(ps))
	}
	b.fails("沒有繼續", "forget", two.ID)
	b.stdin = "y\n"
	b.has(b.ok("forget", two.ID), "刪掉了 "+strconv.Itoa(two.Msgs)+" 則")
	b.fails("找不到", "forget", two.ID)

	b.has(b.ok("mute", "笑死"), "去掉 ")
	b.has(b.ok("mute"), "你加的\t")
	b.fails("已經不算了", "mute", "笑死")
	b.fails("沒有這樣的訊息", "mute", "從來沒說過這句")
	b.fails("沒有「哈囉」", "unmute", "哈囉")
	b.ok("unmute", "笑死")
	if s := b.ok("mute"); strings.Contains(s, "你加的") {
		t.Errorf("拿掉的規則還在：%s", s)
	}

	// 視窗開著時不能改，只能看。用測試的上層程序假裝是視窗
	os.WriteFile(filepath.Join(b.dir, "open.pid"), []byte(strconv.Itoa(os.Getppid())), 0o600)
	b.fails("視窗正開著", "tag", one.ID, "朋友")
	b.ok("people")
	b.ok("skill", "--preview")
}

func TestMakeCommands(t *testing.T) {
	b := setup(t)
	log, exe := filepath.Join(t.TempDir(), "sent.txt"), os.Args[0]
	t.Setenv("TONE_AGY", exe)
	t.Setenv("TONE_FAKE_AGY", log)
	b.ok("import", filepath.Join(b.src, "instagram-test"))
	b.has(b.ok("analyze"), "能用的對話", "一則訊息大約")
	var v struct{ Stats struct{ Total int } }
	if err := json.Unmarshal([]byte(b.ok("analyze", "--json")), &v); err != nil || v.Stats.Total == 0 {
		t.Errorf("--json：%v %+v", err, v)
	}

	// 加一段範例，再拿掉
	have := b.ok("examples")
	id := ""
	for _, l := range strings.Split(strings.TrimSpace(b.ok("examples", "--search", "火鍋")), "\n") {
		var p struct{ ID string }
		if json.Unmarshal([]byte(l), &p) == nil && !strings.Contains(have, p.ID) {
			id = p.ID
		}
	}
	if id == "" {
		t.Fatal("找不到還沒選到的對話")
	}
	b.ok("examples", "--pin", id)
	b.has(b.ok("examples"), id)
	b.fails("找不到這段對話", "examples", "--pin", "沒有這個")
	b.has(b.ok("examples"), id)

	// 沒答應就不送
	b.fails("還沒有成品", "eval")
	b.fails("沒有繼續", "skill")
	if _, err := os.Stat(log); err == nil {
		t.Fatal("還沒答應就送出去了")
	}
	b.has(b.ok("skill", "--preview"), "你要替「我」寫一份 SKILL.md")
	if _, err := os.Stat(log); err == nil {
		t.Fatal("--preview 送出去了")
	}
	dots, _ := os.ReadFile(filepath.Join(b.dir, "dots.json"))
	out := filepath.Join(t.TempDir(), "成品")
	b.ok("skill", "--out", out, "--yes")
	md, _ := os.ReadFile(filepath.Join(out, "SKILL.md"))
	b.has(string(md), "name: my-tone", "改過的第二版") // 第一版不像，自動改過
	if now, _ := os.ReadFile(filepath.Join(b.dir, "dots.json")); len(now) != len(dots) || len(now) < 100 {
		t.Errorf("圓點不見了：%d → %d", len(dots), len(now))
	}
	b.stdin = "y\n"
	b.has(b.ok("eval", "--skill", filepath.Join(out, "SKILL.md")), "總差距")
	// 換一批沒出過的題目，要記下來
	b.stdin = "y\n"
	b.has(b.ok("eval", "--new-questions"), "第 2 批題目", "總差距")
	b.stdin = "y\n"
	b.has(b.ok("eval", "--new-questions"), "第 3 批題目")
	b.has(b.ok("export", "--training", "--out", out), "train.jsonl 有")

	// 別人的語氣要先同意
	b.fails("--i-have-consent", "analyze", "--target", "王大明")
	b.has(b.ok("analyze", "--target", "王大明", "--i-have-consent"), "跟王大明聊天的人")
	b.has(b.ok("skill", "--target", "王大明", "--i-have-consent", "--yes", "--no-check"), "這份檔案模仿的是「王大明」")
}

func TestPeopleRooms(t *testing.T) {
	b := setup(t)
	if err := tonetest.WriteGroups(b.src); err != nil {
		t.Fatal(err)
	}
	b.ok("import", filepath.Join(b.src, "instagram-groups"), filepath.Join(b.src, "discord-groups"))
	b.has(b.ok("people"), "讀書會\t-\t", "instagram\t群組，5 人", "登山社\t-\t", "\n\t#閒聊\t文字頻道\t", "\n\t#週末走嘉明湖\t閒聊\t")
}

func TestDiscordOnlyMe(t *testing.T) {
	day := time.Date(2025, 9, 1, 12, 0, 0, 0, time.UTC)

	t.Run("只匯入Discord指定前後與錯誤與GUI互通", func(t *testing.T) {
		b := &box{T: t, dir: filepath.Join(t.TempDir(), "data"), src: t.TempDir()}
		if err := tonetest.WriteDirect(b.src, day, nil, 0, false); err != nil {
			t.Fatal(err)
		}
		dc := filepath.Join(b.src, "discord-direct")

		// --dry-run 不寫入，會列出候選帳號；配 --me 可先預覽
		dry := b.ok("import", dc, "--dry-run")
		b.has(dry, "Discord（discord）", "還不知道哪個是你", "可以選：", tonetest.DiscordMe)
		if _, err := os.Stat(filepath.Join(b.dir, "dixi.db")); err == nil {
			t.Fatal("--dry-run 建了資料庫")
		}
		b.has(b.ok("import", dc, "--dry-run", "--me", "100000000000000001"), "預覽指定 Discord（discord）上的你是「"+tonetest.DiscordMe+"」", "你是「"+tonetest.DiscordMe+"」")
		if _, err := os.Stat(filepath.Join(b.dir, "settings.json")); err == nil {
			t.Fatal("--dry-run 寫了設定檔")
		}

		// 只匯入 Discord 且沒給 --me：給清楚的白話錯誤，並且已經把紀錄存進資料庫
		b.fails("還不知道 Discord（discord）上哪個帳號是你", "import", dc)
		b.fails("dixi-cli me discord", "analyze")

		// me 可以直接列出候選帳號與 ID，不印聊天內容
		list := b.ok("me")
		b.has(list, "Discord（discord）：還沒指定", tonetest.DiscordMe, "100000000000000001")
		if strings.Contains(list, "第 0 句話") {
			t.Fatalf("me 不該印出聊天內容：\n%s", list)
		}

		// 指定錯誤的來源、不存在的名字、曖昧的暱稱
		b.fails("沒有「line」這個來源", "me", "line", "我")
		b.fails("沒有「不存在」這個人", "me", "discord", "不存在")
		b.fails("有 2 個「阿藍」", "me", "discord", "阿藍")

		// 用帳號編號指定後就能分析，且跟桌面程式用同一份 settings.json
		b.has(b.ok("me", "discord", "100000000000000001"), "已指定 Discord（discord）上的你是「"+tonetest.DiscordMe+"」")
		b.has(b.ok("me"), "Discord（discord）："+tonetest.DiscordMe, "分析用了你說的")
		b.has(b.ok("analyze"), "能用的對話")

		// 模擬桌面程式打開同一份資料夾，設定與分析結果要完全互通
		c, err := core.Open(b.dir)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		set := c.Settings()
		if set.Me["discord"] != tonetest.DiscordMe || set.MeID["discord"] != "100000000000000001" {
			t.Fatalf("桌面程式讀到的設定不對：Me=%v MeID=%v", set.Me, set.MeID)
		}
		r, err := c.Analyze(&core.State{})
		if err != nil || r.Me["discord"] != tonetest.DiscordMe {
			t.Fatalf("桌面程式分析失敗：%v %v", err, r)
		}

		// 視窗開著時：me 唯讀查詢可以，但指定會被擋下
		os.WriteFile(filepath.Join(b.dir, "open.pid"), []byte(strconv.Itoa(os.Getppid())), 0o600)
		b.ok("me")
		b.fails("視窗正開著", "me", "discord", "tester_01")
		b.fails("視窗正開著", "analyze", "--me", "tester_01")
	})

	t.Run("import直接帶--me與桌面程式設好後CLI直接讀", func(t *testing.T) {
		b := &box{T: t, dir: filepath.Join(t.TempDir(), "data"), src: t.TempDir()}
		if err := tonetest.WriteGroups(b.src); err != nil {
			t.Fatal(err)
		}
		dc := filepath.Join(b.src, "discord-groups")

		b.fails("沒有「錯的名字」這個人", "import", dc, "--me", "錯的名字")
		// 失敗時對話已經先存起來了，直接補指定就能分析
		b.has(b.ok("me", "tester_01"), "已指定 Discord（discord）上的你是「"+tonetest.DiscordMe+"」")
		b.has(b.ok("me"), "Discord（discord）："+tonetest.DiscordMe)

		// 全新資料夾直接用 import --me 一步完成
		bOne := &box{T: t, dir: filepath.Join(t.TempDir(), "one-step")}
		bOne.has(bOne.ok("import", dc, "--me", "tester_01"), "已指定 Discord（discord）上的你是「"+tonetest.DiscordMe+"」", "加了 8 個對話")
		bOne.has(bOne.ok("analyze"), "能用的對話")

		// 反向互通：桌面程式先用 SetMe 存進 settings.json，CLI 直接分析不用重設
		guiDir := filepath.Join(t.TempDir(), "gui-data")
		c, err := core.Open(guiDir)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.Import([]string{dc}, nil); err != nil {
			t.Fatal(err)
		}
		if err := c.SetMe("discord", tonetest.DiscordMe); err != nil {
			t.Fatal(err)
		}
		c.Close()

		b2 := &box{T: t, dir: guiDir}
		b2.has(b2.ok("me"), "Discord（discord）："+tonetest.DiscordMe)
		b2.has(b2.ok("analyze"), "能用的對話")
	})

	t.Run("只有單一LINE群組時也能列出並指定", func(t *testing.T) {
		src := t.TempDir()
		lineDir := filepath.Join(src, "line-only")
		if err := os.MkdirAll(lineDir, 0o755); err != nil {
			t.Fatal(err)
		}
		var at []time.Time
		var ms [][2]string
		for i := range 30 {
			t0 := time.Date(2025, 10, 1+i, 21, 0, 0, 0, time.Local)
			for j, m := range [][2]string{{"林小滿", "這週要約哪一天"}, {"何必問", "我都可以"}, {tonetest.LineMe, "我禮拜六可以"}} {
				at, ms = append(at, t0.Add(time.Duration(j)*time.Minute)), append(ms, m)
			}
		}
		if err := os.WriteFile(filepath.Join(lineDir, "[LINE]羽球團的聊天.txt"), []byte(tonetest.LineFile("[LINE] 羽球團的聊天記錄", at, ms)), 0o644); err != nil {
			t.Fatal(err)
		}

		b := &box{T: t, dir: filepath.Join(t.TempDir(), "data")}
		b.fails("還不知道 LINE（line）上哪個帳號是你", "import", lineDir)
		b.has(b.ok("me"), "LINE（line）：還沒指定", tonetest.LineMe)
		b.has(b.ok("me", "line", tonetest.LineMe), "已指定 LINE（line）上的你是「"+tonetest.LineMe+"」")
		b.has(b.ok("analyze"), "能用的對話")
	})
}
