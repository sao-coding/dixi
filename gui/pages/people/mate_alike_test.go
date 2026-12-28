package people

import (
	"path/filepath"
	"testing"
	"time"

	"dixi/gui/guitest"
	"dixi/internal/tone"
	"dixi/internal/tonetest"

	"github.com/egoist/mygo/ui"
)

// 像不像你：要說得出像在哪，話太少的不排名。
func TestAlikePage(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteAlike(dir); err != nil {
		t.Fatal(err)
	}
	r := guitest.Start(t, dir)
	r.App.Analyze([]string{filepath.Join(dir, "instagram-alike")}, nil)
	r.Wait("分析完成", func() bool { return r.App.Busy.Peek() == "" && r.App.State.Peek().Result != nil })
	r.App.Years(tone.AllYears)
	r.Idle()
	r.App.Page.Set("tone")
	r.App.Tab.Set(4)
	r.Win.Advance(400 * time.Millisecond)
	r.Click("照「像你」排")
	r.See("太少", "第 1", "點進去看像在哪裡")
	r.Shot("110-alike-table")
	few, _ := r.Win.Find("太少")
	if last, ok := r.Win.Find("第 5"); !ok || few.Y < last.Y {
		t.Errorf("太少的要排在最下面：%v %v", few, last)
	}

	open := func(name string, by float32) {
		r.App.OpenMate(r.Person(name).ID)
		r.Win.Advance(300 * time.Millisecond)
		r.Wait("翻好", func() bool { return r.Win.HasText("第一則") })
		if by > 0 {
			r.Win.Scroll(ui.Point{X: 580, Y: 350}, 0, by)
			r.Win.Advance(300 * time.Millisecond)
		}
	}
	open("許小晴", 0)
	r.See("像的地方：你們都很愛打「哈」，每 100 則有 31 則左右", "你們都常說的詞，其他人比較少說", "不像的地方：你比對方", "6 個人裡，許小晴第 2 像你：都會打「哈」", "拿你的 900 則和對方的 850 則文字比")
	for i, name := range []string{"111-alike", "112-alike-more", "113-alike-end"} {
		r.Win.Scroll(ui.Point{X: 580, Y: 350}, 0, []float32{640, 400, 5000}[i])
		r.Win.Advance(300 * time.Millisecond)
		r.Shot(name)
	}
	r.Click("關閉")
	open("柯子安", 5000)
	r.See("上次聊是 2021 年")
	r.Shot("114-alike-old")
	r.Click("關閉")
	open("羅平平", 5000)
	r.See("你們打字沒有明顯像的地方")
	r.Shot("115-alike-none")
	r.Click("關閉")
	open("江過客", 5000)
	r.See("聊得太少，比不出來像不像", "你還差 209 則，對方還差 250 則", "回限時動態的 12 則不算", "上次聊是 2022 年")
	if r.Win.HasText("個人裡") || r.Win.HasText("不像的地方") {
		t.Errorf("太少的不該排名：%q", r.Win.Texts())
	}
	r.Shot("116-alike-few")
	r.Click("關閉")
	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}
}
