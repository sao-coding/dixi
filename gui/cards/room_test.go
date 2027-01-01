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
	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"

	"github.com/egoist/mygo/ui"
)

func roomPicture(r *guitest.Rig, name string, p *tone.Person, rc tone.RoomCard, mask, members, years, all, dark bool) {
	d := os.Getenv("TONE_SHOTS")
	if d == "" {
		return
	}
	f, _ := os.Create(filepath.Join(d, name+".png"))
	k := &app.RoomShot{Person: p, Card: rc}
	if cur := r.App.RoomShot.Peek(); cur != nil {
		k.Ranks, k.Usual = cur.Ranks, cur.Usual
	}
	png.Encode(f, roomImage(r.App, k, mask, members, years, all, dark))
	f.Close()
}

func TestGroupCardDialog(t *testing.T) {
	r, dir, _ := guitest.Ready(t)
	if err := tonetest.WriteGroups(dir); err != nil {
		t.Fatal(err)
	}
	if err := guitest.WriteTopicsGroup(dir); err != nil {
		t.Fatal(err)
	}
	r.App.Analyze([]string{filepath.Join(dir, "instagram-groups"), filepath.Join(dir, "instagram-topics")}, nil)
	r.Idle()

	// 補進詞彙（含敏感詞、遮字詞、群組名、成員名、排除詞），檢查產出時會過濾乾淨
	r.App.Edit(func(st *app.Saved) {
		res := *st.Result
		ps := slices.Clone(res.Stats.People)
		for i := range ps {
			if ps[i].Name == "美食電影群" {
				ps[i].Mate.Ours = []string{"牛肉麵", "密碼", "秘密基地", "去美食電影群"}
				ps[i].Mate.Mine = []string{"八點操場", "問阿文", "看醫生", "超讚"}
				ps[i].Mate.Theirs = []string{"看哪部", "不准說", "小晴說"}
			}
		}
		res.Stats.People = ps
		st.Result = &res
		st.Masks = []chat.Mask{{Word: "秘密基地", Label: "［某地］"}}
		st.SkipWords = map[string]bool{"不准說": true}
	})

	r.App.Page.Set("tone")
	r.App.Tab.Set(4)
	r.Win.Advance(300 * time.Millisecond)
	r.App.OpenMate(r.Person("美食電影群").ID)
	r.Wait("翻好群組", func() bool { return r.Win.HasText("開話題次數") && r.Win.HasText("存成分享長圖") })
	r.Shot("140-group-entry")

	r.Click("存成分享長圖")
	r.Wait("群組長圖預覽", func() bool { return r.App.RoomShot.Peek() != nil && r.App.RoomShot.Peek().Bmp.Peek() != nil })
	r.See("存成一張長圖", "圖裡會有群組和成員的名字", "遮掉名字", "加上成員各自的時段", "深色底", "存到電腦")
	r.Shot("141-group-preview")
	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}

	k := r.App.RoomShot.Peek()
	roomPicture(r, "142-group-long-light", k.Person, k.Card, false, true, false, false, false)
	roomPicture(r, "143-group-long-dark", k.Person, k.Card, false, true, false, false, true)
	roomPicture(r, "144-group-long-masked", k.Person, k.Card, true, true, false, false, false)

	bmp1 := k.Bmp.Peek()
	r.Click("加上成員各自的時段")
	r.Wait("切換成員時段重畫", func() bool { return r.App.RoomShot.Peek().Bmp.Peek() != bmp1 })

	bmp2 := k.Bmp.Peek()
	r.Click("深色底")
	r.Wait("切換深色重畫", func() bool { return r.App.RoomShot.Peek().Bmp.Peek() != bmp2 })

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
	r.Wait("存檔完成", func() bool { return r.App.RoomShot.Peek() == nil && r.Win.HasText("已存到 ") })
	if !guitest.SaysPart(gotDefault, "美食電影群") {
		t.Errorf("預設顯示真名時檔名應含群組名字：%q", gotDefault)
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
	if cfg.Width != YearW*2 || cfg.Height < 1200 || cfg.Height > maxTall*2 {
		t.Errorf("存出來的圖尺寸不合理：%dx%d", cfg.Width, cfg.Height)
	}

	r.Click("存成分享長圖")
	r.Wait("再打開預覽", func() bool { return r.App.RoomShot.Peek() != nil })
	bmp3 := r.App.RoomShot.Peek().Bmp.Peek()
	r.Click("遮掉名字")
	r.Wait("切換遮名重畫", func() bool { return r.App.RoomShot.Peek().Bmp.Peek() != bmp3 })
	r.See("群組和成員名字換成了代號")
	r.Click("存到電腦")
	r.Wait("遮名存檔完成", func() bool { return r.App.RoomShot.Peek() == nil })
	if strings.Contains(gotDefault, "美食電影群") || !guitest.SaysPart(gotDefault, "某個群組") {
		t.Errorf("遮名時檔名不該帶真名：%q", gotDefault)
	}
	r.Click("關閉")
}

func TestServerCardDialog(t *testing.T) {
	r := guitest.ServersReady(t)
	r.App.Edit(func(st *app.Saved) {
		res := *st.Result
		ps := slices.Clone(res.Stats.People)
		for i := range ps {
			if ps[i].Name == "週末桌遊團" {
				ps[i].Mate.Ours = []string{"揪團", "密碼", "秘密基地", "在約團見"}
				ps[i].Mate.Mine = []string{"卡坦", "問桌長", "看醫生", "收到了"}
				ps[i].Mate.Theirs = []string{"這週", "不准說", "小樹說"}
			}
		}
		res.Stats.People = ps
		st.Result = &res
		st.Masks = []chat.Mask{{Word: "秘密基地", Label: "［某地］"}}
		st.SkipWords = map[string]bool{"不准說": true}
	})

	p := r.Person("週末桌遊團")
	r.App.OpenServer(p.ID, "")
	r.Spot()
	r.Wait("伺服器頁按鈕", func() bool { return r.Win.HasText("存成分享長圖") })
	r.Shot("145-server-entry")

	r.Click("存成分享長圖")
	r.Wait("伺服器長圖預覽", func() bool { return r.App.RoomShot.Peek() != nil && r.App.RoomShot.Peek().Bmp.Peek() != nil })
	r.See("存成一張長圖", "圖裡會有伺服器、頻道和成員的名字", "遮掉名字", "加上成員各自的時段", "加上每年的熱度圖", "深色底", "存到電腦")
	r.Shot("146-server-preview")
	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}

	k := r.App.RoomShot.Peek()
	roomPicture(r, "147-server-long-light", k.Person, k.Card, false, true, false, false, false)
	roomPicture(r, "148-server-long-dark", k.Person, k.Card, false, true, false, false, true)
	roomPicture(r, "149-server-long-years-light", k.Person, k.Card, false, true, true, false, false)
	roomPicture(r, "149b-server-long-masked-years-dark", k.Person, k.Card, true, true, true, false, true)
	roomPicture(r, "149c-server-long-all-light", k.Person, k.Card, false, true, false, true, false)
	roomPicture(r, "149d-server-long-all-masked", k.Person, k.Card, true, true, false, true, false)

	bmp1 := k.Bmp.Peek()
	r.Click("加上每年的熱度圖")
	r.Wait("切換每年熱度圖重畫", func() bool { return r.App.RoomShot.Peek().Bmp.Peek() != bmp1 })

	bmp2 := k.Bmp.Peek()
	r.Click("加上成員各自的時段")
	r.Wait("切換成員時段重畫", func() bool { return r.App.RoomShot.Peek().Bmp.Peek() != bmp2 })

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
	r.Wait("存檔完成", func() bool { return r.App.RoomShot.Peek() == nil && r.Win.HasText("已存到 ") })
	if !guitest.SaysPart(gotDefault, "週末桌遊團") {
		t.Errorf("預設顯示真名時檔名應含伺服器名字：%q", gotDefault)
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
	if cfg.Width != YearW*2 || cfg.Height < 1200 || cfg.Height > maxTall*2 {
		t.Errorf("存出來的圖尺寸不合理：%dx%d", cfg.Width, cfg.Height)
	}

	r.Click("存成分享長圖")
	r.Wait("再打開預覽", func() bool { return r.App.RoomShot.Peek() != nil })
	bmp3 := r.App.RoomShot.Peek().Bmp.Peek()
	r.Click("遮掉名字")
	r.Wait("切換遮名重畫", func() bool { return r.App.RoomShot.Peek().Bmp.Peek() != bmp3 })
	r.See("伺服器、頻道和成員名字換成了代號")
	r.Click("存到電腦")
	r.Wait("遮名存檔完成", func() bool { return r.App.RoomShot.Peek() == nil })
	if strings.Contains(gotDefault, "週末桌遊團") || !guitest.SaysPart(gotDefault, "某個伺服器") {
		t.Errorf("遮名時檔名不該帶真名：%q", gotDefault)
	}
}

func TestRoomCardContentAndPrivacy(t *testing.T) {
	r, dir, _ := guitest.Ready(t)
	if err := tonetest.WriteGroups(dir); err != nil {
		t.Fatal(err)
	}
	if err := tonetest.WriteServers(dir); err != nil {
		t.Fatal(err)
	}
	if err := guitest.WriteTopicsGroup(dir); err != nil {
		t.Fatal(err)
	}
	r.App.Analyze([]string{filepath.Join(dir, "instagram-topics"), filepath.Join(dir, "discord-servers")}, nil)
	r.Idle()
	r.App.Analyze(nil, func() error { return r.App.Core.SetMe("discord", tonetest.DiscordMe) })
	r.Idle()

	// 關掉一個伺服器頻道，確認不該出現在長圖裡
	srv := r.Person("週末桌遊團")
	for _, ch := range srv.Channels {
		if ch.Name == "深夜食堂" {
			r.App.CountChannel(ch, false)
			break
		}
	}
	r.Idle()

	r.App.Edit(func(st *app.Saved) {
		res := *st.Result
		ps := slices.Clone(res.Stats.People)
		for i := range ps {
			switch ps[i].Name {
			case "美食電影群":
				ps[i].Mate.Ours = []string{"牛肉麵", "密碼", "秘密基地", "去美食電影群"}
				ps[i].Mate.Mine = []string{"八點操場", "問阿文", "看醫生", "超讚"}
				ps[i].Mate.Theirs = []string{"看哪部", "不准說", "小晴說"}
			case "週末桌遊團":
				ps[i].Mate.Ours = []string{"揪團", "密碼", "秘密基地", "去週末桌遊團"}
				ps[i].Mate.Mine = []string{"卡坦", "問桌長", "在約團", "看醫生", "收到了"}
				ps[i].Mate.Theirs = []string{"這週", "不准說", "小樹說", "深夜食堂去嗎"}
			}
		}
		res.Stats.People = ps
		st.Result = &res
		st.Masks = []chat.Mask{{Word: "秘密基地", Label: "［某地］"}}
		st.SkipWords = map[string]bool{"不准說": true}
	})

	collect := func(p *tone.Person, rc tone.RoomCard, mask, members, years bool) string {
		v := &roomView{a: r.App, person: p, card: rc, print: YearW - 72, mask: mask, members: members, years: years}
		tt := guitest.NewTester(func() { ui.Column().Children(v.draw) }, YearW, 2800)
		defer tt.Close()
		all := strings.Join(tt.Texts(), "｜")
		for _, a := range tt.AccessAll() {
			all += "｜" + a.Name
		}
		return all
	}

	// 1. 群組檢查
	grp := r.Person("美食電影群")
	grpCard, err := r.App.Core.RoomCard("", grp.ID)
	if err != nil {
		t.Fatal(err)
	}
	grpMasked := collect(grp, grpCard, true, true, false)
	for _, want := range []string{"某個群組", "你們聊了", "月聊最多", "成員各自的時段", "最常在", "話最多", "開話題次數", "有人接的比例", "群組常講的詞", "牛肉麵", "八點操場", "超讚", "看哪部"} {
		if !guitest.SaysPart(grpMasked, want) {
			r.Errorf("群組遮名長圖缺少「%s」：%s", want, grpMasked)
		}
	}
	for _, forbid := range []string{"美食電影群", "阿文", "小晴", "測試本人", "密碼", "看醫生", "秘密基地", "不准說", "中午吃什麼"} {
		if strings.Contains(grpMasked, forbid) {
			t.Errorf("群組遮名長圖不該出現「%s」：%s", forbid, grpMasked)
		}
	}
	grpNamed := collect(grp, grpCard, false, true, false)
	for _, want := range []string{"美食電影群", "阿文", "小晴", "問阿文", "成員各自的時段"} {
		if !guitest.SaysPart(grpNamed, want) {
			r.Errorf("群組露名長圖缺少「%s」：%s", want, grpNamed)
		}
	}
	for _, forbid := range []string{"密碼", "看醫生", "秘密基地", "不准說"} {
		if strings.Contains(grpNamed, forbid) {
			t.Errorf("群組露名時敏感或遮字詞「%s」也不該出現：%s", forbid, grpNamed)
		}
	}

	// 2. Discord 伺服器檢查（預設：真名 + 成員各自時段 + 無每年熱度圖；再測全開與遮名）
	srv = r.Person("週末桌遊團")
	srvCard, err := r.App.Core.RoomCard("", srv.ID)
	if err != nil {
		t.Fatal(err)
	}
	srvDefault := collect(srv, srvCard, false, true, false)
	for _, want := range []string{"週末桌遊團", "#大廳", "#約團", "桌長", "在約團", "成員各自的時段", "時間刻度：0、6、12、18、24 時"} {
		if !guitest.SaysPart(srvDefault, want) {
			r.Errorf("伺服器預設真名長圖缺少「%s」：%s", want, srvDefault)
		}
	}
	if strings.Contains(srvDefault, "主圖占那年：") {
		t.Errorf("未勾每年熱度圖時不應出現每年圖例：%s", srvDefault)
	}
	srvMasked := collect(srv, srvCard, true, true, true)
	for _, want := range []string{"某個伺服器", "你們聊了", "成員各自的時段", "主圖占那年：", "你（跨年", "時間刻度：0、6、12、18、24 時", "最常在 #頻道 A 講話", "#頻道 A", "#頻道 B", "話最多", "開話題次數", "有人接的比例", "伺服器常講的詞", "揪團", "卡坦", "收到了", "這週"} {
		if !guitest.SaysPart(srvMasked, want) {
			r.Errorf("伺服器遮名長圖缺少「%s」：%s", want, srvMasked)
		}
	}
	for _, forbid := range []string{"週末桌遊團", "大廳", "約團", "深夜食堂", "桌長", "小樹", "阿棋", "夜貓", "密碼", "看醫生", "秘密基地", "不准說", "我禮拜六下午可以揪團"} {
		if strings.Contains(srvMasked, forbid) {
			t.Errorf("伺服器遮名長圖不該出現「%s」：%s", forbid, srvMasked)
		}
	}
	srvNoMembers := collect(srv, srvCard, false, false, false)
	if strings.Contains(srvNoMembers, "成員各自的時段") {
		t.Errorf("關掉成員各自時段後不該出現：%s", srvNoMembers)
	}
	if slices.ContainsFunc(srvCard.Channels, func(c tone.Channel) bool { return c.Name == "深夜食堂" }) {
		t.Errorf("關掉的頻道不該出現在常用頻道裡：%v", srvCard.Channels)
	}

	// 3. 沒有暢聊時退回最熱鬧的一天
	noSpree := grpCard
	noSpree.Spree = nil
	if got := collect(grp, noSpree, true, true, false); !guitest.SaysPart(got, "最熱鬧的一天") {
		t.Errorf("沒有暢聊時應退回「最熱鬧的一天」：%s", got)
	}

	// 4. 資料少於 50 則時整區不放
	fewCard := srvCard
	fewCard.Mine, fewCard.Theirs = 20, 20
	if got := collect(srv, fewCard, true, true, true); strings.Contains(got, "24 時") {
		t.Errorf("少於 50 則時不該放時段區：%s", got)
	}

	// 5. 多年份（15 年）全部選項全開也不超過 6200px 高度上限
	tallCard := srvCard
	tallCard.YearHours = nil
	for y := 2011; y <= 2025; y++ {
		var hrs [24]int
		var wk [7]int
		hrs[20], hrs[21] = 60, 40
		for d := range 7 {
			wk[d] = 15
		}
		tallCard.YearHours = append(tallCard.YearHours, tone.YearHours{Year: y, N: 105, Hours: hrs, Week: wk})
	}
	tallImg := roomImage(r.App, &app.RoomShot{Person: srv, Card: tallCard}, false, true, true, false, false)
	if tallImg.Rect.Dy() > MaxLongCardHeight {
		t.Errorf("15 年伺服器長圖高度超過 %dpx：%d", MaxLongCardHeight, tallImg.Rect.Dy())
	}
}

func TestRoomAndServerPageHours(t *testing.T) {
	// 群組頁與伺服器頁畫面上的時段變化區塊（與說話習慣「變化」同一套元件）
	dir := t.TempDir()
	if err := tonetest.WriteYears(dir); err != nil {
		t.Fatal(err)
	}
	if err := tonetest.WriteServers(dir); err != nil {
		t.Fatal(err)
	}
	r := guitest.Start(t, dir)
	r.App.Analyze([]string{filepath.Join(dir, "facebook-years"), filepath.Join(dir, "instagram-years"), filepath.Join(dir, "discord-servers")}, nil)
	r.Idle()
	r.App.Analyze(nil, func() error { return r.App.Core.SetMe("discord", tonetest.DiscordMe) })
	r.Idle()

	// 1. 群組頁（花東自由行：2024–2026）+ 多年群組長圖
	grp := r.Person("花東自由行")
	r.App.Page.Set("tone")
	r.App.Tab.Set(4)
	r.Win.Advance(300 * time.Millisecond)
	r.App.OpenMate(grp.ID)
	r.Wait("翻好群組", func() bool { return r.Win.HasText("存成分享長圖") && !r.Win.HasText("正在翻全部的紀錄") })
	grpWant := say.RoomHoursConclusion(grp.YearHours, "這個群組")
	if grpWant == "" {
		t.Fatal("花東自由行應有跨年時段變化")
	}
	r.Click("存成分享長圖")
	r.Wait("多年群組長圖預覽", func() bool { return r.App.RoomShot.Peek() != nil && r.App.RoomShot.Peek().Bmp.Peek() != nil })
	k := r.App.RoomShot.Peek()
	roomPicture(r, "151-group-multiyear-light", k.Person, k.Card, false, true, false, false, false)
	roomPicture(r, "152-group-multiyear-dark", k.Person, k.Card, false, true, false, false, true)
	roomPicture(r, "152b-group-multiyear-years-dark", k.Person, k.Card, false, true, true, false, true)
	r.Click("取消")

	r.ScrollTo(grpWant)
	r.See(grpWant, "全部成員的時段", "你（跨年", "24 時", "星期幾傳訊息的比例", "週一", "週日")
	r.Shot("150-group-hours-page")
	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("群組頁有不會更新的讀取：%v", u)
	}
	r.Click("關閉")

	// 2. 伺服器頁（週末桌遊團：2024–2025）
	srv := r.Person("週末桌遊團")
	r.App.OpenServer(srv.ID, "")
	r.Wait("伺服器頁載入", func() bool { return r.App.Server.Got.Peek() != nil && r.App.Server.Got.Peek().Spot != nil })
	srvWant := say.RoomHoursConclusion(srv.YearHours, "這個伺服器")
	if srvWant == "" {
		t.Fatal("週末桌遊團應有跨年時段變化")
	}
	r.ScrollTo(srvWant)
	r.See(srvWant, "全部成員的時段", "你（跨年", "24 時", "星期幾傳訊息的比例", "週一", "週日")
	r.Shot("153-server-hours-page")
	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("伺服器頁有不會更新的讀取：%v", u)
	}
}
