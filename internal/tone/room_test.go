package tone_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
	"dixi/internal/voice"
)

var discordMe = map[string]string{"discord": tonetest.DiscordMe}

// groups 讀進虛構的群組，with 是還要加上哪些。
func groups(t *testing.T, me map[string]string, with ...func(string) error) (*chat.Library, *tone.Result, error) {
	t.Helper()
	d := t.TempDir()
	for _, f := range append(with, tonetest.WriteGroups) {
		if err := f(d); err != nil {
			t.Fatal(err)
		}
	}
	lib, err := chat.Load([]string{d}, me, nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := tone.Analyze(lib, tone.Options{Years: 5})
	return lib, r, err
}

func personOf(t *testing.T, r *tone.Result, name string) tone.Person {
	t.Helper()
	i := slices.IndexFunc(r.Stats.People, func(p tone.Person) bool { return p.Name == name })
	if i < 0 {
		t.Fatalf("對象裡沒有 %s", name)
	}
	return r.Stats.People[i]
}

func TestGroupKinds(t *testing.T) {
	lib, r, err := groups(t, discordMe, tonetest.WriteFixture)
	if err != nil {
		t.Fatal(err)
	}
	// 誰是群組、有幾個人、你說了幾則，直接數一遍
	for name, members := range map[string]int{"讀書會": 5, "花東自由行": 4, "登山社": 4, "貓王, 阿樂": 3} {
		p := personOf(t, r, name)
		who, mine, all := map[string]int{}, 0, 0
		for _, c := range lib.Convs {
			if c.Person != p.ID {
				continue
			}
			if !c.Room() {
				t.Errorf("%s 沒有認出是群組", name)
			}
			for _, m := range c.Msgs {
				if m.Kind == chat.Text {
					who[m.Who]++
					if all++; m.Me {
						mine++
					}
				}
			}
		}
		if !p.Room || p.Members != members || p.Mine != mine || p.Mine+p.Theirs != all || p.Speakers != members || mine == 0 {
			t.Errorf("%s：%+v，要是 %d 人、你 %d 則、全部 %d 則", name, p, members, mine, all)
		}
		if p.Wait != -1 || p.Start != -1 || p.Mate.TheirWait != -1 || p.Mate.Alike != -1 {
			t.Errorf("%s 有兩個人之間才有的數字：%+v", name, p)
		}
		sum := 0
		for i, x := range p.Talk {
			if sum += x.N; x.Me != (i+1 == p.Rank) || x.Me && x.N != mine || strings.Contains(x.Name, "（") {
				t.Errorf("%s 的排名不對：%+v", name, p.Talk)
			}
		}
		if sum != all {
			t.Errorf("%s 每個人加起來 %d 則，全部 %d 則", name, sum, all)
		}
	}
	if personOf(t, r, "阿樂").Room {
		t.Error("一對一私訊變成群組了")
	}
	// 總覽、點圖都有群組說的；分開看加起來要一樣
	solo, room := r.Only(tone.Solo), r.Only(tone.Rooms)
	if solo == nil || room == nil || solo.Stats.Total+room.Stats.Total != r.Stats.Total || room.Stats.Rooms != 4 || solo.Stats.Rooms != 0 || r.Stats.Rooms != 4 {
		t.Fatalf("分開看加起來不對")
	}
	if len(r.Dots) != r.Stats.Total {
		t.Errorf("點有 %d 個，訊息 %d 則", len(r.Dots), r.Stats.Total)
	}
	if room.Stats.WaitMe != 0 || slices.Max(room.Stats.Reply.Me) > 0 || solo.Stats.WaitMe == 0 {
		t.Error("群組不該算多久回")
	}
	// 跟別人比：群組裡一個人算一份，不是整群算一份
	if room.Profile.People != 4+3+3 {
		t.Errorf("群組裡跟 %d 個人比", room.Profile.People)
	}
	if r.Profile.Group == 0 || r.Profile.Group >= r.Profile.Mine {
		t.Errorf("群組說的 %d 則，全部 %d 則", r.Profile.Group, r.Profile.Mine)
	}
	// 名字和群組名稱都要遮
	for _, w := range []string{"讀書會見", "問一下許乃文", "登山社的", "溫嵐嵐說"} {
		if !lib.Names.In(w) {
			t.Errorf("「%s」裡的名字沒有認出來", w)
		}
	}
}

func TestGroupChannels(t *testing.T) {
	lib, r, err := groups(t, discordMe)
	if err != nil {
		t.Fatal(err)
	}
	p := personOf(t, r, "登山社")
	if len(p.Channels) != 6 || p.Channels[0].Name != "閒聊" || p.Channels[0].Folder != "文字頻道" {
		t.Fatalf("頻道：%+v", p.Channels)
	}
	sum := 0
	for _, c := range p.Channels {
		if sum += c.Mine; c.Type == "" || c.Lost || c.Mine == 0 {
			t.Errorf("%+v", c)
		}
	}
	if sum != p.Mine {
		t.Errorf("各頻道加起來 %d 則，全部 %d 則", sum, p.Mine)
	}
	// 關掉一個頻道
	off := func(names ...string) *tone.Result {
		for _, c := range lib.Convs {
			c.Off = slices.Contains(names, c.Channel) && c.Channel != ""
		}
		r, err := tone.Analyze(lib, tone.Options{Years: 5})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	x := off("閒聊")
	q := personOf(t, x, "登山社")
	if q.Mine != p.Mine-p.Channels[0].Mine || x.Stats.Total != r.Stats.Total-p.Channels[0].Mine || len(q.Channels) != 6 {
		t.Errorf("關掉之後 %d 則，原本 %d 則，那個頻道 %d 則", q.Mine, p.Mine, p.Channels[0].Mine)
	}
	for _, e := range append(x.Examples, x.Questions...) {
		if e.Channel == "閒聊" {
			t.Fatal("關掉的頻道還在範例裡")
		}
	}
	// 全部關掉也要留著，才開得回來
	q = personOf(t, off("閒聊", "裝備討論", "公告", "出發前集合", "週末走嘉明湖", "二手交換"), "登山社")
	if q.Mine != 0 || len(q.Channels) != 6 || !q.Channels[0].Off || q.Channels[0].Mine == 0 {
		t.Errorf("全部關掉：%+v", q)
	}
	// 沒有名稱的舊資料
	for _, c := range lib.Convs {
		c.Off, c.Channel, c.Folder, c.Type = false, "", "", ""
	}
	if q = personOf(t, off(), "登山社"); q.Mine != p.Mine || !q.Channels[0].Lost || !strings.HasPrefix(q.Channels[0].Name, "頻道 ") {
		t.Errorf("舊資料：%+v", q.Channels)
	}
}

// 只聊群組的人也要能用；Discord 還沒說哪個是你的時候，要問而不是說資料太少。
func TestGroupsOnly(t *testing.T) {
	lib, r, err := groups(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	if lib.Me["instagram"] != tonetest.Me || lib.Me["facebook"] != tonetest.Me {
		t.Fatalf("認錯人：%v", lib.Me)
	}
	if r.Rel[tone.Solo] != nil || r.Rel[tone.Rooms] != nil || len(r.Examples) < 10 || r.Profile.People == 0 {
		t.Errorf("%d 段範例，跟 %d 個人比", len(r.Examples), r.Profile.People)
	}
	if s := voice.SkillPrompt(voice.Brief{Profile: r.Profile, Examples: r.Examples}); !strings.Contains(s, "全部都是我在群組裡說的") {
		t.Error("沒有告訴 AI 全部都是群組")
	}
	d := t.TempDir()
	if err := tonetest.WriteGroups(d); err != nil {
		t.Fatal(err)
	}
	if lib, err = chat.Load([]string{filepath.Join(d, "discord-groups")}, nil, nil); err != nil {
		t.Fatal(err)
	}
	_, err = tone.Analyze(lib, tone.Options{})
	if need, ok := err.(*tone.NeedMe); !ok || need.Source != "discord" || !slices.Contains(need.Names, tonetest.DiscordMe) {
		t.Errorf("%v", err)
	}
}

func TestGroupPrompt(t *testing.T) {
	_, r, err := groups(t, discordMe, tonetest.WriteFixture)
	if err != nil {
		t.Fatal(err)
	}
	b := voice.Brief{Profile: r.Profile, Examples: r.Examples, Rel: map[string]tone.Profile{}}
	for k, x := range r.Rel {
		b.Rel[k] = x.Profile
	}
	n := 0
	for _, p := range r.Examples {
		if p.Room {
			n++
			if !slices.ContainsFunc(p.Context, func(t tone.Turn) bool { return t.Who != "" }) {
				t.Errorf("看不出是誰說的：%+v", p.Context)
			}
		}
	}
	if n == 0 || n > len(r.Examples)/4+1 {
		t.Errorf("%d 段裡有 %d 段群組", len(r.Examples), n)
	}
	s := voice.SkillPrompt(b)
	if strings.Count(s, "，在群組裡") != n || !strings.Contains(s, "- 在群組裡（") || !strings.Contains(s, "，一對一 ") || !strings.Contains(s, "\n甲：") || !strings.Contains(s, "\n乙：") {
		t.Error("沒有告訴 AI 哪些是群組")
	}
	var rooms []tone.Pair
	for _, q := range append(r.Questions, r.Examples...) {
		if q.Room {
			rooms = append(rooms, q)
		}
	}
	var train strings.Builder
	if err := voice.WriteTraining(&train, rooms, nil); err != nil {
		t.Fatal(err)
	}
	quiz := voice.QuizPrompt("", rooms, nil, "")
	if !strings.Contains(quiz, "題（在群組裡）") || !strings.Contains(train.String(), "甲：") {
		t.Error("猜題或微調資料看不出是群組")
	}
	for _, bad := range []string{"周杰森", "乃文", "貓王", "阿樂", "讀書會", "登山社", "嘉明湖", "測試本人", "小測"} {
		for name, x := range map[string]string{"成品": s, "猜題": quiz, "微調": train.String()} {
			if strings.Contains(x, bad) {
				t.Errorf("%s送出去的內容有「%s」", name, bad)
			}
		}
	}
	// 話不夠多就不寫差別
	few := b.Rel[tone.Rooms]
	few.Mine = tone.Enough - 1
	b.Rel[tone.Rooms] = few
	if strings.Contains(voice.SkillPrompt(b), "- 在群組裡（") {
		t.Error("樣本太少還寫差別")
	}
}

// 同一個群組在一般匯出和加密匯出各有一份：合成一個，重疊的只算一次。
func TestGroupTwoSources(t *testing.T) {
	line := func(day, k int, who, text string) chat.Msg {
		return chat.Msg{Who: who, T: 1700000000000 + int64(day)*86400e3 + int64(k)*20e3, Text: text}
	}
	conv := func(id, src string, from, to int, people ...string) *chat.Conv {
		c := &chat.Conv{ID: id, Source: src, Title: "羽球團", People: people}
		for d := from; d < to; d++ {
			c.Msgs = append(c.Msgs, line(d, 0, "甲甲", fmt.Sprintf("今天%c打嗎", '一'+rune(d))), line(d, 1, "乙乙", fmt.Sprintf("我%c可以", '丁'+rune(d))), line(d, 2, "本人", fmt.Sprintf("好%c啊", '三'+rune(d))))
		}
		return c
	}
	a, b := conv("facebook:x", "facebook", 0, 60, "甲甲", "乙乙", "本人"), conv("sealed:x", chat.SealedSource, 50, 100, "本人", "乙乙", "甲甲", "丙丙")
	lib := &chat.Library{Convs: []*chat.Conv{a, b}}
	lib.Settle(map[string]string{"facebook": "本人", chat.SealedSource: "本人"})
	lib.Assign(map[string]chat.Who{a.ID: {Person: "x", Relation: chat.Friend}, b.ID: {Person: "x", Relation: chat.Friend}})
	r, err := tone.Analyze(lib, tone.Options{})
	if err != nil {
		t.Fatal(err)
	}
	p := personOf(t, r, "羽球團")
	if len(r.Stats.People) != 1 || p.Mine != 100 || p.Theirs != 200 || p.Members != 4 || p.Rank == 0 || len(p.Talk) != 3 || p.Talk[0].N != 100 {
		t.Errorf("%+v", p)
	}
	if r.Rel[chat.Friend] == nil {
		t.Error("群組的關係沒有算進去")
	}
}

// 分析範圍以外的要說還有幾則，不能讓人以為訊息不見了。
func TestOlder(t *testing.T) {
	c := func(id, who string, from, days int) *chat.Conv {
		c := &chat.Conv{ID: "x:" + id, Source: "x", Title: who, People: []string{who, "me"}}
		for d := from; d < from+days; d++ {
			for k := range 8 {
				c.Msgs = append(c.Msgs, chat.Msg{Who: []string{who, "me"}[k%2], T: 1e12 + int64(d)*86400e3 + int64(k)*20e3, Text: fmt.Sprintf("%c%c句", '一'+rune(d%900), '丁'+rune(k))})
			}
		}
		return c
	}
	lib := &chat.Library{Convs: []*chat.Conv{c("1", "甲甲", 0, 3000), c("2", "乙乙", 0, 30)}}
	lib.Settle(map[string]string{"x": "me"})
	r, err := tone.Analyze(lib, tone.Options{Years: 5})
	if err != nil {
		t.Fatal(err)
	}
	p := personOf(t, r, "甲甲")
	if p.Older.Mine == 0 || p.Mine+p.Older.Mine != 12000 || p.Mine+p.Theirs+p.Older.All != 24000 {
		t.Errorf("甲甲：%d 則，更早 %+v", p.Mine, p.Older)
	}
	if o := r.Stats.Older; o.People != 1 || o.Mine != 120 || o.All != 240 {
		t.Errorf("只在以前聊過的：%+v", o)
	}
}

func TestPersonSkipped(t *testing.T) {
	c := &chat.Conv{ID: "x:1", Source: "x", Title: "甲甲", People: []string{"甲甲", "me"}}
	for d := range 30 {
		ts := int64(1.7e12) + int64(d)*86400e3
		c.Msgs = append(c.Msgs,
			chat.Msg{Who: "me", Me: true, T: ts, Text: fmt.Sprintf("第%d天開頭", d)},
			chat.Msg{Who: "甲甲", T: ts + 10e3, Text: fmt.Sprintf("第%d天早安呀", d)},
			chat.Msg{Who: "me", Me: true, T: ts + 20e3, Text: fmt.Sprintf("早安%d", d)},
			chat.Msg{Who: "甲甲", T: ts + 30e3, Kind: chat.Media, Pic: chat.Photo},
			chat.Msg{Who: "me", Me: true, T: ts + 40e3, Kind: chat.System, Text: "通話已結束"},
		)
	}
	lib := &chat.Library{Convs: []*chat.Conv{c}}
	lib.Settle(map[string]string{"x": "me"})
	r, err := tone.Analyze(lib, tone.Options{})
	if err != nil {
		t.Fatal(err)
	}
	p := personOf(t, r, "甲甲")
	if p.Mine != 60 || p.Theirs != 30 || p.Media != 30 || p.System != 30 {
		t.Errorf("訊息數不對：%+v", p)
	}
}
