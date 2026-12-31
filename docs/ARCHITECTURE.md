# Dixi 的程式架構

給要改程式的人看。格式說明在 [format.md](format.md)，打包和發布在 [release.md](release.md)。

## 1. 資料怎麼流

```
匯出檔 ─→ chat 讀進來、認人 ─→ store 存進 dixi.db
                                   │
                                   ▼
               tone 算出說話習慣、回顧、挑出範例
                                   │
                    ┌──────────────┴──────────────┐
                    ▼                             ▼
              畫面（gui/）                voice 寫成給 AI 的提示
                                                  │ 使用者同意之後
                                                  ▼
                                        ai → Antigravity／Claude Code
```

`core` 把這些步驟串起來，桌面程式和 `dixi-cli` 都只透過它做事。只有送給 AI、讀使用者貼的網址、檢查更新會連網。

## 2. 每個套件

| 套件 | 負責什麼 | 可以用 |
|---|---|---|
| `main.go` | 只有一行，叫 `gui.Run` | `gui` |
| `gui` 和底下的資料夾 | 視窗程式，見第 3 節 | `cmd` 以外的全部 |
| `cmd/dixi-cli` | 指令版，跟桌面程式用同一份資料 | `gui` 以外的全部 |
| `internal/core` | 程式狀態、設定、快取，把下面幾個串起來 | chat、tone、voice、store、ai、chatfile |
| `internal/voice` | 給 AI 看的文字：做 SKILL.md、聊天、考試、代筆、改稿，和讀 AI 的回答 | tone、chat、lang |
| `internal/tone` | 統計：語氣、習慣、時段、年度和月份回顧、挑範例、找訊息 | chat、lang |
| `internal/lang` | 分析時綁語言的詞表、句型、語助詞，一種語言一包（繁中 `zh_hant.go`、簡中 `zh_hans.go`）；`text.go` 是跟語言無關的掃描工具 | 不依賴 Dixi 其他部分 |
| `internal/chat` | 聊天紀錄：資料型別、各平台匯入、帳號、遮字、系統訊息 | chatfile |
| `internal/store` | SQLite | chat |
| `internal/chatfile` | dixi-chat 和 ChatLab 檔案格式 | 不依賴 Dixi 其他部分 |
| `internal/ai`、`agy`、`claudecli` | AI 的共同介面和兩種接法 | |
| `internal/webpage` | 把網址變成文字，代筆時附給 AI | voice |
| `internal/scratch` | 暫存檔放哪、什麼時候清 | |
| `internal/tonetest`、`testhome` | 虛構的匯出檔、測試用的使用者資料夾 | 只給測試用 |
| `locales` | 畫面上的字，三種語言，函式是產生的 | 只給 `gui/` 底下用 |
| `assets` | 包進程式裡的字型和圖示 | 只給 `gui/look` 用 |
| `tools/cli`、`tools/emoji`、`tools/i18nmerge` | 打包前編 dixi-cli、做 emoji 字型、合併和檢查三種語言的字 | |

**方向只有一個：`chatfile ← chat ← tone ← voice ← core ← 畫面`。** `lang` 在最底下，只用標準函式庫，`tone` 和 `voice` 引用它。 反過來引用會編譯不過，這是故意的：

- `chat` 不知道有統計，所以加新平台時不會動到算法。
- `tone` 不知道有 AI。
- `voice` 整個套件都不翻譯。

`Library`、`Conv`、`Msg` 是 `chat` 的型別，Go 不能在別的套件替它們加方法，所以分析都是函式：`tone.Review(lib, …)`、`tone.JourneyOf(lib, …)`。

## 3. 視窗程式：`gui/`

```
gui/            打開視窗、左邊的列表、把每一頁和彈出視窗接起來
  pages/        每一頁
    habits      說話習慣：總覽、用字、節奏、變化、點圖、每一年算多少
    people      對象：一個人、群組、Discord 伺服器、同一個人的兩個帳號
    review      年度和月份回顧，和它們的長圖
    find        找訊息、翻整段對話
    studio      做好的 AI：試聊、代筆、盲測、猜猜哪句是我、成品檔案
    imports     第一次打開、換聊天紀錄、下載教學、哪個是你
    privacy     AI 看不到的東西：遮字和預覽
    settings    設定、AI、更新、哪些訊息不算、把聊天紀錄存出去
  cards/        存成圖片的長圖：一個人、群組、你的語氣
  app/          整個程式的狀態和流程，和每一頁共用的標題列
  charts/       圖表，用法寫在 kit.go 最上面
  look/         顏色、字型、按鈕、動畫、共用的小元件
  say/          把數字、日期、名稱寫成介面語言的字
  guitest/      測試共用的：開假的視窗、按按鈕、截圖
```

**引用也只有一個方向：`say ← look ← charts`，`app` 用 `look` 和 `say`，再上去是 `cards ← pages ← gui`。** 編譯器會擋：

- `say`、`look`、`charts` 不知道有 `app`，要什麼就用參數傳進去。
- `app` 不知道有哪些頁面。一頁要打開另一頁，不要引用它，叫 `app` 的方法：`a.OpenMate(id)`、`a.OpenRecord(…)`、`a.GoFind()`，它們只改 signal，畫面自己會換。
- 頁面之間只有這幾條：`habits` 用 `people` 和 `imports`，`people` 和 `studio` 用 `privacy`。兩頁都要用的東西往下搬，不要多加一條。

頁面是函式，第一個參數是狀態：`people.TalkPage(a, id)`。只在自己資料夾用的名稱維持小寫。

| 想改 | 看這裡 |
|---|---|
| 左邊的列表、外框 | `gui/sidebar.go`、`gui/view.go`、`app/frame.go` |
| 彈出視窗掛在哪 | `gui/dialogs.go` |
| 第一次打開、選檔案、選哪個是你 | `pages/imports` |
| 說話習慣的分頁 | `pages/habits/page.go`、`pace.go`；「對象」在 `pages/people/page.go` |
| 每一年算多少、心情不一樣的那幾週 | `pages/habits/years.go`、`weeks.go` |
| 點開一個人、一個群組 | `pages/people` 的 `mate.go`、`rooms.go`、`journey.go`、`topics.go` |
| Discord 伺服器 | `pages/people/server.go`，狀態在 `app/server.go` |
| 年度、月份回顧 | `pages/review` |
| 找訊息 | `pages/find`，條件在 `app/find.go` |
| 試聊、代筆、盲測 | `pages/studio` 的 `chat.go`、`write.go`、`piece.go` |
| 猜猜哪句是我 | `pages/studio/quiz.go`、`app/quiz.go` |
| 成品檔案、存檔 | `pages/studio/file.go`、`app/save.go` |
| AI 看不到的東西 | `pages/privacy` |
| 把聊天紀錄存出去 | `pages/settings/export.go` |

檔名結尾的 `_windows`、`_other`、`_test` 對 Go 有意義，改名時要留著。字型和圖示在 `assets/`，由 `assets/assets.go` 包進程式。

## 4. 狀態和 signal

- `app.App`（`gui/app/app.go`）是整個程式的狀態，畫面跟著 signal 更新。
- **view 只跑一次。** 會變的東西要寫成函式綁上去：`ui.Text(func() string { … })`。
- 在 view 主體裡讀 signal 用 `Peek`，在綁定的函式裡用 `Get`。主體裡不可以寫 signal，`go tool mygo vet .` 會抓。
- signal 只能在主執行緒改。花時間的事開 goroutine 做，做完用 `a.Post(func() { … })` 回來。
- 會影響統計的修改走 `a.Recount`：連續改好幾次只會重算一次。
- `core.Core` 有三把鎖，要一起拿時照 `work`、`data`、`mu` 的順序。畫面只等 `mu`，拿著它的時候不可以做很久的事。

## 5. 畫面的規則

- 顏色用 `gui/look` 裡的。**橘色只代表「你」**，別人一律灰色。
- 整個視窗的底色是 `look.Base`，清單、標題列（`a.Head`）、右邊欄（`a.Panel`）直接放在上面；正在看的內容包在 `a.Sheet` 裡，一頁只有一張紙，紙裡不要再包卡片。底色上選到的那一項用 `look.Pick`。
- 圖表要有白話標題（寫結論）、單位和刻度。先看 `gui/charts` 有沒有現成的。
- 進場動畫用 `look.Grow`、`look.WhenSeen`、`look.Reach`，不要自己寫。
- 彈出視窗一定要加 `look.Low`，不然 960×600 會超出畫面。
- 淺色、深色、1200×800、960×600 都要看過。

## 6. 常見的修改

**加一個平台**：在 `internal/chat` 加 `import_某某.go`，寫好 `Platform` 介面，再到 `platform.go` 的 `init` 加一行。名稱、下載教學、檔名規則都從 `About` 來，畫面和指令不用改。虛構的匯出檔寫在 `internal/tonetest`。

**加一種統計**：在 `internal/tone` 算好，放進 `Result`。結果會存起來，所以多了欄位或改了算法，要把 `stats.go` 的 `StatsVersion` 加一，舊的進度才會重算，並在上面的清單寫一行原因。已經有的 json 欄位名稱不要改。

**加一頁**：在 `gui/pages` 開一個資料夾，寫 `Page(a *app.App)`，在 `gui/view.go` 的 `screen` 和 `gui/sidebar.go` 接上。測試要用視窗的話，複製別頁的 `main_test.go`，只改第一行的套件名稱。

**加一種 AI**：實作 `internal/ai` 的 `Provider`，在 `New` 和 `IDs` 加上。

**改給 AI 的提示**：都在 `internal/voice`。跟寫作語言有關的短句在各包的 `Prompt`。SKILL.md 的章節標題是解析的依據，每一包都用同樣的字。

**加一種語言**：

1. 在 `internal/lang` 開一個 `zh_hans.go` 那樣的檔案，寫 `newXxx()` 回傳完整的 `Pack`，加進 `lang.go` 的 `packs`。詞表、句型自己寫一份，不引用別包的變數，也不在執行時互相轉換。
2. 程式比對和存檔認固定代號（`internal/lang/ids.go`），中文名稱只拿來顯示和寫進提示。打字習慣、笑法、比對項目各有 `ID` 和 `Name`：功能一樣的跟其他包用同一個 `ID`，`Name` 是這一包自己的叫法，要翻譯的話在 `gui/say/names.go` 登記。情境和講事情的種類用現有代號，多出來的才加新代號，並在 `ids.go` 的名稱表給名字。語助詞的代號是 `end:` 加那個字，簡繁寫法不同的同一個詞用同一個。
3. 某條 AI 味規則的說法對這種寫法不成立時（例如「中國用語」），在 `ids.go` 加一個代號和名稱、在包裡指定，`tone/smell.go` 轉出、`gui/pages/studio/words.go` 登記翻譯。
4. 讓 `pick.go` 認得出這種語言的人。
5. 在 `internal/tonetest` 加虛構資料和基準，測「人寫的文章不會到要改的程度」和「AI 寫的抓得到」。

**選哪一包**：看本人自己打的訊息，不看要檢查的文章。一則訊息裡，只有簡體才有和只有繁體才有的常用字哪邊多就投哪邊一票；假名多的是日文，不投。簡體票至少 5 則、而且比繁體多，才用 `zh-Hans`；平手、看不出來、別的語言都用 `zh-Hant`。用的是哪一包記在 `Result.Lang`，查文章、改標點、給 AI 的提示都照它；模仿別人的語氣時看的是那個人。

**兩種規則怎麼分**：

- 看**你自己怎麼講話**的（習慣、語助詞、笑法、情境、AI 味、叫另一半的暱稱）放語言包，每一包各寫各的，互不引用。
- 看**別人或平台寫的字**的（系統通知、進出群組、貼上來的文章、商家自動回覆、刪掉的帳號、隱私）不看語言包，繁簡都認：用繁體的人也會收到、貼上簡體的東西。比兩個帳號的名字時把簡體換成繁體再比（`tone/fold.go`），畫面上的名字不動。

匯入時就決定訊息種類的規則（`chat.systemRE`、LINE 的佔位字）不要順手改：資料庫用匯入時的 Kind 去重，改了同一份檔案再匯入會重複。要補的通知放 `chat/notice.go`，那是讀出來時才套用。

## 7. 文字和翻譯

介面有三種語言：繁體中文（`zh-Hant`）、簡體中文（`zh-Hans`）、英文（`en`）。**來源語言是 `zh-Hant`**，另外兩種缺字時會退回繁中。文字在 `locales/`，**怎麼加一句、怎麼寫，看 [I18N.md](I18N.md)**。

| 文字 | 在哪 | 翻不翻 |
|---|---|---|
| 畫面上的字 | `gui/` 底下 | 翻 |
| 給 AI 的提示、SKILL.md | `internal/voice` | 不翻 |
| 斷詞、AI 味規則、系統訊息的認法、常用詞 | `internal/lang`、`internal/chat`、`internal/tone` | 不翻 |
| 指令版的輸出 | `cmd/dixi-cli` | 不翻 |

**`internal/` 不可以用 `locales`。** 給 AI 的提示和指令版的輸出不該跟著介面語言變。`internal/` 送到畫面上的東西，由畫面換成要顯示的字：名稱用 `say.NameOf`，整句用 `say.Ours`，錯誤用 `say.Err`（`gui/say` 的 `names.go`、`errors.go`）。

### 不可以直接翻的中文

打字習慣、情境、講事情的種類、AI 味、差距都認固定代號（見 `internal/lang/ids.go`），判斷時不可以比中文名稱。舊版存的是中文名稱，讀檔時換成代號（`internal/tone/old.go`、`core` 的 `habitKeys`），對照表 `lang.oldIDs` 是固定的歷史紀錄，改名稱時不要跟著改。

下面這些中文是匯入來源自己的字，仍然拿來判斷，要翻的話只在顯示的那一刻換字：

| 名稱 | 哪裡拿來判斷 |
|---|---|
| 「討論串」「語音」「舞台」「公告」「論壇」「媒體」 | `pages/people/server.go`，名稱來自 `gui/say/chats.go` 的 `ChanKind` |

`Result.Note`、`YearPart.Trait`、`Mood` 的說明、`Habit.Show` 存的是整句中文，也是顯示時才用 `say.Ours` 換，所以改這些不用改 `StatsVersion`。改了 `internal/` 的句子，`say.Hear` 登記的寫法也要一起改。

## 8. 資料放哪

免安裝版，所有東西都在執行檔旁邊的 `Dixi-data`，整個資料夾帶走就能換電腦。測試時用環境變數 `TONE_DATA` 換位置，指令版用 `--data`。

| 檔案 | 內容 |
|---|---|
| `dixi.db` | 聊天紀錄、人物、關係，和算好的回顧、排行（`made`） |
| `state*.json` | 分析結果、做好的檔案、每一版。學別人語氣時各有一份 |
| `dots*.json` | 每一則訊息一點的那張圖 |
| `settings.json` | 設定 |
| `tmp/`、`cache/`、`logs/` | 暫存、快取、當機紀錄 |

資料庫的欄位變多時由 `store/upgrade.go` 升級，動手前會先留一份備份。

各頁自己算的東西（年度和月份回顧、排行、歷程、對話清單）用 `core/made.go` 的 `made` 拿：算過就從 `made` 表讀，沒有才把紀錄讀進記憶體。新增一頁時：

- `name` 要寫出所有會影響結果的條件，例如從哪一天開始、排除了誰。哪個是你、哪些訊息不算、時區和程式版本已經在 `mark` 裡。
- 結果的欄位都要是大寫開頭，不然存不進去；存之前會讀回來比對，不一樣就不存，每次都重算。
- 紀錄一變，資料庫的觸發器會清空整張表（`store/made.go`），不用自己清。

真實對話是使用者的隱私：不要印出來，不要寫進測試、註解或文件。送給 AI 之前一定先問，電話、網址、地址這類聯絡方式由 `chat.Contact` 自動擋下，其他交給使用者自己遮字或排除。

## 9. 測試

```
go build ./... && go vet ./...
go tool mygo vet .
go test ./internal/... ./cmd/... ./tools/...
go test ./gui/...
```

- 測試資料一律用 `internal/tonetest`。
- 畫面測試會真的把畫面畫出來。`TONE_SHOTS=資料夾` 會存截圖，要寫完整路徑，資料夾要先建好；`TONE_SMALL=1` 是 960×600；`TONE_LANG=en` 或 `zh-Hans` 用那種語言跑。
- 每一頁的測試跟程式放同一個資料夾，用 `guitest.Start`、`guitest.Ready` 開視窗。`guitest` 不可以引用 `gui`，整個視窗由各資料夾的 `main_test.go` 傳進去，不然會循環引用。
- 跨好幾頁的測試在 `gui/app_test.go`、`gui/more_test.go`，檢查漏翻的在 `gui/lang_test.go`。
- `TONE_LIVE=1` 才會真的跟 AI 說話，平常不跑。
- `fast_test.go` 拿正規表示式對答案，改 `tone/fast.go`、`lang/text.go`、各語言包的判斷或 `redact.go` 的敏感詞時一定要跑。
- `golden_test.go`（`tone`、`voice`）拿完整的分析結果和提示跟 `testdata/` 比。搬程式、整理詞表時一個字都不能變；故意要改結果才用 `TONE_GOLDEN=1` 重寫。
