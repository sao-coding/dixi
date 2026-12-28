package tone_test

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

// again 是不用產品的計算函式，直接從訊息一則一則重算出來的數字。
func again(cs []*chat.Conv, since int64) (p tone.Person) {
	type side struct {
		sizes             []int
		emoji, runs, many int
		gaps              []int
	}
	var all [2]side
	of := func(me bool) *side {
		if me {
			return &all[0]
		}
		return &all[1]
	}
	var every []int64 // 所有帳號的時間，看是不是真的隔很久沒講話
	for _, c := range cs {
		for _, m := range c.Msgs {
			if m.Kind != chat.System {
				every = append(every, m.T)
			}
		}
	}
	const hour = 3600e3
	starts, opens := 0, 0
	for _, c := range cs {
		run := 0 // 連著講的這一段有幾則文字
		var old chat.Msg
		end := func() {
			if x := of(old.Me); run > 0 {
				x.runs++
				if run > 1 {
					x.many++
				}
			}
		}
		counting := false
		for _, m := range c.Msgs {
			if m.Kind == chat.System {
				continue
			}
			gap := m.T - old.T
			long := old.T == 0 || gap >= 6*hour
			if long || m.Who != old.Who || gap >= hour/12 {
				end()
				run, counting = 0, m.T >= since
				switch {
				case !counting:
				case long:
					if !slices.ContainsFunc(every, func(t int64) bool { return t < m.T && m.T-t < 6*hour }) {
						opens++
						if m.Me {
							starts++
						}
					}
				case m.Me != old.Me: // 回的是對方，不是自己隔幾分鐘又補一句
					of(m.Me).gaps = append(of(m.Me).gaps, int(gap/1000))
				}
			}
			if old = m; m.Kind == chat.Text && counting {
				run++
				x := of(m.Me)
				x.sizes = append(x.sizes, len([]rune(m.Text)))
				if strings.ContainsFunc(m.Text, func(r rune) bool {
					return r >= 0x1F300 && r <= 0x1FAFF || r >= 0x2600 && r <= 0x27BF || r == 0x2B50 || r == 0x2B55
				}) {
					x.emoji++
				}
			}
		}
		end()
	}
	per := func(a, b int) float64 { return math.Round(float64(a)/float64(max(b, 1))*1000) / 10 }
	mean := func(v []int) float64 {
		slices.Sort(v)
		n, sum := len(v)-len(v)/20, 0
		for _, x := range v[:n] {
			sum += x
		}
		return math.Round(float64(sum)/float64(max(n, 1))*10) / 10
	}
	mid := func(v []int) int {
		if len(v) < 10 || cs[0].Room() {
			return -1
		}
		slices.Sort(v)
		return v[len(v)/2]
	}
	a, b := &all[0], &all[1]
	p = tone.Person{Mine: len(a.sizes), Theirs: len(b.sizes), Len: mean(a.sizes), Burst: per(a.many, a.runs), Emoji: per(a.emoji, len(a.sizes)), Wait: mid(a.gaps), Start: -1}
	p.Mate.TheirLen, p.Mate.TheirBurst, p.Mate.TheirWait = mean(b.sizes), per(b.many, b.runs), mid(b.gaps)
	if opens >= 10 && !cs[0].Room() {
		p.Start = per(starts, opens)
	}
	return p
}

// verify 把每個人的每一欄都跟重算的比，回傳每一欄有幾個人不一樣。
func verify(lib *chat.Library, r *tone.Result) map[string]int {
	convs, bad := map[string][]*chat.Conv{}, map[string]int{}
	for _, c := range lib.Convs {
		if !c.Off && c.Relation != chat.Private && lib.Me[c.Source] != "" {
			convs[c.Person] = append(convs[c.Person], c)
		}
	}
	for _, p := range r.Stats.People {
		g := again(convs[p.ID], r.Since)
		for name, same := range map[string]bool{
			"則數": p.Mine == g.Mine && p.Theirs == g.Theirs, "字數": p.Len == g.Len && p.Mate.TheirLen == g.Mate.TheirLen,
			"連發": p.Burst == g.Burst && p.Mate.TheirBurst == g.Mate.TheirBurst, "emoji": p.Emoji == g.Emoji,
			"先開口": p.Start == g.Start, "你多久回": p.Wait == g.Wait, "對方多久回": p.Mate.TheirWait == g.Mate.TheirWait,
		} {
			if !same {
				bad[name]++
			}
		}
	}
	return bad
}

func TestRecount(t *testing.T) {
	d := t.TempDir()
	for _, f := range []func(string) error{tonetest.WriteFixture, tonetest.WriteSealed, tonetest.WriteDiscord, tonetest.WriteGroups} {
		if err := f(d); err != nil {
			t.Fatal(err)
		}
	}
	for _, y := range []int{2, 5, tone.AllYears} {
		lib, err := chat.Load([]string{d}, map[string]string{"discord": "小測（tester_01）"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		a, b := find(lib, "instagram", "王大明"), find(lib, chat.SealedSource, "王大明")
		lib.Assign(map[string]chat.Who{a.ID: {Person: a.Person}, b.ID: {Person: a.Person}})
		r, err := tone.Analyze(lib, tone.Options{Years: y})
		if err != nil {
			t.Fatal(err)
		}
		if bad := verify(lib, r); len(bad) > 0 {
			t.Errorf("%d 年對不起來：%v", y, bad)
		}
		room := r.Stats.People[slices.IndexFunc(r.Stats.People, func(p tone.Person) bool { return p.Name == "測試伺服器" })]
		if !room.Room || room.Start != -1 || room.Wait != -1 || room.Mate.TheirWait != -1 {
			t.Errorf("伺服器不該有兩個人之間才有的數字：%+v", room)
		}
	}
}

// talk 照「誰、幾秒後、說什麼」排出一個對話。
func talk(id string, from int64, lines ...chat.Msg) *chat.Conv {
	c := &chat.Conv{ID: id, Source: "x", Title: "甲", People: []string{"me", "甲"}}
	for _, m := range lines {
		from += m.T * 1000
		m.T = from
		c.Msgs = append(c.Msgs, m)
	}
	return c
}

// persons 分析這幾個對話。編號前三個字一樣的，是同一個人的不同帳號。
func persons(t *testing.T, cs ...*chat.Conv) []tone.Person {
	t.Helper()
	lib := &chat.Library{Convs: cs}
	lib.Settle(map[string]string{"x": "me"})
	of := map[string]chat.Who{}
	for _, c := range cs {
		of[c.ID] = chat.Who{Person: c.ID[:3]}
	}
	lib.Assign(of)
	r, err := tone.Analyze(lib, tone.Options{Years: tone.AllYears})
	if err != nil {
		t.Fatal(err)
	}
	return r.Stats.People
}

func TestPersonNumbers(t *testing.T) {
	var ms []chat.Msg
	add := func(who string, after int64, text string) { ms = append(ms, chat.Msg{Who: who, T: after, Text: text}) }
	word := func(i int) string { return string([]rune{'一' + rune(i), '丁' + rune(i%50), '丙'}) }
	for i := range 60 {
		add("甲", 86400, "在嗎"+word(i))
		add("me", 30, word(i))
		add("甲", 30, "去不去"+word(i))
		add("me", 30, word(i+100))
		add("me", 3000, word(i+200)) // 自己隔 50 分鐘又補一句，這不是回覆
		add("me", 3000, word(i+300))
		add("me", 3000, word(i+400))
	}
	ms[len(ms)-1].Text = strings.Repeat("一篇很長的文章", 700)
	p := persons(t, talk("x:1", 1e12, ms...))[0]
	if p.Wait != 30 || p.Mate.TheirWait != 30 {
		t.Errorf("都是 30 秒回，卻算成你 %d 秒、對方 %d 秒", p.Wait, p.Mate.TheirWait)
	}
	if p.Len != 3 {
		t.Errorf("一篇長文把平均字數拉到 %v", p.Len)
	}
	if p.Start != 0 {
		t.Errorf("都是對方先開口，卻說你佔 %v%%", p.Start)
	}

	// 合併的人：剛在另一個帳號聊過，就不算重新開口
	var other []chat.Msg
	for i := range 60 {
		other = append(other, chat.Msg{Who: "me", T: 86400 + min(int64(i), 1)*9090, Text: "換這邊講" + word(i)})
	}
	if q := persons(t, talk("x:1", 1e12, ms...), talk("x:1b", 1e12+3600e3, other...))[0]; q.Start != 0 {
		t.Errorf("剛在另一個帳號聊過，卻算成你先開口 %v%%", q.Start)
	}

	// 對方從來沒回過，就說不知道，不要寫成 0 秒
	var alone []chat.Msg
	for i := range 25 {
		alone = append(alone, chat.Msg{Who: "me", T: 86400, Text: word(i)})
	}
	if q := persons(t, talk("x:1", 1e12, ms...), talk("x:2", 1e12, alone...))[1]; q.Mine != 25 || q.Wait != -1 || q.Mate.TheirWait != -1 || q.Mate.Alike != -1 || q.Start != 100 {
		t.Errorf("沒有回覆過的人：%+v", q)
	}
}

// TestRealCheck 拿真的匯出驗算，只印彙總。TONE_CHECK="路徑;路徑" go test -run TestRealCheck -v
func TestRealCheck(t *testing.T) {
	v := os.Getenv("TONE_CHECK")
	if v == "" {
		t.Skip("沒有設定 TONE_CHECK")
	}
	var paths []string
	for _, p := range strings.Split(v, ";") {
		paths = append(paths, filepath.FromSlash(p))
	}
	lib, err := chat.Load(paths, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if c := lib.Candidates["discord"]; len(c) > 0 {
		lib.Settle(map[string]string{"discord": c[0]})
		lib.Quiet(chat.Mute{})
	}
	of, first := map[string]chat.Who{}, map[string]*chat.Conv{}
	for _, c := range lib.Convs { // 不同平台同名的，當作合併過的人
		if c.Group || c.Server() || len([]rune(c.Title)) < 2 || strings.Contains(c.Title, "使用者") {
			continue
		}
		if o := first[c.Title]; o == nil {
			first[c.Title] = c
		} else if o.Source != c.Source {
			of[o.ID] = chat.Who{Person: o.Person, Name: o.Title}
			of[c.ID] = of[o.ID]
		}
	}
	lib.Assign(of)
	for _, y := range []int{2, 5, tone.AllYears} {
		r, err := tone.Analyze(lib, tone.Options{Years: y})
		if err != nil {
			t.Fatal(err)
		}
		if bad := verify(lib, r); len(bad) > 0 {
			t.Errorf("%d 年對不起來：%v", y, bad)
		}
		var alike []float64
		noWait, noStart, few := 0, 0, 0
		diffs := map[int]int{}
		for _, p := range r.Stats.People {
			if p.Mate.Alike >= 0 {
				alike = append(alike, p.Mate.Alike)
				diffs[len(p.Mate.Diffs)]++
			}
			if p.Wait < 0 || p.Mate.TheirWait < 0 {
				noWait++
			}
			if p.Start < 0 {
				noStart++
			}
			if p.Theirs < 20 {
				few++
			}
		}
		slices.Sort(alike)
		n := len(alike)
		t.Logf("%d 年：%d 人，像不像 %d 人 %v～%v～%v；差異項數 %v；不知道多久回 %d、不知道誰先開口 %d、對方不到 20 則 %d；整體回覆 %d／%d 秒", y, len(r.Stats.People), n, alike[0], alike[n/2], alike[n-1], diffs, noWait, noStart, few, r.Stats.WaitMe, r.Stats.WaitOthers)
	}
}
