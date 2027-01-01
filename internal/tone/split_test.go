package tone

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/tonetest"
)

func TestIsValidDisjointAndRatio(t *testing.T) {
	const total = 10000
	var train, valid, test int
	for i := range total {
		s := fmt.Sprintf("session-%d", i)
		tv, vv := isTest(s), isValid(s)
		if tv && vv {
			t.Fatalf("%s 同時落在驗證和考試", s)
		}
		if tv != isTest(s) || vv != isValid(s) {
			t.Fatalf("%s 每次算的結果不一樣", s)
		}
		switch {
		case tv:
			test++
		case vv:
			valid++
		default:
			train++
		}
	}
	rTrain, rValid, rTest := float64(train)/total, float64(valid)/total, float64(test)/total
	t.Logf("10000 段對話：學習 %.2f%%（%d）、驗證 %.2f%%（%d）、考試 %.2f%%（%d）", rTrain*100, train, rValid*100, valid, rTest*100, test)
	if math.Abs(rTrain-0.65) > 0.02 || math.Abs(rValid-0.15) > 0.02 || math.Abs(rTest-0.20) > 0.02 {
		t.Errorf("比例偏離預期（預期約 65/15/20）：%.2f/%.2f/%.2f", rTrain*100, rValid*100, rTest*100)
	}
}

func pairIDs(ps []Pair) []string {
	ids := make([]string, len(ps))
	for i, p := range ps {
		ids[i] = p.ID
	}
	return ids
}

func TestSplitFixture(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WriteFixture(dir); err != nil {
		t.Fatal(err)
	}
	lib, err := chat.Load([]string{dir}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	sp := Pairs(lib, Options{})
	sp2 := Pairs(lib, Options{})
	if !slices.Equal(pairIDs(sp.Train), pairIDs(sp2.Train)) ||
		!slices.Equal(pairIDs(sp.Valid), pairIDs(sp2.Valid)) ||
		!slices.Equal(pairIDs(sp.Test), pairIDs(sp2.Test)) {
		t.Fatal("重新算一次，三份結果不一樣")
	}

	total := len(sp.Train) + len(sp.Valid) + len(sp.Test)
	if len(sp.Train) == 0 || len(sp.Valid) == 0 || len(sp.Test) == 0 {
		t.Fatalf("有空的份額：學習 %d、驗證 %d、考試 %d", len(sp.Train), len(sp.Valid), len(sp.Test))
	}

	// 檢查 ID 和 session 都不會跨兩份
	idSide := map[string]string{}
	sessSide := map[string]string{}
	groups := []struct {
		name  string
		pairs []Pair
	}{{"train", sp.Train}, {"valid", sp.Valid}, {"test", sp.Test}}
	for _, g := range groups {
		for _, p := range g.pairs {
			if prev, ok := idSide[p.ID]; ok {
				t.Fatalf("對話 %s 同時出現在 %s 和 %s", p.ID, prev, g.name)
			}
			idSide[p.ID] = g.name
			if prev, ok := sessSide[p.session]; ok && prev != g.name {
				t.Fatalf("同一段對話 %s 跨在 %s 和 %s", p.session, prev, g.name)
			}
			sessSide[p.session] = g.name
		}
	}
	sessCount := map[string]int{}
	for _, side := range sessSide {
		sessCount[side]++
	}
	sessTotal := len(sessSide)
	t.Logf("tonetest 虛構資料（組數）：學習 %d (%.1f%%)、驗證 %d (%.1f%%)、考試 %d (%.1f%%)，合計 %d",
		len(sp.Train), float64(len(sp.Train))/float64(total)*100,
		len(sp.Valid), float64(len(sp.Valid))/float64(total)*100,
		len(sp.Test), float64(len(sp.Test))/float64(total)*100, total)
	t.Logf("tonetest 虛構資料（段數）：學習 %d (%.1f%%)、驗證 %d (%.1f%%)、考試 %d (%.1f%%)，合計 %d",
		sessCount["train"], float64(sessCount["train"])/float64(sessTotal)*100,
		sessCount["valid"], float64(sessCount["valid"])/float64(sessTotal)*100,
		sessCount["test"], float64(sessCount["test"])/float64(sessTotal)*100, sessTotal)

	// 驗證和考試的對話不該進 Examples；驗證的也不該進 Questions
	res, err := Analyze(lib, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Examples {
		if idSide[p.ID] != "train" {
			t.Fatalf("範例混進了 %s：%s", idSide[p.ID], p.ID)
		}
	}
	for _, p := range res.Questions {
		if idSide[p.ID] != "test" {
			t.Fatalf("考題混進了 %s：%s", idSide[p.ID], p.ID)
		}
	}
	if res.Usable != total {
		t.Errorf("Usable = %d，應該等於三份加總 %d", res.Usable, total)
	}

	// 出過題的 session（就算原本在學習或驗證）要整段留在考試邊（挑前文 >= 3 的，不會被 thin 擋掉）
	longEnough := func(ps []Pair) Pair {
		for _, p := range ps {
			if len(p.Context) >= 3 {
				return p
			}
		}
		return ps[0]
	}
	askedTrain, askedValid := longEnough(sp.Train), longEnough(sp.Valid)
	o := Options{Asked: []string{askedTrain.ID, askedValid.ID}, Pins: []string{askedTrain.ID, askedValid.ID}}
	after := Pairs(lib, o)
	for _, p := range after.Train {
		if p.session == askedTrain.session || p.session == askedValid.session {
			t.Fatalf("出過題的對話還留在學習邊：%s", p.session)
		}
	}
	for _, p := range after.Valid {
		if p.session == askedTrain.session || p.session == askedValid.session {
			t.Fatalf("出過題的對話還留在驗證邊：%s", p.session)
		}
	}
	foundTrain, foundValid := false, false
	for _, p := range after.Test {
		if p.session == askedTrain.session {
			foundTrain = true
		}
		if p.session == askedValid.session {
			foundValid = true
		}
	}
	if !foundTrain || !foundValid {
		t.Fatalf("出過題的對話沒移到考試邊：train=%v valid=%v", foundTrain, foundValid)
	}
}

func TestThinOnlyForTest(t *testing.T) {
	// 做出前文只有 2 輪（len(Context) == 2：我 → 對方 → 我回覆）的對話，分別落在驗證邊和考試邊。
	// 驗證邊的短對話要留在 Valid；考試邊的短對話只有考題不足 NumQuestions 時才補進 Test。
	makeLib := func(n int) *chat.Library {
		base := time.Date(2025, 6, 1, 12, 0, 0, 0, time.Local)
		c := &chat.Conv{ID: "ig:short", Source: "instagram", Title: "測試對象", People: []string{"本人", "測試對象"}}
		for i := range n {
			t0 := base.Add(time.Duration(i) * 8 * time.Hour)
			c.Msgs = append(c.Msgs,
				chat.Msg{Who: "本人", T: t0.UnixMilli(), Text: fmt.Sprintf("今天過得怎樣%d", i)},
				chat.Msg{Who: "測試對象", T: t0.Add(time.Minute).UnixMilli(), Text: fmt.Sprintf("晚餐吃什麼%d", i)},
				chat.Msg{Who: "本人", T: t0.Add(2 * time.Minute).UnixMilli(), Text: fmt.Sprintf("吃拉麵好了%d", i)},
			)
		}
		lib := &chat.Library{Convs: []*chat.Conv{c}}
		lib.Settle(map[string]string{"instagram": "本人"})
		return lib
	}
	// 另加一個 4 輪的段落（len(Context) == 3），測試考題充足時不補 thin。
	makeMixedLib := func(shortN, longN int) *chat.Library {
		base := time.Date(2025, 6, 1, 12, 0, 0, 0, time.Local)
		c := &chat.Conv{ID: "ig:mix", Source: "instagram", Title: "測試對象", People: []string{"本人", "測試對象"}}
		for i := range shortN {
			t0 := base.Add(time.Duration(i) * 8 * time.Hour)
			c.Msgs = append(c.Msgs,
				chat.Msg{Who: "本人", T: t0.UnixMilli(), Text: fmt.Sprintf("今天過得怎樣%d", i)},
				chat.Msg{Who: "測試對象", T: t0.Add(time.Minute).UnixMilli(), Text: fmt.Sprintf("晚餐吃什麼%d", i)},
				chat.Msg{Who: "本人", T: t0.Add(2 * time.Minute).UnixMilli(), Text: fmt.Sprintf("吃拉麵好了%d", i)},
			)
		}
		for i := range longN {
			t0 := base.Add(time.Duration(shortN+i) * 8 * time.Hour)
			c.Msgs = append(c.Msgs,
				chat.Msg{Who: "測試對象", T: t0.UnixMilli(), Text: fmt.Sprintf("你在幹嘛%d", i)},
				chat.Msg{Who: "本人", T: t0.Add(time.Minute).UnixMilli(), Text: fmt.Sprintf("剛到家啦%d", i)},
				chat.Msg{Who: "測試對象", T: t0.Add(2 * time.Minute).UnixMilli(), Text: fmt.Sprintf("明天要出門嗎%d", i)},
				chat.Msg{Who: "本人", T: t0.Add(3 * time.Minute).UnixMilli(), Text: fmt.Sprintf("應該會喔%d", i)},
			)
		}
		lib := &chat.Library{Convs: []*chat.Conv{c}}
		lib.Settle(map[string]string{"instagram": "本人"})
		return lib
	}

	// 情況一：沒有長前文考題時，短前文考題會透過 thin 補進 Test，驗證邊則直接留著。
	spShort := Pairs(makeLib(60), Options{})
	if len(spShort.Valid) == 0 || len(spShort.Test) == 0 {
		t.Fatalf("短對話切分不該是空的：valid=%d test=%d", len(spShort.Valid), len(spShort.Test))
	}
	for _, p := range spShort.Valid {
		if !isValid(p.session) || isTest(p.session) {
			t.Fatalf("驗證邊分類錯誤：%s", p.session)
		}
	}
	for _, p := range spShort.Test {
		if !isTest(p.session) {
			t.Fatalf("考試邊混進非考題對話：%s", p.session)
		}
	}

	// 情況二：長前文考題已經夠 NumQuestions 題，短前文考題不補進 Test；但驗證邊仍保留短前文。
	sp := Pairs(makeMixedLib(100, 200), Options{})
	var validShort, testShort int
	for _, p := range sp.Valid {
		if len(p.Context) < 3 {
			validShort++
		}
	}
	for _, p := range sp.Test {
		if len(p.Context) < 3 {
			testShort++
		}
	}
	if validShort == 0 {
		t.Fatal("驗證邊應該保留短前文對話，沒有套用 thin")
	}
	if len(sp.Test) < NumQuestions || testShort > 0 {
		t.Fatalf("考題已經夠 %d 題了（實得 %d），thin 不該補進 %d 組短前文對話", NumQuestions, len(sp.Test), testShort)
	}
	for _, p := range sp.Train {
		if isTest(p.session) || isValid(p.session) {
			t.Fatalf("學習邊混進其他份：%s", p.session)
		}
	}
}

func TestPinnedAndExamplesStayInTrain(t *testing.T) {
	// 1. 虛構資料：把原本在 Valid 的對話放進 Pins、Examples，以及同時放進 Asked+Pins
	dir := t.TempDir()
	if err := tonetest.WriteFixture(dir); err != nil {
		t.Fatal(err)
	}
	lib, err := chat.Load([]string{dir}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	base := Pairs(lib, Options{})
	var validLong []Pair
	for _, p := range base.Valid {
		if len(p.Context) >= 3 {
			validLong = append(validLong, p)
		}
	}
	if len(validLong) < 3 {
		t.Fatalf("驗證邊前文夠長的對話太少：%d", len(validLong))
	}
	pinned := validLong[0]
	oldEx := validLong[1]
	askedAndPinned := validLong[2]
	if pinned.session == oldEx.session || pinned.session == askedAndPinned.session || oldEx.session == askedAndPinned.session {
		t.Fatalf("挑到同一個 session")
	}

	o := Options{
		Pins:     []string{pinned.ID, askedAndPinned.ID},
		Examples: []string{oldEx.ID},
		Asked:    []string{askedAndPinned.ID},
	}
	after := Pairs(lib, o)
	side := map[string]string{}
	sessSide := map[string]string{}
	for _, g := range []struct {
		name  string
		pairs []Pair
	}{{"train", after.Train}, {"valid", after.Valid}, {"test", after.Test}} {
		for _, p := range g.pairs {
			if prev, ok := side[p.ID]; ok {
				t.Fatalf("對話 %s 重複出現在 %s 和 %s", p.ID, prev, g.name)
			}
			side[p.ID] = g.name
			if prev, ok := sessSide[p.session]; ok && prev != g.name {
				t.Fatalf("同一段對話 %s 跨在 %s 和 %s", p.session, prev, g.name)
			}
			sessSide[p.session] = g.name
		}
	}
	if side[pinned.ID] != "train" {
		t.Fatalf("釘選的驗證邊對話應留在 train，實為 %q", side[pinned.ID])
	}
	if side[oldEx.ID] != "train" {
		t.Fatalf("已選範例的驗證邊對話應留在 train，實為 %q", side[oldEx.ID])
	}
	if side[askedAndPinned.ID] != "test" {
		t.Fatalf("出過題且釘選的對話應留在 test，實為 %q", side[askedAndPinned.ID])
	}

	// 確認 Analyze 會保留釘選與已選範例，且不會放進出過題的
	res, err := Analyze(lib, o)
	if err != nil {
		t.Fatal(err)
	}
	exSet := map[string]bool{}
	for _, p := range res.Examples {
		exSet[p.ID] = true
	}
	if !exSet[pinned.ID] || !exSet[oldEx.ID] {
		t.Fatalf("釘選或已選範例沒進 Examples：pinned=%v oldEx=%v", exSet[pinned.ID], exSet[oldEx.ID])
	}
	if exSet[askedAndPinned.ID] {
		t.Fatal("出過題的對話混進 Examples 了")
	}

	// 2. 同一段 isValid 對話有多組往來時，釘選其中一組要整段一起留在 train，不會跨兩份
	t0 := time.Date(2025, 6, 1, 12, 0, 0, 0, time.Local)
	c := &chat.Conv{ID: "ig:multi", Source: "instagram", Title: "測試對象", People: []string{"本人", "測試對象"}}
	for i := range 200 {
		at := t0.Add(time.Duration(i) * 8 * time.Hour)
		c.Msgs = append(c.Msgs,
			chat.Msg{Who: "測試對象", T: at.UnixMilli(), Text: fmt.Sprintf("今天忙嗎%d", i)},
			chat.Msg{Who: "本人", T: at.Add(time.Minute).UnixMilli(), Text: fmt.Sprintf("還好欸%d", i)},
			chat.Msg{Who: "測試對象", T: at.Add(2 * time.Minute).UnixMilli(), Text: fmt.Sprintf("晚上吃什麼%d", i)},
			chat.Msg{Who: "本人", T: at.Add(3 * time.Minute).UnixMilli(), Text: fmt.Sprintf("吃火鍋吧%d", i)},
			chat.Msg{Who: "測試對象", T: at.Add(4 * time.Minute).UnixMilli(), Text: fmt.Sprintf("幾點集合%d", i)},
			chat.Msg{Who: "本人", T: at.Add(5 * time.Minute).UnixMilli(), Text: fmt.Sprintf("七點見囉%d", i)},
		)
	}
	mlib := &chat.Library{Convs: []*chat.Conv{c}}
	mlib.Settle(map[string]string{"instagram": "本人"})
	mb := Pairs(mlib, Options{})
	count := map[string]int{}
	for _, p := range mb.Valid {
		count[p.session]++
	}
	var target Pair
	for _, p := range mb.Valid {
		if count[p.session] >= 2 {
			target = p
			break
		}
	}
	if target.ID == "" {
		t.Fatal("找不到有多組往來的驗證邊對話")
	}
	ma := Pairs(mlib, Options{Pins: []string{target.ID}})
	var moved int
	for _, p := range ma.Train {
		if p.session == target.session {
			moved++
		}
	}
	for _, p := range ma.Valid {
		if p.session == target.session {
			t.Fatalf("同一段對話還有組留在 valid：%s", p.ID)
		}
	}
	for _, p := range ma.Test {
		if p.session == target.session {
			t.Fatalf("同一段對話跑到 test：%s", p.ID)
		}
	}
	if moved != count[target.session] {
		t.Fatalf("整段應該一起移到 train：預期 %d 組，實得 %d 組", count[target.session], moved)
	}
}
