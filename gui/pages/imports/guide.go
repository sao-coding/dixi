package imports

import (
	"dixi/gui/say"
	"dixi/locales"
)

// 下載教學是 internal/chat 寫的中文，畫面上換成介面的語言。那邊改了字，這裡也要一起改。
var _ = say.Hear(
	say.As("Instagram 和 Messenger", say.Just(locales.GuideMetaTab)),
	say.As("打開帳號管理中心，Instagram 和 Messenger 都在這裡。", say.Just(locales.GuideMetaStep1)),
	say.As("點「你的資訊和權限」，再點「匯出你的資訊」。", say.Just(locales.GuideMetaStep2)),
	say.As("只勾「訊息」，格式選 JSON，日期選「所有時間」。", say.Just(locales.GuideMetaStep3)),
	say.As("等通知說準備好了，下載下來，再回到這裡。", say.Just(locales.GuideMetaStep4)),
	say.As("打開帳號管理中心", say.Just(locales.GuideMetaLink)),
	say.As("（包含加密聊天）", say.Just(locales.GuideMetaIncl)),
	say.As("Messenger 的加密聊天要另外下載", say.Just(locales.GuideSealedTitle)),
	say.As("一般的匯出只有加密以前的訊息。打開下面這一頁，按下載，等幾分鐘它會自己存成 zip，中間不要關掉。", say.Just(locales.GuideSealedText)),
	say.As("打開加密聊天下載頁", say.Just(locales.GuideSealedLink)),
	say.As("有對方的話，但可能被停權", say.Just(locales.GuideDceBrief)),
	say.As("這不是 Discord 做的工具。用個人帳號跑這類工具違反 Discord 的條款，有可能被停權，請自己決定要不要用。", say.Just(locales.GuideDceWarn)),
	say.As("到下面的網頁下載 DiscordChatExporter，照它的說明登入。登入碼等於密碼，不要給任何人。Dixi 不會跟你要。", say.Just(locales.GuideDceStep1)),
	say.As("左邊選「Direct Messages」，右邊按住 Ctrl 能選好幾個人。", say.Just(locales.GuideDceStep2)),
	say.As("格式選 JSON，日期不要填，全部匯出到同一個資料夾。", say.Just(locales.GuideDceStep3)),
	say.As("再回到這裡，選那個資料夾。", say.Just(locales.GuideDceStep4)),
	say.As("打開 DiscordChatExporter 的網頁", say.Just(locales.GuideDceLink)),
	say.As("只有你說的話，帳號沒有風險", say.Just(locales.GuidePkgBrief)),
	say.As("在 Discord 打開「使用者設定」，點「資料與隱私」。", say.Just(locales.GuidePkgStep1)),
	say.As("找到「要求您的資料」，只勾「帳號」和「訊息」就夠了。手機版只能全部一起要。", say.Just(locales.GuidePkgStep2)),
	say.As("等 Discord 寄信，最久要等 30 天。信裡的連結 30 天內有效。", say.Just(locales.GuidePkgStep3)),
	say.As("下載 package.zip，不用解開，再回到這裡。", say.Just(locales.GuidePkgStep4)),
	say.As("拿得到什麼", say.Just(locales.GuidePkgNoteTitle)),
	say.As("裡面沒有對方的話，所以只用來看你的用字，和你每個月說了幾則。算不出多久回，也不會拿去教 AI 怎麼回話。", say.Just(locales.GuidePkgNote)),
	say.As("看 Discord 的官方說明", say.Just(locales.GuidePkgLink)),
	say.As("用手機打開一個聊天，點右上角選單裡的「設定」。", say.Just(locales.GuideLineStep1)),
	say.As("點「傳送聊天記錄」，例如用電子郵件寄給自己。", say.Just(locales.GuideLineStep2)),
	say.As("把收到的 .txt 存到電腦的「下載」，檔名不用改。", say.Just(locales.GuideLineStep3)),
	say.As("其他聊天也照做，再一起拖進來。LINE 一次只能傳一個聊天。", say.Just(locales.GuideLineStep4)),
	say.As("用手機傳比較完整", say.Just(locales.GuideLineNoteTitle)),
	say.As("電腦版的「儲存聊天」只會存當時畫面上有的訊息。LINE 設定裡的「備份聊天記錄」是另一種東西，這裡讀不了。", say.Just(locales.GuideLineNote)),
	say.As("看 LINE 的官方說明", say.Just(locales.GuideLineLink)),
	say.As("LINE 的 txt", say.Just(locales.GuideLineAlone)),
	say.As("ChatLab 的 json", say.Just(locales.GuideChatLabAlone)),
	say.As("dixi-chat 的 jsonl", say.Just(locales.GuideDixiAlone)),
	say.As("官方資料包", say.Just(locales.NamePackage)),
)
