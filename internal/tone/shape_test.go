package tone_test

import (
	"encoding/json"
	"math"
	"math/rand/v2"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

func TestShapeBuckets(t *testing.T) {
	// 確認字數分檔邊界：1-2、3-4、5-8、9-16、17-32、33+
	charCases := []struct {
		n   int
		bin int
	}{
		{1, 0}, {2, 0},
		{3, 1}, {4, 1},
		{5, 2}, {8, 2},
		{9, 3}, {16, 3},
		{17, 4}, {32, 4},
		{33, 5}, {80, 5}, {120, 5},
	}
	for _, tc := range charCases {
		s := tone.ShapeOf([]tone.Pair{{Reply: []string{strings.Repeat("字", tc.n)}}})
		if got := s.All.Cells[tc.bin][0]; got != 1 || s.All.Total != 1 {
			t.Errorf("字數 %d 應落在第 %d 檔 1 則，實際 total=%d cell=%d", tc.n, tc.bin, s.All.Total, got)
		}
	}

	// 確認多則加總字數與則數分檔邊界：1、2、3、4+
	lineCases := []struct {
		reply   []string
		charBin int
		lineBin int
		wantCap tone.Cap
	}{
		{[]string{"好"}, 0, 0, tone.Cap{Lines: 1, Chars: 2}},
		{[]string{"好", "喔"}, 0, 1, tone.Cap{Lines: 2, Chars: 2}},
		{[]string{"好", "喔", "走"}, 1, 2, tone.Cap{Lines: 3, Chars: 4}},
		{[]string{"一", "二", "三", "四"}, 1, 3, tone.Cap{Lines: 4, Chars: 4}},
		{[]string{"一二", "三四", "五六", "七八", "九"}, 3, 3, tone.Cap{Lines: 4, Chars: 16}},
		{[]string{"哈", strings.Repeat("字", 32)}, 5, 1, tone.Cap{Lines: 2, Chars: tone.ShapeMaxChars33}},
	}
	for _, tc := range lineCases {
		s := tone.ShapeOf([]tone.Pair{{Reply: tc.reply}})
		if got := s.All.Cells[tc.charBin][tc.lineBin]; got != 1 {
			t.Errorf("回覆 %v 應落在 [%d][%d]，實際 %d", tc.reply, tc.charBin, tc.lineBin, got)
		}
		if cap := s.Draw("", rand.New(rand.NewPCG(1, 2))); cap != tc.wantCap {
			t.Errorf("回覆 %v 抽出上限 %+v，預期 %+v", tc.reply, cap, tc.wantCap)
		}
	}

	// 空回覆要略過
	empty := tone.ShapeOf([]tone.Pair{{}, {Reply: []string{"", ""}}})
	if empty.All.Total != 0 || empty.Draw(chat.Friend, rand.New(rand.NewPCG(1, 2))) != (tone.Cap{}) {
		t.Errorf("空回合不該計入：%+v", empty)
	}
}

func TestShapeFallback(t *testing.T) {
	var pairs []tone.Pair
	// 整體放大量 1-2 字 × 1 則（Friend）
	for range 100 {
		pairs = append(pairs, tone.Pair{Relation: chat.Friend, Reply: []string{"好"}})
	}
	// Family 不滿門檻，全部放 33+ 字 × 3 則；抽的時候應該退回整體（Cap{1, 2}）
	for range tone.MinShapeRel - 1 {
		pairs = append(pairs, tone.Pair{Relation: chat.Family, Reply: []string{strings.Repeat("甲", 15), strings.Repeat("乙", 15), "丙丙丙"}})
	}
	// Work 剛好達門檻，全部放 9-16 字 × 2 則；應該用自己的分布
	for range tone.MinShapeRel {
		pairs = append(pairs, tone.Pair{Relation: chat.Work, Reply: []string{"收到謝謝你", "馬上處理好"}})
	}
	// Private 不放進 ByRel
	pairs = append(pairs, tone.Pair{Relation: chat.Private, Reply: []string{"私密內容"}})

	s := tone.ShapeOf(pairs)
	if _, ok := s.ByRel[chat.Private]; ok {
		t.Error("私密關係不應該放進 ByRel")
	}
	if s.ByRel[chat.Family].Total != tone.MinShapeRel-1 {
		t.Errorf("家人樣本數預期 %d，實際 %d", tone.MinShapeRel-1, s.ByRel[chat.Family].Total)
	}

	r := rand.New(rand.NewPCG(42, 7))
	// 家人未達門檻，會退回整體；偶爾抽到家人自己的 33+ 只是因為那 29 筆也算進了整體。
	famLong := 0
	const trials = 1000
	for range trials {
		c := s.Draw(chat.Family, r)
		if c.Chars == tone.ShapeMaxChars33 && c.Lines == 3 {
			famLong++
		}
	}
	// 整體共 159 筆，家人佔 29 筆（約 18%）；若沒退回就會是 100%。
	want := float64(tone.MinShapeRel-1) / float64(s.All.Total)
	got := float64(famLong) / trials
	if math.Abs(got-want) > 0.05 {
		t.Errorf("家人未達門檻應退回整體：比例 %.3f，預期接近 %.3f", got, want)
	}

	// 工作剛好達門檻，每次都應抽到工作自己的 {2, 16}
	for range 50 {
		if c := s.Draw(chat.Work, r); c != (tone.Cap{Lines: 2, Chars: 16}) {
			t.Fatalf("工作達門檻卻抽出 %+v", c)
		}
	}

	// 未知關係應退回整體
	unknownShort := 0
	for range trials {
		if c := s.Draw("other", r); c == (tone.Cap{Lines: 1, Chars: 2}) {
			unknownShort++
		}
	}
	wantShort := 100.0 / float64(s.All.Total)
	if math.Abs(float64(unknownShort)/trials-wantShort) > 0.05 {
		t.Errorf("未知關係比例 %.3f，預期接近 %.3f", float64(unknownShort)/trials, wantShort)
	}
}

func TestShapeEmptyRelationCountsAsFriend(t *testing.T) {
	var pairs []tone.Pair
	// 沒標關係（Relation == ""）放滿門檻數量的 1-2 字 × 1 則
	for range tone.MinShapeRel {
		pairs = append(pairs, tone.Pair{Reply: []string{"好"}})
	}
	// 家人放大量 33+ 字 × 3 則，讓整體分布明顯偏向長回覆
	for range 100 {
		pairs = append(pairs, tone.Pair{Relation: chat.Family, Reply: []string{strings.Repeat("長", 15), strings.Repeat("長", 15), "長長長"}})
	}
	s := tone.ShapeOf(pairs)
	if got := s.ByRel[chat.Friend].Total; got != tone.MinShapeRel {
		t.Fatalf("沒標關係的應算進 ByRel[friend]，實際 %d，預期 %d", got, tone.MinShapeRel)
	}
	r := rand.New(rand.NewPCG(12, 34))
	for range 50 {
		if c := s.Draw(chat.Friend, r); c != (tone.Cap{Lines: 1, Chars: 2}) {
			t.Fatalf("rel=friend 應使用算進來的空關係分布 {1, 2}，實際抽出 %+v", c)
		}
	}
}

func TestShapeDistribution(t *testing.T) {
	var pairs []tone.Pair
	add := func(n int, reply ...string) {
		for range n {
			pairs = append(pairs, tone.Pair{Relation: chat.Friend, Reply: reply})
		}
	}
	// 總共 100 筆：50% (1,2)、30% (2,8)、15% (3,16)、5% (4,80)
	add(50, "好")
	add(30, "好喔", "沒問題")
	add(15, "收到", "我看看", "等下跟你說")
	add(5, strings.Repeat("長", 10), strings.Repeat("長", 10), strings.Repeat("長", 10), strings.Repeat("長", 10))

	s := tone.ShapeOf(pairs)
	r := rand.New(rand.NewPCG(2025, 99))
	counts := map[tone.Cap]int{}
	const trials = 10000
	for range trials {
		counts[s.Draw(chat.Friend, r)]++
	}
	wants := map[tone.Cap]float64{
		{Lines: 1, Chars: 2}:                    0.50,
		{Lines: 2, Chars: 8}:                    0.30,
		{Lines: 3, Chars: 16}:                   0.15,
		{Lines: 4, Chars: tone.ShapeMaxChars33}: 0.05,
	}
	for c, w := range wants {
		got := float64(counts[c]) / trials
		if math.Abs(got-w) > 0.02 {
			t.Errorf("上限 %+v 抽樣比例 %.4f，預期 %.2f", c, got, w)
		}
	}
	if len(counts) != len(wants) {
		t.Errorf("抽到預期外的上限：%v", counts)
	}
}

func TestShapeJSONRoundTrip(t *testing.T) {
	s := tone.ShapeOf([]tone.Pair{
		{Relation: chat.Friend, Reply: []string{"好"}},
		{Relation: chat.Friend, Reply: []string{"真的", "超好笑"}},
		{Relation: chat.Work, Reply: []string{"收到，謝謝確認"}},
		{Reply: []string{"嗯嗯"}},
	})
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var got tone.Shape
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s, got) {
		t.Errorf("JSON 來回不一致：\n原：%+v\n後：%+v", s, got)
	}
	// 相同 seed 抽出的序列也要一樣
	r1 := rand.New(rand.NewPCG(7, 11))
	r2 := rand.New(rand.NewPCG(7, 11))
	for range 20 {
		if a, b := s.Draw(chat.Friend, r1), got.Draw(chat.Friend, r2); a != b {
			t.Fatalf("JSON 讀回後抽樣結果不同：%+v vs %+v", a, b)
		}
	}
}

func TestShapeFixtureSummary(t *testing.T) {
	d := t.TempDir()
	if err := tonetest.WriteFixture(d); err != nil {
		t.Fatal(err)
	}
	lib, err := chat.Load([]string{filepath.Join(d, "instagram-test")}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	sp := tone.Pairs(lib, tone.Options{})
	all := make([]tone.Pair, 0, len(sp.Train)+len(sp.Valid)+len(sp.Test))
	all = append(all, sp.Train...)
	all = append(all, sp.Valid...)
	all = append(all, sp.Test...)
	s := tone.ShapeOf(all)
	if s.All.Total == 0 {
		t.Fatal("虛構資料的形狀表不該是空的")
	}
	t.Logf("總輪數：%d，字數檔：%v，則數檔：%v", s.All.Total, s.Chars, s.Lines)
	for ci, label := range s.Chars {
		t.Logf("  %5s 字：%v", label, s.All.Cells[ci])
	}
}
