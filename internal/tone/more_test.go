package tone_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
	"dixi/internal/voice"
)

func both(t *testing.T) *chat.Library {
	d := t.TempDir()
	if err := tonetest.WriteFixture(d); err != nil {
		t.Fatal(err)
	}
	if err := tonetest.WriteSealed(d); err != nil {
		t.Fatal(err)
	}
	lib, err := chat.Load([]string{filepath.Join(d, "instagram-test"), filepath.Join(d, "messenger-sealed")}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return lib
}

func find(lib *chat.Library, source, title string) *chat.Conv {
	i := slices.IndexFunc(lib.Convs, func(c *chat.Conv) bool { return c.Source == source && c.Title == title })
	if i < 0 {
		return nil
	}
	return lib.Convs[i]
}

func TestSealed(t *testing.T) {
	lib := both(t)
	if lib.Me[chat.SealedSource] != "測試本人" {
		t.Errorf("認錯人：%v", lib.Me)
	}
	c := find(lib, chat.SealedSource, "王大明")
	if c == nil || len(c.Msgs) != 240 {
		t.Fatalf("加密聊天沒有讀到：%+v", c)
	}
	if c.Msgs[0].Text != "晚上打球嗎" || c.Msgs[0].Me || c.Msgs[4].Text != "café 門口集合" { // 正常的重音字不能被當成亂碼
		t.Errorf("順序或文字不對：%+v", c.Msgs[:5])
	}
	if c.Msgs[5].Kind != chat.Media || c.Msgs[5].Pic != chat.Photo {
		t.Errorf("照片沒認出來：%+v", c.Msgs[5])
	}
	if g := find(lib, chat.SealedSource, "球隊"); g == nil || !g.Group {
		t.Error("群組沒認出來")
	}
}

func TestPeople(t *testing.T) {
	lib := both(t)
	ig, fb, gong := find(lib, "instagram", "王大明"), find(lib, chat.SealedSource, "王大明"), find(lib, chat.SealedSource, "阿公")
	n := len(ig.Msgs) + len(fb.Msgs)
	of := map[string]chat.Who{
		ig.ID: {Person: ig.Person, Relation: chat.Friend}, fb.ID: {Person: ig.Person, Name: "王大明", Relation: chat.Friend},
		gong.ID: {Person: gong.Person, Relation: chat.Family},
	}
	lib.Assign(of)
	r, err := tone.Analyze(lib, tone.Options{})
	if err != nil {
		t.Fatal(err)
	}
	same := 0
	for _, p := range r.Stats.People {
		if p.Name == "王大明" {
			same++
			if p.Mine+p.Theirs > n || p.Mine+p.Theirs < n/2 {
				t.Errorf("合併後的則數不對：%d", p.Mine+p.Theirs)
			}
		}
	}
	if same != 1 {
		t.Errorf("合併後還有 %d 個王大明", same)
	}
	// 分開看家人和朋友
	fam := r.Only(chat.Family)
	if fam == nil || r.Only(chat.Work) != nil {
		t.Fatal("關係沒有分開算")
	}
	dot := func(p tone.Profile) float64 { return p.Rates[0].Me }
	if fam.Profile.Rates[0].Name != "句號" || dot(fam.Profile) < 90 || dot(r.Profile) > 30 {
		t.Errorf("對家人的句號 %v，全部 %v", dot(fam.Profile), dot(r.Profile))
	}
	b := voice.Brief{Profile: r.Profile, Examples: r.Examples, Rel: map[string]tone.Profile{chat.Family: fam.Profile}}
	if s := voice.SkillPrompt(b); strings.Contains(s, "我對不同的人講話的差別") != (fam.Profile.Mine >= tone.Enough) {
		t.Errorf("樣本 %d 則時寫錯了", fam.Profile.Mine)
	}
	fam.Profile.Mine = tone.Enough
	b.Rel[chat.Family] = fam.Profile
	if s := voice.SkillPrompt(b); !strings.Contains(s, "- 對家人（200 則）") || !strings.Contains(s, "依對象調整") {
		t.Error("沒有寫對家人的差別")
	}
	// 群組只算用字，不進範例
	if r.Profile.Group == 0 {
		t.Error("群組沒有算進用字")
	}
	for _, p := range append(r.Examples, r.Questions...) {
		if p.Partner == "球隊" {
			t.Error("群組跑進範例了")
		}
	}
	if len(r.Stats.Pics) == 0 || r.Stats.Pics[0].Name != "照片" || r.Stats.Pics[0].Me <= 0 {
		t.Errorf("照片比例：%v", r.Stats.Pics)
	}
	// 私密的整段不用
	of[gong.ID] = chat.Who{Person: gong.Person, Relation: chat.Private}
	lib.Assign(of)
	if r, err = tone.Analyze(lib, tone.Options{}); err != nil {
		t.Fatal(err)
	}
	for _, p := range append(r.Examples, r.Questions...) {
		if p.Partner == "阿公" {
			t.Error("私密的對話還在")
		}
	}
	if slices.ContainsFunc(r.Stats.People, func(p tone.Person) bool { return p.Name == "阿公" }) {
		t.Error("私密的人還在統計裡")
	}
}

// 兩份匯出有重疊時，合併後只能算一次。
func TestOverlap(t *testing.T) {
	lib := both(t)
	a := find(lib, chat.SealedSource, "王大明")
	twin := *a
	twin.ID, twin.Msgs = "facebook:inbox/x", slices.Clone(a.Msgs[:100])
	lib.Convs = append(lib.Convs, &twin)
	lib.Assign(map[string]chat.Who{a.ID: {Person: "x"}, twin.ID: {Person: "x"}})
	if len(twin.Msgs) != 0 || len(a.Msgs) != 240 {
		t.Errorf("重疊的沒有去掉：%d、%d", len(twin.Msgs), len(a.Msgs))
	}
}

func TestSomeoneElse(t *testing.T) {
	lib := both(t)
	who := find(lib, "instagram", "林小華")
	as := lib.As(who.Person)
	r, err := tone.Analyze(as, tone.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if as.Me["instagram"] != "林小華" || len(r.Stats.People) != 1 || r.Stats.People[0].Name != "測試本人" {
		t.Errorf("角色沒有換過來：%v %+v", as.Me, r.Stats.People)
	}
	if lib.Me["instagram"] != "測試本人" || who.Msgs[0].Me == as.Convs[0].Msgs[0].Me {
		t.Error("動到原本的紀錄了")
	}
	if len(r.Examples) < 10 {
		t.Errorf("只有一個對象時範例太少：%d", len(r.Examples))
	}
}

func TestPins(t *testing.T) {
	lib := both(t)
	r, _ := tone.Analyze(lib, tone.Options{})
	sp := tone.Pairs(lib, tone.Options{})
	train, test := sp.Train, sp.Test
	used := map[string]bool{}
	var old []string
	for _, p := range r.Examples {
		used[p.ID] = true
		old = append(old, p.ID)
	}
	pin := train[slices.IndexFunc(train, func(p tone.Pair) bool { return !used[p.ID] })]
	r2, _ := tone.Analyze(lib, tone.Options{Pins: []string{pin.ID, test[0].ID}, Examples: old})
	got := map[string]bool{}
	for _, p := range r2.Examples {
		got[p.ID] = true
	}
	if !got[pin.ID] || got[test[0].ID] {
		t.Error("自己加的沒有進去，或考題混進範例")
	}
	for _, id := range old {
		if !got[id] {
			t.Error("重算後原本的範例不見了")
		}
	}
	// 每個情境都要有，而且不能都是同一句
	kinds := map[string]int{}
	for _, p := range r.Examples {
		kinds[p.Situation]++
	}
	if len(kinds) < 4 {
		t.Errorf("情境太少：%v", kinds)
	}
}

func TestRecall(t *testing.T) {
	sp := tone.Pairs(both(t), tone.Options{})
	train, test := sp.Train, sp.Test
	x := voice.NewIndex(train)
	got := x.Find("那火鍋怎樣", 5)
	if len(got) == 0 || !strings.Contains(strings.Join(got[0].Context[len(got[0].Context)-1].Msgs, ""), "火鍋") {
		t.Errorf("找到的不像：%+v", got)
	}
	exam := map[string]bool{}
	for _, p := range test {
		exam[p.ID] = true
	}
	for _, p := range got {
		if exam[p.ID] {
			t.Error("考題跑進參考了")
		}
	}
	if s := voice.RecallText(got, nil, []chat.Mask{{Word: "火鍋", Label: "［某事］"}}); strings.Contains(s, "火鍋") || !strings.Contains(s, "相近的往來：") || strings.Contains(s, "平常的往來：") || !strings.Contains(s, "對方：") {
		t.Error(s)
	}
	if got := x.Find("量子糾纏", 5); len(got) != 0 || voice.RecallText(got, nil, nil) != "" {
		t.Error("沒有像的還硬湊")
	}
	// Mix 也不會挑到考題，且同一句重算結果一樣
	m1 := x.Mix("那火鍋怎樣", chat.Friend, 3, 10, nil)
	m2 := x.Mix("那火鍋怎樣", chat.Friend, 3, 10, nil)
	if len(m1) != len(m2) {
		t.Fatalf("重算數量不同：%d vs %d", len(m1), len(m2))
	}
	for i := range m1 {
		if m1[i].ID != m2[i].ID {
			t.Errorf("第 %d 則重算結果不同：%s vs %s", i, m1[i].ID, m2[i].ID)
		}
		if exam[m1[i].ID] {
			t.Error("考題跑進 Mix 了")
		}
	}
	if ps := voice.Search(train, "鹽當成糖", 5); len(ps) == 0 || ps[0].T < ps[len(ps)-1].T {
		t.Error("搜尋找不到，或沒有新的在前")
	}
	var b bytes.Buffer
	if err := voice.WriteTraining(&b, train, []chat.Mask{{Word: "火鍋", Label: "［某事］"}}); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(b.String()), "\n")
	if len(lines) != len(train) {
		t.Errorf("%d 組寫成 %d 行", len(train), len(lines))
	}
	for _, l := range lines {
		var v struct {
			Messages []struct{ Role, Content string }
		}
		if err := json.Unmarshal([]byte(l), &v); err != nil {
			t.Fatal(err)
		}
		ms := v.Messages
		if len(ms) < 3 || ms[0].Role != "system" || ms[1].Role != "user" || ms[len(ms)-1].Role != "assistant" {
			t.Fatalf("角色順序不對：%v", ms)
		}
		for i := 2; i < len(ms); i++ {
			if ms[i].Role == ms[i-1].Role {
				t.Fatalf("同一個角色連著兩次：%v", ms)
			}
		}
	}
	for _, bad := range []string{"火鍋", "測試本人", "0912"} {
		if strings.Contains(b.String(), bad) {
			t.Errorf("訓練資料裡有 %q", bad)
		}
	}
}

func TestUnknown(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "message_1.json"), []byte(`{"participants":[{"name":"a"}],"messages":[{"sender_name":"a","timestamp_ms":1,"content":"x","new_thing":1},{"new_thing":2}]}`), 0o644)
	got, err := chat.Unknown([]string{d})
	if err != nil || len(got) != 1 || got[0] != (chat.Field{Name: "new_thing", N: 2}) {
		t.Error(got, err)
	}
}

// 刪掉的帳號沒有名字。沒指定過「你」的時候，不能把空白名字當成你。
func TestNamelessSender(t *testing.T) {
	d := filepath.Join(t.TempDir(), "facebook-x")
	for i, p := range []string{"甲", "乙", "丙"} {
		who, dir := p, filepath.Join(d, "messages", "inbox", fmt.Sprint(i))
		if i == 0 {
			who = ""
		}
		os.MkdirAll(dir, 0o755)
		b, _ := json.Marshal(map[string]any{"title": p, "participants": []map[string]string{{"name": who}, {"name": "me"}}, "messages": []map[string]any{
			{"sender_name": who, "timestamp_ms": 1, "content": "a"}, {"sender_name": "me", "timestamp_ms": 2, "content": "b"}}})
		os.WriteFile(filepath.Join(dir, "message_1.json"), b, 0o644)
	}
	for _, me := range []map[string]string{nil, {"facebook": ""}} {
		lib, err := chat.Load([]string{d}, me, nil)
		if err != nil {
			t.Fatal(err)
		}
		if lib.Me["facebook"] != "me" || slices.Contains(lib.Candidates["facebook"], "") {
			t.Errorf("你是「%s」，可以選 %q", lib.Me["facebook"], lib.Candidates["facebook"])
		}
	}
}

func TestDiscord(t *testing.T) {
	d := t.TempDir()
	if err := errors.Join(tonetest.WriteFixture(d), tonetest.WriteDiscord(d)); err != nil {
		t.Fatal(err)
	}
	load := func(me map[string]string) (*chat.Library, *tone.Result) {
		lib, err := chat.Load([]string{d}, me, nil)
		if err != nil {
			t.Fatal(err)
		}
		r, err := tone.Analyze(lib, tone.Options{Years: 5})
		if err != nil {
			t.Fatal(err)
		}
		return lib, r
	}
	src := func(r *tone.Result) tone.Source { return r.Sources[len(r.Sources)-1] }
	// 沒說哪個是你之前，完全不算
	lib, no := load(nil)
	if c := lib.Candidates["discord"]; lib.Me["discord"] != "" || len(c) != 3 || !slices.Contains(c, "小測（tester_01）") || !slices.Contains(c, "貓王（cat_two）") {
		t.Fatalf("%q %q", lib.Me["discord"], c)
	}
	if src(no).Name != "discord" || src(no).Used != 0 || src(no).Convs != 2 {
		t.Errorf("%+v", src(no))
	}
	_, r := load(map[string]string{"discord": "小測（tester_01）"})
	if src(r).Used != 200 || r.Stats.Total != no.Stats.Total+200 { // 兩個頻道各 50 天，每天兩則，指令不算
		t.Errorf("%+v，全部 %d 原本 %d", src(r), r.Stats.Total, no.Stats.Total)
	}
	n := 0
	for _, p := range append(r.Examples, r.Questions...) {
		if p.Source != "discord" {
			continue
		}
		n++
		if s := strings.Join(p.Reply, ""); p.Partner != "測試伺服器" || strings.Contains(s, "隔太久") || strings.Contains(s, "!play") {
			t.Errorf("%+v", p)
		}
		if !slices.ContainsFunc(p.Full, func(l chat.Line) bool { return l.Who == "貓王" }) {
			t.Error("看不出是誰說的")
		}
	}
	if n == 0 || n > (tone.NumExamples+tone.NumQuestions)/4+1 {
		t.Errorf("Discord 有 %d 段", n)
	}
	if k := slices.IndexFunc(r.Stats.People, func(p tone.Person) bool { return p.Name == "測試伺服器" }); k < 0 {
		t.Error("對象裡沒有伺服器")
	}
}

func TestYears(t *testing.T) {
	const day = int64(86400e3)
	c := &chat.Conv{ID: "x:1", Source: "x", Title: "甲", People: []string{"me", "甲"}}
	for d := range int64(8 * 365) {
		for i, w := range []string{"甲", "me", "甲", "me"} {
			c.Msgs = append(c.Msgs, chat.Msg{Who: w, T: 1e12 + d*day + int64(i)*20e3, Text: fmt.Sprintf("%c%c", '一'+rune(d%900), '丁'+rune(i))})
		}
	}
	lib := &chat.Library{Convs: []*chat.Conv{c}}
	lib.Settle(map[string]string{"x": "me"})
	// 紀錄是 2001 年 9 月到 2009 年 9 月。以前選過只看幾年的，更早的年份不採用；照年份算，不是滿幾個 365 天。
	for y, want := range map[int]int{2: 2008, 5: 2005, tone.AllYears: 2001} {
		since := tone.Pairs(lib, tone.Options{Years: y}).Since
		if got := time.UnixMilli(since).Year(); got != want {
			t.Errorf("選 %d 年，從 %d 年看起", y, got)
		}
	}
}

// 多加一份比較新的紀錄（例如 Messenger 加密聊天），原本算進來的訊息不能變少。
func TestNewerSourceKeepsOld(t *testing.T) {
	const day = int64(86400e3)
	start := int64(1609459200000) // 2021-01-01
	conv := func(src, who string, from, days int64) *chat.Conv {
		c := &chat.Conv{ID: src + ":" + who, Source: src, Title: who, People: []string{"me", who}}
		for i := range days {
			at := from + i*day
			for k := range 20 { // 量要夠多，不然程式會自己往前拿
				c.Msgs = append(c.Msgs, chat.Msg{Who: []string{who, "me"}[k%2], T: at + int64(k)*20e3, Text: fmt.Sprintf("第%d句%c", k, '一'+rune(i))})
			}
		}
		return c
	}
	count := func(cs ...*chat.Conv) (mine int, since int64) {
		lib := &chat.Library{Convs: cs}
		lib.Settle(nil)
		r, err := tone.Analyze(lib, tone.Options{Years: 5})
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range r.Stats.People {
			if p.Name == "甲" {
				mine = p.Mine
			}
		}
		return mine, r.Since
	}
	old := func() []*chat.Conv { // 甲的話都在五年前，那個平台最後一則是 2026-01-01
		return []*chat.Conv{conv("facebook", "甲", start+30*day, 200), conv("facebook", "乙", start+1800*day, 26)}
	}
	was, _ := count(old()...)
	if was != 2000 {
		t.Fatalf("加之前就只有 %d 則", was)
	}
	if now, _ := count(append(old(), conv(chat.SealedSource, "丙", start+1900*day, 200))...); now != was {
		t.Errorf("加了比較新的紀錄，甲從 %d 則變成 %d 則", was, now)
	}
	// 很久沒用的平台不會把範圍一直往回拉
	if _, since := count(conv("facebook", "甲", start-3000*day, 50), conv("instagram", "乙", start+1000*day, 300)); since < start-600*day {
		t.Errorf("範圍被舊平台拉到 %d 天前", (start-since)/day)
	}
}
