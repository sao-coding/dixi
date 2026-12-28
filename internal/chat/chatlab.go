package chat

import (
	"encoding/json/jsontext"
	"strings"
)

// ChatLab 的檔案由 chatfile 讀，讀進來跟 dixi-chat 一樣，見 import_dixichat.go。這裡只負責認檔案，和各平台的名稱。

func isChatLab(top map[string]jsontext.Value) bool {
	return top["chatlab"].Kind() == '{' && top["meta"].Kind() == '{' && top["messages"].Kind() == '['
}

// 從檔案來的平台在畫面上叫什麼。沒有列到的用檔案裡寫的代號。
const otherApps = `wechat 微信|wecom 企業微信|qq QQ|dingtalk 釘釘|feishu 飛書|douyin 抖音|xiaohongshu 小紅書|weibo 微博|bilibili B 站|lineworks LINE WORKS|kakaotalk KakaoTalk|
band BAND|zalo Zalo|viber Viber|vk VK|threads Threads|x X|snapchat Snapchat|tiktok TikTok|whatsapp WhatsApp|telegram Telegram|signal Signal|imessage iMessage|sms 簡訊|
slack Slack|teams Microsoft Teams|googlechat Google Chat|matrix Matrix|skype Skype|threema Threema|session Session|wire Wire|reddit Reddit|linkedin LinkedIn|mastodon Mastodon|
bluesky Bluesky|tinder Tinder|bumble Bumble|hinge Hinge|steam Steam|twitch Twitch|roblox Roblox|zoom Zoom|webex Webex|mattermost Mattermost|rocketchat Rocket.Chat|guilded Guilded|stoat Stoat|
other 其他平台|unknown 其他平台`

// otherInfo 是沒有自己的讀法、只從 dixi-chat 或 ChatLab 來的平台。
func otherInfo(id string) Info {
	x := Info{ID: id, Name: id, App: id, Unit: "個對話", Ask: true, Single: true}
	for l := range strings.SplitSeq(otherApps, "|") {
		if k, name, _ := strings.Cut(strings.TrimSpace(l), " "); k == id {
			x.Name = name
		}
	}
	return x
}
