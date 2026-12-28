package people

import (
	"path/filepath"
	"testing"
	"time"

	"dixi/gui/guitest"
	"dixi/internal/chat"
	"dixi/internal/tonetest"

	"github.com/egoist/mygo/ui"
)

// 名字不一樣的兩個帳號：猜得到、說得出理由、按錯可以復原，說過不是就不再問。
func TestTwoAccounts(t *testing.T) {
	r, dir, _ := guitest.Ready(t)
	if err := tonetest.WriteTwins(dir); err != nil {
		t.Fatal(err)
	}
	r.App.Analyze([]string{filepath.Join(dir, "facebook-test"), filepath.Join(dir, "instagram-test")}, nil)
	r.Wait("加完", func() bool { return r.App.Busy.Peek() == "" })
	r.App.Tag(r.Folk("Hsiao-Ting Wang").ID, chat.Private)
	r.Settle()
	r.Click("對象")
	guessed := func() bool { x := r.App.Twins.Peek(); return x != nil && len(x.Pairs) == 4 }
	r.Wait("猜到四組", guessed)
	r.See("找到 4 組可能是同一個人")
	r.Shot("50-entry")
	r.Click("看看有誰")
	r.See("還有 4 組", "「陳美麗」去掉姓就是「美麗」", "「Hsiao-Ting Wang」唸起來就是「王曉婷」", "私密的人，不顯示對話", "英文名字一樣")
	if r.Win.HasText("這張照片拍得好好看") {
		t.Error("私密的人露出對話了")
	}
	if r.Win.HasText("林小樺") {
		t.Error("名字只差一個字的不能猜")
	}
	r.Shot("51-guess")
	r.Win.Scroll(ui.Point{X: 600, Y: 350}, 0, 5000)
	r.Shot("52-guess-more")

	// 合併，再復原：帳號、關係都要回到原本的樣子
	full, short := r.Folk("陳美麗"), r.Folk("美麗")
	r.App.Tag(short.ID, chat.Work)
	r.Settle()
	r.Wait("猜到四組", guessed)
	r.Reach("陳美麗 和 美麗 是同一個人")
	r.See("已經合併，之後都叫 陳美麗", "復原", "還有 3 組")
	r.Shot("53-merged")
	r.Settle()
	if p := r.Folk("陳美麗"); len(p.Accounts) != 2 || p.Relation != chat.Work || p.Msgs != full.Msgs+short.Msgs {
		t.Errorf("合併：%+v", p)
	}
	r.Click("復原")
	r.Settle()
	if p, q := r.Folk("陳美麗"), r.Folk("美麗"); len(p.Accounts) != 1 || p.Relation != "" || q.Relation != chat.Work || q.Msgs != short.Msgs {
		t.Errorf("復原：%+v %+v", p, q)
	}
	r.Wait("又出現", guessed)
	r.See("還有 4 組")

	// 換用另一個名字，然後從同一頁拆開；拆開就是合錯了，不再問
	merge(r.App, r.Folk("美麗"), r.Folk("陳美麗"))
	r.Settle()
	if p := r.Folk("美麗"); len(p.Accounts) != 2 {
		t.Errorf("沒有用選的名字：%+v", p)
	}
	r.Win.Scroll(ui.Point{X: 600, Y: 350}, 0, 9000)
	r.Win.Advance(300 * time.Millisecond)
	r.Shot("54-joined")
	r.Reach("拆開 美麗")
	r.Settle()
	r.Folk("陳美麗")
	r.Wait("少一組", func() bool { return len(r.App.Twins.Peek().Pairs) == 3 })

	// 不是同一個人：馬上消失，重開也不再問；按錯可以收回
	r.Reach("Amy Chen 和 Amy Chen 陳艾咪 不是同一個人")
	r.See("記住了，不會再問這兩個", "還有 2 組")
	r.Wait("存好", func() bool { return len(r.App.Settings.Peek().Apart) == 2 })
	r.Click("復原")
	r.See("還有 3 組")
	r.Wait("收回", func() bool { return len(r.App.Settings.Peek().Apart) == 1 })
	r.Reach("Amy Chen 和 Amy Chen 陳艾咪 不是同一個人")
	r.Wait("存好", func() bool { return len(r.App.Settings.Peek().Apart) == 2 })

	// 自己挑
	r.Click("自己挑兩個帳號")
	r.Shot("55-pick")
	r.Win.Type("小華")
	r.Win.Advance(300 * time.Millisecond)
	r.Click("第一個帳號：林小華")
	r.Click("另一個帳號")
	r.Win.Type("小樺")
	r.Win.Advance(300 * time.Millisecond)
	r.Click("另一個帳號：林小樺")
	r.See("合併後叫", "會議改到下午三點")
	r.Shot("56-pick-confirm")
	r.Click("林小華 和 林小樺 是同一個人")
	r.Settle()
	if p := r.Folk("林小華"); len(p.Accounts) != 2 {
		t.Errorf("自己挑的沒有合併：%+v", p)
	}
	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}
	r.App.Core.Close()
	r2 := guitest.Start(t, dir)
	r2.Click("對象")
	r2.Wait("重開後", func() bool { x := r2.App.Twins.Peek(); return x != nil && len(x.Pairs) == 2 })
	if e := r2.App.Err.Peek(); e != "" {
		t.Error(e)
	}
}
