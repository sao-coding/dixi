package tone_test

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

// crowd 是虛構的聊天紀錄，一個人一個對話。
type crowd struct{ lib chat.Library }

func (c *crowd) add(source, name, folder string, says ...string) string {
	x := &chat.Conv{ID: source + ":inbox/" + folder, Source: source, Title: name, Name: name, People: []string{name, "me"}}
	x.Person = x.ID0()
	for i, t := range says {
		x.Msgs = append(x.Msgs, chat.Msg{Who: name, T: 1.6e12 + int64(i)*3600e3, Text: t}, chat.Msg{Who: "me", Me: true, T: 1.6e12 + int64(i)*3600e3 + 9e3, Text: "好"})
	}
	c.lib.Convs = append(c.lib.Convs, x)
	return x.Person
}

func TestTwinNames(t *testing.T) {
	const ig, fb = "instagram", "facebook"
	type acc struct{ source, name, folder string }
	for _, x := range []struct {
		a, b  acc
		more  []acc
		same  bool
		about string
	}{
		{a: acc{ig, "Mia Lin", "mialin_1"}, b: acc{fb, "mia_lin", "mialin_2"}, same: true, about: "大小寫和符號"},
		{a: acc{ig, "小明", "xiaoming_1"}, b: acc{fb, "王小明", "wangxiaoming_2"}, same: true, about: "去掉姓"},
		{a: acc{ig, "王小明🌵 Ming", "wangxiaomingming_1"}, b: acc{fb, "王小明", "wangxiaoming_2"}, same: true, about: "中文名一樣"},
		{a: acc{ig, "Lin Mia", "linmia_1"}, b: acc{fb, "Mia Lin", "mialin_2"}, same: true, about: "姓名順序"},
		{a: acc{ig, "Wang Xiaoming", "wangxiaoming_1"}, b: acc{fb, "王小明", "wangxiaoming_2"}, same: true, about: "漢語拼音"},
		{a: acc{ig, "Hsiao-Ting Chang", "hsiaotingchang_1"}, b: acc{fb, "張曉婷", "zhangxiaoting_2"}, same: true, about: "護照拼音"},
		{a: acc{ig, "小華", "xiaohua_1"}, b: acc{fb, "王小明", "wangxiaoming_2"}, about: "只有一個字一樣"},
		{a: acc{ig, "王小民", "wangxiaomin_1"}, b: acc{fb, "王小明", "wangxiaoming_2"}, about: "差一個字"},
		{a: acc{ig, "王大明", "wangdaming_1"}, b: acc{fb, "王小明", "wangxiaoming_2"}, about: "兄弟"},
		{a: acc{ig, "Amy Chen", "amychen_1"}, b: acc{fb, "Amy Wang", "amywang_2"}, about: "英文名撞名"},
		{a: acc{ig, "阿明", "aming_1"}, b: acc{fb, "王小明", "wangxiaoming_2"}, about: "只有小名對得上"},
		{a: acc{ig, "Instagram 使用者", "instagramuser_1"}, b: acc{fb, "Facebook 使用者", "facebookuser_2"}, about: "刪掉的帳號"},
		{a: acc{ig, "王小明", "wangxiaoming_1"}, b: acc{ig, "小明", "xiaoming_2"}, about: "同一個平台"},
		{a: acc{ig, "小明", "xiaoming_1"}, b: acc{fb, "王小明", "wangxiaoming_2"}, more: []acc{{fb, "陳小明", "chenxiaoming_3"}}, about: "有兩個人都叫小明"},
		{a: acc{ig, "王小明", "wangxiaoming_1"}, b: acc{fb, "王小明", "wangxiaoming_2"}, more: []acc{{fb, "王小明", "wangxiaoming_3"}}, about: "同名同姓"},
	} {
		var c crowd
		a := c.add(x.a.source, x.a.name, x.a.folder, "嗨")
		b := c.add(x.b.source, x.b.name, x.b.folder, "嗨")
		for _, m := range x.more {
			c.add(m.source, m.name, m.folder, "嗨")
		}
		got := tone.Twins(&c.lib, nil)
		if (len(got) == 1) != x.same || len(got) > 1 {
			t.Errorf("%s：%+v", x.about, got)
			continue
		}
		if !x.same {
			continue
		}
		if !slices.Contains([]string{a + b, b + a}, got[0].A+got[0].B) || len(got[0].Why) == 0 {
			t.Errorf("%s 配錯或沒有理由：%+v", x.about, got[0])
		}
		if left := tone.Twins(&c.lib, func(a, b string) bool { return true }); len(left) != 0 {
			t.Errorf("%s：說過不是還在猜", x.about)
		}
	}
}

// 只靠小名不夠，但是加上你在那邊叫過他的名字就夠了嗎？要兩種線索都有才問。
func TestTwinCalled(t *testing.T) {
	var c crowd
	c.add("instagram", "阿明", "aming_1", "嗨", "在嗎")
	c.add("facebook", "王小明", "wangxiaoming_2", "嗨")
	c.lib.Convs[0].Msgs[1].Text = "小明！"
	got := tone.Twins(&c.lib, nil)
	if len(got) != 1 || !strings.Contains(strings.Join(got[0].Why, "；"), "叫過「小明」") {
		t.Errorf("%+v", got)
	}
}

// talkers 產生 n 個講話習慣不同的人，每人兩個平台、名字完全對不起來。
func talkers(c *crowd, n, lines int) (same map[string]string) {
	same = map[string]string{}
	rg := rand.New(rand.NewPCG(1, 2))
	common := []rune("今天明天吃飯上班下班天氣電影禮拜時間地方覺得應該可能剛剛等等")
	for i := range n {
		var own []string // 自己愛用的詞
		for range 12 {
			own = append(own, string([]rune{'一' + rune(rg.IntN(9000)), '一' + rune(rg.IntN(9000))}))
		}
		talk := func() (out []string) {
			for range lines {
				k := rg.IntN(len(common) - 4)
				s := string(common[k : k+4])
				if rg.IntN(3) == 0 {
					s += own[rg.IntN(len(own))]
				}
				out = append(out, s)
			}
			return out
		}
		a := c.add("instagram", fmt.Sprintf("ig%c%c", 'a'+i%26, 'a'+i/26), fmt.Sprintf("x_%d", i), talk()...)
		b := c.add("facebook", string([]rune{'甲' + rune(i), '戊' + rune(i*7), '壬' + rune(i*3)}), fmt.Sprintf("y_%d", i), talk()...)
		same[a], same[b] = b, a
	}
	return same
}

func TestTwinHabits(t *testing.T) {
	var c crowd
	same := talkers(&c, 40, 90)
	got, ok := tone.Twins(&c.lib, nil), 0
	for _, x := range got {
		if same[x.A] != x.B {
			t.Errorf("配錯：%+v", x)
		}
		if ok++; !strings.Contains(x.Why[0], "打字的習慣很像") {
			t.Errorf("理由：%v", x.Why)
		}
	}
	if ok < 30 {
		t.Errorf("40 個人只認出 %d 個", ok)
	}
	// 另一半不在時不能硬配
	lone := crowd{}
	for i, x := range c.lib.Convs {
		if (i/2)%2 == i%2 { // 每個人只留一個平台
			lone.lib.Convs = append(lone.lib.Convs, x)
		}
	}
	if got := tone.Twins(&lone.lib, nil); len(got) != 0 {
		t.Errorf("硬配了 %d 組", len(got))
	}
	// 標成私密的人，理由裡不能出現他說過的詞
	for _, x := range c.lib.Convs {
		x.Relation = chat.Private
	}
	for _, x := range tone.Twins(&c.lib, nil) {
		if strings.Contains(strings.Join(x.Why, ""), "「") {
			t.Errorf("私密的人露出用詞：%v", x.Why)
		}
	}
}

func TestTwinSpeed(t *testing.T) {
	var c crowd
	talkers(&c, 360, 1000) // 720 個對話、144 萬則
	at := time.Now()
	n := len(tone.Twins(&c.lib, nil))
	if d := time.Since(at); d > tonetest.Within(4*time.Second) {
		t.Errorf("花了 %v", d)
	} else {
		t.Logf("%d 組，%v", n, d)
	}
}
