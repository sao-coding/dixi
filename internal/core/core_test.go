package core_test

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/core"
	"dixi/internal/store"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

func setup(t *testing.T) (*core.Core, string) {
	src, dir := t.TempDir(), filepath.Join(t.TempDir(), "有 空白#和%的資料夾")
	if err := tonetest.WriteFixture(src); err != nil {
		t.Fatal(err)
	}
	if err := tonetest.WriteSealed(src); err != nil {
		t.Fatal(err)
	}
	c, err := core.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c, src
}

func who(t *testing.T, c *core.Core, name, source string) store.Person {
	t.Helper()
	ps, err := c.People()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ps {
		if p.Name == name && slices.ContainsFunc(p.Accounts, func(a store.Account) bool { return a.Source == source }) {
			return p
		}
	}
	t.Fatalf("找不到 %s：%+v", name, ps)
	return store.Person{}
}

func TestStore(t *testing.T) {
	c, src := setup(t)
	if !c.Empty() {
		t.Error("一開始就有資料")
	}
	ig, fb := filepath.Join(src, "instagram-test"), filepath.Join(src, "messenger-sealed")
	r, err := c.Import([]string{ig}, nil)
	if err != nil || r.Convs != 14 || r.Added == 0 || r.Repeated != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	// 直接讀檔和從資料庫讀，結果要一模一樣
	lib, err := chat.Load([]string{ig}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := tone.Analyze(lib, tone.Options{})
	got, err := c.Analyze(&core.State{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Examples) != len(want.Examples) || got.Stats.Total != want.Stats.Total || got.Usable != want.Usable {
		t.Errorf("資料庫算的不一樣：%d/%d %d/%d", got.Stats.Total, want.Stats.Total, got.Usable, want.Usable)
	}
	for i := range want.Examples {
		if got.Examples[i].ID != want.Examples[i].ID {
			t.Fatal("挑到的對話不一樣")
		}
	}
	// 再匯入一次不會重複，換一份會加進來
	if r, _ = c.Import([]string{ig}, nil); r.Added != 0 || r.Convs != 0 || r.Repeated == 0 {
		t.Errorf("重複匯入：%+v", r)
	}
	if r, _ = c.Import([]string{fb}, nil); r.Convs != 3 || r.Added == 0 {
		t.Errorf("加一份：%+v", r)
	}
	if xs, _ := c.Imports(); len(xs) != 3 {
		t.Errorf("匯入紀錄 %v", xs)
	}
	os.RemoveAll(ig) // 原始檔搬走也能重算
	if _, err := c.Analyze(&core.State{}); err != nil {
		t.Error(err)
	}
}

func TestPeople(t *testing.T) {
	c, src := setup(t)
	if _, err := c.Import([]string{src}, nil); err != nil {
		t.Fatal(err)
	}
	same := func() []core.Twin {
		x, err := c.Twins()
		if err != nil {
			t.Fatal(err)
		}
		return x.Pairs
	}
	x := same()
	if len(x) != 1 || x[0].A.Name != "王大明" || x[0].B.Name != "王大明" { // 兩個「Instagram 使用者」不能猜成同一個人
		t.Fatalf("猜同一人：%+v", x)
	}
	if err := c.NotSame(x[0].B.ID, x[0].A.ID); err != nil || len(same()) != 0 {
		t.Error("說過不是同一個人還在問")
	}
	if err := c.Unsure(x[0].A.ID, x[0].B.ID); err != nil || len(same()) != 1 {
		t.Error("收回「不是」之後沒有再出現")
	}
	a, b, gong := who(t, c, "王大明", "instagram"), who(t, c, "王大明", chat.SealedSource), who(t, c, "阿公", chat.SealedSource)
	if err := c.Tag(b.ID, chat.Friend); err != nil {
		t.Fatal(err)
	}
	if c.Tag(b.ID, "亂寫") == nil || c.Tag("沒有這個人", chat.Friend) == nil {
		t.Error("亂標關係沒有擋")
	}
	if _, err := c.Merge(a.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	if m := who(t, c, "王大明", "instagram"); len(m.Accounts) != 2 || m.Relation != chat.Friend || m.Msgs != a.Msgs+b.Msgs {
		t.Errorf("合併：%+v", m)
	}
	// 先刪別人，再拆開，被併掉的那個要完整回來
	if n, err := c.Forget(gong.ID); err != nil || n != gong.Msgs {
		t.Errorf("刪掉 %d 則，應該是 %d：%v", n, gong.Msgs, err)
	}
	if err := c.Split(a.ID); err != nil {
		t.Fatal(err)
	}
	if s := who(t, c, "王大明", chat.SealedSource); s.ID != b.ID || s.Msgs != b.Msgs || s.Relation != chat.Friend {
		t.Errorf("拆開：%+v", s)
	}
	// 刪掉的人再匯入同一份也不會回來，資料庫檔案裡也找不到他說過的話
	if r, err := c.Import([]string{src}, nil); err != nil || r.Added != 0 {
		t.Errorf("刪掉的又回來了：%+v %v", r, err)
	}
	ps, _ := c.People()
	if slices.ContainsFunc(ps, func(p store.Person) bool { return p.Name == "阿公" }) {
		t.Error("刪掉的人還在")
	}
	c.Close()
	fs, _ := filepath.Glob(filepath.Join(c.Dir, "dixi.db*"))
	for _, f := range fs {
		if b, _ := os.ReadFile(f); strings.Contains(string(b), "什麼時候回來看我") {
			t.Errorf("%s 裡還有刪掉的內容", filepath.Base(f))
		}
	}
}

func TestStateVersions(t *testing.T) {
	c, src := setup(t)
	c.Import([]string{src}, nil)
	s := &core.State{}
	r, err := c.Analyze(s)
	if err != nil {
		t.Fatal(err)
	}
	s.Result = r
	ans := map[string][]string{}
	for _, q := range r.Questions {
		ans[q.ID] = q.Reply
	}
	s.Skill = "舊的"
	s.Adopt("第一版", "做的", "m", ans)
	s.Guesses = map[string]core.Guess{r.Questions[0].ID: {Right: false}}
	s.Skill = "第一版，改過"
	s.Adopt("第二版", "改的", "m", nil)
	if err := c.Save(s); err != nil {
		t.Fatal(err)
	}
	s, _, err = c.Load("")
	if err != nil || len(s.Versions) != 3 {
		t.Fatalf("%v %+v", err, s.Versions)
	}
	v := s.Versions[1]
	if s.Versions[0].Skill != "舊的" || v.Skill != "第一版，改過" || v.N != 1 || v.Fooled != 1 || v.Off != 0 || s.Versions[2].Off != -1 || len(v.Examples) != len(s.Examples()) || v.Until == 0 {
		t.Errorf("版本紀錄不對：%+v", v)
	}
	if err := s.Restore(v.T); err != nil || s.Skill != "第一版，改過" || len(s.Quiz()) == 0 || len(s.Versions) != 3 {
		t.Errorf("還原：%v %q", err, s.Skill)
	}
	if s.Restore(123) == nil {
		t.Error("沒有的版本也能還原")
	}
}

func TestWipe(t *testing.T) {
	c, src := setup(t)
	c.Import([]string{src}, nil)
	c.Save(&core.State{Skill: "x"})
	os.WriteFile(filepath.Join(c.Dir, "別人的.txt"), nil, 0o644)
	if err := c.Wipe(); err != nil {
		t.Fatal(err)
	}
	if s, _, _ := c.Load(""); s.Skill != "" || !c.Empty() {
		t.Error("沒有刪乾淨")
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "別人的.txt")); err != nil {
		t.Error("刪到別人的檔案了")
	}
}

func TestOthers(t *testing.T) {
	c, src := setup(t)
	c.Import([]string{src}, nil)
	p := who(t, c, "林小華", "instagram")
	s := &core.State{Target: p.ID, Name: p.Name}
	r, err := c.Analyze(s)
	if err != nil {
		t.Fatal(err)
	}
	s.Result = r
	c.Save(s)
	if ts := c.Targets(); len(ts) != 1 || ts[0].Name != "林小華" {
		t.Errorf("%+v", ts)
	}
	if ps, err := c.Search(s, "", 5); err != nil || len(ps) != 5 || len(ps[0].Full) == 0 {
		t.Errorf("找對話：%d %v", len(ps), err)
	}
	d := t.TempDir()
	if a, b, err := c.ExportTraining(s, d); err != nil || a == 0 || b == 0 {
		t.Errorf("匯出：%d %d %v", a, b, err)
	}
	c.Forget(p.ID) // 刪掉這個人，模仿他的進度也要刪
	if len(c.Targets()) != 0 {
		t.Error("模仿的進度還在")
	}
}

func TestFileName(t *testing.T) {
	for in, want := range map[string]string{"My Tone": "my-tone", "  小明 tone_2 ": "tone-2", "小明": "", "a--b": "a-b"} {
		if got := core.FileName(in); got != want {
			t.Errorf("%q 變成 %q", in, got)
		}
	}
}

// 舊版匯入 Discord 時只記了人名。算的時候要自己補進來，刪掉的人不能跑回來。
func TestCatchUp(t *testing.T) {
	c, src := setup(t)
	if err := tonetest.WriteDiscord(src); err != nil {
		t.Fatal(err)
	}
	ig, dc := filepath.Join(src, "instagram-test"), filepath.Join(src, "discord")
	if _, err := c.Import([]string{ig}, nil); err != nil {
		t.Fatal(err)
	}
	c.Close()
	db, err := sql.Open("sqlite", filepath.Join(c.Dir, "dixi.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO facts(k, v) VALUES('discord', 9)"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s := &core.State{Paths: []string{ig, dc}}
	r, err := c.Analyze(s)
	if err != nil {
		t.Fatal(err)
	}
	if x := r.Sources[len(r.Sources)-1]; x.Name != "discord" || x.Msgs == 0 {
		t.Fatalf("%+v", r.Sources)
	}
	p := who(t, c, "測試伺服器", "discord")
	if len(p.Accounts) != 1 {
		t.Errorf("一個伺服器算成 %d 個帳號", len(p.Accounts))
	}
	if _, err := c.Forget(p.ID); err != nil {
		t.Fatal(err)
	}
	if r, err = c.Analyze(s); err != nil || r.Sources[len(r.Sources)-1].Name == "discord" {
		t.Errorf("刪掉又跑回來 %v", err)
	}
}

// 舊版匯入的資料庫和舊進度：不用重新匯入就會去掉自動回覆，再匯入同一份也不會重複。
func TestNotices(t *testing.T) {
	src := t.TempDir()
	if err := tonetest.WriteNotices(src); err != nil {
		t.Fatal(err)
	}
	c, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	ig := filepath.Join(src, "instagram-notice")
	first, err := c.Import([]string{ig}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.Analyze(&core.State{})
	if err != nil {
		t.Fatal(err)
	}
	dirty := func(ps []tone.Pair) bool {
		return slices.ContainsFunc(ps, func(p tone.Pair) bool {
			return slices.ContainsFunc(tonetest.Canned, func(w string) bool { return strings.Contains(fmt.Sprint(p.Context, p.Reply), w) })
		})
	}
	// 舊進度：口頭禪是灌出來的，範例裡夾著自動回覆，而且已經做好成品
	old := *r
	old.Stats.Version, old.Profile.Phrases = tone.StatsVersion-1, []tone.Phrase{{Word: "目前不在", Me: 16.9}}
	old.Examples = slices.Clone(r.Examples)
	old.Examples[0].Context = append([]tone.Turn{{Me: true, Msgs: []string{tonetest.AutoReply[0]}}}, old.Examples[0].Context...)
	old.Examples[1].ID, old.Examples[1].Reply = "沒有了", []string{tonetest.AutoReply[0]}
	if !dirty(old.Examples) {
		t.Fatal("測試資料不對")
	}
	for _, skill := range []string{"", "做好的"} {
		if err := c.Save(&core.State{Result: &old, Skill: skill, Paths: []string{ig}}); err != nil {
			t.Fatal(err)
		}
		s, _, err := c.Load("")
		if err != nil {
			t.Fatal(err)
		}
		got, err := c.Analyze(s)
		if err != nil {
			t.Fatal(err)
		}
		if got.Stats.Version != tone.StatsVersion || dirty(got.Examples) || dirty(got.Questions) || slices.ContainsFunc(got.Profile.Phrases, func(p tone.Phrase) bool { return p.Word == "目前不在" }) {
			t.Errorf("舊的還在：%+v", got.Profile.Phrases)
		}
	}
	if again, err := c.Import([]string{ig}, nil); err != nil || again.Added != 0 || again.Repeated != first.Added {
		t.Errorf("重複匯入 %+v，第一次 %+v %v", again, first, err)
	}
	// 存的 kind 要跟舊版一樣，不然舊資料庫再匯入會重複
	c.Close()
	db, err := sql.Open("sqlite", filepath.Join(c.Dir, "dixi.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM messages WHERE kind<>0`).Scan(&n); err != nil || n != 0 {
		t.Errorf("有 %d 則的 kind 變了 %v", n, err)
	}
}
