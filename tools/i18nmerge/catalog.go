package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/egoist/mygo/i18n"
)

const source = "zh-Hant"

var langs = []string{source, "zh-Hans", "en"}

// owns 是每一組的鍵用什麼開頭。開頭後面要接大寫字母，所以 year 和 years 不會搞混。
var owns = map[string][]string{
	"base":   {"ui", "unit", "chart", "hours", "media", "name", "err", "lang"},
	"shell":  {"shell", "nav", "import", "talk", "privacy", "settings", "guide", "mask", "ai"},
	"tone":   {"tone", "pace", "weeks", "years", "file"},
	"chat":   {"app", "chat", "write", "place", "quiz"},
	"people": {"people", "mate", "twin", "room", "alone", "journey", "topic"},
	"review": {"review"},
	"card":   {"card", "server", "find", "export", "mute"},
}

func owner(key string) string {
	if strings.HasPrefix(key, "mygo.") { // 改 MyGo 自己的字
		return "base"
	}
	for g, ps := range owns {
		for _, p := range ps {
			if rest, ok := strings.CutPrefix(key, p); ok && rest != "" && rest[0] >= 'A' && rest[0] <= 'Z' {
				return g
			}
		}
	}
	return ""
}

// catalog 是一種語言的每一句。@ 開頭的是說明，值是物件。
type catalog map[string]json.RawMessage

type set map[string]catalog

func readSet(dir, prefix string) (set, error) {
	out := set{}
	for _, l := range langs {
		p := filepath.Join(dir, prefix+l+".json")
		b, err := os.ReadFile(p)
		if errors.Is(err, fs.ErrNotExist) && prefix == "" {
			out[l] = catalog{}
			continue
		}
		if err != nil {
			return nil, err
		}
		c, err := parse(b)
		if err != nil {
			return nil, fmt.Errorf("%s：%w", p, err)
		}
		out[l] = c
	}
	return out, nil
}

// parse 讀一個檔案。同一個鍵寫兩次時 encoding/json 會默默留下後面那個，所以要自己看。
func parse(b []byte) (catalog, error) {
	d := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(b, []byte("\ufeff"))))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil, fmt.Errorf("最外層要是 { }：%v", err)
	}
	out := catalog{}
	for d.More() {
		t, err := d.Token()
		if err != nil {
			return nil, err
		}
		k := t.(string)
		var v json.RawMessage
		if err := d.Decode(&v); err != nil {
			return nil, fmt.Errorf("%s：%w", k, err)
		}
		if k == "@@locale" {
			continue
		}
		if _, ok := out[k]; ok {
			return nil, fmt.Errorf("%s 寫了兩次", k)
		}
		out[k] = v
	}
	_, err := d.Token()
	return out, err
}

func (c catalog) keys() (out []string) {
	for k := range c {
		if k[0] != '@' {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

func (c catalog) text(k string) (string, error) {
	var s string
	err := json.Unmarshal(c[k], &s)
	return s, err
}

// json 照字母排，說明放在它那一句的下面。
func (c catalog) json(lang string) []byte {
	var ks []string
	for k := range c {
		ks = append(ks, k)
	}
	slices.SortFunc(ks, func(a, b string) int {
		if x := strings.Compare(strings.TrimPrefix(a, "@"), strings.TrimPrefix(b, "@")); x != 0 {
			return x
		}
		return strings.Compare(b, a)
	})
	var w bytes.Buffer
	fmt.Fprintf(&w, "{\n  \"@@locale\": %q", lang)
	for _, k := range ks {
		w.WriteString(",\n  ")
		w.Write(plain(k))
		w.WriteString(": ")
		var s string
		if json.Unmarshal(c[k], &s) == nil {
			w.Write(plain(s))
			continue
		}
		json.Indent(&w, c[k], "  ", "  ")
	}
	w.WriteString("\n}\n")
	return w.Bytes()
}

func plain(s string) []byte {
	var w bytes.Buffer
	e := json.NewEncoder(&w)
	e.SetEscapeHTML(false)
	e.Encode(s)
	return bytes.TrimSpace(w.Bytes())
}

// take 把一組原本的句子全部換成片段檔裡的，所以改名、刪掉的不會留在 locales/。
func (all set) take(group string, part set) error {
	if owns[group] == nil {
		return fmt.Errorf("沒有「%s」這一組，組名和開頭寫在 tools/i18nmerge/catalog.go 的 owns", group)
	}
	for _, l := range langs {
		for k := range part[l] {
			if g := owner(strings.TrimPrefix(k, "@")); g != group {
				return fmt.Errorf("%s.%s.json 的 %s 不是這一組的，開頭只能用 %s，後面接大寫字母", group, l, k, strings.Join(owns[group], "、"))
			}
		}
		for k := range all[l] {
			if owner(strings.TrimPrefix(k, "@")) == group {
				delete(all[l], k)
			}
		}
		for k, v := range part[l] {
			all[l][k] = v
		}
	}
	return nil
}

// check 看三種語言對不對得上。bad 一定要改，warn 看一下就好。
func (all set) check() (bad, warn []string) {
	no := func(l, k, f string, a ...any) { bad = append(bad, l+" "+k+"："+fmt.Sprintf(f, a...)) }
	funcs := map[string]string{}
	for _, k := range all[source].keys() {
		f := strings.ToUpper(k[:1]) + k[1:]
		if o := funcs[f]; o != "" {
			no(source, k, "跟 %s 會變成同一個函式", o)
		}
		funcs[f] = k
	}
	for _, l := range langs {
		for k := range all[l] {
			switch b := strings.TrimPrefix(k, "@"); {
			case all[source][b] == nil:
				no(l, k, "繁中沒有這一句")
			case k[0] == '@' && l != source:
				no(l, k, "說明只寫在繁中")
			case owner(b) == "":
				no(l, k, "開頭不是任何一組的")
			}
		}
		for _, k := range all[source].keys() {
			if all[l][k] == nil {
				no(l, k, "漏了這一句")
				continue
			}
			s, err := all[l].text(k)
			if err != nil {
				no(l, k, "值要是字串")
				continue
			}
			m, err := i18n.ParseMessage(s)
			if err != nil {
				no(l, k, "寫法不對，%v", err)
				continue
			}
			if s == "" && l == source {
				no(l, k, "是空的")
			} else if s == "" {
				warn = append(warn, l+" "+k+"：是空的，不是故意的就要補")
			}
			for _, x := range style(l, s) {
				no(l, k, "%s", x)
			}
			base := m
			if l != source {
				t, _ := all[source].text(k)
				if base, err = i18n.ParseMessage(t); err != nil {
					continue
				}
			}
			for _, a := range base.Args() {
				if !slices.ContainsFunc(m.Args(), func(x i18n.Arg) bool { return x.Name == a.Name }) {
					no(l, k, "少了 {%s}", a.Name)
				}
			}
			for _, a := range m.Args() {
				i := slices.IndexFunc(base.Args(), func(x i18n.Arg) bool { return x.Name == a.Name })
				if i < 0 {
					no(l, k, "多了 {%s}", a.Name)
					continue
				}
				cs := m.Cases(a.Name)
				switch from := base.Args()[i]; {
				case kind(a.Kind) != kind(from.Kind) && a.Kind != "":
					no(l, k, "{%s} 在繁中不是這種，繁中也要寫成 {%s, number} 或一樣的 select", a.Name, a.Name)
				case a.Kind == "plural" && l == "en" && !slices.Contains(cs, "one") && !slices.Contains(cs, "=1"):
					no(l, k, "{%s} 沒有寫一個的時候（one）", a.Name)
				case a.Kind == "select" && from.Kind == "select" && len(cs) != len(base.Cases(a.Name)):
					warn = append(warn, l+" "+k+"："+fmt.Sprintf("{%s} 的選項跟繁中不一樣多", a.Name))
				}
				if a.Kind != "" && strings.Contains(strings.ToLower(a.Name), "year") && kind(a.Kind) == "number" && !strings.Contains(s, "group-off") {
					no(l, k, "{%s} 會變成 2,025。年份請用字串傳進來", a.Name)
				}
			}
		}
	}
	slices.Sort(bad)
	slices.Sort(warn)
	return bad, warn
}

func kind(k string) string {
	if k == "plural" || k == "selectordinal" {
		return "number"
	}
	return k
}

// 简中不是把繁中轉成簡體就好，這些是漏掉的台灣說法，後面是該用的。
var taiwan = [][2]string{
	{"讯息", "消息"}, {"资料夹", "文件夹"}, {"档案", "文件"}, {"档名", "文件名"}, {"预设", "默认"}, {"汇出", "导出"}, {"汇入", "导入"},
	{"设定", "设置"}, {"储存", "保存"}, {"影片", "视频"}, {"软体", "软件"}, {"程式", "程序"}, {"网路", "网络"}, {"萤幕", "屏幕"}, {"滑鼠", "鼠标"},
	{"电脑版的", "电脑端的"}, {"贴图", "表情包"}, {"伺服器", "服务器"}, {"连结", "链接"}, {"帐号", "账号"}, {"搜寻", "搜索"}, {"剪贴簿", "剪贴板"},
	{"点选", "点击"}, {"视窗", "窗口"}, {"使用者", "用户"}, {"硬碟", "硬盘"}, {"随身碟", "U 盘"}, {"资讯", "信息"}, {"隐私权", "隐私"}, {"登入", "登录"}, {"群组", "群聊"},
	{"复原", "撤销"}, {"相片", "照片"}, {"专案", "项目"}, {"部落格", "博客"}, {"荧幕", "屏幕"},
}

// 常用、簡體又一定不一樣的字。漏轉的多半會踩到其中一個。
const traditional = "們個來說話對這還沒過時間點見關開會從後讓誰麼樣種應該實現發場題選擇單雙邊長門問聞無為與給請讀寫聽錄檔體覺歡愛親戀聯絡網頁圖標號碼數據運動顏淺舊藍綠紅黃檢權遠連結週買賣幾條張隻歲歷轉換繼續終於華齊兒習慣類觀緊夠訊設預測試貼傳統計資項頭頻靜態劃線"

func style(lang, s string) (out []string) {
	switch lang {
	case "zh-Hans":
		for _, x := range taiwan {
			if strings.Contains(s, x[0]) {
				out = append(out, "「"+x[0]+"」大陆說「"+x[1]+"」")
			}
		}
		for _, c := range s {
			if strings.ContainsRune(traditional, c) {
				out = append(out, "還有繁體字「"+string(c)+"」")
			}
		}
	case "en":
		for _, c := range s {
			if unicode.In(c, unicode.Han, unicode.Bopomofo) && !quoted(s, c) {
				out = append(out, "還有中文「"+string(c)+"」。真的要舉中文的例子，前後加 “ ”")
				break
			}
			if strings.ContainsRune("，。：；？！（）、「」", c) {
				out = append(out, "還有中文標點「"+string(c)+"」")
				break
			}
		}
	}
	return out
}

// quoted 是這個中文字在英文的引號裡，那是在舉例。
func quoted(s string, c rune) bool {
	in := false
	for _, x := range s {
		switch x {
		case '“':
			in = true
		case '”':
			in = false
		case c:
			if !in {
				return false
			}
		}
	}
	return true
}
