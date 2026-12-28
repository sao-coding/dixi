package guitest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dixi/gui/app"
	"dixi/internal/tonetest"
)

// ServersReady 是一對一、群組、伺服器都有的人。
func ServersReady(t *testing.T) *Rig {
	t.Helper()
	r, dir, _ := Ready(t)
	if err := tonetest.WriteGroups(dir); err != nil {
		t.Fatal(err)
	}
	if err := tonetest.WriteServers(dir); err != nil {
		t.Fatal(err)
	}
	r.App.Analyze([]string{filepath.Join(dir, "instagram-groups"), filepath.Join(dir, "discord-groups"), filepath.Join(dir, "discord-servers")}, nil)
	r.Idle()
	r.App.Analyze(nil, func() error { return r.App.Core.SetMe("discord", tonetest.DiscordMe) })
	r.Idle()
	r.App.Page.Set("tone")
	r.App.Tab.Set(4)
	r.Win.Advance(400 * time.Millisecond)
	return r
}

// Spot 等現在選的頻道算好。
func (r *Rig) Spot() *app.ServerSpot {
	r.Helper()
	g := r.App.Server
	r.Wait("頻道算好", func() bool { x := g.Got.Peek(); return x != nil && x.Key == g.Key() && !r.App.Calc.Peek() })
	if x := g.Got.Peek(); x.Err != "" || x.Spot == nil {
		r.Fatalf("沒算出來：%s", x.Err)
	}
	return g.Got.Peek()
}

// Scroll 捲右邊的內容。
func (r *Rig) Scroll(y float32) {
	r.App.Server.Body.ScrollTo(0, y)
	r.Win.Advance(1300 * time.Millisecond)
}

// YearRig 是讀好三年虛構紀錄、打開年度回顧的程式。
func YearRig(t *testing.T) *Rig {
	dir := t.TempDir()
	if err := tonetest.WriteYears(dir); err != nil {
		t.Fatal(err)
	}
	r := Start(t, dir)
	r.App.Analyze([]string{filepath.Join(dir, "facebook-years"), filepath.Join(dir, "instagram-years")}, nil)
	r.Idle()
	r.Click("回顧")
	r.Year(2025)
	return r
}

func (r *Rig) Year(y int) {
	r.Helper()
	r.Wait("算好那一年", func() bool { g := r.App.Annual.Got.Peek(); return g != nil && g.Year == y })
}

func WriteTopicsGroup(dir string) error {
	enc := func(s string) string {
		var b strings.Builder
		for _, c := range []byte(s) {
			b.WriteRune(rune(c))
		}
		return b.String()
	}
	type msg map[string]any
	var ms []msg
	base := time.Date(2025, 4, 1, 12, 0, 0, 0, time.Local)
	push := func(t time.Time, who, text string) {
		ms = append([]msg{{"sender_name": enc(who), "timestamp_ms": t.UnixMilli(), "content": enc(text)}}, ms...)
	}
	for d := range 20 {
		day := base.Add(time.Duration(d) * 24 * time.Hour)
		// 你開話題，大家在 2 分鐘內接話
		push(day, tonetest.Me, fmt.Sprintf("第%d天中午吃什麼", d))
		push(day.Add(2*time.Minute), "阿文", fmt.Sprintf("第%d天吃牛肉麵", d))
		push(day.Add(3*time.Minute), "小晴", fmt.Sprintf("我也吃第%d天", d))
		push(day.Add(4*time.Minute), tonetest.Me, fmt.Sprintf("走啊第%d天", d))
		// 45 分鐘後你再開一個話題：前 3 天沒人接（最後留 3 則沒人接例子）
		t2 := day.Add(45 * time.Minute)
		push(t2, tonetest.Me, fmt.Sprintf("有人要看電影嗎第%d場", d))
		if d >= 3 {
			push(t2.Add(3*time.Minute), "阿文", fmt.Sprintf("看哪部%d", d))
		}
		// 再隔 90 分鐘阿文開話題，大家都接
		t3 := day.Add(135 * time.Minute)
		push(t3, "阿文", fmt.Sprintf("晚上去跑步第%d次", d))
		push(t3.Add(90*time.Second), "小晴", fmt.Sprintf("幾點集合%d", d))
		push(t3.Add(120*time.Second), tonetest.Me, fmt.Sprintf("八點操場%d", d))
	}
	ps := []msg{{"name": enc("阿文")}, {"name": enc("小晴")}, {"name": enc(tonetest.Me)}}
	b, err := json.Marshal(msg{"title": enc("美食電影群"), "participants": ps, "messages": ms})
	if err != nil {
		return err
	}
	out := filepath.Join(dir, "instagram-topics", "your_instagram_activity", "messages", "inbox", "foodmovie_1")
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(out, "message_1.json"), b, 0o644)
}
