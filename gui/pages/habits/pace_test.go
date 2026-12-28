package habits

import (
	"testing"
	"time"

	"dixi/gui/app"
	"dixi/gui/guitest"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

// 節奏對照、長訊息、暢聊三個地方都看得到。
func TestPacePages(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteTeller(dir); err != nil {
		t.Fatal(err)
	}
	if err := tonetest.WriteJourney(dir); err != nil {
		t.Fatal(err)
	}
	r := guitest.Start(t, dir)
	r.App.Analyze([]string{dir}, nil)
	r.Wait("分析完成", func() bool { return r.App.Busy.Peek() == "" && r.App.State.Peek().Result != nil })
	r.Click("說話習慣")
	r.Settle()
	r.Click("節奏")
	r.Settle()
	r.See("跟大家比", "一則幾個字", "多久回訊息")
	r.Shot("pace-1-rhythm")
	r.Click("用字")
	r.Settle()
	r.ScrollTo("講一件事的段落")
	r.Shot("pace-2-none")
	// 虛構對話沒有長訊息，換上數字看畫面
	r.App.Edit(func(st *app.Saved) {
		res := *st.Result
		res.Stats.Long = tone.Long{Texts: 2000, N: 120, Len: 72, Lines: 40, Items: 9}
		st.Result = &res
	})
	r.Win.Advance(time.Second)
	r.ScrollTo("長訊息占幾成")
	r.See("長訊息占幾成", "有換行分段", "講一件事的段落")
	r.Shot("pace-2-long")
	r.ScrollTo("句子長短")
	r.Shot("pace-3-long-end")

	var p tone.Person
	for _, x := range r.App.State.Peek().Result.Stats.People {
		if x.Name == "沈一帆" || x.Name == "一帆風順" {
			p = x
			break
		}
	}
	r.App.OpenMate(p.ID)
	r.Wait("翻好紀錄", func() bool { return r.Win.HasText("第一則") })
	r.Shot("pace-4-mate")
	r.ScrollTo("最長一次暢聊")
	r.See("最長一次暢聊", "聊天的節奏")
	r.Shot("pace-5-spree")
	r.ScrollTo("聊天的節奏")
	r.Shot("pace-6-dumbbell")
}
