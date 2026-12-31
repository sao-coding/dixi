package chat

import (
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

func res(ss ...string) []*regexp.Regexp {
	out := make([]*regexp.Regexp, len(ss))
	for i, s := range ss {
		out[i] = regexp.MustCompile(s)
	}
	return out
}

func anyMatch(rs []*regexp.Regexp, s string) bool {
	for _, r := range rs {
		if r.MatchString(s) {
			return true
		}
	}
	return false
}

// systemRE 是 Messenger／IG 自己寫進對話裡的字，不是人講的話。匯入時用，會影響去重，要加新的請加在 notices。
var systemRE = res(
	`(?i)^Liked a message$`, `(?i)^Reacted .{1,12} to your message\s*$`, `(?i)^(Audio|Video) call (ended|started)`,
	`(?i)^You (missed|started|called|sent|named|set|changed|unsent)\b.*`,
	`(?i) (sent|shared|missed|started|changed|set|named|added|left|joined)\b.*(attachment|call|group|nickname|theme|video chat|a (photo|video|story|reel|post))`,
	`傳送了\s*\d*\s*(個|份|則|張|部)?\s*(附件|相片|照片|影片|貼圖|連結|位置|語音)`, `^(視訊|語音)?通話已結束`, `錯過了?一?通?.*(來電|通話|視訊)`, `未接來電`, `撥打了?電話給`,
	`加入了?(語音|視訊)?(通話|群組|視訊聊天)`, `離開了?群組`, `^現在起，你們可以互相傳送訊息`, `^你和.*成為(朋友|Messenger 聯絡人)`, `互相揮手|向你揮手|向.*揮了?手`, `票選活動|票選`, `玩.*得了\s*\d+`,
	`(將|把).*(暱稱|主題|群組名稱|群組相片|表情符號|快速心情)`, `(設定|更改|變更|清除|移除)了?.*(暱稱|主題|群組|表情符號|快速心情)`, `貼文的.*留言傳送了私密回覆`,
	`對(你的)?訊息(傳達了|按了|說讚|表示)`, `(對|說).*訊息.*(讚|心情)`, `回應了?你的(訊息|限時動態)`, `收回了?(一則)?訊息`, `端對端加密`, `限時動態中?(提及|標註)`, `開始了?(視訊|語音)`, `已開始分享|停止分享.*位置`,
)

func isSystem(s string) bool { return anyMatch(systemRE, strings.TrimSpace(s)) }

var piiRE = res(
	`(?i)https?:|www\.|\.(com|tw|cn|net|org|io|me)\b`, `\S+@\S+`, `@[\w.]{2,}`, `\d[\d\s-]{3,}\d|\d{4,}`, `[０-９]{4,}`,
	`(路|街|巷|弄)\s*\d+|\d+\s*(號|樓|巷|弄|号|楼|栋|单元)`, `\p{Han}{2,}(路|街)(上|口|段)`,
)

// 隱私的規則不分語言：繁體、簡體一律都擋，不看你平常用哪一種。加一個詞時，另一種寫法也要加，兩岸講法不同的也是。

// SensitiveFirst 是 SensitiveRE 每一種寫法開頭的字。一個都沒有就不用跑那一長串。
const SensitiveFirst = "密驗身護帳匯轉銀信提欠借薪醫診看確憂焦吃藥自想懷月墮過喪告離出劈分警法吸大做上打約保裸性胸奶屌雞屁高色Aa住地sSſnNpP" +
	"验护账帐汇转银取工医诊确忧抑药怀堕流丧葬离约避安鸡"

var SensitiveRE = regexp.MustCompile(`(?i)密碼|驗證碼|身分證|身份證|護照|帳號|帳戶|匯款|轉帳|銀行|信用卡|提款|欠.{0,4}錢|借.{0,4}錢|薪水|醫院|診所|看醫生|確診|憂鬱|焦慮症|吃藥|藥物|自殺|自殘|想死|懷孕|月經|驗孕|墮胎|過世|喪禮|告別式|離婚|出軌|劈腿|分手|警察|法院|吸毒|大麻|做愛|上床|打炮|約炮|保險套|裸|性(交|愛|慾|騷|爱|欲|骚)|胸部|奶子|屌|雞雞|屁股|高潮|自慰|色情|A片|sex|nude|password|住址|地址` +
	`|密码|验证码|身份证|护照|账号|帐号|账户|帐户|汇款|转账|转帐|银行|取款|欠.{0,4}钱|借.{0,4}钱|工资|医院|诊所|看医生|确诊|忧郁|抑郁|焦虑症|吃药|药物|自杀|自残|怀孕|月经|验孕|堕胎|流产|丧礼|葬礼|告别式|离婚|出轨|做爱|约炮|保险套|避孕套|安全套|鸡鸡`)

// Names 是所有出現過的人名、暱稱和它們的簡稱。
type Names struct {
	Set   map[string]bool
	lens  []int
	first map[rune]bool // 名字開頭的字，不是這些字的位置不用查
}

func NewNames() *Names { return &Names{Set: map[string]bool{}, first: map[rune]bool{}} }

var (
	commonWords = func() map[string]bool {
		m := map[string]bool{}
		for _, w := range strings.Fields("可以 不要 沒有 什麼 怎麼 今天 明天 知道 真的 喜歡 哈哈 自己 現在 我們 你們 他們 這樣 那個 這個 使用者 " +
			"你好 早安 晚安 午安 謝謝 感謝 抱歉 對不起 不好意思 沒關係 沒問題 沒事 沒錯 好的 好喔 好呀 是喔 對啊 對呀 不是 不會 不能 不想 不知道 " +
			"怎麼辦 為什麼 哪裡 哪邊 時候 時間 地方 東西 事情 問題 辦法 意思 大家 有人 一起 只有 就是 還是 已經 正在 剛剛 馬上 立刻 終於 突然 " +
			"原來 果然 難怪 幸好 還好 應該 可能 大概 也許 或者 所以 因為 但是 不過 雖然 然後 接著 如果 其實 好像 感覺 覺得 認為 希望 " +
			"記得 忘記 忘了 算了 休息 睡覺 起床 吃飯 喝水 上班 下班 上課 下課 回家 出門 加油 辛苦 恭喜 歡迎 拜託 隨便 都可以 差不多 " +
			"笑死 哈哈哈 無聊 好累 好餓 好熱 好冷 好煩 好笑 好看 好吃 好聽 好玩 厲害 可愛 漂亮 開心 快樂 難過 生氣 緊張 害怕 小心 注意 " +
			"朋友 同學 同事 老師 老闆 家人 爸爸 媽媽 哥哥 姊姊 弟弟 妹妹 遊戲 聊天 音樂 電影 照片 影片 貼圖 電話 訊息 群組 頻道 伺服器 台北 台灣 " +
			// 簡體寫法，跟上面對應
			"没有 什么 怎么 喜欢 现在 我们 你们 他们 这样 那个 这个 用户 " +
			"谢谢 感谢 对不起 没关系 没问题 没事 没错 对啊 对呀 不会 怎么办 为什么 哪里 哪边 时候 时间 东西 事情 问题 办法 " +
			"已经 刚刚 马上 终于 原来 难怪 还好 应该 或者 因为 虽然 然后 接着 感觉 觉得 认为 记得 忘记 算了 睡觉 吃饭 回家 出门 " +
			"欢迎 拜托 随便 无聊 好饿 好热 好烦 好听 厉害 可爱 开心 快乐 难过 生气 紧张 " +
			"同学 老师 老板 爸爸 妈妈 游戏 音乐 电影 贴图 电话 消息 群组 频道 服务器 台湾 " +
			"user users facebook instagram messenger discord line telegram the and you for not are all everyone here") {
			m[w] = true
		}
		return m
	}()
	HanRE   = regexp.MustCompile(`\p{Han}+`)
	LatinRE = regexp.MustCompile(`[A-Za-z][A-Za-z'-]{2,}`)
)

func (n *Names) put(s string) {
	s = strings.ToLower(s)
	if len([]rune(s)) >= 2 && !commonWords[s] && !n.Set[s] {
		n.Set[s] = true
		r, _ := utf8.DecodeRuneInString(s)
		n.first[r] = true
		if l := len([]rune(s)); !slices.Contains(n.lens, l) {
			n.lens = append(n.lens, l)
			slices.Sort(n.lens)
		}
	}
}

func (n *Names) clone() *Names {
	out := NewNames()
	if n == nil {
		return out
	}
	for k := range n.Set {
		out.Set[k] = true
	}
	for r := range n.first {
		out.first[r] = true
	}
	out.lens = slices.Clone(n.lens)
	return out
}

func (n *Names) Add(s string) {
	s = strings.TrimSpace(norm.NFC.String(s))
	if s == "" || n.Set[strings.ToLower(s)] {
		return
	}
	n.put(s)
	for _, h := range HanRE.FindAllString(s, -1) {
		if r := []rune(h); len(r) >= 2 && len(r) <= 4 {
			n.put(h)
			if len(r) >= 3 {
				n.put(string(r[len(r)-2:]))
			}
		}
	}
	for _, w := range LatinRE.FindAllString(s, -1) {
		n.put(w)
	}
}

// AddNick 加入暱稱、帳號或被標註過的名字，用於過濾詞表。
// 不切最後兩個字，避免把「我想睡覺」這類暱稱切成「睡覺」誤擋常見詞。
func (n *Names) AddNick(s string) {
	s = strings.TrimSpace(norm.NFC.String(s))
	if s == "" || n.Set[strings.ToLower(s)] {
		return
	}
	if nick, user := splitDiscordLabel(s); user != "" {
		n.AddNick(nick)
		n.AddNick(user)
		return
	}
	n.put(s)
	for _, h := range HanRE.FindAllString(s, -1) {
		if r := []rune(h); len(r) >= 2 && len(r) <= 4 {
			n.put(h)
		}
	}
	for _, w := range LatinRE.FindAllString(s, -1) {
		n.put(w)
	}
}

func isWord(r rune) bool { return r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)) }

// In 回報 s 裡有沒有任何名字。英文名要整個字符合，中文名出現就算。
func (n *Names) In(s string) bool {
	s = strings.ToLower(s)
	var prev rune
	for i, r := range s {
		if n.first[r] {
			end, count := i, 0
			for _, l := range n.lens { // lens 由短到長
				for count < l && end < len(s) {
					_, size := utf8.DecodeRuneInString(s[end:])
					end, count = end+size, count+1
				}
				if count < l {
					break
				}
				if !n.Set[s[i:end]] || isWord(r) && i > 0 && isWord(prev) {
					continue
				}
				last, _ := utf8.DecodeLastRuneInString(s[:end])
				if next, _ := utf8.DecodeRuneInString(s[end:]); isWord(last) && end < len(s) && isWord(next) {
					continue
				}
				return true
			}
		}
		prev = r
	}
	return false
}

// Contact 回報 s 裡有沒有聯絡方式（網址、email、@帳號、長數字、門牌）。
func Contact(s string) bool {
	// 上面那幾條都一定要有這些字才可能符合，大部分的訊息就不用跑正規表示式
	maybe := strings.ContainsFunc(s, func(r rune) bool {
		return r >= '0' && r <= '9' || r == '@' || r == ':' || r == '.' || r >= '０' && r <= '９' || r == '路' || r == '街'
	})
	return maybe && anyMatch(piiRE, s)
}

func (n *Names) Private(s string) bool {
	return Contact(s) || strings.ContainsAny(s, SensitiveFirst) && SensitiveRE.MatchString(s) || n.In(s)
}

// Mask 把使用者指定的字換成代號，長的先換。
type Mask struct{ Word, Label string }

func ApplyMasks(s string, ms []Mask) string {
	ms = append([]Mask(nil), ms...)
	sort.SliceStable(ms, func(a, b int) bool { return len(ms[a].Word) > len(ms[b].Word) })
	for _, m := range ms {
		if m.Word != "" {
			s = strings.ReplaceAll(s, m.Word, m.Label)
		}
	}
	return s
}

// codeRE 是遮字換上的代號。量字數、用字時不算。
var codeRE = regexp.MustCompile(`［某[^［］]*］`)

func NoCodes(s string) string { return codeRE.ReplaceAllString(s, "") }

var suspectRE = regexp.MustCompile(`[A-Za-z][A-Za-z0-9_.'-]{2,}|[阿小老]\p{Han}|[^\P{Han}的個个位是在有跟和問问找被我你他她它這这那哪大小當当叫去到][學学]?(?:學長|學姊|學姐|老師|教授|学长|学姐|老师)|[^\P{Han}的個个位是在有跟和去到我你他她這这那哪]{2,3}(?:大學|高中|國中|國小|公司|車站|夜市|百貨|大学|初中|小学|车站|百货)`)

var notSuspect = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields("小時 小心 小孩 小朋 小聲 小弟 小妹 小姐 小狗 小貓 小事 小的 小吃 小說 小組 小白 小偷 老是 老師 老闆 老實 老人 老爸 老媽 老婆 老公 老哥 老姐 老姊 老弟 老妹 老了 老天 阿姨 阿嬤 阿公 阿伯 阿北 阿罵 " +
		"小时 小声 小说 小组 小猫 老师 老板 老实 老妈 haha hahaha xdd xddd xdddd okok yes yeah yee the and you for not are this that what how why but just good nice sorry thanks thank app line lol wtf omg bro") {
		m[w] = true
	}
	return m
}()

// Suspects 找出規則抓不準、但可能是名字或單位的字，依出現次數排序。
func Suspects(texts []string) []string {
	n := map[string]int{}
	for _, t := range texts {
		for _, w := range suspectRE.FindAllString(t, -1) {
			if !notSuspect[strings.ToLower(w)] {
				n[w]++
			}
		}
	}
	out := make([]string, 0, len(n))
	for w := range n {
		out = append(out, w)
	}
	sort.Slice(out, func(a, b int) bool {
		if n[out[a]] != n[out[b]] {
			return n[out[a]] > n[out[b]]
		}
		return out[a] < out[b]
	})
	return out
}
