package lang

import "strings"

// 程式拿來比對和存檔的固定代號。中文只拿來顯示和寫進提示，改中文名稱不影響比對和舊資料。
// 同一個概念每一包用同一個代號。

// 打字習慣、笑法、比對項目
const (
	Period     = "punct.period"
	Comma      = "punct.comma"
	Question   = "punct.question"
	Exclaim    = "punct.exclaim"
	Tilde      = "punct.tilde"
	Dots       = "punct.ellipsis"
	Spaces     = "punct.space"
	Haha       = "laugh.haha"
	Haha3      = "laugh.haha3"
	HahaLong   = "laugh.haha-long"
	Xiaosi     = "laugh.xiaosi"
	LaughXD    = "laugh.xd"
	LaughWWW   = "laugh.www"
	LaughHHH   = "laugh.hhh"
	Emoji      = "emoji"
	Zhuyin     = "zhuyin"
	MixLatin   = "mix-latin"
	Particles  = "end.particles" // 比對用：句尾是任一個語助詞
	EndPrefix  = "end:"          // 後面接那個字，例如 end:啦
	FaceQQ     = "face.qq"
	FaceTT     = "face.tt"
	FaceCaret  = "face.caret"
	FaceAngle  = "face.angle"
	FaceEquals = "face.equals"
	FaceOrz    = "face.orz"
	FaceSmile  = "face.smile"
	FaceOwo    = "face.owo"
)

// 一則多長、一次幾則、用字（差距和趨勢用）
const (
	Len        = "len"
	Burst      = "burst"
	WordPhrase = "word.phrase"
	WordOpener = "word.opener"
	WordAI     = "word.ai"
)

// 聊天情境
const (
	SitBye      = "sit.bye"
	SitRefuse   = "sit.refuse"
	SitComfort  = "sit.comfort"
	SitGoodNews = "sit.good-news"
	SitPlan     = "sit.plan"
	SitThanks   = "sit.thanks"
	SitGreet    = "sit.greet"
	SitJoke     = "sit.joke"
	SitAsked    = "sit.asked"
	SitChat     = "sit.chat" // 都對不上的
)

// 講一件事的種類
const (
	KindVent      = "kind.vent"
	KindRecommend = "kind.recommend"
	KindExplain   = "kind.explain"
	KindEvent     = "kind.event"
)

// AI 味的代號。畫面和改稿都拿它認是哪一條。
const (
	RuleContrast = "rule.contrast"
	RuleFlat     = "rule.flat"
	RuleHeads    = "rule.heads"
	RuleList     = "rule.list"
	RuleEmoji    = "rule.emoji-list"
	RuleBold     = "rule.bold"
	RuleDash     = "rule.dash"
	RuleReveal   = "rule.reveal"
	RulePile     = "rule.pile"
	RuleChina    = "rule.china"
	RuleMarks    = "rule.marks-tw"
	RuleOpen     = "rule.open"
	RuleClose    = "rule.close"
	RuleBuddy    = "rule.buddy"
	RuleBot      = "rule.bot"
	RuleGlue     = "rule.glue"
	RuleSwap     = "rule.swap"
	RuleStack    = "rule.stack"
	RuleHollow   = "rule.hollow"

	// 簡中那一包自己的
	RuleTaiwan      = "rule.taiwan"
	RuleTraditional = "rule.traditional"
	RuleMarksCN     = "rule.marks-cn"
)

var names = map[string]string{
	Len: "一則幾個字", Burst: "一次回幾則", WordPhrase: "口頭禪", WordOpener: "回話開頭", WordAI: "AI 腔",

	SitBye: "聊天收尾", SitRefuse: "拒絕", SitComfort: "安慰或抱怨", SitGoodNews: "好消息", SitPlan: "約時間",
	SitThanks: "道謝或道歉", SitGreet: "打招呼", SitJoke: "開玩笑", SitAsked: "被問問題", SitChat: "一般閒聊",

	KindVent: "抱怨", KindRecommend: "推薦", KindExplain: "解釋", KindEvent: "講發生的事",

	RuleContrast: "「不是 A，而是 B」", RuleFlat: "每句差不多長", RuleHeads: "小標題太多", RuleList: "條列太多",
	RuleEmoji: "每一條都放 emoji", RuleBold: "粗體太多", RuleDash: "破折號", RuleReveal: "先預告再冒號",
	RulePile: "一口氣列一大串", RuleChina: "中國用語", RuleMarks: "標點不是台灣的打法", RuleOpen: "開頭像範本",
	RuleClose: "結尾像範本", RuleBuddy: "裝熟、假坦白", RuleBot: "AI 的客套話", RuleGlue: "每段都接得太順",
	RuleSwap: "同一件事一直換詞講", RuleStack: "形容詞疊太長", RuleHollow: "空話和路標詞",
	RuleTaiwan: "台灣用語", RuleTraditional: "混進繁體字", RuleMarksCN: "標點不是大陸的打法",
}

// Name 是情境、講事情的種類、AI 味、差距代號的中文名稱。查不到就原樣回傳（舊資料存的就是中文）。
// 打字習慣的名稱在各包的 Feature.Name、Mark.Name。
func Name(id string) string {
	if n, ok := names[id]; ok {
		return n
	}
	return id
}

// MarkName 是笑法、顏文字代號的寫法。查不到就原樣回傳。
func (p *Pack) MarkName(id string) string {
	for _, m := range p.Closed {
		if m.ID == id {
			return m.Name
		}
	}
	return id
}

// ---------- 舊資料 ----------

// oldIDs 是換成代號之前，存檔裡用中文名稱認的打字習慣。
// 這是歷史紀錄，不可以從現在的語言包推出來，也不要跟著名稱改。
var oldIDs = func() map[string]string {
	m := map[string]string{
		"句號": Period, "逗號": Comma, "問號": Question, "驚嘆號": Exclaim, "波浪號": Tilde, "刪節號": Dots, "空白斷句": Spaces,
		"哈哈": Haha, "哈哈哈": Haha3, "一長串哈": HahaLong, "笑死": Xiaosi, "XD": LaughXD, "www": LaughWWW, "hhh": LaughHHH,
		"emoji": Emoji, "注音文": Zhuyin, "夾英文": MixLatin, "句尾有啦、欸、喔這類": Particles,
		"QQ": FaceQQ, "T_T": FaceTT, "^^": FaceCaret, ">_<": FaceAngle, "==": FaceEquals, "Orz": FaceOrz, ":)": FaceSmile, "owo": FaceOwo,
		"一則幾個字": Len,
		// 非文字訊息
		"貼圖": "pic.sticker", "照片": "pic.photo", "影片": "pic.video", "GIF": "pic.gif", "語音": "pic.audio",
		"連結／貼文": "pic.link", "檔案": "pic.file", "通話": "pic.call", "其他": "pic.other",
	}
	for _, c := range "啦欸誒喔哦噢耶吧齁嗎呢啊阿呀捏餒嘛囉咧哩了的呗哒咯哈" {
		m["句尾「"+string(c)+"」"] = EndPrefix + string(c)
	}
	return m
}()

// OldID 是舊的中文名稱對到的代號，不認得回空的。
func OldID(name string) string { return oldIDs[strings.TrimSpace(name)] }

// HabitKey 把舊的習慣鍵「k:中文名」換成「k:代號」。其他的（含不認得的、已經換過的）原樣回傳。
func HabitKey(key string) string {
	if name, ok := strings.CutPrefix(key, "k:"); ok {
		if id := oldIDs[name]; id != "" {
			return "k:" + id
		}
	}
	return key
}
