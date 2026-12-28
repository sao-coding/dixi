package cards

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"dixi/gui/app"
	"dixi/gui/guitest"
	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"

	"github.com/egoist/mygo/ui"
)

func voicePicture(r *guitest.Rig, name string, st *app.Saved, dots []tone.Dot, extra tone.VoiceCard, dark bool) {
	d := os.Getenv("TONE_SHOTS")
	if d == "" {
		return
	}
	f, _ := os.Create(filepath.Join(d, name+".png"))
	png.Encode(f, voiceImage(r.App, st, dots, extra, dark))
	f.Close()
}

func TestVoiceCardDialog(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteYears(dir); err != nil {
		t.Fatal(err)
	}
	r := guitest.Start(t, dir)
	r.App.Analyze([]string{filepath.Join(dir, "facebook-years"), filepath.Join(dir, "instagram-years")}, nil)
	r.Idle()

	// 補進長訊息、emoji 與測試用口頭禪（含敏感詞、遮字詞、對象名字、排除詞）讓整張長圖每個段落都能檢驗
	r.App.Edit(func(st *app.Saved) {
		res := *st.Result
		res.Profile.Phrases = []tone.Phrase{
			{Word: "笑死", Me: 14.2, Others: 4.1},
			{Word: "密碼", Me: 9.0, Others: 1.0},
			{Word: "秘密基地", Me: 8.5, Others: 1.0},
			{Word: "找小滿", Me: 7.5, Others: 1.0},
			{Word: "不准說", Me: 6.5, Others: 1.0},
			{Word: "超扯", Me: 5.8, Others: 1.2},
		}
		res.Stats.Emoji = []tone.Count{{Word: "😂", N: 360}, {Word: "🤣", N: 120}}
		res.Stats.Long = tone.Long{Texts: 600, N: 42, Len: 58.5, Lines: 18, Items: 7}
		res.Writing.Found = 12
		res.Writing.Runs = 8
		st.Result = &res
		st.Masks = []chat.Mask{{Word: "秘密基地", Label: "［某地］"}}
		st.SkipWords = map[string]bool{"不准說": true}
	})

	r.App.Page.Set("tone")
	r.App.Tab.Set(0)
	r.Click("存成分享長圖")
	r.Wait("語氣長圖預覽", func() bool {
		k := r.App.Card.Peek()
		return k != nil && k.Bmp.Peek() != nil
	})
	r.See("存成一張長圖", "左邊就是完整的樣子", "深色底", "只有你自己的說話統計", "存到電腦", "取消")
	r.Shot("120-voice-preview")
	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}

	k := r.App.Card.Peek()
	voicePicture(r, "121-voice-long-light", k.St, k.Dots, k.Extra, false)
	voicePicture(r, "122-voice-long-dark", k.St, k.Dots, k.Extra, true)

	// 切換深色底應重畫預覽圖
	bmp1 := k.Bmp.Peek()
	r.Click("深色底")
	r.Wait("切換深色重畫", func() bool { return r.App.Card.Peek().Bmp.Peek() != bmp1 })

	// 注入存檔路徑，檢查存檔流程與預設檔名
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
	r.Wait("存檔完成", func() bool { return r.App.Card.Peek() == nil && r.Win.HasText("已存到 ") })
	if gotDefault != "我的語氣.png" {
		r.Errorf("預設檔名不對：%q", gotDefault)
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
	if cfg.Width != YearW*2 || cfg.Height < 1600 || cfg.Height > 6400 {
		t.Errorf("存出來的圖尺寸不合理：%dx%d", cfg.Width, cfg.Height)
	}
}

func TestVoiceCardContentAndPrivacy(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteYears(dir); err != nil {
		t.Fatal(err)
	}
	r := guitest.Start(t, dir)
	r.App.Analyze([]string{filepath.Join(dir, "facebook-years"), filepath.Join(dir, "instagram-years")}, nil)
	r.Idle()

	r.App.Edit(func(st *app.Saved) {
		res := *st.Result
		res.Profile.Phrases = []tone.Phrase{
			{Word: "笑死", Me: 14.2, Others: 4.1},
			{Word: "密碼", Me: 9.0, Others: 1.0},
			{Word: "看醫生", Me: 8.8, Others: 1.0},
			{Word: "秘密基地", Me: 8.5, Others: 1.0},
			{Word: "林小滿", Me: 8.0, Others: 1.0},
			{Word: "問小滿", Me: 7.5, Others: 1.0},
			{Word: "找阿哲", Me: 7.0, Others: 1.0},
			{Word: "不准說", Me: 6.5, Others: 1.0},
			{Word: "超扯", Me: 5.8, Others: 1.2},
		}
		res.Stats.Emoji = []tone.Count{{Word: "😂", N: 360}, {Word: "🤣", N: 120}}
		res.Stats.Long = tone.Long{Texts: 600, N: 42, Len: 58.5, Lines: 18, Items: 7}
		res.Writing.Found = 12
		res.Writing.Runs = 8
		st.Result = &res
		st.Masks = []chat.Mask{{Word: "秘密基地", Label: "［某地］"}}
		st.SkipWords = map[string]bool{"不准說": true}
	})

	st := r.App.State.Peek()
	dots := r.App.Dots.Peek()
	extra, err := r.App.Core.VoiceCard(st)
	if err != nil {
		t.Fatal(err)
	}
	if extra.Spree == nil {
		t.Fatal("WriteYears 應有最長一次暢聊")
	}

	collect := func(v *voiceView) string {
		tt := guitest.NewTester(func() { ui.Column().Children(v.draw) }, YearW, 3200)
		defer tt.Close()
		all := strings.Join(tt.Texts(), "｜")
		for _, a := range tt.AccessAll() {
			all += "｜" + a.Name
		}
		return all
	}

	got := collect(&voiceView{a: r.App, st: st, dots: dots, extra: extra, print: YearW - 72})
	for _, want := range []string{
		"你的語氣", "年", "一共說了", "平均字數", "多久回",
		"你的用字習慣", "口頭禪", "笑死", "超扯", "常用句尾", "常用 emoji",
		"所有人平均", "長訊息比例", "有換行分段", "有條列清單", "長訊息平均長度",
		"照片", "貼圖", "語音",
		"整體最常在", "占那年訊息", "時間刻度：0、6、12、18、24 時",
		"最長一次暢聊", "你傳了", "對方傳了",
	} {
		if !guitest.SaysPart(got, want) {
			r.Errorf("語氣長圖缺少「%s」：%s", want, got)
		}
	}
	for _, forbid := range []string{
		"林小滿", "小滿", "阿哲", "許乃文", "Amy Chen", "周杰森", "花東自由行", "讀書會",
		"密碼", "看醫生", "秘密基地", "不准說", "［某地］",
	} {
		if strings.Contains(got, forbid) {
			t.Errorf("語氣長圖不該出現「%s」：%s", forbid, got)
		}
	}

	// 沒有暢聊、沒有一對一朋友、且不到 2 年時段資料時，應退回單年 24 小時與最熱鬧的一天，不能出現 0 秒或所有人平均
	noSpreeSt := *st
	noSpreeRes := *st.Result
	noSpreeRes.Stats.Friends = 0
	noSpreeRes.Stats.WaitMe = 0
	noSpreeRes.Stats.YearHours = nil
	noSpreeRes.Stats.People = slices.Clone(noSpreeRes.Stats.People)
	noSpreeSt.Result = &noSpreeRes
	fallback := collect(&voiceView{a: r.App, st: &noSpreeSt, dots: dots, extra: tone.VoiceCard{}, print: YearW - 72})
	if !guitest.SaysPart(fallback, "最熱鬧的一天") {
		t.Errorf("沒有暢聊時應退回「最熱鬧的一天」：%s", fallback)
	}
	if !guitest.SaysPart(fallback, "清晨 5 點排到隔天凌晨 4 點") {
		t.Errorf("不到 2 年時應退回 24 小時分布：%s", fallback)
	}
	if strings.Contains(fallback, "0 秒") || strings.Contains(fallback, "所有人平均") {
		t.Errorf("沒有一對一對象時不該出現「0 秒」或「所有人平均」：%s", fallback)
	}
}
