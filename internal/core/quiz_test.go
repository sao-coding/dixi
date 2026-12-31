package core_test

import (
	"errors"
	"slices"
	"testing"

	"dixi/internal/core"
	"dixi/internal/tone"
)

func ids(ps []tone.Pair) (out []string) {
	for _, p := range ps {
		out = append(out, p.ID)
	}
	return out
}

// 換一批題目：出過的不再出、永遠不當範例、分數照批次分開，用完就停。
func TestNewQuestions(t *testing.T) {
	c, src := setup(t)
	c.Import([]string{src}, nil)
	s := &core.State{}
	r, err := c.Analyze(s)
	if err != nil {
		t.Fatal(err)
	}
	s.Take(r)
	if s.BatchNo() != 1 || !s.Result.More {
		t.Fatalf("第一批：%d %v", s.BatchNo(), s.Result.More)
	}
	answers := func() map[string][]string {
		out := map[string][]string{}
		for _, p := range s.Questions() {
			out[p.ID] = p.Reply
		}
		return out
	}
	s.Adopt("第一版", "做的", "m", nil)
	s.Answered(answers())
	first := ids(s.Questions())
	s.Guesses = map[string]core.Guess{first[0]: {Right: false}, first[1]: {Right: true}}

	all := slices.Clone(first)
	apart := func() {
		t.Helper()
		for _, p := range s.Examples() {
			if slices.Contains(all, p.ID) {
				t.Fatal("出過的題目變成範例")
			}
		}
		found, err := c.Search(s, "", 100000)
		if err != nil {
			t.Fatal(err)
		}
		near, plain, err := c.Recall(s, "晚上要不要吃飯", "", 1000, 1000)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range slices.Concat(found, near, plain) {
			if slices.Contains(all, p.ID) {
				t.Fatal("找得到出過的題目")
			}
		}
	}
	apart()

	r, err = c.NewQuestions(s)
	if err != nil {
		t.Fatal(err)
	}
	s.NewBatch(r)
	if s.BatchNo() != 2 || len(s.Questions()) != tone.NumQuestions || len(s.Quiz()) != 0 || len(s.Guesses) != 0 {
		t.Fatalf("第二批：%d %d %d", s.BatchNo(), len(s.Questions()), len(s.Quiz()))
	}
	for _, id := range ids(s.Questions()) {
		if slices.Contains(first, id) {
			t.Fatal("又出到舊題")
		}
	}
	all = append(all, ids(s.Questions())...)
	apart()
	v := s.Versions[0]
	if len(s.Versions) != 1 || v.BatchNo() != 2 || v.N != 0 || v.Off != -1 || len(v.Past) != 1 ||
		v.Past[0].Batch != 1 || v.Past[0].N != 2 || v.Past[0].Fooled != 1 || len(v.Past[0].Guesses) != 2 {
		t.Fatalf("舊批次沒收好：%+v", v)
	}

	s.Answered(answers())
	s.Guesses = map[string]core.Guess{s.Questions()[0].ID: {Right: false}}
	s.Adopt("第二版", "改的", "m", answers())
	// 換回第一版：它沒考過這一批，舊分數不能被現在的題目蓋掉
	if err := s.Restore(v.T); err != nil || len(s.Quiz()) == 0 {
		t.Fatal(err, len(s.Quiz()))
	}
	if err := c.Save(s); err != nil {
		t.Fatal(err)
	}
	s, _, err = c.Load("")
	if err != nil || s.BatchNo() != 2 || len(s.Asked) != 2*tone.NumQuestions || s.Versions[0].N != 1 || s.Versions[0].Past[0].N != 2 {
		t.Fatalf("讀回來：%v %d %d %+v", err, s.BatchNo(), len(s.Asked), s.Versions[0])
	}

	// 改每年算法是整批重挑，出過的照樣避開
	s.Fresh = true
	r, err = c.Analyze(s)
	if err != nil {
		t.Fatal(err)
	}
	s.Fresh = false
	for _, id := range ids(r.Questions) {
		if slices.Contains(all, id) {
			t.Fatal("重挑出到舊題")
		}
	}
	s.Take(r)
	if s.BatchNo() != 3 || len(s.Answers) != 0 {
		t.Fatalf("重挑要算新的一批：%d", s.BatchNo())
	}
	s.Answered(answers())
	all = append(all, ids(s.Questions())...)

	// 一直換到用完
	for s.Result.More {
		if r, err = c.NewQuestions(s); err != nil {
			t.Fatal(err)
		}
		s.NewBatch(r)
		for _, id := range ids(s.Questions()) {
			if slices.Contains(all, id) {
				t.Fatal("又出到舊題")
			}
		}
		s.Answered(answers())
		all = append(all, ids(s.Questions())...)
	}
	apart()
	if _, err := c.NewQuestions(s); !errors.Is(err, core.ErrNoMore) {
		t.Fatalf("用完了還換得到：%v", err)
	}
	// 用完之後照常重算，不換題
	before := ids(s.Questions())
	if r, err = c.Analyze(s); err != nil {
		t.Fatal(err)
	}
	s.Take(r)
	if !slices.Equal(ids(s.Questions()), before) || len(s.Quiz()) != len(before) {
		t.Fatal("重算換掉了題目")
	}
}

// 沒有批次這幾欄的舊資料是第 1 批；存著答案的題目算出過。
func TestOldStateBatch(t *testing.T) {
	c, src := setup(t)
	c.Import([]string{src}, nil)
	s := &core.State{}
	r, err := c.Analyze(s)
	if err != nil {
		t.Fatal(err)
	}
	s.Result, s.Skill, s.Now = r, "x", 1
	s.Answers = map[string][]string{r.Questions[0].ID: {"好"}}
	s.Guesses = map[string]core.Guess{r.Questions[0].ID: {Right: false}}
	s.Versions = []core.Version{{T: 1, Skill: "x", Answers: s.Answers, Guesses: s.Guesses, N: 1, Fooled: 1}}
	if s.BatchNo() != 1 || s.Versions[0].BatchNo() != 1 {
		t.Fatal("舊資料要是第 1 批")
	}
	if r, err = c.NewQuestions(s); err != nil {
		t.Fatal(err)
	}
	s.NewBatch(r)
	if s.BatchNo() != 2 || s.Versions[0].Past[0].Fooled != 1 {
		t.Fatalf("%d %+v", s.BatchNo(), s.Versions[0])
	}
}

// 猜題分作答者：舊資料算「我自己」，同一批可以自己和朋友分開記、分開算，換批和存讀檔都會保留。
func TestQuizResponderSplit(t *testing.T) {
	c, src := setup(t)
	if _, err := c.Import([]string{src}, nil); err != nil {
		t.Fatal(err)
	}
	s := &core.State{}
	r, err := c.Analyze(s)
	if err != nil {
		t.Fatal(err)
	}
	s.Take(r)
	ans := map[string][]string{}
	for _, p := range s.Questions() {
		ans[p.ID] = p.Reply
	}
	s.Adopt("第一版", "做的", "m", ans)
	qs := ids(s.Questions())

	// 舊格式（By 空字串）算「我自己」
	s.Guesses = map[string]core.Guess{qs[0]: {Right: true}, qs[1]: {Right: false}}
	if s.Guesses[qs[0]].Who() != core.ByMe {
		t.Fatal("舊資料作答者應該算我自己")
	}

	// 朋友在同一批作答，不會蓋掉自己的紀錄
	s.RecordGuess(qs[0], core.ByFriend, false)
	s.RecordGuess(qs[1], core.ByFriend, false)
	s.RecordGuess(qs[2], core.ByFriend, true)

	meN, meFooled, frN, frFooled := s.TallySplit()
	if meN != 2 || meFooled != 1 || frN != 3 || frFooled != 2 {
		t.Fatalf("分數沒分開：me=%d/%d friend=%d/%d", meFooled, meN, frFooled, frN)
	}
	if err := c.Save(s); err != nil {
		t.Fatal(err)
	}
	loaded, _, err := c.Load("")
	if err != nil {
		t.Fatal(err)
	}
	meN, meFooled, frN, frFooled = loaded.TallySplit()
	if meN != 2 || meFooled != 1 || frN != 3 || frFooled != 2 {
		t.Fatalf("讀回來分數不對：me=%d/%d friend=%d/%d", meFooled, meN, frFooled, frN)
	}
	if v := loaded.Versions[0]; v.N != 2 || v.Fooled != 1 || v.FriendN != 3 || v.FriendFooled != 2 {
		t.Fatalf("版本裡的分數沒分開：%+v", v)
	}

	// 換批時兩邊都收進 Past
	r2, err := c.NewQuestions(loaded)
	if err != nil {
		t.Fatal(err)
	}
	loaded.NewBatch(r2)
	if len(loaded.Guesses) != 0 || len(loaded.FriendGuesses) != 0 {
		t.Fatal("新一批猜測應該清空")
	}
	past := loaded.Versions[0].Past
	if len(past) != 1 || past[0].N != 2 || past[0].Fooled != 1 || past[0].FriendN != 3 || past[0].FriendFooled != 2 {
		t.Fatalf("舊批次沒保留朋友分數：%+v", past)
	}
}
