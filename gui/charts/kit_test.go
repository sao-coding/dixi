package charts

import (
	"fmt"
	"image/png"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"dixi/gui/guitest"
	"dixi/gui/look"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 圖表也要跟著換，不能留著上一種語言的字。
func TestLangChart(t *testing.T) {
	line := fakeMonths(24)
	r := kitRig(t, 900, 500, func() { line.Draw() })
	for _, x := range []struct{ tag, want string }{{"en", "Messages per month"}, {"zh-Hans", "每个月几条消息"}, {guitest.HomeLang, "每個月幾則訊息"}} {
		if r.Win.SetLocale(x.tag); !r.Win.Tester.HasText(x.want) {
			t.Errorf("%s 沒有「%s」：%q", x.tag, x.want, r.Win.Texts())
		}
	}
}

func kitDay(y, m, d int) time.Time { return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.Local) }

// 虛構的一年：3 月中才開始有資料，12 月 24 日之後還沒到。
func fakeYear(mine bool) YearMap {
	r := rand.New(rand.NewSource(7))
	days := make([]int, 365)
	for i := range days {
		if r.Float64() > 0.24 {
			days[i] = int(math.Exp(r.NormFloat64()*1.1 + 2.6))
		}
	}
	days[200] = 1234
	return YearMap{Title: "7 月 20 日是你今年話最多的一天", Sub: "一格是一天，顏色越深，那天說得越多", Year: 2025, Days: days, From: kitDay(2025, 3, 12), To: kitDay(2025, 12, 10), today: kitDay(2025, 12, 24), Mine: mine}
}

func fakeMonths(n int) MonthLine {
	r := rand.New(rand.NewSource(3))
	c := MonthLine{Title: "你們聊了 9 年，2021 年聊得最兇", Sub: "滑過去看那個月，點一下看當時的對話", Other: "對方", From: kitDay(2017, 4, 1)}
	for i := range n {
		v := 380 + 300*math.Sin(float64(i)/7) + 180*r.NormFloat64()
		if i > 60 && i < 68 {
			v = 0
		}
		if i == 52 {
			v = 2341
		}
		a := int(max(v, 0) * (0.35 + 0.25*r.Float64()))
		c.Mine, c.Others = append(c.Mine, a), append(c.Others, int(max(v, 0))-a)
	}
	return c
}

func fakeFlags() []MonthFlag {
	return []MonthFlag{
		{At: kitDay(2017, 4, 9), Name: "第一則", Text: "2017/4/9，你先開口"},
		{At: kitDay(2021, 8, 1), Name: "最熱鬧的月份", Text: "2021 年 8 月，2,341 則"},
		{At: kitDay(2022, 5, 3), To: kitDay(2022, 11, 27), Name: "最長一次沉默 208 天", Text: "最後是對方先開口"},
		{At: kitDay(2021, 12, 24), Name: "最長一次聊天", Text: "2021/12/24，聊了 7 小時"},
	}
}

func fakeTop() TopList {
	c := TopList{Title: "群組裡的話，有三成是阿明說的", Sub: "只算你匯出的這段時間", What: "一共幾則訊息", Unit: " 則"}
	for i, n := range []string{"阿明", "小美", "超級無敵霹靂長的暱稱而且後面還有一大串 emoji 🎉🎉", "Christopher Montgomery-Wellington III", "阿德", "豆漿", "老王", "小雨", "Ken", "我自己", "潛水艇", "路人"} {
		c.Rows = append(c.Rows, TopRow{ID: fmt.Sprint("p", i), Name: n, V: []float64{10342, 6120, 3999, 2450, 1210, 800, 431, 260, 95, 41, 12, 3}[i], Mine: n == "我自己"})
	}
	return c
}

func fakeReplies() ReplyList {
	p := func(id, name string) TopRow { return TopRow{ID: id, Name: name} }
	i := TopRow{ID: "me", Name: "我自己", Mine: true}
	a, b, l := p("p0", "阿明"), p("p1", "小美"), p("p2", "超級無敵霹靂長的暱稱而且後面還有一大串")
	return ReplyList{Title: "你最常接小美的話，小美最常接阿明的", Rows: []ReplyRow{
		{a, b, 312, 743, 0}, {b, a, 401, 690, 0}, {i, b, 96, 210, 0}, {l, i, 44, 160, 0}, {p("p4", "阿德"), a, 80, 120, 0},
		{p("p5", "豆漿"), l, 9, 60, 0}, {p("p6", "老王"), a, 1, 30, 0}, {p("p7", "小雨"), b, 2, 9, 0}, {p("p8", "潛水艇"), b, 0, 0, 0}}}
}

func kitView(w float32, draw ...func()) func() {
	return func() {
		ui.Current().SetThemes(look.Themes())
		ui.Box().Style(look.Fill, s.Padding(24, 32), s.Background(s.Palette.Background)).Children(func() {
			ui.Column().Style(s.Width(w), s.Gap(34)).Children(func() {
				for _, f := range draw {
					ui.Column().Children(f)
				}
			})
		})
	}
}

func kitRig(t *testing.T, w, h float32, draw ...func()) *guitest.Rig {
	tt := guitest.NewTester(kitView(w-64, draw...), w, h)
	t.Cleanup(tt.Close)
	return &guitest.Rig{T: t, Win: tt, App: nil}
}

func TestKitShades(t *testing.T) {
	for _, c := range []struct {
		days []int
		want []int
	}{{nil, nil}, {[]int{0, -1, 1}, []int{1}}, {[]int{1, 1, 2, 2, 3, 9}, []int{1, 2, 3}}} {
		if got := Shades(c.days); !slices.Equal(got, c.want) {
			t.Errorf("%v 分成 %v，要 %v", c.days, got, c.want)
		}
	}
	if s := Shades([]int{4000, 9000, 20000}); s[0] != 1 || !slices.IsSorted(s) {
		t.Errorf("每階要越來越大：%v", s)
	}
	for _, steps := range [][]int{{1}, {1, 5}, {1, 5, 20}, {1, 5, 20, 80}} {
		last := 0
		for _, n := range steps {
			if k := Shade(steps, n); k <= last || k > 4 {
				t.Errorf("%v 的 %d 則是第 %d 階", steps, n, k)
			} else {
				last = k
			}
		}
		if Shade(steps, 0) != 0 || last != 4 {
			t.Errorf("%v 的頭尾不對", steps)
		}
	}
}

// 每一年、每一天都要剛好在一格上。
func TestKitCells(t *testing.T) {
	for y := 1998; y < 2032; y++ {
		c := YearMap{Year: y}
		if want := time.Date(y, 12, 31, 0, 0, 0, 0, time.UTC).YearDay(); c.len() != want {
			t.Fatalf("%d 年有 %d 天，不是 %d", y, want, c.len())
		}
		for i := range c.len() {
			col, row := c.Cell(i)
			if c.at(col, row) != i || (row+1)%7 != int(c.day(i).Weekday()) || col > 53 {
				t.Fatalf("%d 年第 %d 天在第 %d 欄第 %d 列", y, i, col, row)
			}
		}
	}
	c := fakeYear(true)
	for d, want := range map[time.Time]int{kitDay(2025, 3, 11): NoData, kitDay(2025, 12, 10): c.Days[343], kitDay(2025, 12, 11): NoData, kitDay(2025, 12, 24): NoData, kitDay(2025, 12, 25): NotYet} {
		if got := c.count(d.YearDay() - 1); got != want {
			t.Errorf("%s 是 %d，要 %d", d.Format("1/2"), got, want)
		}
	}
}

func TestKitFlags(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for range 300 {
		n, full := 1+r.Intn(7), float32(420+r.Intn(600))
		x, w := make([]float32, n), make([]float32, n)
		for i := range x {
			x[i], w[i] = r.Float32()*full, 60+r.Float32()*180
		}
		if r.Intn(3) == 0 && n > 1 {
			x[1] = x[0] // 兩支插在同一個月
		}
		got, lanes := plantFlags(x, w, full)
		for i, a := range got {
			if a.left < 0 || a.left+w[i] > full+0.01 || a.lane >= lanes {
				t.Fatalf("跑出圖外：%v %v", a, full)
			}
			for j, b := range got[:i] {
				if a.lane == b.lane && a.left < b.left+w[j] && b.left < a.left+w[i] {
					t.Fatalf("字疊在一起：%v %v", a, b)
				}
			}
		}
	}
}

func TestChartKit(t *testing.T) {
	W, H := float32(1200), float32(800)
	if os.Getenv("TONE_SMALL") != "" {
		W, H = 960, 600
	}
	W -= 268 // 扣掉左邊的列表
	var day, month time.Time
	cal := fakeYear(true)
	cal.Pick = func(d time.Time) { day = d }
	all := fakeYear(false)
	all.Title, all.Sub = "這個群組每天都很熱鬧", "大家一共說了幾則"
	all.Year, all.From, all.To, all.today = 2024, kitDay(2024, 1, 1), kitDay(2024, 12, 31), kitDay(2025, 12, 24)
	all.Days = append(all.Days, 9)

	r := kitRig(t, W, H, cal.Draw, all.Draw)
	img := r.Win.Image()
	r.Win.Advance(1500 * time.Millisecond)
	if r.Win.Animating() {
		t.Error("日曆的動畫停不下來")
	}
	if kitSame(img.Pix, r.Win.Image().Pix) {
		t.Error("日曆沒有進場動畫")
	}
	r.See("沒有", "還沒到", "0 則", "則以上", "2025 年的日曆")
	r.Shot("60-calendar")
	var grid ui.AccessInfo
	for _, a := range r.Win.AccessAll() {
		if guitest.SaysPart(a.Name, "2025 年的日曆") {
			grid = a
		}
	}
	col, row := cal.Cell(200)
	p := grid.Bounds.W / 53
	spot := ui.Point{X: grid.Bounds.X + (float32(col)+0.5)*p, Y: grid.Bounds.Y + (float32(row)+0.5)*p}
	r.Win.MoveTo(spot)
	r.See("2025/7/20（日）", "你說了 1,234 則")
	r.Shot("61-calendar-tip")
	r.Win.ClickAt(spot)
	if !day.Equal(kitDay(2025, 7, 20)) {
		t.Errorf("點到的是 %v", day)
	}
	r.Win.Key(0, ui.KeyDown)
	r.See("2025/7/21")
	r.Win.Key(0, ui.KeyRight)
	r.See("2025/7/28")
	r.Win.Key(0, ui.KeyEnd)
	r.See("2025/12/31", "還沒到")
	day = time.Time{}
	if r.Win.Key(0, ui.KeyEnter); !day.IsZero() {
		t.Error("還沒到的日子不能點")
	}
	r.Win.Key(0, ui.KeyHome)
	r.See("匯出檔沒有這一天")

	line := fakeMonths(105)
	line.Flags, line.Pick = fakeFlags(), func(d time.Time) { month = d }
	short := fakeMonths(7)
	short.Title, short.Others, short.Height = "這半年你越說越多", nil, 120
	r = kitRig(t, W, H, line.Draw, short.Draw)
	img = r.Win.Image()
	r.Win.Advance(1500 * time.Millisecond)
	if r.Win.Animating() || kitSame(img.Pix, r.Win.Image().Pix) {
		t.Error("時間軸的動畫不對")
	}
	r.See("每個月幾則訊息", "2,000 則", "2021", "第一則", "最後是對方先開口")
	r.Shot("62-months")
	area, ok := ui.Rect{}, false
	for _, a := range r.Win.AccessAll() {
		if guitest.SaysPart(a.Name, "每個月幾則訊息，") && !ok {
			area, ok = a.Bounds, true
		}
	}
	if !ok {
		t.Fatal("找不到時間軸")
	}
	spot = ui.Point{X: area.X + area.W*30.5/105, Y: area.Y + area.H - 20}
	r.Win.MoveTo(spot)
	head, text := line.tell(30)
	r.See(head, text)
	r.Shot("63-months-tip")
	if r.Win.ClickAt(spot); !month.Equal(kitDay(2019, 10, 1)) {
		t.Errorf("點到的是 %v", month)
	}
	r.Win.Key(0, ui.KeyRight)
	head, _ = line.tell(31)
	r.See(head)
	r.Click("最長一次聊天，2021/12/24，聊了 7 小時")
	if !month.Equal(kitDay(2021, 12, 24)) {
		t.Errorf("旗子點到的是 %v", month)
	}

	who := ""
	top := fakeTop()
	top.Pick = func(id string) { who = id }
	r = kitRig(t, W, H, top.Draw)
	r.Win.Advance(1500 * time.Millisecond)
	r.See("10,342 則", "第 10 名，你，41 則", "看全部 12 個人")
	if r.Win.HasText("路人") {
		t.Error("後面的要先收起來")
	}
	r.Shot("64-top")
	r.Click("看全部 12 個人")
	r.See("路人", "3 則", "收起來")
	r.Shot("65-top-all")
	if r.Click("第 2 名，小美，6,120 則"); who != "p1" {
		t.Errorf("點到的是 %q", who)
	}

	dive := TopList{Title: "潛水艇已經 412 天沒說話", What: "多久沒說話了", Unit: " 天"}
	for i, n := range []string{"潛水艇", "路人", "阿德", "我自己"} {
		dive.Rows = append(dive.Rows, TopRow{ID: fmt.Sprint(i), Name: n, V: []float64{412, 88, 3, 0}[i], Note: "上次說話 " + kitDay(2025, 12, 24).AddDate(0, 0, -[]int{412, 88, 3, 0}[i]).Format("2006/1/2"), Mine: i == 3})
	}
	r = kitRig(t, W, H, fakeReplies().Draw)
	r.Win.Advance(1500 * time.Millisecond)
	r.See("最常接", "你最常接小美的話，每 100 次有 46 次，一共 96 次")
	r.Shot("66-replies")
	r = kitRig(t, W, H, dive.Draw, YearMap{Title: "這一年還沒有資料", Year: 2023}.Draw, MonthLine{Title: "沒有訊息"}.Draw)
	r.Win.Advance(1500 * time.Millisecond)
	r.See("412 天", "上次說話 2024/11/7", "還沒有訊息可以畫")
	r.Shot("67-few")
	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}
}

func kitSame(a, b []uint8) bool { return slices.Equal(a, b) }

// 每一張都能畫進分享的圖片，而且一開始就是完整的。
func TestKitPrint(t *testing.T) {
	_, dark := look.Themes()
	const w, h = 540, 1240
	cal, line, top, rep := fakeYear(true), fakeMonths(105), fakeTop(), fakeReplies()
	line.Flags, line.Height = fakeFlags()[:3], 120
	top.Top, rep.Top = 4, 3
	cal.Print, line.print, top.Print, rep.Print = w-64, w-64, w-64, w-64
	img := ui.Render(func() {
		ui.Themed(dark).Style(s.Width(w), s.Height(h), s.Padding(32), s.Gap(30)).Children(func() {
			for _, f := range []func(){cal.Draw, line.Draw, top.Draw, rep.Draw} {
				ui.Column().Children(f)
			}
		})
	}, w, h, 2)
	n := 0
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i] > 170 && img.Pix[i+2] < 110 {
			n++
		}
	}
	if n < 20000 {
		t.Errorf("圖片裡的橘色只有 %d 點，圖沒有畫完整", n)
	}
	if d := os.Getenv("TONE_SHOTS"); d != "" {
		f, _ := os.Create(filepath.Join(d, "68-print.png"))
		png.Encode(f, img)
		f.Close()
	}
}
