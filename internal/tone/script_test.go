package tone

// 簡體和繁體的對照：同樣的人、時間、則數，逐句對應，看「別人或平台寫的字」和暱稱的結果要一樣。資料全部虛構。

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/lang"
)

// say 是一句話的兩種寫法：繁體、簡體。
type say [2]string

type scripted struct {
	i   int // 0 繁體，1 簡體
	lib chat.Library
}

var scriptStart = time.Date(2025, 3, 1, 20, 0, 0, 0, time.Local).UnixMilli()

func (s *scripted) conv(source, id, person string, name say) *chat.Conv {
	x := &chat.Conv{ID: source + ":inbox/" + id, Source: source, Title: name[s.i], Name: name[s.i], Person: person, People: []string{name[s.i], "me"}}
	s.lib.Convs = append(s.lib.Convs, x)
	s.lib.Me = map[string]string{"instagram": "me", "facebook": "me"}
	s.lib.Names = chat.NewNames()
	return x
}

func (s *scripted) msg(c *chat.Conv, me bool, t int64, text say) {
	who := c.Name
	if me {
		who = "me"
	}
	c.Msgs = append(c.Msgs, chat.Msg{Who: who, Me: me, T: t, Text: text[s.i]})
}

var (
	longPaste = say{
		"週末的市集整理給大家。" + strings.Repeat("攤位很多，逛起來很舒服。", 14) + "活動時間：三月八日下午。詳情請看海報，分享給大家。",
		"周末的市集整理给大家。" + strings.Repeat("摊位很多，逛起来很舒服。", 14) + "活动时间：三月八日下午。详情请看海报，分享给大家。",
	}
	longTyped = say{
		"我跟你說我今天真的累到不行" + strings.Repeat("然後又一直開會開到晚上", 16),
		"我跟你说我今天真的累到不行" + strings.Repeat("然后又一直开会开到晚上", 16),
	}
	canned = say{"謝謝你傳送訊息給我們，小編看到後會盡快回覆你喔。", "谢谢你发送消息给我们，小编看到后会尽快回复你哦。"}
	// 平台寫的句子，%s 是傳的人
	notes = []say{
		{"%s建立了群組。", "%s创建了群组。"},
		{"%s已將大明從群組中移除。", "%s已将大明从群组中移除。"},
		{"%s將群組命名為週末小隊。", "%s将群组命名为周末小队。"},
		{"%s新增了 3 位參與者。", "%s添加了 3 位参与者。"},
		{"%s分享了 2 則限時動態。", "%s分享了 2 条限时动态。"},
		{"%s已開始通話。", "%s已开始通话。"},
	}
)

// scriptRun 跑一遍，回傳要比的幾樣結果。
func scriptRun(t *testing.T, i int) map[string]string {
	t.Helper()
	s := &scripted{i: i}
	min := int64(60_000)

	// 另一半：聊最多、深夜多、常叫暱稱
	love := s.conv("instagram", "love_1", "love", say{"小樂", "小乐"})
	pal := s.conv("instagram", "pal_2", "pal", say{"阿哲", "阿哲"})
	for d := range 200 {
		day := scriptStart + int64(d)*24*3600_000
		night := day + 5*3600_000 // 01:00
		text := say{"這個週末要不要一起出來", "这个周末要不要一起出来"}
		if d%4 == 0 {
			text = say{"寶貝晚安，早點睡", "宝贝晚安，早点睡"}
		}
		s.msg(love, false, night, text)
		s.msg(love, true, night+min, say{fmt.Sprintf("好啊，我們說好第%d次了喔", d), fmt.Sprintf("好啊，我们说好第%d次了哦", d)})
		s.msg(pal, false, day, say{"作業寫完沒", "作业写完没"})
		s.msg(pal, true, day+min, say{fmt.Sprintf("還沒，剩下%d題等等再說", d), fmt.Sprintf("还没，剩下%d题等会再说", d)})
		s.msg(love, false, night+2*min, say{"你今天做了什麼", "你今天做了什么"})
		s.msg(love, true, night+3*min, say{fmt.Sprintf("整理了第%d箱東西", d), fmt.Sprintf("整理了第%d箱东西", d)})
		s.msg(pal, false, day+2*min, say{"下週要交什麼", "下周要交什么"})
		s.msg(pal, true, day+3*min, say{fmt.Sprintf("第%d份報告啦", d), fmt.Sprintf("第%d份报告啦", d)})
	}
	// 商家自動回覆和平台寫的句子
	shop := s.conv("instagram", "shop_3", "shop", say{"森林選物", "森林选物"})
	at := scriptStart
	s.msg(shop, true, at, say{"請問還有貨嗎", "请问还有货吗"})
	s.msg(shop, false, at+2000, canned)
	for k, n := range notes {
		s.msg(shop, false, at+int64(k+1)*3600_000, say{fmt.Sprintf(n[0], shop.Name), fmt.Sprintf(n[1], shop.Name)})
	}
	// 貼上的長文和自己打的長文
	s.msg(pal, true, scriptStart+300*24*3600_000, longPaste)
	s.msg(pal, true, scriptStart+301*24*3600_000, longTyped)
	// 刪掉的帳號
	s.conv("facebook", "gone_4", "gone", say{"Facebook 使用者", "Facebook 用户"})

	got := map[string]string{}
	s.lib.Quiet(chat.Mute{})
	var muted []string
	for _, c := range s.lib.Convs {
		for k, m := range c.Msgs {
			if m.Kind == chat.System {
				muted = append(muted, fmt.Sprintf("%s#%d", c.Person, k))
			}
		}
	}
	got["當通知拿掉的"] = strings.Join(muted, " ")

	var pastes []string
	for k := range pal.Msgs {
		if pasted(&pal.Msgs[k], pasteLen) {
			pastes = append(pastes, fmt.Sprint(k))
		}
	}
	got["貼上的"] = strings.Join(pastes, " ")

	r, err := Analyze(&s.lib, Options{Now: time.UnixMilli(scriptStart + 320*24*3600_000)})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{lang.Default, lang.ZhHans}[i]; r.Lang != want {
		t.Fatalf("選到 %q，要 %q", r.Lang, want)
	}
	var maybe []string
	for _, p := range r.Stats.People {
		if p.Maybe > 0 {
			maybe = append(maybe, fmt.Sprintf("%s=%d", p.ID, p.Maybe))
		}
	}
	slices.Sort(maybe)
	got["另一半的名次"] = strings.Join(maybe, " ")

	// 進出群組
	g := &chat.Conv{ID: "instagram:inbox/g_9", Source: "instagram", Group: true}
	names := map[string]string{"a": []string{"陳大華", "陈大华"}[i], "b": []string{"林美麗", "林美丽"}[i], "c": []string{"張偉", "张伟"}[i], "d": []string{"周傑", "周杰"}[i]}
	who := map[string]string{}
	for k, v := range names {
		who[v] = k
	}
	for k, x := range []struct {
		who  string
		text say
	}{
		{"a", say{"%s退出了群組", "%s退出了群聊"}},
		{"b", say{"%s離開了聊天", "%s离开了群组"}},
		{"c", say{"管理員已將%s從群組中移除", "管理员已将%s移出了群聊"}},
		{"d", say{"%s退出了群組", "%s退出群聊"}},
		{"d", say{"管理員邀請%s加入了群組", "管理员邀请%s加入了群聊"}},
	} {
		sender := names[x.who]
		if k == 2 || k == 4 {
			sender = "管理員"
		}
		g.Msgs = append(g.Msgs, chat.Msg{Who: sender, T: scriptStart + int64(k)*3600_000, Kind: chat.System, Text: fmt.Sprintf(x.text[i], names[x.who])})
	}
	left := goneAfter(&s.lib, []*chat.Conv{g}, func(_ *chat.Conv, m chat.Msg) string { return who[m.Who] }, names, map[string]int64{})
	got["退出群組的"] = fmt.Sprint(slices.Sorted(maps.Keys(left)))
	return got
}

func TestScriptsAgree(t *testing.T) {
	hant, hans := scriptRun(t, 0), scriptRun(t, 1)
	want := map[string]string{
		"當通知拿掉的": "shop#1 shop#2 shop#3 shop#4 shop#5 shop#6 shop#7",
		"貼上的":    "800", // 前面 200 天、每天 4 則之後的第一則長文
		"另一半的名次": "love=1",
		"退出群組的":  "[a b c]",
	}
	for k, v := range want {
		if hant[k] != v {
			t.Errorf("繁體 %s：%q，要 %q", k, hant[k], v)
		}
		if hans[k] != v {
			t.Errorf("簡體 %s：%q，要 %q", k, hans[k], v)
		}
	}
}

// 兩個帳號其實同一人：名字一個寫簡體、一個寫繁體，或一個是拼音。
func TestScriptTwins(t *testing.T) {
	for _, x := range []struct{ a, b, folderA, folderB string }{
		{"陈丽华", "陳麗華", "chenlihua_1", "chenlihua_2"},
		{"陳麗華", "陈丽华", "chenlihua_1", "chenlihua_2"},
		{"丽华", "陳麗華", "lihua_1", "chenlihua_2"},
		{"Chen Lihua", "陈丽华", "chenlihua_1", "chenlihua_2"},
		{"张晓婷", "張曉婷", "zhangxiaoting_1", "zhangxiaoting_2"},
	} {
		var lib chat.Library
		for k, a := range [][2]string{{x.a, x.folderA}, {x.b, x.folderB}} {
			source := []string{"instagram", "facebook"}[k]
			c := &chat.Conv{ID: source + ":inbox/" + a[1], Source: source, Title: a[0], Name: a[0], People: []string{a[0], "me"},
				Msgs: []chat.Msg{{Who: a[0], T: scriptStart, Text: "嗨"}, {Who: "me", Me: true, T: scriptStart + 1000, Text: "好"}}}
			c.Person = c.ID0()
			lib.Convs = append(lib.Convs, c)
		}
		if got := Twins(&lib, nil); len(got) != 1 {
			t.Errorf("%s 和 %s 沒配到：%+v", x.a, x.b, got)
		}
	}
	for _, n := range []string{"Instagram 使用者", "Instagram 用户", "Facebook 用戶", "已注销用户", "账号已注销"} {
		if !Nameless(n) {
			t.Errorf("%q 是刪掉的帳號", n)
		}
	}
}

// 真人聊天提到這些字，不可以當成系統訊息、貼上的或暱稱。
func TestScriptNotFooled(t *testing.T) {
	talk := []string{"他退群了", "你转发一下呗", "宝子们今天吃啥", "这个用户体验也太差了", "我刚加入了群聊，好吵", "他把我移出群聊了哈哈",
		"亲，在吗", "我把分享给大家的照片删了", "你邀请他加入群聊啊", "我创建了群组但是没人理我", "刚刚玩了游戏，轮到你了！快点"}
	s := &scripted{i: 1}
	c := s.conv("instagram", "f_1", "f", say{"", "小林"})
	for k, x := range talk {
		s.msg(c, k%2 == 0, scriptStart+int64(k)*60_000, say{"", x})
	}
	g := &chat.Conv{ID: "instagram:inbox/g_2", Source: "instagram", Group: true, Msgs: slices.Clone(c.Msgs)}
	left := goneAfter(&s.lib, []*chat.Conv{g}, func(_ *chat.Conv, m chat.Msg) string { return m.Who }, map[string]string{"f": "小林"}, map[string]int64{})
	if len(left) != 0 {
		t.Errorf("真人的話不算進出群：%v", left)
	}
	s.lib.Quiet(chat.Mute{})
	for _, m := range c.Msgs {
		if m.Kind != chat.Text {
			t.Errorf("真人的話被當成通知：%q", m.Text)
		}
		long := chat.Msg{Me: true, Kind: chat.Text, Text: strings.Repeat("今天真的很累然后什么都不想做", 14) + m.Text}
		if !strings.Contains(m.Text, "分享给大家") && pasted(&long, pasteLen) {
			t.Errorf("自己打的長文被當成貼上的：%q", m.Text)
		}
		if lang.Get(lang.ZhHans).Pet.MatchString(m.Text) {
			t.Errorf("對誰都講的不算暱稱：%q", m.Text)
		}
	}
}

func TestHansSituations(t *testing.T) {
	lp := lang.Get(lang.ZhHans)
	for _, x := range []struct {
		want        string
		they, reply []string
	}{
		{lang.SitBye, []string{"晚安啦", "我先睡了哦", "困死了早点休息吧", "那我去睡啦拜拜"}, nil},
		{lang.SitRefuse, nil, []string{"不行诶我明天要加班", "这次去不了了", "下次吧", "改天再约呗", "没空哦"}},
		{lang.SitComfort, []string{"今天好累啊", "我真的要崩溃了", "唉心情不太好", "被老板气死了", "最近压力好大"}, nil},
		{lang.SitGoodNews, []string{"我考上了！", "终于拿到offer了", "恭喜我吧我中奖了", "项目总算成功了"}, nil},
		{lang.SitPlan, []string{"周末有空吗", "明天几点出发", "要不要一起吃个饭", "礼拜六出来玩呀"}, nil},
		{lang.SitThanks, []string{"谢啦", "太感谢你了", "对不起我迟到了", "不好意思打扰一下"}, nil},
		{lang.SitGreet, []string{"嗨", "哈喽呀", "在吗", "早上好", "在干嘛呢"}, nil},
		{lang.SitJoke, []string{"哈哈哈你好离谱", "笑死我了", "hhh绝了", "你是白痴吗😂"}, nil},
		{lang.SitAsked, []string{"这个怎么弄", "你吃了吗", "为啥啊", "那家店在哪", "你觉得呢"}, nil},
		// 容易誤判的：裡面有像的字，但不是那回事
		{lang.SitChat, []string{"今天天气不错", "我到家了", "刚看完那部剧", "这个给你"}, []string{"好的收到", "那就这样吧", "嗯嗯"}},
		{lang.SitChat, nil, []string{"挺不错的", "差不多了", "了不起", "受不了他"}},
	} {
		for _, s := range x.they {
			if got := situation(lp, s, "嗯"); got != x.want {
				t.Errorf("對方說「%s」：%s，要 %s", s, lang.Name(got), lang.Name(x.want))
			}
		}
		for _, s := range x.reply {
			if got := situation(lp, "哦", s); got != x.want {
				t.Errorf("我回「%s」：%s，要 %s", s, lang.Name(got), lang.Name(x.want))
			}
		}
	}
}
