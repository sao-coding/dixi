package tonetest

import (
	"encoding/json"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// 做人格要分清楚的人。名字和內容都是虛構的。
const (
	Lover   = "陳小美"       // 另一半：聊最多、常聊到半夜、叫暱稱
	Elder   = "黃主任"       // 長輩／工作：客氣，在 Messenger
	Buddy   = "王大明"       // 朋友：短短的
	Friend2 = "林小華"       // 朋友
	English = "Kevin Lee" // 整段用英文
	Old     = "周老同學"      // Messenger 上打得比較長、會打句號
)

// Pasted 是我貼上去的三則，OwnLong 是自己打的長訊息和短清單，不能被當成貼上的。
var (
	Pasted = []string{
		"營隊注意事項\n1. 早上七點半在火車站前面集合，逾時不候\n2. 記得帶健保卡、環保杯、換洗衣物和雨具\n3. 費用當天收現金八百元，找零請自備\n4. 住宿四人一間，想換房的請先跟各組組長說\n5. 身體不舒服的人要在出發前一天晚上告知總召\n6. 活動期間請勿自行離開營區，晚上十一點熄燈\n7. 回程大約下午五點抵達車站，請家人準時接送\n以上有任何問題都可以直接問我",
		"**讀書會共筆** 這週的範圍是第三章到第五章，請大家先看過。\n\n## 分工\n\n第三章由第一組整理重點，第四章由第二組負責例題，第五章由第三組出五題練習。每一組最晚星期四晚上十二點以前把檔案放到共用資料夾，檔名請照之前的格式。\n\n## 其他\n\n遲交的組別下次要請大家喝飲料，缺席的人請自己找組員補進度，不要到考前才問。",
		"以下是主辦單位寄來的活動說明，分享給大家參考。本次市集將於週末兩天在河濱公園舉行，攤位採事先登記制，每一攤提供一張桌子和兩張椅子，電力需要另外申請。參加者請於活動前一週完成匯款並回傳收據，逾期視同放棄。遇雨延期，延期日期另行公告，已繳費用不退還。詳情請見 https://example.com/market/2025/signup 並留意信箱通知。如需素食便當請在表單備註欄填寫。",
	}
	OwnLong = []string{
		"我跟你說我今天真的超級無敵倒楣早上出門忘記帶鑰匙結果回去拿又錯過公車只好騎腳踏車去結果半路下大雨全身濕透到公司才發現今天是補假根本不用上班我站在門口看著那扇鎖起來的玻璃門整個人傻掉然後手機還沒電連叫車都沒辦法只好淋雨騎回家路上還被水窪濺了一身回到家發現鑰匙又忘在公司門口的信箱上面我真的不知道今天到底是怎樣啦誰來救救我拜託請我喝一杯熱的好不好",
		"1. 牛奶\n2. 蛋\n3. 吐司",
	}
)

// WritePersona 在 dir 產生 2025 年一整年的虛構聊天：Instagram 和 Messenger 各一份。
func WritePersona(dir string) error {
	const me = "測試本人"
	enc := func(s string) string {
		var b strings.Builder
		for _, c := range []byte(s) {
			b.WriteRune(rune(c))
		}
		return b.String()
	}
	type msg map[string]any
	r := rand.New(rand.NewPCG(3, 5))
	one := func(xs ...string) string { return xs[r.IntN(len(xs))] }
	at := func(day, hour int) time.Time { return time.Date(2025, 1, 1+day, hour, r.IntN(50), 0, 0, time.Local) }
	write := func(app, name string, ms []msg) error {
		d := filepath.Join(dir, app+"-persona", "your_"+app+"_activity", "messages", "inbox", "p"+filepath.Base(name))
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
		b, err := json.Marshal(msg{"title": enc(name), "participants": []msg{{"name": enc(name)}, {"name": enc(me)}}, "messages": ms})
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(d, "message_1.json"), b, 0o644)
	}
	// talk 是一段來回：對方一句、我回一到兩句
	talk := func(ms *[]msg, name string, t time.Time, them string, mine ...string) {
		put := func(who, text string, after int) {
			*ms = append(*ms, msg{"sender_name": enc(who), "timestamp_ms": t.Add(time.Duration(after) * time.Second).UnixMilli(), "content": enc(text)})
		}
		// 前面先寒暄一輪，才有夠長的上文可以當範例
		hi := map[string][2]string{Lover: {"在嗎寶貝", "在喔～"}, Elder: {"在忙嗎？", "您好，請說。"}, Old: {"在嗎？", "在喔。"}, English: {"hey", "hey there"}}[name]
		if hi[0] == "" {
			hi = [2]string{"欸", "嗯"}
		}
		put(name, hi[0], -60)
		put(me, hi[1], -40)
		put(name, them, 0)
		for i, m := range mine {
			put(me, m, 20+i*15)
		}
	}
	tail := func() string { return one("", "", "啦", "欸", "喔", "吧") }

	var lover, buddy, second, elder, eng, old []msg
	for d := range 360 {
		// 另一半：幾乎每天，一半在半夜
		for i := range 3 {
			hour := 12 + i*4
			if i == 0 {
				hour = 1
			}
			talk(&lover, Lover, at(d, hour), one("寶貝你睡了嗎", "今天有沒有想我", "親愛的吃飯沒", "你在幹嘛", "晚安寶貝"),
				one("還沒呢寶貝～", "想你想你～", "親愛的我剛忙完～", "寶貝晚安～", "等等打給你～")+one("", "❤️", "❤️❤️"), one("你快去睡～", "明天見喔～", "抱一個～"))
		}
		if d%2 == 0 {
			talk(&buddy, Buddy, at(d, 14), one("要不要打球", "晚餐吃啥", "你看那個了沒", "在嗎"), one("好啊", "走", "笑死", "等我一下", "蛤真的假的")+tail())
			talk(&second, Friend2, at(d, 19), one("週末有空嗎", "我好累", "幫我看一下", "你猜怎樣"), one("有空", "辛苦了", "丟過來", "怎樣怎樣")+tail(), one("笑死", "XD", "快說"))
		}
		if d%3 != 9 {
			talk(&elder, Elder, at(d, 10), one("下週的報告進度如何？", "明天會議改到下午。", "這份資料麻煩你確認一下。"),
				one("好的，我今天下班前整理好寄給您。", "收到，謝謝主任提醒，我會準時出席。", "沒問題，我確認完再跟您回報。"), one("再麻煩您了，謝謝。", "辛苦您了。"))
			talk(&eng, English, at(d, 21), one("are you free this weekend", "did you finish the report", "how was your trip to the coast", "what are you doing tonight"),
				one("yes I think I can make it on Saturday", "not yet but I will send it tomorrow morning", "it was really great and the food was amazing", "just watching a movie at home with my cat"))
			talk(&old, Old, at(d, 16), one("最近過得如何？", "有看到同學會的消息嗎？", "你還住在原本那邊嗎？"),
				one("最近還可以，就是工作比較忙一點，假日大多待在家裡休息。", "有看到喔，我那天應該可以去，到時候再一起約搭車吧。", "對啊還在原本那邊，你有經過的話記得跟我說一聲。"), one("下次約出來再慢慢聊吧。", "你那邊呢？最近好嗎？"))
		}
	}
	// 一週吵架一樣的爆量：六月第一週
	for i := range 80 {
		talk(&buddy, Buddy, time.Date(2025, 6, 2+i%6, 12+i%9, i%60, 30, 0, time.Local), "你到底什麼意思", "為什麼啦？？", "我不是說過了嗎！！", "你有在聽嗎？！")
	}
	for i, p := range append(append([]string{}, Pasted...), OwnLong...) {
		talk(&second, Friend2, time.Date(2025, 11, 3+i, 15, 0, 0, 0, time.Local), "傳給我一下", p)
	}
	for _, x := range []struct {
		app, name string
		ms        []msg
	}{{"instagram", Lover, lover}, {"instagram", Buddy, buddy}, {"instagram", Friend2, second}, {"instagram", English, eng}, {"facebook", Elder, elder}, {"facebook", Old, old}} {
		if err := write(x.app, x.name, x.ms); err != nil {
			return err
		}
	}
	return nil
}
