package people

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"dixi/gui/app"
	"dixi/gui/guitest"
	"dixi/internal/chat"

	"github.com/egoist/mygo/ui"
)

func TestRelations(t *testing.T) {
	r, dir, _ := guitest.Ready(t)
	r.Click("對象")
	r.Wait("猜好", func() bool { return r.App.Twins.Peek() != nil })
	r.See("有些人有兩個帳號？", "找到 1 組可能是同一個人", "關係")
	r.Shot("20-people")
	r.Click("看看有誰")
	r.See("兩邊的名字一樣", "Messenger 加密聊天")
	r.Click("王大明 和 王大明 是同一個人")
	r.Settle()
	if m := r.Folk("王大明"); len(m.Accounts) != 2 {
		t.Errorf("沒有合併：%+v", m)
	}
	r.See("合併過的人")
	r.Click("關閉")
	// 連續標好幾個人
	for name, rel := range map[string]string{"阿公": chat.Family, "王大明": chat.Friend, "林小華": chat.Work, "張三豐": chat.Friend} {
		r.App.Tag(r.Folk(name).ID, rel)
	}
	r.Settle()
	res := r.App.State.Peek().Result
	if res.Rel[chat.Friend] == nil || res.Rel[chat.Friend].People != 2 || res.Rel[chat.Family] == nil {
		t.Fatalf("關係沒有算進去：%v", res.Rel)
	}
	r.Shot("21-people-tagged")
	r.Click("總覽")
	if os.Getenv("TONE_SMALL") != "" { // 放不下，換成下拉選單
		r.Click("只看跟誰講話")
		r.Settle()
	}
	r.See("朋友 2 人", "家人 1 人", "長輩／工作 1 人")
	r.Shot("22-kinds")
	r.Click("家人 1 人")
	r.See("你跟別人差在哪", "只有")
	if n := len(r.App.DotsOf(r.App.State.Peek().Result.Only(chat.Family))); n == 0 || n >= len(r.App.Dots.Peek()) {
		t.Errorf("只看家人時有 %d 點", n)
	}
	r.Shot("23-family")
	r.Click("用字")
	if os.Getenv("TONE_SMALL") != "" {
		r.Click("只看跟誰講話")
		r.Settle()
	}
	r.Click("全部")
	r.See("不是文字", "照片")
	r.Shot("24-words")

	// 私密的立刻消失，還可以恢復
	gong := r.Folk("阿公")
	r.App.Tag(gong.ID, chat.Private)
	for _, p := range append(r.App.State.Peek().Examples(), r.App.State.Peek().Questions()...) {
		if p.PartnerID == gong.ID {
			t.Error("標成私密之後對話還在")
		}
	}
	r.Settle()
	r.Click("對象")
	r.See("私密的人")
	r.Win.Scroll(ui.Point{X: 700, Y: 500}, 0, 5000)
	r.Win.Advance(300 * time.Millisecond)
	r.Shot("24b-private")
	r.Click("恢復")
	r.Settle()
	if r.Folk("阿公").Relation != "" {
		t.Error("沒有恢復")
	}

	// 兩人對照的選單：找帳號合併、拆開、刪掉
	r.App.OpenMate(r.Folk("王大明").ID)
	r.Win.Advance(300 * time.Millisecond)
	r.See("2 個帳號")
	r.Click("更多")
	r.See("合併對方的另一個帳號", "把帳號拆開", "做一個像對方的 AI", "從 Dixi 刪掉這個人")
	r.Shot("25-mate-menu")
	r.Click("合併對方的另一個帳號")
	r.See("挑出同一個人的兩個帳號")
	r.Win.Type("美麗")
	r.Shot("26-join")
	r.Click("另一個帳號：陳美麗")
	r.See("合併後叫", "重挑")
	r.Shot("26b-confirm")
	merge(r.App, r.Folk("王大明"), r.Folk("陳美麗"))
	r.App.Join.Set(nil)
	r.Settle()
	if m := r.Folk("王大明"); len(m.Accounts) != 3 {
		t.Errorf("沒有合併：%+v", m)
	}
	r.App.Recount(func() error { return r.App.Core.Split(r.Folk("王大明").ID) })
	r.Settle()
	r.Folk("陳美麗")
	n := len(r.App.Folk.Peek())
	r.App.Forget(r.Folk("李四光"))
	r.Win.Advance(300 * time.Millisecond)
	r.See("從 Dixi 刪掉 李四光？")
	r.Shot("27-forget")
	r.Click("刪掉")
	r.Settle()
	if len(r.App.Folk.Peek()) != n-1 || slices.ContainsFunc(app.PeopleOf(r.App.State.Peek()), func(p app.Person) bool { return p.Name == "李四光" }) {
		t.Error("沒有刪掉")
	}
	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}

	// 關掉再開，關係都在；原始檔搬走也沒差
	r.App.Core.Close()
	os.RemoveAll(filepath.Join(dir, "instagram-test"))
	r2 := guitest.Start(t, dir)
	r2.Wait("人物", func() bool { return len(r2.App.Folk.Peek()) == n-1 })
	if r2.Folk("林小華").Relation != chat.Work {
		t.Error("關係沒有存起來")
	}
	r2.App.Recount(func() error { return nil })
	r2.Settle()
	if e := r2.App.Err.Peek(); e != "" {
		t.Error(e)
	}
}
