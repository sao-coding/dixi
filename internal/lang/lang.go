// Package lang 放分析時綁語言的詞表、句型和判斷，一種寫作語言一包。
// 統計的算法在 tone；這裡不引用 Dixi 的任何套件，各包之間也不互相引用。
// Pack 做好之後只讀不改，可以很多地方同時用。
package lang

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Feature 是一個打字習慣或比對項目。End 不是空的代表「最後一個字是它」，一則只要找一次最後一個字。
type Feature struct {
	ID   string // 固定代號，比對和存檔認它
	Name string
	Hit  func(string) bool
	End  string
}

// Mark 是封閉類別的笑法、顏文字。
type Mark struct {
	ID   string
	Name string
	Need string // 一定要有其中一個字，沒有就不用跑後面的正規表示式
	RE   *regexp.Regexp
}

// Kind 是講一件事的一種樣式。
type Kind struct {
	ID string
	RE *regexp.Regexp
}

// Situation 是聊天情境的一種。They 看對方說的，Reply 看我回的，沒有的是 nil。
type Situation struct {
	ID          string
	They, Reply *regexp.Regexp
}

// Prompt 是給 AI 的提示裡跟寫作語言有關的短句。
type Prompt struct {
	Speaking string // 「用…的樣子」，講哪裡人平常怎麼講話
	Name     string // 要它用哪種字寫
	Skill    string // 做語氣檔案時要它用哪種字寫
	// Write 是其他提示裡「用哪種字寫」的那一句。提示本身是繁體，不用特別講的那一包留空。
	Write  string
	Quotes string // 改稿時要照原樣留著的引號
	// Ask 是問不到 AI 時用的幾題，鍵是發表的地方，"" 是其他
	Ask map[string][]string
}

// Pack 是一種語言的全部規則。
type Pack struct {
	ID string

	// 打字習慣
	Features  []Feature // 說話習慣的清單，順序就是畫面和統計的順序
	LaughTail string    // 找最後一個字時，跟標點一起跳過的笑聲字
	SoloHa    bool      // 接在中文後面的單獨一個「哈」是語助詞，不當笑聲跳過
	Closed    []Mark
	EndWords  string // 句尾語氣詞，算節奏用

	// 笑聲
	LaughRun, NotLaugh *regexp.Regexp // NotLaugh 是長得像笑聲但不是的
	Laugh              string         // 含這個的詞在打字習慣裡比過了

	Asks    func(string) bool // 這一則是不是在問
	Compare []Feature         // 比對 AI 和本人回覆的項目

	// 口頭禪：沒有斷詞，這些字在頭尾的多半是切一半的
	PhraseHead  string
	PhraseTails []string

	// AI 腔的用字
	Candidates       []string // 固定候選
	Particles        string   // 單字語助詞
	CutHead, CutTail string   // 一句開頭切詞時，頭、尾是這些字的不算
	PlainPunct       string   // 大家都打的標點，不算口氣

	// 講一件事的段落
	Links       []string // 常用來接話的詞
	Kinds       []Kind
	DefaultKind string
	Link        *regexp.Regexp
	AsideAsk    string // 對方插的話裡有這些字，就是在問，不算插一句

	Situations []Situation // 聊天情境，前面的先比
	// Pet 是叫另一半的暱稱，猜哪一個對象是另一半時用；PetFirst 是每一種寫法開頭的字，先擋掉大部分訊息。
	Pet      *regexp.Regexp
	PetFirst string
	// Detail 是代筆的素材裡看得出「講得具體」的字：數字、時間、經過、心情
	Detail *regexp.Regexp
	Prompt Prompt

	Slop Slop
}

// Tail 是最後一個字，不算標點、emoji 和笑聲。
func (p *Pack) Tail(s string) string {
	for s != "" {
		r, n := utf8.DecodeLastRuneInString(s)
		if p.SoloHa && r == '哈' {
			head := s[:len(s)-n]
			if rest := strings.TrimRight(head, "哈"); rest != head { // 「哈哈」以上是笑，整串跳過
				s = rest
				continue
			}
			if q, _ := utf8.DecodeLastRuneInString(head); unicode.Is(unicode.Han, q) {
				return "哈"
			}
		}
		switch {
		case Pictograph(r) || SkinTone(r) || Regional(r) || TagRune(r) || r == 0x2B1B || strings.ContainsRune("\u200d\ufe0e\ufe0f\u20e3 \t\n\f\r!！?？。.~～…，,", r) || strings.ContainsRune(p.LaughTail, r):
			s = s[:len(s)-n]
		default:
			return s[len(s)-n:]
		}
	}
	return ""
}

// endsWith 是「最後一個字是 end」的 Feature。代號用名稱裡的那個字，簡繁寫法不同的語助詞才會是同一個。
func (p *Pack) endsWith(name, end string) Feature {
	word := strings.Trim(strings.TrimPrefix(name, "句尾"), "「」")
	return Feature{EndPrefix + word, name, func(s string) bool { return p.Tail(s) == end }, end}
}

// Probe 是一種用文字樣式認得出來的寫法。Key 用來記你自己用過幾次。
type Probe struct {
	Key, Rule string
	Weight    int
	First     string // 一定要有其中一個字才跑正規表示式
	RE        *regexp.Regexp
	Hint      string
	Say       string // 跟 AI 說「他不會這樣寫」時的名稱
}

// Count 是 s 裡出現幾次。
func (p *Probe) Count(s string) int {
	if !strings.ContainsAny(s, p.First) {
		return 0
	}
	return len(p.RE.FindAllStringIndex(s, -1))
}

// Slop 是查文章有沒有 AI 味要用的東西。
type Slop struct {
	Probes []*Probe // 句型

	Hollow      []string // 空話
	HollowHint  func(w string) string
	Buddy       []string // 裝熟的話
	BuddyHint   func(w string) string
	BuddyWeight int
	NeverBuddy  func(ws []string) string // 跟 AI 說他不會拿哪些話裝熟

	Regional     map[string]string // 別的地區的用語 → 這裡的講法
	RegionalKeys []string          // 長的先
	RegionalHint func(w string) string
	RegionalRule string
	Excuse       *regexp.Regexp // 剛好含著別的地區用語的詞，查之前先蓋掉。可以是 nil
	Foreign      string         // 不該出現的字形
	ForeignHint  func(r rune) string
	ForeignRule  string

	SwapGroups [][]string // 意思一樣的詞，一組用到三個以上就是在硬換詞
	SwapHint   func(first, now string) string

	Glue      *regexp.Regexp // 段落開頭的接話
	GlueWords []string

	Words []string // 要記你自己用過幾次的詞，由上面幾份合起來

	Head   *regexp.Regexp // 小標題
	Shield *regexp.Regexp // 程式碼、網址、引號裡的話，不拿來比句型
	Stop   *regexp.Regexp // 一句到哪裡
	Quoted *regexp.Regexp // 改稿時另外不准動的字（引號裡的話、中文數量）。可以是 nil

	// SplitContrast 看相鄰兩句是不是拆開寫的對比。size 是 a 的字數；sure 是一看就知道。
	SplitContrast func(a string, size int, b string) (split, sure bool)
	AsksReader    func(s string) bool // 結尾問讀者
	Restate       *regexp.Regexp      // 開頭把題目再講一次
	ListMark      string              // 聊天就很常用它列東西的人，一大串不算
	DashFree      int                 // 幾句用了破折號以內一律不算
	MarksRule     string

	// Fix 把標點換成這個語言的打法，回傳換了幾個。hid 是蓋住不該動的字之後的 s，長度一樣。
	Fix func(s, hid string) (string, int)

	Hints Hints
}

// Hints 是版面和節奏這幾條給 AI 的改法。
type Hints struct {
	Contrast, Emoji, List, Bold, Flat, Glue, Marks, Dash, AskReader, Restate string
	Heads                                                                    func(allow int) string
}

// sortedKeys 長的先，短視頻不要又算一次視頻。
func sortedKeys(m map[string]string) []string {
	return slices.SortedFunc(maps.Keys(m), func(a, b string) int { return cmp.Or(len(b)-len(a), strings.Compare(a, b)) })
}

// finish 把合起來的清單算好。
func (s *Slop) finish() {
	s.RegionalKeys = sortedKeys(s.Regional)
	out := slices.Concat(s.Hollow, s.Buddy, s.RegionalKeys, s.GlueWords)
	for _, g := range s.SwapGroups {
		out = append(out, g...)
	}
	slices.Sort(out)
	s.Words = slices.Compact(out)
}

// Default 是認不得的語言用的那一包。
const (
	Default = "zh-Hant"
	ZhHans  = "zh-Hans"
)

var packs = map[string]*Pack{Default: newZhHant(), ZhHans: newZhHans()}

// Get 是某一種語言的包；還沒有包的語言用 Default。
func Get(id string) *Pack {
	if p := packs[id]; p != nil {
		return p
	}
	return packs[Default]
}

// All 是全部的包，照 ID 排。
func All() (out []*Pack) {
	for _, id := range slices.Sorted(maps.Keys(packs)) {
		out = append(out, packs[id])
	}
	return out
}
