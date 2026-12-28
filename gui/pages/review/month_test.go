package review

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dixi/gui/app"
	"dixi/gui/cards"
	"dixi/gui/guitest"
	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"

	"github.com/egoist/mygo/ui"
)

// monthRig 載入 Messenger、Instagram 與 Discord 伺服器資料，預設打開年度回顧。
func monthRig(t *testing.T) *guitest.Rig {
	t.Helper()
	dir := t.TempDir()
	if err := tonetest.WriteYears(dir); err != nil {
		t.Fatal(err)
	}
	if err := tonetest.WriteServers(dir); err != nil {
		t.Fatal(err)
	}
	r := guitest.Start(t, dir)
	r.App.Analyze([]string{
		filepath.Join(dir, "facebook-years"),
		filepath.Join(dir, "instagram-years"),
		filepath.Join(dir, "discord-servers"),
	}, nil)
	r.Idle()
	r.App.Analyze(nil, func() error { return r.App.Core.SetMe("discord", tonetest.DiscordMe) })
	r.Idle()
	r.Click("回顧")
	r.Year(2025)
	if r.Win.HasText("貼圖 #") {
		t.Error("年度回顧不應直接印出貼圖編號")
	}
	return r
}

func monthAt(r *guitest.Rig, y, m int) {
	r.Helper()
	r.Wait("算好那個月", func() bool {
		g := r.App.Annual.GotM.Peek()
		return g != nil && g.Year == y && g.Month == m
	})
}

func monthScope(r *guitest.Rig, kind string) {
	r.Helper()
	r.Wait("切換範圍", func() bool {
		g := r.App.Annual.GotM.Peek()
		return g != nil && g.ScopeKind == kind
	})
}

func TestMonthUI(t *testing.T) {
	r := monthRig(t)

	// 預設打開一定是「年」
	if r.App.Annual.Mode.Peek() != 0 {
		t.Fatalf("預設應是年模式：%d", r.App.Annual.Mode.Peek())
	}

	// 切到「月」應落在 2025 年最新有資料的月份
	r.Click("月")
	r.Wait("進入月份回顧", func() bool {
		g := r.App.Annual.GotM.Peek()
		return g != nil && g.Year == 2025 && r.Win.HasText("月份回顧")
	})

	// 打開月份清單挑 2025 年 8 月（這個月有最多話的一天和豐富資料）
	r.Click("哪一個月")
	r.Win.Advance(300 * time.Millisecond)
	r.See("2025 年", "1 月", "12 月")
	r.Click(say.MonthName(time.Date(2025, 8, 1, 0, 0, 0, 0, time.Local))) // 別種語言月份按鈕寫月份名
	monthAt(r, 2025, 8)
	r.See("8 月", "2025 年", "話最多的是")
	if r.Win.HasText("貼圖 #") {
		t.Error("月份回顧不應直接印出貼圖編號")
	}
	r.Shot("m01-month-all-top")
	r.Down(620)
	r.Shot("m02-month-all-people")
	r.Down(1600)
	r.Shot("m03-month-all-end")

	// 往回切跨年到 2024 年 12 月，確認 2025 年 1 月比的是 2024 年 12 月
	goMonth(r.App, 202501)
	monthAt(r, 2025, 1)
	r.See("2024 年 12 月")
	r.Click("上個月")
	monthAt(r, 2024, 12)
	r.Click("下個月")
	monthAt(r, 2025, 1)

	// 切到單一平台：Discord
	r.Click("看哪個範圍")
	r.Win.Advance(300 * time.Millisecond)
	r.Click("Discord")
	monthScope(r, "source")
	r.See("Discord", "週末桌遊團")
	r.Shot("m04-month-discord-top")
	r.Down(700)
	r.Shot("m05-month-discord-end")

	// 切到單一 Discord 伺服器：週末桌遊團
	r.Click("看哪個範圍")
	r.Win.Advance(300 * time.Millisecond)
	r.Click("群組／頻道")
	r.Win.Advance(200 * time.Millisecond)
	r.Click("週末桌遊團")
	monthScope(r, "server")
	r.See("週末桌遊團", "話最多", "#")
	r.Shot("m06-month-server-top")
	r.Down(700)
	r.Shot("m07-month-server-end")

	// 切到單一頻道：週末桌遊團 #大廳
	r.Click("看哪個範圍")
	r.Win.Advance(300 * time.Millisecond)
	r.Click("群組／頻道")
	r.Win.Advance(200 * time.Millisecond)
	r.Click("週末桌遊團 #大廳")
	monthScope(r, "channel")
	r.See("週末桌遊團 #大廳")
	r.Shot("m08-month-channel")

	// 從「月」切回「年」應保留所在年份與範圍
	curY := r.App.Annual.GotM.Peek().Year
	r.Click("年")
	r.Wait("切回年度保留年份與範圍", func() bool {
		g := r.App.Annual.Got.Peek()
		return g != nil && g.Year == curY && g.ScopeKind == "channel"
	})
	r.Click("清除範圍")
	r.Wait("清除範圍回到全部", func() bool {
		g := r.App.Annual.Got.Peek()
		return g != nil && g.ScopeKind == "" && g.Year == curY
	})

	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}
}

func TestMonthPictureAndPrivacy(t *testing.T) {
	r := monthRig(t)
	r.Click("月")
	r.Wait("進入月份回顧", func() bool { return r.App.Annual.GotM.Peek() != nil })
	goMonth(r.App, 202508)
	monthAt(r, 2025, 8)

	m := r.App.Annual.GotM.Peek()
	img := monthImage(r.App, m, false, true, true)
	if img.Rect.Dx() != cards.YearW*2 || img.Rect.Dy() < 1200 || img.Rect.Dy() > cards.MaxLongCardHeight {
		t.Errorf("月份長圖尺寸不合理：%v", img.Rect)
	}
	if d := os.Getenv("TONE_SHOTS"); d != "" {
		for _, dark := range []bool{true, false} {
			suffix := map[bool]string{true: "-dark", false: "-light"}[dark]
			f, _ := os.Create(filepath.Join(d, "m09-month-print"+suffix+".png"))
			png.Encode(f, monthImage(r.App, m, dark, true, dark))
			f.Close()
		}
	}

	r.Click("存成圖片")
	r.Wait("預覽", func() bool { return r.App.Annual.MShot.Peek() != nil })
	r.See("存成一張長圖", "名字換成了英文字母")
	r.Shot("m10-month-save")

	oldPick := cards.PickPairSave
	t.Cleanup(func() { cards.PickPairSave = oldPick })
	outDir := t.TempDir()
	var gotDefault, savedPath string
	cards.PickPairSave = func(name string) (string, error) {
		gotDefault = name
		savedPath = filepath.Join(outDir, name)
		return savedPath, nil
	}
	r.Click("存到電腦")
	r.Wait("存檔完成", func() bool { return r.App.Annual.MShot.Peek() == nil && r.Win.HasText("已存到 ") })
	if !guitest.SaysPart(gotDefault, "我的 2025年8月 聊天回顧.png") {
		t.Errorf("月份長圖預設檔名不對：%q", gotDefault)
	}
	if _, err := os.Stat(savedPath); err != nil {
		t.Fatalf("找不到存好的月份圖：%v", err)
	}

	// 驗證遮名與敏感詞過濾（包含單一伺服器／群組模式）
	r.App.Edit(func(st *app.Saved) {
		st.Masks = []chat.Mask{{Word: "秘密基地", Label: "［某地］"}}
		st.SkipWords = map[string]bool{"不准說": true}
	})
	base := *m
	base.Words = []tone.YearWord{
		{Word: "密碼", N: 50, Was: 0},
		{Word: "秘密基地", N: 40, Was: 0},
		{Word: "不准說", N: 30, Was: 0},
		{Word: "找小滿", N: 20, Was: 0},
		{Word: "超級巨", N: 15, Was: 0},
	}
	base.WordsCompared = true
	base.Media.Stickers = []tone.Count{
		{Word: "林小滿貼圖", N: 12},
		{Word: "可愛貓貓", N: 8},
	}
	v := &monthView{MonthReview: &base, reviewLook: reviewLook{a: r.App, print: cards.YearW - 72, mask: true, words: true}}
	tt := guitest.NewTester(func() { ui.Column().Children(v.draw) }, cards.YearW, 3200)
	defer tt.Close()
	all := strings.Join(tt.Texts(), "｜")
	for _, a := range tt.AccessAll() {
		all += "｜" + a.Name
	}
	for _, want := range []string{"超級巨", "可愛貓貓"} {
		if !strings.Contains(all, want) {
			t.Errorf("遮名月份長圖缺少「%s」：%s", want, all)
		}
	}
	for _, forbid := range []string{"密碼", "秘密基地", "不准說", "找小滿", "林小滿", "阿哲", "花東自由行"} {
		if strings.Contains(all, forbid) {
			t.Errorf("遮名月份長圖不該出現「%s」：%s", forbid, all)
		}
	}

	// 切換成伺服器範圍的遮名長圖，不能露出伺服器名、頻道名或成員真名
	r.Click("看哪個範圍")
	r.Win.Advance(300 * time.Millisecond)
	r.Click("群組／頻道")
	r.Win.Advance(200 * time.Millisecond)
	r.Click("週末桌遊團")
	monthScope(r, "server")
	srv := r.App.Annual.GotM.Peek()
	vSrv := &monthView{MonthReview: srv, reviewLook: reviewLook{a: r.App, print: cards.YearW - 72, mask: true, words: true}}
	ttSrv := guitest.NewTester(func() { ui.Column().Children(vSrv.draw) }, cards.YearW, 3200)
	defer ttSrv.Close()
	srvOut := strings.Join(ttSrv.Texts(), "｜")
	for _, forbid := range []string{"週末桌遊團", "大廳", "約團", "深夜食堂", "桌長", "小樹", "阿棋", "夜貓"} {
		if strings.Contains(srvOut, forbid) {
			t.Errorf("伺服器遮名長圖不該出現「%s」：%s", forbid, srvOut)
		}
	}
	if !guitest.SaysPart(srvOut, "某個伺服器") || !guitest.SaysPart(srvOut, "#頻道 A") {
		t.Errorf("伺服器遮名長圖缺少替代標籤：%s", srvOut)
	}
}
