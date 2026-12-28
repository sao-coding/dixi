package review

import (
	"path/filepath"
	"testing"
	"time"

	"dixi/gui/guitest"
	"dixi/internal/tone"
	"dixi/internal/tonetest"

	"github.com/egoist/mygo/ui"
)

func TestYearMediaGUI(t *testing.T) {
	r := guitest.YearRig(t)
	r.See("占你所有訊息的", "貼圖", "照片", "影片", "語音")
	r.Shot("140-year-media")
	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}
}

func TestWordsAndMateMediaGUI(t *testing.T) {
	r, dir, _ := guitest.Ready(t)
	if err := tonetest.WriteDiscord(dir); err != nil {
		t.Fatal(err)
	}
	r.App.Analyze([]string{filepath.Join(dir, "discord")}, nil)
	r.Wait("加完", func() bool { return r.App.Busy.Peek() == "" })
	r.App.Analyze(nil, func() error { return r.App.Core.SetMe("discord", "小測（tester_01）") })
	r.Wait("算完", func() bool { return r.App.Busy.Peek() == "" })

	r.App.Page.Set("tone")
	r.App.Tab.Set(1)
	r.Win.Advance(400 * time.Millisecond)
	r.Win.Scroll(ui.Point{X: 700, Y: 500}, 0, 900)
	r.Win.Advance(300 * time.Millisecond)
	r.See("每 100 則訊息有幾則", "照片", "影片", "最常用的貼圖", "貓咪點頭")
	r.Shot("141-words-media")
	r.Win.Scroll(ui.Point{X: 700, Y: 500}, 0, 450)
	r.Win.Advance(300 * time.Millisecond)
	r.Shot("141b-words-stickers")

	// 點開有非文字的對象
	var mate tone.Person
	for _, p := range r.App.State.Peek().Result.Stats.People {
		if !p.Room && p.NonText.Me > 0 && p.NonText.Others > 0 {
			mate = p
			break
		}
	}
	if mate.ID == "" {
		t.Fatal("找不到有雙方非文字的對象")
	}
	r.App.OpenMate(mate.ID)
	r.Win.Advance(300 * time.Millisecond)
	r.See("貼圖、照片和語音：你們一共傳了", "單位：則（括號裡是佔所有訊息的百分比）")
	r.Shot("142-mate-media")
	if u := r.Win.Untracked(); len(u) > 0 {
		t.Errorf("有不會更新的讀取：%v", u)
	}
}
