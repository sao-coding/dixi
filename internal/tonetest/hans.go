package tonetest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// 寫簡體的人的虛構資料：聊天短句、大陸的語助詞和笑法，加上幾段在講一件事的。全部是編的。

// WriteHans 在 dir 產生一份 Instagram 匯出。
func WriteHans(dir string) error {
	const me = "测试本人"
	enc := func(s string) string {
		r := make([]rune, len(s))
		for i := range len(s) {
			r[i] = rune(s[i])
		}
		return string(r)
	}
	what := []string{"露营", "爬山", "烤面包", "种番茄", "修自行车", "学游泳", "养多肉", "钓鱼", "拼模型", "骑车环湖", "煮咖啡", "刷墙"}
	bad := []string{"下大雨", "发现东西忘家里了", "整个歪掉", "手机没电", "找不到路", "少买一个零件", "蚊子超多"}
	mood := []string{"无语了", "笑死", "真的服了", "hhh", "累瘫"}
	chats := [][]string{
		{"0在吗", "1在呗", "0晚上吃啥", "1还没想好哈", "1你呢", "0随便吧", "1那吃面咯", "1好哒"},
		{"0这周末有空吗", "1有啊", "1咋了", "0一起出来呗", "1行啊没问题哈哈哈", "1几点嘛"},
		{"0今天好累啊", "1怎么啦", "0加班到十点", "1辛苦啦", "1早点睡呀"},
		{"0我考上了！", "1真的假的", "1恭喜恭喜", "1太棒啦~"},
		{"0帮我带杯咖啡", "1不行诶 我没出门", "1下次吧", "0好吧", "1hhh别生气嘛"},
	}
	tell := []func(i int) []string{
		func(i int) []string {
			return []string{"哎我跟你说", "我昨天去" + what[i%12] + "了", "本来想着很简单随便弄弄就好", "结果刚开始就" + bad[i%7], "真的" + mood[i%5], "然后我就在那儿站了大概半小时不知道干嘛", "后来还是硬着头皮弄完了"}
		},
		func(i int) []string {
			return []string{"说实话" + what[i%12] + "没有你想的那么难", "因为最麻烦的只有前面准备的部分", "东西先放好后面就很快", "但是别买太便宜的", "我之前图便宜结果用两次就坏了", "所以宁愿多花点钱"}
		},
		func(i int) []string {
			return []string{"你一定要去试试" + what[i%12], "超好玩", "虽然我第一次弄的时候" + bad[i%7] + "整个很狼狈", "可是弄完那个成就感真的很爽", "反正你先跟我去一次再说呗"}
		},
		func(i int) []string {
			return []string{"好烦啊", "我这周" + what[i%12] + "的东西又" + bad[i%7], "店员还跟我说是我自己的问题", "说实话我真的懒得吵所以就算了", "而且重弄一次又要一整个下午", "气死"}
		},
	}
	type msg map[string]any
	base := time.Date(2025, 2, 1, 20, 0, 0, 0, time.Local)
	for k, name := range []string{"王小明", "林晓华", "陈丽丽", "张伟", "李娜", "周杰", "吴敏", "郑强"} {
		var ms []msg
		say := func(who string, t time.Time, text string) {
			ms = append(ms, msg{"sender_name": enc(who), "timestamp_ms": t.UnixMilli(), "content": enc(text)})
		}
		for i := range 48 {
			t := base.Add(time.Duration(i*30+k) * time.Hour)
			for j, l := range chats[(i+k)%len(chats)] {
				who := name
				if l[0] == '1' {
					who = me
				}
				say(who, t.Add(time.Duration(j*20)*time.Second), l[1:])
			}
			if i%2 != 0 {
				continue
			}
			t = t.Add(8 * time.Hour)
			say(name, t, "最近在干嘛")
			for j, l := range tell[(i/2+k)%4](i + k*5) {
				say(me, t.Add(time.Duration(20+j*25)*time.Second), l)
				if j == 2 { // 中间插一句，不算打断
					say(name, t.Add(time.Duration(30+j*25)*time.Second), "嗯嗯")
				}
			}
		}
		d := filepath.Join(dir, "instagram-hans", "your_instagram_activity", "messages", "inbox", fmt.Sprintf("h%d", k))
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
		for i, j := 0, len(ms)-1; i < j; i, j = i+1, j-1 {
			ms[i], ms[j] = ms[j], ms[i]
		}
		b, err := json.Marshal(msg{"title": enc(name), "participants": []msg{{"name": enc(name)}, {"name": enc(me)}}, "messages": ms})
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(d, "message_1.json"), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// HansHumanPost 是大陸口吻、人寫的貼文：有一兩個大家也常用的詞，整篇不該到要改的程度。虛構的。
const HansHumanPost = `上周末去露营，帐篷搭到一半下雨了。

说实话那个说明书根本是画给已经会搭的人看的，我站在雨里翻了二十多分钟，最后是隔壁大叔看不下去，跑过来帮忙。他说了句“这杆子插反了”，我当场社死……

睡袋湿了一半，火也点不着，晚饭就啃那包本来当早饭的面包。第二天天气好得离谱，好像前一天啥事都没发生过——我们就在那儿晒了三个小时东西。

下次还去，但得先在家练一遍。你们露营翻过车吗？`

// HansAIPost 是很像 AI 寫的簡體貼文。虛構的。
const HansAIPost = `在这个步调飞快的时代，露营早已成为许多人的选择。

上周末我去了一趟山里，本以为会很轻松。露营不是逃离生活，而是重新认识自己。

重点是：帐篷搭到一半就下雨了——整个人淋得很狼狈。

- ⛺ 帐篷搭了 2 小时才好
- 🔥 火怎么点都点不着
- 🌧 睡袋全部湿掉

说白了，准备不足就是会付出代价。让我们携手走进山林，未来可期！欢迎在评论区留言分享你的经验。`
