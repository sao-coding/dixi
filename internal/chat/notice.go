package chat

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// 為什麼不算，會直接給使用者看，也拿來記使用者說哪一種要算。
const (
	saved = "共同珍藏的通知"
	story = "分享限時動態的通知"
	quiet = "勿擾模式的提示"
	other = "其他系統提示"
	shop  = "商家的自動回覆"
	game  = "遊戲的通知"
	group = "群組變動的通知"
	call  = "通話的通知"
	alarm = "提醒的通知"
)

// IG 和 Messenger 寫進對話裡的句子，匯入時沒認出來的都放這裡，不要加進 systemRE：
// 資料庫用匯入時的 Kind 去重，改了 systemRE，同一份檔案再匯入就會重複。
// has 先比，大部分的訊息就不用跑正規表示式。
// 一定要整句比對，寧可漏掉也不要誤刪真人的話。You 是做這件事的人，見 noticeOf。
type notice struct {
	has string
	why string
	re  *regexp.Regexp
}

var notices = []notice{
	{"珍藏分類：", saved, regexp.MustCompile(`^.{0,60}(已新增內容到|建立了)珍藏分類：.+$`)}, // 共同珍藏，新版改叫精選集
	{"精選集", saved, regexp.MustCompile(`^.{0,60}(已新增內容到精選集：.+|建立了「.+」精選集)$`)},
	{"則限時動態。", story, regexp.MustCompile(`^.{0,60}分享了 \d+ 則限時動態。$`)},
	{"quiet mode", quiet, regexp.MustCompile(`^.{1,60} wasn['’]t notified about this message because they['’]re in quiet mode\.$`)},
	{"created the group.", other, regexp.MustCompile(`^(You|A contact) created the group\.$`)},
	{"took a screenshot.", other, regexp.MustCompile(`^You took a screenshot\.$`)},
	{"in the poll.", other, regexp.MustCompile(`^You voted for .+ in the poll\.$`)},
	{"You can now message", other, regexp.MustCompile(`^You can now message and call each other and see info like `)},
	{"receive your message", other, regexp.MustCompile(`^This account can['’]t receive your message because they don['’]t `)},
	{" liked a message", other, regexp.MustCompile(`^[\w.]*[\d_.][\w.]* liked a message$`)}, // 句首是帳號
	{"in the poll.", other, regexp.MustCompile(`^[\w.]*[\d_.][\w.]* voted for .+ in the poll\.$`)},
	{"created a poll: ", other, regexp.MustCompile(`^[\w.]*[\d_.][\w.]* created a poll: .+$`)},

	{"玩了遊戲，換你了！", game, regexp.MustCompile(`^You ?剛剛玩了遊戲，換你了！$`)},
	{"現在輪到 ", game, regexp.MustCompile(`^You ?((還剩|剩下) \d+ 球。|失誤！|未能讓(任何| \d+ 號)球入袋！|(打了?|讓) \d+ 球入袋。)現在輪到 .{1,60}。$`)},
	{" 可打自由球。", game, regexp.MustCompile(`^You ?(犯規！|剩下 \d+ 球，接著卻犯規了?！|(打了?|讓) \d+ 球入袋，(接著|後來)卻犯規了?！).{1,60} 可打自由球。$`)},
	{" 會想重比嗎？", game, regexp.MustCompile(`^You ?(打敗|比輸了) .{1,60}！.{1,60} 會想重比嗎？$`)},
	{"號球比賽", game, regexp.MustCompile(`^You ?挑戰你進行一場 ?\d+ ?號球比賽$`)},
	{"來解鎖它吧!", game, regexp.MustCompile(`^You ?已有#汽車 ?\d+ ?了! 來解鎖它吧!\W{0,4}$`)},
	{"解锁了汽车", game, regexp.MustCompile(`^You ?解锁了汽车 #\d+ ?!\W{0,4}$`)},
	{"紀錄", game, regexp.MustCompile(`^You ?[在玩].{1,40}以 [\d,.]+ 分(刷新個人|破了高分)紀錄[！。]$`)},
	{"排行榜的首位！", game, regexp.MustCompile(`^You ?現在是.{1,40}排行榜的首位！$`)},
	{"進行對戰。", game, regexp.MustCompile(`^You ?邀請.{1,60}在.{1,40}進行對戰。$`)},

	{"此群組。", group, regexp.MustCompile(`^You ?(退出|建立|已?加入)了?此群組。$`)},
	{"建立了群組。", group, regexp.MustCompile(`^You ?建立了群組。$`)},
	{"移除。", group, regexp.MustCompile(`^You ?已?將[^，。！？]{1,60}從群組中?移除。$`)},
	{"從群組移除了", group, regexp.MustCompile(`^You ?從群組移除了[^，。！？]{1,60}。$`)},
	{" 位參與者。", group, regexp.MustCompile(`^.{1,60}新增了 \d+ 位參與者。$`)},
	{"將群組命名為", group, regexp.MustCompile(`^You ?將群組命名為.{1,100}。$`)},
	{"新增為群組管理員。", group, regexp.MustCompile(`^You ?已?將[^，。！？]{1,60}新增為群組管理員。$`)},
	{"成員資格審核功能，", group, regexp.MustCompile(`^You ?開啟了成員資格審核功能，.{0,4}會審[核查]群組加入申請。$`)},

	{"通話。", call, regexp.MustCompile(`^You ?已開始(進行)?通話。$`)},
	{"視訊。", call, regexp.MustCompile(`^You ?已停止(分享|觀看你的)視訊。$`)},
	{"Video chat ", call, regexp.MustCompile(`^Video chat (started|ended)$`)},

	{"你建立了提醒：", alarm, regexp.MustCompile(`^你建立了提醒：.+$`)},
	{"通話提醒時間更新為", alarm, regexp.MustCompile(`^You ?已將通話提醒時間更新為 .+。$`)},

	{"新增到 Messenger。", other, regexp.MustCompile(`^You ?已將[^，。！？]{1,60}新增到 Messenger。$`)},
	{"加入了 Messenger", other, regexp.MustCompile(`^You ?剛加入了 Messenger(。|！.*第一個傳送歡迎訊息或貼圖的人。)$`)},
	{"開啟了這個對話。", other, regexp.MustCompile(`^你(透過廣告|因為玩 .{1,60} ?)開啟了這個對話。$`)},
	{"開啟了此對話。", other, regexp.MustCompile(`^你使用 m\.me/\S+ 開啟了此對話。.*$`)},
	{"進入此對話，且", other, regexp.MustCompile(`^你透過連結進入此對話，且.+可以看見你使用該連結。.*$`)},
	{"現在可以看到對方了。", other, regexp.MustCompile(`^You ?和[^，。！？]{1,60}現在可以看到對方了。$`)},
	{"釘選了一則訊息。", other, regexp.MustCompile(`^You ?已?釘選了一則訊息。$`)},
	{"list was created.", other, regexp.MustCompile(`^Your list was created\.$`)},
}

// 簡體介面的句子。照上面繁體的句型寫的，除了「解锁了汽车」都沒有實際樣本。
// 這是平台寫的字，跟使用者自己寫哪一種字無關，所以一律都認。句子都是傳的人的名字或「你」開頭，
// 開頭不是的就不用比（讀入時每一則都會走到這裡）。
var hansNotices = []notice{
	{"珍藏分类：", saved, regexp.MustCompile(`^.{0,60}(已新增内容到|已添加内容到|建立了|创建了)珍藏分类：.+$`)},
	{"精选集", saved, regexp.MustCompile(`^.{0,60}(已(新增|添加)内容到精选集：.+|(建立|创建)了(“.+”|「.+」)精选集)$`)},
	{"限时动态。", story, regexp.MustCompile(`^.{0,60}分享了 \d+ [则条]限时动态。$`)},

	{"玩了游戏", game, regexp.MustCompile(`^You ?刚刚玩了游戏，(换|轮到)你了！$`)},
	{"现在轮到 ", game, regexp.MustCompile(`^You ?((还剩|剩下) \d+ 球。|失误！|未能让(任何| \d+ 号)球入袋！|(打了?|让) \d+ 球入袋。)现在轮到 .{1,60}。$`)},
	{" 可打自由球。", game, regexp.MustCompile(`^You ?(犯规！|剩下 \d+ 球，接着却犯规了?！|(打了?|让) \d+ 球入袋，(接着|后来)却犯规了?！).{1,60} 可打自由球。$`)},
	{" 会想重比吗？", game, regexp.MustCompile(`^You ?(打败|比输了) .{1,60}！.{1,60} 会想重比吗？$`)},
	{"号球比赛", game, regexp.MustCompile(`^You ?挑战你进行一场 ?\d+ ?号球比赛$`)},
	{"纪录", game, regexp.MustCompile(`^You ?[在玩].{1,40}以 [\d,.]+ 分(刷新个人|破了高分)纪录[！。]$`)},
	{"排行榜的首位！", game, regexp.MustCompile(`^You ?现在是.{1,40}排行榜的首位！$`)},
	{"进行对战。", game, regexp.MustCompile(`^You ?邀请.{1,60}在.{1,40}进行对战。$`)},

	{"此群组。", group, regexp.MustCompile(`^You ?(退出|建立|创建|已?加入)了?此群组。$`)},
	{"此群聊。", group, regexp.MustCompile(`^You ?(退出|建立|创建|已?加入)了?此群聊。$`)},
	{"了群组。", group, regexp.MustCompile(`^You ?(建立|创建)了群组。$`)},
	{"了群聊。", group, regexp.MustCompile(`^You ?(建立|创建)了群聊。$`)},
	{"移除。", group, regexp.MustCompile(`^You ?已?将[^，。！？]{1,60}从群(组|聊)中?移除。$`)},
	{"从群组移除了", group, regexp.MustCompile(`^You ?从群组移除了[^，。！？]{1,60}。$`)},
	{" 位参与者。", group, regexp.MustCompile(`^.{1,60}(新增|添加)了 \d+ 位参与者。$`)},
	{"命名为", group, regexp.MustCompile(`^You ?将群(组|聊)命名为.{1,100}。$`)},
	{"群组管理员。", group, regexp.MustCompile(`^You ?已?将[^，。！？]{1,60}(新增为|添加为|设为)群组管理员。$`)},
	{"审核功能，", group, regexp.MustCompile(`^You ?开启了成员(资格)?审核功能，.{0,4}会审核群组加入申请。$`)},

	{"通话。", call, regexp.MustCompile(`^You ?已开始(进行)?通话。$`)},
	{"视频。", call, regexp.MustCompile(`^You ?已停止(分享|观看你的)视频。$`)},

	{"你创建了提醒：", alarm, regexp.MustCompile(`^你创建了提醒：.+$`)},
	{"通话提醒时间更新为", alarm, regexp.MustCompile(`^You ?已将通话提醒时间更新为 .+。$`)},

	{"到 Messenger。", other, regexp.MustCompile(`^You ?已将[^，。！？]{1,60}(新增|添加)到 Messenger。$`)},
	{"加入了 Messenger", other, regexp.MustCompile(`^You ?刚加入了 Messenger(。|！.*第一个发送欢迎消息或贴图的人。)$`)},
	{"开启了这个对话。", other, regexp.MustCompile(`^你(通过广告|因为玩 .{1,60} ?)开启了这个对话。$`)},
	{"开启了此对话。", other, regexp.MustCompile(`^你使用 m\.me/\S+ 开启了此对话。.*$`)},
	{"进入此对话，且", other, regexp.MustCompile(`^你通过链接进入此对话，且.+可以看见你使用该链接。.*$`)},
	{"现在可以看到对方了。", other, regexp.MustCompile(`^You ?和[^，。！？]{1,60}现在可以看到对方了。$`)},
	{"了一条消息。", other, regexp.MustCompile(`^You ?已?(置顶|固定)了一条消息。$`)},
}

// 平台把名字遮掉時的寫法。
var hiddenRE = regexp.MustCompile(`^有?(一|\d+) ?[位个名](聯絡人| Messenger 用戶|联系人| Messenger 用户)`)

// noticeOf 說這是哪一種平台寫的句子，不是就回空字串。
// 平台寫的句子，開頭一定是傳的人自己的名字，或你自己傳的「你」，都換成 You 再比；真人不會這樣稱呼自己。
func noticeOf(m Msg) string {
	s := m.Text
	if rest, ok := strings.CutPrefix(s, m.Who); ok && m.Who != "" {
		s = "You" + rest // 「○○ created the group.」
	} else if rest, ok := strings.CutPrefix(s, "你"); ok && m.Me {
		s = "You" + rest
	} else if strings.ContainsRune(s, '位') { // 大部分的訊息沒有這個字，不用跑正規表示式
		if x := hiddenRE.FindString(s); x != "" {
			s = "You" + s[len(x):]
		}
	}
	match := func(list []notice) string {
		for _, n := range list {
			if strings.Contains(m.Text, n.has) && (n.re.MatchString(s) || s != m.Text && n.re.MatchString(m.Text)) {
				return n.why
			}
		}
		return ""
	}
	// 開頭不是「你」、傳的人名字或「N 位聯絡人」的，不用比簡體那一批
	if why := match(notices); why != "" || s == m.Text {
		return why
	}
	return match(hansNotices)
}

const (
	autoGap   = 5000 // 毫秒。對方說完這麼快就回一長段，不是現打的
	autoTimes = 3
	autoKeys  = 30 // 大約要按幾下，中文一個字算兩下
)

// 商家的客套話，通常每個對話只出現一次，沒辦法靠重複來認。
var courtesyRE = regexp.MustCompile(`(謝謝|感謝)[你您]的?(傳送訊息|來訊|私訊|來信|聯絡我們|聯繫我們)|(我們|小編|客服|專人|小幫手).{0,8}[盡儘][快速].{0,6}(回覆|回復|聯絡|聯繫)|客服時間(為|是)?[：:]|(谢谢|感谢)[你您]的?(发送消息|来信|私信|咨询|留言|联系我们)|(我们|小编|客服|专人|小助手).{0,8}尽快.{0,6}(回复|联系)|客服时间(为|是)?[：:]|(?i:thank(s| you) for (messaging|contacting) us)`)

// long 是這段字長到不可能幾秒內打完。同一個字一直按、顏文字不算。
func long(s string) bool { return wordy(s, autoKeys, 10) }

// wordy 是至少要按 least 下，而且有 kinds 種不同的字。
func wordy(s string, least, kinds int) bool {
	if len(s) < least {
		return false
	}
	keys, seen := 0, map[rune]bool{}
	for _, r := range s {
		if unicode.IsLetter(r) {
			seen[r] = true
			if keys++; r >= 0x3000 {
				keys++
			}
		}
	}
	return keys >= least && len(seen) >= kinds
}

// template 去掉自動回覆裡會換的部分：對方的名字，和單獨一行放在最前面的帳號。
func template(c *Conv, s string) string {
	for _, n := range append([]string{c.Title}, c.People...) {
		if RuneLen(n) >= 2 {
			s = strings.ReplaceAll(s, n, "")
		}
	}
	if _, rest, ok := strings.Cut(s, "\n"); ok && long(rest) {
		s = rest
	}
	return strings.TrimSpace(s)
}

// LongLine 個字以上，還一字不差地重複，就不是講話習慣。短的像「好喔」本來就會一直說。
const LongLine = 12

var NumRE = regexp.MustCompile(`\d+`)

// SameLine 一樣的兩句算同一句，只差名字、帳號或數字也算。
func SameLine(c *Conv, s string) string { return NumRE.ReplaceAllString(template(c, s), "0") }

// Quiet 把不算講話的標成 System：使用者自己加的、IG 寫的句子和自動回覆。要在 Settle 之後，存進資料庫的那一份不能先做。
// 自動回覆沒有欄位可以認，看的是同一個人一直送一樣的長字，而且幾乎都在對方說完幾秒內。
// 認出什麼都記在 lib.Muted，使用者說要算的（mute.Keep）只記不標。
func (lib *Library) Quiet(mute Mute) {
	type key struct{ who, text string }
	type count struct{ n, fast int }
	type spot struct {
		m *Msg
		k key
	}
	groups := map[string]*Muted{}
	drop := func(m *Msg, g Muted) {
		x := groups[g.ID]
		if x == nil {
			g.Kept = slices.Contains(mute.Keep, g.ID)
			x = &g
			groups[g.ID] = x
		}
		if x.N++; m.Me {
			x.Mine++
		}
		if !x.Kept {
			m.Kind = System
		}
	}
	custom := make([]Muted, len(mute.Rules))
	for i := range mute.Rules {
		custom[i] = Muted{Text: mute.Rules[i].Text, Rule: &mute.Rules[i]}
	}
	rule := matcher(mute.Rules)
	seen := map[key]*count{}
	var spots []spot
	for _, c := range lib.Convs {
		for i := range c.Msgs {
			m := &c.Msgs[i]
			if m.Kind != Text {
				continue
			}
			if r := rule(m.Text); r >= 0 {
				if custom[r].N++; m.Me {
					custom[r].Mine++
				}
				m.Kind = System
				continue
			}
			if c.Source == DiscordSource { // 那邊的機器人有欄位可以認，匯入時就略過了
				continue
			}
			if why := noticeOf(*m); why != "" {
				drop(m, Muted{ID: why, Why: why, Text: m.Text})
				continue
			}
			if !long(m.Text) {
				continue
			}
			// 很多人的對話裡，剛好接在別人後面不算什麼，只拿別處認出來的樣板來比。LINE 只到分鐘，不知道是不是幾秒內
			fast := !c.Group && !c.Coarse() && i > 0 && c.Msgs[i-1].Who != m.Who && m.T-c.Msgs[i-1].T <= autoGap
			if fast && courtesyRE.MatchString(m.Text) {
				drop(m, Muted{ID: shop, Why: shop, Text: m.Text})
				continue
			}
			k := key{text: template(c, m.Text)}
			if !m.Me { // 你的自動回覆會送給很多人，別人的只看得到這個對話
				k.who = c.ID + "|" + m.Who
			}
			if !long(k.text) {
				continue
			}
			if seen[k] == nil {
				seen[k] = &count{}
			}
			if !c.Group {
				seen[k].n++
			}
			if fast {
				seen[k].fast++
			}
			spots = append(spots, spot{m, k})
		}
	}
	for _, s := range spots {
		if n := seen[s.k]; n.fast >= autoTimes && n.fast*3 >= n.n*2 {
			why := "你的自動回覆"
			if s.k.who != "" {
				why = s.m.Who + "的自動回覆"
			}
			drop(s.m, Muted{ID: Hash(s.k.who + "|" + s.k.text), Why: why, Text: s.k.text})
		}
	}
	auto := make([]Muted, 0, len(groups))
	for _, g := range groups {
		auto = append(auto, *g)
	}
	slices.SortFunc(auto, func(a, b Muted) int {
		return cmp.Or(cmp.Compare(b.Mine, a.Mine), cmp.Compare(b.N, a.N), cmp.Compare(a.ID, b.ID))
	})
	lib.Muted = append(custom, auto...)
}
