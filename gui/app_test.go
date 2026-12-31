package gui

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/gui/app"
	"dixi/gui/guitest"
	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/internal/core"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
	"dixi/locales"

	"github.com/egoist/mygo/ui"
)

func TestWholeApp(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteFixture(dir); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(t.TempDir(), "sent.txt")
	exe, _ := os.Executable()
	t.Setenv("TONE_AGY", exe)
	t.Setenv("TONE_FAKE_AGY", log)

	r := guitest.Start(t, dir)
	r.App.Setting(func(s *core.Settings) { s.NoCheck = true }) // 自動檢查另外測
	r.See("在你的「下載」資料夾找到了", "Instagram", "1 份")
	r.Shot("1-home")
	r.Click("用這些開始")
	r.Wait("分析完成", func() bool { return r.Win.HasText("你跟別人差在哪") })
	r.Shot("2-tone")
	r.See("你說過的每一句話")
	d := r.App.Dots.Peek()
	f, _ := r.Win.Find("滑到任何一點，看那是你對誰說的哪一句")
	var spot ui.Point
	for x := float32(400); x < 1100 && r.Win.HasText("滑到任何一點"); x += 5 {
		spot = ui.Point{X: x, Y: f.Y - 180}
		r.Win.MoveTo(spot)
		r.Win.Advance(20 * time.Millisecond)
	}
	if r.Win.HasText("滑到任何一點") {
		t.Error("滑過點沒有顯示是哪一句")
	}
	r.Shot("2a-dots")
	r.Win.ClickAt(spot)
	r.Wait("那一則前後的對話", func() bool { return r.App.Full.Peek() != nil })
	if p := r.App.Full.Peek(); !slices.ContainsFunc(p.Full, func(l chat.Line) bool { return l.Hit && l.Me && l.T == p.T }) || len(p.Full) < 5 {
		t.Errorf("沒有前後的對話：%+v", p.Full)
	}
	r.Shot("2b-around")
	r.Click("看整段")
	r.Wait("整段對話", func() bool { return r.App.Page.Peek() == "find" && r.Win.HasText("回到剛剛的地方") })
	r.Settle()
	r.Shot("2c-record")
	r.Click("說話習慣")
	r.Settle()
	long := *r.App.State.Peek().Result

	ds := slices.Clone(d)
	for i := range ds {
		ds[i].Text = strings.Repeat("這句話很長，要看得到最後面。", 12) + "結尾"
	}
	r.App.Dots.Set(ds)
	r.App.State.Update(func(s *app.Saved) *app.Saved { n := *s; n.Result = &long; return &n })
	r.Win.Advance(1500 * time.Millisecond)
	r.Win.MoveTo(ui.Point{X: spot.X + 1, Y: spot.Y})
	r.Win.Advance(300 * time.Millisecond)
	r.Shot("2c-long")
	r.App.Dots.Set(d)
	r.App.State.Update(func(s *app.Saved) *app.Saved { n, x := *s, long; n.Result = &x; return &n })
	r.Win.Advance(1500 * time.Millisecond)
	if st := r.App.State.Peek().Result.Stats; len(d) != st.Total || st.Total == 0 {
		t.Errorf("點有 %d 個，訊息有 %d 則", len(d), st.Total)
	}
	// 找一個詞、點一項紀錄，圖上要亮起對的那幾點
	r.App.Find.Set("笑死")
	r.Win.Advance(300 * time.Millisecond)
	said := 0
	for _, x := range d {
		if strings.Contains(x.Text, "笑死") {
			said++
		}
	}
	r.See(fmt.Sprintf("「笑死」你說過 %d 則", said))
	r.Shot("2a-find")
	r.Win.Scroll(ui.Point{X: 700, Y: 500}, 0, map[bool]float32{true: 470, false: 5000}[os.Getenv("TONE_SMALL") != ""])
	r.Win.Advance(300 * time.Millisecond)
	rec := r.App.State.Peek().Result.Stats.Records
	for range 60 { // 下面還有「這一年算多少」，往回捲到紀錄那一塊
		if b, ok := r.Win.Find("話最多的一天"); ok && b.Y > 120 && b.Y < 500 {
			break
		}
		r.Win.Scroll(ui.Point{X: 700, Y: 400}, 0, -120)
		r.Win.Advance(100 * time.Millisecond)
	}
	r.Click("話最多的一天")
	r.See(fmt.Sprintf("話最多的一天，亮起來的是這 %d 則", rec.Busiest.N))
	if r.App.Find.Peek() != "" {
		t.Error("點紀錄之後，搜尋字還留著")
	}
	r.Shot("2a-records")
	if os.Getenv("TONE_SMALL") != "" { // 亮起來那一列在圖的下面，小視窗要再捲一下
		r.Win.Scroll(ui.Point{X: 700, Y: 400}, 0, 80)
		r.Win.Advance(300 * time.Millisecond)
	}
	r.Click("看全部")
	r.See("滑到任何一點")
	r.Click("存成分享長圖")
	r.Wait("語氣分享長圖", func() bool {
		k := r.App.Card.Peek()
		return k != nil && k.Bmp.Peek() != nil && r.Win.HasText("存到電腦")
	})
	r.Shot("2a-card")
	if d := os.Getenv("TONE_SHOTS"); d != "" {
		f, _ := os.Create(filepath.Join(d, "card.png"))
		png.Encode(f, r.App.Card.Peek().Img)
		f.Close()
	}
	r.Click("取消")
	for i, tab := range []struct{ name, text string }{{"用字", "開口第一個詞"}, {"節奏", "一週裡每個小時講了多少話，點越大越多"}, {"變化", "打字習慣的變化"}, {"對象", "你對每個人講話都不一樣"}} {
		r.Click(tab.name)
		r.See(tab.text)
		r.Shot(fmt.Sprintf("2%c-tab", 'b'+i))
		r.Win.Scroll(ui.Point{X: 700, Y: 500}, 0, 700)
		r.Win.Advance(300 * time.Millisecond)
		r.Shot(fmt.Sprintf("2%c-tab-more", 'b'+i))
	}
	r.Win.Scroll(ui.Point{X: 700, Y: 500}, 0, -5000)
	r.Win.Advance(300 * time.Millisecond)
	r.Click("多久回")
	mate := r.App.State.Peek().Result.Stats.People[0]
	r.App.OpenMate(mate.ID)
	r.Win.Advance(300 * time.Millisecond)
	r.See("你和 "+mate.Name, "聊天的節奏")
	r.Shot("2g-mate")
	r.Click("關閉")
	r.Click("總覽")

	// 看送出的內容：有對象、日期、完整前後文，能丟掉、能遮字；只列範例的人，不把考題的人算成 AI 會看到
	st := r.App.State.Peek()
	p := app.PeopleOf(st)[0]
	total := len(st.Examples())
	left := func() int { return len(r.App.State.Peek().Examples()) }
	r.See("AI 拿來學的對話", fmt.Sprintf("挑出的 %d 段，來自 %d 個人", total, app.ExamplePeopleCount(st.Examples())))
	// 考題對象不該出現在左側列表
	r.App.Edit(func(s *app.Saved) {
		x := *s.Result
		x.Questions = append(slices.Clone(x.Questions), tone.Pair{ID: "q-only", PartnerID: "q-only-id", Partner: "只出現在考題的人", Source: "instagram", T: 1e12})
		s.Result = &x
	})
	r.Win.Advance(200 * time.Millisecond)
	if r.Win.HasText("只出現在考題的人") {
		t.Error("考題的人不該出現在左側「AI 拿來學的對話」")
	}
	r.App.Edit(func(s *app.Saved) { *s = *st })
	r.Win.Advance(200 * time.Millisecond)
	r.Click("跟 " + p.Name + " 的對話")
	r.See(p.Name, strings.SplitAfter(say.When(p.Last().T), "）")[0], "再遮掉一些字", "AI 看不到的東西")
	r.Shot("3-talk")
	r.Click("不要用這段")
	if left() != total-1 {
		t.Errorf("丟掉一段後剩 %d，原本 %d", left(), total)
	}
	r.See("這段不給 AI 看")
	r.Click("恢復這段")
	r.Click("不要用這個人")
	if left() != total-len(p.Pairs) {
		t.Errorf("不用這個人之後剩 %d，原本 %d", left(), total)
	}
	r.See("都不給 AI 看")
	r.Shot("4-talk-off")
	r.Click("恢復這個人")
	if left() != total {
		t.Errorf("恢復後剩 %d", left())
	}
	r.App.Query.Set("沒有這個人")
	r.Win.Advance(300 * time.Millisecond)
	if r.Win.HasText("跟 " + p.Name + " 的對話") {
		t.Error("找人沒有作用")
	}
	r.See("找不到這個人")
	r.Click("看全部人")
	r.Win.Advance(300 * time.Millisecond)
	if r.App.Page.Peek() != "tone" || r.App.Tab.Peek() != 4 {
		t.Errorf("看全部人沒有到對象分頁：page=%s tab=%d", r.App.Page.Peek(), r.App.Tab.Peek())
	}
	r.App.Query.Set("")
	r.Win.Advance(300 * time.Millisecond)
	r.Click("跟 " + p.Name + " 的對話")
	if err := r.Win.Focus("例如綽號、公司"); err != nil {
		t.Fatal(err)
	}
	r.Win.Type("火鍋")
	r.Click("遮掉")
	if strings.Contains(r.App.State.Peek().Prompt(), "火鍋") {
		t.Error("遮掉的字還會送出")
	}

	r.Click("換聊天紀錄")
	r.See("重複的訊息只算一次", "你是")
	r.Shot("4b-import")
	r.Click("AI 版的我")
	r.See("它還不會講話")
	r.Shot("4c-notyet")
	// 沒有按「送出」之前，什麼都不能送
	r.Click("做出 AI 版的我")
	r.See("送到 Google")
	r.Shot("5-ask")
	if _, err := os.Stat(log); err == nil {
		t.Fatal("還沒同意就送出了")
	}
	r.Click("送出並開始")
	r.Wait("做好", func() bool { return r.Win.HasText("先傳一句試試") })
	r.Wait("題目出好", func() bool { return !r.App.QuizBusy.Peek() && !r.App.Tune.Peek() })
	sent, _ := os.ReadFile(log)
	// 人名不再自動擋（使用者自己遮的才擋，例如上面的「火鍋」）；電話這類聯絡方式和本人名字仍不能送出
	for _, bad := range []string{"火鍋", "0912", "測試本人"} {
		if strings.Contains(string(sent), bad) {
			t.Errorf("送出去的內容有 %q", bad)
		}
	}
	r.Shot("6-chat-empty")

	// 聊天、糾正
	r.Click("你在幹嘛")
	r.Wait("回覆", func() bool { return r.Win.HasText("我不會這樣回") })
	r.See("耍廢", "你咧")
	r.Click("我不會這樣回")
	r.Win.Type("沒幹嘛啊")
	r.Shot("7-fix")
	r.Click("記住")
	r.See("沒幹嘛啊", "已改成你的說法")
	if !strings.Contains(r.App.State.Peek().Skill, "> 沒幹嘛啊") {
		t.Error("糾正沒有寫進檔案")
	}
	r.Win.Focus("傳訊息給它")
	r.Win.Type("那晚餐呢")
	r.Click("傳送")
	r.Wait("第二句", func() bool { return !r.App.Replying.Peek() })
	r.Shot("8-chat")
	if sent, _ = os.ReadFile(log); !strings.Contains(string(sent), "你真正會回的是：沒幹嘛啊") {
		t.Error("糾正沒有告訴 AI")
	}

	// 猜題：回答到最後看得到分數
	r.Click("猜猜哪句是我")
	r.See("接下來，哪一個是你真的回的？")
	r.Shot("9-quiz")
	for i := 0; !r.Win.HasText("AI 騙到你"); i++ {
		if i > 25 {
			t.Fatal("猜題沒有結束")
		}
		r.Win.ClickAt(guitest.Center(r.Win.AccessAll(), locales.In(guitest.Lang()).QuizPick("left", "")))
		if i == 0 {
			r.Shot("10-quiz-answered")
		}
		r.Click("下一題")
	}
	r.See("它哪裡還不像你")
	r.Shot("11-score")

	// 照差距改一版：教過的回覆要留著，舊成績要記下來，然後重新出題
	r.Click("照差距改一版")
	r.Wait("改好", func() bool { return strings.Contains(r.App.State.Peek().Skill, "改過的第二版") })
	r.Wait("重新出題", func() bool { return !r.App.QuizBusy.Peek() && len(r.App.State.Peek().Quiz()) > 0 })
	if s := r.App.State.Peek(); !strings.Contains(s.Skill, "> 沒幹嘛啊") || len(s.Versions) < 2 || s.Versions[len(s.Versions)-2].N < 8 || len(s.Guesses) != 0 {
		t.Errorf("改版後狀態不對：%d 版", len(s.Versions))
	}

	r.Click("成品檔案")
	r.See("存成檔案")
	r.Shot("12-file")
	r.Click("複製純文字版")
	if c := r.Win.Clipboard(); c == "" || strings.Contains(c, "description:") {
		t.Error("純文字版不對")
	}
	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}

	// 舊版存的進度沒有新圖表：重開會自動補算，做好的 AI 和題目都要留著
	r.App.Edit(func(s *app.Saved) { x := *s.Result; x.Stats = tone.Stats{}; s.Result = &x })
	os.Remove(filepath.Join(dir, "dots.json"))
	r0 := guitest.Start(t, dir)
	r0.Wait("補算", func() bool { return r0.App.State.Peek().Result.Stats.Total > 0 && len(r0.App.Dots.Peek()) > 0 })
	if s := r0.App.State.Peek(); s.Skill == "" || len(s.Quiz()) == 0 {
		t.Error("補算把做好的東西弄丟了")
	}

	// 關掉再開，進度還在
	r2 := guitest.Start(t, dir)
	r2.See("先傳一句試試")
	r2.Click("跟 " + p.Name + " 的對話")
	r2.See("恢復 火鍋")
}

func TestFailures(t *testing.T) {
	dir := t.TempDir()
	r := guitest.Start(t, dir)
	r.See("把下載的資料夾或檔案拖進來")
	r.Shot("13-first-run")
	r.Click("怎麼下載紀錄？")
	r.See("格式選 JSON")
	r.Shot("13b-howto")
	r.Click("LINE")
	r.See("點「傳送聊天記錄」，例如用電子郵件寄給自己。", "電腦版的「儲存聊天」")
	r.Shot("13c-howto-line")
	r.Click("關閉")
	r.App.Analyze([]string{t.TempDir()}, nil)
	r.Wait("錯誤", func() bool { return r.Win.HasText("格式要選 JSON") })
	r.Shot("14-error")
	r.Click("知道了")

	// AI 失敗時要說得出原因，而且打過的字不能不見
	if err := tonetest.WriteFixture(dir); err != nil {
		t.Fatal(err)
	}
	exe, _ := os.Executable()
	t.Setenv("TONE_AGY", exe)
	t.Setenv("TONE_FAKE_AGY", "login")
	r = guitest.Start(t, dir)
	r.Click("用這些開始")
	r.Wait("分析完成", func() bool { return r.App.State.Peek().Result != nil })
	r.Click("做出 AI 版的我")
	r.Click("送出並開始")
	r.Wait("登入提示", func() bool { return r.Win.HasText("還沒登入") })
	r.App.Edit(func(s *app.Saved) { s.Skill = "---\nname: x\n---\nhi" })
	r.Win.Frame()
	r.App.Draft.Set("在嗎")
	r.App.Send()
	r.Wait("聊天失敗", func() bool { return !r.App.Replying.Peek() })
	if r.App.Draft.Peek() != "在嗎" || len(r.App.Chat.Peek()) != 0 {
		t.Error("失敗後打的字不見了")
	}

	// 存檔壞掉不能閃退，也不能蓋掉
	os.WriteFile(filepath.Join(dir, "state.json"), []byte("{壞"), 0o644)
	r = guitest.Start(t, dir)
	r.See("另外備份")
	if _, err := os.Stat(filepath.Join(dir, "state.json.壞掉的備份")); err != nil {
		t.Error(err)
	}
}

// 開始畫面在最小的視窗、找到很多份紀錄、又有錯誤訊息時，也要整頁放得下，不能捲。
func TestWelcomeFits(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"instagram-a", "instagram-b", "facebook-a", "facebook-b", "discord", "messenger-c"} {
		os.MkdirAll(filepath.Join(dir, n), 0o755)
		os.WriteFile(filepath.Join(dir, n, "a.json"), []byte("{}"), 0o644)
	}
	a := app.New(dir, dir)
	if len(a.Found) != 6 {
		t.Fatalf("找到 %d 份", len(a.Found))
	}
	tt := guitest.NewTester(func() { View(a) }, 960, 600)
	defer tt.Close()
	a.Err.Set("這裡面沒有聊天紀錄。格式要選 JSON，不是 HTML。")
	tt.Advance(300 * time.Millisecond)
	bar, _ := tt.Find("知道了")
	top, ok1 := tt.Find("做一個講話像你的 AI")
	end, ok2 := tt.Find("分析都在這台電腦上完成，要送東西給 AI 之前會先問你。")
	if !ok1 || !ok2 || top.Y-60 < bar.Y+bar.H || end.Y+end.H > 590 {
		t.Errorf("放不下：錯誤訊息到 %.0f，標題在 %.0f，最後一行到 %.0f", bar.Y+bar.H, top.Y, end.Y+end.H)
	}
	(&guitest.Rig{T: t, Win: tt, App: a}).Shot("15-small")
}

// 圖表要從 0 長到滿、停得下來；系統關掉動畫的人要直接看到完整的圖。
func TestMotion(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteFixture(dir); err != nil {
		t.Fatal(err)
	}
	r := guitest.Start(t, dir)
	r.Win.SetDark(true)
	r.Click("用這些開始")
	r.Wait("分析完成", func() bool { return r.App.State.Peek().Result != nil })
	r.Win.Advance(2 * time.Second)
	film := func(name string, act func(), ms ...int) (frames []int) {
		act()
		at := 0
		for _, m := range ms {
			r.Win.Advance(time.Duration(m-at) * time.Millisecond)
			at = m
			img := r.Win.Image()
			n := 0 // 右邊內容區有幾個橘色的點
			for y := 60; y < 800; y += 2 {
				for x := 290; x < 1190; x += 2 {
					if c := img.RGBAAt(x, y); c.R > 150 && c.G < 170 && c.B < 120 && int(c.R)-int(c.B) > 80 {
						n++
					}
				}
			}
			frames = append(frames, n)
			if d := os.Getenv("TONE_SHOTS"); d != "" {
				f, _ := os.Create(filepath.Join(d, fmt.Sprintf("m-%s-%04d.png", name, m)))
				png.Encode(f, img)
				f.Close()
			}
		}
		return frames
	}
	tab := func(n string) func() { return func() { r.Win.Click(n) } }
	for _, n := range []string{"節奏", "變化", "用字"} {
		f := film(n, tab(n), 60, 300, 600, 1500)
		if f[0] >= f[3] || f[3] == 0 {
			t.Errorf("%s 的圖沒有長出來：%v", n, f)
		}
		if r.Win.Animating() {
			t.Errorf("%s 的動畫停不下來", n)
		}
	}
	film("總覽", tab("總覽"), 60, 300, 600, 1500)
	film("找詞", func() { r.App.Find.Set("笑死") }, 60, 200, 400, 1000)
	r.App.Find.Set("")
	r.Win.Advance(time.Second)
	r.App.C.SetMotion(ui.MotionSystem) // 不管這台電腦是不是遠端連線
	r.Win.SetReduceMotion(true)
	if f := film("不動", tab("節奏"), 300, 1500); f[0] != f[1] || f[0] == 0 {
		t.Errorf("關掉動畫時，淡入完圖就要是完整的：%v", f)
	}
}
