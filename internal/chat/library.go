// Package chat 是聊天紀錄：讀各平台的匯出檔、認出誰是誰、把名字遮掉。全部在本機，不連網，也不算統計（在 tone）。
package chat

import (
	"cmp"
	"regexp"
	"slices"
	"sort"
	"strings"

	"dixi/internal/chatfile"
)

type Kind uint8

const (
	Text Kind = iota
	Media
	System
)

// Pic 是「不是文字」的訊息實際上是什麼。
type Pic uint8

const (
	NoPic Pic = iota
	Sticker
	Photo
	Gif
	Audio
	Link
	Call
	File
	Video // 接在最後，舊資料庫裡 0 到 7 的數字才不會變

	NumPics = int(Video) + 1
)

// picOfFile 從檔名猜是哪一種非文字訊息。
func picOfFile(name string) Pic {
	if strings.EqualFold(pathExt(name), ".gif") {
		return Gif
	}
	switch mediaType(name) {
	case "photo":
		return Photo
	case "video":
		return Video
	case "audio":
		return Audio
	}
	return File
}

func pathExt(name string) string {
	if i := strings.LastIndexByte(name, '.'); i >= 0 && i > strings.LastIndexAny(name, `/\`) {
		return name[i:]
	}
	return ""
}

type Msg struct {
	Who      string // 這個帳號現在的名字，同名的不同帳號會不一樣，見 Folk
	Text     string
	T        int64
	Me       bool
	Kind     Kind
	Pic      Pic
	Sticker  string // 貼圖的名稱或編號（只有來源有給時才有）
	Lone     bool   // 你說的，但不知道對方說了什麼（Discord 官方資料包）。Settle 會把這種另外拆成 OnlyMe 的對話
	Fwd      bool   // 匯出檔寫明是轉傳的
	cleanSet bool   // 是否已快取移除標註後的算詞文字（由 Settle 設定）
	clean    string // 空字串表示算詞直接用 Text；不改訊息原文
	To       *To    // 回覆哪一則。平台有寫明才有，從資料庫讀出來時才接上
	More     *More  // 統計用不到的。只有剛讀進來，或要匯出時才有
}

// To 是被回覆的那一則是誰、什麼時候說的。按了回覆但找不到原本那一則時，T 是 0。
type To struct {
	Who string
	T   int64
}

func (m *Msg) wordText() string {
	if m.clean != "" {
		return m.clean
	}
	return m.Text
}

// More 是一則訊息其他的資料，存進資料庫之後匯出才不會少。
type More struct {
	ID    string // 平台給的訊息編號
	By    string // 平台給的帳號編號
	As    string // 檔案裡寫的名字，跟 Msg.Who 一樣時可以是空的
	Reply string // 回覆哪一則的編號
	// JSON 是 dixi-chat 格式的一則訊息，扣掉上面這些和時間、文字：parts、reactions、mentions、edited、extra…
	// 所以不管哪個平台多了什麼，都不用另外加欄位。edited.at 會拿來認哪一份比較新。
	JSON   string
	Edited int64 // 最後一次編輯的時間，沒改過是 0
}

// Story 是對著限時動態回的一句。匯入時帶著連結，所以記成 Link，不會算成平常打的字；留得下文字、
// 又不是網址或「傳送了附件」的，就是這種。以前匯入的也認得出來。
func (m Msg) Story(c *Conv) bool {
	return c.Source == "instagram" && m.Kind == Media && m.Pic == Link && m.Text != "" && !strings.Contains(m.Text, "://") && !isSystem(m.Text) && !shareNote.MatchString(m.Text)
}

// shareNote 是平台自己寫的「某某傳送了附件」「你分享了 1 則限時動態」。
var shareNote = regexp.MustCompile(`(傳送|分享)了.*(附件|限時動態|貼文|連續短片)|(发送|分享)了.*(附件|限时动态|帖子|短视频|连续短片)|(sent|shared) \S+ (attachment|story|post|reel)`)

type Conv struct {
	ID, Source, Title string
	Group             bool     // 很多人的群組，不含 Discord 伺服器；兩種一起看用 Room
	People            []string // 對話裡有誰，包含你
	// Kind 是 dixi-chat 格式的種類（direct、group、channel、thread…），檔案沒說就是空的，見 Form。
	// Parent 是上一層的編號：頻道的分類、討論串的頻道，或整個伺服器。Precision 是時間準到哪裡：minute、second，空的是毫秒。
	Kind, Parent, Precision string
	JSON                    string // dixi-chat 的一個聊天裡，這裡沒有的部分，跟 More.JSON 一樣的用法
	// Discord 才有：頻道名稱、上面的分類（討論串是它所在的頻道）、DiscordChatExporter 寫的頻道類型。
	Channel, Folder, Type string
	Off                   bool // 使用者說這個頻道不算
	Aside                 bool // 只拿說過的話來算用字，其他都不算
	OnlyMe                bool // 只有你說的話，沒有對方的。只能算用字和你說了幾則。同一個 ID 可能另外有一段是有對方的
	// 合併帳號之後這是誰。Settle 會先填成一個對話一個人。
	Person, Name, Relation string
	Msgs                   []Msg
	nicks                  map[string]string // 在這裡的暱稱跟 Msg.Who 不一樣的人
	pack                   *pack
	known                  bool // 編號是 Dixi 自己寫在檔案裡的，不用再認一次
}

// 關係標籤。私密的整段不用。另一半（前任也標這個）和長輩／工作不算進平常的口氣。
const (
	Friend  = "friend"
	Family  = "family"
	Partner = "partner"
	Work    = "work" // 畫面叫「長輩／工作」，值不改，以前標過的照舊
	Private = "private"
)

var Relations = []string{Friend, Family, Partner, Work}

func RelationName(r string) string {
	return map[string]string{Friend: "朋友", Family: "家人", Partner: "另一半", Work: "長輩／工作", Private: "私密"}[r]
}

// RelationWho 是放在「跟…聊天」這種句子裡的說法。
func RelationWho(r string) string {
	if r == Work {
		return "長輩或工作上的人"
	}
	return RelationName(r)
}

// Library 是所有聊天紀錄。
type Library struct {
	Convs     []*Conv
	Names     *Names
	wordNames *Names                     // 詞表過濾用：Names 再加上被標註過的名字、Discord 成員暱稱與使用者名稱
	Folk      *Folk                      // 平台有給編號的帳號
	Extra     []string                   // 只拿來認的人名，例如 Discord 頻道裡的人
	Self      map[string]string          // 檔案有寫的「你」，每個來源的帳號編號
	Muted     []Muted                    // Quiet 認出來、不算講話的
	Told      map[string]string          // 跟 Self 一樣，但是平台沒有給帳號編號，只有名字
	Keys      map[*Conv]chatfile.ChatKey // 剛從 dixi-chat 或 ChatLab 讀進來，還不確定以前有沒有匯入過的聊天
	Bad       int                        // 有幾個地方壞掉讀不出來
	// Me 是每個平台自動判斷的「你」，Candidates 是可以改選的名字（依出現的對話數排序）。
	Me         map[string]string
	Candidates map[string][]string
	LineOld    bool // 以前匯入的 LINE 紀錄把照片和影片算在一起，再匯入一次就能分開
}

// ID0 是一個對話原本對應的人，合併前每個對話各算一個人。Discord 同一個伺服器的頻道算同一個對象。
func (c *Conv) ID0() string {
	id := c.ID
	if c.Server() {
		id, _, _ = strings.Cut(id, "/")
	}
	return Hash("p|" + id)
}

const serverID = DiscordSource + ":"

// Server 是 Discord 伺服器裡的頻道。很多人一起聊，但整個伺服器當成一個對象。
func (c *Conv) Server() bool { return strings.HasPrefix(c.ID, serverID) }

// Room 是很多人一起聊的：群組、Discord 多人私訊或伺服器。沒有「對方」，所以不算多久回、誰先開口。
func (c *Conv) Room() bool { return c.Group || c.Server() }

const aloneDM, groupDM = "DirectTextChat", "DirectGroupTextChat"

// IsRoom 只看名單，還沒讀訊息時用。
func (c *Conv) IsRoom() bool {
	return c.Server() || c.Type != aloneDM && (len(c.People) > 2 || c.Type == groupDM || c.Kind != "" && c.Kind != KindDirect && c.Kind != "self")
}

// dixi-chat 格式裡，聊天的種類。
const (
	KindDirect   = "direct"
	KindGroup    = "group"
	KindChannel  = "channel"
	KindForum    = "forum"
	KindThread   = "thread"
	KindCategory = "category"
)

// Form 是聊天的種類，檔案沒說就從名單看。
func (c *Conv) Form() string {
	switch t := c.Type; {
	case c.Kind != "":
		return c.Kind
	case strings.HasSuffix(t, "Thread"):
		return KindThread
	case t == "GuildForum" || t == "GuildMedia":
		return KindForum
	case t == "GuildCategory":
		return KindCategory
	case c.Server():
		return KindChannel
	case c.IsRoom():
		return KindGroup
	}
	return KindDirect
}

// Gather 把說過話、但名單上沒有的人補進來。大家都退出的群組，匯出的名單會只剩一兩個人。
// 標題就是對方名字的是一對一，偶爾多一個人說話是平台的雜訊。
func (c *Conv) Gather() {
	who, seen := slices.Clone(c.People), map[string]bool{"": true}
	for _, p := range c.People {
		seen[p] = true
	}
	for _, m := range c.Msgs {
		if !seen[m.Who] {
			seen[m.Who] = true
			who = append(who, m.Who)
		}
	}
	if n := len(c.People); n > 2 || len(who) > 2 && !slices.Contains(c.People, c.Title) {
		if n > 0 { // 名單最後一個是你，補進來的人不能排到你後面，見 Settle
			who = append(append(slices.Clone(who[:n-1]), who[n:]...), who[n-1])
		}
		c.People = who
	}
	c.Group = !c.Server() && c.IsRoom()
}

// Nick 是畫面上看的名字。Discord 會連帳號一起記，只留暱稱。
func (c *Conv) Nick(who string) string {
	who = cmp.Or(c.nicks[who], who)
	if c.Source == DiscordSource {
		if i := strings.LastIndex(who, "（"); i > 0 && strings.HasSuffix(who, "）") {
			who = who[:i]
		}
	}
	if who == "" {
		return "已刪除的帳號"
	}
	return who
}

// Settle 判斷每個平台上哪個是你，並整理出所有人名。me 是使用者指定過的。
func (lib *Library) Settle(me map[string]string) {
	lib.Names, lib.Me, lib.Candidates = NewNames(), map[string]string{}, map[string][]string{}
	for _, n := range lib.Extra {
		lib.Names.Add(n)
	}
	for _, n := range lib.Folk.Names() { // 以前的名字也是名字，一樣要遮
		lib.Names.Add(n)
	}
	lib.split()
	seen, bare := map[string]map[string]int{}, map[string]int{} // bare 是資料包沒有寫帳號的那些
	last := map[string]map[string]int{}                         // Meta 的名單把你放在最後面，只聊過一個群組時靠這個認
	for _, c := range lib.Convs {
		lib.Folk.settle(c)
		if n := len(c.People); n > 0 && InfoOf(c.Source).MeLast {
			if last[c.Source] == nil {
				last[c.Source] = map[string]int{}
			}
			last[c.Source][c.People[n-1]]++
		}
		c.Gather()
		who := map[string]bool{}
		for _, m := range c.Msgs {
			who[m.Who] = true
		}
		if c.OnlyMe && who[packNobody] {
			bare[c.Source] += len(c.Msgs)
			continue
		}
		if seen[c.Source] == nil {
			seen[c.Source] = map[string]int{}
		}
		for w := range who {
			if w != "" { // 刪掉的帳號沒有名字
				seen[c.Source][w]++
				lib.Names.Add(w)
			}
		}
		if c.Source == DiscordSource { // 頻道裡很多人，看誰講得多比較準
			for _, m := range c.Msgs {
				seen[c.Source][m.Who]++
			}
		}
		if c.Source == LineSource {
			c.vote(seen[LineSource])
		}
		for _, p := range c.People {
			lib.Names.Add(p)
		}
		lib.Names.Add(c.Title)
	}
	for src, n := range bare { // 全部都是你說的，不用問；有別的檔案時才要選，那裡有帳號
		if seen[src] == nil {
			seen[src] = map[string]int{packNobody: n}
		}
	}
	for src, n := range seen {
		want := lib.Folk.pick(src, me[src])
		if _, ok := n[want]; want == "" || !ok {
			want = cmp.Or(lib.Folk.Name(src, lib.Self[src]), lib.Folk.pick(src, lib.Told[src]), lib.lonely(src), want)
		}
		list := make([]string, 0, len(n))
		for w := range n {
			list = append(list, w)
		}
		if len(list) == 0 {
			continue
		}
		sort.Slice(list, func(a, b int) bool {
			if n[list[a]] != n[list[b]] {
				return n[list[a]] > n[list[b]]
			}
			if x, y := last[src][list[a]], last[src][list[b]]; x != y {
				return x > y
			}
			return list[a] < list[b]
		})
		_, ours := infos[src]
		tied := !ours && len(list) > 1 && n[list[0]] == n[list[1]]
		if src == DiscordSource || tied || src == LineSource && !lib.lineSure(n, list) { // 猜不準，等使用者說
			lib.Candidates[src] = list[:min(len(list), 30)]
		} else {
			most := 6
			if len(list) > 1 && n[list[0]] == n[list[1]] { // 分不出來，讓使用者有得挑
				most = 30
			}
			lib.Candidates[src], lib.Me[src] = list[:min(len(list), most)], list[0]
		}
		// 沒指定時是空字串，而刪掉的帳號名字也是空的，不能混在一起
		if want != "" && slices.Contains(list, want) {
			lib.Me[src] = want
			if !slices.Contains(lib.Candidates[src], want) {
				lib.Candidates[src] = append(lib.Candidates[src], want)
			}
		}
	}
	for _, c := range lib.Convs {
		if c.Source == SealedSource && len(c.People) == 2 { // 檔名後面有編號，用對方的名字比較好認
			c.Title = c.People[0]
			if c.Title == lib.Me[c.Source] {
				c.Title = c.People[1]
			}
		}
		me := c.self(lib.Me[c.Source])
		for i := range c.Msgs {
			c.Msgs[i].Me = c.OnlyMe || c.Msgs[i].Who != "" && c.Msgs[i].Who == me
		}
		c.Person, c.Name, c.Relation = c.ID0(), c.Title, ""
	}
	lib.buildWordNames()
	lib.prepareClean()
}

// buildWordNames 建立算詞過濾用的名單：保留原本的 Names，再加上被標註過的名字、Discord 成員暱稱與帳號。
// 給 AI 的遮名字規則仍只看 lib.Names，不受影響。
func (lib *Library) buildWordNames() {
	wn := lib.Names.clone()
	for _, n := range lib.Extra {
		wn.AddNick(n)
	}
	for _, n := range lib.Folk.Names() {
		wn.AddNick(n)
	}
	atFreq := map[string]int{}
	for _, c := range lib.Convs {
		for _, p := range c.People {
			wn.AddNick(p)
		}
		for _, nick := range c.nicks {
			wn.AddNick(nick)
		}
		if !c.Room() && c.Title != "" {
			wn.AddNick(c.Title)
		}
		for i := range c.Msgs {
			m := &c.Msgs[i]
			if m.More != nil && strings.Contains(m.More.JSON, `"mentions"`) {
				for _, e := range mentionsFromMore(m.More.JSON) {
					if e.Name != "" && e.Type != "channel" {
						wn.AddNick(e.Name)
					}
				}
			}
			if m.Kind == Text && strings.IndexByte(m.Text, '@') >= 0 {
				for _, tok := range extractAtTokens(m.Text) {
					atFreq[tok]++
				}
			}
		}
	}
	for tok, n := range atFreq {
		if n >= 2 {
			wn.AddNick(tok)
		}
	}
	lib.wordNames = wn
}

// prepareClean 在 Settle 時預先算好算詞用的去標註文字並快取在 Msg 上，之後各條算詞路徑直接沿用，不重複掃描。
// 沒有 @ 或 Discord # 的訊息只標記 cleanSet=true，不額外配置字串記憶體。
func (lib *Library) prepareClean() {
	var mx *MentionIndex
	for _, c := range lib.Convs {
		discord := c.Source == DiscordSource
		for i := range c.Msgs {
			m := &c.Msgs[i]
			if m.Kind != Text {
				continue
			}
			if strings.IndexByte(m.Text, '@') < 0 && (!discord || strings.IndexByte(m.Text, '#') < 0) {
				m.cleanSet, m.clean = true, ""
				continue
			}
			if mx == nil {
				mx = NewMentionIndex(lib)
				mx.ensureBuilt()
			}
			cm := mx.convMentioner(c)
			clean := StripWith(m.Text, m, cm)
			m.cleanSet = true
			if clean != m.Text {
				if clean == "" {
					clean = " "
				}
				m.clean = clean
			} else {
				m.clean = ""
			}
		}
	}
}

func (lib *Library) WordFilter() *Names {
	if lib != nil && lib.wordNames != nil {
		return lib.wordNames
	}
	if lib != nil && lib.Names != nil {
		return lib.Names
	}
	return NewNames()
}

// lonely 是只有你說的話是用哪個帳號說的，最多的那個。
func (lib *Library) lonely(src string) string {
	n := map[string]int{}
	for _, c := range lib.Convs {
		if c.OnlyMe && c.Source == src && len(c.Msgs) > 0 {
			n[c.Msgs[0].Who] += len(c.Msgs)
		}
	}
	if ks := ByCount(n); len(ks) > 0 {
		return ks[0]
	}
	return ""
}

// Who 是使用者對一個人的設定。
type Who struct{ Person, Name, Relation string }

// Assign 套用合併和關係。of 用 Conv.ID 查。同一個人的兩份紀錄有重疊時只留一份。
func (lib *Library) Assign(of map[string]Who) {
	type key struct {
		t    int64
		me   bool
		text string
	}
	seen, first := map[string]map[key]bool{}, map[string]*Conv{}
	same := map[[2]string][]*Conv{} // 同一個人、同一個平台
	for _, c := range lib.Convs {
		w, ok := of[c.ID]
		if !ok {
			continue
		}
		c.Person, c.Relation = w.Person, w.Relation
		if w.Name != "" {
			c.Name = w.Name
		}
		if c.Server() { // 頻道跟頻道不會重疊
			continue
		}
		k := [2]string{c.Person, InfoOf(c.Source).App}
		for _, o := range same[k] { // 同一份紀錄從別的工具存出來，時間可能只到秒
			if !c.OnlyMe && !o.OnlyMe && o.unit() != c.unit() {
				c.Msgs = c.News(o)
			}
		}
		same[k] = append(same[k], c)
		if first[c.Person] == nil {
			first[c.Person] = c
			continue
		}
		add := func(c *Conv) {
			for _, m := range c.Msgs {
				seen[c.Person][key{m.T, m.Me, m.Text}] = true
			}
		}
		if seen[c.Person] == nil {
			seen[c.Person] = map[key]bool{}
			add(first[c.Person])
		}
		c.Msgs = slices.DeleteFunc(c.Msgs, func(m Msg) bool { return seen[c.Person][key{m.T, m.Me, m.Text}] })
		add(c)
	}
}

// As 換成從另一個人的角度看：那個人變成「我」，原本的你變成他的聊天對象。
func (lib *Library) As(person string) *Library {
	out := *lib
	out.Convs, out.Me, out.Candidates = nil, map[string]string{}, map[string][]string{}
	names := map[string]map[string]bool{}
	for _, c := range lib.Convs {
		if c.Group || c.Server() || c.OnlyMe || c.Person != person {
			continue
		}
		n := *c
		n.Person, n.Name, n.Relation, n.Msgs = "me", lib.Me[c.Source], "", slices.Clone(c.Msgs)
		for i := range n.Msgs {
			if n.Msgs[i].Me = !n.Msgs[i].Me; n.Msgs[i].Me {
				out.Me[c.Source] = n.Msgs[i].Who
				if names[c.Source] == nil {
					names[c.Source] = map[string]bool{}
				}
				if n.Msgs[i].Who != "" { // 刪掉的帳號都沒有名字，群組裡認不出是不是他
					names[c.Source][n.Msgs[i].Who] = true
				}
			}
		}
		out.Convs = append(out.Convs, &n)
	}
	for _, c := range lib.Convs {
		if !c.Group || c.OnlyMe || c.Relation == Private || !slices.ContainsFunc(c.People, func(p string) bool { return names[c.Source][p] }) {
			continue
		}
		n := *c
		n.Aside = true
		n.Msgs = slices.Clone(c.Msgs)
		for i := range n.Msgs {
			n.Msgs[i].Me = names[c.Source][n.Msgs[i].Who]
		}
		out.Convs = append(out.Convs, &n)
	}
	return &out
}
