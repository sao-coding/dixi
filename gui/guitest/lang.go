package guitest

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

	"dixi/gui/say"

	"github.com/egoist/mygo/ui"
)

// 用別種語言跑整套測試：TONE_LANG=en 或 zh-Hans。測試裡寫的都是繁中，按鈕和文字會照 locales/ 換成那種語言再找。
// 對畫面字句的檢查（Error、Errorf）這時只記下來、不算失敗：句子怎麼說由繁中那一次來把關，
// 別種語言要看的是每一頁都走得到、不會當掉，還有截圖。

const HomeLang = "zh-Hant"

func Lang() string { return cmp.Or(os.Getenv("TONE_LANG"), HomeLang) }

func atHome() bool { return Lang() == HomeLang }

// OnlyZh 給直接比對繁中句子的測試用，別種語言跳過。
func OnlyZh(t testing.TB) {
	t.Helper()
	if !atHome() {
		t.Skip("只比對繁中的句子")
	}
}

func (r *Rig) Errorf(f string, a ...any) {
	r.Helper()
	if atHome() {
		r.T.Errorf(f, a...)
	} else {
		r.T.Logf(f, a...)
	}
}

func (r *Rig) Error(a ...any) {
	r.Helper()
	if atHome() {
		r.T.Error(a...)
	} else {
		r.T.Log(a...)
	}
}

// tester 是 ui.Tester，找字的時候認得繁中的說法。
type tester struct{ *ui.Tester }

func NewTester(view func(), w, h float32) tester {
	tt := ui.NewTester(view, w, h)
	tt.SetLocale(Lang())
	return tester{tt}
}

// each 拿畫面上每個可能是 s 的字去試，直到有一個成功。
func (t tester) each(s string, try func(string) bool) bool {
	if try(s) {
		return true
	}
	if atHome() {
		return false
	}
	seen := false // 畫面上有一字不差的那一個（只是還按不到），就不要拿差不多的頂替
	for _, re := range inLang(s, false, true) {
		if seen && strings.Contains(re.String(), ".*") {
			continue
		}
		for _, x := range t.Texts() {
			if !re.MatchString(x) {
				continue
			}
			if try(x) {
				return true
			}
			seen = seen || !strings.Contains(re.String(), ".*")
		}
	}
	return false
}

func (t tester) Click(s string) (err error) {
	if err = t.Tester.Click(s); err == nil || atHome() {
		return err
	}
	if t.each(s, func(x string) bool { return t.Tester.Click(x) == nil }) {
		return nil
	}
	return err
}

func (t tester) Focus(s string) (err error) {
	if err = t.Tester.Focus(s); err == nil || atHome() {
		return err
	}
	// 輸入框裡的提示不在 Texts 裡，照名稱找
	for _, re := range inLang(s, false, true) {
		for _, a := range t.AccessAll() {
			if re.MatchString(a.Name) && t.Tester.Focus(a.Name) == nil {
				return nil
			}
		}
	}
	return err
}

func (t tester) Find(s string) (at ui.Rect, ok bool) {
	if at, ok = t.Tester.Find(s); ok || atHome() {
		return at, ok
	}
	ok = t.each(s, func(x string) (yes bool) { at, yes = t.Tester.Find(x); return yes })
	return at, ok
}

func (t tester) HasText(s string) bool {
	if t.Tester.HasText(s) || atHome() {
		return t.Tester.HasText(s)
	}
	for _, re := range inLang(s, true, false) {
		if slices.ContainsFunc(t.Texts(), re.MatchString) {
			return true
		}
	}
	return false
}

func (t tester) ChooseMenuItem(path ...string) (err error) {
	if err = t.Tester.ChooseMenuItem(path...); err == nil || atHome() {
		return err
	}
	for _, re := range inLang(path[len(path)-1], false, true) {
		for _, x := range t.Menu() {
			if re.MatchString(x) && t.Tester.ChooseMenuItem(append(slices.Clone(path[:len(path)-1]), x)...) == nil {
				return nil
			}
		}
	}
	return err
}

// ---------- 繁中的一句話，在那種語言會長什麼樣子 ----------

// bit 是句子的一段：固定的字，或會變的值（name 不是空的）。
type bit struct{ text, name string }

// form 是一句話選定其中一種說法之後的樣子。pick 記得每個 select 選了哪一個。
type form struct {
	ps   []bit
	pick map[string]string
}

type inTwo struct{ zh, to []form }

var phrases = sync.OnceValue(func() (out []inTwo) {
	read := func(l string) map[string]any {
		b, err := os.ReadFile(filepath.Join(Root(), "locales", l+".json"))
		m := map[string]any{}
		if err == nil {
			err = json.Unmarshal(b, &m)
		}
		if err != nil {
			panic(err)
		}
		return m
	}
	zh, to := read(HomeLang), read(Lang())
	for k, v := range zh {
		a, ok1 := v.(string)
		b, ok2 := to[k].(string)
		if ok1 && ok2 && k[0] != '@' {
			out = append(out, inTwo{forms(a), forms(b)})
		}
	}
	return out
})

// forms 把一句 ICU 寫法的每一種說法都列出來。
func forms(msg string) []form {
	rs := []rune(msg)
	i := 0
	var read func(num string) []form
	read = func(num string) []form {
		out := []form{{}}
		add := func(p bit) {
			for j := range out {
				if n := len(out[j].ps); p.name == "" && n > 0 && out[j].ps[n-1].name == "" {
					out[j].ps = append(slices.Clone(out[j].ps[:n-1]), bit{text: out[j].ps[n-1].text + p.text})
				} else {
					out[j].ps = append(slices.Clone(out[j].ps), p)
				}
			}
		}
		for i < len(rs) && rs[i] != '}' {
			switch {
			case rs[i] == '#' && num != "":
				add(bit{name: num})
				i++
			case rs[i] == '{':
				i++
				at := i
				for rs[i] != ',' && rs[i] != '}' {
					i++
				}
				name := strings.TrimSpace(string(rs[at:i]))
				if rs[i] == '}' {
					i++
					add(bit{name: name})
					continue
				}
				i++
				at = i
				for rs[i] != ',' && rs[i] != '}' {
					i++
				}
				kind := strings.TrimSpace(string(rs[at:i]))
				if kind != "select" && kind != "plural" && kind != "selectordinal" {
					for rs[i] != '}' {
						i++
					}
					i++
					add(bit{name: name})
					continue
				}
				i++
				var all []form
				for {
					for unicode.IsSpace(rs[i]) {
						i++
					}
					if rs[i] == '}' {
						i++
						break
					}
					at = i
					for rs[i] != '{' {
						i++
					}
					opt := strings.TrimSpace(string(rs[at:i]))
					i++
					inner := num
					if kind != "select" {
						inner = name
					}
					sub := read(inner)
					i++
					for _, o := range out {
						for _, x := range sub {
							f := form{append(slices.Clone(o.ps), x.ps...), map[string]string{}}
							same := true
							for _, m := range []map[string]string{o.pick, x.pick} {
								for k, v := range m {
									same = same && (f.pick[k] == "" || f.pick[k] == v)
									f.pick[k] = v
								}
							}
							if kind == "select" {
								same = same && (f.pick[name] == "" || f.pick[name] == opt)
								f.pick[name] = opt
							}
							if same {
								all = append(all, f)
							}
						}
					}
				}
				out = all
			default:
				at := i
				for i < len(rs) && rs[i] != '{' && rs[i] != '}' && (rs[i] != '#' || num == "") {
					i++
				}
				add(bit{text: string(rs[at:i])})
			}
		}
		return out
	}
	return read("")
}

// fits 看 s 是不是這句話，或它的一段（part）。got 是每個會變的值拿到什麼。
func (f form) fits(s string, part bool) (got map[string]string, ok bool) {
	var try func(i int, s string, got map[string]string, han int) (map[string]string, bool)
	try = func(i int, s string, got map[string]string, han int) (map[string]string, bool) {
		if s == "" && (part || i == len(f.ps)) {
			return got, !part || han >= 2
		}
		if i == len(f.ps) {
			return nil, false
		}
		p := f.ps[i]
		if p.name == "" {
			if rest, ok := strings.CutPrefix(s, p.text); ok {
				return try(i+1, rest, got, han+hans(p.text))
			}
			if part && strings.HasPrefix(p.text, s) {
				return got, han+hans(s) >= 2
			}
			return nil, false
		}
		for j := range s + "." {
			if j == 0 {
				continue
			}
			with := map[string]string{p.name: s[:j]}
			for k, v := range got {
				with[k] = v
			}
			if g, ok := try(i+1, s[j:], with, han); ok {
				return g, true
			}
		}
		return nil, false
	}
	if got, ok = try(0, s, nil, 0); ok || !part {
		return got, ok
	}
	for i, p := range f.ps {
		for j := range p.text {
			if j == 0 && i == 0 {
				continue
			}
			tail := p.text[j:]
			if rest, cut := strings.CutPrefix(s, tail); cut {
				if got, ok = try(i+1, rest, nil, hans(tail)); ok {
					return got, true
				}
			} else if strings.HasPrefix(tail, s) && hans(s) >= 2 {
				return nil, true
			}
		}
	}
	return nil, false
}

func hans(s string) (n int) {
	for _, c := range s {
		if unicode.Is(unicode.Han, c) {
			n++
		}
	}
	return n
}

func (f form) hans() (n int) {
	for _, p := range f.ps {
		n += hans(p.text)
	}
	return n
}

// blank 是固定的字全都是空白，例如「{who} {hours}」。這種會把任何兩個詞都認成它，按鈕會按錯。
func (f form) blank() bool {
	return !slices.ContainsFunc(f.ps, func(p bit) bool { return p.name == "" && strings.TrimSpace(p.text) != "" })
}

// inLang 是 s 在那種語言可能的樣子，越確定的越前面。part 是只要出現其中一段就好；
// loose 是連裡面的數字、名字不一樣也算，要按按鈕時用，因為別種語言的寫法可能不同。
func inLang(s string, part, loose bool) []*regexp.Regexp {
	type ask struct {
		s           string
		part, loose bool
	}
	heardMu.Lock()
	defer heardMu.Unlock()
	k := ask{s, part, loose}
	if v, ok := heardOf[k]; ok {
		return v.([]*regexp.Regexp)
	}
	var out []*regexp.Regexp
	for _, x := range sayAs(s, part, loose, 2) {
		if !part {
			x = "^" + x + "$"
		}
		out = append(out, regexp.MustCompile("(?s)"+x))
	}
	heardOf[k] = out
	return out
}

var (
	heardMu sync.Mutex
	heardOf = map[any]any{}
)

// zhDates 是測試裡會寫到的日期，和它在畫面上是哪個函式寫的。
var zhDates = []struct {
	re       *regexp.Regexp
	form     string
	ClueText func(time.Time) string
}{
	{regexp.MustCompile(`\d{4}/\d+/\d+（.）`), "2006/1/2", say.FullDay},
	{regexp.MustCompile(`\d{4}/\d+/\d+ \d+:\d+`), "2006/1/2 15:04", func(t time.Time) string { return say.Stamp(t.UnixMilli()) }},
	{regexp.MustCompile(`\d{4}/\d+/\d+`), "2006/1/2", say.Ymd},
	{regexp.MustCompile(`\d{4}年\d+月\d+日`), "2006年1月2日", func(t time.Time) string { return say.MonthDay(t.UnixMilli()) }},
	{regexp.MustCompile(`\d{4} 年 \d+ 月`), "2006 年 1 月", say.MonthYear},
	{regexp.MustCompile(`\d{4}/\d+`), "2006/1", say.MonthTick},
}

func inDates(s string) string {
	if !say.English() {
		return s
	}
	for _, d := range zhDates {
		s = d.re.ReplaceAllStringFunc(s, func(x string) string {
			y, _, _ := strings.Cut(x, "（")
			if t, err := time.ParseInLocation(d.form, y, time.Local); err == nil {
				return d.ClueText(t)
			}
			return x
		})
	}
	return s
}

// SaysPart 看畫面或程式給的 got 裡有沒有 zh 這段話。測試不是用 tester 找字的時候用。
func SaysPart(got, zh string) bool {
	return strings.Contains(got, zh) || !atHome() && slices.ContainsFunc(inLang(zh, true, false), func(re *regexp.Regexp) bool { return re.MatchString(got) })
}

func sayAs(s string, part, wide bool, deep int) []string {
	exact, loose := []string{strings.ReplaceAll(regexp.QuoteMeta(s), " ", " ?")}, []string(nil) // 數字和「則」中間的空白，每種語言不一樣
	if d := inDates(s); d != s {
		exact = append(exact, regexp.QuoteMeta(d))
	}
	if h, err := strconv.Atoi(strings.TrimSuffix(s, " 時")); err == nil && say.English() && strings.HasSuffix(s, " 時") {
		exact = append(exact, say.Hour12(h))
	}
	for _, by := range []string{"，", " "} { // 還有句子是用幾段接起來的
		ps := strings.Split(s, by)
		if len(ps) < 2 || deep < 2 {
			continue
		}
		for i, p := range ps {
			ps[i] = "(?:" + strings.Join(append(sayAs(p, false, false, 0), regexp.QuoteMeta(p)), "|") + ")"
		}
		exact = append(exact, strings.Join(ps, "(?:"+by+"|, | )"))
	}
	for _, p := range phrases() {
		for _, z := range p.zh {
			got, ok := z.fits(s, part)
			if !ok || z.hans() == 0 && (len(z.ps) < 2 || z.blank()) {
				continue
			}
			for _, t := range p.to {
				if slices.ContainsFunc(slices.Collect(keysOf(t.pick)), func(k string) bool { return z.pick[k] != "" && z.pick[k] != t.pick[k] }) {
					continue
				}
				a, b := "", ""
				for _, x := range t.ps {
					if x.name == "" {
						a, b = a+regexp.QuoteMeta(x.text), b+regexp.QuoteMeta(x.text)
						continue
					}
					v := got[x.name]
					if v == "" {
						a, b = a+".*", b+".*"
						continue
					}
					alt := []string{regexp.QuoteMeta(v)}
					if deep > 0 && hans(v) > 0 {
						alt = append(alt, sayAs(v, false, false, deep-1)...)
					}
					a, b = a+"(?:"+strings.Join(alt, "|")+")", b+".*"
				}
				exact = append(exact, a)
				if wide && z.hans() >= 2 {
					loose = append(loose, b)
				}
			}
		}
	}
	slices.Sort(exact)
	slices.Sort(loose)
	return slices.Compact(append(slices.Compact(exact), slices.Compact(loose)...))
}

func keysOf(m map[string]string) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}
