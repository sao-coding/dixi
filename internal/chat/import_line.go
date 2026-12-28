package chat

import (
	"cmp"
	"encoding/binary"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// LineSource 是 LINE「傳送聊天記錄」的來源名稱。
const LineSource = "line"

// LINE 的文字檔長這樣，一個聊天一個檔案，沒有官方的格式說明：
//
//	[LINE] 與小華的聊天記錄
//	儲存日期：2026/1/3 上午9:05
//
//	2026/1/2（週五）
//	21:04<tab>小華<tab>在嗎
//
// 換手機、換語言，日期和時間的寫法就不一樣；電腦版沒有開頭，用空格分開，名字和內容要自己拆。

// lineExport 是 LINE「傳送聊天記錄」的文字檔。
type lineExport struct{}

func (lineExport) About() About {
	return About{
		Sources: []Info{{ID: LineSource, Name: "LINE", App: "line", Unit: "個對話", Ask: true, Single: true}},
		Ext:     ".txt",
		Alone:   "LINE 的 txt",
		File:    lineName,
		Peek:    true,
		Guide: &Guide{
			Tab: "LINE",
			Steps: []string{"用手機打開一個聊天，點右上角選單裡的「設定」。",
				"點「傳送聊天記錄」，例如用電子郵件寄給自己。",
				"把收到的 .txt 存到電腦的「下載」，檔名不用改。",
				"其他聊天也照做，再一起拖進來。LINE 一次只能傳一個聊天。"},
			Notes: []Note{{Title: "用手機傳比較完整", Text: "電腦版的「儲存聊天」只會存當時畫面上有的訊息。LINE 設定裡的「備份聊天記錄」是另一種東西，這裡讀不了。"}},
			Link:  Web{"看 LINE 的官方說明", "https://help.line.me/line/smartphone/sp?contentId=20007388&lang=zh-Hant"},
		},
	}
}

func (lineExport) Match(f *Entry) bool {
	return (f.Picked || !attached(f.Name)) && looksLine(f.Name, f.Head()[:len(f.Head())&^1])
}

func (lineExport) Read(f *Entry) *Part {
	if c := parseLine(f.Name, f.Bytes()); c != nil {
		return &Part{Conv: c}
	}
	return nil
}

func (lineExport) Join(cs []*Conv) []*Conv { return joinLines(cs) }

// Coarse 是時間只到分鐘，所以同一分鐘裡誰先誰後只能看順序，隔幾秒是不知道的。
func (c *Conv) Coarse() bool {
	return c.Precision == Minute || c.Precision == "day" || c.Source == LineSource
}

// Vague 是同一個時間可能真的說過兩次一樣的話，不能當成重複的。
func (c *Conv) Vague() bool { return c.Coarse() || c.Precision == Second }

// 時間準到哪裡，跟 dixi-chat 格式的寫法一樣。空的是毫秒。
const Minute, Second = "minute", "second"

// sameMinute 是同一分鐘內回的，算幾秒。拿有秒數的紀錄去掉秒數來試，換成 15 秒時，每個人的中間值離真正的最近。
const sameMinute = 15

// Gap 是兩則訊息隔幾秒。
func (c *Conv) Gap(from, to int64) int {
	if c.Coarse() && from == to {
		return sameMinute
	}
	return int((to - from) / 1000)
}

// ---------- 開頭和檔名 ----------

var lineTitles = []struct {
	re    *regexp.Regexp
	group bool
}{
	{regexp.MustCompile(`^[與与] ?(.+?) ?的聊天(?:[記纪紀][錄录])?$`), false},
	{regexp.MustCompile(`^(.+?) ?的聊天(?:[記纪紀][錄录])?$`), true},
	{regexp.MustCompile(`^(.+?) ?とのトーク(?:履歴)?$`), false},
	{regexp.MustCompile(`^(.+?) ?のトーク(?:履歴)?$`), true},
	{regexp.MustCompile(`^Chat(?: history)? with (.+)$`), false},
	{regexp.MustCompile(`^Chat(?: history)? in (.+)$`), true},
}

var (
	lineCopy = regexp.MustCompile(`(?: ?\(\d+\)|[ _-]20\d{6})+$`) // 下載兩次會多「(1)」，也有人自己加日期
	lineName = regexp.MustCompile(`(?i)line|chat|聊天|トーク`)
	lineHead = "[LINE]"
)

// titleOf 從開頭那行或檔名看出是跟誰的聊天。kind 是 Conv.Type，看不出來是空的。
func titleOf(s string) (title, kind string) {
	s = strings.TrimSpace(s)
	if len(s) >= len(lineHead) && strings.EqualFold(s[:len(lineHead)], lineHead) {
		s = strings.TrimSpace(s[len(lineHead):])
	}
	for _, t := range lineTitles {
		if m := t.re.FindStringSubmatch(s); m != nil {
			if t.group {
				return m[1], groupDM
			}
			return m[1], aloneDM
		}
	}
	return s, ""
}

func hasHead(s string) bool {
	return len(s) >= len(lineHead) && strings.EqualFold(s[:len(lineHead)], lineHead) || strings.HasPrefix(s, "Chat history with ") || strings.HasPrefix(s, "Chat history in ")
}

// ---------- 日期和時間 ----------

var (
	lineYMD = regexp.MustCompile(`^(\d{4})[/.年-] ?(\d{1,2})[/.月-] ?(\d{1,2})[.日]? ?(\D+)$`)
	lineDMY = regexp.MustCompile(`^(\D+?),? ?(\d{1,2})[/.](\d{1,2})[/.](\d{4})(?: BE)?$`)
)

// weekday 認得中、英、日、韓的星期，不是就回 -1。
func weekday(s string) int {
	s = strings.Trim(s, " ()（）,.")
	for _, p := range []string{"星期", "週", "周", "礼拜", "禮拜"} {
		s = strings.TrimPrefix(s, p)
	}
	for _, p := range []string{"曜日", "요일"} {
		s = strings.TrimSuffix(s, p)
	}
	if len(s) >= 3 && s[0] < 0x80 {
		return slices.Index([]string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}, strings.ToLower(s[:3]))
	}
	for _, w := range []string{"日一二三四五六", "日月火水木金土", "일월화수목금토", "天"} {
		if i := slices.Index([]rune(w), firstRune(s)); i >= 0 && utf8.RuneCountInString(s) == 1 {
			return i
		}
	}
	return -1
}

func firstRune(s string) rune { r, _ := utf8.DecodeRuneInString(s); return r }

// dateLine 是換日的那一行。一定寫著星期，而且星期要對得上，人自己打的日期就不容易混進來。
// dayFirst 是「1/11/2025」要先當成 11 月 1 日。
func dateLine(s string, dayFirst bool) (day time.Time, ok bool) {
	if len(s) < 10 || len(s) > 48 || strings.Contains(s, "\t") {
		return day, false
	}
	s = strings.TrimSpace(s)
	var y, w string
	var tries [][2]string // 月、日
	if m := lineYMD.FindStringSubmatch(s); m != nil {
		y, w, tries = m[1], m[4], [][2]string{{m[2], m[3]}}
	} else if m := lineDMY.FindStringSubmatch(s); m != nil { // 美式的月在前面，有些地方日在前面，看星期決定
		y, w, tries = m[4], m[1], [][2]string{{m[2], m[3]}, {m[3], m[2]}}
		if dayFirst {
			slices.Reverse(tries)
		}
	} else {
		return day, false
	}
	wd, year := weekday(w), atoi(y)
	if year > 2500 { // 泰國用佛曆
		year -= 543
	}
	for _, t := range tries {
		mo, d := atoi(t[0]), atoi(t[1])
		day = time.Date(year, time.Month(mo), d, 0, 0, 0, 0, time.Local)
		if wd >= 0 && mo >= 1 && mo <= 12 && day.Day() == d && int(day.Weekday()) == wd {
			return day, true
		}
	}
	return day, false
}

func atoi(s string) (n int) {
	for _, c := range []byte(s) {
		n = n*10 + int(c-'0')
	}
	return n
}

var halves = []struct {
	s  string
	pm bool
}{{"上午", false}, {"下午", true}, {"午前", false}, {"午後", true}, {"오전", false}, {"오후", true}, {"AM", false}, {"PM", true}, {"am", false}, {"pm", true}}

// half 拿掉上午、下午，順便拿掉旁邊的空白。
func half(s string) (rest string, pm, ok bool) {
	t := strings.TrimLeft(s, " \u2009\u202f\u00a0")
	for _, h := range halves {
		if r, ok := strings.CutPrefix(t, h.s); ok {
			return r, h.pm, true
		}
	}
	return s, false, false
}

// clock 拆出最前面的時間，回傳那天的第幾分鐘。時間後面一定要接 tab 或空格。
func clock(s string) (min int, rest string, ok bool) {
	if s == "" || s[0] < '0' || s[0] > '9' && s[0] < 0x80 && s[0]|0x20 != 'a' && s[0]|0x20 != 'p' {
		return 0, "", false
	}
	s, pm, ap := half(s)
	if ap {
		s = strings.TrimLeft(s, " \u2009\u202f\u00a0")
	}
	n := 0
	for n < len(s) && n < 3 && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	if n == 0 || n > 2 || len(s) < n+4 || s[n] != ':' || s[n+1] < '0' || s[n+1] > '5' || s[n+2] < '0' || s[n+2] > '9' {
		return 0, "", false
	}
	h, m := atoi(s[:n]), atoi(s[n+1:n+3])
	s = s[n+3:]
	if !ap {
		s, pm, ap = half(s)
	}
	if ap {
		if h < 1 || h > 12 {
			return 0, "", false
		}
		if h %= 12; pm {
			h += 12
		}
	}
	if h > 23 || s == "" || s[0] != '\t' && s[0] != ' ' {
		return 0, "", false
	}
	return h*60 + m, s[1:], true
}

// daysOf 找出哪幾行是換日，key 是第幾行。訊息裡也可能有一模一樣的一行，所以還要看前後：
// 後面要接著訊息或另一天、前面照這份檔案的習慣空一行、日期只會往後走。
func daysOf(lines []string) map[int]time.Time {
	type found struct {
		at    int
		day   time.Time
		blank bool
	}
	var all []found
	blanks, votes := 0, 0
	for _, l := range lines { // 有些日期兩種讀法星期都對，看其他天是哪一種
		if a, ok := dateLine(l, false); ok {
			if b, _ := dateLine(l, true); a.Equal(b) && lineDMY.MatchString(strings.TrimSpace(l)) {
				if m := lineDMY.FindStringSubmatch(strings.TrimSpace(l)); atoi(m[2]) == int(a.Month()) {
					votes--
				} else {
					votes++
				}
			}
		}
	}
	for i, l := range lines {
		day, ok := dateLine(l, votes > 0)
		if !ok {
			continue
		}
		next := i + 1
		for next < len(lines) && strings.TrimSpace(lines[next]) == "" {
			next++
		}
		if next < len(lines) {
			_, _, talk := clock(lines[next])
			if _, empty := dateLine(lines[next], votes > 0); !talk && !(empty && next > i+1) { // 那天的訊息都不在了，會空一行直接換下一天
				continue
			}
		}
		f := found{i, day, i == 0 || strings.TrimSpace(lines[i-1]) == ""}
		if f.blank {
			blanks++
		}
		all = append(all, f)
	}
	if blanks*2 > len(all) {
		all = slices.DeleteFunc(all, func(f found) bool { return !f.blank })
	}
	// 留下最長的一串越來越晚的日期，突然跳走又跳回來的就是訊息裡的
	prev, ends := make([]int, len(all)), []int{}
	for i, f := range all {
		k := sort.Search(len(ends), func(k int) bool { return !all[ends[k]].day.Before(f.day) })
		if prev[i] = -1; k > 0 {
			prev[i] = ends[k-1]
		}
		if k == len(ends) {
			ends = append(ends, i)
		} else if f.day.Before(all[ends[k]].day) {
			ends[k] = i
		}
	}
	out := map[int]time.Time{}
	if len(ends) > 0 {
		for i := ends[len(ends)-1]; i >= 0; i = prev[i] {
			out[all[i].at] = all[i].day
		}
	}
	return out
}

// ---------- 不是文字的訊息 ----------

// linePics 是 LINE 用一個詞代替的東西。手機版外面有方括號，電腦版沒有。
var linePics = func() map[string]Msg {
	m := map[string]Msg{}
	for _, x := range []struct {
		kind  Kind
		pic   Pic
		words string
	}{
		{Media, Sticker, "貼圖|動態貼圖|貼紙|sticker|stickers|スタンプ|스티커"},
		{Media, Photo, "照片|圖片|photo|photos|image|写真|画像|사진"},
		{Media, Video, "影片|video|videos|動画|동영상"},
		{Media, Gif, "gif"},
		{Media, Audio, "語音訊息|語音|voice message|audio|ボイスメッセージ|音声メッセージ|음성메시지"},
		{Media, File, "檔案|file|files|ファイル|파일"},
		{Media, NoPic, "聯絡資訊|位置|位置資訊|位置訊息|contact|contacts|location|連絡先|位置情報|위치|연락처"},
		{System, NoPic, "line pay|禮物|相簿|記事本|投票|活動|公告|gift|album|albums|note|notes|poll|event|プレゼント|アルバム|ノート|投票|イベント"},
	} {
		for _, w := range strings.Split(x.words, "|") {
			m[w] = Msg{Kind: x.kind, Pic: x.pic}
		}
	}
	return m
}()

var (
	lineTag  = regexp.MustCompile(`^\[([^\[\]\n]*)\](.*)`)
	lineCall = regexp.MustCompile(`^(?:☎.*|(?:通話時間|Call time) ?\d+:\d\d(?::\d\d)?|未接來電|未接聽|無人接聽|無應答|忙線中|(?:[您你])?已?(?:取消|結束)通話|通話已(?:取消|結束)|Missed call|No answer|Cancell?ed call|不在着信|通話をキャンセルしました|応答なし)$`)
	// 開頭沒寫是誰的時候（電腦版），前面可以有名字
	lineDone = `(?:已收回訊息|unsent a message\.?|(?:が)?メッセージの送信を取り消しました|加入聊天|離開聊天|退出聊天|退出了聊天|已?加入了?群組。?|已退出群組。?|退出了群組。?|邀請.{1,60}加入了?群組。?|已將.{1,60}(?:退出|移出|強制退出)(?:群組|社群)。?|已新增新的記事本。?|已(?:建立|新增|分享)(?:了)?(?:記事本|相簿)。?|已將群組(?:名稱|圖片).{1,80}|(?:變更|更改)了(?:群組|聊天室)(?:名稱|圖片|照片).{0,80}|好友送來 ?\d+ ?個貼圖|joined the (?:chat|group)\.?|left the (?:chat|group)\.?|(?:added|invited|removed) .{1,60} (?:to|from) the group\.?|changed the group (?:name|photo|image).{0,80}|made an announcement\.?|が参加しました。?|が退(?:出|会)しました。?)$`
	lineTold = regexp.MustCompile(`^` + lineDone)
	lineTail = regexp.MustCompile(lineDone)
	lineLink = regexp.MustCompile(`^https?://\S+$`)
	lineFace = strings.NewReplacer("(emoji)", "", "(null)", "") // LINE 自己的表情貼，匯出只剩這樣
	lineOnly = regexp.MustCompile(`^(?:\([a-z][a-z '!?-]*\)\s*)+$`)
	lineMark = strings.NewReplacer("\u2068", "", "\u2069", "", "\u200e", "", "\u200f", "")
)

// lineMsg 分出這則是人打的字、圖片貼圖，還是 LINE 自己寫的。貼圖照片不留字，換語言匯出才會是同一則。
func lineMsg(who, text string, tabs bool) Msg {
	m := Msg{Who: who, Text: text}
	if who == "" {
		m.Kind = System
		return m
	}
	if text == "" {
		m.Kind = Media
		return m
	}
	multi := strings.Contains(text, "\n")
	if t := lineTag.FindStringSubmatch(text); t != nil {
		p, ok := linePics[strings.ToLower(t[1])]
		switch {
		case ok && p.Kind == System: // [LINE Pay]、[記事本] 後面可以接內容
			m.Kind = System
			return m
		case ok && (p.Pic == File || t[2] == "" && !multi):
			m.Kind, m.Pic, m.Text = p.Kind, p.Pic, ""
			return m
		case !multi && (t[2] == "" || (t[1] == "" || t[1] == "null") && strings.Contains(t[2], "://")): // 位置，或別的程式傳來的卡片
			m.Kind = Media
			return m
		}
	}
	if multi {
		m.Text = strings.TrimSpace(lineFace.Replace(text))
		return m
	}
	if p, ok := linePics[strings.ToLower(text)]; ok && !tabs {
		m.Kind, m.Pic, m.Text = p.Kind, p.Pic, ""
		return m
	}
	rest := text
	for _, w := range []string{who, "您", "你", "You"} {
		if r, ok := strings.CutPrefix(text, w); ok {
			rest = strings.TrimSpace(r)
			break
		}
	}
	switch {
	case lineCall.MatchString(text):
		m.Kind, m.Pic = System, Call
	case lineTold.MatchString(rest):
		m.Kind = System
	case lineLink.MatchString(text):
		m.Kind, m.Pic = Media, Link
	default:
		if m.Text = strings.TrimSpace(lineFace.Replace(text)); m.Text == "" || lineOnly.MatchString(m.Text) {
			m.Kind, m.Pic, m.Text = Media, Sticker, ""
		}
	}
	return m
}

// ---------- 整個檔案 ----------

func lineText(b []byte) string {
	for _, o := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} { // 用記事本另存過
		if len(b) >= 2 && o.Uint16(b) == 0xfeff {
			u := make([]uint16, (len(b)-2)/2)
			for i := range u {
				u[i] = o.Uint16(b[2+2*i:])
			}
			return string(utf16.Decode(u))
		}
	}
	return strings.TrimPrefix(string(b), "\ufeff")
}

// looksLine 只看開頭幾行，不把整個檔案讀完。
func looksLine(name string, head []byte) bool {
	s := strings.TrimLeft(lineText(head), " \r\n\t")
	if hasHead(s) {
		return true
	}
	first, rest, _ := strings.Cut(s, "\n") // 電腦版第一行就是日期
	if _, ok := dateLine(strings.TrimSpace(first), false); !ok {
		return false
	}
	second, _, _ := strings.Cut(strings.TrimLeft(rest, " \r\n"), "\n")
	_, _, ok := clock(second)
	return ok
}

// parseLine 讀一個 LINE 的文字檔，不是就回 nil。
func parseLine(name string, b []byte) *Conv {
	if !looksLine(name, b[:min(len(b), 4096)&^1]) {
		return nil
	}
	s := lineText(b)
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "�")
	}
	lines := strings.Split(lineMark.Replace(norm.NFC.String(s)), "\n")
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	days := daysOf(lines)
	file := strings.TrimSuffix(path.Base(name), path.Ext(name))
	named, kind2 := titleOf(lineCopy.ReplaceAllString(norm.NFC.String(file), ""))
	head, title, kind := false, named, kind2
	for i, l := range lines {
		if strings.TrimSpace(l) != "" {
			if head = days[i].IsZero() && hasHead(strings.TrimSpace(l)); head {
				title, kind = titleOf(l)
			}
			break
		}
	}

	// 先切成一則一則，名字和內容還黏在一起
	type raw struct {
		t    int64
		rest string
		more []string
	}
	var ms []raw
	var day time.Time
	tabs := false
	for i, l := range lines {
		if d, ok := days[i]; ok {
			day = d
			continue
		}
		if day.IsZero() {
			continue
		}
		if min, rest, ok := clock(l); ok && (len(ms) == 0 || !tabs || l[len(l)-len(rest)-1] == '\t') {
			if len(ms) == 0 {
				tabs = l[len(l)-len(rest)-1] == '\t'
			}
			ms = append(ms, raw{t: day.Add(time.Duration(min) * time.Minute).UnixMilli(), rest: rest})
			continue
		}
		if len(ms) > 0 {
			ms[len(ms)-1].more = append(ms[len(ms)-1].more, l)
		}
	}
	if len(ms) == 0 {
		return nil
	}

	c := &Conv{Source: LineSource, Precision: Minute}
	seen := map[string]int{}
	add := func(t int64, who, text string, more []string) {
		text = strings.TrimSpace(strings.Join(append([]string{text}, more...), "\n"))
		if len(more) > 0 && len(text) > 1 && text[0] == '"' && text[len(text)-1] == '"' && strings.Contains(text, "\n") { // 有些版本用引號包住很多行的訊息
			text = strings.TrimSpace(strings.ReplaceAll(text[1:len(text)-1], `""`, `"`))
		}
		m := lineMsg(who, text, tabs)
		m.T = t
		if who != "" {
			if seen[who] == 0 {
				c.People = append(c.People, who)
			}
			seen[who]++
		}
		c.Msgs = append(c.Msgs, m)
	}
	if tabs {
		for _, m := range ms {
			who, text, ok := strings.Cut(m.rest, "\t")
			if strings.Contains(title, "\t") { // 名字裡剛好有 tab
				if r, is := strings.CutPrefix(m.rest, title+"\t"); is {
					who, text = title, r
				}
			}
			if !ok {
				who, text = "", m.rest
			}
			add(m.t, strings.TrimSpace(who), text, m.more)
		}
	} else {
		rests := make([]string, len(ms))
		for i, m := range ms {
			rests[i] = m.rest
		}
		known := lineNames(rests, title)
		for i, m := range ms {
			who, text := "", m.rest
			for _, n := range known {
				if r, ok := strings.CutPrefix(m.rest, n+" "); ok {
					who, text = n, strings.TrimSpace(r)
					break
				}
			}
			if who == "" && !lineTail.MatchString(text) {
				n, r, ok := strings.Cut(text, " ")
				back := i > 0 && m.t < ms[i-1].t || !ok || len(known) == 2 && slices.Contains(known, title)
				if back && len(c.Msgs) > 0 { // 時間倒退，或兩個人的聊天冒出第三個人：是上一則裡自己打的時間
					last := &c.Msgs[len(c.Msgs)-1]
					if last.Kind == Text {
						last.Text += "\n" + strings.Join(append([]string{lines0(m.t) + " " + m.rest}, m.more...), "\n")
						last.Text = strings.TrimSpace(last.Text)
					}
					continue
				}
				who, text = n, strings.TrimSpace(r)
			}
			add(m.t, who, text, m.more)
		}
	}
	if !head && !strings.HasPrefix(strings.ToUpper(path.Base(name)), lineHead) && !chatty(seen, len(ms)) {
		return nil // 沒有開頭、檔名也看不出來，要真的像兩個人在聊才算
	}

	if named != title && seen[title] == 0 && seen[named] > 0 { // 開頭和檔名對不上，用真的說過話的那個
		title, kind = named, kind2
	}
	switch n := len(c.People); {
	case n > 2:
		kind = groupDM
	case kind == groupDM && seen[title] > 0, kind == "" && seen[title] > 0:
		kind = aloneDM
	case kind == aloneDM && n == 2 && seen[title] == 0: // 可能是改過名字，也可能是小群組
		kind = ""
	case kind == aloneDM && seen[title] == 0:
		c.People = append(c.People, title)
	}
	c.Title, c.Type = title, kind
	if c.Title == "" {
		c.Title = "LINE 聊天"
	}
	sort.SliceStable(c.Msgs, func(a, b int) bool { return c.Msgs[a].T < c.Msgs[b].T })
	return c
}

func lines0(t int64) string { return time.UnixMilli(t).Format("15:04") }

// chatty 是大部分的話來自至少兩個都說過好幾次的人。
func chatty(seen map[string]int, all int) bool {
	n, sum := 0, 0
	for _, k := range seen {
		if k >= 3 {
			n, sum = n+1, sum+k
		}
	}
	return n >= 2 && sum*10 >= all*8
}

// lineNames 從電腦版的「名字 內容」猜出有哪些名字，長的在前面。
// 名字每次都一樣、內容每次都不同，所以每一則都一樣的開頭就是名字，裡面有空格也看得出來。
func lineNames(rests []string, title string) []string {
	var out []string
	groups := map[string][][]string{}
	for _, r := range rests {
		if title != "" && strings.HasPrefix(r, title+" ") {
			if len(out) == 0 {
				out = append(out, title)
			}
			continue
		}
		if lineTail.MatchString(r) {
			continue
		}
		if f := strings.SplitN(r, " ", 8); len(f) > 1 {
			groups[f[0]] = append(groups[f[0]], f[1:])
		}
	}
	var grow func(name string, items [][]string)
	grow = func(name string, items [][]string) {
		next, short := map[string][][]string{}, false
		for _, f := range items {
			if len(f) < 2 {
				short = true
				break
			}
			next[f[0]] = append(next[f[0]], f[1:])
		}
		ok := !short && len(items) >= 3 && len(next) <= 3
		for _, x := range next {
			ok = ok && (len(next) == 1 || len(x) >= 5)
		}
		if !ok {
			if len(items) > 1 {
				out = append(out, name)
			}
			return
		}
		for w, x := range next {
			grow(name+" "+w, x)
		}
	}
	for n, items := range groups {
		grow(n, items)
	}
	slices.SortFunc(out, func(a, b string) int { return cmp.Or(cmp.Compare(len(b), len(a)), cmp.Compare(a, b)) })
	return out
}

// ---------- 同一個聊天再匯出一次 ----------

// lineID 是第 n 個叫這個名字的聊天。只留雜湊，資料庫裡才不會多一份名字。
func lineID(title string, n int) string {
	if n > 1 {
		title += "|" + string(rune('0'+n))
	}
	return LineSource + ":" + Hash("line|"+title)
}

type lineKey struct {
	t    int64
	text string
}

// lineBook 記得有哪些 LINE 聊天，用內容來認是不是同一個：檔案裡沒有編號，名字又會改、會撞。
type lineBook struct {
	convs []*Conv
	at    map[lineKey][]int
	when  [][]int64 // 每個聊天的文字訊息時間
}

func (b *lineBook) put(c *Conv) {
	if b.at == nil {
		b.at = map[lineKey][]int{}
	}
	i := len(b.convs)
	b.convs, b.when = append(b.convs, c), append(b.when, nil)
	b.learn(i, c.Msgs)
}

func (b *lineBook) learn(i int, ms []Msg) {
	for _, m := range ms {
		if m.Kind != Text {
			continue
		}
		k := lineKey{m.T, m.Text}
		if !slices.Contains(b.at[k], i) {
			b.at[k] = append(b.at[k], i)
		}
		b.when[i] = append(b.when[i], m.T)
	}
	slices.Sort(b.when[i])
}

// within 是有幾個時間落在 ts 頭尾之間。
func within(xs, ts []int64) int {
	if len(xs) == 0 || len(ts) == 0 {
		return 0
	}
	a, _ := slices.BinarySearch(xs, ts[0])
	z, _ := slices.BinarySearch(xs, ts[len(ts)-1]+1)
	return z - a
}

// find 找出 c 是哪一個已經有的聊天，並給 c 編號；是新的就回 -1。
func (b *lineBook) find(c *Conv) int {
	var mine []int64
	hits, who := map[int]int{}, map[int]map[string]bool{}
	for _, m := range c.Msgs {
		if m.Kind != Text {
			continue
		}
		mine = append(mine, m.T)
		for _, i := range b.at[lineKey{m.T, m.Text}] {
			if hits[i]++; who[i] == nil {
				who[i] = map[string]bool{}
			}
			who[i][m.Who] = true
		}
	}
	both := func(i int) int { return min(within(mine, b.when[i]), within(b.when[i], mine)) } // 兩份都有的那段時間，各有幾則取少的
	best := -1
	for i, n := range hits { // 名字不一樣也可能是同一個。只有你說的話一樣不算，可能是同一段話傳給很多人
		if n >= 3 && n*2 >= both(i) && (len(who[i]) > 1 || b.convs[i].Title == c.Title) && (best < 0 || n > hits[best] || n == hits[best] && i < best) {
			best = i
		}
	}
	if best >= 0 {
		return best
	}
	for n := 1; ; n++ {
		id := lineID(c.Title, n)
		i := slices.IndexFunc(b.convs, func(o *Conv) bool { return o.ID == id })
		if i < 0 {
			c.ID = id
			return -1
		}
		o := b.convs[i]
		if o.Type != "" && c.Type != "" && o.Type != c.Type || both(i) >= 3 && hits[i]*2 < both(i) {
			continue // 同一段時間說的話不一樣，只是剛好同名
		}
		return i
	}
}

// follow 讓 c 接到 o：編號一樣，改過的名字換回 o 裡的，才認得出是同一則、同一個人。
func (b *lineBook) follow(c *Conv, i int) {
	o := b.convs[i]
	c.ID, c.Title = o.ID, cmp.Or(o.Title, c.Title)
	c.Type = cmp.Or(o.Type, c.Type)
	old := map[lineKey]string{}
	for _, m := range o.Msgs {
		if m.Kind == Text {
			old[lineKey{m.T, m.Text}] = m.Who
		}
	}
	votes := map[string]map[string]int{}
	for _, m := range c.Msgs {
		if w := old[lineKey{m.T, m.Text}]; w != "" && m.Kind == Text && !slices.Contains(o.People, m.Who) {
			if votes[m.Who] == nil {
				votes[m.Who] = map[string]int{}
			}
			votes[m.Who][w]++
		}
	}
	now := map[string]string{}
	for w, v := range votes {
		if x := ByCount(v)[0]; v[x] >= 2 && !slices.Contains(c.People, x) {
			now[w] = x
		}
	}
	if len(now) == 0 {
		return
	}
	for k := range c.Msgs {
		if x := now[c.Msgs[k].Who]; x != "" {
			c.Msgs[k].Who = x
		}
	}
	for k, p := range c.People {
		c.People[k] = cmp.Or(now[p], p)
	}
}

// joinLines 把同一個聊天的好幾份檔案接起來。
func joinLines(cs []*Conv) []*Conv {
	var b lineBook
	for _, c := range cs {
		i := b.find(c)
		if i < 0 {
			b.put(c)
			continue
		}
		b.follow(c, i)
		o := b.convs[i]
		for _, p := range c.People {
			if !slices.Contains(o.People, p) {
				o.People = append(o.People, p)
			}
		}
		// 同一分鐘說過幾次一樣的話，兩份取多的那份
		have := map[Msg]int{}
		for _, m := range o.Msgs {
			have[m]++
		}
		var fresh []Msg
		for _, m := range c.Msgs {
			if have[m]--; have[m] < 0 {
				fresh = append(fresh, m)
			}
		}
		b.learn(i, fresh)
		o.Msgs = append(o.Msgs, fresh...)
		sort.SliceStable(o.Msgs, func(x, y int) bool { return o.Msgs[x].T < o.Msgs[y].T })
	}
	return b.convs
}

// Rejoin 把這次讀到的 LINE 聊天接回以前匯入的 old。old 沒有訊息的是刪掉的，照名字擋住。
func (lib *Library) Rejoin(old []*Conv) {
	var b lineBook
	for _, c := range old {
		b.put(c)
	}
	for _, c := range lib.Convs {
		if c.Source != LineSource || c.known && slices.ContainsFunc(old, func(o *Conv) bool { return o.ID == c.ID }) {
			continue
		}
		if i := b.find(c); i >= 0 {
			b.follow(c, i)
		} else {
			b.put(c)
		}
	}
}

// ---------- 哪個是你 ----------

const lineVote = 1 << 20

// vote 是一對一的標題寫著對方，另一個就是你。
func (c *Conv) vote(n map[string]int) {
	if c.Type != aloneDM {
		return
	}
	for w := range n {
		if slices.Contains(c.People, w) {
			if w == c.Title {
				n[w] -= lineVote
			} else if len(c.People) == 2 {
				n[w] += lineVote
			}
		}
	}
}

// lineSure 是排第一的真的看得出來是你：有一對一可以對，或好幾個群組都只有這個人一定在。
func (lib *Library) lineSure(n map[string]int, list []string) bool {
	convs := 0
	for _, c := range lib.Convs {
		if c.Source == LineSource {
			convs++
		}
	}
	top := n[list[0]]
	return (top > lineVote/2 || convs > 1 && top == convs) && (len(list) == 1 || top > n[list[1]])
}

// self 是這個對話裡的你。改過自己名字的話，不同時候匯出的檔案會不一樣，一對一就看標題。
func (c *Conv) self(me string) string {
	if c.Source != LineSource || me == "" || c.Type != aloneDM || len(c.People) != 2 || slices.Contains(c.People, me) || !slices.Contains(c.People, c.Title) {
		return me
	}
	if c.People[0] == c.Title {
		return c.People[1]
	}
	return c.People[0]
}

// ---------- 找檔案 ----------

// attached 是別的平台匯出的資料夾裡的 .txt，那是聊天時互傳的檔案，說不定還是別人的 LINE。
func attached(name string) bool {
	for _, d := range strings.Split(strings.ToLower(path.Dir(name)), "/") {
		if d == "messages" || d == "media" || d == "files" || strings.HasSuffix(d, "_files") || strings.HasPrefix(d, "your_") {
			return true
		}
	}
	return false
}
