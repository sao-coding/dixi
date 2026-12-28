package tone_test

import (
	"math"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

func on(y, m, d, h int) int64 {
	return time.Date(y, time.Month(m), d, h, 0, 0, 0, time.Local).UnixMilli()
}

// solo 是一份一對一，說話的時間由 ts 給，你和對方輪流。
func solo(person, source string, ts ...int64) *chat.Conv {
	c := &chat.Conv{ID: source + "/" + person, Source: source, Title: person, Person: person, Name: person, People: []string{person, "我"}}
	for i, t := range ts {
		m := chat.Msg{Who: person, T: t, Text: "嗨"}
		if i%2 == 1 {
			m.Who, m.Me = "我", true
		}
		c.Msgs = append(c.Msgs, m)
	}
	return c
}

func every(from int64, days, n int) (out []int64) {
	for i := range n {
		out = append(out, from+int64(i*days)*86400e3)
	}
	return out
}

func TestJourneyFixture(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteJourney(dir); err != nil {
		t.Fatal(err)
	}
	lib, err := chat.Load([]string{dir + "/facebook-journey", dir + "/instagram-journey"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	id := ""
	for _, c := range lib.Convs { // 合併兩個帳號
		if c.Title == "沈一帆" {
			id = c.Person
		}
	}
	for _, c := range lib.Convs {
		if c.Title == "一帆風順" {
			c.Person = id
		}
	}
	j := tone.JourneyOf(lib, id)
	if j.First.Me || j.First.T != time.Date(2018, 3, 10, 21, 4, 0, 0, time.Local).UnixMilli() || j.Early {
		t.Errorf("第一則不對：%+v", j.First)
	}
	if q := j.Quiet; q == nil || q.Days != tone.DaysBetween(on(2020, 2, 1, 0), on(2020, 8, 27, 0)) || !q.Me || j.Unsure != nil {
		t.Errorf("沉默不對：%+v %+v", j.Quiet, j.Unsure)
	}
	if m := time.UnixMilli(j.At[j.Best]); m.Year() != 2022 || m.Month() != time.July {
		t.Errorf("最熱鬧的是 %v", m)
	}
	if len(j.At) != len(j.Mine) || len(j.At) != len(j.Theirs) || j.Opens < 100 {
		t.Errorf("%d %d %d，開口 %d 次", len(j.At), len(j.Mine), len(j.Theirs), j.Opens)
	}
}

func TestJourneyGaps(t *testing.T) {
	fb := every(on(2020, 1, 1, 12), 3, 30) // 到 2020/3/28
	for _, x := range []struct {
		name          string
		convs         []*chat.Conv
		quiet, unsure bool
		days          int
	}{
		{"換平台那段另一個平台有在聊", []*chat.Conv{solo("甲", "facebook", fb...), solo("甲", "instagram", every(on(2020, 3, 29, 12), 3, 200)...)}, false, false, 0},
		{"Messenger 換到加密聊天", []*chat.Conv{solo("甲", "facebook", fb...), solo("乙", "facebook", on(2021, 1, 1, 0)), solo("甲", chat.SealedSource, every(on(2020, 8, 1, 12), 3, 30)...)}, true, false, 126},
		{"IG 的紀錄從中間才開始", []*chat.Conv{solo("甲", "facebook", fb...), solo("乙", "facebook", on(2022, 1, 1, 0)), solo("甲", "instagram", every(on(2020, 8, 1, 12), 3, 30)...)}, false, true, 126},
		{"IG 早就有紀錄", []*chat.Conv{solo("甲", "facebook", fb...), solo("乙", "facebook", on(2022, 1, 1, 0)), solo("丙", "instagram", on(2019, 1, 1, 0)), solo("甲", "instagram", every(on(2020, 8, 1, 12), 3, 30)...)}, true, false, 126},
		{"Messenger 只匯出到一半", []*chat.Conv{solo("甲", "facebook", fb...), solo("甲", "instagram", append(every(on(2020, 1, 2, 12), 3, 30), every(on(2020, 9, 1, 12), 3, 9)...)...)}, false, true, 156},
		{"LINE 別的聊天有紀錄也不算", []*chat.Conv{solo("甲", chat.LineSource, fb...), solo("乙", chat.LineSource, on(2024, 1, 1, 0)), solo("甲", "instagram", append(every(on(2020, 1, 2, 12), 3, 30), every(on(2020, 9, 1, 12), 3, 9)...)...)}, false, true, 156},
		{"沒有匯入加密聊天", []*chat.Conv{solo("甲", "facebook", every(on(2023, 1, 1, 12), 3, 80)...), solo("乙", "facebook", on(2025, 1, 1, 0)), solo("甲", "instagram", append(every(on(2023, 1, 2, 12), 3, 80), every(on(2024, 3, 1, 12), 3, 9)...)...)}, false, true, 187},
		{"太少不說", []*chat.Conv{solo("甲", "facebook", on(2020, 1, 1, 0), on(2021, 1, 1, 0))}, false, false, 0},
	} {
		j := tone.JourneyOf((&chat.Library{Convs: x.convs}), "甲")
		q := j.Quiet
		if x.unsure {
			q = j.Unsure
		}
		if (j.Quiet != nil) != x.quiet || (j.Unsure != nil) != x.unsure || q != nil && q.Days != x.days {
			t.Errorf("%s：沉默 %+v，不確定 %+v", x.name, j.Quiet, j.Unsure)
		}
	}
}

func TestJourneyFirst(t *testing.T) {
	c := solo("甲", "facebook", every(on(2020, 1, 1, 12), 1, 40)...)
	c.Msgs[0].Kind = chat.System // 自動回覆、使用者屏蔽的
	c.Msgs[1].Kind, c.Msgs[1].Pic = chat.Media, chat.Call
	c.Msgs[2].Kind, c.Msgs[2].Pic, c.Msgs[2].Text = chat.Media, chat.Sticker, ""
	j := tone.JourneyOf((&chat.Library{Convs: []*chat.Conv{c}}), "甲")
	if j.First.T != c.Msgs[2].T || j.First.What != "貼圖" || j.N != 38 || !j.Early || j.Opens != 39 {
		t.Errorf("%+v", j)
	}
	if tone.JourneyOf((&chat.Library{Convs: []*chat.Conv{c}}), "沒有這個人") != nil {
		t.Error("沒有這個人")
	}
}

func TestRanks(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteJourney(dir); err != nil {
		t.Fatal(err)
	}
	lib, err := chat.Load([]string{dir + "/facebook-journey"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	id := ""
	for _, c := range lib.Convs {
		if c.Title == "宵夜團" {
			id = c.Person
		}
	}
	r := tone.RanksOf(lib, id, 0)
	// 200 天裡有 80 晚，前後都說話也只算一晚一天
	if n := r.Night[0]; n.Name != "夜貓子" || n.N != 80 || n.Days != 200 || math.Abs(n.Share()-40) > 0.01 {
		t.Errorf("熬夜：%+v", r.Night)
	}
	if len(r.Quiet) != 1 || r.Quiet[0].Name != "老張" || r.Left != 1 || r.Quiet[0].N != 160 {
		t.Errorf("潛水：%+v，退出 %d", r.Quiet, r.Left)
	}
	ok := false
	for _, p := range r.Pairs {
		ok = ok || p.Name == "阿凱" && p.To.Name == "小美" && float64(p.To.N) > p.Usual*1.2
	}
	if !ok {
		t.Errorf("接話：%+v", r.Pairs)
	}
	if tone.RanksOf(lib, "沒有", 0) != nil {
		t.Error("沒有這個群組")
	}
}

// 頻道分開看：同一時間在別的頻道說話不算接話；關掉的頻道不算。話多的人不會因此變成大家都特別愛接。
func TestRanksChannels(t *testing.T) {
	ch := func(id string, who ...string) *chat.Conv {
		c := &chat.Conv{ID: "discord:1/" + id, Source: chat.DiscordSource, Person: "群"}
		for i := range 300 {
			w := who[(i*i+i/3)%len(who)]
			c.Msgs = append(c.Msgs, chat.Msg{Who: w, T: on(2024, 1, 1, 12) + int64(i)*60e3, Text: "嗨"})
		}
		return c
	}
	a, b, off := ch("a", "甲", "甲甲（x）", "乙"), ch("b", "丙"), ch("c", "丁", "戊")
	off.Off = true
	r := tone.RanksOf((&chat.Library{Convs: []*chat.Conv{a, b, off}}), "群", 0)
	for _, p := range r.Pairs {
		if p.Name == "丙" || p.To.Name == "丙" || p.Name == "丁" {
			t.Errorf("不該接到別的頻道：%+v", p)
		}
	}
	// 「多」說了一大半的話，其他人輪流接他，誰都不特別
	c := &chat.Conv{ID: "discord:1/d", Source: chat.DiscordSource, Person: "群"}
	for i := range 900 {
		w := "多"
		if i%2 == 1 {
			w = []string{"一", "二", "三"}[i/2%3]
		}
		c.Msgs = append(c.Msgs, chat.Msg{Who: w, T: on(2024, 1, 1, 12) + int64(i)*60e3, Text: "嗨"})
	}
	if r = tone.RanksOf((&chat.Library{Convs: []*chat.Conv{c}}), "群", 0); len(r.Pairs) != 0 || r.Even != 4 {
		t.Errorf("只是話多：%+v", r)
	}
}
