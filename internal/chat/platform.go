package chat

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"dixi/internal/chatfile"
)

// 要支援新的平台：加一個檔案，寫好下面這個介面，再到 init 加一行。
// 名稱、下載教學、檔名長怎樣都從 About 來，畫面和指令不用改。

func init() {
	platforms = []Platform{metaExport{}, sealedExport{}, lineExport{}, discordPackage{}, discordExport{}, chatExport{".json"}, chatExport{".jsonl"}} // 也是畫面上的順序
	for _, x := range Sources() {
		infos[x.ID] = x
	}
	ErrNoChats = errors.New("這裡面找不到 " + Join(appNames(), "或") + " 的聊天紀錄。" + hints())
}

var (
	platforms []Platform
	infos     = map[string]Info{}
)

// Platform 是一種聊天匯出檔。
type Platform interface {
	About() About
	Match(*Entry) bool // 認不認得這個檔案。副檔名已經先看過了
	Read(*Entry) *Part // 讀進來，沒有東西就是 nil。會同時讀很多個檔案，不要改到共用的東西
}

// joiner 是檔案裡沒有對話編號的平台，要自己把同一個對話的好幾份檔案接起來。
type joiner interface{ Join([]*Conv) []*Conv }

// skipper 是檔案裡有很大、又跟聊天無關的東西，連打開都不要。
type skipper interface{ Skip(name string) bool }

// Part 是從一個檔案讀到的。
type Part struct {
	Conv     *Conv // 沒有可以用的訊息就是 nil。ID 一樣的會接在一起
	Accounts []Account
	Names    []string // 只拿來認的人名
	Self     string   // 檔案有寫哪個帳號是你，帳號編號
	pack     *pack    // 見 joinPacks

	// 一個檔案裡有很多聊天的（dixi-chat）才有
	Convs []*Conv
	Me    map[string]string          // 檔案裡寫了哪個是你：來源 → 名字或 ByID
	Keys  map[*Conv]chatfile.ChatKey // 拿來認是不是以前匯入過的聊天，見 Library.Keys
	Bad   int                        // 有幾個地方壞掉讀不出來
	Err   error                      // 認得這個檔案，但是打不開
}

// About 是一個平台的介紹。
type About struct {
	Sources []Info
	Ext     string         // 副檔名，例如 .json。不只一種就用空白分開
	Alone   string         // 可以直接選一個檔案，不用整個資料夾或 zip。寫在選檔案的視窗，例如「LINE 的 txt」
	File    *regexp.Regexp // 下載下來的檔名長怎樣，用來在「下載」資料夾裡找
	Peek    bool           // Match 只看開頭就好。不是的話，找檔案時只看副檔名，不打開
	Guide   *Guide         // 怎麼下載，沒有就不教
	Hint    string         // 找不到紀錄時多說一句
	Fields  string         // 訊息裡認得的欄位，見 Unknown
}

// Info 是一種來源（Conv.Source）。一個平台可以有好幾種，例如 Messenger 加密前後是兩種。
type Info struct {
	ID, Name string
	App      string // 哪個平台，也是 dixi-chat 格式的平台代號
	Note     string // 列出支援哪些平台時，寫在名稱後面
	Ask      bool   // 看不出哪個是你，要問
	Unit     string // 一個對話叫什麼
	Single   bool   // 一次只匯出一個聊天，最後一則不代表是哪天匯出的，有沒有紀錄也不能互相比
	MeLast   bool   // 名單的最後一個是你
}

// Guide 是怎麼下載聊天紀錄。Tab 一樣的寫在同一頁。
type Guide struct {
	Tab   string
	Name  string // 同一個平台有好幾種下載方法時，這一種叫什麼
	Brief string // 選哪一種之前要知道的一句話
	Warn  string // 做之前一定要先看到的
	Steps []string
	Notes []Note
	Link  Web
}

type Note struct {
	Title, Text string
	Link        Web // 可以沒有
}

type Web struct{ Text, URL string }

// InfoOf 查一種來源。沒登記的（例如從 dixi-chat 檔案來的別的平台）用它自己的代號當名稱。
func InfoOf(source string) Info {
	if x, ok := infos[source]; ok {
		return x
	}
	return otherInfo(source)
}

func SourceName(source string) string { return InfoOf(source).Name }

// AppName 是平台的名稱，加密前後都叫 Messenger。
func AppName(source string) string { return SourceName(InfoOf(source).App) }

// Sources 是登記過的所有來源，照畫面上的順序。
func Sources() (out []Info) {
	for _, p := range platforms {
		for _, x := range p.About().Sources { // 同一種來源可以有兩種檔案，例如 Discord
			if !slices.ContainsFunc(out, func(o Info) bool { return o.ID == x.ID }) {
				out = append(out, x)
			}
		}
	}
	return out
}

// Apps 是支援的平台，每個一筆。
func Apps() []Info {
	return slices.DeleteFunc(Sources(), func(x Info) bool { return x.ID != x.App })
}

func appNames() (out []string) {
	for _, x := range Apps() {
		out = append(out, x.Name)
	}
	return out
}

func hints() (s string) {
	for _, p := range platforms {
		s += p.About().Hint
	}
	return s
}

// Join 把名稱接成「甲、乙 和 丙」。
func Join(names []string, and string) string {
	n := len(names) - 1
	if n < 1 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:n], "、") + " " + and + " " + names[n]
}

// Guides 是下載教學，一頁一個。Tab 一樣但有 Name 的，是同一個平台的另一種下載方法。
func Guides() (out []Guide) {
	for _, p := range platforms {
		g := p.About().Guide
		if g == nil {
			continue
		}
		if i := slices.IndexFunc(out, func(x Guide) bool { return x.Tab == g.Tab }); i >= 0 && g.Name == "" {
			out[i].Notes = append(slices.Clone(out[i].Notes), g.Notes...)
			continue
		}
		out = append(out, *g)
	}
	return out
}

// FileTypes 是可以直接選的檔案，label 寫在選檔案的視窗上。
func FileTypes() (label string, exts []string) {
	label, exts = "zip", []string{"zip"}
	for _, p := range platforms {
		if a := p.About(); a.Alone != "" {
			label, exts = label+"、"+a.Alone, append(exts, strings.TrimPrefix(a.Ext, "."))
		}
	}
	return label, exts
}

// AppOf 從檔名猜是哪個平台的匯出，猜不出來就是空的。
func AppOf(file string) string {
	name := strings.ToLower(filepath.Base(file))
	if exchanged.MatchString(name) { // 裡面可以是任何平台
		return ""
	}
	for _, x := range Sources() { // 開頭就寫著平台的最準
		if strings.HasPrefix(name, x.ID) {
			return x.App
		}
	}
	for _, p := range platforms {
		if a := p.About(); len(a.Sources) > 0 && a.File.MatchString(name) {
			return a.Sources[0].App
		}
	}
	return ""
}

// ---------- 一個檔案 ----------

// Entry 是匯出檔裡的一個檔案，要用到才會打開。
type Entry struct {
	Name   string // 在資料夾或 zip 裡的位置
	Full   string // 連同選的那個資料夾，只拿來猜是哪個平台，不要存起來
	Picked bool   // 使用者直接選了這個檔案

	fsys fs.FS
	body []byte
	bad  bool
	top  map[string]jsontext.Value
}

// Bytes 是整個檔案的內容，讀不到就是空的。
func (f *Entry) Bytes() []byte {
	if f.body == nil && !f.bad {
		var err error
		f.body, err = fs.ReadFile(f.fsys, f.Name)
		f.bad = err != nil
	}
	return f.body
}

// Head 是開頭的 4096 個位元組。
func (f *Entry) Head() []byte {
	if f.body != nil {
		return f.body[:min(len(f.body), 4096)]
	}
	r, err := f.fsys.Open(f.Name)
	if err != nil {
		return nil
	}
	defer r.Close()
	b, n := make([]byte, 4096), 0
	for n < len(b) {
		k, err := r.Read(b[n:])
		if n += k; err != nil {
			break
		}
	}
	return b[:n]
}

// Top 是 JSON 最外層的欄位，裡面還沒有解開。不是 JSON 物件就是空的。
func (f *Entry) Top() map[string]jsontext.Value {
	if f.top == nil {
		if f.top = topLevel(f.Bytes()); f.top == nil {
			f.top = map[string]jsontext.Value{}
		}
	}
	return f.top
}

// Get 解開最外層的一個欄位。沒有這個欄位也算成功。
func (f *Entry) Get(name string, v any) bool {
	b := f.Top()[name]
	return b == nil || json.Unmarshal(b, v, loose) == nil
}

// loose 跟以前一樣：壞掉的字和重複的欄位不會讓整個檔案讀不進來。
var loose = json.JoinOptions(jsontext.AllowInvalidUTF8(true), jsontext.AllowDuplicateNames(true))

// topLevel 只切開最外層，不看裡面對不對，解開時自然會發現。檔案常常有好幾 MB，這樣認平台時不用整個解析一次。
func topLevel(b []byte) map[string]jsontext.Value {
	i := 0
	space := func() {
		for i < len(b) && (b[i] == ' ' || b[i] == '\n' || b[i] == '\r' || b[i] == '\t') {
			i++
		}
	}
	quoted := func() bool { // 停在結尾的引號後面
		for i++; i < len(b); i++ {
			switch b[i] {
			case '\\':
				i++
			case '"':
				i++
				return true
			}
		}
		return false
	}
	if space(); i >= len(b) || b[i] != '{' {
		return nil
	}
	i++
	out := map[string]jsontext.Value{}
	for {
		if space(); i < len(b) && b[i] == '}' && len(out) == 0 {
			i++
			break
		}
		at := i
		if i >= len(b) || b[i] != '"' || !quoted() {
			return nil
		}
		key := string(b[at+1 : i-1])
		if space(); i >= len(b) || b[i] != ':' {
			return nil
		}
		i++
		space()
		at = i
		for deep := 0; i < len(b); {
			c := b[i]
			if c == '"' {
				if !quoted() {
					return nil
				}
				continue
			}
			if deep == 0 && (c == ',' || c == '}') {
				break
			}
			if c == '{' || c == '[' {
				deep++
			} else if c == '}' || c == ']' {
				deep--
			}
			i++
		}
		if i >= len(b) || i == at {
			return nil
		}
		out[key] = jsontext.Value(bytes.TrimSpace(b[at:i]))
		i++
		if b[i-1] == '}' {
			break
		}
	}
	if space(); i < len(b) {
		return nil
	}
	return out
}

// ---------- 整理成 dixi-chat 的欄位 ----------

// skip 是認得、但沒有用的欄位。
type skip struct{}

func (*skip) UnmarshalJSONFrom(d *jsontext.Decoder) error { return d.SkipValue() }

type object = map[string]any

// tidy 解開一段原本的資料，去掉沒有內容的（null、false、空的字和清單）。都沒有就是 nil。
func tidy(v jsontext.Value, fix func(string) string) any {
	var x any
	if len(v) == 0 || json.Unmarshal(v, &x, loose) != nil {
		return nil
	}
	return trim("", x, fix)
}

var (
	placeKey = regexp.MustCompile(`(?i)(ur[li]|path)$`)
	onDisk   = regexp.MustCompile(`(?i)^(?:[a-z]:[\\/]|\\\\|file:|/(?:users|home|mnt|media|volumes|tmp|var)/)`)
)

func trim(key string, x any, fix func(string) string) any {
	switch x := x.(type) {
	case bool:
		if !x {
			return nil
		}
	case string:
		if x == "" {
			return nil
		}
		if fix != nil {
			x = fix(x)
		}
		if placeKey.MatchString(key) && onDisk.MatchString(x) { // 匯出工具寫的電腦上的位置，換了電腦就沒有用，還會有使用者的名字
			x = x[strings.LastIndexAny(x, `/\`)+1:]
		}
		return x
	case []any:
		out := x[:0]
		for _, v := range x {
			if v = trim(key, v, fix); v != nil {
				out = append(out, v)
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	case object:
		for k, v := range x {
			if v = trim(k, v, fix); v != nil {
				x[k] = v
			} else {
				delete(x, k)
			}
		}
		if len(x) == 0 {
			return nil
		}
	case nil:
		return nil
	}
	return x
}

// put 有東西才放進去。
func (o fields) put(key string, v any) {
	switch v := v.(type) {
	case nil:
		return
	case string:
		if v == "" {
			return
		}
	case []any:
		if len(v) == 0 {
			return
		}
	case object:
		if len(v) == 0 {
			return
		}
	}
	o[key] = v
}

type fields object

// text 寫成 JSON。extra 是平台專用的，放在 extra.<app> 底下。
func (o fields) text(app string, extra any) string {
	if x, ok := extra.(object); ok && len(x) > 0 {
		o["extra"] = object{app: x}
	}
	if len(o) == 0 {
		return ""
	}
	b, err := json.Marshal(object(o), json.Deterministic(true), jsontext.AllowInvalidUTF8(true))
	if err != nil {
		return ""
	}
	return string(b)
}

// mediaType 從檔名看是哪一種東西，用 dixi-chat 的說法。
func mediaType(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".heic", ".gif", ".bmp", ".avif":
		return "photo"
	case ".mp4", ".mov", ".webm", ".mkv", ".avi":
		return "video"
	case ".mp3", ".wav", ".ogg", ".aac", ".m4a", ".opus", ".flac":
		return "audio"
	}
	return "file"
}
