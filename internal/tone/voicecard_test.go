package tone_test

import (
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/tone"
)

func TestVoiceCard(t *testing.T) {
	base := time.Date(2025, 3, 1, 20, 0, 0, 0, time.Local)
	say := func(min int, me bool) chat.Msg {
		who := "小明"
		if me {
			who = "我"
		}
		return chat.Msg{Who: who, T: base.Add(time.Duration(min) * time.Minute).UnixMilli(), Text: "好喔", Me: me}
	}

	// 同一人跨兩個平台，合起來算成一次長聊
	c1 := &chat.Conv{ID: "fb:1", Person: "p1", Name: "小明", Source: "facebook"}
	c2 := &chat.Conv{ID: "ig:1", Person: "p1", Name: "明明", Source: "instagram"}
	for i := range 6 {
		c1.Msgs = append(c1.Msgs, say(i*10, i%2 == 0))
	}
	for i := 6; i < 12; i++ {
		c2.Msgs = append(c2.Msgs, say(i*10, i%2 == 0))
	}

	// 另一人比較短，不該蓋掉小明那次
	other := &chat.Conv{ID: "fb:2", Person: "p2", Name: "阿華", Source: "facebook"}
	for i := range 12 {
		other.Msgs = append(other.Msgs, say(500+i*2, i%2 == 0))
	}

	// 群組與只含自己說話的對話不該算入一對一暢聊
	room := &chat.Conv{ID: "fb:3", Person: "r1", Name: "登山社", Source: "facebook", Group: true, People: []string{"我", "甲", "乙"}}
	for i := range 20 {
		room.Msgs = append(room.Msgs, say(1000+i*15, i%2 == 0))
	}
	onlyMe := &chat.Conv{ID: "fb:4", Person: "p3", Name: "備忘", Source: "facebook", OnlyMe: true}
	for i := range 20 {
		onlyMe.Msgs = append(onlyMe.Msgs, say(2000+i*15, true))
	}

	lib := &chat.Library{
		Me:    map[string]string{"facebook": "我", "instagram": "我"},
		Convs: []*chat.Conv{c1, c2, other, room, onlyMe},
	}

	vc := tone.VoiceCardOf(lib, 0, nil)
	if vc.Spree == nil || vc.Spree.N != 12 || vc.Spree.Lasted() != 110 {
		t.Fatalf("應挑出跨平台合併的最長暢聊（12 則、110 分鐘）：%+v", vc.Spree)
	}

	// SkipPeople 要生效，略過 p1 後應改挑 p2
	vcSkip := tone.VoiceCardOf(lib, 0, map[string]bool{"p1": true})
	if vcSkip.Spree == nil || vcSkip.Spree.Lasted() != 22 {
		t.Fatalf("略過 p1 後應改挑 p2（22 分鐘）：%+v", vcSkip.Spree)
	}

	// since 之後沒有足夠訊息時，Spree 應為 nil
	vcLater := tone.VoiceCardOf(lib, base.Add(999*time.Minute).UnixMilli(), nil)
	if vcLater.Spree != nil {
		t.Fatalf("since 之後不該把舊暢聊算進來：%+v", vcLater.Spree)
	}
}
