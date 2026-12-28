# dixi-chat 聊天格式 1.0

把任何通訊軟體的聊天紀錄放進同一種檔案。看完這一頁就能寫出自己的轉換程式。

- 檔案是一般的 JSON 和 JSONL（一行一個 JSON），UTF-8 編碼。
- 訊息只有 `time` 一定要填，其他有多少填多少。
- 這一頁的範例都會由程式的測試真的讀過一次。

## 最小範例

一個資料夾，或是把它壓成 zip：

```
我的匯出/
├─ manifest.json        有哪些聊天
├─ people.jsonl         有哪些帳號，一行一個
├─ chats/
│   └─ chat-1.jsonl     一個聊天一個檔，一行一則
└─ media/               照片、影片（可以沒有）
```

```json minimal/manifest.json
{
  "format": "dixi-chat",
  "version": "1.0",
  "chats": [
    { "id": "chat-1", "platform": "line", "kind": "direct", "me": ["a"] }
  ]
}
```

```jsonl minimal/people.jsonl
{"id":"a","platform":"line","name":"阿川"}
{"id":"b","platform":"line","name":"小滿"}
```

```jsonl minimal/chats/chat-1.jsonl
{"from":"a","time":"2026-12-20T21:14:05+08:00","text":"到家了嗎"}
{"from":"b","time":"2026-12-20T21:15:30+08:00","text":"剛到"}
```

只有一個聊天時，也可以只給一個 `.jsonl`（就是上面最後那個檔）。這時候聊天的平台、成員和種類會從內容推測，所以能給整包還是給整包比較好。

## 幾個一定要知道的規則

1. **編號一律用字串。** `"id": "7391827364518273645"`，不要寫成數字，很多程式讀大數字會自己四捨五入。
2. **聊天的 `id` 就是檔名。** 只能用英數字、底線、減號，最長 80 個字，不分大小寫也不能重複。原本的編號不能當檔名時，用雜湊算一個固定的；不要把人名放進檔名。
3. **`from` 填的是 `people.jsonl` 裡的 `id`，不是名字。** 平台沒有給帳號編號、只有名字時，不同聊天的同名要給不同的 `id`，因為不能確定是同一個人。
4. **時間要帶時區**，像 `2026-12-20T21:14:05+08:00` 或 `2026-12-20T13:14:05Z`。原本只到分鐘就把秒填 0，並在聊天寫 `"precision": "minute"`。只接受 1970 到 2100 年。
5. **訊息照時間由早到晚排。** 時間一樣時，檔案裡的先後就是真正的先後。
6. **`text` 要能單獨看懂。** 就算是照片、紅包，也寫一句 `[照片]`、`[紅包] 新年快樂`。看不懂 `parts` 的軟體只會顯示這一句。純文字訊息只要 `text`，不必寫 `parts`。
7. **不知道就不要填。** 空字串、`null`、`false` 都等於沒填；只有 `out`、`count`、`votes`、`seconds`、`size`、`lat`、`lon` 的 `false` 或 `0` 有意義。
8. **平台專用的資料放 `extra.<平台>`**，例如 `"extra": {"discord": {"flags": 4}}`。不要自己在外層加欄位。

看不懂的欄位和種類，讀取的程式要原樣留著，不可以報錯；再寫出去時也不能少。

## manifest.json

| 欄位 | 必填 | 內容 |
| --- | --- | --- |
| `format` | 是 | 固定是 `dixi-chat` |
| `version` | 是 | 格式版本，現在是 `1.0` |
| `exported` | | 匯出的時間 |
| `generator` | | 是哪個軟體寫的，例如 `my-converter 2.1` |
| `chats` | 是 | 所有聊天，欄位看下一段 |
| `extra` | | 平台專用的資料 |

### 聊天

| 欄位 | 必填 | 內容 |
| --- | --- | --- |
| `id` | 是 | 聊天編號，也是 `chats/<id>.jsonl` 的檔名 |
| `platform` | 是 | [平台代號](#平台代號) |
| `kind` | 是 | [聊天種類](#聊天種類) |
| `name` | | 群組名、頻道名；一對一可以不填 |
| `parent` | | 上一層的聊天 `id`，例如頻道屬於哪個伺服器、討論串屬於哪個頻道 |
| `me` | | 哪些帳號是匯出的人自己，可以有好幾個 |
| `precision` | | 時間準到哪裡：`day`、`minute`、`second`、`ms`、`us` |
| `timezone` | | 匯出時用的時區，例如 `Asia/Taipei`，只供參考 |
| `missing` | | 這份資料缺了什麼 |
| `members` | | 成員清單 |
| `extra` | | 平台專用的資料 |

伺服器（`space`）、分類（`category`）、論壇（`forum`）可以沒有訊息檔。

### 缺了什麼

| 欄位 | 必填 | 內容 |
| --- | --- | --- |
| `type` | 是 | `others`（沒有別人說的話）、`media`（沒有照片影片）、`reactions`、`members` |
| `from` | | 從什麼時候開始缺，不填就是全部 |
| `to` | | 缺到什麼時候 |

例如 Discord 官方資料包只有自己說的話，就填 `"missing": [{"type": "others"}]`，別人才不會以為你都在自言自語。

### 成員

| 欄位 | 必填 | 內容 |
| --- | --- | --- |
| `person` | 是 | 帳號 `id` |
| `nick` | | 在這個群組的暱稱 |
| `roles` | | 身分，可以好幾個。共同的寫法是 `owner`、`admin`，其他照原本的名稱 |
| `title` | | 頭銜 |

## people.jsonl

一行是**一個平台上的一個帳號**，不是一個人。同一個人的 LINE 和 Discord 要寫兩行。

| 欄位 | 必填 | 內容 |
| --- | --- | --- |
| `id` | 是 | 這份檔案裡用的帳號編號，任何字串都可以 |
| `platform` | 是 | [平台代號](#平台代號) |
| `ids` | | 平台自己的編號，最常用的放第一個 |
| `name` | | 顯示名稱 |
| `old_names` | | 用過的名字 |
| `remark` | | 匯出的人幫對方取的備註 |
| `avatar` | | 頭像，`media/` 底下的位置或網址 |
| `type` | | `human`、`bot`、`official`（官方帳號）、`webhook`、`system`、`unknown`；不填就是 `human` |
| `person` | | 匯出工具**確定**好幾個帳號是同一個人時，填一樣的字串。猜的不要填 |
| `extra` | | 平台專用的資料 |

### 平台編號

| 欄位 | 必填 | 內容 |
| --- | --- | --- |
| `type` | 是 | 編號的種類，例如 `wxid`、`qq`、`phone`、`lid`、`open_id`、`username`、`id` |
| `value` | 是 | 編號本身，用字串 |

## 訊息

`chats/<id>.jsonl` 的一行。

| 欄位 | 必填 | 內容 |
| --- | --- | --- |
| `id` | | 平台的訊息編號，在這個聊天裡不能重複 |
| `from` | | 發訊息的帳號 `id`；系統訊息可以沒有 |
| `as` | | 當時的名字和頭銜，跟現在不一樣才需要 |
| `out` | | 沒有帳號編號時，用 `true`／`false` 標是不是自己發的 |
| `time` | 是 | 時間 |
| `precision` | | 這一則的時間準到哪裡，跟聊天寫的不同才需要 |
| `text` | | 整則的純文字 |
| `parts` | | 照片、貼圖、紅包等內容，有順序，看[內容的種類](#內容的種類) |
| `thread` | | 屬於哪個討論串，填討論串第一則的 `id` |
| `reply_to` | | 回覆或引用了哪一則 |
| `forwarded_from` | | 這一則是從哪裡轉發來的 |
| `event` | | 系統訊息 |
| `mentions` | | 提到了誰 |
| `reactions` | | 表情回應 |
| `edited` | | 編輯過；不知道時間就寫 `{}` |
| `recalled` | | 收回了；不知道是誰就寫 `{}`。還看得到原文就照樣放在 `text` |
| `auto` | | `true` 代表是自動回覆或排程發的 |
| `via` | | 同一個聊天混用不同管道時才需要：`sms`、`rcs`、`imessage` |
| `expires` | | 什麼時候會消失 |
| `extra` | | 平台專用的資料 |

### as

| 欄位 | 必填 | 內容 |
| --- | --- | --- |
| `name` | | 當時的名字 |
| `title` | | 當時的頭銜 |

### reply_to

| 欄位 | 必填 | 內容 |
| --- | --- | --- |
| `type` | | `message`（不填就是這個）或 `story`（限時動態） |
| `id` | | 被回覆的訊息編號 |
| `from` | | 被回覆的人 |
| `text` | | 引用的文字；原本那則可能不在檔案裡，有就填 |

### forwarded_from

| 欄位 | 必填 | 內容 |
| --- | --- | --- |
| `from` | | 原本發訊息的帳號 `id` |
| `name` | | 原本的人或頻道名稱 |
| `chat` | | 原本的聊天編號 |
| `id` | | 原本的訊息編號 |
| `time` | | 原本的時間 |

### event

| 欄位 | 必填 | 內容 |
| --- | --- | --- |
| `type` | 是 | `join`、`leave`、`invite`、`remove`、`rename`、`avatar`、`pin`、`unpin`、`role`、`create`、`settings`、`unknown` |
| `by` | | 誰做的 |
| `to` | | 對誰做的，可以好幾個 |
| `name` | | 改名後的新名字 |

### mentions

| 欄位 | 必填 | 內容 |
| --- | --- | --- |
| `type` | 是 | `person`、`all`（所有人）、`role`（身分組）、`channel` |
| `id` | | 帳號、身分組或頻道的編號 |
| `name` | | 畫面上顯示的文字 |

### reactions

| 欄位 | 必填 | 內容 |
| --- | --- | --- |
| `emoji` | | 表情本身，或自訂表情的名稱 |
| `id` | | 自訂表情的編號 |
| `count` | | 有幾個人按 |
| `by` | | 誰按的，不知道就不填 |

### edited 和 recalled

| 欄位 | 必填 | 內容 |
| --- | --- | --- |
| `at` | | 什麼時候 |
| `by` | | 是誰 |

## 內容的種類

`parts` 的每一塊都有 `type`。所有種類都能用這幾個欄位：`text`（看不懂這塊時顯示的文字）、`once`（只能看一次）、`raw`（平台原本的資料，什麼都能放）。

| `type` | 是什麼 | 常用的欄位 |
| --- | --- | --- |
| `text` | 一段文字，圖文混排時才需要 | `text` |
| `photo` | 照片 | `name` `mime` `size` `width` `height` `sha256` `path` `url` |
| `video` | 影片 | 同上，加 `seconds` |
| `voice` | 語音訊息 | `seconds` `path`；有轉成文字就放 `text` |
| `audio` | 音樂或音檔 | `name` `seconds` |
| `file` | 檔案 | `name` `size` |
| `sticker` | 貼圖、動態表情 | `id` `pack` `emoji` |
| `emoji` | 文字裡的自訂表情 | `emoji` `id` |
| `link` | 連結 | `url` `title` |
| `location` | 位置 | `lat` `lon` `name` `address` |
| `contact` | 名片 | `name` `person` `phone` |
| `call` | 通話 | `kind`（`voice`／`video`）`status`（`answered` `missed` `declined` `canceled`）`seconds` |
| `poll` | 投票 | `title` `options` |
| `money` | 紅包、轉帳 | `kind` `amount` `currency` `status` `note` |
| `poke` | 拍一拍、戳一下 | `to` |
| `card` | 分享的貼文、音樂、小程式 | `title` `app` `url` |
| `interactive` | 有按鈕的卡片 | `title` `raw` |
| `forward` | 合併轉發的一整包聊天 | `title` `messages` |
| `dice` | 骰子、猜拳 | `emoji` `value` |
| `unknown` | 不知道是什麼 | `text` `raw` |

所有欄位：

| 欄位 | 必填 | 內容 |
| --- | --- | --- |
| `type` | 是 | 上表的種類，或 `平台.名稱` |
| `text` | | 看不懂這塊時顯示的文字 |
| `once` | | `true` 代表只能看一次 |
| `raw` | | 平台原本的資料，任何 JSON 都可以 |
| `name` | | 檔名、地點名、名片上的名字 |
| `mime` | | 例如 `image/jpeg` |
| `seconds` | | 長度，幾秒 |
| `size` | | 幾個位元組 |
| `width` | | 寬，整數 |
| `height` | | 高，整數 |
| `sha256` | | 檔案的 SHA-256 |
| `path` | | 檔案放在哪裡，一定是 `media/` 開頭 |
| `url` | | 網址。讀取的程式不會自己去下載 |
| `emoji` | | 表情本身或名稱 |
| `id` | | 貼圖或表情的編號 |
| `pack` | | 貼圖包的編號 |
| `value` | | 骰子的結果，用字串 |
| `title` | | 標題，或投票的題目 |
| `app` | | 從哪個 App 分享的 |
| `options` | | 投票的選項，每個有 `id`、`text`、`votes`（票數）、`by`（誰投的） |
| `messages` | | 合併轉發裡的訊息，欄位跟一般訊息一樣，可以再包，最多 16 層。沒有時間可以不填 |
| `lat` | | 緯度 |
| `lon` | | 經度 |
| `address` | | 地址 |
| `person` | | 名片是哪個帳號 |
| `phone` | | 電話 |
| `to` | | 拍了誰，帳號 `id` 的清單 |
| `kind` | | 錢是 `red_packet`、`transfer`、`gift`、`invoice`；通話是 `voice`、`video` |
| `amount` | | 金額，用字串 `"88.88"`。看不到就不要填 |
| `currency` | | 幣別，例如 `TWD`、`CNY` |
| `status` | | 錢：`pending`、`claimed`、`refunded`、`expired`；通話看上表 |
| `note` | | 祝福語或備註 |

沒有放檔案也沒關係，留著 `type` 和 `text`，別人就知道這裡有一張照片。

## 代號

### 平台代號

代號是自由的字串，用小寫英文。下面是建議寫法，照著寫大家才認得是同一個平台：

| 代號 | 平台 | 代號 | 平台 |
| --- | --- | --- | --- |
| `wechat` | 微信 | `wecom` | 企業微信 |
| `qq` | QQ | `dingtalk` | 釘釘 |
| `feishu` | 飛書、Lark | `douyin` | 抖音 |
| `xiaohongshu` | 小紅書 | `weibo` | 微博 |
| `bilibili` | B 站 | `line` | LINE |
| `lineworks` | LINE WORKS | `kakaotalk` | KakaoTalk |
| `band` | BAND | `zalo` | Zalo |
| `viber` | Viber | `imo` | imo |
| `vk` | VK | `instagram` | Instagram |
| `messenger` | Messenger（一般和加密都是） | `threads` | Threads |
| `x` | X（Twitter） | `snapchat` | Snapchat |
| `tiktok` | TikTok | `whatsapp` | WhatsApp |
| `telegram` | Telegram | `signal` | Signal |
| `imessage` | iMessage | `sms` | 簡訊、RCS |
| `discord` | Discord | `slack` | Slack |
| `teams` | Microsoft Teams | `googlechat` | Google Chat |
| `matrix` | Matrix、Element | `skype` | Skype |
| `threema` | Threema | `session` | Session |
| `wire` | Wire | `reddit` | Reddit |
| `linkedin` | LinkedIn | `mastodon` | Mastodon |
| `bluesky` | Bluesky | `tinder` | Tinder |
| `bumble` | Bumble | `hinge` | Hinge |
| `steam` | Steam | `twitch` | Twitch |
| `roblox` | Roblox | `zoom` | Zoom |
| `webex` | Webex | `mattermost` | Mattermost |
| `rocketchat` | Rocket.Chat | `guilded` | Guilded |
| `stoat` | Stoat（Revolt） | | |

### 聊天種類

| `kind` | 是什麼 |
| --- | --- |
| `self` | 跟自己的聊天，例如 LINE Keep、檔案傳輸助手 |
| `direct` | 一對一 |
| `group` | 群組 |
| `channel` | 頻道，Discord、Slack 的頻道，或只能看不能回的頻道 |
| `forum` | 論壇，底下都是討論串 |
| `thread` | 討論串 |
| `broadcast` | 一次發給很多人的廣播 |
| `space` | 伺服器、工作區、社群 |
| `category` | 頻道的分類 |
| `unknown` | 不知道 |

## 完整範例

七個平台各一個聊天，資料都是虛構的。

```json full/manifest.json
{
  "format": "dixi-chat",
  "version": "1.0",
  "exported": "2026-12-24T09:30:00+08:00",
  "generator": "範例",
  "chats": [
    { "id": "wechat-1", "platform": "wechat", "kind": "direct", "me": ["wx-a"], "precision": "second" },
    { "id": "qq-1", "platform": "qq", "kind": "group", "name": "週末聚餐", "me": ["qq-a"],
      "members": [
        { "person": "qq-a", "roles": ["owner"] },
        { "person": "qq-b", "nick": "負責訂位", "roles": ["admin"], "title": "吃貨" }
      ] },
    { "id": "line-1", "platform": "line", "kind": "direct", "me": ["line-a"], "precision": "minute", "timezone": "Asia/Taipei" },
    { "id": "telegram-1", "platform": "telegram", "kind": "group", "name": "讀書會", "me": ["tg-a"] },
    { "id": "whatsapp-1", "platform": "whatsapp", "kind": "group", "name": "鄰居", "me": ["wa-a"],
      "missing": [{ "type": "media", "to": "2026-06-30T23:59:59+08:00" }] },
    { "id": "discord-s", "platform": "discord", "kind": "space", "name": "遊戲部" },
    { "id": "discord-t", "platform": "discord", "kind": "category", "name": "文字頻道", "parent": "discord-s" },
    { "id": "discord-1", "platform": "discord", "kind": "channel", "name": "公告", "parent": "discord-t", "me": ["dc-a"],
      "missing": [{ "type": "others" }], "extra": { "discord": { "nsfw": false } } },
    { "id": "slack-1", "platform": "slack", "kind": "channel", "name": "部署", "me": ["slack-a"], "precision": "us" }
  ]
}
```

```jsonl full/people.jsonl
{"id":"wx-a","platform":"wechat","ids":[{"type":"wxid","value":"wxid_example_a"}],"name":"阿川"}
{"id":"wx-b","platform":"wechat","ids":[{"type":"wxid","value":"wxid_example_b"}],"name":"小滿","remark":"小滿（社團）","old_names":["滿滿"]}
{"id":"qq-a","platform":"qq","ids":[{"type":"qq","value":"10001"}],"name":"阿川"}
{"id":"qq-b","platform":"qq","ids":[{"type":"qq","value":"10002"}],"name":"大武"}
{"id":"line-a","platform":"line","name":"阿川"}
{"id":"line-b","platform":"line","name":"小滿"}
{"id":"tg-a","platform":"telegram","ids":[{"type":"id","value":"223344"},{"type":"username","value":"example_a"}],"name":"阿川"}
{"id":"wa-a","platform":"whatsapp","ids":[{"type":"lid","value":"991122@lid"},{"type":"phone","value":"+886900000000"}],"name":"阿川"}
{"id":"dc-a","platform":"discord","ids":[{"type":"id","value":"132011223344556677"}],"name":"阿川"}
{"id":"dc-hook","platform":"discord","name":"公告機器人","type":"webhook"}
{"id":"slack-a","platform":"slack","ids":[{"type":"id","value":"U0EXAMPLE"}],"name":"阿川"}
```

**微信**：紅包。微信不一定給得出金額，看不到就不填 `amount`。

```jsonl full/chats/wechat-1.jsonl
{"id":"891234567890","from":"wx-b","time":"2026-02-17T00:00:12+08:00","text":"[紅包] 新年快樂","parts":[{"type":"money","kind":"red_packet","status":"claimed","note":"新年快樂"}]}
```

**QQ**：合併轉發，裡面又包了一層。轉發裡的人不一定有帳號，用 `as` 寫當時的名字。

```jsonl full/chats/qq-1.jsonl
{"id":"7766554433221100998","from":"qq-b","time":"2026-12-21T14:02:11+08:00","text":"[聊天記錄] 吃什麼","parts":[{"type":"forward","title":"群聊的聊天記錄","messages":[{"as":{"name":"路人甲"},"time":"2026-12-21T13:58:00+08:00","text":"吃火鍋嗎"},{"as":{"name":"路人乙"},"text":"[聊天記錄] 上次的","parts":[{"type":"forward","messages":[{"as":{"name":"路人丙"},"text":"上次吃過了"}]}]}]}]}
```

**LINE**：貼圖。文字檔匯出只到分鐘，所以聊天寫了 `"precision": "minute"`。

```jsonl full/chats/line-1.jsonl
{"from":"line-b","time":"2026-12-23T12:05:00+08:00","text":"[貼圖]","parts":[{"type":"sticker","pack":"11537","id":"52002734","text":"[貼圖]"}],"extra":{"line":{"sticker_type":"ANIMATION_SOUND"}}}
```

**Telegram**：引用一段話，配兩張照片，還有表情回應。

```jsonl full/chats/telegram-1.jsonl
{"id":"45012","from":"tg-a","time":"2026-12-22T10:00:00Z","text":"這兩頁有講到","parts":[{"type":"text","text":"這兩頁有講到"},{"type":"photo","width":1280,"height":720},{"type":"photo","width":1280,"height":720}],"reply_to":{"id":"44990","text":"第三章在說什麼"},"reactions":[{"emoji":"👍","count":3}],"extra":{"telegram":{"media_group_id":"1357924680"}}}
```

**WhatsApp**：投票，七天後消失。

```jsonl full/chats/whatsapp-1.jsonl
{"id":"3EB0A1B2C3D4","from":"wa-a","time":"2026-12-22T18:30:12Z","text":"[投票] 週五聚餐吃什麼：拉麵、燒肉","parts":[{"type":"poll","title":"週五聚餐吃什麼","options":[{"text":"拉麵","votes":3,"by":["wa-a"]},{"text":"燒肉","votes":0}]}],"expires":"2026-12-29T18:30:12Z"}
```

**Discord**：頻道裡的機器人公告。伺服器 → 分類 → 頻道用 `parent` 接起來，看上面的 `manifest.json`。

```jsonl full/chats/discord-1.jsonl
{"id":"132011223344556677","from":"dc-hook","as":{"name":"維修通知"},"time":"2026-12-23T23:10:00.412Z","text":"@everyone 週日維修","mentions":[{"type":"all","name":"@everyone"}],"reactions":[{"emoji":"server_ok","id":"9876543210","count":4}],"forwarded_from":{"chat":"111222333","id":"131999888777666"},"extra":{"discord":{"flags":16384}}}
```

**Slack**：討論串裡的一則，發完又改過。

```jsonl full/chats/slack-1.jsonl
{"id":"1798074312.703009","from":"slack-a","time":"2026-12-24T01:05:12.703009Z","text":"部署好了","thread":"1798070000.100200","edited":{"at":"2026-12-24T01:06:00Z","by":"slack-a"},"extra":{"slack":{"subtype":"thread_broadcast"}}}
```

## 更多寫法

轉帳，看得到金額：

```json message
{ "from": "wx-a", "time": "2026-12-20T12:00:00+08:00", "text": "[轉帳] 120 元",
  "parts": [{ "type": "money", "kind": "transfer", "amount": "120.00", "currency": "CNY", "status": "claimed", "note": "午餐" }] }
```

回覆限時動態：

```json message
{ "from": "ig-b", "time": "2026-12-20T12:00:00Z", "text": "這裡是哪",
  "reply_to": { "type": "story", "from": "ig-a" } }
```

有人加入群組：

```json message
{ "time": "2026-12-20T12:00:00Z", "text": "阿川邀請小滿加入",
  "event": { "type": "invite", "by": "a", "to": ["b"] } }
```

收回的訊息、沒接到的電話、只能看一次的照片：

```json message
{ "from": "a", "time": "2026-12-20T12:00:00Z", "text": "[已收回]", "recalled": { "by": "a" } }
```

```json message
{ "from": "a", "time": "2026-12-20T12:01:00Z", "text": "[未接來電]",
  "parts": [{ "type": "call", "kind": "voice", "status": "missed" }] }
```

```json message
{ "from": "a", "time": "2026-12-20T12:02:00Z", "text": "[照片]", "parts": [{ "type": "photo", "once": true }] }
```

簡訊沒有帳號編號，只知道是不是自己發的：

```json message
{ "out": false, "time": "2026-12-20T12:00:00Z", "text": "您的包裹已送達", "via": "sms" }
```

平台自己才有的種類，例如微信接龍：

```json message
{ "from": "a", "time": "2026-12-20T12:00:00Z", "text": "[接龍] 週五聚餐：阿川、小滿",
  "parts": [{ "type": "wechat.solitaire", "text": "[接龍] 週五聚餐", "raw": { "items": ["阿川", "小滿"] } }] }
```

## 新增平台或種類

- **新平台**：直接用，`platform` 填小寫英文名字，不必改版本。
- **某個平台才有的種類**：前面加平台代號，例如 `wechat.solitaire`、`discord.activity`，聊天、內容、系統訊息的種類都一樣。不必改版本，但一定要寫 `text`，別的軟體才有東西可以顯示。
- **只是多一點資料**：放 `extra.<平台>`。
- **寫檔案的軟體自己要用的**：一樣放 `extra.<軟體名>`。Dixi 存的檔案會有 `extra.dixi`，用來還原原本的對話編號，別的軟體可以不管它。
- 很多平台都有的東西，才會加進共同的種類。

## 版本

`version` 是「大版本.小版本」。

- 加欄位、加共同的種類：小版本加一。舊的程式還是能讀，看不懂的原樣留著。
- 改變原本欄位的意思：大版本加一。讀到比自己新的大版本要停下來，請使用者更新軟體。

## 讀取時會怎麼處理壞掉的地方

| 狀況 | 處理 |
| --- | --- |
| 沒有 `manifest.json`，或少列了聊天 | 從訊息檔整理出來，並說明 |
| 某一行不是正確的 JSON、沒有 `time`、時間不合理 | 略過那一行，記下第幾行 |
| 一行超過 16 MiB、包超過 128 層、合併轉發超過 16 層 | 同上 |
| 訊息編號重複，內容完全一樣 | 只留第一則 |
| 訊息編號重複，內容不同 | 都留著，後面那則的編號清掉 |
| 帳號或聊天編號重複 | 只用第一個 |
| 看不見的控制字元 | 拿掉，換行和 Tab 留著 |
| `path` 不在 `media/` 底下，或想跳到外面 | 忽略這個欄位 |
| zip 解開後大得離譜 | 不讀 |

任何網址都不會被打開。

## 跟 ChatLab 互轉

支援 [ChatLab 0.0.2](https://github.com/hellodigua/ChatLab) 的 `.json` 和 `.jsonl`，一個檔案是一個聊天。

| ChatLab | dixi-chat |
| --- | --- |
| `chatlab.exportedAt`、`generator` | `exported`、`generator` |
| `meta.name`、`platform` | 聊天的 `name`、`platform` |
| `meta.type` `private`／`group` | `kind` `direct`／`group` |
| `meta.groupId` | 用來算聊天 `id`，原值在 `extra.chatlab.groupId` |
| `meta.ownerId` | `me` |
| `members[].platformId` | 帳號的 `ids[0].value` |
| `members[].accountName` | 帳號的 `name` |
| `members[].groupNickname`、`roles` | 成員的 `nick`、`roles` |
| `members[].aliases` | 帳號的 `remark` |
| `messages[].sender` | `from` |
| `messages[].accountName` | 跟現在的名字不同時放 `as.name` |
| `messages[].timestamp`（秒） | `time` |
| `messages[].content` | `text` |
| `messages[].platformMessageId` | `id` |
| `messages[].replyToMessageId` | `reply_to.id` |

訊息種類：

| ChatLab `type` | dixi-chat |
| --- | --- |
| 0 文字、25 回覆 | 只有 `text`；有 `reply_to` 就是回覆 |
| 1 圖片、2 語音、3 影片、4 檔案、5 貼圖 | `photo`、`voice`、`video`、`file`、`sticker` |
| 7 連結、8 位置、27 名片 | `link`、`location`、`contact` |
| 20 紅包、21 轉帳 | `money`，`kind` 是 `red_packet`、`transfer` |
| 22 拍一拍、23 通話、24 分享、26 轉發 | `poke`、`call`、`card`、`forward` |
| 80 系統、81 收回 | `event`、`recalled` |
| 99 其他 | `unknown` |

ChatLab 裡看不懂的欄位會放在 `extra.chatlab`，寫回 ChatLab 時放回原位。

寫成 ChatLab 會少掉表情回應、提到誰、編輯記號、金額、照片細節等 ChatLab 沒有的東西，軟體會先算出各少幾則再讓你決定。時間也只留到秒。

**怎麼認出是同一個聊天**：群組看 `groupId`。一對一沒有聊天編號，看平台加上雙方的 `platformId`，所以兩個人都要在 `members` 裡，換了聊天名稱也認得。拿名字當 `platformId` 的檔案沒辦法確定，只能說「可能是同一個」。

## 用 Go 讀寫

`internal/chatfile` 是這個格式的實作，不依賴 Dixi 的其他部分。

```go
a, err := chatfile.OpenPath(ctx, "匯出.zip", chatfile.Limits{})
if err != nil {
	return err
}
defer a.Close()
for _, chat := range a.Chats() { // 這時候只讀了 manifest.json
	s := a.Read(ctx, chat.ID)
	for m, err := range s.All() { // 一則一則讀
		if err != nil {
			return err
		}
		fmt.Println(m.Time, m.Text)
	}
	fmt.Println(s.Issues.List) // 哪一行有問題
}
```

寫好轉換程式後，用 `chatfile.Validate` 檢查。它會說哪個檔、第幾行、哪個欄位不對，不會印出訊息內容或人名。
