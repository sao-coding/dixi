package tone_test

import (
	"math"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

// 每個頻道的數字，用最笨的方法從紀錄重數一遍，要跟 Spot 一樣；每個頻道加起來要等於整個伺服器。
func TestSpot(t *testing.T) {
	d := t.TempDir()
	if err := tonetest.WriteServers(d); err != nil {
		t.Fatal(err)
	}
	lib, err := chat.Load([]string{d}, discordMe, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range lib.Convs { // 關掉一個
		c.Off = c.Channel == "深夜食堂"
	}
	r, err := tone.Analyze(lib, tone.Options{Years: 5})
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(r.Stats.People, func(p tone.Person) bool { return p.Name == "路過看看" }) {
		t.Error("沒說過話的伺服器不用列")
	}
	for _, since := range []int64{r.Since, time.Date(2024, 9, 1, 0, 0, 0, 0, time.Local).UnixMilli()} {
		for _, name := range []string{"週末桌遊團", "老同事"} {
			p := personOf(t, r, name)
			whole := tone.SpotOf(lib, p.ID, "", since)
			mine, theirs, older := 0, 0, 0
			months := map[string]int{}
			for _, ch := range p.Channels {
				x := tone.SpotOf(lib, p.ID, ch.ID, since)
				if x == nil {
					t.Fatalf("沒有 %s", ch.Name)
				}
				check(t, lib, p.ID, ch.ID, since, x)
				if since == r.Since && (x.Person.Mine != ch.Mine || x.Person.Mine+x.Person.Theirs != ch.All) {
					t.Errorf("%s：打開是 %d/%d，清單是 %d/%d", ch.Name, x.Person.Mine, x.Person.Theirs, ch.Mine, ch.All)
				}
				if ch.Off {
					continue
				}
				mine, theirs, older = mine+x.Person.Mine, theirs+x.Person.Theirs, older+x.Older.All
				for k := range x.At {
					months[time.UnixMilli(x.From).AddDate(0, 0, 1-time.UnixMilli(x.From).Day()).AddDate(0, k, 0).Format("2006-01")] += x.Months.Mine[k] + x.Months.Theirs[k]
				}
			}
			if whole.Person.Mine != mine || whole.Person.Theirs != theirs || whole.Older.All != older {
				t.Errorf("%s 整個是 %d/%d/%d，頻道加起來是 %d/%d/%d", name, whole.Person.Mine, whole.Person.Theirs, whole.Older.All, mine, theirs, older)
			}
			if since == r.Since && (whole.Person.Mine != p.Mine || whole.Person.Theirs != p.Theirs || whole.Rank != p.Rank || !slices.Equal(whole.Talk, p.Talk) || whole.Len != p.Len || whole.Burst != p.Burst) {
				t.Errorf("%s 跟分析的結果不一樣：%+v", name, whole.Person)
			}
			for k := range whole.At {
				m := time.UnixMilli(whole.From).AddDate(0, 0, 1-time.UnixMilli(whole.From).Day()).AddDate(0, k, 0).Format("2006-01")
				if whole.Months.Mine[k]+whole.Months.Theirs[k] != months[m] {
					t.Errorf("%s %s：%d 則，頻道加起來 %d 則", name, m, whole.Months.Mine[k]+whole.Months.Theirs[k], months[m])
				}
			}
		}
	}
	if tone.SpotOf(lib, "沒有", "", 0) != nil || tone.SpotOf(lib, personOf(t, r, "老同事").ID, "沒有", 0) != nil {
		t.Error("找不到的要是空的")
	}
	for _, c := range lib.Convs {
		c.Off = true
	}
	if tone.SpotOf(lib, personOf(t, r, "老同事").ID, "", 0) != nil {
		t.Error("全關掉了就沒有整個伺服器")
	}
}

// check 重數一個頻道。
func check(t *testing.T, lib *chat.Library, server, id string, since int64, x *tone.Spot) {
	t.Helper()
	var c *chat.Conv
	var here, rest, myHere, myRest []string
	n := map[string]int{}
	month := map[string]int{}
	for _, k := range lib.Convs {
		if k.Person != server || k.ID != id && k.Off {
			continue
		}
		if k.ID == id {
			c = k
		}
		for _, m := range k.Msgs {
			if m.Kind != chat.Text {
				continue
			}
			if k.ID == id {
				month[time.UnixMilli(m.T).Format("2006-01")]++
			}
			if m.T < since {
				continue
			}
			switch {
			case k.ID == id && m.Me:
				myHere = append(myHere, m.Text)
				fallthrough
			case k.ID == id:
				here = append(here, m.Text)
				n[m.Who]++
			case m.Me:
				myRest = append(myRest, m.Text)
				fallthrough
			default:
				rest = append(rest, m.Text)
			}
		}
	}
	rank := 1
	for w, k := range n {
		if w != tonetest.DiscordMe && k > len(myHere) {
			rank++
		}
	}
	if len(myHere) == 0 {
		rank = 0
	}
	// 名次一樣多的時候誰在前面都可以
	if x.Person.Mine != len(myHere) || x.Person.Mine+x.Person.Theirs != len(here) || x.Speakers != len(n) || x.Other != len(rest) || x.Rest.N != len(myRest) || x.Rank < rank || rank == 0 && x.Rank != 0 || rank > 0 && x.Talk[x.Rank-1].N != len(myHere) {
		t.Errorf("%s：%d/%d 則、%d 人、第 %d，其他 %d/%d；重數是 %d/%d、%d 人、第 %d，其他 %d/%d", c.Channel, x.Person.Mine, x.Person.Theirs, x.Speakers, x.Rank, x.Rest.N, x.Other, len(myHere), len(here), len(n), rank, len(myRest), len(rest))
	}
	mean := func(ts []string) float64 {
		var ls []int
		for _, s := range ts {
			ls = append(ls, len([]rune(s)))
		}
		sort.Ints(ls)
		sum, k := 0, len(ls)-len(ls)/20
		for _, l := range ls[:k] {
			sum += l
		}
		return float64(sum) / float64(max(k, 1))
	}
	if math.Abs(x.Len-mean(myHere)) > 0.06 || math.Abs(x.Rest.Len-mean(myRest)) > 0.06 {
		t.Errorf("%s：一則 %.1f 字、其他 %.1f 字，重數是 %.2f、%.2f", c.Channel, x.Len, x.Rest.Len, mean(myHere), mean(myRest))
	}
	best, top, some := "", 0, 0
	for k, v := range month {
		some += v
		if v > top || v == top && k > best {
			best, top = k, v
		}
	}
	if x.Best >= 0 && time.UnixMilli(x.At[x.Best]).Format("2006-01") != best || x.Best < 0 && some >= 50 && len(month) >= 3 {
		ties := 0
		for _, v := range month {
			if v == top {
				ties++
			}
		}
		if ties == 1 {
			t.Errorf("%s 最熱鬧的是第 %d 個月，重數是 %s", c.Channel, x.Best, best)
		}
	}
	// 特別常說的詞：在這裡和其他地方各有幾則，直接找字
	has := func(ts []string, w string) (k int) {
		for _, s := range ts {
			if strings.Contains(s, w) {
				k++
			}
		}
		return k
	}
	for _, y := range []struct {
		ws         []string
		here, rest []string
	}{{x.Words, here, rest}, {x.Mate.Mine, myHere, myRest}} {
		if len(y.ws) > 0 && (len(y.here) < 50 || len(y.rest) < 50) {
			t.Errorf("%s 話太少還說有特別常說的詞", c.Channel)
		}
		for _, w := range y.ws {
			// 一樣的長句只算一次，所以這裡的次數只會更多
			a, b := has(y.here, w), has(y.rest, w)
			if a < 4 || float64(a)/float64(len(y.here)) < 1.5*float64(b)/float64(len(y.rest)) {
				t.Errorf("%s 的「%s」在這裡 %d 則，其他地方 %d 則", c.Channel, w, a, b)
			}
		}
	}
}

func TestSpotWords(t *testing.T) {
	d := t.TempDir()
	if err := tonetest.WriteServers(d); err != nil {
		t.Fatal(err)
	}
	lib, err := chat.Load([]string{d}, discordMe, nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := tone.Analyze(lib, tone.Options{Years: 5})
	if err != nil {
		t.Fatal(err)
	}
	p := personOf(t, r, "週末桌遊團")
	at := map[string]*tone.Spot{}
	for _, c := range p.Channels {
		at[c.Name] = tone.SpotOf(lib, p.ID, c.ID, r.Since)
	}
	if x := at["約團"]; !slices.ContainsFunc(x.Words, func(w string) bool { return strings.Contains(w, "揪團") }) || len(x.Mate.Mine) == 0 || x.Len < x.Rest.Len*2 {
		t.Errorf("約團：%v %v，一則 %.1f 字，其他 %.1f 字", x.Words, x.Mate.Mine, x.Len, x.Rest.Len)
	}
	if x := at["深夜食堂"]; len(x.Mate.Diffs) == 0 || x.Emoji <= x.Rest.Emoji || len(x.Ranks.Night) == 0 || x.Ranks.Night[0].Share() < 90 {
		t.Errorf("深夜食堂：%+v", x.Person)
	}
	if x := at["社團公告"]; x.Person.Mine != 0 || x.Rank != 0 || x.Speakers != 2 || len(x.Words) == 0 {
		t.Errorf("沒說過話的頻道：%+v %v", x.Person, x.Words)
	}
	if x := at["主持人舞台"]; x.Speakers != 0 || len(x.At) != 0 || x.Best != -1 {
		t.Errorf("沒有人說話的頻道：%+v", x)
	}
	if x := at["冷掉的頻道"]; len(x.Words)+len(x.Mate.Mine)+len(x.Mate.Diffs) != 0 || x.Best != -1 {
		t.Errorf("話太少的頻道：%+v", x)
	}
	// 每一點都要知道是在哪個頻道說的
	n := map[string]int{}
	for _, x := range r.Dots {
		if r.DotIDs[x.Who] == p.ID {
			n[r.DotNames[x.Who]]++
		}
	}
	for _, c := range p.Channels {
		if n["週末桌遊團 #"+c.Name] != c.Mine {
			t.Errorf("%s 有 %d 點，你說了 %d 則", c.Name, n["週末桌遊團 #"+c.Name], c.Mine)
		}
	}
}
