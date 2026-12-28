package core_test

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/chatfile"
	"dixi/internal/core"
	"dixi/internal/store"
	"dixi/internal/tonetest"
)

// everything 是一個有各種平台的資料庫，都是虛構的。
func everything(t *testing.T) *core.Core {
	t.Helper()
	return filled(t, map[string]func(string) error{"a": tonetest.WriteFixture, "b": tonetest.WriteSealed, "c": tonetest.WriteDiscord, "d": tonetest.WriteLine,
		"e": tonetest.WriteServers, "f": tonetest.WriteGroups, "g": tonetest.WriteSystem, "h": tonetest.WriteNotices})
}

// packages 是有官方資料包（只有你說的話），又有一部分頻道兩種都有。
func packages(t *testing.T) *core.Core {
	t.Helper()
	return filled(t, map[string]func(string) error{"a": func(dir string) error { return tonetest.WritePackage(dir, tonetest.Pack{}) },
		"b": func(dir string) error {
			return tonetest.WriteDirect(dir, time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC), tonetest.Nicks{}, 3, true)
		}})
}

func filled(t *testing.T, from map[string]func(string) error) *core.Core {
	t.Helper()
	c := blank(t)
	var in []string
	for name, fn := range from {
		dir := filepath.Join(t.TempDir(), name)
		if err := fn(dir); err != nil {
			t.Fatal(err)
		}
		in = append(in, dir)
	}
	slices.Sort(in)
	if _, err := c.Import(in, nil); err != nil {
		t.Fatal(err)
	}
	return c
}

func blank(t *testing.T) *core.Core {
	t.Helper()
	c, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

// rows 是資料庫裡的每一則，一則一行，排好順序。
func rows(t *testing.T, c *core.Core) (out []string) {
	t.Helper()
	c.Close()
	db, err := store.Open(filepath.Join(c.Dir, "dixi.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Full(func(x *chat.Conv) bool {
		out = append(out, fmt.Sprintf("對話 %q %q %q %q %q %q %q %q %q", x.ID, x.Source, x.Title, x.People, x.Kind, x.Parent, x.Precision, x.Channel+"|"+x.Folder+"|"+x.Type, same(x.JSON)))
		return true
	}, func(x *chat.Conv, m chat.Msg) error {
		out = append(out, fmt.Sprintf("%s %d %q %q %d %d %v %q %q %q %d %s", x.ID, m.T, m.Who, m.Text, m.Kind, m.Pic, m.Lone, m.More.ID, m.More.By, m.More.Reply, m.More.Edited, same(m.More.JSON)))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

// same 是同樣的內容寫成一樣的順序。
func same(s string) string {
	var x any
	if json.Unmarshal([]byte(s), &x) != nil {
		return s
	}
	b, _ := json.Marshal(x)
	return string(b)
}

func compare(t *testing.T, want, got []string) {
	t.Helper()
	n := 0
	show := func(what string, a, b []string) {
		for _, l := range a {
			if _, ok := slices.BinarySearch(b, l); !ok {
				if n++; n <= 12 {
					t.Errorf("%s：%s", what, l)
				}
			}
		}
	}
	show("少了", want, got)
	show("少了", want, got)
	n = 0
	show("多了", got, want)
	if len(want) != len(got) || n > 0 {
		t.Errorf("原本 %d 行，現在 %d 行，不一樣的有 %d 行", len(want), len(got), n)
	}
}

func valid(t *testing.T, file string) *chatfile.Report {
	t.Helper()
	r, err := chatfile.Validate(context.Background(), file, chatfile.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range r.Issues.List {
		t.Errorf("檢查：%s", i)
	}
	return r
}

func TestShareRoundTrip(t *testing.T) {
	t.Run("各平台", func(t *testing.T) { roundTrip(t, everything(t)) })
	t.Run("資料包", func(t *testing.T) { roundTrip(t, packages(t)) })
}

func roundTrip(t *testing.T, c *core.Core) {
	before := rows(t, c)
	file := filepath.Join(t.TempDir(), core.ShareName(false, false))
	sum, err := c.Share(t.Context(), file, core.Share{Private: true}, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r := valid(t, file); r.Messages != sum.Msgs || sum.Skipped != 0 {
		t.Errorf("寫了 %d 則、略過 %d 則，檢查時讀到 %d 則", sum.Msgs, sum.Skipped, r.Messages)
	}
	ps, err := c.People()
	if err != nil {
		t.Fatal(err)
	}
	if n := (core.Share{Private: true}).Sharing(ps); n.Chats != sum.Chats || n.Msgs != sum.Msgs {
		t.Errorf("先說會存 %d 個 %d 則，結果是 %d 個 %d 則", n.Chats, n.Msgs, sum.Chats, sum.Msgs)
	}

	again, err := c.Import([]string{file}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if again.Added != 0 || again.Convs != 0 || again.Bad != 0 {
		t.Errorf("匯入回原本的：%+v", again)
	}
	d := blank(t)
	r, err := d.Import([]string{file}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Added != sum.Msgs {
		t.Errorf("存了 %d 則，空的讀進 %d 則", sum.Msgs, r.Added)
	}
	compare(t, before, rows(t, d))
	compare(t, before, rows(t, c))
	for src, who := range c.Settings().Me {
		if d.Settings().Me[src] != who {
			t.Errorf("%s 的你應該直接知道", src)
		}
	}

	// 同樣的東西再存一次，內容要一樣
	file2 := filepath.Join(t.TempDir(), "again.zip")
	if _, err := d.Share(t.Context(), file2, core.Share{Private: true}, false, nil); err != nil {
		t.Fatal(err)
	}
	if a, b := inside(t, file), inside(t, file2); a != b {
		t.Error("從匯入的那份再存一次，聊天內容不一樣")
	}
}

// inside 是 zip 裡所有聊天的指紋，manifest 有匯出時間所以不算。
func inside(t *testing.T, file string) string {
	z, err := zip.OpenReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	h := sha256.New()
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, "chats/") {
			r, _ := f.Open()
			io.WriteString(h, f.Name)
			io.Copy(h, r)
			r.Close()
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func TestShareChatLab(t *testing.T) {
	t.Run("各平台", func(t *testing.T) { shareLab(t, everything(t), false) })
	t.Run("資料包", func(t *testing.T) { shareLab(t, packages(t), true) })
}

func shareLab(t *testing.T, c *core.Core, lone bool) {
	before := rows(t, c)
	dir := filepath.Join(t.TempDir(), "lab")
	plan, err := c.PlanShare(t.Context(), core.Share{Private: true, ChatLab: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	sum, err := c.Share(t.Context(), dir, core.Share{Private: true, ChatLab: true}, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Msgs != sum.Msgs || plan.Chats != sum.Chats || !slices.Equal(plan.Losses, sum.Losses) || len(sum.Losses) == 0 {
		t.Errorf("先說的跟寫出來的不一樣：%+v %+v", plan, sum)
	}
	if got := slices.ContainsFunc(sum.Losses, func(l chatfile.Loss) bool { return l.Code == "lone" }); got != lone {
		t.Errorf("只有你說的話，放不進 ChatLab 要說：%v", sum.Losses)
	}
	fs, _ := os.ReadDir(dir)
	if len(fs) != sum.Chats {
		t.Errorf("%d 個聊天寫成 %d 個檔案", sum.Chats, len(fs))
	}
	for _, f := range fs {
		valid(t, filepath.Join(dir, f.Name()))
	}
	r, err := c.Import([]string{dir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Added != 0 || r.Convs != 0 {
		t.Errorf("匯入回原本的：%+v，要問的 %d 組", r, len(c.Settings().Maybe))
	}
	compare(t, before, rows(t, c))

	d := blank(t)
	if r, err = d.Import([]string{dir}, nil); err != nil {
		t.Fatal(err)
	}
	if r.Added != sum.Msgs {
		t.Errorf("存了 %d 則，空的讀進 %d 則", sum.Msgs, r.Added)
	}
	if r, err = d.Import([]string{dir}, nil); err != nil || r.Added != 0 {
		t.Errorf("同一份再匯入一次：%+v %v", r, err)
	}
}

func TestSharePrivate(t *testing.T) {
	c := everything(t)
	ps, err := c.People()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(ps, func(p store.Person) bool { return !p.Room && p.Msgs > 0 })
	if err := c.Tag(ps[i].ID, chat.Private); err != nil {
		t.Fatal(err)
	}
	all, err := c.PlanShare(t.Context(), core.Share{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	with, err := c.PlanShare(t.Context(), core.Share{Private: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if all.Private != 1 || with.Msgs-all.Msgs != ps[i].Msgs {
		t.Errorf("私密的 %d 則應該不在裡面：%+v %+v", ps[i].Msgs, all, with)
	}
	if _, err := c.PlanShare(t.Context(), core.Share{Who: []string{ps[i].ID}}, nil); err == nil {
		t.Error("只選私密的人又沒說要，應該什麼都不存")
	}
	file := filepath.Join(t.TempDir(), "one.json")
	one := ps[slices.IndexFunc(ps, func(p store.Person) bool {
		return !p.Room && p.Msgs > 0 && len(p.Accounts) == 1 && p.ID != ps[i].ID
	})]
	if got, err := c.Share(t.Context(), file, core.Share{Who: []string{one.ID}, ChatLab: true}, false, nil); err != nil || got.Msgs != one.Msgs {
		t.Errorf("只存一個人：%+v %v", got, err)
	}
	valid(t, file)
	if _, err := c.Share(t.Context(), file, core.Share{Who: []string{one.ID}, ChatLab: true}, false, nil); err == nil {
		t.Error("已經有檔案了，不能直接蓋掉")
	}
	if _, err := c.Share(t.Context(), filepath.Join(t.TempDir(), "x.json"), core.Share{ChatLab: true}, false, nil); err == nil {
		t.Error("好幾個聊天不能存成一個 ChatLab 檔案")
	}
}

// 檔案裡不能有上網位置、電腦上的位置，也不能寫使用者的設定。
func TestShareClean(t *testing.T) {
	c := blank(t)
	src := t.TempDir()
	at := func(s int) string { return time.Date(2025, 3, 1, 12, 0, s, 0, time.UTC).Format(time.RFC3339) }
	lines := `{"id":"m1","time":"` + at(1) + `","from":"p1","text":"虛構的一句","extra":{"x":{"ip_address":"203.0.113.9","file":"C:\\Users\\nobody\\secret.txt","n":3}}}
{"id":"m2","time":"` + at(2) + `","from":"p2","text":"回你","reply_to":{"id":"m1"},"parts":[{"type":"photo","name":"a.jpg","url":"file:///C:/Users/nobody/a.jpg"}]}
`
	write(t, filepath.Join(src, "manifest.json"), `{"format":"dixi-chat","version":"1.0","chats":[{"id":"c1","platform":"whatsapp","kind":"direct","name":"阿虛","me":["p2"],"members":[{"person":"p1"},{"person":"p2"}]}]}`)
	write(t, filepath.Join(src, "people.jsonl"), `{"id":"p1","platform":"whatsapp","name":"阿虛","ids":[{"type":"phone","value":"+000111"}]}
{"id":"p2","platform":"whatsapp","name":"我自己","ids":[{"type":"phone","value":"+000222"}]}
`)
	write(t, filepath.Join(src, "chats", "c1.jsonl"), lines)
	r, err := c.Import([]string{src}, nil)
	if err != nil || r.Added != 2 {
		t.Fatal(r, err)
	}
	if c.Settings().Me["whatsapp"] != "我自己" {
		t.Errorf("檔案有寫哪個是你：%v", c.Settings().Me)
	}
	ps, _ := c.People()
	c.Tag(ps[0].ID, chat.Friend)
	out := filepath.Join(t.TempDir(), "out")
	if _, err := c.Share(t.Context(), out, core.Share{}, false, nil); err != nil {
		t.Fatal(err)
	}
	valid(t, out)
	filepath.WalkDir(out, func(p string, d os.DirEntry, err error) error {
		if strings.Contains(d.Name(), "阿虛") {
			t.Error("檔名有人名")
		}
		if d.IsDir() {
			return nil
		}
		b, _ := os.ReadFile(p)
		if s := regexp.MustCompile(`203\.0|Users|nobody|friend|ip_address`).Find(b); s != nil {
			t.Errorf("%s 裡有「%s」", d.Name(), s)
		}
		return nil
	})
}

func write(t *testing.T, file, s string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(file), 0o755)
	if err := os.WriteFile(file, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

// lab 是別的工具寫的 ChatLab 檔案。
func lab(owner, kind string, from time.Time, says ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `{"chatlab":{"version":"0.0.2","exportedAt":%d},"meta":{"name":"阿虛","platform":"wechat","type":%q,"ownerId":%q},"members":[{"platformId":"wxid_me","accountName":"小我"},{"platformId":"wxid_them","accountName":"阿虛"}],"messages":[`, from.Unix(), kind, owner)
	for i, s := range says {
		if i > 0 {
			b.WriteByte(',')
		}
		who := []string{"wxid_me", "wxid_them"}[i%2]
		fmt.Fprintf(&b, `{"sender":%q,"accountName":"x","timestamp":%d,"type":0,"content":%q}`, who, from.Unix()+int64(i), s)
	}
	b.WriteString("]}")
	return b.String()
}

// 換了檔名、內容多了幾則的同一個聊天要接在一起；名字一樣但編號不同的不是同一個人。
func TestChatLabAgain(t *testing.T) {
	c, dir := blank(t), t.TempDir()
	day := time.Date(2025, 5, 1, 9, 0, 0, 0, time.UTC)
	a, b := filepath.Join(dir, "隨便取的名字.json"), filepath.Join(dir, "另一個.json")
	write(t, a, lab("wxid_me", "private", day, "在嗎", "在", "吃飯沒", "吃了", "好", "好"))
	write(t, b, lab("wxid_me", "private", day, "在嗎", "在", "吃飯沒", "吃了", "好", "好", "那走吧", "走"))
	if r, err := c.Import([]string{a}, nil); err != nil || r.Added != 6 || r.Convs != 1 {
		t.Fatal(r, err)
	}
	if r, err := c.Import([]string{b}, nil); err != nil || r.Added != 2 || r.Convs != 0 || r.Repeated != 6 {
		t.Fatal(r, err)
	}
	if c.Settings().Me["wechat"] != "小我" {
		t.Errorf("檔案有寫哪個是你：%v", c.Settings().Me)
	}
	if got := chat.SourceName("wechat"); got != "微信" {
		t.Error(got)
	}
	other := strings.ReplaceAll(lab("wxid_me", "private", day, "誰", "我"), "wxid_them", "wxid_other")
	write(t, a, other)
	if r, err := c.Import([]string{a}, nil); err != nil || r.Convs != 1 {
		t.Fatal(r, err)
	}
	if n := len(c.Settings().Maybe); n != 0 {
		t.Errorf("編號不一樣就不是同一個人，不用問：%d", n)
	}
}

// 本來有的沒有平台編號時，只有名稱一樣，要問；使用者說是就合併，重複的只算一次。
func TestChatLabMaybe(t *testing.T) {
	c, dir := blank(t), t.TempDir()
	if err := tonetest.WriteFixture(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Import([]string{dir}, nil); err != nil {
		t.Fatal(err)
	}
	ps, _ := c.People()
	i := slices.IndexFunc(ps, func(p store.Person) bool {
		return !p.Room && p.Msgs > 5 && len(p.Accounts) == 1 && p.Accounts[0].Source == "instagram"
	})
	p := ps[i]
	file := filepath.Join(t.TempDir(), "x.json")
	if _, err := c.Share(t.Context(), file, core.Share{Who: []string{p.ID}, ChatLab: true}, false, nil); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(file)
	n := 0
	seen := map[string]string{}
	s := regexp.MustCompile(`instagram-[0-9a-f]{24}`).ReplaceAllStringFunc(string(b), func(x string) string { // 換成別的工具會寫的編號
		if seen[x] == "" {
			n++
			seen[x] = fmt.Sprintf("1784000%d", n)
		}
		return seen[x]
	})
	write(t, file, s)
	r, err := c.Import([]string{file}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Convs != 1 || len(c.Settings().Maybe) != 1 {
		t.Fatalf("不能自己合併，要問：%+v %v", r, c.Settings().Maybe)
	}
	tw, err := c.Twins()
	if err != nil {
		t.Fatal(err)
	}
	k := slices.IndexFunc(tw.Pairs, func(x core.Twin) bool { return x.A.ID == p.ID && strings.Contains(x.Why[0], "一模一樣") })
	if k < 0 {
		t.Fatalf("要問的裡面沒有這一組：%+v", tw.Pairs)
	}
	was := said(t, c)
	if _, err := c.Merge(tw.Pairs[k].A.ID, tw.Pairs[k].B.ID); err != nil {
		t.Fatal(err)
	}
	if now := said(t, c); was-now < p.Msgs-2 {
		t.Errorf("合併後重複的只算一次：%d → %d，那份有 %d 則", was, now, p.Msgs)
	}
	if tw, _ = c.Twins(); slices.ContainsFunc(tw.Pairs, func(x core.Twin) bool { return x.A.ID == p.ID && strings.Contains(x.Why[0], "一模一樣") }) {
		t.Error("合併過了還在問")
	}
}

func said(t *testing.T, c *core.Core) (n int) {
	t.Helper()
	s, _, err := c.Load("")
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.Analyze(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range r.Sources {
		n += x.Msgs
	}
	return n
}
