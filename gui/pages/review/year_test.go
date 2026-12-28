package review

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dixi/gui/app"
	"dixi/gui/cards"
	"dixi/gui/charts"
	"dixi/gui/guitest"
	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"

	"github.com/egoist/mygo/ui"
)

func TestHoursYearReview(t *testing.T) {
	r := guitest.YearRig(t)
	g := r.App.Annual.Got.Peek()
	want := say.HoursConclusion(g.Hours)
	if want == "" {
		t.Fatalf("2025 年度回顧應有時段比較結論：%+v", g.Hours)
	}
	r.ScrollTo(want)
	r.See(want, "跟 2024 年比", "24 時", "星期幾傳訊息的比例")
	r.Shot("hours-year")
	picture(r, "hours-year-img", false, false, false)
	picture(r, "hours-year-img-dark", false, false, true)

	// 2023 是第一年，不到兩年不顯示跨年比較
	r.Click("前一年")
	r.Year(2024)
	r.Click("前一年")
	r.Year(2023)
	if r.Win.HasText("跟 2022 年比") || r.Win.HasText("星期幾傳訊息的比例") {
		t.Error("第一年不應顯示跨年時段比較")
	}
}

func TestHoursSingleYear(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteFixture(dir); err != nil {
		t.Fatal(err)
	}
	r := guitest.Start(t, dir)
	r.App.Analyze([]string{dir}, nil)
	r.Idle()
	r.Click("說話習慣")
	r.Settle()
	r.Click("變化")
	r.Settle()
	r.ScrollTo("年份不到 2 年")
	r.See("年份不到 2 年")
	r.Shot("hours-single")
}

func picture(r *guitest.Rig, name string, names, words, dark bool) {
	d := os.Getenv("TONE_SHOTS")
	if d == "" {
		return
	}
	f, _ := os.Create(filepath.Join(d, name+".png"))
	png.Encode(f, yearImage(r.App, r.App.Annual.Got.Peek(), names, words, dark))
	f.Close()
}

func TestYear(t *testing.T) {
	r := guitest.YearRig(t)
	r.See("2025", "則話，", "最常聊的是", "林小滿", "Instagram 只到 9/", "超級巨")
	r.Shot("90-year-top")
	r.Down(620)
	r.Shot("91-year-months")
	r.Down(620)
	r.Shot("92-year-people")
	r.Down(620)
	r.Shot("93-year-night")
	r.Down(2000)
	r.Shot("94-year-end")
	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}

	// 換年份：第一年沒有前一年可以比，也不能說全年
	r.Click("前一年")
	r.Year(2024)
	r.Click("前一年")
	r.Year(2023)
	r.See("6/1 到 12/31，你說了")
	if r.Win.HasText("話比 2022 年") || r.Win.HasText("才開始常說") {
		t.Error("沒有前一年，不應該比")
	}
	r.Shot("95-year-partial")
	r.Click("後一年")
	r.Click("後一年")
	r.Year(2025)

	r.Click("後一年") // 只有幾天的一年也畫得出來
	r.Year(2026)
	r.See("到 1/")
	r.Shot("95-year-few")
	r.Click("前一年")
	r.Year(2025)

	// 標成私密的整個不見，重算完也一樣
	who := r.Folk("林小滿")
	r.App.Tag(who.ID, chat.Private)
	r.App.Page.Set("tone")
	r.Win.Frame()
	r.Click("回顧")
	r.Year(2025)
	if r.Win.HasText("林小滿") {
		t.Error("私密的人還在")
	}
	r.Idle()
	r.Year(2025)
	r.Win.Advance(300 * time.Millisecond)
	if r.Win.HasText("林小滿") {
		t.Error("重算後私密的人還在")
	}
}

func TestYearOpen(t *testing.T) {
	r := guitest.YearRig(t)
	y := r.App.Annual.Got.Peek()

	// 跟好幾個人說過話的一天，先挑；挑了就打開那段對話，按返回會回來
	day := -1
	for i, ts := range y.Talks {
		if len(ts) >= 3 {
			day = i
		}
	}
	(&yearView{a: r.App, Year: y}).a.Annual.Day.Set(&app.YearDay{At: (&yearView{Year: y}).day(day), Talks: y.Talks[day]})
	r.Win.Advance(300 * time.Millisecond)
	r.See("你在 ", y.Talks[day][0].Name)
	r.Shot("96-year-day")
	x := y.Talks[day][0]
	r.Click(fmt.Sprintf("%s，%d 則", x.Name, x.N))
	r.Wait("打開那段對話", func() bool {
		return r.App.Page.Peek() == "find" && r.Win.HasText("回到剛剛的地方") || r.Win.HasText(x.Start)
	})
	r.Shot("97-year-opened")
	r.Click("回到剛剛的地方")
	r.Year(2025)

	// 點日曆：年度回顧內容變多，小視窗要先把日曆捲進畫面
	cal := func() (ui.Rect, bool) {
		for _, a := range r.Win.AccessAll() {
			if guitest.SaysPart(a.Name, "2025 年的日曆") {
				return a.Bounds, true
			}
		}
		return ui.Rect{}, false
	}
	bottom := map[bool]float32{true: 600, false: 800}[os.Getenv("TONE_SMALL") != ""] - 20
	for range 30 {
		b, ok := cal()
		if !ok || (b.Y >= 60 && b.Y+b.H <= bottom) {
			break
		}
		dy := float32(120)
		if b.Y < 60 {
			dy = -60
		}
		r.Win.Scroll(ui.Point{X: 700, Y: 400}, 0, dy)
		r.Win.Advance(100 * time.Millisecond)
	}
	r.Win.Advance(800 * time.Millisecond)
	area, ok := ui.Rect{}, false
	for _, a := range r.Win.AccessAll() {
		if guitest.SaysPart(a.Name, "2025 年的日曆") {
			area, ok = a.Bounds, true
		}
	}
	if !ok {
		t.Fatal("找不到日曆")
	}
	one := -1
	for i, ts := range y.Talks {
		if len(ts) == 1 {
			one = i
		}
	}
	col, row := charts.YearMap{Year: 2025}.Cell(one)
	p := area.W / 53
	r.Win.MoveTo(ui.Point{X: area.X + (float32(col)+0.5)*p, Y: area.Y + (float32(row)+0.5)*p})
	r.Win.ClickAt(ui.Point{X: area.X + (float32(col)+0.5)*p, Y: area.Y + (float32(row)+0.5)*p})
	r.Wait("只有一個人就直接打開", func() bool { return r.App.Page.Peek() == "find" })

	// 點詞會去找你那一年說過的
	findWordRange(r.App, "超級巨", time.Date(2025, 1, 1, 0, 0, 0, 0, time.Local), time.Date(2025, 12, 31, 0, 0, 0, 0, time.Local), tone.ReviewScope{}, "", "")
	r.Win.Frame()
	r.Wait("找到那個詞", func() bool { return r.Win.HasText("超級巨") && r.App.Page.Peek() == "find" })
}

func TestYearPicture(t *testing.T) {
	r := guitest.YearRig(t)
	at := time.Now()
	img := yearImage(r.App, r.App.Annual.Got.Peek(), false, true, true)
	t.Logf("畫一張圖 %v，%v", time.Since(at), img.Rect)
	if img.Rect.Dx() != cards.YearW*2 || img.Rect.Dy() < 3000 || img.Rect.Dy() > 6200 {
		r.Errorf("圖的大小不對：%v", img.Rect)
	}
	picture(r, "98-year-print", false, true, true)
	picture(r, "98-year-print-light", true, true, false)
	r.Click("存成圖片")
	r.Wait("預覽", func() bool { return r.App.Annual.Shot.Peek() != nil })
	r.See("存成一張長圖", "名字換成了英文字母")
	r.Shot("99-year-save")
	was := r.App.Annual.Shot.Peek().Bmp.Peek()
	r.Click("露出別人和群組的名字")
	r.Wait("換一張", func() bool { return r.App.Annual.Shot.Peek().Bmp.Peek() != was })
	r.See("圖裡會有別人的名字")
	bmp2 := r.App.Annual.Shot.Peek().Bmp.Peek()
	r.Click("深色底")
	r.Wait("切換深色重畫", func() bool { return r.App.Annual.Shot.Peek().Bmp.Peek() != bmp2 })

	// 驗證存檔流程：回呼拿到預設檔名，實際寫出合法 PNG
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
	r.Wait("存檔完成", func() bool { return r.App.Annual.Shot.Peek() == nil && r.Win.HasText("已存到 ") })
	if !guitest.SaysPart(gotDefault, "我的 2025 聊天回顧.png") {
		t.Errorf("存檔預設檔名不對：%q", gotDefault)
	}
	f, err := os.Open(savedPath)
	if err != nil {
		t.Fatalf("找不到存好的圖：%v", err)
	}
	cfg, err := png.DecodeConfig(f)
	f.Close()
	if err != nil {
		t.Fatalf("PNG 解碼失敗：%v", err)
	}
	if cfg.Width != cards.YearW*2 || cfg.Height < 3000 || cfg.Height > 6200 {
		r.Errorf("存出來的圖尺寸不合理：%dx%d", cfg.Width, cfg.Height)
	}

	// 遮名字的圖，畫的時候一個名字都不能拿到
	v := &yearView{a: r.App, Year: r.App.Annual.Got.Peek(), print: cards.YearW - 72, mask: true, words: true}
	tt := guitest.NewTester(func() { ui.Column().Children(v.draw) }, cards.YearW, 3200)
	defer tt.Close()
	all := strings.Join(tt.Texts(), "｜")
	for _, a := range tt.AccessAll() {
		all += "｜" + a.Name
	}
	for _, p := range append(v.People, v.Rooms...) {
		if strings.Contains(all, p.Name) {
			t.Errorf("圖裡有名字 %s", p.Name)
		}
	}
	for _, want := range []string{"最常聊的是", "群組 A", "這一年最長的一次暢聊", "這一年在群組開話題", "這一年你還傳了", "這一年你才開始常說"} {
		if !guitest.SaysPart(all, want) {
			t.Errorf("長圖缺少「%s」：%s", want, all)
		}
	}
}

func TestYearCardPrivacyAndEmpty(t *testing.T) {
	r := guitest.YearRig(t)
	r.App.Edit(func(st *app.Saved) {
		st.Masks = []chat.Mask{{Word: "秘密基地", Label: "［某地］"}}
		st.SkipWords = map[string]bool{"不准說": true}
	})
	base := r.App.Annual.Got.Peek()
	y := *base
	y.Words = []tone.YearWord{
		{Word: "密碼", N: 90, Was: 0},
		{Word: "看醫生", N: 80, Was: 0},
		{Word: "秘密基地", N: 70, Was: 0},
		{Word: "不准說", N: 60, Was: 0},
		{Word: "找小滿", N: 50, Was: 0},
		{Word: "超級巨", N: 40, Was: 0},
	}
	y.Media.Stickers = []tone.Count{
		{Word: "密碼貼圖", N: 99},
		{Word: "林小滿日常", N: 88},
		{Word: "秘密基地貼圖", N: 77},
		{Word: "不准說", N: 66},
		{Word: "貓咪點頭", N: 55},
	}

	collect := func(yr *tone.Year, mask bool) string {
		v := &yearView{a: r.App, Year: yr, print: cards.YearW - 72, mask: mask, words: true}
		tt := guitest.NewTester(func() { ui.Column().Children(v.draw) }, cards.YearW, 3200)
		defer tt.Close()
		all := strings.Join(tt.Texts(), "｜")
		for _, a := range tt.AccessAll() {
			all += "｜" + a.Name
		}
		return all
	}

	masked := collect(&y, true)
	for _, want := range []string{"超級巨", "貓咪點頭"} {
		if !strings.Contains(masked, want) {
			t.Errorf("遮名長圖缺少「%s」：%s", want, masked)
		}
	}
	for _, forbid := range []string{"密碼", "看醫生", "秘密基地", "不准說", "找小滿", "林小滿", "阿哲", "花東自由行", "讀書會"} {
		if strings.Contains(masked, forbid) {
			t.Errorf("遮名長圖不該出現「%s」：%s", forbid, masked)
		}
	}

	// 只有一年的時段資料時，長圖應改畫單年 24 小時分布
	ySingle := y
	if len(y.Hours) >= 2 {
		ySingle.Hours = []tone.YearHours{y.Hours[len(y.Hours)-1]}
	}
	singleOut := collect(&ySingle, true)
	if !guitest.SaysPart(singleOut, "半夜才不會被切開") || guitest.SaysPart(singleOut, "星期幾傳訊息的比例") {
		t.Errorf("單年時段分布不對：%s", singleOut)
	}

	// 沒有資料的區塊要整塊不放
	yEmpty := y
	yEmpty.Media = tone.YearMedia{}
	yEmpty.People = nil
	for i := range yEmpty.Tops {
		yEmpty.Tops[i] = -1
	}
	yEmpty.Rooms = nil
	yEmpty.TopicOpens, yEmpty.TopicReplied = 0, 0
	yEmpty.Busy = -1
	yEmpty.Spree = nil
	yEmpty.Nights = nil
	yEmpty.Hours = nil
	yEmpty.Words = nil
	emptyOut := collect(&yEmpty, true)
	for _, forbid := range []string{"這一年你還傳了", "最常跟", "群組裡", "在群組開話題", "話最多的是", "最長的一次暢聊", "最晚的一次", "最常在", "才開始常說"} {
		if strings.Contains(emptyOut, forbid) {
			t.Errorf("沒資料的區塊不應出現「%s」：%s", forbid, emptyOut)
		}
	}
}

func TestPaceYear(t *testing.T) {
	r := guitest.YearRig(t)
	g := r.App.Annual.Got.Peek()
	if g.Spree == nil || g.Spree.N < tone.SpreeLeast {
		t.Fatalf("沒有暢聊：%+v", g.Spree)
	}
	title := "這一年最長的一次暢聊，聊了 " + say.SpreeLasted(&g.Spree.Spree)
	r.ScrollTo(title)
	r.See(title, "看那次的對話")
	r.Shot("pace-7-year")
	picture(r, "pace-8-year-picture", false, false, false)
	picture(r, "pace-9-year-dark", false, false, true)
	r.Click("看那次的對話")
	r.Wait("打開對話", func() bool { return r.App.Page.Peek() == "find" })
}
