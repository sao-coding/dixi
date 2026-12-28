package lang

// 繁體中文（台灣）。詞表、句型、語助詞都自己一份，不跟別的包共用。
// 比對和存檔認代號（見 ids.go），名稱只拿來顯示和寫進提示。

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ---------- 打字習慣 ----------

func zhHantFeatures(p *Pack) []Feature {
	fs := []Feature{
		{Period, "句號", Has("。"), ""}, {Comma, "逗號", HasAny("，,"), ""}, {Question, "問號", HasAny("?？"), ""}, {Exclaim, "驚嘆號", HasAny("!！"), ""},
		{Tilde, "波浪號", HasAny("~～"), ""}, {Dots, "刪節號", Ellipsis, ""}, {Spaces, "空白斷句", Spaced, ""},
		{Haha, "哈哈", Has("哈"), ""}, {Xiaosi, "笑死", Has("笑死"), ""}, {LaughXD, "XD", XD, ""}, {LaughWWW, "www", WW, ""},
		{Emoji, " emoji ", HasEmoji, ""}, {Zhuyin, "注音文", func(s string) bool { return strings.IndexFunc(s, Bopomofo) >= 0 }, ""}, {MixLatin, "夾英文", TwoLatin, ""},
	}
	for _, e := range strings.Fields("啦 欸 誒 喔 哦 噢 耶 吧 齁 嗎 呢 啊 阿 呀 捏 餒 嘛 囉 咧 哩 了 的") {
		fs = append(fs, p.endsWith("句尾「"+e+"」", e))
	}
	return fs
}

var zhHantClosed = []Mark{
	{LaughXD, "XD", "xX", regexp.MustCompile(`(?i)(?:^|[^a-z])x+d+(?:$|[^a-z])`)},
	{Xiaosi, "笑死", "笑", regexp.MustCompile(`笑死`)},
	{LaughWWW, "www", "wW", regexp.MustCompile(`(?i)(?:^|[^a-z])w{2,}(?:$|[^a-z])`)},
	{Haha, "哈哈", "哈", regexp.MustCompile(`(?:^|[^哈])哈哈(?:$|[^哈囉嘍])`)},
	{Haha3, "哈哈哈", "哈", regexp.MustCompile(`(?:^|[^哈])哈哈哈(?:$|[^哈])`)},
	{HahaLong, "一長串哈", "哈", regexp.MustCompile(`哈{4,}`)},
	{FaceQQ, "QQ", "qQ", regexp.MustCompile(`(?i)(?:^|[^a-z])(?:qq|qaq|q_q)(?:$|[^a-z])`)},
	{FaceTT, "T_T", "T", regexp.MustCompile(`(?:^|[^A-Za-z])(?:T_T|TT|T\^T)(?:$|[^A-Za-z])`)},
	{FaceCaret, "^^", "^", regexp.MustCompile(`\^_?\^`)},
	{FaceAngle, ">_<", ">＞", regexp.MustCompile(`>_<|＞＜|> <`)},
	{FaceEquals, "==", "=＝", regexp.MustCompile(`(?:^|[\p{Han} ])(?:==+|= =|＝＝+)(?:$|[\p{Han} ])`)},
	{FaceOrz, "Orz", "oO", regexp.MustCompile(`(?i)(?:^|[^a-z])orz(?:$|[^a-z])`)},
	{FaceSmile, ":)", ":", regexp.MustCompile(`(?::\)|:D|:\(|:P|:3)(?:$|[^A-Za-z0-9/])`)},
	{FaceOwo, "owo", "oOwW", regexp.MustCompile(`(?i)(?:^|[^a-z])(?:owo|uwu|0w0)(?:$|[^a-z])`)},
}

var zhHantEndRE = regexp.MustCompile(`[啦欸誒喔哦噢耶吧齁嗎呢啊阿呀捏餒嘛囉咧哩]$`)

// zhHantAsks 同 [?？]|[嗎呢蛤]\s*$|^蛤。
func zhHantAsks(s string) bool {
	if strings.ContainsAny(s, "?？") || strings.HasPrefix(s, "蛤") {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(strings.TrimRight(s, " \t\n\f\r"))
	return r == '嗎' || r == '呢' || r == '蛤'
}

var zhHantCompare = func() []Feature {
	re := func(s string) func(string) bool { return regexp.MustCompile(s).MatchString }
	return []Feature{{Period, "句號", re(`。`), ""}, {Comma, "逗號", re(`[，,]`), ""}, {Question, "問號", re(`[?？]`), ""}, {Exclaim, "驚嘆號", re(`[!！]`), ""}, {Emoji, "emoji", HasEmoji, ""},
		{Zhuyin, "注音文", re(`[ㄅ-ㄩ]`), ""}, {Haha, "哈哈", re(`哈`), ""}, {Particles, "句尾有啦、欸、喔這類", func(s string) bool {
			return zhHantEndRE.MatchString(TailRE.ReplaceAllString(s, ""))
		}, ""}}
}()

// ---------- AI 腔的用字 ----------

// zhHantCandidates 是固定候選：AI 回中文聊天時很常出現、真人隨口聊天比較少打的字詞和符號。
// 挑法是看 AI 回訊息常見的幾種腔調：裝可愛的語助詞和符號、先附和再說、客氣的關心、給建議的書面話。
// 只是候選，本人其實常用的不會進清單（見 tone 的 avoidOf）。越前面的越典型，清單放不下時先留前面的。
var zhHantCandidates = strings.Fields(`
	呢 哦 呀 ～ 😊 沒問題 當然 聽起來 辛苦了 加油 其實 確實 的確 希望 真的很 感覺很
	唷 喲 哇 嗯嗯 哎呀 好的 了解 沒錯 原來如此 看起來 太棒了 很棒 不錯呢 超級
	好好休息 照顧自己 別擔心 沒關係 慢慢來 記得 要注意 期待 祝你 享受
	可以試試 建議 不妨 或許 需要的話 如果需要 隨時 分享 相信 值得 理解 一起
	😄 🥰 ✨ 👍 💪 🎉 … ！！
`)

// ---------- 講一件事 ----------

var zhHantKinds = []Kind{
	{KindVent, regexp.MustCompile(`煩|傻眼|太扯|超扯|很雷|超雷|爛|氣死|受不了|有夠|莫名其妙|誇張|搞什麼|到底在`)},
	{KindRecommend, regexp.MustCompile(`推薦|大推|[超很真]的?好[吃看用玩喝笑聽]|一定要|必[吃看買玩]|值得|去試`)},
	{KindExplain, regexp.MustCompile(`因為|意思|所以|的話|就會|要先|通常|其實|簡單|差在|原因|比較`)},
	{KindEvent, regexp.MustCompile(`後來|結果|那時候|那天|昨天|剛剛|本來|突然|一開始|之前`)},
}

// ---------- 聊天情境 ----------

var zhHantSituations = []Situation{
	{SitBye, regexp.MustCompile(`晚安|掰掰|(?i:bye)|先睡|去睡|早點睡`), nil},
	{SitRefuse, nil, regexp.MustCompile(`沒辦法|不行|不能|沒空|不去|不了|不要|下次吧|改天`)},
	{SitComfort, regexp.MustCompile(`好累|好煩|難過|心情|壓力|哭|唉|崩潰|生氣|不爽|累死|煩死`), nil},
	{SitGoodNews, regexp.MustCompile(`恭喜|上榜|錄取|考上|過了!|過了！|中獎|抽到|太棒|成功了|終於`), nil},
	{SitPlan, regexp.MustCompile(`幾點|明天|後天|今晚|禮拜|星期|週末|要不要|一起|出來|有空`), nil},
	{SitThanks, regexp.MustCompile(`謝|感謝|抱歉|對不起|不好意思`), nil},
	{SitGreet, regexp.MustCompile(`^(嗨|哈囉|哈嘍|安安|早安|午安|(?i:hi|hello|hey)|在嗎|在幹嘛|早$|早 )`), nil},
	{SitJoke, regexp.MustCompile(`(?i)哈哈|笑死|XD|😂|🤣|白痴|靠北|屁`), nil},
	{SitAsked, regexp.MustCompile(`[?？]|嗎|什麼|怎麼|為什麼|哪|誰|幾|呢`), nil},
}

// ---------- AI 味 ----------

const zhHantContrast = "直接講後面那個意思就好，不要先否定再翻轉"

// 句型。都是自己照中文寫作的觀察寫的，weight 3 是一看就知道，1 是只當參考。
var zhHantProbes = []*Probe{
	{"contrast", RuleContrast, 3, "不並與", regexp.MustCompile(`不(只|僅|單|光)?(只|僅|單)?是[^。！？\n]{1,32}?(而是|更是|還是一[種個場份])|不在於?[^。！？\n]{1,24}?而?在於?|與其說[^。！？\n]{1,24}?(不如|倒不如|更像)|不(僅|只|光)[^。！？\n]{2,24}?更(是|能|讓|像)?`), zhHantContrast, "「不是 A，而是 B」「不只是 A，更是 B」"},
	{"contrast2", RuleContrast, 1, "不", regexp.MustCompile(`不是[^，。！？\n]{1,18}[，。]\s*(這|它|那)?是`), zhHantContrast, ""},
	{"contrast3", RuleContrast, 3, "不", regexp.MustCompile(`不是[^。！？\n]{1,18}[，、]\s*(也|更)?不是[^。！？\n]{1,18}[，、]\s*(這|它|那|而|就)?是`), zhHantContrast, "「不是 A，不是 B，是 C」"},
	{"reveal", RuleReveal, 2, "：:", regexp.MustCompile(`(核心|重點|關鍵|真相|答案|結論|事實|現實|問題|原因|好消息|壞消息|差別|本質|秘訣|訣竅|總結|說)[^，。！？：:\n]{0,8}[：:]`), "拿掉預告和冒號，直接講出來", "「重點是：」「答案很簡單：」這種先預告再冒號"},
	{"open", RuleOpen, 3, "在隨當身", regexp.MustCompile(`^(在|當)(這個|現在這個|當今|現今|如今|今天這個)?[^，。！？\n]{0,14}(時代|社會|世界|年代|浪潮|今日|今天)(裡|中|下)?[，,]|^隨著[^。！？\n]{2,24}?(發展|普及|興起|進步|崛起|演進|到來|成熟)|^(身|作)為(一個|一名|一位)[^，。\n]{2,16}[，,]`), "拿掉暖身，從實際發生的那件事開始講", "「在這個…的時代」「隨著…的發展」這種開場"},
	{"conclude", RuleOpen, 2, "結先一", regexp.MustCompile(`^(我)?(先|直接)(說|講|給|上)(個|你)?[^，。！？\n]{0,6}結論|^結論(先|放前面)|^一句話(總結|講完|來說)`), "不用先給結論，照你遇到的順序講", "一開頭先下結論"},
	{"hook", RuleOpen, 2, "你您大", regexp.MustCompile(`^(你|您|大家)(是否|是不是|有沒有)(也)?(曾經?|想過|遇過|覺得|好奇)`), "不要用問句暖身，直接從你的事開始講", "「你是否也曾…」這種開場"},
	{"cta", RuleClose, 2, "歡記快趕可底下問留", regexp.MustCompile(`留言(跟|告訴|讓)我|(歡迎|記得|快來|趕快)[^。！？\n]{0,14}(留言|分享|按讚|追蹤|訂閱|收藏|告訴我|討論|交流)|(可以|底下|下面)[^。！？\n]{0,6}(留言|分享給我|告訴我)|問(問|一下)?大家`), "他沒有要呼籲什麼，拿掉", "結尾叫人留言、分享、按讚"},
	{"moral", RuleClose, 3, "讓願未拭希", regexp.MustCompile(`讓我們[^。！？\n]{2,30}|未來可期|拭目以待|願[你我][^。！？\n]{2,24}|希望(這|以上|對|能|可以)[^。！？\n]{0,18}(幫助|啟發|收穫|共鳴|參考)`), "不用昇華也不用祝福，講完就停", "「讓我們一起…」「希望對你有幫助」這種收尾"},
	{"golden", RuleClose, 2, "也或這才", regexp.MustCompile(`^(也許|或許|這或許|這也許|這大概)[^。！？\n]{0,24}(就是|才是|正是)|才是(真正|最)[^。！？\n]{2,20}$|這(，)?(就是|正是)[^。！？\n]{2,18}(意義|力量|魅力|價值|模樣)`), "不要用金句收尾，停在實際的事上", "結尾放一句金句"},
	{"bot", RuleBot, 3, "以當好如希需", regexp.MustCompile(`以下(是|為)[^。！？\n]{0,14}(版本|草稿|內容|文章|貼文|整理|範例)|^(當然|好的|沒問題)[，！!,]|如果[你您](需要|想要|願意|想)[^。！？\n]{0,24}(我可以|我也可以|告訴我|跟我說)|需要我(幫|再)`), "這是 AI 在跟人說話，拿掉", ""},
	{"stack", RuleStack, 1, "的", regexp.MustCompile(`(一|這|那)(個|種|套|款|場|份|項|段)[\p{Han}]{14,}的[\p{Han}]{2,}`), "形容詞太長，拆成兩句講", "一個名詞前面掛一長串形容"},
	{"pilefour", RulePile, 2, "、；", regexp.MustCompile(`[^，。！？；\n、]{1,16}(、[^，。！？；\n、]{1,16}){3,}|[^。！？\n]*；[^。！？\n]*；[^。！？\n]*`), "只留最有感的一兩個，其他拿掉或分開講；真的要列齊的資料就留著", "一句話用頓號或分號排一大串"},
}

// 詞表只當輔助。研究指出這類詞在新的 AI 身上已經分不太出來，所以一個只算一分。
var zhHantHollow = strings.Fields(`賦能 閉環 抓手 全方位 無縫 極致 顛覆 重塑 痛點 底層邏輯 一站式 深度融合 舉足輕重 不可或缺 至關重要 瞬息萬變 深入探討 蓬勃發展 錯綜複雜 里程碑
	值得一提的是 值得注意的是 總而言之 綜上所述 總的來說 不僅如此 除此之外 與此同時 換句話說 由此可見 不難發現 毋庸置疑`)

// 第二代 AI 味：叫 AI「寫得像真人」之後它最愛加的那些話。
var zhHantBuddy = strings.Fields(`老實說 說實話 說真的 說白了 講白了 說穿了 坦白說 坦白講 講真 不瞞你說 不誇張 真心不騙 你沒看錯 懂的都懂 先別急 聽我說 我必須說 沒在開玩笑`)

// 中國用語 → 台灣的講法。兩邊都有人用、或看上下文才知道的不放。
var zhHantChina = map[string]string{
	"視頻": "影片", "軟件": "軟體", "硬件": "硬體", "網絡": "網路", "信息": "訊息或資訊", "默認": "預設", "內存": "記憶體", "硬盤": "硬碟", "服務器": "伺服器",
	"屏幕": "螢幕", "鼠標": "滑鼠", "打印": "列印", "激活": "啟用", "兼容": "相容", "博客": "部落格", "線程": "執行緒", "字符串": "字串", "鏈接": "連結", "賬號": "帳號",
	"文檔": "文件", "用戶體驗": "使用體驗", "開源項目": "開源專案", "性價比": "CP 值", "靠譜": "可靠", "小夥伴": "大家", "乾貨": "重點", "接地氣": "親切", "立馬": "馬上",
	"牛逼": "厲害", "給力": "很讚", "出租車": "計程車", "公交車": "公車", "高清": "高畫質", "短視頻": "短影片", "優盤": "隨身碟", "攝像頭": "鏡頭", "筆記本電腦": "筆電",
	"人工智能": "人工智慧", "智能手機": "智慧型手機", "數據庫": "資料庫", "源代碼": "原始碼", "代碼": "程式碼", "程序員": "工程師", "卸載": "解除安裝", "點贊": "按讚", "獲取": "取得",
}

// 只有簡體才有的字，正體文章裡出現就是漏掉沒轉。
const zhHantSimplified = "这们说时对发过还进经现问关开样实点让给听边请认该谢应变书爱网页线级远长见钱东车马鸟鱼门风饭飞单电话语读写间题业务产动员块钟际场"

// 意思一樣的詞。同一篇裡一組用到三個以上，就是在硬換詞。
var zhHantSwaps = [][]string{
	{"提升", "提高", "增強", "增進", "強化", "加強"},
	{"使用", "運用", "利用", "採用", "應用"},
	{"協助", "幫助", "輔助", "支援", "助力"},
	{"重要", "關鍵", "核心", "重大", "必要"},
	{"快速", "迅速", "高效", "即時", "飛快"},
	{"製作", "打造", "建立", "構建", "建構", "創建"},
	{"簡單", "簡潔", "直覺", "輕鬆", "便利"},
	{"展現", "呈現", "顯示", "體現", "彰顯"},
	{"方便", "便捷", "省時", "省力", "省事"},
}

// 段落開頭的接話。偶爾一次沒關係，每段都這樣就太順了。
var zhHantGlue = regexp.MustCompile(`^(這(也|就|正)?(解釋|說明|意味|代表|告訴)|從這個角度|也正因|正因(如此|為)|換句話說|不僅如此|除此之外|更重要的是|與此同時|同時|此外|接下來|然而|因此|當然|而這|另一方面|首先|其次|再者|最後)`)

var zhHantGlueWords = strings.Fields("這也說明 從這個角度 也正因 換句話說 不僅如此 除此之外 更重要的是 與此同時 同時 此外 接下來 然而 因此 當然 另一方面 首先 其次 再者 最後")

var (
	zhHantHead    = regexp.MustCompile(`^\s*(#{1,6}\s+\S|\*\*[^*\n]{1,30}\*\*\s*$|【[^】\n]{1,24}】\s*$|[一二三四五六七八九十]{1,3}、[^，。！？\n]{1,20}$)`)
	zhHantRestate = regexp.MustCompile(`^(關於|說到|談到|提到|講到|聊到|至於)`)
	zhHantShield  = regexp.MustCompile("`[^`\n]+`|https?://[^\\s，。！？、）」]+|\\]\\([^)\\s]+\\)|「[^「」\n]*」|『[^『』\n]*』|［某[^［］]*］")
	zhHantStop    = regexp.MustCompile(`[。！？!?…]+[」』）)]*`)
)

// 「這不是工具。是一種態度。」拆成兩句的也算。
func zhHantSplit(a string, size int, b string) (split, sure bool) {
	split = strings.Contains(a, "不是") && size <= 18 && !strings.ContainsAny(a, "？?") &&
		(strings.HasPrefix(b, "是") || strings.HasPrefix(b, "而是") || strings.HasPrefix(b, "它是") || strings.HasPrefix(b, "這是"))
	return split, strings.HasPrefix(b, "而是")
}

func zhHantAsksReader(s string) bool {
	l := strings.TrimRight(s, "？? ")
	return l != s && (strings.HasPrefix(l, "你") || strings.HasPrefix(l, "大家") || strings.HasPrefix(l, "那你"))
}

// 接在中文後面的半形標點 → 全形。
var zhHantFull = map[rune]string{',': "，", ';': "；", ':': "：", '!': "！", '?': "？"}

// zhHantFix 把中文裡的半形標點和中國式引號換成台灣的打法。hid 裡被蓋住的就是不該動的。
func zhHantFix(s, hid string) (string, int) {
	var b strings.Builder
	n, open, skip := 0, false, 0
	var prev rune
	han := func(r rune) bool { return unicode.Is(unicode.Han, r) || strings.ContainsRune("」』）】", r) }
	for i, r := range s {
		if i < skip {
			prev = r
			continue
		}
		size := utf8.RuneLen(r)
		if size < 0 || hid[i:i+size] != s[i:i+size] {
			b.WriteString(s[i : i+max(size, 1)])
			prev = r
			continue
		}
		next, _ := utf8.DecodeRuneInString(s[i+size:])
		end := i+size == len(s)
		to := ""
		switch {
		case zhHantFull[r] != "" && han(prev) && next != '[' && next != '/':
			to = zhHantFull[r]
		case r == '.' && han(prev) && (end || next == '\n' || next == ' ' || han(next)):
			to = "。"
		case r == '“':
			to = "「"
		case r == '”':
			to = "」"
		case r == '"' && (open || han(next)):
			to = map[bool]string{false: "「", true: "」"}[open]
			open = !open
		}
		if r == '\n' {
			open = false
		}
		prev = r
		if to == "" {
			b.WriteRune(r)
			continue
		}
		n++
		b.WriteString(to)
		if next == ' ' && !strings.ContainsRune("\"“”", r) { // 全形後面不用再空一格
			skip = i + size + 1
		}
	}
	return b.String(), n
}

func newZhHant() *Pack {
	p := &Pack{
		ID:        "zh-Hant",
		LaughTail: "哈wW",
		Closed:    zhHantClosed,
		EndWords:  "啦欸誒喔哦噢耶吧齁嗎呢啊阿呀捏餒嘛囉咧哩",
		LaughRun:  regexp.MustCompile(`哈+`),
		NotLaugh:  regexp.MustCompile(`哈[囉嘍欠利]`),
		Laugh:     "哈哈",
		Asks:      zhHantAsks,
		Compare:   zhHantCompare,

		PhraseHead:  "的了嗎呢吧啊",
		PhraseTails: []string{"我", "你", "他", "她"},

		Candidates: zhHantCandidates,
		Particles:  "啦欸誒喔哦噢耶吧齁嗎呢啊阿呀捏餒嘛囉咧哩唷喲哇呦",
		CutHead:    "的了嗎呢吧啊我你他她是在",
		CutTail:    "的我你他她是在",
		PlainPunct: "。，,.?？!！、「」『』（）()［］【】[]\"'“”‘’-_/:@#",

		Links:       strings.Fields("然後 就是 所以 反正 其實 而且 結果 因為 不過 但是 可是 還有 後來 基本上 總之 如果 應該 好像 感覺 真的 有夠 蠻 滿 超 欸 啊"),
		Kinds:       zhHantKinds,
		DefaultKind: KindExplain,
		Link:        regexp.MustCompile(`因為|所以|但|可是|然後|結果|後來|如果|而且|不過|就是|其實|反正|還有|的話|一開始|本來|之後`),
		AsideAsk:    "?？嗎",
		Situations:  zhHantSituations,
		Pet:         regexp.MustCompile(`寶貝|寶寶|北鼻|親愛的|老公|老婆|(?i:\b(baby|babe|honey|darling)\b)`),
		PetFirst:    "寶北親老bBhHdD",
		Detail:      regexp.MustCompile(`\d|[一二兩三四五六七八九十半幾][個次天年月週點分塊元歲人杯件小]|昨天|前天|今天|上次|上週|上個月|去年|那天|後來|結果|本來|突然|早上|晚上|下午|凌晨|煩|氣|累|爽|尷尬|傻眼|後悔|超|卡住|失敗|弄錯|忘記|發現`),

		Prompt: Prompt{
			Speaking: "台灣人平常講話",
			Name:     "繁體中文",
			Skill:    "用繁體中文",
			Quotes:   "「」",
			Ask: map[string][]string{
				"":       {"最煩或最好笑的是哪一段？", "有沒有記得的數字、時間或糗事？", "你自己最想講的是哪一點？"},
				"readme": {"當初為什麼想做這個？", "它現在還做不到什麼？", "裝起來或用起來要先準備什麼？"},
			},
		},

		Slop: Slop{
			Probes:      zhHantProbes,
			Hollow:      zhHantHollow,
			HollowHint:  func(w string) string { return "「" + w + "」是空話，換成實際的事，或直接拿掉" },
			Buddy:       zhHantBuddy,
			BuddyHint:   func(w string) string { return "他不會講「" + w + "」，拿掉，後面那句直接講" },
			BuddyWeight: 2,
			NeverBuddy:  func(ws []string) string { return "拿來裝熟的「" + strings.Join(ws, "」「") + "」" },

			Regional:     zhHantChina,
			RegionalRule: RuleChina,
			RegionalHint: func(w string) string { return "「" + w + "」台灣會說「" + zhHantChina[w] + "」" },
			Foreign:      zhHantSimplified,
			ForeignRule:  RuleChina,
			ForeignHint:  func(r rune) string { return "有簡體字「" + string(r) + "」，改成正體" },

			SwapGroups: zhHantSwaps,
			SwapHint: func(first, now string) string {
				return "前面用了「" + first + "」，這裡又換成「" + now + "」。同一件事用同一個詞就好"
			},

			Glue:      zhHantGlue,
			GlueWords: zhHantGlueWords,
			Head:      zhHantHead,
			Shield:    zhHantShield,
			Stop:      zhHantStop,

			SplitContrast: zhHantSplit,
			AsksReader:    zhHantAsksReader,
			Restate:       zhHantRestate,
			ListMark:      "、",
			MarksRule:     RuleMarks,
			Fix:           zhHantFix,

			Hints: Hints{
				Contrast:  zhHantContrast,
				Emoji:     "不要一條配一個 emoji，用一般的句子講",
				List:      "不要條列，改成一般的句子講出來",
				Bold:      "拿掉粗體的星號",
				Flat:      "這幾句長度都差不多。把兩句併起來，或讓其中一句很短，意思不要變",
				Glue:      "拿掉開頭的接話，直接講下一件事",
				Marks:     "中文用全形標點和「」",
				Dash:      "拿掉破折號，用逗號或拆成兩句",
				AskReader: "不要用問讀者的問句收尾，講完就停",
				Restate:   "不要先複述題目，直接從事情講起",
				Heads: func(allow int) string {
					return fmt.Sprintf("小標題太多，這篇最多留 %d 個。拿掉之後上下段要接得起來", allow)
				},
			},
		},
	}
	p.Features = zhHantFeatures(p)
	p.Slop.finish()
	return p
}
