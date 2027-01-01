[English](README.md) · **繁體中文** · [简体中文](README.zh-CN.md)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/hero-zh-Hant-dark.png">
  <img src="docs/images/hero-zh-Hant-light.png" alt="歪頭眨眼的 Dixi 標誌，旁邊是程式的「說話習慣」頁">
</picture>

# Dixi

Dixi 讀你自己的聊天紀錄，算出你實際上怎麼講話，做成一份 `SKILL.md`，讓 AI 用你的口氣寫東西。

它是 Windows 和 Linux 的桌面程式。聊天紀錄的讀取、存放和分析都在你自己的電腦上。要送東西給 AI 之前會先問你，而且只送挑出來的材料，走的是你自己安裝、登入好的 AI 指令工具。

介面有繁體中文、简体中文和英文，分析以中文聊天為主。

**[⬇ 下載最新版](https://github.com/sao-coding/dixi/releases/latest)**：Windows 選 `windows-amd64-portable.zip`，Linux 選 `linux-amd64-portable.tar.gz`。免安裝，步驟看[下載與使用](#下載與使用)。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/habits-zh-Hant-dark.png">
  <img src="docs/images/habits-zh-Hant-light.png" alt="說話習慣的「用字」分頁，比較你和別人每種習慣各有多常出現">
</picture>

## 能做什麼

### 看懂自己怎麼講話

- **說話習慣**頁分成總覽、用字、節奏、變化、對象五個分頁。
- 一則多長、句尾怎麼收、開口第一個詞、常用 emoji、怎麼笑、多常連發、多久回，每一項都和你的聊天對象比。
- 最近才常說的詞、越來越少說的詞，以及打字習慣和聊天時段這幾年怎麼變。
- 你對不同人講話有什麼不一樣。圖上每一點都點得開，看得到原句和前後的對話。
- 「對象」分頁看誰打字像你：哪裡像、哪裡不像。

### 做出你的語氣檔

- Dixi 挑出真實對話，連同你的統計交給 AI，拿回一份 `SKILL.md`。裡面的規則都標得出是從哪個數字或哪段對話來的。
- 做完會拿 AI 沒看過的對話檢查，不像就再改。
- 在 **AI 版的我**頁可以跟它聊天、糾正它的回覆。**猜猜哪句是我**是猜題：哪一句才是你真的回的。
- **成品檔案**頁留著每一版，可以換回去。
- 可以存成 `SKILL.md`、Claude 技能資料夾、貼進任何聊天機器人的純文字版，或微調用的資料集。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/chat-zh-Hant-dark.png">
  <img src="docs/images/chat-zh-Hant-light.png" alt="跟 AI 版的自己聊天，其中一句已改成你的說法，右邊列出你教過它的">
</picture>

### 用你的語氣寫東西

- 在 **AI 版的我**頁切到**代筆**。說你想寫什麼、要發在哪裡：Threads、IG、Facebook、部落格、Medium、README 或其他。可以附文字檔，或貼公開網頁的網址。
- 素材太少時會先問你兩三個問題。寫完會檢查有沒有 AI 味，只改抓到的句子。
- 盲測：同一個題目，一般 AI 和 Dixi 各寫一篇，你選哪篇比較像你。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/write-zh-Hant-dark.png">
  <img src="docs/images/write-zh-Hant-light.png" alt="代筆頁，一篇寫好的貼文和改過哪些句子">
</picture>

### 回頭看

- **回顧**頁：哪天話最多、最晚聊到幾點、跟誰聊最多、哪些詞是那段時間才開始說的。可以在**年**和**月**之間切換，月份在月曆格子裡挑。
- 回顧可以只看某個範圍：**所有對話**、某個平台、某個群組或頻道，或某段一對一。
- **存成圖片**會把正在看的那一年或那一個月做成一張長圖。
- **找訊息**：搜尋全部訊息、跳到某一天、看整段對話。
- 你和某個人的歷程：第一句話、最熱鬧的月份、最久沒聊多久、誰比較常先開口。
- 群組和 Discord 伺服器有自己的頁面：誰話最多、誰最常熬夜、誰開的話題有人接、哪些話題沒人理。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/year-zh-Hant-dark.png">
  <img src="docs/images/year-zh-Hant-light.png" alt="年度回顧頁，用月曆格子標出每天說了幾則">
</picture>

## 支援的聊天紀錄

| 來源 | 要匯入什麼 | 說明 |
| --- | --- | --- |
| Instagram | JSON 匯出檔（zip 或資料夾） | |
| Messenger | JSON 匯出檔（zip 或資料夾） | 只有端對端加密之前的訊息 |
| Messenger 加密聊天 | 另外下載的 zip | |
| Discord | DiscordChatExporter 匯出的 JSON | 有對方說的話。請看下面的警告 |
| Discord | 官方資料包（`package.zip`） | 只有你自己說的話 |
| LINE | 聊天紀錄 `.txt`，一個聊天一份 | |
| 其他平台 | [`dixi-chat`](docs/format.md) 或 ChatLab 檔 | 微信、QQ 等用別的工具轉好再匯入 |

把檔案或資料夾拖進視窗就行。Dixi 也會在「下載」資料夾裡找認得的匯出檔。同一批檔案重新匯入，訊息不會重複。程式裡的**怎麼下載紀錄？**按鈕有每個平台的步驟，也能直接打開對應的網頁。

### Instagram 和 Messenger

1. 打開 Meta 的帳號管理中心，兩個都在這裡。
2. 點「你的資訊和權限」，再點「匯出你的資訊」。
3. 只勾「訊息」，格式選 **JSON**，日期選「所有時間」。
4. 等通知說準備好了，再下載。

### Messenger 加密聊天

要另外下載。打開 `https://www.facebook.com/secure_storage/dyi`，按下載，等它自己存成 zip，中間不要關掉網頁。

### Discord

**官方資料包（帳號沒有風險）。** 在 Discord 打開「使用者設定」→「資料與隱私」→「要求您的資料」，只勾「帳號」和「訊息」。最久要等 30 天。`package.zip` 不用解開，直接匯入。裡面沒有對方的話，所以只用來看你的用字和則數，看不出你怎麼回話。

**DiscordChatExporter（有對方的話）。** [DiscordChatExporter](https://github.com/Tyrrrz/DiscordChatExporter) 不是 Discord 做的工具。**用個人帳號跑它違反 Discord 的條款，有可能被停權，請自己決定要不要用。** 格式選 JSON、日期不要填，全部匯出到同一個資料夾。登入碼等於密碼，Dixi 不會跟你要。

### LINE

用手機打開一個聊天，從選單進「設定」→「傳送聊天記錄」，把拿到的 `.txt` 存到電腦，檔名不用改。每個聊天各做一次。電腦版的「儲存聊天」只會存當時畫面上有的訊息；LINE 的「備份聊天記錄」這裡讀不了。

## 下載與使用

Dixi 免安裝，也不用註冊帳號。

1. 打開[最新版下載頁](https://github.com/sao-coding/dixi/releases/latest)，往下捲到 **Assets**，點檔名下載：
   - Windows：`dixi-版本-windows-amd64-portable.zip`
   - Linux：`dixi-版本-linux-amd64-portable.tar.gz`
   - `SHA256SUMS` 開頭的檔案是拿來核對下載有沒有損壞的，一般不用下載。
2. 在下載的檔案上按右鍵 →「解壓縮全部」，放到桌面或隨身碟這類可以寫入的地方。不要放進 `Program Files`。
3. 打開資料夾裡的 `Dixi.exe`（Windows）或 `dixi`（Linux）。
4. Windows 如果跳出藍色的「Windows 已保護您的電腦」，按「其他資訊」→「仍要執行」。這是因為程式還沒有付費的程式碼簽章，不是中毒。

Dixi 存的所有東西（資料庫、設定、語氣檔、紀錄檔）都放在程式旁邊的 `Dixi-data` 資料夾。要換電腦，整個資料夾帶走；不要了，整個刪掉。AI 工具的登入是那些工具自己的，不會跟著資料夾走。

Dixi 在 Windows 10 上開發和測試。Linux 版還沒有在實機上測過。

## AI 後端

Dixi 本身不附模型，也不需要 API key。它用下面其中一個指令工具，花的是你自己的帳號和額度：

| 工具 | 指令 | 內容送到 |
| --- | --- | --- |
| Antigravity CLI | `agy` | Google |
| Claude Code CLI | `claude` | Anthropic |

先安裝並登入其中一個，再到 Dixi 的**設定**頁選。統計、找訊息和回顧不需要它們也能用。Claude Code 啟動時會關掉所有工具，也不讀你的 Claude 設定和外掛。

## 隱私

**留在你電腦上的。** 匯入、統計、搜尋、回顧全部在本機完成。資料庫沒有加密，`Dixi-data` 請當成原始聊天匯出檔一樣保管。

**什麼時候、送什麼給 AI。**

- 做語氣檔時，送出你的統計、挑出來的對話、幾段你自己講事情的長話，以及你糾正過的回覆。送之前會先問你，也可以先看一字不差的原文。
- 檢查成品和猜題會再送一些對話。
- 聊天和代筆會送出語氣檔，以及你打的字、附的東西。
- **設定**裡的**聊天時參考以前的回覆**會多送幾段對話，預設關著。

**怎麼過濾。**

- 從紀錄裡挑對話時，含有電話或長串數字、連結、電子郵件、@帳號、地址等聯絡方式的會略過；不會自動判斷人名或敏感話題，不想給 AI 看的可以自己標。
- 不送對方的名字，群組成員用代號。你標過的關係（朋友、家人等）會一起送。
- 可以自己加要遮的字，送給 AI 的內容和匯出的語氣檔都會換成代號。
- 標成私密的人完全不分析、不送出。

**擋不住的。** 這些是照規則比對，綽號和其他認得出人的細節可能漏掉。你自己打的字和附的檔案，只會遮掉你指定的那些字。在意的話請先看預覽。

**其他連網。** 代筆時貼網址，Dixi 會自己去讀那個公開網頁。每天會去 GitHub 看一次有沒有新版，只讀版本號和改版紀錄，不送你的任何資料；有新版會問你要不要打開下載頁。

**匯出。** 把聊天紀錄存出去（`dixi-chat` 或 ChatLab）是完整原文，沒有遮字，也沒有加密。個人、群組、伺服器的分享長圖預設顯示真名，可以勾**遮掉名字**；年度和月份回顧長圖預設遮掉別人和群組的名字，要顯示就勾**露出別人和群組的名字**。

做別人的語氣之前，要先取得對方同意；成品會寫明是誰的語氣。

## 限制

- 分析主要是照中文聊天設計的，其他語言的結果會比較差。
- 介面有繁體中文、简体中文和英文（預設跟著系統，可以在設定裡切換）。分析規則、給 AI 的提示和 SKILL.md 維持中文。
- 至少要有 10 段可用的對話才做得出語氣檔；訊息很少時，統計只能參考。
- 不能直接匯入 Telegram、WhatsApp 或 HTML 匯出檔，請用 `dixi-chat` 或 ChatLab 檔。
- 語音不轉文字，圖片內容不看。
- 只有 Windows 和 Linux，沒有 macOS、網頁和手機版。

## 指令版

`dixi-cli` 跟程式放在一起，用同一個 `Dixi-data`（`--data <資料夾>` 可以換一個）。要改資料的指令，先關掉視窗再執行。

```
dixi-cli import <匯出檔> --dry-run    先看裡面有什麼
dixi-cli import <匯出檔>
dixi-cli me                           看或指定你在各平台上是誰
dixi-cli skill --preview              看會送出什麼
dixi-cli skill --out ./out
dixi-cli help                         全部指令
```

認不出某個平台上哪個帳號是你時，那個平台不會算進分析。用 `dixi-cli me <來源> <名字或編號>` 指定（例如 `dixi-cli me discord 王小明`），或在 `import`、`analyze`、`skill`、`ghost` 等指令加 `--me <名字或編號>`。`--me` 也可以寫 `來源=名字`，多個用逗號分開。指定會存下來；只有 `import --dry-run` 是預覽，不寫入。

## 從原始碼建置

需要 Go 1.27。介面用 [MyGo](https://github.com/egoist/mygo)，版本寫在 `go.mod`。

```
go test ./...
go run .                                                  設 TONE_DATA 可以換一個資料夾
go tool mygo build -platform windows/amd64,linux/amd64    產出在 build/
```

其他文件：[聊天格式](docs/format.md)、[發新版](docs/release.md)。

## 字型

- Noto Sans TC（`assets/NotoSansTC.ttf`）：SIL Open Font License，見 `assets/OFL.txt`。
- `assets/emoji/DixiEmoji.ttf`（只有 Windows 版帶著，補 Windows 10 畫不出來的新 emoji）：圖案是 [Twemoji](https://github.com/jdecked/twemoji)（CC-BY 4.0），字型取自 [reupen/colour-fonts](https://github.com/reupen/colour-fonts) 並刪減過，授權見 `assets/emoji/LICENSE.txt`。

授權檔另外複製一份在 `resources/licenses/`，會跟著程式一起散布。

## 授權

Dixi 採用 [GNU Affero 通用公共授權條款 第 3 版](LICENSE)（AGPL-3.0）授權。
