package tonetest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// WriteServers 產生三個虛構的 Discord 伺服器。
//
// 「週末桌遊團」什麼都有：沒有分類的頻道、分類、討論串、論壇、語音、舞台、公告，還有你沒說過話的、
// 沒有人說話的、只有幾則的、所在頻道沒有匯出的討論串，和名字很長的頻道。
// 「老同事」只有兩個頻道，其中一個跟別的伺服器同名。「路過看看」你一句話都沒說過。
func WriteServers(dir string) error {
	type msg map[string]any
	who := map[string]msg{}
	for _, x := range [][2]string{{"tester_01", "小測"}, {"boss_table", "桌長"}, {"little_tree", "小樹"}, {"chess_a", "阿棋"}, {"night_owl", "夜貓"}, {"ex_colleague", "前輩阿德"}, {"dice", "擲骰機器人"}} {
		who[x[1]] = msg{"id": x[0], "name": x[0], "nickname": x[1], "isBot": x[0] == "dice"}
	}
	const me = "小測"
	type room struct {
		guild, title, id, kind, folder, name string
		days, every                          int // 說幾次，隔幾天一次
		hour                                 int
		order                                []string // 一次裡誰照順序說話
		mine, theirs                         []string
	}
	a, b := [2]string{"201", "週末桌遊團"}, [2]string{"202", "老同事"}
	rooms := []room{
		{a[0], a[1], "s1", "GuildTextChat", "", "大廳", 220, 2, 20, []string{"桌長", "阿棋", "小樹", me, "阿棋", "小樹"},
			[]string{"我都可以啦", "哈哈哈真的", "等等再說", "今天好累欸", "收到"}, []string{"有人在嗎", "今天天氣不錯", "我先去吃飯", "剛剛下班", "這週好忙"}},
		{a[0], a[1], "s2", "GuildTextChat", "聊天區", "約團", 130, 3, 21, []string{"桌長", me, "小樹"},
			[]string{"我禮拜六下午可以揪團，不過要先問一下室友要不要一起", "這次揪團算我一個，我帶上次那盒卡坦過去", "幫我保留一個位子，我大概七點半會到"}, []string{"這週誰要揪團", "卡坦還差一個人", "地點一樣嗎"}},
		{a[0], a[1], "s3", "GuildTextChat", "聊天區", "深夜食堂", 90, 4, 24, []string{"夜貓", me, me, "夜貓"},
			[]string{"餓😂", "泡麵😂", "好餓喔", "還沒睡"}, []string{"有人要吃宵夜嗎", "鹽酥雞開到幾點", "我又睡不著"}},
		{a[0], a[1], "s4", "GuildTextChat", "聊天區", "冷掉的頻道", 2, 30, 15, []string{"小樹", me}, []string{"好喔"}, []string{"這個頻道要幹嘛"}},
		{a[0], a[1], "s5", "GuildPublicThread", "約團", "阿瓦隆檢討會", 25, 1, 19, []string{"桌長", me, "阿棋"}, []string{"我是好人啦", "梅林太明顯了"}, []string{"刺客到底是誰", "下次換我當梅林"}},
		{a[0], a[1], "s6", "GuildNews", "公告區", "社團公告", 30, 14, 12, []string{"桌長", "小樹"}, nil, []string{"本月聚會時間公布", "請大家記得繳場地費", "場地換到二樓"}},
		{a[0], a[1], "s7", "GuildForum", "公告區", "新手問答", 8, 20, 13, []string{"阿棋", me}, []string{"看規則書第三頁"}, []string{"第一次玩要準備什麼"}},
		{a[0], a[1], "s8", "GuildPublicThread", "新手問答", "第一次玩卡坦", 20, 1, 14, []string{"小樹", "桌長"}, nil, []string{"強盜要放哪裡", "先蓋路還是先蓋村莊"}},
		{a[0], a[1], "s9", "GuildVoiceChat", "語音", "週五開團", 40, 7, 22, []string{"小樹", me}, []string{"我開麥了聽得到嗎", "等我一下我拿耳機"}, []string{"你那邊有回音", "可以開始了"}},
		{a[0], a[1], "s10", "GuildStageVoice", "語音", "主持人舞台", 0, 1, 20, nil, nil, nil},
		{a[0], a[1], "s11", "GuildPublicThread", "舊活動", "去年的聖誕交換禮物", 6, 1, 18, []string{"夜貓", me}, []string{"我抽到襪子"}, []string{"誰準備了襪子"}},
		{a[0], a[1], "s12", "GuildTextChat", "名字取得非常長的分類拿來看版面會不會壞掉", "名字也取得非常非常長的頻道拿來看會不會被切掉", 12, 5, 16, []string{"桌長", me}, []string{"這名字也太長"}, []string{"我故意的"}},
		{b[0], b[1], "w1", "GuildTextChat", "", "大廳", 60, 6, 13, []string{"前輩阿德", me}, []string{"前輩好，最近還順利嗎", "那個案子後來怎麼樣了"}, []string{"還不是老樣子", "主管換人了"}},
		{b[0], b[1], "w2", "GuildTextChat", "閒聊", "午餐吃什麼", 30, 9, 12, []string{"前輩阿德", me, "前輩阿德"}, []string{"便當", "隨便"}, []string{"今天吃什麼", "又是便當"}},
		{"203", "路過看看", "x1", "GuildTextChat", "", "大廳", 20, 3, 13, []string{"前輩阿德", "桌長"}, nil, []string{"歡迎新朋友", "這裡好冷清"}},
	}
	for k, x := range rooms {
		ms := []msg{}
		n := 0
		add := func(t time.Time, w, text, kind string) {
			n++
			ms = append(ms, msg{"id": fmt.Sprint(x.id, "-", n), "type": kind, "timestamp": t.Format("2006-01-02T15:04:05.000-07:00"), "content": text, "author": who[w], "attachments": []any{}, "stickers": []any{}})
		}
		for i := range x.days {
			t := time.Date(2024, 2, 3+i*x.every, x.hour, 7*k%50, 0, 0, time.FixedZone("", 8*3600))
			if i%30 > 24 && x.days > 100 { // 有幾個月特別熱鬧
				continue
			}
			for j, w := range x.order {
				from := x.theirs
				if w == me {
					from = x.mine
				}
				said := from[(i+j)%len(from)]
				if len([]rune(said)) > 15 { // 長句不會每次都一模一樣
					said = fmt.Sprintf("%d 號這次，", i+1) + said
				}
				add(t.Add(time.Duration(j)*40*time.Second), w, said+ends[(i+j*2)%len(ends)], "Default")
			}
			if i%9 == 0 && len(x.order) > 0 {
				add(t.Add(6*time.Minute), x.order[0], "!roll 2d6", "Default")
				add(t.Add(6*time.Minute+time.Second), "擲骰機器人", "擲出 7", "Default")
			}
		}
		if len(ms) == 0 {
			add(time.Date(2024, 5, 1, 20, 0, 0, 0, time.UTC), "桌長", "Started a stage.", "StageStart")
		}
		v := msg{"guild": msg{"id": x.guild, "name": x.title}, "channel": msg{"id": x.id, "type": x.kind, "categoryId": "9", "category": x.folder, "name": x.name}, "messages": ms}
		blob, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(dir, "discord-servers"), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "discord-servers", x.id+".json"), blob, 0o644); err != nil {
			return err
		}
	}
	return nil
}
