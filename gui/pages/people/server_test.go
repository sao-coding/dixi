package people

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/gui/app"
	"dixi/gui/guitest"
	"dixi/internal/tone"
)

// 從「對象」一路點進頻道，看到的數字要跟紀錄一樣，開關、看對話、回來都要對。
func TestServer(t *testing.T) {
	r := guitest.ServersReady(t)
	small := os.Getenv("TONE_SMALL") != ""
	r.See("一對一 17 人", "群組 3 個", "Discord 伺服器 3 個")
	r.Click("群組 3 個")
	if r.Win.HasText("週末桌遊團的說話習慣") || r.Win.HasText("登山社的說話習慣") || !r.Win.HasText("貓王, 阿樂的說話習慣") {
		t.Error("伺服器不該在群組的表格裡，多人私訊要在")
	}
	r.Click("Discord 伺服器 3 個")
	r.See("週末桌遊團", "12 個頻道，你說了 ", "你最常講話的頻道")
	if r.Win.HasText("路過看看") {
		t.Error("沒說過話的伺服器不用列")
	}
	r.Shot("110-servers")

	// 直接點一個頻道
	r.Click("打開 #約團，你說了 110 則")
	x := r.Spot()
	if x.Channel.Name != "約團" || r.App.Page.Peek() != "server" {
		t.Fatalf("打開的是 %s", x.Channel.Name)
	}
	r.See("聊天區", "3 個人話一樣多，都是 110 則", "你在這裡，跟在其他頻道差在哪", "大家在這裡特別常說的詞", "算進統計", "看對話")
	r.Shot("111-channel")
	if small == r.Win.HasText("AI 拿來學的對話") {
		t.Error("視窗小的時候最左邊那欄要收起來，大的時候要在")
	}
	r.Scroll(520)
	r.Shot("112-channel-more")
	r.Scroll(5000)
	r.Shot("113-channel-end")

	// 整個伺服器
	r.Click("整個伺服器")
	r.Spot()
	p := *r.Person("週末桌遊團")
	r.See("你最常在 #大廳 講話，每 100 則有", "另外 3 個你沒說過話")
	r.Shot("114-server")
	r.Scroll(560)
	r.Shot("115-server-more")

	// 清單：每個頻道都在，討論串在所在的頻道下面
	for _, c := range p.Channels {
		if !r.Win.HasText(c.Name) {
			t.Errorf("清單上沒有 %s", c.Name)
		}
	}
	for _, x := range [][2]string{{"約團", "阿瓦隆檢討會"}, {"新手問答", "第一次玩卡坦"}, {"舊活動", "去年的聖誕交換禮物"}} {
		up, under := false, false
		for _, f := range shelves(p.Channels) {
			for i, c := range f.rows {
				if c.Name == x[1] {
					under = c.under
					for ; i >= 0; i-- {
						if !f.rows[i].under {
							up = f.rows[i].Name == x[0]
							break
						}
					}
				}
			}
		}
		if !up || !under {
			t.Errorf("%s 要在 %s 下面", x[1], x[0])
		}
	}

	at := func(name string) tone.Channel {
		cs := r.Person("週末桌遊團").Channels
		return cs[slices.IndexFunc(cs, func(c tone.Channel) bool { return c.Name == name })]
	}
	open := func(name string) *app.ServerSpot {
		r.App.ToChannel(at(name).ID)
		return r.Spot()
	}
	open("社團公告")
	r.See("你沒有在這裡說過話，都是其他 2 個人在聊", "大家在這裡特別常說的詞")
	r.Shot("116-silent")
	open("主持人舞台")
	r.See("這裡沒有人打過字")
	r.Shot("117-empty")
	open("冷掉的頻道")
	r.See("這裡這段時間只有 4 則，太少")
	r.Shot("118-few")
	open("名字也取得非常非常長的頻道拿來看會不會被切掉")
	r.Shot("119-long")
	open("第一次玩卡坦")
	r.See("#新手問答 的討論串")

	// 關掉，再打開
	open("深夜食堂")
	was, c := r.Person("週末桌遊團").Mine, at("深夜食堂")
	r.Click("把 深夜食堂 算進統計")
	r.See("沒算", "這個頻道關掉了") // 不用等重算
	r.Idle()
	r.Spot()
	if now := r.Person("週末桌遊團").Mine; now != was-c.Mine || !at("深夜食堂").Off {
		t.Errorf("關掉 %d 則的頻道，從 %d 變成 %d", c.Mine, was, now)
	}
	r.Shot("120-off")
	r.Click("整個伺服器")
	r.Spot()
	r.See("1 個關掉了沒有算")
	open("深夜食堂")
	r.Click("算回來")
	r.Idle()
	if now := r.Person("週末桌遊團").Mine; now != was {
		t.Errorf("打開之後是 %d，本來是 %d", now, was)
	}
	r.Click("這個頻道不算：約團") // 清單上的小按鈕
	r.Idle()
	if !at("約團").Off || r.App.Server.Got.Peek().Channel.Name != "深夜食堂" {
		t.Error("清單上的開關沒有用，或換了頻道")
	}
	r.Click("算進統計：約團")
	r.Idle()

	// 看對話：只看這個頻道，接著打字也只找這裡，回來還在原本的地方
	open("約團")
	r.Scroll(300)
	y := r.App.Server.Body.Y()
	r.Click("看對話")
	r.Wait("整段對話", func() bool { return r.App.Page.Peek() == "find" && r.Win.HasText("回到剛剛的地方") })
	r.Settle()
	r.See("週末桌遊團 #約團")
	r.Shot("121-record")
	if w := r.App.Hunt.Where.Peek(); w.ID != c0(r, "約團").ID {
		t.Errorf("在 %+v 裡找", w)
	}
	r.Click("回到剛剛的地方")
	if x := r.Spot(); x.Channel.Name != "約團" || r.App.Server.Body.Y() != y {
		t.Errorf("回來變成 %s，捲在 %.0f，本來是 %.0f", x.Channel.Name, r.App.Server.Body.Y(), y)
	}

	// 換伺服器
	r.Click("換一個伺服器，現在是 週末桌遊團")
	r.Shot("122-switch")
	r.Click("老同事")
	r.Spot()
	r.See("午餐吃什麼", "你最常在 #大廳 講話")
	r.Shot("123-other")
	r.Click("回到對象")
	r.See("Discord 伺服器 3 個", "你最常講話的頻道")

	// 整個不算，就離開這一頁
	r.App.OpenServer(r.Person("老同事").ID, "")
	r.Spot()
	drop(r.App, r.Folk("老同事"))
	r.Idle()
	if r.App.Page.Peek() != "tone" {
		t.Error("伺服器不算了還停在那一頁")
	}
	r.Win.Advance(400 * time.Millisecond)
	r.See("Discord 伺服器 2 個")
	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}
}

func c0(r *guitest.Rig, name string) tone.Channel {
	cs := r.Person("週末桌遊團").Channels
	return cs[slices.IndexFunc(cs, func(c tone.Channel) bool { return c.Name == name })]
}

// 頻道全關掉也要打得開，才開得回來；紀錄都在分析範圍以前的也要說清楚。
func TestServerOff(t *testing.T) {
	r := guitest.ServersReady(t)
	p := r.Person("老同事")
	for _, c := range p.Channels {
		r.App.CountChannel(c, false)
	}
	r.Idle()
	r.Click("Discord 伺服器 3 個")
	r.See("你說過話的頻道都關掉了")
	r.App.OpenMate(p.ID) // 從哪裡打開都是到伺服器那一頁
	r.Wait("打開", func() bool { return r.App.Page.Peek() == "server" && r.App.Server.Got.Peek() != nil })
	r.See("頻道都關掉了，現在一則都沒有算")
	r.Shot("124-all-off")
	r.App.ToChannel(p.Channels[0].ID)
	r.Spot()
	r.Click("算回來")
	r.Idle()
	if r.Person("老同事").Mine != p.Channels[0].Mine {
		t.Error("開不回來")
	}
	r.App.Years(2)
	r.Idle()
	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}
}

// 找訊息可以先挑伺服器，再挑頻道。
func TestSearchChannel(t *testing.T) {
	r := guitest.ServersReady(t)
	r.Win.Advance(8 * time.Second) // 等上面的「加了幾則」收起來
	r.App.GoFind()
	r.Win.Advance(400 * time.Millisecond)
	r.Win.Type("揪團") // 打了字才有篩選
	r.Wait("開始找", func() bool {
		return r.Win.HasText("在哪段對話裡找") || r.Win.HasText("則符合") || r.Win.HasText("找到")
	})
	r.Click("在哪段對話裡找")
	r.Wait("可以挑", func() bool { return r.Win.HasText("Discord 伺服器") })
	r.Click("Discord 伺服器")
	r.See("整個伺服器，", "約團", "聊天區，")
	r.Shot("125-where")
	r.Click("週末桌遊團 #約團")
	r.Wait("打開那個頻道", func() bool { return strings.Contains(r.Texts(), "週末桌遊團 #約團") })
	r.App.Hunt.Text.Set("揪團")
	r.Wait("找到", func() bool { return r.Win.HasText("找到") || r.Win.HasText("則符合") })
	r.Shot("126-found")
	got, err := r.App.Core.Hunt(t.Context(), "", r.App.Hunt.Query(false))
	if err != nil || len(got.Hits) == 0 {
		t.Fatal(len(got.Hits), err)
	}
	for i := range got.Hits {
		if x := got.At(i); x.Channel != "約團" || x.Name != "週末桌遊團" {
			t.Fatalf("找到別的頻道：%s %s", x.Name, x.Channel)
		}
	}
}
