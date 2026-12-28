package tonetest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// 大伺服器裡只講過一句話的你。
const (
	CrowdMe   = "路過的人（quiet_one）"
	CrowdSaid = "請問這裡可以潛水嗎"
)

// WriteCrowd 產生一份虛構的大伺服器匯出：八十個人都講了很多，你只講過一句。
func WriteCrowd(dir string) error {
	d := filepath.Join(dir, "crowd")
	if err := os.MkdirAll(d, 0o755); err != nil {
		return err
	}
	type msg map[string]any
	var ms []msg
	at := time.Date(2025, 5, 1, 20, 0, 0, 0, time.FixedZone("", 8*3600))
	say := func(id, name, nick, text string) {
		at = at.Add(time.Minute)
		ms = append(ms, msg{"id": fmt.Sprint(len(ms) + 1), "type": "Default", "timestamp": at.Format("2006-01-02T15:04:05.000-07:00"), "content": text,
			"author": msg{"id": id, "name": name, "nickname": nick, "isBot": false}, "attachments": []any{}, "stickers": []any{}})
	}
	for i := range 400 {
		say(fmt.Sprint(1000+i%80), fmt.Sprintf("member_%02d", i%80), fmt.Sprintf("成員%02d", i%80), "今天也來打一場吧")
		if i == 200 {
			say("7", "quiet_one", "路過的人", CrowdSaid)
		}
	}
	b, err := json.Marshal(msg{"guild": msg{"id": "77", "name": "超大伺服器"}, "channel": msg{"id": "771", "type": "GuildTextChat", "category": "一般", "name": "大廳"}, "messages": ms})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(d, "超大伺服器 - 一般 - 大廳 [771].json"), b, 0o644)
}
