package people

import (
	"path/filepath"
	"testing"
	"time"

	"dixi/gui/guitest"
)

func TestGroupTopicsGUI(t *testing.T) {
	r, dir, _ := guitest.Ready(t)
	if err := guitest.WriteTopicsGroup(dir); err != nil {
		t.Fatal(err)
	}
	r.App.Analyze([]string{filepath.Join(dir, "instagram-topics")}, nil)
	r.Idle()

	// 1. 「說話習慣」總覽的一行摘要
	r.App.Page.Set("tone")
	r.App.Tab.Set(0)
	r.Win.Advance(500 * time.Millisecond)
	r.See("你在群組開話題")
	r.Shot("130-over-topics")

	// 2. 群組頁裡的「誰開話題、有沒有人接」
	r.App.Tab.Set(4)
	r.Win.Advance(400 * time.Millisecond)
	r.Click("群組 2 個")
	r.Click("美食電影群的說話習慣")
	r.Wait("群組排行算完", func() bool { return r.Win.HasText("開話題次數") })
	r.See("有人接", "有人接的比例", "平均多久有人接", "最常開話題", "開的話題最常有人接", "你開過、但沒人接的話題", "有人要看電影嗎第2場")
	r.Shot("131-room-topics")
	r.Down(460)
	r.Shot("132-room-topics-more")
	r.Down(500)
	r.Shot("133-room-topics-cold")

	// 3. 點看沒人接的話題例子，要跳到完整對話
	r.Click("看沒人接的話題：2025/4/3 12:45，有人要看電影嗎第2場")
	r.Wait("完整對話打開", func() bool { return r.App.Page.Peek() == "find" && r.Win.HasText("有人要看電影嗎第2場") })
	r.Settle()
	r.Shot("134-cold-jump")

	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}
}
