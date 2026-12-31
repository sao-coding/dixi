package core

// 猜題的批次。同一批題目看久了，使用者記得哪句是自己講的，分數量到的是記憶；
// 所以可以換一批沒出過的，分數照批次分開，不同批的不放在一起比。

import (
	"errors"
	"maps"
	"slices"

	"dixi/internal/tone"
)

const (
	keepAsked = 2000 // 出過的題目最多記這麼多個，超過忘掉最舊的
	keepPast  = 10   // 每一版最多留幾批舊分數

	ByMe     = "me"     // 自己作答（舊資料預設）
	ByFriend = "friend" // 朋友作答
)

// ErrNoMore 是沒考過的對話不夠湊一批了。
var ErrNoMore = errors.New("沒有沒考過的對話了")

// Round 是某一版在以前某一批題目上的成績，猜過的都留著。
type Round struct {
	Batch         int                 `json:"batch"`
	Answers       map[string][]string `json:"answers,omitempty"`
	Guesses       map[string]Guess    `json:"guesses,omitempty"`
	FriendGuesses map[string]Guess    `json:"friendGuesses,omitempty"`
	Off           float64             `json:"off"`
	N             int                 `json:"n"`
	Fooled        int                 `json:"fooled"`
	FriendN       int                 `json:"friendN,omitempty"`
	FriendFooled  int                 `json:"friendFooled,omitempty"`
}

// 沒有記批次的舊資料都是第 1 批。
func batchNo(n int) int { return max(n, 1) }

// BatchNo 是現在這批題目是第幾批。
func (s *State) BatchNo() int { return batchNo(s.Batch) }

// BatchNo 是這一版的分數是第幾批題目量的。
func (v Version) BatchNo() int { return batchNo(v.Batch) }

// move 讓這一版改考第 n 批：原本那批的答案、猜測和分數收進 Past。
func (v *Version) move(n int) {
	if v.BatchNo() == n {
		return
	}
	if len(v.Answers) > 0 || len(v.Guesses) > 0 || len(v.FriendGuesses) > 0 {
		v.Past = append(slices.Clone(v.Past), Round{
			Batch: v.BatchNo(), Answers: v.Answers, Guesses: v.Guesses, FriendGuesses: v.FriendGuesses,
			Off: v.Off, N: v.N, Fooled: v.Fooled, FriendN: v.FriendN, FriendFooled: v.FriendFooled,
		})
		v.Past = v.Past[max(0, len(v.Past)-keepPast):]
	}
	v.Batch, v.Answers, v.Guesses, v.FriendGuesses, v.Off, v.N, v.Fooled, v.FriendN, v.FriendFooled = n, nil, nil, nil, -1, 0, 0, 0, 0
}

// asked 是出過的全部題目。有 Asked 這一欄之前出的，從存著的答案和猜測認。
func (s *State) asked() []string {
	all := map[string]bool{}
	answered := func(a map[string][]string, g map[string]Guess) {
		for id := range a {
			all[id] = true
		}
		for id := range g {
			all[id] = true
		}
	}
	answered(s.Answers, s.Guesses)
	answered(nil, s.FriendGuesses)
	for _, v := range s.Versions {
		answered(v.Answers, v.Guesses)
		answered(nil, v.FriendGuesses)
		for _, r := range v.Past {
			answered(r.Answers, r.Guesses)
			answered(nil, r.FriendGuesses)
		}
	}
	for _, id := range s.Asked {
		delete(all, id)
	}
	// 照記下來的順序，沒記過的排在前面當作比較舊
	return append(slices.Sorted(maps.Keys(all)), s.Asked...)
}

// ask 記下出過的題目。
func (s *State) ask(ids []string) {
	out := s.asked()
	seen := make(map[string]bool, len(out))
	for _, id := range out {
		seen[id] = true
	}
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	s.Asked = out[max(0, len(out)-keepAsked):]
}

// Answered 收下 AI 對這批題目的答案，之前的猜測清掉重猜。
func (s *State) Answered(ans map[string][]string) {
	s.ask(slices.Sorted(maps.Keys(ans)))
	s.Answers, s.Guesses, s.FriendGuesses = ans, nil, nil
}

// GuessesOf 回傳指定作答者的猜測表；沒指定或舊資料都算我自己。
func (s *State) GuessesOf(by string) map[string]Guess {
	if by == ByFriend {
		return s.FriendGuesses
	}
	return s.Guesses
}

// RecordGuess 記下一題的猜測結果，自己和朋友分開存。
func (s *State) RecordGuess(id, by string, right bool) {
	if by == ByFriend {
		g := maps.Clone(s.FriendGuesses)
		if g == nil {
			g = map[string]Guess{}
		}
		g[id] = Guess{Right: right, By: ByFriend}
		s.FriendGuesses = g
		return
	}
	g := maps.Clone(s.Guesses)
	if g == nil {
		g = map[string]Guess{}
	}
	g[id] = Guess{Right: right, By: ByMe}
	s.Guesses = g
}

// TallyBy 回傳指定作答者在這批題目猜了幾題、被騙幾題。
func (s *State) TallyBy(by string) (n, fooled int) {
	gs := s.GuessesOf(by)
	for _, p := range s.Quiz() {
		if g, ok := gs[p.ID]; ok {
			if n++; !g.Right {
				fooled++
			}
		}
	}
	return n, fooled
}

// TallySplit 一次回傳自己和朋友各自猜了幾題、被騙幾題。
func (s *State) TallySplit() (meN, meFooled, friendN, friendFooled int) {
	meN, meFooled = s.TallyBy(ByMe)
	friendN, friendFooled = s.TallyBy(ByFriend)
	return
}

// Repick 讓下次計算重挑範例。考題留著：加一份紀錄就把猜過的題目換掉沒有道理。
func (s *State) Repick() {
	if s.Result != nil {
		s.Result = &tone.Result{Questions: s.Result.Questions}
	}
}

// Take 換上新算好的結果。出過的那批題目大半被換掉了，就算新的一批。
func (s *State) Take(r *tone.Result) {
	var old []string
	if s.Result != nil {
		for _, p := range s.Result.Questions {
			old = append(old, p.ID)
		}
	} else {
		old = slices.Collect(maps.Keys(s.Answers))
	}
	asked := s.asked()
	seen := slices.ContainsFunc(old, func(id string) bool { return slices.Contains(asked, id) })
	same := 0
	for _, p := range r.Questions {
		if slices.Contains(old, p.ID) {
			same++
		}
	}
	if !seen || len(r.Questions) == 0 || same*2 >= len(r.Questions) {
		s.Result = r
		return
	}
	s.first()
	s.sync() // 趁題目還沒換，把這批的分數記好
	s.ask(nil)
	s.Batch = s.BatchNo() + 1
	s.Answers, s.Guesses, s.FriendGuesses, s.Result = nil, nil, nil, r
	s.Versions = slices.Clone(s.Versions)
	for i := range s.Versions {
		if v := &s.Versions[i]; v.T == s.Now {
			v.move(s.Batch)
		}
	}
}

// NewBatch 換上 NewQuestions 挑好的那一批。
func (s *State) NewBatch(r *tone.Result) {
	var ids []string
	for _, p := range s.Questions() {
		ids = append(ids, p.ID)
	}
	s.ask(ids)
	s.Take(r)
}

// NewQuestions 從沒出過的對話挑一批新題目，不改 s。回傳的結果用 s.NewBatch 換上。
func (c *Core) NewQuestions(s *State) (*tone.Result, error) {
	t := *s
	t.Asked = slices.Clone(s.Asked)
	for _, p := range s.Questions() {
		t.ask([]string{p.ID})
	}
	t.newBatch = true
	r, err := c.Analyze(&t)
	if err != nil {
		return nil, err
	}
	// 不夠的時候 Analyze 會拿出過的補滿，那就不要換
	if len(r.Questions) < tone.NumQuestions || slices.ContainsFunc(r.Questions, func(p tone.Pair) bool { return slices.Contains(t.Asked, p.ID) }) {
		return nil, ErrNoMore
	}
	return r, nil
}
