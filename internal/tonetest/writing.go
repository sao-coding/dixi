package tonetest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// 寫文章用的虛構資料：很愛連傳好幾則講一件事的人，還有一篇很像 AI 寫的文章。

// TellerSaid 是對方講的長段落，TellerPlace 有住址：都不能被挑進去。TellerSick 含敏感詞但不含聯絡方式，現在會留著。
const (
	TellerSaid  = "因為我那天剛好在旁邊所以我全部都看到了"
	TellerSick  = "後來醫生說要再觀察"
	TellerPlace = "中正路 88 號"
)

// WriteTeller 在 dir 產生一份 Instagram 匯出：短句聊天，加上很多段在講一件事的。
// 這個人常說「老實說」，從來不用破折號、「不是 A 而是 B」。
func WriteTeller(dir string) error {
	const me = "測試本人"
	enc := func(s string) string {
		var b strings.Builder
		for _, c := range []byte(s) {
			b.WriteRune(rune(c))
		}
		return b.String()
	}
	what := []string{"露營", "爬山", "做麵包", "種番茄", "修腳踏車", "學游泳", "養多肉", "釣魚", "拼模型", "騎車環島", "煮咖啡", "刷油漆"}
	spot := []string{"半路", "剛開始", "快結束的時候", "第二天", "弄到一半"}
	bad := []string{"下大雨", "發現東西忘在家", "整個歪掉", "手機沒電", "找不到路", "少買一個零件", "蚊子超多"}
	mood := []string{"超煩", "笑死", "有夠蠢", "傻眼", "累爆"}
	tell := []func(i int) []string{
		func(i int) []string {
			return []string{"欸我跟你說", "我昨天去" + what[i%12] + "啊", "本來想說很簡單隨便弄弄就好", "結果" + spot[i%5] + bad[i%7], "真的" + mood[i%5], "然後我就在那邊站了大概半小時不知道要幹嘛", "後來還是硬著頭皮弄完"}
		},
		func(i int) []string {
			return []string{"老實說" + what[i%12] + "沒有你想的那麼難", "因為最麻煩的只有前面準備的部分", "東西先放好後面就很快", "但是不要買太便宜的", "我之前貪便宜結果用兩次就壞了", "所以寧願多花一點"}
		},
		func(i int) []string {
			return []string{"你一定要去試試看" + what[i%12], "超好玩", "雖然我第一次弄的時候" + bad[i%7] + "整個很狼狽", "可是弄完那個成就感真的很爽", "反正你先跟我去一次再說"}
		},
		func(i int) []string {
			return []string{"有夠煩", "我這禮拜" + what[i%12] + "的東西又" + bad[i%7], "店員還跟我說是我自己的問題", "老實說我真的懶得吵所以就算了", "而且重弄一次又要一整個下午", "氣死"}
		},
	}
	type msg map[string]any
	base := time.Date(2025, 2, 1, 20, 0, 0, 0, time.Local)
	for k, name := range []string{"王大明", "林小華", "陳美麗", "張三豐", "李四光", "周五倫", "吳六奇", "鄭七巧"} {
		var ms []msg
		say := func(who string, t time.Time, text string) {
			ms = append(ms, msg{"sender_name": enc(who), "timestamp_ms": t.UnixMilli(), "content": enc(text)})
		}
		for i := range 48 {
			t := base.Add(time.Duration(i*30+k) * time.Hour)
			for j, l := range []string{"0在嗎", "1在", "0晚餐吃什麼" + what[(i+k)%12], "1還沒想欸", "1你咧", "0" + mood[i%5], "1笑死", "1好喔" + spot[(i+k)%5]} {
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
			say(name, t, "最近在幹嘛")
			for j, l := range tell[(i/2+k)%4](i + k*5) {
				say(me, t.Add(time.Duration(20+j*25)*time.Second), l)
				if j == 2 { // 中間插一句，不算打斷
					say(name, t.Add(time.Duration(30+j*25)*time.Second), "嗯嗯")
				}
			}
			t = t.Add(9 * time.Hour)
			switch i % 6 {
			case 0:
				for j := range 4 {
					say(name, t.Add(time.Duration(j*20)*time.Second), TellerSaid+what[(i+j)%12])
				}
			case 2:
				for j, l := range []string{"我跟你說我阿公上禮拜", "突然不舒服所以我們就趕快送醫院", TellerSick + what[i%12], "因為他本來就很不愛看醫生", "結果這次真的嚇到大家"} {
					say(me, t.Add(time.Duration(j*20)*time.Second), l)
				}
			case 4:
				for j, l := range []string{"我後來發現一間超好吃的麵店", "因為老闆是自己擀麵所以每天只賣到中午", "在" + TellerPlace, "但是要早點去", "不然真的會排很久然後就賣完了", "我上次就是太晚到結果白跑一趟所以超氣的"} {
					say(me, t.Add(time.Duration(j*20)*time.Second), l)
				}
			}
		}
		d := filepath.Join(dir, "instagram-teller", "your_instagram_activity", "messages", "inbox", fmt.Sprintf("t%d", k))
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

// AIPost 是很像 AI 寫的貼文，每一種毛病都有一點。虛構的。
const AIPost = `在這個步調飛快的時代，露營早已成為許多人的選擇。

上週末我去了一趟山上，本來以為會很輕鬆。露營不是逃離生活，而是重新認識自己。

重點是：帳篷搭到一半就下雨了——我整個人淋得很狼狽。

- ⛺ 帳篷搭了 2 小時才好
- 🔥 火怎麼點都點不起來
- 🌧 睡袋全部濕掉

說白了，準備不足就是會付出代價。歡迎在底下留言分享你的經驗！`

// HumanPost 是一般人寫的貼文，不應該抓到東西。虛構的。
const HumanPost = `上週末去露營，帳篷搭到一半下雨。

我跟你說，那個說明書根本是畫給已經會搭的人看的，我站在雨裡面翻了大概二十分鐘，最後是隔壁的阿伯看不下去跑來幫忙。

超丟臉。

睡袋濕了一半，火也點不起來，晚餐就吃那包本來要當早餐的吐司。隔天早上天氣好得很誇張，好像前一天什麼事都沒發生過一樣，然後我們就在那邊曬了三個小時的東西。

下次還是會去吧，但我要先在家裡練習搭一次。`

var targetRE = regexp.MustCompile(`(?m)^【(\d+)】(（可以刪）)?\n原文：((?s:.*?))\n問題：`)

// writing 是假的 AI 對代筆那幾種要求的回覆。Antigravity 和 Claude Code 共用。
func writing(q string) (string, bool) {
	switch {
	case strings.Contains(q, "問出只有他自己知道的事"):
		return "1. 那天最狼狽的是哪一段？\n2. 有沒有花多久、花多少錢的數字？\n3. 之後還會想去嗎？", true
	case strings.Contains(q, "請只改標出來的這幾處"):
		var b strings.Builder
		for _, m := range targetRE.FindAllStringSubmatch(q, -1) {
			now := "（刪掉）"
			switch was := m[3]; {
			case strings.Contains(was, "而是"):
				now = "露營就是去山上認識一下自己。"
			case strings.Contains(was, "重點是"):
				now = "帳篷搭到一半就下雨了，我整個人淋得很狼狽。"
			case strings.Contains(was, "⛺"):
				now = "帳篷搭了 2 小時才好，火怎麼點都點不起來，睡袋全部濕掉。"
			case strings.Contains(was, "說白了"):
				now = "準備不夠就是這樣。"
			}
			fmt.Fprintf(&b, "【%s】\n%s\n", m[1], now)
		}
		return b.String(), true
	case strings.HasPrefix(q, "請幫我寫一篇要發在"):
		return strings.ReplaceAll(AIPost, "上週末我去了一趟山上，本來以為會很輕鬆。", "綜上所述，這是一般 AI 寫的。") + "\n\n讓我們一起走進山林！", true
	}
	return "", false
}
