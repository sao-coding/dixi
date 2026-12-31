package core_test

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/core"
	"dixi/internal/store"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

func open(t *testing.T, dir string) *core.Core {
	t.Helper()
	c, err := core.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, c *core.Core) *tone.Result {
	t.Helper()
	r, err := c.Analyze(&core.State{})
	must(t, err)
	return r
}

// 分析要好幾秒，這時候改設定、存進度不能跟著等。
func TestAnalyzeDoesNotBlock(t *testing.T) {
	src := t.TempDir()
	must(t, tonetest.WriteBig(src))
	c := open(t, t.TempDir())
	_, err := c.Import([]string{src}, nil)
	must(t, err)
	read(t, c) // 先把紀錄讀好，下面只量計算
	s, _, err := c.Load("")
	must(t, err)
	done := make(chan time.Duration, 1)
	go func() {
		at := time.Now()
		if _, err := c.Analyze(&core.State{}); err != nil {
			t.Error(err)
		}
		done <- time.Since(at)
	}()
	time.Sleep(20 * time.Millisecond)
	var worst time.Duration
	for n := 0; ; n++ {
		at := time.Now()
		must(t, c.SetSettings(func(s *core.Settings) { s.NoCheck = !s.NoCheck }))
		c.Settings()
		must(t, c.Save(s))
		c.Targets()
		worst = max(worst, time.Since(at))
		select {
		case all := <-done:
			t.Logf("分析 %v，改了 %d 次設定，最久等 %v", all, n+1, worst)
			if all < 200*time.Millisecond {
				t.Fatal("分析太快，量不出來")
			}
			if n < 3 || worst > all/3 {
				t.Errorf("分析 %v 的時候，改設定要等 %v", all, worst)
			}
			return
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// 分析到一半做別的事，結果都要是最新的。
func TestChangeWhileAnalyzing(t *testing.T) {
	src := t.TempDir()
	must(t, tonetest.WriteBig(src))
	c := open(t, t.TempDir())
	_, err := c.Import([]string{src}, nil)
	must(t, err)
	all := read(t, c)
	during := func(what string, change func() error, ok func(*tone.Result, error) bool) {
		t.Helper()
		got := make(chan func() (*tone.Result, error), 1)
		go func() {
			r, err := c.Analyze(&core.State{})
			got <- func() (*tone.Result, error) { return r, err }
		}()
		time.Sleep(30 * time.Millisecond)
		must(t, change())
		if r, err := (<-got)(); !ok(r, err) {
			t.Errorf("%s之後還是舊的：%v", what, err)
		}
	}
	during("改屏蔽", func() error {
		return c.SetMute(func(m *chat.Mute) { m.Rules = []chat.Rule{{Text: "好啊"}} })
	}, func(r *tone.Result, err error) bool { return err == nil && r.Stats.Total < all.Stats.Total })
	must(t, c.SetMute(func(m *chat.Mute) { m.Rules = nil }))
	during("改範圍", func() error { return c.SetSettings(func(s *core.Settings) { s.Years = 2 }) },
		func(r *tone.Result, err error) bool { return err == nil && r.Stats.Total < all.Stats.Total })
	must(t, c.SetSettings(func(s *core.Settings) { s.Years = 0 }))
	p := who(t, c, "大量一", "facebook")
	during("刪掉一個人", func() error { _, err := c.Forget(p.ID); return err },
		func(r *tone.Result, err error) bool {
			return err == nil && !slices.ContainsFunc(r.Stats.People, func(x tone.Person) bool { return x.ID == p.ID })
		})
	during("全部刪掉", c.Wipe, func(_ *tone.Result, err error) bool { return err == chat.ErrNoChats })

	// 很多件事一起來，不能卡死也不能壞掉
	_, err = c.Import([]string{src}, nil)
	must(t, err)
	var wg sync.WaitGroup
	for _, fn := range []func() error{
		func() error { _, err := c.Analyze(&core.State{}); return err },
		func() error { _, err := c.Twins(); return err },
		func() error { _, _, err := c.Muted(); return err },
		func() error { _, err := c.Search(&core.State{}, "好", 5); return err },
		func() error { return c.SetMe("facebook", "測試本人") },
		func() error { return c.Save(&core.State{Skill: "x"}) },
		func() error { _, _, err := c.Load(""); return err },
		func() error { return c.Tag(who(t, c, "大量二", "facebook").ID, chat.Friend) },
	} {
		wg.Go(func() {
			for range 3 {
				if err := fn(); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
}

// made 做一份「像某人的 AI」。
func made(t *testing.T, c *core.Core, p store.Person, skill string) {
	t.Helper()
	s, _, err := c.Load(p.ID)
	must(t, err)
	s.Name = p.Name
	s.Result, err = c.Analyze(s)
	must(t, err)
	s.SkipPairs = map[string]bool{s.Result.Examples[0].ID: true}
	if skill != "" {
		s.Adopt(skill, "第一次做", "m", nil)
	}
	must(t, c.Save(s))
	must(t, c.SaveDots(p.ID, s.Result.Dots))
}

func load(t *testing.T, c *core.Core, id string) *core.State {
	t.Helper()
	s, _, err := c.Load(id)
	must(t, err)
	return s
}

// 做過語氣的人合併帳號，那份進度要跟著走；復原和拆開要回到原本的帳號。
func TestMergeKeepsProgress(t *testing.T) {
	c, src := setup(t)
	_, err := c.Import([]string{src}, nil)
	must(t, err)
	a, b := who(t, c, "林小華", "instagram"), who(t, c, "王大明", chat.SealedSource)
	made(t, c, b, "只有一份")
	must(t, c.SetSettings(func(s *core.Settings) { s.Current = b.ID }))
	before := load(t, c, b.ID)

	// 只有被併掉的那邊做過
	undo, err := c.Merge(a.ID, b.ID)
	must(t, err)
	s := load(t, c, a.ID)
	if s.Skill != "只有一份" || s.Name != "林小華" || len(s.Versions) != 1 || c.Settings().Current != a.ID || len(c.Targets()) != 1 {
		t.Fatalf("沒有跟著併過去：%q %q %d 版，現在是 %s，%+v", s.Name, s.Skill, len(s.Versions), c.Settings().Current, c.Targets())
	}
	if s.Result, err = c.Analyze(s); err != nil || s.Result.Stats.Total == 0 {
		t.Fatalf("不能重新分析：%v", err)
	}
	if !c.Stale(before) || c.Save(before) != core.ErrMoved { // 畫面上還拿著舊的
		t.Error("舊的那份還存得進去，會蓋掉或留下孤兒")
	}
	s.Adopt("合併後又做的", "重新做", "m", nil)
	must(t, c.Save(s))
	must(t, undo())
	if s = load(t, c, b.ID); s.Skill != "合併後又做的" || len(s.Versions) != 2 || s.Name != "王大明" || c.Settings().Current != b.ID || load(t, c, a.ID).Result != nil {
		t.Fatalf("復原之後：%q %q，現在是 %s", s.Name, s.Skill, c.Settings().Current)
	}

	// 兩邊都做過：用最後做的，另一份在版本紀錄裡
	made(t, c, a, "林小華的")
	undo, err = c.Merge(a.ID, b.ID)
	must(t, err)
	s = load(t, c, a.ID)
	if s.Skill != "林小華的" || len(s.Versions) != 3 || len(s.SkipPairs) != 2 || len(c.Targets()) != 1 {
		t.Fatalf("兩份合在一起：%q %d 版，%d 段不給看", s.Skill, len(s.Versions), len(s.SkipPairs))
	}
	i := slices.IndexFunc(s.Versions, func(v core.Version) bool { return v.Skill == "合併後又做的" })
	if i < 0 || s.Versions[i].Of != b.ID {
		t.Fatalf("看不出是另一個帳號帶來的：%+v", s.Versions)
	}
	must(t, s.Restore(s.Versions[i].T)) // 換成另一份，再改一下
	s.Skill = "換過去再改的"
	must(t, c.Save(s))
	must(t, undo())
	if x, y := load(t, c, a.ID), load(t, c, b.ID); x.Skill != "林小華的" || len(x.Versions) != 1 || y.Skill != "換過去再改的" || len(y.Versions) != 2 || y.Versions[1].Of != "" {
		t.Fatalf("復原之後各自要拿回自己的：%q %d，%q %d", x.Skill, len(x.Versions), y.Skill, len(y.Versions))
	}

	// 重開之後拆開也一樣。版本太多時只刪自己舊的，不刪帶過來的
	_, err = c.Merge(b.ID, a.ID)
	must(t, err)
	c.Close()
	c2 := open(t, c.Dir)
	s = load(t, c2, b.ID)
	for range 25 {
		s.Adopt("新的", "重新做", "m", nil)
	}
	if n := len(slices.DeleteFunc(slices.Clone(s.Versions), func(v core.Version) bool { return v.Of == "" })); n == 0 || len(s.Versions) != 20+n {
		t.Errorf("留了 %d 版，另一份帶來的 %d 版", len(s.Versions), n)
	}
	must(t, c2.Save(s))
	must(t, c2.Split(b.ID))
	x, y := load(t, c2, a.ID), load(t, c2, b.ID)
	if got := []string{x.Skill, y.Skill}; !slices.Contains(got, "新的") || !slices.Contains(got, "林小華的") && !slices.Contains(got, "換過去再改的") || len(c2.Targets()) != 2 {
		t.Errorf("拆開之後：%q", got)
	}
	for _, s := range []*core.State{x, y} {
		if _, err := c2.Analyze(s); err != nil {
			t.Error(err)
		}
	}
	// 刪掉合併過的那個人，兩份都不能留
	_, err = c2.Merge(a.ID, b.ID)
	must(t, err)
	_, err = c2.Forget(a.ID)
	must(t, err)
	if fs, _ := filepath.Glob(filepath.Join(c2.Dir, "*-*.json*")); len(fs) != 0 {
		t.Errorf("還留著 %v", fs)
	}
}

func pairs(t *testing.T) (*core.Core, []string) {
	src := t.TempDir()
	must(t, tonetest.WritePairs(src))
	c := open(t, t.TempDir())
	paths := []string{filepath.Join(src, "facebook-pair"), filepath.Join(src, "messenger-sealed"), filepath.Join(src, "instagram-pair")}
	return c, paths
}

func named(t *testing.T, c *core.Core, name string) (out []store.Person) {
	t.Helper()
	ps, err := c.People()
	must(t, err)
	for _, p := range ps {
		if slices.ContainsFunc(p.Accounts, func(a store.Account) bool { return a.Title == name || strings.HasPrefix(a.Title, name) }) {
			out = append(out, p)
		}
	}
	return out
}

// Messenger 加密前後同名、各只有一個，就是同一個人，不用問。
func TestSealedPairs(t *testing.T) {
	c, paths := pairs(t)
	first, err := c.Import(paths, nil)
	must(t, err)
	r := read(t, c)
	lin := named(t, c, "林一心")
	if len(lin) != 2 || len(lin[0].Accounts)+len(lin[1].Accounts) != 3 { // IG 那個不能自動合
		t.Fatalf("林一心：%+v", lin)
	}
	if lin[0].Accounts[0].Source == "instagram" {
		lin[0], lin[1] = lin[1], lin[0]
	}
	set := c.Settings()
	if len(lin[0].Accounts) != 2 || !set.IsAuto(lin[0]) || set.IsAuto(lin[1]) {
		t.Errorf("沒有合對，或看不出是自動合的：%+v %v", lin[0], set.Auto)
	}
	i := slices.IndexFunc(r.Stats.People, func(p tone.Person) bool { return p.ID == lin[0].ID })
	if i < 0 || r.Stats.People[i].Mine != 140 { // 80+60，重疊的 4 則只算一次
		t.Errorf("重疊的訊息重複算了：%+v", r.Stats.People[max(i, 0)].Mine)
	}
	for name, n := range map[string]int{"Caf": 1, "張二寶": 3, "Facebook 使用者": 2, "讀書會": 1, "家族群": 2} {
		if ps := named(t, c, name); len(ps) != n {
			t.Errorf("%s 應該是 %d 個，卻是 %d 個", name, n, len(ps))
		}
	}
	x, err := c.Twins()
	must(t, err)
	n := 0
	for _, p := range x.Pairs {
		if p.A.Name == "張二寶" && p.B.Name == "張二寶" {
			n++
		}
		if tone.Nameless(p.A.Name) || p.A.Name == "家族群" {
			t.Errorf("不該問 %s", p.A.Name)
		}
	}
	if n != 2 {
		t.Errorf("張二寶加密後有兩個，要問使用者，卻問了 %d 組", n)
	}
	if again, err := c.Import(paths, nil); err != nil || again.Added != 0 || again.Repeated != first.Added {
		t.Errorf("再匯入 %+v %v", again, err)
	}

	// 拆開就是合錯了：重開、再匯入都不能再合回去
	must(t, c.Split(lin[0].ID))
	room := named(t, c, "讀書會")[0]
	must(t, c.Split(room.ID))
	check := func(when string, c *core.Core) {
		t.Helper()
		read(t, c)
		if a, b := named(t, c, "林一心"), named(t, c, "讀書會"); len(a) != 3 || len(b) != 2 {
			t.Errorf("%s又合回去了：%d %d", when, len(a), len(b))
		}
	}
	check("拆開後", c)
	c.Close()
	c = open(t, c.Dir)
	check("重開後", c)
	_, err = c.Import(paths, nil)
	must(t, err)
	check("再匯入後", c)
	if slices.ContainsFunc(named(t, c, "林一心"), c.Settings().IsAuto) {
		t.Error("拆開了還說是自動合的")
	}
}

// 關係、私密、不給 AI 看、選過的名字，都跟自己按合併一樣。先跟 IG 合過的也要接得上。
func TestSealedPairsKeep(t *testing.T) {
	c, paths := pairs(t)
	_, err := c.Import([]string{paths[1], paths[2]}, nil) // 還沒有加密前的
	must(t, err)
	read(t, c)
	lin := named(t, c, "林一心")
	ig, sealed := lin[0], lin[1]
	if ig.Accounts[0].Source != "instagram" {
		ig, sealed = sealed, ig
	}
	_, err = c.Merge(ig.ID, sealed.ID)
	must(t, err)
	must(t, c.Tag(ig.ID, chat.Family))
	made(t, c, ig, "像林一心")
	cafe := named(t, c, "Caf")[0]
	must(t, c.Tag(cafe.ID, chat.Private))
	room := named(t, c, "讀書會")[0]
	must(t, c.Save(&core.State{SkipPeople: map[string]bool{room.ID: true}}))

	_, err = c.Import(paths[:1], nil)
	must(t, err)
	r, err := c.Analyze(load(t, c, ""))
	must(t, err)
	if ps := named(t, c, "林一心"); len(ps) != 1 || ps[0].ID != ig.ID || len(ps[0].Accounts) != 3 || ps[0].Relation != chat.Family || load(t, c, ig.ID).Skill != "像林一心" {
		t.Errorf("跟 IG 合過的沒有接上：%+v", ps)
	}
	if ps := named(t, c, "Caf"); len(ps) != 1 || ps[0].Relation != chat.Private {
		t.Errorf("一邊私密，合併後要是私密：%+v", ps)
	}
	now := named(t, c, "讀書會")
	if len(now) != 1 || !load(t, c, "").SkipPeople[now[0].ID] {
		t.Errorf("說過不給 AI 看的，合併後又給看了：%+v", now)
	}
	for _, p := range slices.Concat(r.Examples, r.Questions) {
		if p.PartnerID == now[0].ID || p.PartnerID == cafe.ID {
			t.Error("不該看的對話被挑進去了")
		}
	}
}

// 舊版的資料庫：沒有重新匯入，第一次算的時候就會合好；以前手動合併時留在舊編號的進度也接得回來。
func TestOldDatabasePairs(t *testing.T) {
	c, paths := pairs(t)
	must(t, c.SetSettings(func(s *core.Settings) { s.Apart = nil }))
	_, err := c.Import(paths, nil)
	must(t, err)
	c.Close() // 還沒分析過，跟舊版的資料庫一樣
	b, err := os.ReadFile(filepath.Join(c.Dir, "settings.json"))
	must(t, err)
	var old map[string]any
	must(t, json.Unmarshal(b, &old))
	delete(old, "paired")
	delete(old, "auto")
	b, _ = json.Marshal(old)
	must(t, os.WriteFile(filepath.Join(c.Dir, "settings.json"), b, 0o600))
	id := func(conv string) string { return (&chat.Conv{ID: conv}).ID0() }
	db, err := sql.Open("sqlite", filepath.Join(c.Dir, "dixi.db"))
	must(t, err)
	var ig, fb string
	must(t, db.QueryRow(`SELECT id FROM conversations WHERE source='instagram'`).Scan(&ig))
	must(t, db.QueryRow(`SELECT id FROM conversations WHERE source='facebook' AND title='張二寶'`).Scan(&fb))
	_, err = db.Exec(`UPDATE conversations SET person=? WHERE id=?`, id(ig), fb)
	must(t, err)
	db.Close()
	b, _ = json.Marshal(core.State{Target: id(fb), Name: "張二寶", Skill: "孤兒", Result: &tone.Result{}})
	must(t, os.WriteFile(filepath.Join(c.Dir, "state-"+id(fb)+".json"), b, 0o600))
	must(t, os.WriteFile(filepath.Join(c.Dir, "state.json"), []byte(`{"paths":[]}`), 0o600))

	c = open(t, c.Dir)
	read(t, c)
	if !c.Settings().Paired || len(named(t, c, "讀書會")) != 1 || len(named(t, c, "Caf")) != 1 {
		t.Error("舊資料庫沒有自己合好")
	}
	if ts := c.Targets(); len(ts) != 1 || ts[0].Target != id(ig) || load(t, c, id(ig)).Skill != "孤兒" {
		t.Errorf("以前合併時留下的進度沒有接回來：%+v", ts)
	}
}

// 合併和拆開帳號時，FriendGuesses 必須跟著各自的版走，不能混到另一個帳號。
func TestSplitKeepsFriendGuesses(t *testing.T) {
	c, src := setup(t)
	_, err := c.Import([]string{src}, nil)
	must(t, err)
	a, b := who(t, c, "林小華", "instagram"), who(t, c, "王大明", chat.SealedSource)
	made(t, c, a, "林小華的")
	made(t, c, b, "王大明的")

	sa, sb := load(t, c, a.ID), load(t, c, b.ID)
	qa, qb := sa.Questions(), sb.Questions()
	if len(qa) < 2 || len(qb) < 1 {
		t.Fatalf("題數不夠：a=%d b=%d", len(qa), len(qb))
	}
	ansA := map[string][]string{qa[0].ID: {"a0"}, qa[1].ID: {"a1"}}
	ansB := map[string][]string{qb[0].ID: {"b0"}}
	sa.Answered(ansA)
	sa.RecordGuess(qa[0].ID, core.ByMe, true)
	sa.RecordGuess(qa[0].ID, core.ByFriend, false)
	sa.RecordGuess(qa[1].ID, core.ByFriend, true)
	must(t, c.Save(sa))

	sb.Answered(ansB)
	sb.RecordGuess(qb[0].ID, core.ByMe, false)
	sb.RecordGuess(qb[0].ID, core.ByFriend, true)
	must(t, c.Save(sb))

	// 合併後切到另一份帶過來的版本（combine 挑最後做的那份當主），再拆開
	_, err = c.Merge(a.ID, b.ID)
	must(t, err)
	merged := load(t, c, a.ID)
	other := slices.IndexFunc(merged.Versions, func(v core.Version) bool { return v.Of != "" })
	if other < 0 {
		t.Fatalf("找不到另一份帶過來的版本：%+v", merged.Versions)
	}
	wantFriend := merged.Versions[other].FriendGuesses
	must(t, merged.Restore(merged.Versions[other].T))
	if len(merged.FriendGuesses) != len(wantFriend) {
		t.Fatalf("切換版本時 FriendGuesses 不對：got=%+v want=%+v", merged.FriendGuesses, wantFriend)
	}
	must(t, c.Save(merged))

	must(t, c.Split(a.ID))
	gotA, gotB := load(t, c, a.ID), load(t, c, b.ID)
	if len(gotA.FriendGuesses) != 2 || gotA.FriendGuesses[qa[0].ID].Right || !gotA.FriendGuesses[qa[1].ID].Right {
		t.Fatalf("拆開後 a 的 FriendGuesses 錯了：%+v", gotA.FriendGuesses)
	}
	if _, leaked := gotA.FriendGuesses[qb[0].ID]; leaked {
		t.Fatalf("b 的 FriendGuesses 漏到 a 了：%+v", gotA.FriendGuesses)
	}
	if len(gotB.FriendGuesses) != 1 || !gotB.FriendGuesses[qb[0].ID].Right {
		t.Fatalf("拆開後 b 的 FriendGuesses 錯了：%+v", gotB.FriendGuesses)
	}
	if _, leaked := gotB.FriendGuesses[qa[0].ID]; leaked {
		t.Fatalf("a 的 FriendGuesses 漏到 b 了：%+v", gotB.FriendGuesses)
	}
}
