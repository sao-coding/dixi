package gui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/gui/app"
	"dixi/gui/guitest"
	"dixi/gui/pages/settings"
	"dixi/internal/chat"
	"dixi/internal/core"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
	"dixi/internal/voice"

	"github.com/egoist/mygo/ui"
)

func TestPinAndExport(t *testing.T) {
	r, _, _ := guitest.Ready(t)
	was := len(r.App.State.Peek().Examples())
	r.Click("加一段對話")
	r.Wait("找到對話", func() bool { return r.Win.HasText("加進去") })
	r.Win.Type("鹽當成糖")
	r.Wait("搜尋", func() bool { return r.Win.HasText("哈哈哈喝了一大口") && !r.Win.HasText("上次的事") })
	r.Shot("28-add")
	r.Click("加進去")
	st := r.App.State.Peek()
	if len(st.Pins) != 1 || len(st.Examples()) != was+1 {
		t.Fatalf("沒有加進去：%d 變 %d", was, len(st.Examples()))
	}
	r.App.Adding.Set(false)
	r.App.Recount(func() error { return nil })
	r.Settle()
	if !slices.ContainsFunc(r.App.State.Peek().Examples(), func(p tone.Pair) bool { return p.ID == st.Pins[0] }) {
		t.Error("重算之後不見了")
	}
}

func TestImprove(t *testing.T) {
	r, dir, log := guitest.Ready(t)
	r.App.Tag(r.Folk("阿公").ID, chat.Family)
	r.Settle()
	r.App.Produce()
	r.Wait("第一版", func() bool { return r.App.State.Peek().Skill != "" })
	r.Wait("自動改好", func() bool { return !r.App.QuizBusy.Peek() && !r.App.Tune.Peek() })
	st := r.App.State.Peek()
	if len(st.Versions) < 2 || !strings.Contains(st.Skill, "改過的第二版") {
		t.Fatalf("沒有自動改：%d 版", len(st.Versions))
	}
	if a, b := st.Versions[0].Off, st.Versions[1].Off; a <= b || b < 0 {
		t.Errorf("換上的那一版沒有比較像：%v 變 %v", a, b)
	}
	sent, _ := os.ReadFile(log)
	if !strings.Contains(string(sent), "對方是家人") {
		t.Error("沒有告訴 AI 對方是家人")
	}
	r.Click("成品檔案")
	r.See("版本紀錄", "第 2 版，自動改得更像", "使用中", "第 1 版，第一次做")
	r.Shot("29-file")
	r.Click("換回這版")
	if s := r.App.State.Peek(); s.Now != st.Versions[0].T || strings.Contains(s.Skill, "改過的第二版") || len(s.Quiz()) == 0 {
		t.Error("沒有換回第一版")
	}
	if !r.Win.HasText("一次回一到三則") {
		t.Log("文字框的內容不在 Texts 裡，改看狀態")
	}
	r.Click("存成檔案")
	r.See("SKILL.md", "純文字版", "微調資料集")
	r.Shot("30-export")
	r.Click("取消")

	// 換身分聊天、參考過去的回覆
	r.Click("設定")
	r.See("做完自動檢查，不像就再改", "聊天時參考以前的回覆", "資料放在這裡", "刪掉所有資料", "Dixi")
	r.Shot("31-settings")
	r.App.Setting(func(s *core.Settings) { s.Recall = true })
	r.Click("AI 版的我")
	r.App.Rel.Set(chat.Family)
	r.Win.Advance(100 * time.Millisecond)
	r.See("你當家人，它當你。")
	r.App.Draft.Set("那火鍋怎樣")
	r.App.Send()
	r.Wait("回覆", func() bool { return !r.App.Replying.Peek() })
	r.Shot("32-chat-family")
	sent, _ = os.ReadFile(log)
	last := string(sent[strings.LastIndex(string(sent), "接下來你就是"):])
	body := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(last), "====="))
	sh, err := r.App.Core.Shape(r.App.State.Peek())
	if err != nil {
		t.Fatalf("拿形狀表失敗：%v", err)
	}
	wantCap := voice.CapText(sh.Draw(chat.Family, voice.Seed("那火鍋怎樣")), r.App.State.Peek().WritingLang())
	if wantCap == "" {
		t.Fatal("預期會抽出聊天上限提示")
	}
	wantSuffix := "那火鍋怎樣\n（" + wantCap + "）"
	if !strings.Contains(last, "跟家人聊天") || !strings.Contains(last, "下面是你以前的對話") || !strings.HasSuffix(body, wantSuffix) {
		t.Errorf("送出的內容不對（預期結尾 %q）：%s", wantSuffix, last[max(0, len(last)-600):])
	}
	for _, forbid := range []string{"至少", "最少"} {
		if strings.Contains(wantCap, forbid) {
			t.Errorf("上限提示不該有下限字眼 %q：%s", forbid, wantCap)
		}
	}
	// 人名不再自動擋，只有使用者自己遮的字才擋；電話和本人名字仍不能送出
	for _, bad := range []string{"0912", "測試本人"} {
		if strings.Contains(string(sent), bad) {
			t.Errorf("送出去的內容有 %q", bad)
		}
	}

	// 使用者一開始猜題，背景就要停手
	r.App.Improve(1)
	r.App.Guess(r.App.State.Peek().Quiz()[0].ID, true)
	if r.App.Tune.Peek() {
		t.Error("還在背景改")
	}

	// 全部刪掉
	r.App.Core.Release()
	r.App.Core.Quit()
	r2 := guitest.Start(t, dir)
	r2.See("AI 版的我")
	r2.Wait("背景工作", func() bool { return len(r2.App.Folk.Peek()) > 0 && !r2.App.Calc.Peek() })
	r2.Click("設定")
	r2.See("資料放在這裡")
	r2.Win.Scroll(ui.Point{X: 500, Y: 400}, 0, 700)
	r2.Win.Advance(300 * time.Millisecond)
	r2.Shot("33-settings-data")
	settings.Wipe(r2.App)
	r2.Win.Advance(300 * time.Millisecond)
	r2.Shot("33-wipe")
	r2.Click("我知道刪掉之後救不回來")
	r2.Click("全部刪掉")
	r2.See("做一個講話像你的 AI")
	r2.Wait("刪完", func() bool { return r2.App.Busy.Peek() == "" })
	r2.App.Core.Quit()
	for _, p := range []string{"state*", "dots*", "settings.json*", "dixi.db*"} {
		if fs, _ := filepath.Glob(filepath.Join(dir, p)); len(fs) != 0 {
			t.Errorf("還留著 %v", fs)
		}
	}
}

func TestSomeoneElse(t *testing.T) {
	r, _, log := guitest.Ready(t)
	p := r.Folk("林小華")
	r.App.OpenMate(p.ID)
	r.App.Imitate(p)
	r.Win.Advance(300 * time.Millisecond)
	r.See("做一個像 林小華 的 AI？")
	r.Shot("34-consent")
	r.Win.Click("開始") // 沒有勾同意之前按不下去
	r.Win.Advance(300 * time.Millisecond)
	if r.App.State.Peek().Target != "" || r.App.Busy.Peek() != "" {
		t.Fatal("沒有同意就開始了")
	}
	r.Click("林小華 知道這件事，而且同意")
	r.Click("開始")
	r.Wait("換成林小華", func() bool { return r.App.State.Peek().Target == p.ID && r.App.Busy.Peek() == "" })
	r.See("現在做的是林小華的語氣，畫面上的「你」都是指林小華。", "AI 版的林小華", "回到我自己")
	r.Shot("35-other")
	r.App.Produce()
	r.Wait("做好", func() bool { return !r.App.QuizBusy.Peek() && !r.App.Tune.Peek() && r.App.State.Peek().Skill != "" })
	if s := r.App.State.Peek().Skill; !strings.Contains(s, "「林小華」的說話語氣，經過本人同意") {
		t.Errorf("沒有寫明是誰：%s", s[:200])
	}
	r.App.Draft.Set("在嗎")
	r.App.Send()
	r.Wait("回覆", func() bool { return !r.App.Replying.Peek() })
	sent, _ := os.ReadFile(log)
	for _, bad := range []string{"林小華", "小華", "測試本人"} {
		if strings.Contains(string(sent), bad) {
			t.Errorf("送出去的內容有 %q", bad)
		}
	}
	r.Click("回到我自己")
	if s := r.App.State.Peek(); s.Target != "" || s.Skill != "" || s.Result == nil {
		t.Error("自己的進度被動到了")
	}
	r.App.Tab.Set(4)
	r.Win.Advance(300 * time.Millisecond)
	r.See("你做過的別人的語氣")
	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}
}

// 有資料庫之前的進度，第一次打開要自動從原本的檔案補進來；檔案不在了也不能弄丟做好的東西。
func TestUpgrade(t *testing.T) {
	r, dir, _ := guitest.Ready(t)
	r.App.Edit(func(s *app.Saved) {
		s.Skill, s.Me = "---\nname: x\n---\n\n舊的", map[string]string{"instagram": "測試本人"}
	})
	want := len(r.App.State.Peek().Examples())
	r.App.Core.Quit()
	var m map[string]any
	b, _ := os.ReadFile(filepath.Join(dir, "state.json"))
	json.Unmarshal(b, &m)
	delete(m, "versions")
	delete(m, "pins")
	// 舊版算出來、被自動回覆灌進去的口頭禪，打開新版要真的換掉
	res := m["result"].(map[string]any)
	res["stats"].(map[string]any)["version"] = tone.StatsVersion - 1
	res["profile"].(map[string]any)["phrases"] = []tone.Phrase{{Word: "目前不在", Me: 16.9}}
	b, _ = json.Marshal(m)
	old := func() string {
		d := t.TempDir()
		os.WriteFile(filepath.Join(d, "state.json"), b, 0o644)
		dots, _ := os.ReadFile(filepath.Join(dir, "dots.json"))
		os.WriteFile(filepath.Join(d, "dots.json"), dots, 0o644)
		return d
	}
	a := guitest.Start(t, old())
	a.Wait("補資料", func() bool { return len(a.App.Folk.Peek()) == 17 && !a.App.Calc.Peek() })
	if s := a.App.State.Peek(); s.Skill == "" || len(s.Examples()) != want || a.App.Err.Peek() != "" {
		t.Errorf("升級後：%d 段（原本 %d）%s", len(s.Examples()), want, a.App.Err.Peek())
	}
	if r := a.App.State.Peek().Result; r.Stats.Version != tone.StatsVersion || slices.ContainsFunc(r.Profile.Phrases, func(p tone.Phrase) bool { return p.Word == "目前不在" }) {
		t.Error("舊的口頭禪沒有換掉")
	}
	if a.App.Core.Settings().Me["instagram"] != "測試本人" {
		t.Error("沒有記住哪個是你")
	}
	d := old()
	for _, n := range []string{"instagram-test", "messenger-sealed"} {
		os.RemoveAll(filepath.Join(dir, n))
	}
	c := guitest.Start(t, d)
	c.Wait("說明搬走了", func() bool { return guitest.SaysPart(c.App.Err.Peek(), "搬走了") && !c.App.Calc.Peek() })
	if s := c.App.State.Peek(); s.Skill == "" || len(s.Examples()) != want {
		t.Error("原始檔不在時把進度弄丟了")
	}
}

func TestDiscordAndYears(t *testing.T) {
	r, dir, _ := guitest.Ready(t)
	if err := tonetest.WriteDiscord(dir); err != nil {
		t.Fatal(err)
	}
	r.App.Analyze([]string{filepath.Join(dir, "discord")}, nil)
	r.Wait("加完", func() bool { return r.App.Busy.Peek() == "" })
	r.See("Discord 上哪個是你？", "先不用", "這一年算多少")
	r.Shot("40-ask-discord")
	was := r.App.State.Peek().Result.Stats.Total
	r.Click("換聊天紀錄")
	r.See("還沒選哪個是你，所以沒有算進來")
	r.Shot("41-sources")
	r.App.Analyze(nil, func() error { return r.App.Core.SetMe("discord", "小測（tester_01）") })
	r.Wait("算完", func() bool { return r.App.Busy.Peek() == "" })
	res := r.App.State.Peek().Result
	if res.Stats.Total != was+200 || r.Win.HasText("Discord 上哪個是你？") {
		t.Errorf("沒有算進來：%d，原本 %d", res.Stats.Total, was)
	}
	r.Click("換聊天紀錄")
	r.See("分析用了你說的 200 則")
	r.App.Years(2)
	r.Settle()
	if r.App.Core.Settings().Years != 2 || r.App.State.Peek().Fresh {
		t.Error("沒有換範圍")
	}
	r.App.Open(r.Folk("測試伺服器").ID)
	r.Win.Advance(300 * time.Millisecond)
	r.See("貓王")
	r.Shot("42-server-talk")
}
