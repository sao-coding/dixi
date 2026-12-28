package people

import (
	"slices"
	"testing"
	"time"

	"dixi/gui/app"
	"dixi/gui/guitest"
	"dixi/gui/say"
	"dixi/internal/chat"
	"dixi/internal/core"
	"dixi/internal/store"
	"dixi/internal/tone"
	"dixi/internal/tonetest"

	"github.com/egoist/mygo/ui"
)

func TestOtherAndFewHelpers(t *testing.T) {
	sh := &core.Shelf{
		Threads: []tone.Thread{
			{ID: "p1", Person: "p1", Name: "已挑出", Kind: tone.InSolo, N: 100, Mine: 50, Theirs: 50, Last: 5000, Sources: []string{"instagram"}},
			{ID: "p2", Person: "p2", Name: "小明", Kind: tone.InSolo, N: 8, Mine: 3, Theirs: 5, Last: 4000, Sources: []string{"instagram"}},
			{ID: "p3", Person: "p3", Name: "大明", Kind: tone.InSolo, N: 15, Mine: 7, Theirs: 8, Last: 6000, Sources: []string{"line"}},
			{ID: "p4", Person: "p4", Name: "私密明", Kind: tone.InSolo, N: 10, Mine: 5, Theirs: 5, Last: 9000, Private: true, Sources: []string{"instagram"}},
			{ID: "p5", Person: "p5", Name: "後來標私密明", Kind: tone.InSolo, N: 10, Mine: 5, Theirs: 5, Last: 8000, Sources: []string{"instagram"}},
			{ID: "g1", Person: "g1", Name: "明群組", Kind: tone.InGroup, N: 5, Mine: 0, Theirs: 5, Last: 7000, Sources: []string{"instagram"}},
			{ID: "discord:1/c1", Person: "s1", Name: "明伺服器", Channel: "閒聊", Kind: tone.InServer, N: 12, Mine: 4, Theirs: 8, Last: 7500, Sources: []string{"discord"}},
			{ID: "p0", Person: "p0", Name: "空明", Kind: tone.InSolo, N: 0, Last: 9999, Sources: []string{"instagram"}},
		},
	}
	folk := []store.Person{
		{ID: "p5", Name: "後來標私密明", Relation: chat.Private},
	}

	// 左側欄全量名單：含私密不列、已挑出不重複、照最新排序
	picked := map[string]bool{"p1": true}
	gotOther := OtherThreads(sh, picked, "明", folk)
	var otherNames []string
	for _, x := range gotOther {
		otherNames = append(otherNames, say.ThreadName(&x))
	}
	wantOther := []string{"明伺服器 #閒聊", "明群組", "大明", "小明"}
	if !slices.Equal(otherNames, wantOther) {
		t.Errorf("otherThreads：%v，要的是 %v", otherNames, wantOther)
	}
	if len(OtherThreads(sh, picked, "已挑出", folk)) != 0 {
		t.Error("挑出對話裡已有的人不該重複列")
	}
	if len(OtherThreads(sh, picked, "", folk)) != 0 {
		t.Error("空白搜尋不該列出其他對象")
	}

	// 對象頁「聊得少的人」：一對一排除已在 Stats.People、排除群組/伺服器/私密、照最後聊天時間新到舊
	stats := []tone.Person{{ID: "p1", Name: "已挑出"}}
	gotFewSolo := fewThreads(sh, stats, false, "", folk)
	var fewSoloIDs []string
	for _, x := range gotFewSolo {
		fewSoloIDs = append(fewSoloIDs, x.ID)
	}
	if !slices.Equal(fewSoloIDs, []string{"p3", "p2"}) {
		t.Errorf("fewThreads 一對一：%v，要的是 [p3 p2]", fewSoloIDs)
	}
	if got := fewThreads(sh, stats, false, "小", folk); len(got) != 1 || got[0].ID != "p2" {
		t.Errorf("fewThreads 搜尋：%v", got)
	}

	// 群組頁「聊得少的群組」：只列未進 Stats.People 的群組，不含伺服器與一對一
	gotFewGroup := fewThreads(sh, stats, true, "", folk)
	if len(gotFewGroup) != 1 || gotFewGroup[0].ID != "g1" {
		t.Errorf("fewThreads 群組：%v", gotFewGroup)
	}
}

func TestFindAllSidebarAndPeople(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteMany(dir); err != nil {
		t.Fatal(err)
	}
	r := guitest.Start(t, dir)
	r.Click("用這些開始")
	r.Wait("分析完成", func() bool { return r.App.State.Peek().Result != nil })

	// 把「秘密微聊」標成私密，確認兩處都不會列出來
	secret := r.Folk("秘密微聊")
	r.App.Tag(secret.ID, chat.Private)
	r.Idle()

	// 確認「微聊乙」確實不在挑出的範例裡
	if slices.ContainsFunc(app.PeopleOf(r.App.State.Peek()), func(p app.Person) bool { return p.Name == "微聊乙" }) {
		t.Fatal("測試前提不成立：微聊乙不該在挑出對話裡")
	}

	// 1. 左側「找人」：搜尋不在挑出對話裡、只傳過幾則的人 -> 看到「其他聊天對象」，點下去打開整段對話
	r.App.Query.Set("微聊")
	r.Wait("其他聊天對象出現", func() bool {
		return r.Win.HasText("其他聊天對象") && r.Win.HasText("微聊乙") && r.Win.HasText("微聊甲")
	})
	if r.Win.HasText("秘密微聊") {
		t.Error("私密的人不該出現在左側找人")
	}
	r.See("Instagram，3 則", "5/20")
	r.Shot("92-sidebar-other")

	// 搜已在挑出對話裡的人，不該重複列在「其他聊天對象」
	pickedOne := app.PeopleOf(r.App.State.Peek())[0]
	r.App.Query.Set(pickedOne.Name)
	r.Win.Advance(300 * time.Millisecond)
	if r.Win.HasText("其他聊天對象") {
		t.Errorf("已在挑出對話裡的 %s 不該重複出現在其他聊天對象", pickedOne.Name)
	}

	// 兩區都沒有才顯示「找不到這個人」
	r.App.Query.Set("完全不存在的人")
	r.Win.Advance(300 * time.Millisecond)
	r.See("找不到這個人")

	// 從左側「其他聊天對象」點開「微聊乙」的整段對話（從最新那一則開始）
	r.App.Query.Set("微聊乙")
	r.Wait("找到微聊乙", func() bool { return r.Win.HasText("打開跟 微聊乙 的對話") })
	r.Click("打開跟 微聊乙 的對話")
	r.Wait("打開微聊乙整段對話", func() bool {
		return r.App.Page.Peek() == "find" && r.Win.HasText("跟 微聊乙 的整段對話") && r.Win.HasText("ok")
	})
	r.Shot("93-sidebar-open-record")
	r.App.Query.Set("")
	r.Win.Advance(300 * time.Millisecond)

	// 2. 對象頁：超過 40 人、再顯示 40 個、換排序回到 40、搜尋全部、聊得少的人展開並點開
	r.Click("說話習慣")
	r.Click("對象")
	r.Wait("對象頁與聊得少的人載入", func() bool {
		return r.Win.HasText("再顯示 40 個") && r.Win.HasText("聊得少的人")
	})
	if r.Win.HasText("熱絡好友45的說話習慣") {
		t.Error("未展開前不該列出第 45 名")
	}
	r.Shot("94-people-40")

	// 點「再顯示 40 個（共 45 個）」展開剩餘
	r.Down(3000)
	r.Click("再顯示 40 個（共 45 個）")
	r.Wait("顯示全部 45 個", func() bool { return r.Win.HasText("熱絡好友45的說話習慣") })

	// 換排序欄位回到 40
	r.Down(-3000)
	r.Click("照「對方傳了」排")
	r.Win.Advance(300 * time.Millisecond)
	if r.Win.HasText("熱絡好友45的說話習慣") {
		t.Error("換排序欄位後應該回到 40 個")
	}
	r.Down(3000)
	r.See("再顯示 40 個（共 45 個）")
	r.Down(-3000)
	r.Click("照「你傳了」排")
	r.Win.Advance(300 * time.Millisecond)

	// 搜尋名字框：搜第 45 名不截斷
	if err := r.Win.Focus("搜尋對象名字"); err != nil {
		t.Fatal(err)
	}
	r.Win.Type("熱絡好友45")
	r.Win.Advance(300 * time.Millisecond)
	r.See("熱絡好友45的說話習慣")

	// 搜尋框也篩「聊得少的人」，有符合時自動展開
	r.Win.Key(ui.Cmd, ui.KeyA)
	r.Win.Key(0, ui.KeyBackspace)
	r.Win.Type("微聊甲")
	r.Wait("自動展開聊得少的人", func() bool {
		return r.Win.HasText("聊得少的人（找到 1 個，共 3 個）") && r.Win.HasText("共 9 則（你 4／對方 5）")
	})
	r.Shot("95-people-search-few")

	// 清空搜尋框：回到收合與 40 筆
	r.Win.Key(ui.Cmd, ui.KeyA)
	r.Win.Key(0, ui.KeyBackspace)
	r.Win.Advance(300 * time.Millisecond)
	if r.Win.HasText("微聊乙") {
		t.Error("清空搜尋後聊得少的人應該回到收合")
	}

	// 捲到下方手動點開「聊得少的人（3 個）」，驗證排序與內容後點開對話
	r.Down(3000)
	r.Click("聊得少的人")
	r.Wait("展開聊得少的人", func() bool { return r.Win.HasText("微聊乙") && r.Win.HasText("微聊丙") })
	r.See("訊息太少，比不出說話習慣，點了直接看對話", "共 3 則（你 1／對方 2）", "共 9 則（你 4／對方 5）", "共 6 則（你 3／對方 3）")
	if r.Win.HasText("打開跟 秘密微聊 的對話") {
		t.Error("私密的人不該出現在聊得少的人")
	}
	// 確認排序：微聊乙 (5/20) 在 微聊甲 (5/10) 上面，微聊甲 在 微聊丙 (4/1) 上面
	bBox, bOk := r.Win.Find("打開跟 微聊乙 的對話")
	aBox, aOk := r.Win.Find("打開跟 微聊甲 的對話")
	cBox, cOk := r.Win.Find("打開跟 微聊丙 的對話")
	if !bOk || !aOk || !cOk || !(bBox.Y < aBox.Y && aBox.Y < cBox.Y) {
		t.Errorf("聊得少的人排序不對：乙=%.0f 甲=%.0f 丙=%.0f", bBox.Y, aBox.Y, cBox.Y)
	}
	r.Shot("96-people-few-open")

	// 點「微聊甲」直接打開整段對話，並能回到對象頁
	r.Click("打開跟 微聊甲 的對話")
	r.Wait("打開微聊甲對話", func() bool {
		return r.App.Page.Peek() == "find" && r.Win.HasText("跟 微聊甲 的整段對話") && r.Win.HasText("回到剛剛的地方")
	})
	r.Click("回到剛剛的地方")
	r.Wait("回到對象頁", func() bool { return r.App.Page.Peek() == "tone" && r.App.Tab.Peek() == 4 })

	// 群組分頁：聊得少的群組展開並點開
	r.Down(-3000)
	r.Click("群組 1 個")
	r.Wait("群組分頁", func() bool { return r.Win.HasText("熱鬧群組") && r.Win.HasText("聊得少的群組") })
	r.Click("聊得少的群組")
	r.Wait("展開聊得少的群組", func() bool { return r.Win.HasText("安靜群組") && r.Win.HasText("共 3 則（你 0／對方 3）") })
	r.Shot("97-groups-few")
	r.Click("打開跟 安靜群組 的對話")
	r.Wait("打開安靜群組對話", func() bool {
		return r.App.Page.Peek() == "find" && r.Win.HasText("跟 安靜群組 的整段對話")
	})
	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}
}
