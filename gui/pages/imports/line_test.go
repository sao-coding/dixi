package imports

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"dixi/gui/guitest"
	"dixi/internal/tonetest"
)

// LINE：找得到、讀得進來、算得出來；只有群組看不出哪個是你時要問。
func TestLine(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteLine(dir); err != nil {
		t.Fatal(err)
	}
	r := guitest.Start(t, dir)
	r.See("LINE", "用這些開始")
	r.Shot("44-line-found")
	r.Click("用這些開始")
	r.Wait("分析完成", func() bool { return r.App.State.Peek().Result != nil })
	r.Click("換聊天紀錄")
	r.See("LINE", "分析用了你說的")
	r.Shot("45-line-sources")

	only := t.TempDir()
	at := []time.Time{}
	ms := [][2]string{}
	for i := range 60 {
		for j, m := range [][2]string{{"林小滿", "要去嗎"}, {"何必問", "我都可以"}, {tonetest.LineMe, "可以啊"}, {"林小滿", "好喔"}, {tonetest.LineMe, "那就這樣"}} {
			at, ms = append(at, time.Date(2025, 10, 1+i, 21, j, 0, 0, time.Local)), append(ms, m)
		}
	}
	p := filepath.Join(only, "[LINE]羽球團的聊天.txt")
	os.WriteFile(p, []byte(tonetest.LineFile("[LINE] 羽球團的聊天記錄", at, ms)), 0o644)
	r = guitest.Start(t, only)
	r.Click("用這些開始")
	r.Wait("問哪個是你", func() bool { return r.Win.HasText("LINE 上哪個是你？") })
	r.Shot("46-line-who")
}
