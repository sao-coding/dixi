package tone

import (
	"fmt"
	"testing"
	"time"

	"dixi/internal/chat"
)

func yearLib(convs ...*chat.Conv) *chat.Library {
	lib := &chat.Library{Convs: convs, Names: chat.NewNames(), Me: map[string]string{}}
	for _, c := range convs {
		lib.Me[c.Source] = "我"
		if c.Person == "" {
			c.Person, c.Name = c.ID, c.ID
		}
	}
	return lib
}

func add(c *chat.Conv, at string, me bool, text string) *chat.Conv {
	t, err := time.ParseInLocation("2006-01-02 15:04", at, time.Local)
	if err != nil {
		panic(err)
	}
	m := chat.Msg{Who: "他", T: t.UnixMilli(), Text: text}
	if me {
		m.Who, m.Me = "我", true
	}
	c.Msgs = append(c.Msgs, m)
	return c
}

// 一晚跨過 12 點算同一晚，早起不算熬夜，自己一直傳不算在聊，元旦清晨算前一年的除夕。
func TestYearNights(t *testing.T) {
	c := &chat.Conv{ID: "a", Source: "facebook"}
	add(add(c, "2025-01-01 02:00", false, "新年快樂"), "2025-01-01 02:01", true, "快樂") // 是 2024 除夕那晚
	add(add(c, "2025-03-01 23:50", false, "睡了嗎"), "2025-03-01 23:55", true, "還沒")
	add(add(add(add(c, "2025-03-02 01:30", false, "還沒睡"), "2025-03-02 01:40", true, "快了"), "2025-03-02 03:20", false, "欸"), "2025-03-02 03:30", true, "真的要睡了")
	add(add(c, "2025-03-02 05:45", false, "早"), "2025-03-02 05:50", true, "早安") // 隔了兩個多小時，是起床了
	add(add(c, "2025-04-01 05:00", false, "出發"), "2025-04-01 05:10", true, "好") // 早起
	add(c, "2025-05-01 23:00", true, "自言自語")                                    // 沒有人在聊
	add(add(add(c, "2025-12-31 23:59", false, "倒數"), "2026-01-01 04:10", true, "睡過頭"), "2026-01-01 00:30", true, "新年快樂")
	c.Msgs[len(c.Msgs)-1], c.Msgs[len(c.Msgs)-2] = c.Msgs[len(c.Msgs)-2], c.Msgs[len(c.Msgs)-1]
	y := Review(yearLib(c), 2025, nil)
	if len(y.Nights) != 2 {
		t.Fatalf("應該有兩個晚上：%+v", y.Nights)
	}
	if n := y.Nights[y.Latest]; n.Day != 59 || n.After != 9*60+30 {
		t.Errorf("最晚的是 3/1 那晚 3:30：%+v", n)
	}
	if n := y.Nights[1]; n.Day != 364 || n.After != 6*60+30 {
		t.Errorf("元旦 0:30 算除夕那晚：%+v", n)
	}
	if y.Mine != 7 || y.Active != 5 {
		t.Errorf("你說了 %d 則、%d 天", y.Mine, y.Active)
	}
}

// 不算的都不算：私密、不想用的、關掉的頻道、系統訊息、照片。合併過的兩個帳號算同一個人。
func TestYearCounts(t *testing.T) {
	one := func(id, person string) *chat.Conv {
		c := &chat.Conv{ID: id, Source: "facebook", Person: person, Name: person}
		return add(add(add(c, "2025-02-01 12:00", false, "吃飯"), "2025-02-01 12:01", true, "好"), "2025-02-02 12:01", true, "好")
	}
	a, b, hid, skip, off, room := one("a", "小滿"), one("b", "小滿"), one("c", "祕密"), one("d", "不要"), one("discord:1/2", "伺服器"), one("discord:1/3", "伺服器")
	hid.Relation, off.Off = chat.Private, true
	a.Msgs = append(a.Msgs, chat.Msg{Who: "我", Me: true, T: a.Msgs[2].T + 1000, Text: "收回", Kind: chat.System}, chat.Msg{Who: "我", Me: true, T: a.Msgs[2].T + 2000, Kind: chat.Media, Pic: chat.Photo})
	y := Review(yearLib(a, b, hid, skip, off, room), 2025, map[string]bool{"不要": true})
	if y.Mine != 6 || y.InRooms != 2 || len(y.People) != 1 || y.People[0].All != 6 || y.People[0].Mine != 4 || len(y.Rooms) != 1 || y.Rooms[0].Mine != 2 {
		t.Errorf("%d %d %+v %+v", y.Mine, y.InRooms, y.People, y.Rooms)
	}
	if y.Streak != [2]int{31, 32} || y.Months[1] != 6 || len(y.Talks[31]) != 2 {
		t.Errorf("%v %v %+v", y.Streak, y.Months, y.Talks[31])
	}
	if ys, ns := MyYears(yearLib(hid), nil); len(ys)+len(ns) != 0 {
		t.Error("私密的年份不能出現")
	}
}

// 只有每個平台兩年都涵蓋到的日子才能比，而且只比那一段。
func TestYearBefore(t *testing.T) {
	daily := func(id, src, from, to string, n int) *chat.Conv {
		c := &chat.Conv{ID: id, Source: src}
		a, _ := time.ParseInLocation(time.DateOnly, from, time.Local)
		b, _ := time.ParseInLocation(time.DateOnly, to, time.Local)
		for d := a; !d.After(b); d = d.AddDate(0, 0, 1) {
			for i := range n {
				add(c, d.Format(time.DateOnly)+fmt.Sprintf(" 12:%02d", i), true, "好")
			}
		}
		return c
	}
	full := func() *chat.Conv { return daily("a", "facebook", "2023-12-30", "2026-01-02", 2) }
	if b := Review(yearLib(full()), 2025, nil).Before; b == nil || b.Now != 730 || b.Then != 732 {
		t.Errorf("兩年都完整：%+v", b)
	}
	b := Review(yearLib(full(), daily("b", "instagram", "2023-06-01", "2025-07-01", 1)), 2025, nil)
	if b.Before == nil || b.Before.To.Format(time.DateOnly) != "2025-06-30" || b.Before.Now != 181*3 || b.Before.Then != 182*3 {
		t.Errorf("只比到 6/30：%+v", b.Before)
	}
	if len(b.Short) != 1 || b.Short[0].Source != "instagram" {
		t.Errorf("沒有說 Instagram 只到哪：%+v", b.Short)
	}
	if b := Review(yearLib(full(), daily("b", "instagram", "2024-06-01", "2026-01-02", 1)), 2025, nil).Before; b != nil {
		t.Errorf("前一年中間才開始有的平台，不能比：%+v", b)
	}
	if b := Review(yearLib(full()), 2024, nil).Before; b != nil {
		t.Errorf("前一年幾乎沒有紀錄：%+v", b)
	}
}

func TestYearWords(t *testing.T) {
	c := &chat.Conv{ID: "a", Source: "facebook"}
	for y := 2024; y <= 2025; y++ {
		for i := range 600 {
			d := time.Date(y, 1, 1+i/2, 12, i%2, 0, 0, time.Local).Format("2006-01-02 15:04")
			s := "走囉"
			if i%20 == 0 && y == 2025 {
				s = "超級巨"
			} else if i%20 == 1 && y == 2025 || i%30 == 1 {
				s = "老樣子"
			}
			add(c, d, true, s)
		}
	}
	y := Review(yearLib(c), 2025, nil)
	if !y.WordsOK() || len(y.Words) != 1 || y.Words[0] != (YearWord{"超級巨", 30, 0}) {
		t.Errorf("%+v", y.Words)
	}
	if y := Review(yearLib(c), 2024, nil); y.WordsOK() || len(y.Words) > 0 {
		t.Error("沒有前一年就不要比用詞")
	}
}

func TestYearGroupTopics(t *testing.T) {
	dm := add(add((&chat.Conv{ID: "dm", Source: "facebook", Person: "小美", Name: "小美"}), "2025-04-01 12:00", true, "一對一不算"), "2025-04-01 12:02", false, "好")
	room := &chat.Conv{ID: "grp", Source: "facebook", Person: "群組A", Name: "群組A", Group: true}
	add(add(add(add(add(add(add(add(add(room, "2024-12-31 12:00", true, "去年開話題"), "2024-12-31 12:01", false, "去年回"), "2025-02-01 10:00", true, "今年有人接"), "2025-02-01 10:03", false, "來了"), "2025-02-02 10:00", true, "今年沒人接"), "2025-12-31 23:55", true, "跨年這題"), "2026-01-01 00:02", false, "新年快樂"), "2026-03-01 12:00", true, "明年開話題"), "2026-03-01 12:01", false, "明年回")
	alone := add((&chat.Conv{ID: "alone", Source: "discord", Person: "純我", Name: "純我", Group: true, OnlyMe: true}), "2025-05-01 12:00", true, "只有我的群組不算")

	y25 := Review(yearLib(dm, room, alone), 2025, nil)
	if y25.TopicOpens != 3 || y25.TopicReplied != 2 {
		t.Errorf("2025 群組開話題不對：opens=%d replied=%d", y25.TopicOpens, y25.TopicReplied)
	}
	y24 := Review(yearLib(dm, room, alone), 2024, nil)
	if y24.TopicOpens != 1 || y24.TopicReplied != 1 {
		t.Errorf("2024 群組開話題不對：opens=%d replied=%d", y24.TopicOpens, y24.TopicReplied)
	}
}
