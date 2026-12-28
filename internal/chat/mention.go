package chat

import (
	"cmp"
	"encoding/json/v2"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// ---------- 移除各平台的 @標註（只用於算詞，不改訊息原文） ----------

type mentionEntry struct {
	Type string `json:"type"`
	ID   string `json:"id"`
	Name string `json:"name"`
}

// mentionsFromMore 從訊息的 More.JSON 讀出結構化的標註清單。
func mentionsFromMore(more string) []mentionEntry {
	if !strings.Contains(more, `"mentions"`) {
		return nil
	}
	var doc struct {
		Mentions []mentionEntry `json:"mentions"`
		Extra    map[string]struct {
			Mentions []mentionEntry `json:"mentions"`
		} `json:"extra"`
	}
	if json.Unmarshal([]byte(more), &doc, loose) != nil {
		return nil
	}
	if len(doc.Mentions) > 0 {
		return doc.Mentions
	}
	for _, x := range doc.Extra {
		if len(x.Mentions) > 0 {
			return x.Mentions
		}
	}
	return nil
}

// splitDiscordLabel 把 Discord 的「暱稱（帳號）」拆回暱稱與帳號；沒有括號就原樣回傳。
func splitDiscordLabel(s string) (nick, user string) {
	if i := strings.LastIndex(s, "（"); i > 0 && strings.HasSuffix(s, "）") {
		return s[:i], s[i+len("（") : len(s)-len("）")]
	}
	return s, ""
}

func asciiLower(r rune) rune {
	if r >= 'A' && r <= 'Z' {
		return r + ('a' - 'A')
	}
	return r
}

type targetSpec struct {
	text        string
	requireStop bool
	asciiFold   bool
}

// targetBucket 把候選名字依第一個字分桶（同字內由長到短排序），遇到 @ 或 # 時只需查對應那一桶，不用掃全部成員名。
type targetBucket struct {
	byFirst map[rune][]targetSpec
}

func buildTargetBucket(specs ...targetSpec) *targetBucket {
	if len(specs) == 0 {
		return nil
	}
	byFirst := map[rune][]targetSpec{}
	for _, sp := range specs {
		r, _ := utf8.DecodeRuneInString(sp.text)
		r = asciiLower(r)
		byFirst[r] = append(byFirst[r], sp)
	}
	for r, list := range byFirst {
		slices.SortFunc(list, func(a, b targetSpec) int {
			return cmp.Or(cmp.Compare(len(b.text), len(a.text)), cmp.Compare(a.text, b.text))
		})
		byFirst[r] = list
	}
	return &targetBucket{byFirst: byFirst}
}

func (tb *targetBucket) match(rest string) int {
	if tb == nil || rest == "" {
		return 0
	}
	first, _ := utf8.DecodeRuneInString(rest)
	list := tb.byFirst[asciiLower(first)]
	for _, t := range list {
		n, ok := matchTarget(rest, t.text, t.asciiFold)
		if !ok {
			continue
		}
		after := rest[n:]
		if after != "" {
			next, _ := utf8.DecodeRuneInString(after)
			lastR, _ := utf8.DecodeLastRuneInString(t.text)
			oneRune := utf8.RuneCountInString(t.text) == 1
			if (t.requireStop || oneRune) && !isMentionStop(next) {
				continue
			}
			if isASCIIWord(lastR) && isASCIIWord(next) {
				continue
			}
		}
		return n
	}
	return 0
}

// convMentioner 是單一對話用來移除標註的整理器，依第一個字分桶索引成員、身分組與頻道名稱。
type convMentioner struct {
	discord    bool
	source     string
	folk       *Folk
	atBucket   *targetBucket
	hashBucket *targetBucket
}

type MentionIndex struct {
	lib      *Library
	convs    []*Conv
	extra    []*Conv
	folk     *Folk
	initOnce sync.Once
	byConv   map[*Conv]*convMentioner
	byID     map[string]*convMentioner
	chans    map[string][]string // 每個 Discord 伺服器的頻道名稱
	fallback sync.Map            // 執行期間臨時包裝的新 *Conv 快取
}

func NewMentionIndex(lib *Library) *MentionIndex {
	if lib == nil {
		return &MentionIndex{}
	}
	return NewMentionIndexWith(lib.Convs, nil, lib.Folk, lib)
}

func NewMentionIndexWith(convs, extra []*Conv, folk *Folk, lib *Library) *MentionIndex {
	return &MentionIndex{
		lib:   lib,
		convs: convs,
		extra: extra,
		folk:  folk,
	}
}

func (ix *MentionIndex) ensureBuilt() {
	ix.initOnce.Do(func() {
		n := len(ix.convs) + len(ix.extra)
		ix.byConv = make(map[*Conv]*convMentioner, n)
		ix.byID = make(map[string]*convMentioner, n)
		ix.chans = map[string][]string{}
		chanSet := map[string]map[string]bool{}
		collectChan := func(c *Conv) {
			if c != nil && c.Server() && c.Channel != "" {
				key := cmp.Or(c.Person, c.ID0())
				if chanSet[key] == nil {
					chanSet[key] = map[string]bool{}
				}
				chanSet[key][c.Channel] = true
			}
		}
		for _, c := range ix.convs {
			collectChan(c)
		}
		for _, c := range ix.extra {
			collectChan(c)
		}
		for k, set := range chanSet {
			ix.chans[k] = sortedUniqueLong(set)
		}
		for _, c := range ix.convs {
			if c != nil {
				cm := ix.buildConv(c, ix.folk)
				ix.byConv[c] = cm
				if c.ID != "" && ix.byID[c.ID] == nil {
					ix.byID[c.ID] = cm
				}
			}
		}
		for _, c := range ix.extra {
			if c != nil && ix.byConv[c] == nil {
				cm := ix.buildConv(c, ix.folk)
				ix.byConv[c] = cm
				if c.ID != "" && ix.byID[c.ID] == nil {
					ix.byID[c.ID] = cm
				}
			}
		}
	})
}

func (ix *MentionIndex) buildConv(c *Conv, folk *Folk) *convMentioner {
	nameSet := map[string]bool{}
	add := func(s string) {
		if s = strings.TrimSpace(s); s != "" {
			nameSet[s] = true
		}
	}
	addLabel := func(s string) {
		if c.Source == DiscordSource {
			nick, user := splitDiscordLabel(s)
			add(nick)
			add(user)
			return
		}
		add(s)
	}
	for _, p := range c.People {
		addLabel(p)
	}
	for _, nick := range c.nicks {
		addLabel(nick)
	}
	if !c.Room() && c.Title != "" {
		addLabel(c.Title)
	}
	roleSet := map[string]bool{}
	if c.JSON != "" && (strings.Contains(c.JSON, `"roles"`) || strings.Contains(c.JSON, `"nick"`)) {
		var meta struct {
			Members []struct {
				Nick  string   `json:"nick"`
				Roles []string `json:"roles"`
			} `json:"members"`
		}
		if json.Unmarshal([]byte(c.JSON), &meta, loose) == nil {
			for _, m := range meta.Members {
				addLabel(m.Nick)
				for _, r := range m.Roles {
					if r = strings.TrimSpace(r); r != "" {
						roleSet[r] = true
					}
				}
			}
		}
	}
	var chans []string
	if c.Server() {
		if ix != nil && ix.chans != nil {
			chans = ix.chans[cmp.Or(c.Person, c.ID0())]
		}
		if len(chans) == 0 && c.Channel != "" {
			chans = []string{c.Channel}
		}
	}
	var atSpecs []targetSpec
	for k := range nameSet {
		atSpecs = append(atSpecs, targetSpec{text: k, requireStop: false, asciiFold: true})
	}
	for k := range roleSet {
		if !nameSet[k] {
			atSpecs = append(atSpecs, targetSpec{text: k, requireStop: true, asciiFold: true})
		}
	}
	var hashSpecs []targetSpec
	for _, ch := range chans {
		if ch = strings.TrimSpace(ch); ch != "" {
			hashSpecs = append(hashSpecs, targetSpec{text: ch, requireStop: true, asciiFold: false})
		}
	}
	return &convMentioner{
		discord:    c.Source == DiscordSource,
		source:     c.Source,
		folk:       folk,
		atBucket:   buildTargetBucket(atSpecs...),
		hashBucket: buildTargetBucket(hashSpecs...),
	}
}

func (ix *MentionIndex) convMentioner(c *Conv) *convMentioner {
	if c == nil {
		return nil
	}
	ix.ensureBuilt()
	if cm := ix.byConv[c]; cm != nil {
		return cm
	}
	if c.ID != "" {
		if cm := ix.byID[c.ID]; cm != nil {
			return cm
		}
	}
	if v, ok := ix.fallback.Load(c); ok {
		return v.(*convMentioner)
	}
	cm := ix.buildConv(c, ix.folk)
	actual, _ := ix.fallback.LoadOrStore(c, cm)
	return actual.(*convMentioner)
}

func sortedUniqueLong(set map[string]bool) []string {
	if len(set) == 0 {
		return nil
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	slices.SortFunc(out, func(a, b string) int {
		return cmp.Or(cmp.Compare(len(b), len(a)), cmp.Compare(a, b))
	})
	return out
}

func needsStrip(text string, c *Conv) bool {
	if strings.IndexByte(text, '@') >= 0 {
		return true
	}
	return c != nil && c.Source == DiscordSource && strings.IndexByte(text, '#') >= 0
}

func (ix *MentionIndex) Strip(c *Conv, m *Msg) string {
	if m == nil {
		return ""
	}
	if m.cleanSet {
		return m.wordText()
	}
	if !needsStrip(m.Text, c) {
		return m.Text
	}
	if ix == nil {
		return StripMentions(m.Text, m, c, nil)
	}
	return StripWith(m.Text, m, ix.convMentioner(c))
}

// StripMentions 是各平台共用的移除標註函式：算詞前移除 @標註與 Discord 資料包標記（不改訊息原文）。
// 後續接上 Telegram 等平台的匯入時可以直接呼叫。
func StripMentions(text string, m *Msg, c *Conv, lib *Library) string {
	if !needsStrip(text, c) {
		return text
	}
	var folk *Folk
	if lib != nil {
		folk = lib.Folk
	}
	var cm *convMentioner
	if c != nil {
		cm = (&MentionIndex{lib: lib}).buildConv(c, folk)
	} else {
		cm = &convMentioner{folk: folk}
	}
	return StripWith(text, m, cm)
}

var (
	pkgAtBucket = buildTargetBucket(
		targetSpec{text: "身分組", requireStop: false, asciiFold: false},
		targetSpec{text: "某人", requireStop: false, asciiFold: false},
	)
	pkgHashBucket = buildTargetBucket(
		targetSpec{text: "頻道", requireStop: true, asciiFold: false},
	)
	globalAtBucket = buildTargetBucket(
		targetSpec{text: "everyone", requireStop: false, asciiFold: true},
		targetSpec{text: "所有人", requireStop: false, asciiFold: true},
		targetSpec{text: "here", requireStop: false, asciiFold: true},
		targetSpec{text: "all", requireStop: false, asciiFold: true},
	)
)

func StripWith(text string, m *Msg, cm *convMentioner) string {
	hasAt := strings.IndexByte(text, '@') >= 0
	discord := cm == nil || cm.discord
	hasHash := discord && strings.IndexByte(text, '#') >= 0
	if !hasAt && !hasHash {
		return text
	}
	s := text

	// 1. 優先用訊息 JSON 裡結構化的 mentions
	if m != nil && m.More != nil && strings.Contains(m.More.JSON, `"mentions"`) {
		if entries := mentionsFromMore(m.More.JSON); len(entries) > 0 {
			var atSpecs, chSpecs []targetSpec
			seenAt, seenCh := map[string]bool{}, map[string]bool{}
			addAt := func(name string) {
				if name != "" && !seenAt[name] {
					seenAt[name] = true
					atSpecs = append(atSpecs, targetSpec{text: name, requireStop: false, asciiFold: true})
				}
			}
			for _, e := range entries {
				switch e.Type {
				case "channel":
					if e.Name != "" && !seenCh[e.Name] {
						seenCh[e.Name] = true
						chSpecs = append(chSpecs, targetSpec{text: e.Name, requireStop: true, asciiFold: false})
					}
				default:
					addAt(e.Name)
					if e.ID != "" && cm != nil && cm.folk != nil {
						if who := cm.folk.Name(cm.source, e.ID); who != "" {
							nick, user := splitDiscordLabel(who)
							addAt(nick)
							addAt(user)
						}
					}
				}
			}
			if len(atSpecs) > 0 && strings.IndexByte(s, '@') >= 0 {
				s = stripBucketOnly(s, '@', buildTargetBucket(atSpecs...))
			}
			if len(chSpecs) > 0 && strings.IndexByte(s, '#') >= 0 {
				s = stripBucketOnly(s, '#', buildTargetBucket(chSpecs...))
			}
		}
	}

	// 2. 單次掃描 @ 位置：依序查系統／全體標註、對話成員／身分組、以及 fallback @名字/@username
	if strings.IndexByte(s, '@') >= 0 {
		var memberAt *targetBucket
		if cm != nil {
			memberAt = cm.atBucket
		}
		s = stripAtPass(s, discord, memberAt)
	}

	// 3. 單次掃描 Discord # 位置：系統 #頻道 與伺服器頻道名稱
	if discord && strings.IndexByte(s, '#') >= 0 {
		var chanHash *targetBucket
		if cm != nil {
			chanHash = cm.hashBucket
		}
		s = stripHashPass(s, chanHash)
	}
	return s
}

func stripBucketOnly(s string, prefix byte, bucket *targetBucket) string {
	if bucket == nil {
		return s
	}
	var b strings.Builder
	wrote := false
	last := 0
	for i := 0; i < len(s); {
		off := strings.IndexByte(s[i:], prefix)
		if off < 0 {
			break
		}
		i += off
		if !validMentionStart(s, i, prefix) {
			i++
			continue
		}
		n := bucket.match(s[i+1:])
		if n == 0 {
			i++
			continue
		}
		if !wrote {
			b.Grow(len(s))
			wrote = true
		}
		b.WriteString(s[last:i])
		b.WriteByte(' ')
		i += 1 + n
		last = i
	}
	if !wrote {
		return s
	}
	b.WriteString(s[last:])
	return b.String()
}

func stripAtPass(s string, discord bool, memberAt *targetBucket) string {
	var b strings.Builder
	wrote := false
	last := 0
	for i := 0; i < len(s); {
		off := strings.IndexByte(s[i:], '@')
		if off < 0 {
			break
		}
		i += off
		if !validMentionStart(s, i, '@') {
			i++
			continue
		}
		rest := s[i+1:]
		var hitLen int
		if discord {
			if n := pkgAtBucket.match(rest); n > 0 {
				hitLen = 1 + n
			}
		}
		if hitLen == 0 {
			if n := globalAtBucket.match(rest); n > 0 {
				hitLen = 1 + n
			}
		}
		if hitLen == 0 && memberAt != nil {
			if n := memberAt.match(rest); n > 0 {
				hitLen = 1 + n
			}
		}
		if hitLen == 0 {
			hitLen = fallbackAtLen(s, i)
		}
		if hitLen == 0 {
			i++
			continue
		}
		if !wrote {
			b.Grow(len(s))
			wrote = true
		}
		b.WriteString(s[last:i])
		b.WriteByte(' ')
		i += hitLen
		last = i
	}
	if !wrote {
		return s
	}
	b.WriteString(s[last:])
	return b.String()
}

func stripHashPass(s string, chanHash *targetBucket) string {
	var b strings.Builder
	wrote := false
	last := 0
	for i := 0; i < len(s); {
		off := strings.IndexByte(s[i:], '#')
		if off < 0 {
			break
		}
		i += off
		if !validMentionStart(s, i, '#') {
			i++
			continue
		}
		rest := s[i+1:]
		n := pkgHashBucket.match(rest)
		if n == 0 && chanHash != nil {
			n = chanHash.match(rest)
		}
		if n == 0 {
			i++
			continue
		}
		if !wrote {
			b.Grow(len(s))
			wrote = true
		}
		b.WriteString(s[last:i])
		b.WriteByte(' ')
		i += 1 + n
		last = i
	}
	if !wrote {
		return s
	}
	b.WriteString(s[last:])
	return b.String()
}

func isASCIIWord(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_'
}

func validMentionStart(s string, i int, prefix byte) bool {
	if i == 0 {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(s[:i])
	if prefix == '#' {
		return !isASCIIWord(r) && r != '&' && r != '#'
	}
	// email 的 local-part 緊接在 @ 前面，不當成標註
	return !isASCIIWord(r) && r != '.' && r != '+' && r != '-'
}

func isMentionStop(r rune) bool {
	return unicode.IsSpace(r) || strings.ContainsRune(",，。！？!?、：；「」『』()（）[]【】<>\"'“”‘’~～…@#", r)
}

func matchTarget(rest, target string, asciiFold bool) (matchedLen int, ok bool) {
	if len(rest) < len(target) {
		return 0, false
	}
	if strings.HasPrefix(rest, target) {
		return len(target), true
	}
	if !asciiFold {
		return 0, false
	}
	// 逐 rune 比對並忽略 ASCII 大小寫，避免非 ASCII 小寫後位元組長度不同
	i, j := 0, 0
	for j < len(target) {
		if i >= len(rest) {
			return 0, false
		}
		r1, n1 := utf8.DecodeRuneInString(rest[i:])
		r2, n2 := utf8.DecodeRuneInString(target[j:])
		if r1 != r2 && asciiLower(r1) != asciiLower(r2) {
			return 0, false
		}
		i, j = i+n1, j+n2
	}
	return i, true
}

func fallbackAtLen(s string, atIdx int) int {
	j := atIdx + 1
	if j >= len(s) {
		return 0
	}
	r, n := utf8.DecodeRuneInString(s[j:])
	if isMentionStop(r) {
		return 0
	}
	if isASCIIWord(r) {
		// ASCII username（例如 Telegram @alice_123）：只吃到英數底線與非結尾的點
		for j < len(s) {
			c, sz := utf8.DecodeRuneInString(s[j:])
			if isASCIIWord(c) {
				j += sz
				continue
			}
			if c == '.' && j+sz < len(s) {
				next, _ := utf8.DecodeRuneInString(s[j+sz:])
				if isASCIIWord(next) {
					j += sz
					continue
				}
			}
			break
		}
		return j - atIdx
	}
	j += n
	for j < len(s) {
		c, sz := utf8.DecodeRuneInString(s[j:])
		if isMentionStop(c) {
			break
		}
		j += sz
	}
	return j - atIdx
}

// extractAtTokens 取出訊息裡像 @名字 的標註片段（排除 email），供建立詞表過濾名單。
func extractAtTokens(s string) []string {
	if strings.IndexByte(s, '@') < 0 {
		return nil
	}
	var out []string
	for i := 0; i < len(s); {
		off := strings.IndexByte(s[i:], '@')
		if off < 0 {
			break
		}
		i += off
		if !validMentionStart(s, i, '@') {
			i++
			continue
		}
		n := fallbackAtLen(s, i)
		if n == 0 {
			i++
			continue
		}
		if tok := s[i+1 : i+n]; utf8.RuneCountInString(tok) >= 2 {
			out = append(out, tok)
		}
		i += n
	}
	return out
}

// promoteMentions 把 Meta／加密聊天裡如果存在的 mentions 欄位整理成標準格式。
func promoteMentions(raw any) []any {
	list, _ := raw.([]any)
	var out []any
	for _, item := range list {
		switch x := item.(type) {
		case string:
			if x = strings.TrimSpace(x); x != "" {
				out = append(out, object{"type": "person", "name": x})
			}
		case object:
			name, _ := x["name"].(string)
			id, _ := x["id"].(string)
			if name = strings.TrimSpace(name); name != "" || id != "" {
				p := fields{"type": cmp.Or(asStr(x["type"]), "person")}
				p.put("id", id)
				p.put("name", name)
				out = append(out, object(p))
			}
		}
	}
	return out
}

func asStr(v any) string {
	s, _ := v.(string)
	return s
}
