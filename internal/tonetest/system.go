package tonetest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Messenger 自己寫進對話裡的句子，名字都是虛構的。
// SystemMine 是你做的事，匯出時寫成「你」；SystemTheirs 是對方做的，%s 是對方的名字，沒有 %s 的是平台遮掉名字或直接寫給你看的。
var (
	SystemMine = []string{
		"你在足球以 12 分刷新個人紀錄！", "你玩籃球以 1,020 分破了高分紀錄。", "你現在是 Basketball 排行榜的首位！", "你邀請趙一一在足球進行對戰。",
		"你退出了此群組。", "你已加入了此群組。", "你建立了此群組。", "你從群組移除了錢二二。", "你從群組移除了 錢二二 。", "你將 3 位參與者從群組中移除。", "你將群組命名為「宵夜，團」。", "你已將錢二二新增為群組管理員。", "你開啟了成員資格審核功能，將會審核群組加入申請。",
		"你已開始通話。", "你已停止分享視訊。", "你建立了提醒：還書", "你已將通話提醒時間更新為 5月3日 週五下午3:00 。", "你已將趙一一新增到 Messenger。", "你和 趙一一 現在可以看到對方了。", "你釘選了一則訊息。",
	}
	SystemTheirs = []string{
		"%s剛剛玩了遊戲，換你了！", "%s 還剩 3 球。現在輪到 測試本人。", "%s 失誤！現在輪到 測試本人。", "%s 未能讓任何球入袋！現在輪到 測試本人。", "%s 未能讓 8 號球入袋！現在輪到 測試本人。", "%s 剩下 1 球。現在輪到 測試本人。", "%s 打了 2 球入袋。現在輪到 測試本人。", "%s 讓 1 球入袋。現在輪到 測試本人。",
		"%s 犯規！測試本人 可打自由球。", "%s 讓 1 球入袋，後來卻犯規！測試本人 可打自由球。", "%s 打 2 球入袋，接著卻犯規！測試本人 可打自由球。", "%s 剩下 1 球，接著卻犯規了！測試本人 可打自由球。", "%s 打敗 測試本人！測試本人 會想重比嗎？", "%s 比輸了 測試本人！%s 會想重比嗎？",
		"%s 挑戰你進行一場8號球比賽", "%s 已有#汽車 12 了! 來解鎖它吧! 🏎", "%s 已有#汽車12了! 來解鎖它吧! 🏎", "%s 解锁了汽车 #12 ! 🚘",
		"%s退出了此群組。", "%s 退出了此群組。", "%s建立了群組。", "%s 新增了 2 位參與者。", "%s將你從群組移除。", "%s將錢二二新增為群組管理員。", "%s將群組命名為宵夜團。", "%s 已開始進行通話。", "%s已將你新增到 Messenger。", "%s 剛加入了 Messenger！搶頭香，成為第一個傳送歡迎訊息或貼圖的人。",
		"2 位聯絡人退出了此群組。", "2 位聯絡人已加入此群組。", "3 位聯絡人將你從群組中移除。", "一位聯絡人已停止觀看你的視訊。", "你透過廣告開啟了這個對話。", "你因為玩 五子棋 開啟了這個對話。", "你透過連結進入此對話，且 趙一一 可以看見你使用該連結。若你不想再收到對方傳送的訊息，你可以關閉訊息通知。",
		"fake_01 created a poll: 晚餐吃什麼.", "fake_01 voted for 火鍋 in the poll.", "Video chat started", "Video chat ended",
	}
	// SystemTyped 長得像，但真的是人打的。
	SystemTyped = []string{
		"我剛剛玩了遊戲，換你了！", "剛剛玩了遊戲，換你了", "你退出了群組喔？", "他退出了此群組。好好笑", "他把我從群組移除了。", "你將他從群組移除。然後呢", "你從群組移除了他喔，為什麼。", "你建立了提醒嗎", "你現在是排行榜第一名！", "現在輪到 你了。",
		"失誤！現在輪到我了", "我玩籃球破了高分紀錄。", "你在哪", "犯規！可以打自由球", "他打敗我了！你會想重比嗎？", "幫我把他新增為管理員。", "群組命名為宵夜團好了。", "你已開始通話了嗎。", "可以看到對方了。", "video chat started 了嗎", "我投給火鍋 in the poll.", "提醒：明天要帶傘", "你釘選了那則訊息喔",
	}
)

// WriteSystem 產生夾著這些句子的匯出，資料夾叫 facebook-system。每一句各出現一次。
func WriteSystem(dir string) error {
	const me, base = "測試本人", int64(1735689600000)
	enc := func(s string) string {
		var b strings.Builder
		for _, c := range []byte(s) {
			b.WriteRune(rune(c))
		}
		return b.String()
	}
	for k, name := range []string{"趙一一", "Fake Chen"} {
		var ms []map[string]any
		t := base + int64(k)*1e6
		say := func(who, text string) {
			t += 60e3
			ms = append(ms, map[string]any{"sender_name": enc(who), "timestamp_ms": t, "content": enc(text)})
		}
		for i := range 40 {
			t = base + int64(k)*1e6 + int64(i)*40*3600e3
			say(name, []string{"在嗎", "你吃飽沒", "要不要出門"}[i%3])
			say(me, []string{"在啊", "還沒", "好累"}[i%3])
			say(name, []string{"蛤", "真的喔"}[i%2])
			say(me, []string{"對啊", "哈哈哈", "走"}[i%3]+strings.Repeat("啦", i%4))
		}
		if k == 0 {
			for i, s := range SystemMine {
				t = base + int64(100+i)*40*3600e3
				say(me, s)
			}
			for i, s := range SystemTyped {
				t = base + int64(200+i)*40*3600e3
				say([]string{me, name}[i%2], s)
			}
		}
		for i, s := range SystemTheirs {
			t = base + int64(300+i)*40*3600e3 + int64(k)
			say(name, strings.ReplaceAll(s, "%s", name))
		}
		b, err := json.Marshal(map[string]any{"title": enc(name), "participants": []map[string]string{{"name": enc(name)}, {"name": enc(me)}}, "messages": ms})
		if err != nil {
			return err
		}
		d := filepath.Join(dir, "facebook-system", "messages", "inbox", fmt.Sprintf("system_%d", k))
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(d, "message_1.json"), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}
