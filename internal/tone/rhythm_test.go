package tone

import (
	"testing"
	"time"
)

func TestLongestSpree(t *testing.T) {
	at := time.Date(2025, 3, 1, 23, 0, 0, 0, time.Local).UnixMilli()
	run := func(from int64, n int, every time.Duration, both bool) (out []saidAt) {
		for i := range n {
			out = append(out, saidAt{from + int64(i)*every.Milliseconds(), !both || i%2 == 0})
		}
		return out
	}
	join := func(xs ...[]saidAt) (out []saidAt) {
		for _, x := range xs {
			out = append(out, x...)
		}
		return out
	}
	day := int64(24 * 3600e3)
	// 剛好隔 30 分鐘還算同一次，超過就斷開
	if p := longestSpree(run(at, 12, SpreeGap, true)); p == nil || p.N != 12 || p.Mine != 6 || p.Lasted() != 330 {
		t.Errorf("隔 30 分鐘要接起來：%+v", p)
	}
	if p := longestSpree(run(at, 12, SpreeGap+time.Second, true)); p != nil {
		t.Errorf("隔超過 30 分鐘不能接起來：%+v", p)
	}
	// 太少則、只有一邊在說的不算；最長看時間，不是看則數
	if p := longestSpree(run(at, SpreeLeast-1, time.Minute, true)); p != nil {
		t.Errorf("太少也算了：%+v", p)
	}
	if p := longestSpree(run(at, 50, time.Minute, false)); p != nil {
		t.Errorf("只有一個人在說也算了：%+v", p)
	}
	p := longestSpree(join(run(at, 40, 10*time.Second, true), run(at+day, 12, 5*time.Minute, true)))
	if p == nil || p.From != at+day || p.N != 12 {
		t.Errorf("要挑聊最久的那次：%+v", p)
	}
}

func TestLongTally(t *testing.T) {
	long := "這是一段很長的話，用來看看有沒有超過四十個字，要多打幾個字才會超過門檻喔喔喔喔喔"
	var l longTally
	for _, s := range []string{"好", long, long + "\n第二段", long + "\n- 第一件\n- 第二件"} {
		l.add(defaultLang(), s)
	}
	if x := l.done(); x.Texts != 4 || x.N != 3 || x.Lines != 2 || x.Items != 1 || x.Len < LongChars {
		t.Errorf("長訊息算錯：%+v", x)
	}
}

func TestBeat(t *testing.T) {
	var c beatCount
	for _, s := range []string{"好啦", "你在幹嘛", "走嗎？", "我到了，你呢。", "這是一句比六個字還要長很多的話"} {
		c.add(defaultLang(), s)
	}
	if c.short != 4 || c.ask != 1 || c.end != 4 || c.punct != 1 {
		t.Errorf("節奏算錯：%+v", c)
	}
}
