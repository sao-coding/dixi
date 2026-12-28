package chatfile

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

var bg = context.Background()

func write(t testing.TB, name, body string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return name
}

func open(t testing.TB, name string) *Archive {
	t.Helper()
	a, err := OpenPath(bg, name, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	return a
}

func seq(ms ...Message) Messages {
	return func(yield func(*Message, error) bool) {
		for i := range ms {
			if !yield(&ms[i], nil) {
				return
			}
		}
	}
}

// 每一層都放了不認得的欄位和種類，還有超過 53 位元的數字。
var strange = map[string]string{
	"manifest.json": `{"format":"dixi-chat","version":"1.7","exported":"2026-12-24T09:30:00+08:00","generator":"別人","future":{"a":[1,2]},
"extra":{"acme":{"n":7391827364518273645}},"chats":[
{"id":"c1","platform":"wechat","kind":"wechat.meeting","mood":12345678901234567890,"parent":"","me":[],
 "members":[{"person":"p1","since":"x"}],"missing":[{"type":"wechat.stars","why":"?"}],"extra":{"wechat":{"k":null}}},
{"id":"c2","platform":"newapp","kind":"category","extra":{"newapp":true}}]}`,
	"people.jsonl": `{"id":"p1","platform":"wechat","type":"wechat.kefu","ids":[{"type":"wxid","value":"w","x":1}],"hat":"red","extra":{"wechat":{"big":7391827364518273645}}}`,
	"chats/c1.jsonl": `{"from":"p1","time":"2026-12-20T21:14:05.123456+08:00","text":"嗨","zeta":1.50,"as":{"name":"n","x":1},"out":false,` +
		`"parts":[{"type":"wechat.solitaire","raw":[1,{"b":7391827364518273645}],"q":{}},{"type":"poll","options":[{"text":"a","votes":0,"y":2}]},` +
		`{"type":"forward","messages":[{"text":"裡面","w":[null],"parts":[{"type":"zzz","v":1}]}]},{"type":"location","lat":0,"lon":0}],` +
		`"reply_to":{"id":"9","x":1},"forwarded_from":{"name":"q","x":1},"event":{"type":"wechat.boom","x":1},"mentions":[{"type":"wechat.x","x":1}],` +
		`"reactions":[{"emoji":"👍","count":0,"x":1}],"edited":{"x":1},"recalled":{},"extra":{"wechat":{"z":1,"a":[]},"other":"s"}}` + "\n",
}

func mapFS(files map[string]string) fstest.MapFS {
	out := fstest.MapFS{}
	for k, v := range files {
		out[k] = &fstest.MapFile{Data: []byte(v)}
	}
	return out
}

// same 比較兩段 JSON 的內容；空字串和空的 parent 等於沒填。
func same(t *testing.T, what string, a, b []byte) {
	t.Helper()
	norm := func(v []byte) string {
		x := jsontext.Value(v).Clone()
		x = jsontext.Value(strings.ReplaceAll(string(x), `"parent":"",`, ""))
		if err := x.Canonicalize(jsontext.CanonicalizeRawInts(false), jsontext.CanonicalizeRawFloats(false)); err != nil {
			t.Fatal(what, err)
		}
		return string(x)
	}
	if norm(a) != norm(b) {
		t.Errorf("%s 少了東西\n原本 %s\n結果 %s", what, norm(a), norm(b))
	}
}

func TestKeepsUnknown(t *testing.T) {
	a, err := Open(bg, mapFS(strange), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, out := range []string{"folder", "x.zip"} {
		dest := filepath.Join(dir, out)
		if is, err := Copy(bg, a, dest, false); err != nil || is.Errors > 0 {
			t.Fatal(err, is.List)
		}
		b := open(t, dest)
		if is := b.Issues(); len(is.List) > 0 {
			t.Error(is.List)
		}
		for name, want := range strange {
			f, err := b.open(name)
			if err != nil {
				t.Fatal(err)
			}
			var got bytes.Buffer
			got.ReadFrom(f)
			f.Close()
			if name == "manifest.json" { // 版本會換成這個套件寫的版本
				want = strings.Replace(want, `"1.7"`, `"1.0"`, 1)
			}
			same(t, out+" "+name, []byte(want), got.Bytes())
		}
	}
}

func TestSameBytes(t *testing.T) {
	sets, _ := docExamples(t)
	a, err := Open(bg, sets["full"], Limits{})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	var first []byte
	for i := range 4 {
		dest := filepath.Join(dir, fmt.Sprintf("%d.zip", i))
		if _, err := Copy(bg, a, dest, false); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(dest)
		if i == 0 {
			first = b
		} else if !bytes.Equal(first, b) {
			t.Fatal("同樣的內容寫兩次不一樣")
		}
	}
	z, err := zip.NewReader(bytes.NewReader(first), int64(len(first)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range z.File {
		if strings.ContainsFunc(f.Name, func(r rune) bool { return r > 127 }) {
			t.Error("檔名放了不該放的字")
		}
	}
	if left, _ := os.ReadDir(dir); len(left) != 4 {
		t.Error("留下了暫存檔")
	}
}

func TestBadLines(t *testing.T) {
	secret := "秘密內容"
	lines := []string{
		`{"time":"2026-12-20T13:14:05Z","text":"1"}`,
		`{"time":"2026-12-20T13:14:05Z","text":"` + secret + `"`, // 2 沒寫完
		`{"text":"` + secret + `"}`,                              // 3 沒有時間
		`{"time":"2026/12/20","text":"` + secret + `"}`,          // 4 時間寫法
		`{"time":"0001-01-01T00:00:01Z"}`,                        // 5 怪時間
		`{"time":"2567-01-01T00:00:01Z"}`,                        // 6 佛曆
		`{"time":"2026-12-20T13:14:05Z","id":5}`,                 // 7 編號用數字
		`{"time":"2026-12-20T13:14:05Z","text":"a","text":"b"}`,  // 8 欄位重複
		``, // 9 空白行
		`{"time":"2026-12-20T13:14:05Z","text":"` + pad(3000) + `"}`,                                                           // 10 太長
		`{"time":"2026-12-20T13:14:05Z","text":"\ud83d好"}`,                                                                     // 11 壞掉的字
		"{\"time\":\"2026-12-20T13:14:05Z\",\"text\":\"\\u0000a\\u0007b\\n\"}",                                                 // 12 控制字元
		`{"time":"2026-12-20T13:14:05Z","id":"7","text":"x"}`,                                                                  // 13
		`{"time":"2026-12-20T13:14:05Z","id":"7","text":"x"}`,                                                                  // 14 一樣的
		`{"time":"2026-12-20T13:14:05Z","id":"7","text":"y"}`,                                                                  // 15 重複編號
		`{"time":"2026-12-20T13:14:05Z","text":"p","parts":[{"type":"photo","path":"media/../../x"}]}`,                         // 16
		`{"time":"2026-12-20T13:14:05Z","text":"d","extra":{"a":` + strings.Repeat("[", 200) + strings.Repeat("]", 200) + `}}`, // 17 太深
		`{"time":"2026-12-20T13:14:05Z","extra":{"` + secret + `":1},"parts":[{"type":"money","amount":5}]}`,                   // 18
		`{"time":"2026-12-20T13:14:05Z","text":"最後"}`,
	}
	a, err := Open(bg, mapFS(map[string]string{"chats/x.jsonl": strings.Join(lines, "\r\n"), "chats/y.jsonl": lines[0]}), Limits{Line: 2000})
	if err != nil {
		t.Fatal(err)
	}
	s := a.Read(bg, "x")
	var texts []string
	for m, err := range s.All() {
		if err != nil {
			t.Fatal(err)
		}
		texts = append(texts, m.Text)
		if m.Text == "y" && m.ID != "" || len(m.Parts) > 0 && m.Parts[0].Path != "" {
			t.Error("重複的編號或危險的路徑沒有清掉")
		}
	}
	if want := []string{"1", "\ufffd好", "ab\n", "x", "y", "p", "最後"}; !slices.Equal(texts, want) {
		t.Errorf("讀到 %q", texts)
	}
	var at []int
	for _, i := range s.Issues.List {
		at = append(at, i.Line)
		if strings.Contains(i.String(), secret) || strings.Contains(i.String(), "x.jsonl") == false {
			t.Errorf("回報不對：%s", i)
		}
	}
	if want := []int{2, 3, 4, 5, 6, 7, 8, 10, 11, 12, 14, 15, 16, 17, 18}; !slices.Equal(at, want) {
		t.Errorf("行號 %v\n要是 %v", at, want)
	}
	if len(collect(t, a, "y")) != 1 {
		t.Error("別的檔案受到影響")
	}
}

func pad(n int) string { return strings.Repeat("長", n/3) }

func TestRebuild(t *testing.T) {
	files := map[string]string{
		"people.jsonl":       `{"id":"a","platform":"line"}` + "\n" + `{"id":"b","platform":"line"}`,
		"chats/listed.jsonl": `{"from":"a","time":"2026-12-20T13:14:05Z","text":"1"}`,
		"chats/lost.jsonl":   `{"from":"a","out":true,"time":"2026-12-20T13:14:05Z","text":"1"}` + "\n" + `{"from":"b","time":"2026-12-20T13:14:06Z","text":"2"}`,
	}
	manifests := map[string]string{
		"沒有":   "",
		"少一個":  `{"format":"dixi-chat","version":"1.0","chats":[{"id":"listed","platform":"line","kind":"direct"},{"id":"gone","platform":"line","kind":"direct"}]}`,
		"壞一半":  `{"format":"dixi-chat","version":"1.0","chats":[{"id":"listed","platform":"line","kind":"direct"},{"id":"li`,
		"一個壞掉": `{"format":"dixi-chat","version":"1.0","chats":[{"id":5},{"id":"listed","platform":"line","kind":"direct"}]}`,
	}
	for name, man := range manifests {
		fsys := mapFS(files)
		if man != "" {
			fsys["manifest.json"] = &fstest.MapFile{Data: []byte(man)}
		}
		a, err := Open(bg, fsys, Limits{})
		if err != nil {
			t.Fatal(name, err)
		}
		if len(a.Issues().List) == 0 {
			t.Error(name, "沒有說明")
		}
		i := slices.IndexFunc(a.Chats(), func(c Chat) bool { return c.ID == "lost" })
		if i < 0 {
			t.Fatal(name, "沒有找回來")
		}
		if c := a.Chats()[i]; c.Platform != "line" || c.Kind != "direct" || !slices.Equal(c.Me, []string{"a"}) || len(c.Members) != 2 {
			t.Errorf("%s 整理得不對：%+v", name, c)
		}
	}
}

func TestSingleFile(t *testing.T) {
	name := write(t, filepath.Join(t.TempDir(), "跟王小明的聊天.jsonl"), `{"from":"a","as":{"name":"王小明"},"time":"2026-12-20T13:14:05Z","text":"1","extra":{"line":{}}}`+"\n壞掉")
	a := open(t, name)
	c := a.Chats()[0]
	if !SafeID(c.ID) || c.Platform != "line" || len(collect(t, a, c.ID)) != 1 {
		t.Errorf("%+v", c)
	}
	people, _, _ := PeopleMap(bg, a)
	if people["a"].Name != "王小明" {
		t.Error("沒有整理出名字")
	}
	r, _ := a.Validate(bg)
	for _, i := range r.Issues.List {
		if strings.Contains(i.String(), "王小明") {
			t.Error("回報帶出了人名：", i)
		}
	}
	for _, body := range []string{"", "這不是聊天", `{"a":1}`} {
		if _, err := OpenPath(bg, write(t, filepath.Join(t.TempDir(), "x.jsonl"), body), Limits{}); !errors.Is(err, ErrFormat) {
			t.Errorf("%q 應該說看不懂：%v", body, err)
		}
	}
}

func TestNewerVersion(t *testing.T) {
	_, err := Open(bg, mapFS(map[string]string{"manifest.json": `{"format":"dixi-chat","version":"2.0","chats":[]}`}), Limits{})
	if !errors.Is(err, ErrNewer) {
		t.Error(err)
	}
}

func makeZip(t testing.TB, files ...string) string {
	name := filepath.Join(t.TempDir(), "x.zip")
	f, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z := zip.NewWriter(f)
	for i := 0; i < len(files); i += 2 {
		w, _ := z.Create(files[i])
		w.Write([]byte(files[i+1]))
	}
	z.Close()
	return name
}

const okLine = `{"time":"2026-12-20T13:14:05Z","text":"ok"}`

func TestHostileZip(t *testing.T) {
	// 跳到外面、重複、大小寫相同的檔名都只當沒看到。
	a := open(t, makeZip(t, "../evil.jsonl", okLine, "/abs", "x", `..\up.jsonl`, "x", "C:/x", "x", "chats/a.jsonl", okLine, "chats/a.jsonl", "壞", "chats/A.jsonl", "壞"))
	if len(a.Chats()) != 1 || len(collect(t, a, "a")) != 1 {
		t.Errorf("%+v", a.Chats())
	}
	// 多包一層資料夾。
	a = open(t, makeZip(t, "我的匯出/chats/a.jsonl", okLine, "__MACOSX/x", ""))
	if len(collect(t, a, "a")) != 1 {
		t.Error("多一層就讀不到")
	}
	// 炸彈：100 MB 的零壓成 100 KB。
	if _, err := OpenPath(bg, makeZip(t, "chats/a.jsonl", strings.Repeat("0", 100<<20)), Limits{}); !errors.Is(err, ErrTooBig) {
		t.Error("炸彈沒有擋下來", err)
	}
	if _, err := OpenPath(bg, write(t, filepath.Join(t.TempDir(), "x.zip"), "PK壞掉"), Limits{}); err == nil {
		t.Error("壞掉的 zip 沒有回報")
	}
}

// 解壓到一半壞掉：前面的照樣給，並說從哪一行開始壞。
func TestCorruptZip(t *testing.T) {
	var body strings.Builder
	for i := range 20000 {
		fmt.Fprintf(&body, `{"time":"2026-12-20T13:14:05Z","text":"第 %d 則 %x"}`+"\n", i, i*7919)
	}
	name := makeZip(t, "chats/a.jsonl", okLine, "chats/b.jsonl", body.String())
	// 沒有 manifest 會先讀一遍，所以補上。
	b, _ := os.ReadFile(name)
	for i := len(b) / 2; i < len(b)/2+64; i++ {
		b[i] ^= 0x5a
	}
	os.WriteFile(name, b, 0o644)
	a := open(t, name)
	s := a.Read(bg, "b")
	n, failed := 0, false
	for _, err := range s.All() {
		if err != nil {
			failed = true
		} else {
			n++
		}
	}
	if !failed || n == 0 || s.Issues.Errors == 0 {
		t.Errorf("讀到 %d 則，failed=%v", n, failed)
	}
	if len(collect(t, a, "a")) != 1 {
		t.Error("別的檔案受到影響")
	}
}

func TestFolderEscape(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "secret", "s.jsonl"), okLine)
	write(t, filepath.Join(dir, "in", "manifest.json"), `{"format":"dixi-chat","version":"1.0","chats":[{"id":"../../secret/s","platform":"line","kind":"direct"},{"id":"link","platform":"line","kind":"direct"},{"id":"a","platform":"line","kind":"direct"}]}`)
	write(t, filepath.Join(dir, "in", "chats", "a.jsonl"), okLine)
	linked := os.Symlink(filepath.Join(dir, "secret", "s.jsonl"), filepath.Join(dir, "in", "chats", "link.jsonl")) == nil
	a := open(t, filepath.Join(dir, "in"))
	if n := len(collect(t, a, "../../secret/s")); n != 0 {
		t.Error("用編號跳到外面了")
	}
	if linked {
		t.Log("有測到檔案連結")
		n := 0
		for m := range a.Read(bg, "link").All() {
			if m != nil {
				n++
			}
		}
		if n != 0 {
			t.Error("用連結跳到外面了")
		}
	}
	// 資料夾捷徑（junction）不需要特別權限就能做，也要擋。
	write(t, filepath.Join(dir, "in2", "manifest.json"), `{"format":"dixi-chat","version":"1.0","chats":[{"id":"s","platform":"line","kind":"direct"}]}`)
	if exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(dir, "in2", "chats"), filepath.Join(dir, "secret")).Run() == nil {
		t.Log("有測到資料夾捷徑")
		b := open(t, filepath.Join(dir, "in2"))
		for m := range b.Read(bg, "s").All() {
			if m != nil {
				t.Error("用資料夾捷徑跳到外面了")
			}
		}
	}
	for _, p := range []string{"media/../manifest.json", "manifest.json", "media/../../secret/s.jsonl", `media\..\x`, "media/a:b", ""} {
		if _, err := a.Media(p); err == nil {
			t.Error("媒體位置沒有擋下來：", p)
		}
	}
}

func TestReadChatsOrder(t *testing.T) {
	files := map[string]string{}
	for i := range 40 {
		files[fmt.Sprintf("chats/c%02d.jsonl", i)] = strings.Repeat(okLine+"\n壞\n", 1+(i*37)%50)
	}
	a, err := Open(bg, mapFS(files), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	run := func(workers int) string {
		res := ReadChats(bg, a, a.Chats(), workers, func(_ context.Context, c Chat, s *Stream) (int, error) {
			if c.ID == "c07" {
				return 0, errors.New("這個不行")
			}
			n := 0
			for range s.All() {
				n++
			}
			return n, nil
		})
		return fmt.Sprintf("%+v", res)
	}
	if one := run(1); one != run(8) || one != run(3) {
		t.Error("順序影響了結果")
	}
	ctx, cancel := context.WithCancel(bg)
	cancel()
	for _, r := range ReadChats(ctx, a, a.Chats(), 4, func(context.Context, Chat, *Stream) (int, error) { return 1, nil }) {
		if r.Err == nil {
			t.Fatal("取消之後還在跑")
		}
	}
}

func TestWriterSafety(t *testing.T) {
	dir := t.TempDir()
	ok := Message{Time: at, Text: "x"}
	chat := func(id string) Chat { return Chat{ID: id, Platform: "line", Kind: "direct"} }
	left := func(want ...string) {
		t.Helper()
		list, _ := os.ReadDir(dir)
		var got []string
		for _, e := range list {
			got = append(got, e.Name())
		}
		if !slices.Equal(got, want) {
			t.Errorf("資料夾裡有 %v，要是 %v", got, want)
		}
	}
	for _, ext := range []string{"", ".zip"} {
		dest := filepath.Join(dir, "out"+ext)
		w, err := Create(dest, WriteOptions{})
		if err != nil {
			t.Fatal(err)
		}
		// 中途取消。
		ctx, cancel := context.WithCancel(bg)
		n := 0
		err = w.Chat(ctx, chat("a"), func(yield func(*Message, error) bool) {
			for yield(&ok, nil) {
				if n++; n == 1000 {
					cancel()
				}
			}
		})
		if !errors.Is(err, context.Canceled) || !errors.Is(w.Close(), context.Canceled) {
			t.Error("取消後還是寫完了", err)
		}
		left()
	}
	for name, c := range map[string]Chat{"人名": chat("王小明"), "保留字": chat("con"), "路徑": chat("../a"), "沒種類": {ID: "a", Platform: "x"}} {
		w, _ := Create(filepath.Join(dir, "x"), WriteOptions{})
		if w.Chat(bg, c, nil) == nil || w.Close() == nil {
			t.Error(name, "應該要擋")
		}
	}
	for name, m := range map[string]Message{"沒時間": {Text: "秘密"}, "怪時間": {Time: time.Unix(-1, 0)}, "壞路徑": {Time: at, Parts: []Part{{Type: "photo", Path: "../x"}}}} {
		w, _ := Create(filepath.Join(dir, "x"), WriteOptions{})
		if err := w.Chat(bg, chat("a"), seq(m)); err == nil || strings.Contains(err.Error(), "秘密") {
			t.Error(name, err)
		}
		w.Abort()
	}
	w, _ := Create(filepath.Join(dir, "x"), WriteOptions{})
	w.Chat(bg, chat("a"), nil)
	if w.Chat(bg, chat("A"), nil) == nil {
		t.Error("大小寫不同的編號在 Windows 會互相蓋掉")
	}
	w.Abort()
	left()

	// 換掉上次的匯出可以，換掉別人的資料夾不行。
	for _, ext := range []string{"", ".zip"} {
		dest := filepath.Join(dir, "again"+ext)
		for i := range 3 {
			w, err := Create(dest, WriteOptions{Replace: i > 0})
			if err != nil {
				t.Fatal(err)
			}
			if err := errors.Join(w.Chat(bg, chat(fmt.Sprint("c", i)), seq(ok)), w.Close()); err != nil {
				t.Fatal(err)
			}
		}
		if c := open(t, dest).Chats(); len(c) != 1 || c[0].ID != "c2" {
			t.Errorf("%+v", c)
		}
		if _, err := Create(dest, WriteOptions{}); !errors.Is(err, ErrExists) {
			t.Error(err)
		}
	}
	left("again", "again.zip")
	write(t, filepath.Join(dir, "again", "作業.docx"), "x")
	if _, err := Create(filepath.Join(dir, "again"), WriteOptions{Replace: true}); !errors.Is(err, ErrNotOurs) {
		t.Error("差點把別人的檔案刪掉", err)
	}
}

func TestCopyFixesIDsAndMedia(t *testing.T) {
	a, err := Open(bg, mapFS(map[string]string{
		"manifest.json": `{"format":"dixi-chat","version":"1.0","chats":[{"id":"伺服器","platform":"discord","kind":"space"},{"id":"a","platform":"discord","kind":"channel","parent":"伺服器"}]}`,
		"chats/a.jsonl": `{"time":"2026-12-20T13:14:05Z","text":"[照片]","parts":[{"type":"photo","path":"media/貓.jpg"},{"type":"photo","path":"media/沒有.jpg"}]}`,
		"media/貓.jpg":   "喵",
	}), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "x.zip")
	if _, err := Copy(bg, a, dest, false); err != nil {
		t.Fatal(err)
	}
	b := open(t, dest)
	ids := map[string]Chat{}
	for _, c := range b.Chats() {
		ids[c.ID] = c
	}
	if up, ok := ids[ids["a"].Parent]; !ok || up.Kind != "space" {
		t.Errorf("上一層接不起來：%+v", b.Chats())
	}
	f, err := b.Media("media/貓.jpg")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var got bytes.Buffer
	if got.ReadFrom(f); got.String() != "喵" {
		t.Error("媒體沒有跟著走")
	}
}

func TestValidate(t *testing.T) {
	files := map[string]string{
		"manifest.json": `{"format":"dixi-chat","version":"1.0","chats":[{"id":"a","platform":"LINE","kind":"party","me":["沒有這個人"]}]}`,
		"people.jsonl":  `{"id":"p","platform":"line","名字":"王小明"}`,
		"chats/a.jsonl": `{"from":"王小明","time":"2026-12-20T13:14:05Z","text":"秘密","parts":[{"type":"money","kind":"red_packet","amount":"八十八"}]}` + "\n" +
			`{"from":"p","time":"2026-12-19T13:14:05Z","text":"秘密","王小明":1,"parts":[{"type":"solitaire"}]}`,
	}
	a, _ := Open(bg, mapFS(files), Limits{})
	r, err := a.Validate(bg)
	if err != nil || r.OK() || r.Messages != 2 {
		t.Fatal(err, r)
	}
	var all []string
	for _, i := range r.Issues.List {
		all = append(all, i.String())
	}
	text := strings.Join(all, "\n")
	for _, want := range []string{"chats/a.jsonl 第 1 行：from people.jsonl 裡沒有", "parts[0].amount 只能是數字", "第 2 行：time 比前一則早", "parts[0].type 不是共同的種類",
		"manifest.json：chats[0].kind", "chats[0].me[0]", "第 2 行：有不認得的欄位"} {
		if !strings.Contains(text, want) {
			t.Errorf("沒有回報：%s", want)
		}
	}
	for _, no := range []string{"王小明", "秘密", "八十八", "沒有這個人"} {
		if strings.Contains(text, no) {
			t.Errorf("回報帶出了內容 %s：\n%s", no, text)
		}
	}
}

func TestIDs(t *testing.T) {
	if NewID("line", "ab", "c") == NewID("line", "a", "bc") || NewID("line", "x") != NewID("line", "x") {
		t.Error("編號不固定或會撞在一起")
	}
	if !SafeID(NewID("微信", "王小明")) || !SafeID("a_B-9") || SafeID("a.b") || SafeID("COM1") || SafeID("") || SafeID(strings.Repeat("a", 81)) {
		t.Error("SafeID 不對")
	}
}

func TestOmitsNothingTyped(t *testing.T) {
	// 0 和 false 有意義的欄位要留著。
	in := `{"out":false,"time":"2026-12-20T13:14:05Z","parts":[{"type":"call","seconds":0,"size":0}],"reactions":[],"mentions":[]}`
	var m Message
	if err := json.Unmarshal([]byte(in), &m); err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(m)
	same(t, "訊息", []byte(in), out)
	if !reflect.DeepEqual(m.Parts[0].Seconds, new(0.0)) {
		t.Error("秒數不見了")
	}
}
