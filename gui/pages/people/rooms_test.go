package people

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/gui/app"
	"dixi/gui/cards"
	"dixi/gui/guitest"
	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
	"dixi/locales"
)

// 一對一和群組都有的人：篩選、「對象」分頁、群組視窗。伺服器見 TestServer。
func TestRooms(t *testing.T) {
	r, dir, _ := guitest.Ready(t)
	if err := tonetest.WriteGroups(dir); err != nil {
		t.Fatal(err)
	}
	r.App.Analyze([]string{filepath.Join(dir, "instagram-groups"), filepath.Join(dir, "facebook-groups"), filepath.Join(dir, "discord-groups")}, nil)
	r.Idle()
	r.App.Analyze(nil, func() error { return r.App.Core.SetMe("discord", tonetest.DiscordMe) })
	r.Idle()
	r.App.Tag(r.Folk("讀書會").ID, chat.Friend)
	r.Idle()
	r.App.Page.Set("tone")
	r.App.Tab.Set(0)
	r.Win.Advance(400 * time.Millisecond)
	r.See("則在群組")
	r.Shot("70-over-all")
	for _, x := range []struct{ kind, head, text string }{{tone.Solo, "只看一對一 17 人", "你在一對一說了 "}, {tone.Rooms, "只看 5 個群組", "你在群組說了 "}, {chat.Friend, "只看你對朋友說的", "你對朋友說了 "}} {
		r.App.Kind.Set(x.kind)
		r.Win.Advance(400 * time.Millisecond)
		r.See(x.head, x.text)
	}
	r.App.Kind.Set(tone.Rooms)
	r.Win.Advance(400 * time.Millisecond)
	if all := strings.Join(r.Win.Texts(), " "); strings.Contains(all, "就回") {
		t.Error("群組沒有多久回")
	}
	r.Shot("71-over-rooms")
	r.App.Tab.Set(2)
	r.Win.Advance(400 * time.Millisecond)
	r.See("你在哪裡話最多")
	if r.Win.HasText("先反問") {
		t.Error("群組不知道誰在問誰")
	}
	r.Shot("72-rhythm-rooms")
	r.App.Tab.Set(3)
	r.Win.Advance(400 * time.Millisecond)
	r.Shot("73-change-rooms")

	r.App.Tab.Set(4)
	r.Win.Advance(400 * time.Millisecond)
	r.See("你對每個人講話都不一樣")
	if r.Win.HasText("讀書會的說話習慣") {
		t.Error("一對一的表格裡有群組")
	}
	r.Shot("74-people-solo")
	r.Click("群組 4 個")
	r.See("你在每個群組話多不多", "花東自由行")
	zh := locales.In("zh-Hant")
	for _, c := range [][2]string{{zh.PeopleColRoomMine(), zh.PeopleColRoomMineWhat()}, {zh.PeopleColShare(), zh.PeopleColShareWhat()}, {zh.PeopleColRank(), zh.PeopleColRankWhat()}, {zh.PeopleColMembers(), zh.PeopleColMembersWhat()}, {zh.PeopleColLen(), zh.PeopleColLenWhat()}} {
		r.Click("照「" + c[0] + "」排")
		r.See(c[1])
	}
	r.Click("照「你說了」排")
	r.Shot("75-people-rooms")

	r.Click("讀書會的說話習慣")
	r.See("話最多，每 100 則有", "你在這裡，跟平常一對一差在哪", "平常一對一", "周杰森")
	if r.Win.HasText("算進統計") || r.Win.HasText("做一個像對方的 AI") {
		t.Error("一般群組沒有頻道，也不能學一群人的語氣")
	}
	r.Shot("76-room")
	r.Down(5000)
	r.Shot("77-room-more")
	r.Click("關閉")

	// 三種關係都標過，最小的視窗也不能擠到折行
	r.App.Tag(r.Folk("阿公").ID, chat.Family)
	r.App.Tag(r.Folk("登山社").ID, chat.Work)
	r.App.Tag(r.Folk("王大明").ID, chat.Friend)
	r.Idle()
	r.App.Tab.Set(0)
	r.Win.Advance(4 * time.Second)
	r.Shot("87-all-kinds")
	r.App.Tab.Set(4)
	r.Win.Advance(400 * time.Millisecond)

	// 分析範圍以外的要說清楚，還要能一鍵看全部
	r.App.Edit(func(st *app.Saved) {
		res := *st.Result
		res.Stats.People = slices.Clone(res.Stats.People)
		for i := range res.Stats.People {
			res.Stats.People[i].Older = tone.Older{Mine: 1200, All: 4321}
		}
		res.Stats.Older = tone.Older{People: 7, Mine: 900, All: 3000}
		st.Result = &res
	})
	r.Win.Advance(300 * time.Millisecond)
	r.See("還有 7 個對象只在")
	r.App.OpenMate(r.Person("讀書會").ID)
	r.Win.Advance(300 * time.Millisecond)
	r.See("更早還有 4,321 則沒算，其中 1,200 則是你說的")
	r.Shot("80-older")
	r.App.Years(tone.AllYears)
	r.Idle()
	if r.Win.HasText("更早還有") || r.App.Settings.Peek().Years != 0 {
		t.Error("看全部之後不該再說更早還有")
	}
	r.Click("關閉")

	// 整個不算，再恢復
	id := r.Folk("讀書會").ID
	drop(r.App, r.Folk("讀書會"))
	r.Idle()
	r.Win.Advance(300 * time.Millisecond)
	r.See("沒有算進來的群組")
	if slices.ContainsFunc(r.App.State.Peek().Result.Stats.People, func(p tone.Person) bool { return p.ID == id }) {
		t.Error("不算的群組還在")
	}
	r.App.Tag(id, "")
	r.Idle()
	r.Person("讀書會")

	// 給 AI 看的群組對話
	i := slices.IndexFunc(app.PeopleOf(r.App.State.Peek()), func(p app.Person) bool { return p.Room })
	if i < 0 {
		t.Fatal("範例裡沒有群組")
	}
	r.App.Open(app.PeopleOf(r.App.State.Peek())[i].ID)
	r.Win.Advance(400 * time.Millisecond)
	r.See("不要用這個群組")
	r.Shot("81-talk-room")
	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}
}

// 只聊群組的人也要能用。
func TestOnlyRooms(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteGroups(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(dir, "discord-groups")); err != nil {
		t.Fatal(err)
	}
	r := guitest.Start(t, dir)
	r.Click("用這些開始")
	r.Wait("分析完成", func() bool { return r.App.State.Peek().Result != nil })
	r.See("你說了 ", "你在 2 個群組說的話")
	if p := r.Person("花東自由行"); p.Mine != 80 || r.Person("讀書會").Mine != 120 {
		t.Errorf("認錯哪個是你：%+v", p)
	}
	r.Shot("82-only-rooms")
	for i := range 4 {
		r.App.Tab.Set(i + 1)
		r.Win.Advance(400 * time.Millisecond)
		if r.Win.HasText("0 秒") {
			t.Error("不知道多久回，不能寫 0 秒")
		}
	}
	r.See("你在每個群組話多不多")
	r.Shot("83-only-rooms-people")
	r.Click("讀書會的說話習慣")
	r.See("話最多，每 100 則有")
	if r.Win.HasText("你在這裡，跟平常一對一差在哪") {
		t.Error("沒有一對一可以比")
	}
	r.Shot("84-only-rooms-one")
	r.Click("關閉")
	cards.MakeCard(r.App)
	r.Win.Advance(400 * time.Millisecond)
	r.Shot("85-only-rooms-card")
}

// 只有 Discord 的人，要先問哪個是自己，不能卡在第一頁。
func TestAskMe(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteGroups(dir); err != nil {
		t.Fatal(err)
	}
	for _, x := range []string{"instagram-groups", "facebook-groups"} {
		if err := os.RemoveAll(filepath.Join(dir, x)); err != nil {
			t.Fatal(err)
		}
	}
	r := guitest.Start(t, dir)
	r.Click("用這些開始")
	r.Wait("問哪個是你", func() bool { return r.Win.HasText("Discord 上哪個是你？") })
	r.Shot("86-ask-me")
	r.Click("Discord上的你：選你自己")
	r.Wait("列出來", func() bool { return r.Win.HasText(tonetest.DiscordMe) })
	r.Shot("87-ask-me-open")
	r.Click("選 " + tonetest.DiscordMe)
	r.Click("這是我")
	r.Wait("分析完成", func() bool { return r.App.State.Peek().Result != nil })
	r.See("你說了 ")
	r.Person("登山社")
}
