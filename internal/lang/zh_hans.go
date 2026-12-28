package lang

// 简体中文（中国大陆）。詞表、句型、語助詞都自己一份，不跟別的包共用，也不在執行時從繁體轉。
// 比對和存檔認代號（見 ids.go），功能一樣的跟其他包用同一個代號；名稱寫繁體字。
// 給使用者和 AI 看的句子用簡體。

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ---------- 打字習慣 ----------

// zhHansLaugh 是不是在笑：「哈哈」以上，或單獨的哈。接在別的字後面的一個「哈」是語助詞（好哈、没事哈）。
func zhHansLaugh(s string) bool {
	if strings.Contains(s, "哈哈") {
		return true
	}
	var prev rune
	for _, r := range s {
		if r == '哈' && !unicode.Is(unicode.Han, prev) {
			return true
		}
		prev = r
	}
	return false
}

var zhHansHhhRE = regexp.MustCompile(`(?i)(?:^|[^a-z])h{3,}(?:$|[^a-z])`)

func zhHansHhh(s string) bool {
	return strings.ContainsAny(s, "hH") && zhHansHhhRE.MatchString(s)
}

func zhHansFeatures(p *Pack) []Feature {
	fs := []Feature{
		{Period, "句號", Has("。"), ""}, {Comma, "逗號", HasAny("，,"), ""}, {Question, "問號", HasAny("?？"), ""}, {Exclaim, "驚嘆號", HasAny("!！"), ""},
		{Tilde, "波浪號", HasAny("~～"), ""}, {Dots, "刪節號", Ellipsis, ""}, {Spaces, "空白斷句", Spaced, ""},
		{Haha, "哈哈", zhHansLaugh, ""}, {Xiaosi, "笑死", Has("笑死"), ""}, {LaughXD, "XD", XD, ""}, {LaughWWW, "www", WW, ""}, {LaughHHH, "hhh", zhHansHhh, ""},
		{Emoji, " emoji ", HasEmoji, ""}, {MixLatin, "夾英文", TwoLatin, ""},
	}
	// 名稱＋實際打的字。同一個語助詞的簡繁寫法沿用同一個名稱。
	for _, e := range strings.Fields("啦啦 欸欸 誒诶 喔喔 哦哦 噢噢 耶耶 吧吧 齁齁 嗎吗 呢呢 啊啊 阿阿 呀呀 捏捏 餒馁 嘛嘛 囉啰 咧咧 哩哩 了了 的的 呗呗 哒哒 咯咯 哈哈") {
		r, n := utf8.DecodeRuneInString(e)
		fs = append(fs, p.endsWith("句尾「"+string(r)+"」", e[n:]))
	}
	return fs
}

var zhHansClosed = []Mark{
	{LaughXD, "XD", "xX", regexp.MustCompile(`(?i)(?:^|[^a-z])x+d+(?:$|[^a-z])`)},
	{Xiaosi, "笑死", "笑", regexp.MustCompile(`笑死`)},
	{LaughWWW, "www", "wW", regexp.MustCompile(`(?i)(?:^|[^a-z])w{2,}(?:$|[^a-z])`)},
	{LaughHHH, "hhh", "hH", zhHansHhhRE},
	{Haha, "哈哈", "哈", regexp.MustCompile(`(?:^|[^哈])哈哈(?:$|[^哈啰喽])`)},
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

var zhHansEndRE = regexp.MustCompile(`(?:[啦欸诶喔哦噢耶吧齁吗呢啊阿呀捏馁嘛啰咧哩呗哒咯]|[^哈\P{Han}]哈)$`)

func zhHansAsks(s string) bool {
	if strings.ContainsAny(s, "?？") || strings.HasPrefix(s, "蛤") {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(strings.TrimRight(s, " \t\n\f\r"))
	return r == '吗' || r == '呢' || r == '蛤'
}

var zhHansCompare = func() []Feature {
	re := func(s string) func(string) bool { return regexp.MustCompile(s).MatchString }
	return []Feature{{Period, "句號", re(`。`), ""}, {Comma, "逗號", re(`[，,]`), ""}, {Question, "問號", re(`[?？]`), ""}, {Exclaim, "驚嘆號", re(`[!！]`), ""}, {Emoji, "emoji", HasEmoji, ""},
		{Haha, "哈哈", zhHansLaugh, ""}, {Particles, "句尾有啦、欸、喔這類", func(s string) bool {
			return zhHansEndRE.MatchString(TailRE.ReplaceAllString(s, ""))
		}, ""}}
}()

// ---------- AI 腔的用字 ----------

// zhHansCandidates 是固定候選，挑法跟別的包一樣：AI 回聊天很常出現、真人隨口聊天比較少打的。越前面越典型。
var zhHansCandidates = strings.Fields(`
	呢 哦 呀 ～ 😊 没问题 当然 听起来 辛苦了 加油 其实 确实 的确 希望 真的很 感觉很
	哟 哇 嗯嗯 哎呀 好的 了解 没错 原来如此 看起来 太棒了 很棒 不错呢 超级
	好好休息 照顾自己 别担心 没关系 慢慢来 记得 要注意 期待 祝你 享受
	可以试试 建议 不妨 或许 需要的话 如果需要 随时 分享 相信 值得 理解 一起
	😄 🥰 ✨ 👍 💪 🎉 … ！！
`)

// ---------- 講一件事 ----------

var zhHansKinds = []Kind{
	{KindVent, regexp.MustCompile(`烦|无语|离谱|太扯|坑|踩雷|气死|受不了|服了|莫名其妙|夸张|搞什么|到底在`)},
	{KindRecommend, regexp.MustCompile(`推荐|安利|种草|[超很真]的?好[吃看用玩喝笑听]|一定要|必[吃看买玩]|值得|去试`)},
	{KindExplain, regexp.MustCompile(`因为|意思|所以|的话|就会|要先|通常|其实|简单|差在|原因|比较`)},
	{KindEvent, regexp.MustCompile(`后来|结果|那时候|那天|昨天|刚刚|刚才|本来|突然|一开始|之前`)},
}

// ---------- 聊天情境 ----------

var zhHansSituations = []Situation{
	{SitBye, regexp.MustCompile(`晚安|拜拜|(?i:bye)|先睡|去睡|睡了|早点睡|早点休息`), nil},
	{SitRefuse, nil, regexp.MustCompile(`没办法|不行|不能|没空|不去|去不了|来不了|就不了|不了不了|^不了|不要|下次吧|改天`)},
	{SitComfort, regexp.MustCompile(`好累|好烦|难过|难受|心情|压力|哭|唉|崩溃|生气|不爽|累死|烦死|气死|气炸|无语`), nil},
	{SitGoodNews, regexp.MustCompile(`恭喜|上岸|录取|考上|过了!|过了！|中奖|抽到|太棒|成功了|终于`), nil},
	{SitPlan, regexp.MustCompile(`几点|明天|后天|今晚|礼拜|星期|周末|要不要|一起|出来|有空`), nil},
	{SitThanks, regexp.MustCompile(`谢|感谢|抱歉|对不起|不好意思`), nil},
	{SitGreet, regexp.MustCompile(`^(嗨|哈喽|哈啰|早安|早上好|午安|晚上好|(?i:hi|hello|hey)|在吗|在干嘛|在干啥|早$|早 )`), nil},
	{SitJoke, regexp.MustCompile(`(?i)哈哈|笑死|XD|😂|🤣|hhh|白痴|屁`), nil},
	{SitAsked, regexp.MustCompile(`[?？]|吗|什么|啥|怎么|为什么|哪|谁|几|呢`), nil},
}

// ---------- AI 味 ----------

const zhHansContrast = "直接讲后面那个意思就好，不要先否定再翻转"

// 大陸真人也常用的給 1，要好幾項一起出現才會重；一看就是的給 3。
var zhHansProbes = []*Probe{
	{"contrast", RuleContrast, 3, "不与", regexp.MustCompile(`不(只|仅|单|光)?(只|仅|单)?是[^。！？\n]{1,32}?(而是|更是)|不在于?[^。！？\n]{1,24}?而在于?|与其说[^。！？\n]{1,24}?(不如|倒不如|更像)|不(仅|只|光)[^。！？\n]{2,24}?更(是|能|让|像)`), zhHansContrast, "“不是 A，而是 B”“不仅是 A，更是 B”"},
	{"contrast2", RuleContrast, 1, "不", regexp.MustCompile(`不是[^，。！？\n]{1,18}[，。]\s*(这|它|那)?是`), zhHansContrast, ""},
	{"contrast3", RuleContrast, 3, "不", regexp.MustCompile(`不是[^。！？\n]{1,18}[，、]\s*(也|更)?不是[^。！？\n]{1,18}[，、]\s*(这|它|那|而|就)?是`), zhHansContrast, "“不是 A，不是 B，是 C”"},
	{"reveal", RuleReveal, 2, "：:", regexp.MustCompile(`(核心|重点|关键|真相|答案|结论|事实|现实|好消息|坏消息|区别|本质|秘诀|诀窍)[^，。！？：:\n]{0,8}[：:]`), "拿掉预告和冒号，直接讲出来", "“重点是：”“答案很简单：”这种先预告再冒号"},
	{"open", RuleOpen, 3, "在随当身作", regexp.MustCompile(`^(在|当)(这个|现在这个|当今|现今|如今)?[^，。！？\n]{0,14}(时代|社会|浪潮|当下)(里|中|下)?[，,]|^随着[^。！？\n]{2,24}?(发展|普及|兴起|进步|崛起|演进|到来|成熟)|^(身|作)为(一个|一名|一位)[^，。\n]{2,16}[，,]`), "拿掉暖身，从实际发生的那件事开始讲", "“在这个…的时代”“随着…的发展”这种开场"},
	{"conclude", RuleOpen, 2, "结先一", regexp.MustCompile(`^(我)?(先|直接)(说|讲|给|上)(个|你)?[^，。！？\n]{0,6}结论|^结论(先|放前面)|^一句话(总结|讲完|来说)`), "不用先给结论，照你遇到的顺序讲", "一开头先下结论"},
	{"hook", RuleOpen, 2, "你您大", regexp.MustCompile(`^(你|您|大家)(是否|是不是|有没有)(也)?(曾经?|想过|遇过|遇到过|觉得|好奇)`), "不要用问句暖身，直接从你的事开始讲", "“你是否也曾…”这种开场"},
	{"cta", RuleClose, 2, "评欢记快赶对", regexp.MustCompile(`评论区[^。！？\n]{0,8}(留言|告诉我|见|聊聊|分享)|(欢迎|记得|快来|赶快)[^。！？\n]{0,14}(评论区|留言|点赞|关注|订阅|收藏|转发|告诉我|讨论|交流)|对此[，,]?(你|大家)(们)?(怎么看|有什么看法)`), "他没有要呼吁什么，拿掉", "结尾叫人在评论区留言、点赞、关注"},
	{"moral", RuleClose, 3, "让愿未拭", regexp.MustCompile(`让我们(携手|一起|共同)[^。！？\n]{0,30}|未来可期|拭目以待|愿[你我][^。！？\n]{2,24}`), "不用升华也不用祝福，讲完就停", "“让我们携手…”“未来可期”这种收尾"},
	{"hope", RuleClose, 1, "希", regexp.MustCompile(`希望(这|以上|对|能|可以)[^。！？\n]{0,18}(帮助|启发|收获|共鸣|参考)`), "不用祝福，讲完就停", ""},
	{"golden", RuleClose, 2, "也或这才", regexp.MustCompile(`^(也许|或许|这或许|这也许|这大概)[^。！？\n]{0,24}(就是|才是|正是)|才是(真正|最)[^。！？\n]{2,20}$|这(，)?(就是|正是)[^。！？\n]{2,18}(意义|力量|魅力|价值|模样)`), "不要用金句收尾，停在实际的事上", "结尾放一句金句"},
	{"bot", RuleBot, 3, "以当好如需", regexp.MustCompile(`以下(是|为)[^。！？\n]{0,14}(版本|草稿|内容|文章|范文|整理|范例)|^(当然|好的|没问题)[！!]|如果[你您](需要|想要|愿意|想)[^。！？\n]{0,24}(我可以|我也可以|告诉我|跟我说)|需要我(帮|再)`), "这是 AI 在跟人说话，拿掉", ""},
	{"stack", RuleStack, 1, "的", regexp.MustCompile(`(一|这|那)(个|种|套|款|场|份|项|段)[\p{Han}]{14,}的[\p{Han}]{2,}`), "形容词太长，拆成两句讲", "一个名词前面挂一长串形容"},
	{"range", RuleHollow, 1, "从", regexp.MustCompile(`从[^，。！？\n]{1,10}到[^，。！？\n]{1,10}[，、]\s*(再)?从[^，。！？\n]{1,10}到`), "大范围是空的，讲你实际碰到的那一两件", "“从 A 到 B，从 C 到 D”这种大范围"},
	{"pilefour", RulePile, 2, "、；", regexp.MustCompile(`[^，。！？；\n、]{1,16}(、[^，。！？；\n、]{1,16}){3,}|[^。！？\n]*；[^。！？\n]*；[^。！？\n]*`), "只留最有感的一两个，其他拿掉或分开讲；真的要列齐的资料就留着", "一句话用顿号或分号排一大串"},
}

var zhHansHollow = strings.Fields(`赋能 闭环 抓手 底层逻辑 全方位 无缝衔接 极致 颠覆 重塑 深度融合 举足轻重 不可或缺 至关重要 瞬息万变 深入探讨 蓬勃发展 错综复杂 里程碑
	值得一提的是 值得注意的是 总而言之 综上所述 不可否认 显而易见 毋庸置疑 不难发现 由此可见`)

var zhHansBuddy = strings.Fields(`老实说 说实话 说真的 说白了 讲白了 说穿了 坦白说 坦白讲 讲真 不瞒你说 不夸张 真心话 你没看错 懂的都懂 先别急 听我说 我必须说 没在开玩笑`)

// 台灣用語 → 大陸的講法。大陸也用、或意思不同的（便當、資訊、影片、履歷、腳踏車…）不收。
var zhHansTaiwan = map[string]string{
	"网路": "网络", "滑鼠": "鼠标", "随身碟": "U盘", "荧幕": "屏幕", "萤幕": "屏幕", "软体": "软件", "硬体": "硬件", "记忆体": "内存",
	"部落格": "博客", "硬碟": "硬盘", "伺服器": "服务器", "资料夹": "文件夹", "资料库": "数据库", "程式码": "代码", "列印": "打印",
	"印表机": "打印机", "讯息": "消息", "简讯": "短信", "笔电": "笔记本电脑", "智慧型手机": "智能手机", "捷运": "地铁", "计程车": "出租车",
	"优格": "酸奶", "优酪乳": "酸奶", "鲔鱼": "金枪鱼", "酪梨": "牛油果", "行动电源": "充电宝", "OK绷": "创可贴", "塑胶袋": "塑料袋",
	// 「国中」只認這幾種講法，「中国中部」不會中
	"读国中": "读初中", "上国中": "上初中", "念国中": "念初中", "国中同学": "初中同学", "国中老师": "初中老师", "国中毕业": "初中毕业",
}

// 這些裡面剛好含著上面的詞，查用語之前先蓋掉。
var zhHansExcuse = regexp.MustCompile(`网路[由径线程途]|软体(动物|家具|沙发|床)|(柔|松)软体|[坚僵生强]硬体|记忆(体验|体会|体现|体系)|[快便敏迅]捷运|优格外|并列印|笔电[话池器视源]`)

// 只有繁體才有的字。后、里、台、只、面、干、发這類簡體文章也會出現的不列，著、乾、藉這些簡體也用的也不列。
const zhHansTraditional = "這們說時對發過還進經現問關開樣實點讓給聽邊請認該謝應變書愛網頁線級遠長見錢東車馬鳥魚門風飯飛單電話語讀寫間題業務產動員塊鐘際場麼嗎個來會國學體當與為從後兩熱買難歡樂覺歲幾種無氣師頭壞區簡單灣臺裡麵麽兒歷舊萬號聲內"

var zhHansSwaps = [][]string{
	{"提升", "提高", "增强", "增进", "强化", "加强"},
	{"使用", "运用", "利用", "采用", "应用"},
	{"协助", "帮助", "辅助", "支持", "助力"},
	{"重要", "关键", "核心", "重大", "必要"},
	{"快速", "迅速", "高效", "即时", "飞快"},
	{"制作", "打造", "建立", "构建", "搭建", "创建"},
	{"简单", "简洁", "直观", "轻松", "便利"},
	{"展现", "呈现", "显示", "体现", "彰显"},
	{"方便", "便捷", "省时", "省力", "省事"},
}

var zhHansGlue = regexp.MustCompile(`^(这(也|就|正)?(解释|说明|意味|代表|告诉)|从这个角度|也正因|正因(如此|为)|换句话说|不仅如此|除此之外|更重要的是|与此同时|同时|此外|接下来|然而|因此|当然|而这|另一方面|首先|其次|再者|最后)`)

var zhHansGlueWords = strings.Fields("这也说明 从这个角度 也正因 换句话说 不仅如此 除此之外 更重要的是 与此同时 同时 此外 接下来 然而 因此 当然 另一方面 首先 其次 再者 最后")

var (
	zhHansHead    = regexp.MustCompile(`^\s*(#{1,6}\s+\S|\*\*[^*\n]{1,30}\*\*\s*$|【[^】\n]{1,24}】\s*$|[一二三四五六七八九十]{1,3}、[^，。！？\n]{1,20}$)`)
	zhHansRestate = regexp.MustCompile(`^(关于|说到|谈到|提到|讲到|聊到|至于)`)
	zhHansShield  = regexp.MustCompile("`[^`\n]+`|https?://[^\\s，。！？、）」”]+|\\]\\([^)\\s]+\\)|“[^“”\n]*”|‘[^‘’\n]*’|「[^「」\n]*」|『[^『』\n]*』|［某[^［］]*］")
	zhHansStop    = regexp.MustCompile(`[。！？!?…]+[”’」』）)]*`)
	zhHansQuoted  = regexp.MustCompile(`“[^“”\n]+”|[一二两三四五六七八九十百千万半]+(个月|个小时|小时|分钟|公里|公斤|个人|[次天年月周点分块元岁人杯件成倍号楼])`)
	// 結尾問讀者：大陸寫作者本來就常問一句，只抓「你怎么看」這種套話。
	zhHansAskRE = regexp.MustCompile(`(你们?怎么看|怎么看呢|你们?觉得呢|你们?呢)[？?]\s*$`)
)

func zhHansSplit(a string, size int, b string) (split, sure bool) {
	split = strings.Contains(a, "不是") && size <= 18 && !strings.ContainsAny(a, "？?") &&
		(strings.HasPrefix(b, "是") || strings.HasPrefix(b, "而是") || strings.HasPrefix(b, "它是") || strings.HasPrefix(b, "这是"))
	return split, strings.HasPrefix(b, "而是")
}

// 接在中文後面的半形標點 → 全形。
var zhHansFull = map[rune]string{',': "，", ';': "；", ':': "：", '!': "！", '?': "？"}

var zhHansQuotes = map[rune]string{'「': "“", '」': "”", '『': "‘", '』': "’"}

// zhHansFix 把中文裡的半形標點、直角引號換成大陸的打法，省略號補成 ……。hid 裡被蓋住的就是不該動的。
func zhHansFix(s, hid string) (string, int) {
	var b strings.Builder
	n, open, skip := 0, false, 0
	var prev rune
	han := func(r rune) bool { return unicode.Is(unicode.Han, r) || strings.ContainsRune("」』）】”’", r) }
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
		to := zhHansQuotes[r]
		switch {
		case to != "":
		case r == '…' && han(prev) && next != '…':
			to = "……"
		case r == '.' && han(prev) && strings.HasPrefix(s[i:], "...") && !strings.HasPrefix(s[i:], "....") && hid[i:i+3] == "...":
			to, skip = "……", i+3
		case zhHansFull[r] != "" && han(prev) && next != '[' && next != '/':
			to = zhHansFull[r]
		case r == '.' && han(prev) && (end || next == '\n' || next == ' ' || han(next)):
			to = "。"
		case r == '"' && (open || han(next)):
			to = map[bool]string{false: "“", true: "”"}[open]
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
		prev, _ = utf8.DecodeLastRuneInString(to)             // 後面緊接的標點看的是換好的字
		if next == ' ' && (zhHansFull[r] != "" || r == '.') { // 全形後面不用再空一格
			skip = i + size + 1
		}
	}
	return b.String(), n
}

func newZhHans() *Pack {
	p := &Pack{
		ID:        ZhHans,
		LaughTail: "哈wWhH",
		SoloHa:    true,
		Closed:    zhHansClosed,
		EndWords:  "啦欸诶喔哦噢耶吧齁吗呢啊阿呀捏馁嘛啰咧哩呗哒咯哈",
		LaughRun:  regexp.MustCompile(`哈{2,}`),
		NotLaugh:  regexp.MustCompile(`哈[啰喽欠利]`),
		Laugh:     "哈哈",
		Asks:      zhHansAsks,
		Compare:   zhHansCompare,

		PhraseHead:  "的了吗呢吧啊",
		PhraseTails: []string{"我", "你", "他", "她"},

		Candidates: zhHansCandidates,
		Particles:  "啦欸诶喔哦噢耶吧齁吗呢啊阿呀捏馁嘛啰咧哩呗哒咯哟哇呦",
		CutHead:    "的了吗呢吧啊我你他她是在",
		CutTail:    "的我你他她是在",
		PlainPunct: "。，,.?？!！、「」『』《》（）()［］【】[]\"'“”‘’-_/:@#",

		Links:       strings.Fields("然后 就是 所以 反正 其实 而且 结果 因为 不过 但是 可是 还有 后来 基本上 总之 如果 应该 好像 感觉 真的 挺 蛮 超 欸 啊"),
		Kinds:       zhHansKinds,
		DefaultKind: KindExplain,
		Link:        regexp.MustCompile(`因为|所以|但|可是|然后|结果|后来|如果|而且|不过|就是|其实|反正|还有|的话|一开始|本来|之后`),
		AsideAsk:    "?？吗",
		Situations:  zhHansSituations,
		// 「宝子」「亲」是對誰都講的，不算
		Pet:      regexp.MustCompile(`宝贝|宝宝|亲爱的|老公|老婆|媳妇|(?i:\b(baby|babe|honey|darling)\b)`),
		PetFirst: "宝亲老媳bBhHdD",
		Detail:   regexp.MustCompile(`\d|[一二两三四五六七八九十半几][个次天年月周点分块元岁人杯件小]|昨天|前天|今天|上次|上周|上个月|去年|那天|后来|结果|本来|突然|早上|晚上|下午|凌晨|烦|气|累|爽|尴尬|傻眼|后悔|超|卡住|失败|弄错|忘记|发现`),

		Prompt: Prompt{
			Speaking: "中國大陸人平常講話",
			Name:     "簡體中文",
			Skill:    "用簡體中文；上面列的章節標題照原字寫，不要轉成簡體",
			Write:    "用簡體中文寫。引用的原話、專有名詞、［某人］這類代號和章節標題照原樣，不要因為這句改寫。",
			Quotes:   "“” 和「」",
			Ask: map[string][]string{
				"":       {"最烦或最好笑的是哪一段？", "有没有记得的数字、时间或糗事？", "你自己最想讲的是哪一点？"},
				"readme": {"当初为什么想做这个？", "它现在还做不到什么？", "装起来或用起来要先准备什么？"},
			},
		},

		Slop: Slop{
			Probes:      zhHansProbes,
			Hollow:      zhHansHollow,
			HollowHint:  func(w string) string { return "“" + w + "”是空话，换成实际的事，或直接拿掉" },
			Buddy:       zhHansBuddy,
			BuddyWeight: 1,
			BuddyHint:   func(w string) string { return "他不会讲“" + w + "”，拿掉，后面那句直接讲" },
			NeverBuddy:  func(ws []string) string { return "拿来装熟的“" + strings.Join(ws, "”“") + "”" },

			Regional:     zhHansTaiwan,
			RegionalRule: RuleTaiwan,
			RegionalHint: func(w string) string { return "“" + w + "”大陆会说“" + zhHansTaiwan[w] + "”" },
			Excuse:       zhHansExcuse,
			Foreign:      zhHansTraditional,
			ForeignRule:  RuleTraditional,
			ForeignHint:  func(r rune) string { return "有繁体字“" + string(r) + "”，改成简体" },

			SwapGroups: zhHansSwaps,
			SwapHint: func(first, now string) string {
				return "前面用了“" + first + "”，这里又换成“" + now + "”。同一件事用同一个词就好"
			},

			Glue:      zhHansGlue,
			GlueWords: zhHansGlueWords,
			Head:      zhHansHead,
			Shield:    zhHansShield,
			Stop:      zhHansStop,
			Quoted:    zhHansQuoted,

			SplitContrast: zhHansSplit,
			AsksReader:    zhHansAskRE.MatchString,
			Restate:       zhHansRestate,
			ListMark:      "、",
			DashFree:      1, // ——是大陸的正常標點，有一句用到不算
			Fix:           zhHansFix,
			MarksRule:     RuleMarksCN,

			Hints: Hints{
				Contrast:  zhHansContrast,
				Emoji:     "不要一条配一个 emoji，用一般的句子讲",
				List:      "不要分条列，改成一般的句子讲出来",
				Bold:      "拿掉粗体的星号",
				Flat:      "这几句长度都差不多。把两句并起来，或让其中一句很短，意思不要变",
				Glue:      "拿掉开头的接话，直接讲下一件事",
				Marks:     "中文用全角标点和“”，省略号是……",
				Dash:      "拿掉破折号，用逗号或拆成两句",
				AskReader: "不要用问读者的问句收尾，讲完就停",
				Restate:   "不要先复述题目，直接从事情讲起",
				Heads: func(allow int) string {
					return fmt.Sprintf("小标题太多，这篇最多留 %d 个。拿掉之后上下段要接得起来", allow)
				},
			},
		},
	}
	p.Features = zhHansFeatures(p)
	p.Slop.finish()
	return p
}
