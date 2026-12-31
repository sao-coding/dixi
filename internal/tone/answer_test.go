package tone_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/tone"
)

// thread 照順序放訊息，to 是回覆第幾則（從 1 開始），0 是沒按回覆，-1 是按了但原本那則不在。
type thread struct {
	c    *chat.Conv
	at   time.Time
	base int
}

func (k *thread) say(gap time.Duration, who, text string, to int) {
	k.at = k.at.Add(gap)
	m := chat.Msg{Who: who, Me: who == "本人", T: k.at.UnixMilli(), Text: text}
	if to > 0 {
		x := k.c.Msgs[k.base+to-1]
		m.To = &chat.To{Who: x.Who, T: x.T}
	} else if to < 0 {
		m.To = &chat.To{}
	}
	k.c.Msgs = append(k.c.Msgs, m)
}

func (k *thread) next(day int) {
	k.at, k.base = time.Date(2025, 3, 1+day, 20, 0, 0, 0, time.Local), len(k.c.Msgs)
}

func newThread() *thread {
	return &thread{c: &chat.Conv{ID: "discord:1/a", Source: chat.DiscordSource, Title: "群", People: []string{"阿明", "小美", "本人"}, Person: "群", Type: "GuildTextChat"}}
}

func (k *thread) lib() *chat.Library {
	lib := &chat.Library{Convs: []*chat.Conv{k.c}, Names: &chat.Names{}}
	lib.Settle(map[string]string{"discord": "本人"})
	return lib
}

// 兩個話題穿梭：你按了回覆，就要跟你回的那句配成一組，中間插進來的不算。
func TestPairsFollowReplies(t *testing.T) {
	k := newThread()
	const min = time.Minute
	for d := range 30 {
		k.next(d)
		k.say(0, "小美", fmt.Sprintf("今天第%d天了好餓", d), 0)
		k.say(min, "阿明", fmt.Sprintf("晚餐要吃什麼%d", d), 0)          // 2
		k.say(min, "小美", fmt.Sprintf("那個程式修好了嗎%d", d), 0)        // 3
		k.say(20*min, "本人", fmt.Sprintf("吃拉麵好了%d", d), 2)        // 隔很久、中間有人插話，還是回阿明
		k.say(min, "阿明", fmt.Sprintf("可以啊%d", d), 0)             // 5
		k.say(min, "本人", fmt.Sprintf("看不到回哪一句%d", d), -1)        // 原本那則不在，不能亂配
		k.say(min, "小美", fmt.Sprintf("明天有空嗎%d", d), 0)           // 7
		k.say(min, "本人", fmt.Sprintf("修好了喔%d", d), 3)            // 同一輪回了兩個人
		k.say(10*time.Second, "本人", fmt.Sprintf("明天可以%d", d), 5) // 混在一起，看不出是哪一組
		k.say(min, "阿明", fmt.Sprintf("好喔%d", d), 0)              // 10
		k.say(min, "本人", fmt.Sprintf("那就這樣囉%d", d), 0)           // 沒按回覆，照舊看前一個人
	}
	sp := tone.Pairs(k.lib(), tone.Options{})
	n := map[string]int{}
	for _, p := range append(slices.Clone(sp.Train), append(slices.Clone(sp.Valid), sp.Test...)...) {
		said, last := p.Reply[0], p.Context[len(p.Context)-1]
		heard := strings.Join(last.Msgs, "")
		switch {
		case strings.HasPrefix(said, "吃拉麵"):
			n["回覆"]++
			if last.Who != "阿明" || !strings.HasPrefix(heard, "晚餐") {
				t.Fatalf("應該配到阿明問的晚餐：%+v", p.Context)
			}
			if strings.Contains(fmt.Sprint(p.Context), "程式") {
				t.Fatalf("插進來的別的話題不該放進去：%+v", p.Context)
			}
		case strings.HasPrefix(said, "那就這樣"):
			n["沒按"]++
			if !strings.HasPrefix(heard, "好喔") {
				t.Fatalf("沒按回覆的應該照舊：%+v", p.Context)
			}
		default:
			t.Fatalf("看不出回誰的不該當範例：%+v → %v", p.Context, p.Reply)
		}
	}
	if n["回覆"] == 0 || n["沒按"] == 0 {
		t.Fatal("少了一種", n)
	}
}

// 小美每次都隔著阿明的話回覆你。用猜的會變成她常接阿明。
func TestRanksFollowReplies(t *testing.T) {
	k := newThread()
	const min = time.Minute
	for d := range 60 {
		k.next(d)
		k.say(0, "本人", "有人要打球嗎", 0) // 1
		k.say(min, "阿明", "剛下班", 0)
		k.say(min, "小美", "等我一下", 0) // 跟下一句同一輪，不要又猜成接阿明
		k.say(10*time.Second, "小美", "我要", 1)
		k.say(10*time.Second, "小美", "帶球拍", 1) // 同一輪只算一次
		k.say(min, "阿明", "路上小心", 0)
		k.say(min, "本人", "好", 0)
		k.say(min, "阿明", "嗯嗯", 0)
	}
	r := k.ranks()
	if r.Linked != 60 {
		t.Errorf("按了回覆的次數：%d", r.Linked)
	}
	i := slices.IndexFunc(r.Pairs, func(p tone.Replies) bool { return p.Name == "小美" })
	if i < 0 || !r.Pairs[i].To.Me || r.Pairs[i].To.N != 60 || r.Pairs[i].N != 60 {
		t.Errorf("小美應該只接你的話：%+v", r.Pairs)
	}
}

func TestTopicsFollowReplies(t *testing.T) {
	k := newThread()
	const min = time.Minute
	for d := range 10 {
		k.next(d)
		k.say(0, "阿明", "昨天的照片呢", 0)        // 1：沒人接
		k.say(60*min, "本人", "週末去爬山嗎", 0)   // 2：40 分鐘後才有人按回覆
		k.say(5*min, "小美", "照片我等等傳", 1)    // 回的是阿明，不是你
		k.say(35*min, "小美", "爬山我可以", 2)    // 安靜很久才說，但是在回你，不是開話題
		k.say(60*min, "本人", "有人看到我的傘嗎", 0) // 5：真的沒人接
		k.say(5*min, "小美", "阿明你照片很多欸", 1)
	}
	tp := k.ranks().Topics
	if !tp.Linked || tp.Mine.N != 20 || tp.Mine.Answered != 10 || tp.Mine.WaitSec != 40*60 {
		t.Errorf("你開的話題：%+v", tp.Mine)
	}
	for _, w := range tp.ByCount {
		if w.Name == "小美" {
			t.Errorf("回覆以前的話不算開話題：%+v", w)
		}
		if w.Name == "阿明" && (w.N != 10 || w.Answered != 10) {
			t.Errorf("阿明的有被按回覆：%+v", w)
		}
	}
}

func (k *thread) ranks() *tone.Ranks {
	lib := k.lib()
	return tone.RanksOf(lib, k.c.Person, 0)
}
