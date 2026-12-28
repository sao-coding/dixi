package cards

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/gui/app"
	"dixi/gui/guitest"
	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"

	"github.com/egoist/mygo/ui"
)

func pairPicture(r *guitest.Rig, name string, p *tone.Person, j *tone.Journey, extra tone.PairCard, mask, years, dark bool) {
	d := os.Getenv("TONE_SHOTS")
	if d == "" {
		return
	}
	f, _ := os.Create(filepath.Join(d, name+".png"))
	png.Encode(f, pairImage(r.App, p, j, extra, mask, years, dark))
	f.Close()
}

func TestPairCardDialog(t *testing.T) {
	r, dir, _ := guitest.Ready(t)
	if err := tonetest.WriteJourney(dir); err != nil {
		t.Fatal(err)
	}
	r.App.Analyze([]string{filepath.Join(dir, "facebook-journey"), filepath.Join(dir, "instagram-journey")}, nil)
	r.Idle()
	ids := []string{r.Folk("沈一帆").ID, r.Folk("一帆風順").ID}
	r.App.Recount(func() error { _, err := r.App.Core.Merge(ids[0], ids[1]); return err })
	r.Idle()

	// 補進詞彙（含一個敏感詞、一個遮字詞、一個含對方名字的詞、一個排除詞），檢查產出時會過濾乾淨
	r.App.Edit(func(st *app.Saved) {
		res := *st.Result
		ps := slices.Clone(res.Stats.People)
		for i := range ps {
			if ps[i].Name == "沈一帆" {
				ps[i].Wait, ps[i].Mate.TheirWait = 95, 210
				ps[i].Mate.Ours = []string{"登山社", "密碼", "秘密基地"}
				ps[i].Mate.Mine = []string{"笑爛", "問一帆", "看醫生", "超扯"}
				ps[i].Mate.Theirs = []string{"晚點傳", "不准說", "沈一帆在嗎"}
			}
		}
		res.Stats.People = ps
		st.Result = &res
		st.Masks = []chat.Mask{{Word: "秘密基地", Label: "［某地］"}}
		st.SkipWords = map[string]bool{"不准說": true}
	})

	// 群組頁會開群組長圖（不是一對一的 PairShot）
	r.App.Page.Set("tone")
	r.App.Tab.Set(4)
	r.Win.Advance(300 * time.Millisecond)
	r.App.OpenMate(r.Person("宵夜團").ID)
	r.Wait("翻好群組", func() bool { return r.Win.HasText("夜貓子最常熬夜") && r.Win.HasText("存成分享長圖") })
	r.Click("存成分享長圖")
	r.Wait("群組長圖預覽", func() bool { return r.App.RoomShot.Peek() != nil && r.App.RoomShot.Peek().Bmp.Peek() != nil })
	if r.App.PairShot.Peek() != nil {
		t.Error("群組不該開成一對一的 pairShot")
	}
	r.Click("取消")
	r.Click("關閉")

	// 打開一對一對象頁，點「存成分享長圖」（預設顯示真名、不加每年熱度圖）
	p := r.Person("沈一帆")
	r.App.OpenMate(p.ID)
	r.Wait("翻好歷程", func() bool { return r.Win.HasText("第一則") && r.Win.HasText("存成分享長圖") })
	r.Shot("110-pair-entry")
	r.Click("存成分享長圖")
	r.Wait("長圖預覽", func() bool { return r.App.PairShot.Peek() != nil && r.App.PairShot.Peek().Bmp.Peek() != nil })
	r.See("存成一張長圖", "圖裡會有對方的名字", "遮掉名字", "加上每年的熱度圖", "深色底", "存到電腦")
	r.Shot("111-pair-preview")
	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}

	k := r.App.PairShot.Peek()
	pairPicture(r, "112-pair-long-light", k.Person, k.Journey, k.Extra, false, false, false)
	pairPicture(r, "113-pair-long-dark", k.Person, k.Journey, k.Extra, false, false, true)
	pairPicture(r, "114-pair-long-years-light", k.Person, k.Journey, k.Extra, false, true, false)
	pairPicture(r, "114b-pair-long-masked-years-dark", k.Person, k.Journey, k.Extra, true, true, true)

	// 切換加上每年的熱度圖、深色底、遮掉名字都會立刻重畫一張
	bmp1 := k.Bmp.Peek()
	r.Click("加上每年的熱度圖")
	r.Wait("切換每年熱度圖重畫", func() bool { return r.App.PairShot.Peek().Bmp.Peek() != bmp1 })

	bmp2 := k.Bmp.Peek()
	r.Click("深色底")
	r.Wait("切換深色重畫", func() bool { return r.App.PairShot.Peek().Bmp.Peek() != bmp2 })

	// 預設顯示真名時，存檔預設檔名含對方名字
	oldPick := PickPairSave
	t.Cleanup(func() { PickPairSave = oldPick })
	outDir := t.TempDir()
	var gotDefault, savedPath string
	PickPairSave = func(name string) (string, error) {
		gotDefault = name
		savedPath = filepath.Join(outDir, name)
		return savedPath, nil
	}
	r.Click("存到電腦")
	r.Wait("存檔完成", func() bool { return r.App.PairShot.Peek() == nil && r.Win.HasText("已存到 ") })
	if !guitest.SaysPart(gotDefault, "沈一帆") {
		t.Errorf("預設顯示真名時檔名應含對方名字：%q", gotDefault)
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
	if cfg.Width != YearW*2 || cfg.Height < 1200 || cfg.Height > MaxLongCardHeight {
		t.Errorf("存出來的圖尺寸不合理：%dx%d", cfg.Width, cfg.Height)
	}

	// 勾選「遮掉名字」後，圖裡換成英文字母且檔名不能帶出對方真名
	r.Click("存成分享長圖")
	r.Wait("再打開預覽", func() bool { return r.App.PairShot.Peek() != nil })
	bmp3 := r.App.PairShot.Peek().Bmp.Peek()
	r.Click("遮掉名字")
	r.Wait("切換遮名重畫", func() bool { return r.App.PairShot.Peek().Bmp.Peek() != bmp3 })
	r.See("名字換成了英文字母")
	r.Click("存到電腦")
	r.Wait("遮名存檔完成", func() bool { return r.App.PairShot.Peek() == nil })
	if strings.Contains(gotDefault, "沈一帆") || !guitest.SaysPart(gotDefault, "某人") {
		t.Errorf("遮名時檔名不該帶真名：%q", gotDefault)
	}
	r.Click("關閉")
}

func TestPairCardContentAndPrivacy(t *testing.T) {
	r, dir, _ := guitest.Ready(t)
	if err := tonetest.WriteJourney(dir); err != nil {
		t.Fatal(err)
	}
	r.App.Analyze([]string{filepath.Join(dir, "facebook-journey"), filepath.Join(dir, "instagram-journey")}, nil)
	r.Idle()
	ids := []string{r.Folk("沈一帆").ID, r.Folk("一帆風順").ID}
	r.App.Recount(func() error { _, err := r.App.Core.Merge(ids[0], ids[1]); return err })
	r.Idle()

	r.App.Edit(func(st *app.Saved) {
		res := *st.Result
		ps := slices.Clone(res.Stats.People)
		for i := range ps {
			if ps[i].Name == "沈一帆" {
				ps[i].Wait, ps[i].Mate.TheirWait = 95, 210
				ps[i].Mate.Ours = []string{"登山社", "密碼", "秘密基地"}
				ps[i].Mate.Mine = []string{"笑爛", "問一帆", "看醫生", "超扯"}
				ps[i].Mate.Theirs = []string{"晚點傳", "不准說", "沈一帆在嗎"}
			}
		}
		res.Stats.People = ps
		st.Result = &res
		st.Masks = []chat.Mask{{Word: "秘密基地", Label: "［某地］"}}
		st.SkipWords = map[string]bool{"不准說": true}
	})

	var p *tone.Person
	for i := range r.App.State.Peek().Result.Stats.People {
		x := &r.App.State.Peek().Result.Stats.People[i]
		if x.Name == "沈一帆" {
			p = x
		}
	}
	j, err := r.App.Core.Journey("", p.ID)
	if err != nil || j == nil {
		t.Fatal(err)
	}
	extra, err := r.App.Core.PairCard("", p.ID)
	if err != nil {
		t.Fatal(err)
	}

	collect := func(mask, years bool) string {
		v := &pairView{a: r.App, person: p, journey: j, extra: extra, print: YearW - 72, mask: mask, years: years}
		tt := guitest.NewTester(func() { ui.Column().Children(v.draw) }, YearW, 2600)
		defer tt.Close()
		all := strings.Join(tt.Texts(), "｜")
		for _, a := range tt.AccessAll() {
			all += "｜" + a.Name
		}
		return all
	}

	// 預設顯示真名，且不放每年一列的熱度圖
	named := collect(false, false)
	for _, want := range []string{"你和 沈一帆", "所有年份合計", "占各自訊息的 %", "時間刻度：0、6、12、18、24 時"} {
		if !guitest.SaysPart(named, want) {
			t.Errorf("預設真名長圖缺少「%s」：%s", want, named)
		}
	}
	if strings.Contains(named, "主圖占那年：") {
		t.Errorf("預設未勾每年熱度圖不該出現每年圖例：%s", named)
	}
	for _, forbid := range []string{"密碼", "看醫生", "秘密基地", "不准說"} {
		if strings.Contains(named, forbid) {
			t.Errorf("即使顯示真名，敏感或遮字詞「%s」也不該出現：%s", forbid, named)
		}
	}

	// 勾「遮掉名字」與「加上每年的熱度圖」
	maskedYears := collect(true, true)
	for _, want := range []string{"你和 A", "你們聊了", "年聊最多", "最常在", "主圖占那年：", "你（跨年", "時間刻度：0、6、12、18、24 時", "最長一次暢聊", "誰先開口", "平均回覆速度", "各自最常講的詞", "登山社", "笑爛", "超扯", "晚點傳"} {
		if !guitest.SaysPart(maskedYears, want) {
			t.Errorf("遮名＋每年熱度圖長圖缺少「%s」：%s", want, maskedYears)
		}
	}
	for _, forbid := range []string{"沈一帆", "一帆", "密碼", "看醫生", "秘密基地", "不准說", "嗨，我是登山社坐你旁邊的那個", "欸好久不見，最近還好嗎"} {
		if strings.Contains(maskedYears, forbid) {
			t.Errorf("遮名長圖不該出現「%s」：%s", forbid, maskedYears)
		}
	}

	// 沒有暢聊時要退回「最熱鬧的一天」，不會空白或報錯
	jNoSpree := *j
	jNoSpree.Spree = nil
	vFallback := &pairView{a: r.App, person: p, journey: &jNoSpree, extra: extra, print: YearW - 72, mask: true}
	tt := guitest.NewTester(func() { ui.Column().Children(vFallback.draw) }, YearW, 2600)
	defer tt.Close()
	if !tt.HasText("最熱鬧的一天") {
		t.Errorf("沒有暢聊時應改放「最熱鬧的一天」：%q", tt.Texts())
	}

	// 任一方訊息太少（<30 則）時不放該方條並寫清楚；總數少於 50 則時整區不放
	fewMine := extra
	fewMine.MineHours = [24]int{}
	fewMine.MineHours[21] = 15
	vFewMine := &pairView{a: r.App, person: p, journey: j, extra: fewMine, print: YearW - 72, mask: false}
	ttFewMine := guitest.NewTester(func() { ui.Column().Children(vFewMine.draw) }, YearW, 2600)
	defer ttFewMine.Close()
	if !ttFewMine.HasText("你在這裡只傳了 15 則（不到 30 則），所以不放你的時段條") {
		t.Errorf("自己訊息不到 30 則應寫明不放：%q", ttFewMine.Texts())
	}

	fewExtra := tone.PairCard{BestDay: extra.BestDay, BestDayN: 10, BestDayMe: 5}
	fewExtra.MineHours[20] = 20
	fewExtra.TheirHours[20] = 20
	vFew := &pairView{a: r.App, person: p, journey: j, extra: fewExtra, print: YearW - 72, mask: true}
	ttFew := guitest.NewTester(func() { ui.Column().Children(vFew.draw) }, YearW, 2600)
	defer ttFew.Close()
	if ttFew.HasText("24 時") {
		t.Errorf("少於 50 則時不該放時段區：%q", ttFew.Texts())
	}

	// 多年份（15 年）全部選項全開也不能超過 6200px 高度上限
	tallExtra := extra
	tallExtra.YearHours = nil
	for y := 2011; y <= 2025; y++ {
		var hrs [24]int
		var wk [7]int
		hrs[20], hrs[21] = 60, 40
		for d := range 7 {
			wk[d] = 15
		}
		tallExtra.YearHours = append(tallExtra.YearHours, tone.YearHours{Year: y, N: 105, Hours: hrs, Week: wk})
	}
	tallImg := pairImage(r.App, p, j, tallExtra, false, true, false)
	if tallImg.Rect.Dy() > MaxLongCardHeight {
		t.Errorf("15 年雙人長圖高度超過 %dpx：%d", MaxLongCardHeight, tallImg.Rect.Dy())
	}
}
