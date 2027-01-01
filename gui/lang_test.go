package gui

import (
	"cmp"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"dixi/gui/guitest"
	"dixi/gui/say"
	"dixi/locales"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
)

// 畫面上再有直接寫的中文就會失敗。
const allSaid = true

// 哪個檔案是哪一組的，跟 docs/I18N.md 一樣，路徑從 gui/ 算起。前面的先比。
var teams = []struct{ team, files string }{
	{"tone", `^(pages/habits/(page|pace|weeks|years|dots|hours)|charts/pace|app/(years|save)|pages/studio/file)\.go`},
	{"card", `^(cards/|pages/find/|pages/settings/(export|mute)\.|pages/people/server\.|app/(find|server)\.)`},
	{"review", `^(pages/review/|charts/month_hours\.)`},
	{"people", `^(pages/people/(page|few|mate|twins|rooms|alone|journey|topics|hours)|parts/ranks|say/(chats|topics)|charts/ruler|look/parts)\.go`},
	{"chat", `^(app/(app|analyze|talk|make|people|quiz|pen|review)\.|pages/studio/)`},
	{"base", `^(say|look|charts|pages/habits/media)`},
	{"shell", `.`},
}

func teamOf(file string) string {
	for _, t := range teams {
		if regexp.MustCompile(t.files).MatchString(file) {
			return t.team
		}
	}
	return ""
}

// 這些中文留在程式裡沒關係。值是為什麼。用不到的要刪掉。
var fineZh = map[string]map[string]string{
	"app/app.go":             {"我": "別組拿 a.Whose() 來判斷是不是自己，畫面上的說法另外挑"},
	"app/make.go":            {"第一次做": "版本由來會存進進度，成品檔案頁顯示時才換", "重新做": "版本由來會存進進度", "照差距改的": "版本由來會存進進度", "自動改得更像": "版本由來會存進進度"},
	"app/talk.go":            {"（剛才對方說「": "送給 AI 的糾正", "」時，你真正會回的是：": "送給 AI 的糾正", "。之後照這個語氣。）\n": "送給 AI 的糾正"},
	"pages/studio/write.go":  {"照附的檔案寫。": "送給 AI 的話，畫面上才換"},
	"pages/settings/lang.go": {"繁體中文": "語言的名字用自己的語言寫", "简体中文": "語言的名字用自己的語言寫"},
	"pages/imports/page.go":  {"、": "拿來拆 chat.FileTypes 的字", "2006年1月": "日期的寫法"},
	"pages/privacy/panel.go": {"［某人］": "遮字的代號，會存進進度、也送給 AI"},
	"parts/ranks.go":         {"「": "把資料名稱的引號換成英文和简中的", "」": "把資料名稱的引號換成英文和简中的"},
	"pages/people/rooms.go":  {"2006年1月": "日期的寫法"},
	"pages/people/twins.go":  {"」「": "把理由裡的引號換成英文和简中的", "「": "把理由裡的引號換成英文和简中的", "」": "把理由裡的引號換成英文和简中的"},
	"say/chats.go":           {"討論串": "頻道種類的名稱，拿來判斷，顯示時才換", "舞台": "頻道種類的名稱", "公告": "頻道種類的名稱", "論壇": "頻道種類的名稱", "媒體": "頻道種類的名稱"},
	"say/hours.go":           {"你們": "代號，不會直接顯示", "這個群組": "代號，不會直接顯示", "這個伺服器": "代號，不會直接顯示"},
	"say/units.go":           {"2006年1月2日": "日期的寫法", "2006 年 1 月": "日期的寫法", "1 月": "日期的寫法", "（": "日期的寫法", "）": "日期的寫法"},
}

// zhLeft 是一個檔案裡直接寫在畫面上的中文。資料名稱（names 和 WeekNames 有的）、拿來比較的、對照表的左邊都不算。
func zhLeft(file string) (out []string) {
	set := token.NewFileSet()
	f, err := parser.ParseFile(set, file, nil, 0)
	if err != nil {
		panic(err)
	}
	data := map[ast.Node]bool{}
	mark := func(xs ...ast.Expr) {
		for _, x := range xs {
			data[x] = true
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BinaryExpr:
			if n.Op == token.EQL || n.Op == token.NEQ {
				mark(n.X, n.Y)
			}
		case *ast.CaseClause:
			mark(n.List...)
		case *ast.KeyValueExpr:
			mark(n.Key)
		case *ast.IndexExpr:
			mark(n.Index)
		case *ast.CompositeLit:
			if id, ok := n.Type.(*ast.Ident); ok && id.Name == "heard" && len(n.Elts) > 0 {
				mark(n.Elts[0])
			}
		case *ast.CallExpr:
			name := ""
			switch x := n.Fun.(type) {
			case *ast.Ident:
				name = x.Name
			case *ast.SelectorExpr:
				name = x.Sel.Name
				if id, ok := x.X.(*ast.Ident); ok {
					name = id.Name + "." + name
				}
			}
			switch strings.TrimPrefix(name, "say.") {
			case "As":
				mark(n.Args[0])
			case "NameOf", "NameIn", "Ours", "log.Print", "log.Printf", "strings.HasPrefix", "strings.HasSuffix", "strings.Contains", "strings.CutPrefix", "strings.CutSuffix", "strings.TrimPrefix", "strings.TrimSuffix", "strings.Trim":
				mark(n.Args...)
			}
		case *ast.BasicLit:
			if n.Kind != token.STRING || data[n] {
				break
			}
			s, _ := strconv.Unquote(n.Value)
			if strings.IndexFunc(s, isZh) < 0 || say.Names[s] != nil || slices.Contains(say.WeekNames, s) || fineZh[file][s] != "" {
				break
			}
			out = append(out, set.Position(n.Pos()).String()+"  "+s)
		}
		return true
	})
	return out
}

func isZh(c rune) bool {
	return unicode.In(c, unicode.Han, unicode.Bopomofo) || strings.ContainsRune("，。：；？！（）、「」", c)
}

// TestZhLeft 數還有幾句中文直接寫在程式裡。TONE_LEFT=<組名> 列出那一組的每一句。
func TestZhLeft(t *testing.T) {
	var files []string
	filepath.WalkDir(".", func(p string, d fs.DirEntry, _ error) error {
		if !d.IsDir() && strings.HasSuffix(p, ".go") && !strings.HasPrefix(p, "guitest") {
			files = append(files, filepath.ToSlash(p))
		}
		return nil
	})
	sum, by, all := map[string]int{}, map[string][]string{}, 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		left, team := zhLeft(f), teamOf(f)
		if len(left) > 0 {
			by[team] = append(by[team], f+" "+strconv.Itoa(len(left)))
		}
		sum[team] += len(left)
		all += len(left)
		if os.Getenv("TONE_LEFT") == team {
			t.Log("\n" + strings.Join(left, "\n"))
		}
		if team == "base" && len(left) > 0 {
			t.Errorf("這一組已經翻完了，%s 又有直接寫的中文：\n%s", f, strings.Join(left, "\n"))
		}
	}
	for _, k := range slices.Sorted(maps.Keys(sum)) {
		t.Logf("%-7s 還有 %4d 句：%s", k, sum[k], strings.Join(by[k], "、"))
	}
	t.Logf("一共還有 %d 句", all)
	if allSaid && all > 0 {
		t.Error("畫面上的字要寫在 locales/，做法看 docs/I18N.md")
	}
}

// internal/ 的錯誤會原樣送到畫面，每一句都要在 say.Hear 登記過，不然英文介面會冒出中文。
func TestHeard(t *testing.T) {
	known := func(s string) bool {
		return s == "%s：%s" || slices.ContainsFunc(say.SaidRE(), func(re *regexp.Regexp) bool { return re.MatchString(s) }) // 前者是檔名接著別的錯誤
	}
	filepath.WalkDir("../internal", func(p string, d fs.DirEntry, _ error) error {
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || strings.Contains(p, "tonetest") || strings.Contains(p, "testhome") ||
			filepath.Base(p) == "me.go" { // me.go 的錯誤只有 dixi-cli 會說
			return nil
		}
		set := token.NewFileSet()
		f, err := parser.ParseFile(set, p, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok || len(c.Args) == 0 {
				return true
			}
			sel, ok := c.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Errorf" && sel.Sel.Name != "New" {
				return true
			}
			if l, ok := c.Args[0].(*ast.BasicLit); ok {
				if s, _ := strconv.Unquote(l.Value); strings.IndexFunc(s, isZh) >= 0 && !known(s) {
					t.Errorf("%s 沒有登記：%s", set.Position(l.Pos()), s)
				}
			}
			return true
		})
		return nil
	})
}

// 認得的句子要真的換掉，不認得的照原樣，繁中一個字都不變。
func TestOurs(t *testing.T) {
	// 用視窗的語言，不用 MYGO_LOCALE：同一個程序開過視窗以後，環境變數就沒人看了。
	tt := ui.NewTester(func() {}, 100, 100)
	defer tt.SetLocale("")
	tt.SetLocale("en")
	for _, x := range []struct{ in, want string }{
		{"找不到這個人", locales.ErrPersonGone()},
		{"留下的對話太少，至少要 12 段才學得出來。", locales.ErrTooFew("12")},
		{"打不開「a.txt」：找不到這個人", locales.ErrOpenFile("a.txt", locales.ErrPersonGone())},
		{"沒登記過的一句話", "沒登記過的一句話"},
	} {
		if got := say.Ours(x.in); got != x.want {
			t.Errorf("%q 變成 %q，要 %q", x.in, got, x.want)
		}
	}
	for zh, f := range say.Names {
		if got := f(); strings.IndexFunc(strings.NewReplacer("“啦”", "", "“喔”", "", "“哈哈哈哈”", "").Replace(got), isZh) >= 0 {
			t.Errorf("%s 的英文還有中文：%s", zh, got)
		}
	}
	tt.SetLocale(guitest.HomeLang)
	for zh, f := range say.Names {
		if f() != zh {
			t.Errorf("%s 在繁中變成 %s", zh, f())
		}
	}
	if s := "找不到這個人"; say.Ours(s) != s {
		t.Error("繁中不該換字")
	}
}

// 系統是哪一種語言，就用哪一種。
func TestLangMatch(t *testing.T) {
	for tag, want := range map[string]string{
		"zh-TW": "zh-Hant", "zh-HK": "zh-Hant", "zh-MO": "zh-Hant", "zh-Hant-TW": "zh-Hant",
		"zh-CN": "zh-Hans", "zh-SG": "zh-Hans", "zh-Hans-CN": "zh-Hans", "zh": "zh-Hans",
		"en-US": "en", "en-GB": "en", "ja-JP": "en", "ko-KR": "en", "de-DE": "en", "": "en",
	} {
		if got := cmp.Or(i18n.Match([]string{tag}, say.Langs), say.Langs[0]); got != want {
			t.Errorf("%s 用了 %s，要 %s", tag, got, want)
		}
	}
}

// 在設定選別的語言，畫面上的字馬上換，不用重開；選過的會記得。
func TestLangSwitch(t *testing.T) {
	r, _, _ := guitest.Ready(t)
	old, was := say.Picked, say.PickLang
	t.Cleanup(func() { say.Picked, say.PickLang = old, was })
	now := ""
	say.Picked = func() string { return now }
	say.PickLang = func(tag string) {
		now = tag
		r.Win.SetLocale(cmp.Or(tag, guitest.Lang()))
	}
	r.App.Page.Set("settings")
	r.Win.Frame()
	says := func(want string) {
		t.Helper()
		if r.Win.Frame(); !r.Win.Tester.HasText(want) {
			t.Errorf("畫面上沒有「%s」", want)
		}
	}
	pick := func(from, to string) {
		t.Helper()
		if err := r.Win.Tester.Click(from); err != nil {
			t.Fatal(err)
		}
		r.Win.Advance(3e8)
		if now == "" {
			r.Shot("lang-menu")
		}
		if err := r.Win.Tester.Click(to); err != nil {
			t.Fatal(err)
		}
		r.Win.Advance(3e8)
	}
	says(locales.In(guitest.Lang()).LangSub())
	pick(locales.In(guitest.Lang()).LangSystem(), "English")
	says("For the app itself. It doesn’t change how AI learns your voice.")
	pick("English", "简体中文")
	says("界面文字用哪一种。不影响 AI 学你说话。")
	pick("简体中文", "繁體中文")
	says("畫面上的文字用哪一種。不影響 AI 學你說話。")
	if now != "zh-Hant" {
		t.Errorf("記成了 %q", now)
	}
}
