package tone_test

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
	"dixi/internal/voice"
)

func analyze(t *testing.T, paths ...string) *tone.Result {
	t.Helper()
	lib, err := chat.Load(paths, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := tone.Analyze(lib, tone.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func fixture(t *testing.T) string {
	d := t.TempDir()
	if err := tonetest.WriteFixture(d); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(d, "instagram-test")
}

func TestAnalyze(t *testing.T) {
	r := analyze(t, fixture(t))
	if r.Me["instagram"] != "測試本人" {
		t.Errorf("認錯人：%q", r.Me)
	}
	if r.Sources[0].Convs != 14 { // 兩個同名的停用帳號不能併在一起
		t.Errorf("對話數 %d", r.Sources[0].Convs)
	}
	if len(r.Examples) < 20 || len(r.Questions) < 5 {
		t.Fatalf("範例 %d 考題 %d", len(r.Examples), len(r.Questions))
	}
	ids := map[string]bool{}
	for _, p := range append(r.Examples, r.Questions...) {
		if ids[p.ID] {
			t.Error("範例和考題重複")
		}
		ids[p.ID] = true
		if p.Partner == "" || p.T == 0 || len(p.Context) < 2 {
			t.Errorf("缺少對象、時間或前後文：%+v", p)
		}
		hits := 0
		for _, l := range p.Full {
			if l.Hit {
				hits++
			}
		}
		if hits == 0 || len(p.Full) <= hits {
			t.Errorf("完整對話沒有比送出的多：%d／%d", hits, len(p.Full))
		}
	}
	prompt := voice.SkillPrompt(voice.Brief{Profile: r.Profile, Examples: r.Examples}) + voice.QuizPrompt("---\nname: x\n---\nhi", r.Questions, nil, "")
	for _, bad := range []string{"大明", "0912", "Liked a message", "王大明", "Amy", "測試本人", "\ufffd"} {
		if strings.Contains(prompt, bad) {
			t.Errorf("要送出的內容含有 %q", bad)
		}
	}
	// 猜題的真實答案不能送出去
	quiz := voice.QuizPrompt("", r.Questions, nil, "")
	for i, q := range r.Questions {
		part := strings.Split(quiz, "# 第 ")[i+1]
		if last := strings.TrimSpace(part); strings.HasSuffix(last, "我："+q.Reply[len(q.Reply)-1]) {
			t.Error("題目洩漏了答案")
		}
	}
	if len(r.Profile.Facts()) < 3 {
		t.Errorf("觀察太少：%v", r.Profile.Facts())
	}
}

func TestZipSameAsFolder(t *testing.T) {
	d := fixture(t)
	zp := filepath.Join(t.TempDir(), "instagram-test.zip")
	f, _ := os.Create(zp)
	z := zip.NewWriter(f)
	if err := z.AddFS(os.DirFS(d)); err != nil {
		t.Fatal(err)
	}
	z.Close()
	f.Close()
	a, b := analyze(t, d), analyze(t, zp)
	x, _ := json.Marshal(a.Examples)
	y, _ := json.Marshal(b.Examples)
	if string(x) != string(y) {
		t.Error("zip 和資料夾結果不同")
	}
	// 同一份加兩次，不會重複計算
	if c := analyze(t, d, zp); c.Sources[0].Msgs != a.Sources[0].Msgs {
		t.Errorf("重複匯入：%d 變 %d", a.Sources[0].Msgs, c.Sources[0].Msgs)
	}
}

func TestSkipAndMask(t *testing.T) {
	lib, err := chat.Load([]string{fixture(t)}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := tone.Analyze(lib, tone.Options{})
	who, pair := r.Examples[0].PartnerID, r.Examples[1].ID
	r, err = tone.Analyze(lib, tone.Options{SkipPeople: map[string]bool{who: true}, SkipPairs: map[string]bool{pair: true}})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range append(r.Examples, r.Questions...) {
		if p.PartnerID == who || p.ID == pair {
			t.Error("排除的對象或對話又出現了")
		}
	}
	got := chat.ApplyMasks("小美美和小美", []chat.Mask{{Word: "小美", Label: "A"}, {Word: "小美美", Label: "B"}})
	if got != "B和A" {
		t.Error(got)
	}
	if s := voice.SkillPrompt(voice.Brief{Profile: r.Profile, Examples: r.Examples, Masks: []chat.Mask{{Word: "火鍋", Label: "［某事］"}}}); strings.Contains(s, "火鍋") {
		t.Error("遮掉的字還在")
	}
}

func TestErrors(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "message_1.html"), []byte("<html>"), 0o644)
	if _, err := chat.Load([]string{d}, nil, nil); err != chat.ErrNoChats {
		t.Error(err)
	}
	if _, err := chat.Load([]string{filepath.Join(d, "沒有")}, nil, nil); err == nil {
		t.Error("不存在的路徑沒有報錯")
	}
}

// TestReal 用真的匯出跑一次，只印數字。TONE_REAL="路徑;路徑" go test -run TestReal -v
func TestReal(t *testing.T) {
	v := os.Getenv("TONE_REAL")
	if v == "" {
		t.Skip("沒有設定 TONE_REAL")
	}
	t0 := time.Now()
	lib, err := chat.Load(strings.Split(v, ";"), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("讀取 %v", time.Since(t0).Round(time.Millisecond))
	t0 = time.Now()
	r, err := tone.Analyze(lib, tone.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("分析 %v，從 %s", time.Since(t0).Round(time.Millisecond), time.UnixMilli(r.Since).Format("2006-01-02"))
	for _, s := range r.Sources {
		t.Logf("%s：%d 對話 %d 則 %s～%s", s.Name, s.Convs, s.Msgs, time.UnixMilli(s.From).Format("2006-01"), time.UnixMilli(s.To).Format("2006-01"))
	}
	people, turns, lines := map[string]int{}, 0, 0
	for _, p := range r.Examples {
		people[p.PartnerID]++
		turns += len(p.Context)
		lines += len(p.Full)
	}
	t.Logf("可用 %d，排除 %+v，範例 %d（%d 人）考題 %d；平均上文 %.1f 輪、完整對話 %.0f 則", r.Usable, r.Dropped, len(r.Examples), len(people), len(r.Questions), float64(turns)/float64(len(r.Examples)), float64(lines)/float64(len(r.Examples)))
	p := r.Profile
	t.Logf("樣本 %d／%d 人，字數 %d（別人 %d）九成 %d，連發 %.1f%%，口頭禪 %d 個", p.Mine, p.People, p.Len, p.LenOth, p.Len90, p.Burst, len(p.Phrases))
	for _, x := range p.Distinct(8) {
		t.Logf("  %s：%v / %v", x.Name, x.Me, x.Others)
	}
	st := r.Stats
	alike := []float64{}
	for _, x := range st.People {
		alike = append(alike, x.Mate.Alike)
	}
	t.Logf("紀錄 %+v\n變化 %d 期 %d 項，變多 %d 變少 %d；像不像 %v", st.Records, len(st.Change.Starts), len(st.Change.Trends), len(st.Change.Rising), len(st.Change.Fading), alike)
	prompt := voice.SkillPrompt(voice.Brief{Profile: p, Examples: r.Examples})
	b, _ := json.Marshal(r)
	t.Logf("送給 AI %d 字，可能是名字的字 %d 個，存檔 %d KB", len([]rune(prompt)), len(chat.Suspects([]string{prompt})), len(b)/1024)
}

func TestStats(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteFixture(dir); err != nil {
		t.Fatal(err)
	}
	lib, err := chat.Load([]string{dir}, nil, func(float64) {})
	if err != nil {
		t.Fatal(err)
	}
	r, err := tone.Analyze(lib, tone.Options{})
	if err != nil {
		t.Fatal(err)
	}
	st := r.Stats
	for name, c := range map[string]tone.Compared{"字數": st.Len, "連發": st.Burst, "回覆": st.Reply} {
		for who, xs := range map[string][]float64{"我": c.Me, "別人": c.Others} {
			sum := 0.0
			for _, x := range xs {
				sum += x
			}
			if sum < 98 || sum > 102 {
				t.Errorf("%s（%s）加起來是 %.1f%%", name, who, sum)
			}
		}
	}
	week, months, mine := 0, 0, 0
	for _, d := range st.Week {
		for _, n := range d {
			week += n
		}
	}
	for _, m := range st.Months {
		months += m.Me
	}
	for _, p := range st.People {
		mine += p.Mine
	}
	if week != months || mine != st.Total || len(r.Dots) != st.Total || st.Total == 0 {
		t.Errorf("總數對不起來：週 %d、月 %d、每人 %d、點 %d、全部 %d", week, months, mine, len(r.Dots), st.Total)
	}
	if st.WaitMe != 20 { // 虛構對話固定隔 20 秒
		t.Errorf("回覆時間中位數是 %d 秒", st.WaitMe)
	}
	// 紀錄、變化、兩人對照
	c, rec := st.Change, st.Records
	has := func(ps []tone.Phrase, w string) bool {
		return slices.ContainsFunc(ps, func(p tone.Phrase) bool { return strings.Contains(p.Word, w) })
	}
	if !has(c.Rising, "笑爛") || !has(c.Fading, "超扯") || has(c.Rising, "超扯") {
		t.Errorf("變多 %v，變少 %v", c.Rising, c.Fading)
	}
	if len(c.Trends) < 2 || len(c.Trends) > 6 || len(c.Trends[0].V) != len(c.Starts) {
		t.Errorf("變化 %+v", c)
	}
	if rec.Streak.N < 1 || rec.Streak.N > st.Days || rec.Busiest.N < 5 || rec.Burst.N < 2 || rec.Longest.N < 5 || rec.Longest.Who < 0 {
		t.Errorf("紀錄 %+v", rec)
	}
	n := 0
	for _, d := range r.Dots {
		if d.T >= rec.Busiest.From && d.T <= rec.Busiest.To {
			n++
		}
	}
	if n != rec.Busiest.N {
		t.Errorf("話最多的一天是 %d 則，照時間數是 %d 則", rec.Busiest.N, n)
	}
	for _, p := range st.People {
		if p.Mate.Alike != -1 || p.Mate.Last == 0 || p.Mate.TheirWait != 20 { // 每個人不到 300 則，不比像不像
			t.Errorf("對照 %+v", p.Mate)
		}
	}
	g := tone.Compare([][]string{{"好喔", "走啊"}}, [][]string{{"好的，沒問題。我們可以一起去。"}}, "")
	if g[0].Off() < 1 || g[len(g)-1].Off() > g[0].Off() {
		t.Errorf("差距沒有排好：%v", g)
	}
	for _, x := range tone.Compare([][]string{{"好喔"}}, [][]string{{"好喔"}}, "") {
		if x.Off() != 0 {
			t.Errorf("一樣的回覆卻有差距：%v", x)
		}
	}
}
