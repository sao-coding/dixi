package core

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"dixi/internal/ai"
	"dixi/internal/chat"
	"dixi/internal/lang"
	"dixi/internal/tone"
	"dixi/internal/voice"
)

// 第 3 層建檔的步驟代號，畫面照這個換成三種語言。
const (
	StepContrast  = "contrast"
	StepHypos     = "hypos"
	StepCards     = "cards"
	StepTestHypos = "test-hypos"
	StepPick      = "pick"
)

const (
	maxContrastItems = 12
	maxHypos         = 3
	maxCardBatches   = 2
	maxValidMine     = 24
	maxValidScore    = 16
	cardBatchSize    = 12
	// BuildEstCalls 是同意畫面上提示的「大約多問幾輪」（1 對比 + 1 提假設 + 2 基準 + 最多 2 批錯誤卡與重考 + 最多 3 條假設驗證）。
	BuildMinCalls = 8
	BuildMaxCalls = 20
)

// BuildResult 是第 3 層建檔跑完的結果（錯誤卡、對比筆記、驗證過的假設、以及挑中分數最高的檔案）。
type BuildResult struct {
	Skill    string
	Cards    []voice.Card
	Contrast string
	Hypos    []string
	Score    float64 // 在驗證題上的總差距，越小越像
	Changed  bool    // Skill 是否與傳入的不同且分數更好
	Calls    int     // 這次總共問了 AI 幾次
}

// SplitValid 把驗證用往來穩定切成兩半：mine 用來找錯誤卡，score 用來測假設和挑版本。
// 同一段對話（由 PartnerID + 附近時間估算或 ID）盡量分開不重疊，且完全不會碰考試集。
func SplitValid(valid []tone.Pair) (mine, score []tone.Pair) {
	if len(valid) == 0 {
		return nil, nil
	}
	if len(valid) == 1 {
		cp := slices.Clone(valid)
		return cp, slices.Clone(cp)
	}
	for _, p := range valid {
		n, _ := strconv.ParseInt(chat.Hash("valid-half|" + p.ID)[:6], 16, 64)
		if n%2 == 0 {
			mine = append(mine, p)
		} else {
			score = append(score, p)
		}
	}
	if len(mine) == 0 || len(score) == 0 {
		mid := len(valid) / 2
		return slices.Clone(valid[:mid]), slices.Clone(valid[mid:])
	}
	return mine, score
}

// CombinedScore 把程式量的差距（tone.Gap）和 AI 判斷像不像的分數合起來。越小越像。
func CombinedScore(gaps []tone.Gap, verdicts map[int]voice.Verdict) float64 {
	dist := tone.Distance(gaps)
	if len(verdicts) == 0 {
		return dist
	}
	sum := 0.0
	for _, v := range verdicts {
		sum += (10 - max(0, min(10, v.Score))) / 2.5
	}
	avgPenalty := sum / float64(len(verdicts))
	return math.Round((dist+avgPenalty)*100) / 100
}

// cardGap 量單一題 AI 猜的和本人真的差多少（長度、則數、標點、用字）。
func cardGap(real, guess []string, langID string, w tone.Words) float64 {
	mine := [][]string{real}
	ai := [][]string{guess}
	gs := append(tone.Compare(mine, ai, langID), tone.CompareWords(mine, ai, w)...)
	return tone.Distance(gs)
}

func cardGapSummary(real, guess []string, langID string, w tone.Words) string {
	gs := append(tone.Compare([][]string{real}, [][]string{guess}, langID), tone.CompareWords([][]string{real}, [][]string{guess}, w)...)
	var parts []string
	if len(real) != len(guess) {
		parts = append(parts, fmt.Sprintf("則數 我 %d 則／AI %d 則", len(real), len(guess)))
	}
	rLen, gLen := chat.RuneLen(strings.Join(real, "")), chat.RuneLen(strings.Join(guess, ""))
	if diff := rLen - gLen; diff > 3 || diff < -3 {
		parts = append(parts, fmt.Sprintf("總字數 我 %d 字／AI %d 字", rLen, gLen))
	}
	for _, g := range gs {
		if g.ID == lang.Len || g.ID == lang.Burst || g.Off() < 0.8 || len(parts) >= 4 {
			continue
		}
		if g.Percent {
			parts = append(parts, fmt.Sprintf("%s 我 %s%%／AI %s%%", g.Name, tone.Num(g.Me), tone.Num(g.AI)))
		}
	}
	return strings.Join(parts, "，")
}

func (s *State) gapsOfPairs(pairs []tone.Pair, ans map[string][]string) []tone.Gap {
	var mine, aiAns [][]string
	for _, p := range pairs {
		if a := ans[p.ID]; len(a) > 0 {
			masked := make([]string, len(p.Reply))
			for i, m := range p.Reply {
				masked[i] = chat.ApplyMasks(m, s.Masks)
			}
			mine, aiAns = append(mine, masked), append(aiAns, a)
		}
	}
	if len(mine) == 0 {
		return nil
	}
	gs := append(tone.Compare(mine, aiAns, s.WritingLang()), tone.CompareWords(mine, aiAns, s.wordLists())...)
	slices.SortStableFunc(gs, func(a, b tone.Gap) int { return cmp.Compare(b.Off(), a.Off()) })
	return gs
}

func (c *Core) contrastItems(s *State, limit int) (items []voice.ContrastItem, friendLines []string, err error) {
	c.data.Lock()
	lib, err := c.library()
	c.data.Unlock()
	if err != nil {
		return nil, nil, err
	}
	if s.Target != "" {
		lib = lib.As(s.Target)
	}
	now := *s
	c.Carry(&now)
	o := now.options()
	set := c.Settings()
	set.when(&o, now.Target)
	set.tags(&o)
	raw := tone.ContrastCandidates(lib, o, limit)
	items = make([]voice.ContrastItem, 0, len(raw))
	for _, r := range raw {
		it := voice.ContrastItem{
			Room:   r.Room,
			They:   maskSlice(r.They, s.Masks),
			Others: maskSlice(r.Others, s.Masks),
			Mine:   maskSlice(r.Mine, s.Masks),
		}
		items = append(items, it)
		for _, line := range it.Others {
			friendLines = append(friendLines, line)
		}
		for _, line := range r.Others {
			friendLines = append(friendLines, line)
		}
	}
	return items, friendLines, nil
}

func maskSlice(in []string, ms []chat.Mask) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = chat.ApplyMasks(s, ms)
	}
	return out
}

func lastThey(p tone.Pair) []string {
	if len(p.Context) == 0 {
		return nil
	}
	return p.Context[len(p.Context)-1].Msgs
}

func (c *Core) askChatter(ctx context.Context, prompt string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	set := c.Settings()
	return ai.Once(ctx, set.Provider(), set.ChatterModel(), prompt, nil)
}

func (c *Core) askWriter(ctx context.Context, prompt string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Minute)
	defer cancel()
	set := c.Settings()
	return ai.Once(ctx, set.Provider(), set.WriterModel(), prompt, nil)
}

func (c *Core) evalOnPairs(ctx context.Context, s *State, skill string, pairs []tone.Pair) (ans map[string][]string, gaps []tone.Gap, verdicts map[int]voice.Verdict, score float64, calls int, err error) {
	if len(pairs) == 0 {
		return nil, nil, nil, 0, 0, nil
	}
	raw, err := c.askChatter(ctx, voice.QuizPrompt(skill, pairs, s.Masks, s.WritingLang()))
	calls++
	if err != nil {
		return nil, nil, nil, 0, calls, err
	}
	ans = voice.ParseQuiz(raw, pairs)
	if len(ans) == 0 {
		return nil, nil, nil, 0, calls, nil
	}
	gaps = s.gapsOfPairs(pairs, ans)
	w := s.wordLists()
	var jItems []voice.JudgeItem
	var jOrder []int
	for i, p := range pairs {
		g := ans[p.ID]
		if len(g) == 0 {
			continue
		}
		realMasked := maskSlice(p.Reply, s.Masks)
		jItems = append(jItems, voice.JudgeItem{
			They:    maskSlice(lastThey(p), s.Masks),
			Guess:   maskSlice(g, s.Masks),
			Real:    realMasked,
			Summary: cardGapSummary(realMasked, g, s.WritingLang(), w),
		})
		jOrder = append(jOrder, i)
	}
	if len(jItems) > 0 {
		jOut, jErr := c.askChatter(ctx, voice.JudgePrompt(skill, jItems, s.Masks, s.WritingLang()))
		calls++
		if jErr != nil {
			if ctx.Err() != nil {
				return ans, gaps, nil, CombinedScore(gaps, nil), calls, ctx.Err()
			}
			// 評分失敗仍保留程式量的分數，不讓整輪建檔中斷
			return ans, gaps, nil, CombinedScore(gaps, nil), calls, nil
		}
		parsed := voice.ParseJudge(jOut, len(jItems))
		verdicts = make(map[int]voice.Verdict, len(parsed))
		for k, v := range parsed {
			verdicts[jOrder[k]] = v
		}
	}
	return ans, gaps, verdicts, CombinedScore(gaps, verdicts), calls, nil
}

// BuildLayer3 執行第 3 層建檔：
// 1. 寫對比筆記（只送學習用往來裡別人的回覆，不存原文、不進 SKILL.md）
// 2. 從學習用往來提出行為假設（不寫 MBTI 或個性標籤）
// 3. 用驗證用往來的一半挖錯誤卡（10 到 20 張），用另一半驗證並挑分數最高的版本
// 4. 每條行為假設拿驗證題測，加進去分數有變好才留下
// 考試用的往來（test / s.Questions()）絕對不會在這裡用到。
func (c *Core) BuildLayer3(ctx context.Context, s *State, skill string, progress func(step string)) (BuildResult, error) {
	res := BuildResult{Skill: skill}
	report := func(step string) {
		if progress != nil {
			progress(step)
		}
	}
	valid, err := c.Valid(s)
	if err != nil {
		return res, err
	}
	if len(valid) == 0 {
		return res, nil
	}
	minePool, scorePool := SplitValid(valid)
	if len(minePool) > maxValidMine {
		minePool = minePool[:maxValidMine]
	}
	if len(scorePool) > maxValidScore {
		scorePool = scorePool[:maxValidScore]
	}
	if err := ctx.Err(); err != nil {
		return res, err
	}

	// 1. 對比筆記（只從學習用往來找，朋友原話不會寫進成品或存進 State）
	report(StepContrast)
	cItems, friendLines, err := c.contrastItems(s, maxContrastItems)
	if err != nil {
		return res, err
	}
	if len(cItems) > 0 {
		out, err := c.askWriter(ctx, voice.ContrastPrompt(cItems, s.Masks, s.WritingLang()))
		res.Calls++
		if err != nil {
			return res, err
		}
		res.Contrast = voice.CleanContrast(out, friendLines)
	}
	if err := ctx.Err(); err != nil {
		return res, err
	}

	// 2. 從學習用往來提出行為假設
	report(StepHypos)
	var proposed []string
	if ex := s.Examples(); len(ex) > 0 {
		out, err := c.askWriter(ctx, voice.HypoPrompt(ex, s.Masks, s.WritingLang()))
		res.Calls++
		if err != nil {
			return res, err
		}
		proposed = voice.ParseHypos(out, maxHypos)
	}
	if err := ctx.Err(); err != nil {
		return res, err
	}

	// 基準分數（用 scorePool 算，不碰考試集）
	bestSkill := skill
	baseAns, bestGaps, _, bestScore, calls, err := c.evalOnPairs(ctx, s, bestSkill, scorePool)
	res.Calls += calls
	if err != nil {
		return res, err
	}
	hasScore := len(baseAns) > 0
	res.Score = bestScore

	// 3. 測每條行為假設：單獨加進去分數有變好才留下
	if len(proposed) > 0 && hasScore {
		report(StepTestHypos)
		hypoBaseScore := bestScore
		if res.Contrast != "" {
			withC := voice.ApplyNotes(bestSkill, res.Contrast, nil, nil, s.Masks)
			cAns, cGaps, _, cScore, cCalls, err := c.evalOnPairs(ctx, s, withC, scorePool)
			res.Calls += cCalls
			if err != nil {
				return res, err
			}
			if len(cAns) > 0 {
				hypoBaseScore = cScore
				if cScore < bestScore {
					bestSkill = withC
					bestGaps = cGaps
					bestScore = cScore
					res.Changed = true
				}
			}
		}
		var kept []string
		for _, h := range proposed {
			if err := ctx.Err(); err != nil {
				return res, err
			}
			tryHypos := append(slices.Clone(kept), h)
			cand := voice.ApplyNotes(skill, res.Contrast, tryHypos, nil, s.Masks)
			hAns, gaps, _, score, nCalls, err := c.evalOnPairs(ctx, s, cand, scorePool)
			res.Calls += nCalls
			if err != nil {
				return res, err
			}
			if len(hAns) > 0 && score < hypoBaseScore-0.05 {
				kept = tryHypos
				hypoBaseScore = score
				if score < bestScore {
					bestSkill = cand
					bestGaps = gaps
					bestScore = score
					res.Changed = true
				}
			}
		}
		res.Hypos = kept
	}

	// 4. 分批挖錯誤卡，每加一批就用 scorePool 重考，只留分數最高的版本
	type scoredCard struct {
		card voice.Card
		bad  float64
	}
	var allCards []scoredCard
	seenCard := map[string]bool{}
	w := s.wordLists()

	for batch := 0; batch < maxCardBatches && len(allCards) < voice.MaxCards; batch++ {
		from := batch * cardBatchSize
		if from >= len(minePool) {
			break
		}
		to := min(from+cardBatchSize, len(minePool))
		sub := minePool[from:to]
		if err := ctx.Err(); err != nil {
			return res, err
		}

		report(StepCards)
		ans, _, verdicts, _, nCalls, err := c.evalOnPairs(ctx, s, bestSkill, sub)
		res.Calls += nCalls
		if err != nil {
			return res, err
		}
		added := 0
		for i, p := range sub {
			guess := ans[p.ID]
			if len(guess) == 0 {
				continue
			}
			realMasked := maskSlice(p.Reply, s.Masks)
			guessMasked := maskSlice(guess, s.Masks)
			if slices.Equal(realMasked, guessMasked) {
				continue
			}
			pg := cardGap(realMasked, guessMasked, s.WritingLang(), w)
			v, hasV := verdicts[i]
			unlike := (hasV && (!v.Like || v.Score < 6.5)) || (!hasV && pg >= 0.8)
			if !unlike {
				continue
			}
			why := ""
			if hasV {
				why = v.Why
			}
			if why == "" {
				why = cardGapSummary(realMasked, guessMasked, s.WritingLang(), w)
			}
			card := voice.Card{
				They:  maskSlice(lastThey(p), s.Masks),
				Guess: guessMasked,
				Real:  realMasked,
				Why:   chat.ApplyMasks(why, s.Masks),
			}
			key := strings.Join(card.They, "|") + "=>" + strings.Join(card.Real, "|")
			if seenCard[key] {
				continue
			}
			seenCard[key] = true
			badness := pg
			if hasV {
				badness += (10 - v.Score) / 2.5
			}
			allCards = append(allCards, scoredCard{card: card, bad: badness})
			added++
		}
		if added == 0 {
			continue
		}
		slices.SortStableFunc(allCards, func(a, b scoredCard) int {
			return cmp.Compare(b.bad, a.bad)
		})
		if len(allCards) > voice.MaxCards {
			allCards = allCards[:voice.MaxCards]
		}
		cards := make([]voice.Card, len(allCards))
		for i, sc := range allCards {
			cards[i] = sc.card
		}
		res.Cards = cards

		// 每加一批錯誤卡就改版並用另一批驗證題（scorePool）重考，只留分數最高的版本
		report(StepPick)
		reviseOut, err := c.askWriter(ctx, voice.ReviseBuildPrompt(chat.ApplyMasks(bestSkill, s.Masks), bestGaps, cards, res.Contrast, res.Hypos, s.WritingLang(), s.AIWords()...))
		res.Calls++
		if err != nil {
			return res, err
		}
		candSkill, cleanErr := voice.CleanSkill(reviseOut)
		if cleanErr != nil {
			// AI 沒寫出完整檔案就改用直接附上筆記和錯誤卡的方式
			candSkill = bestSkill
		} else {
			candSkill = voice.Stamp(voice.KeepFixes(candSkill, s.Fixes, s.Masks), c.Settings().FileName(), s.Name)
		}
		candSkill = voice.ApplyNotes(candSkill, res.Contrast, res.Hypos, cards, s.Masks)
		candAns, candGaps, _, candScore, nCalls, err := c.evalOnPairs(ctx, s, candSkill, scorePool)
		res.Calls += nCalls
		if err != nil {
			return res, err
		}
		if len(candAns) > 0 && (!hasScore || candScore < bestScore) {
			bestSkill = candSkill
			bestGaps = candGaps
			bestScore = candScore
			hasScore = true
			res.Changed = true
		}
	}

	// 若有產出對比筆記／假設／錯誤卡，但前面某個候選沒被採用，仍試一次只加上筆記的版本，贏過基準才換
	if !res.Changed && (res.Contrast != "" || len(res.Hypos) > 0 || len(res.Cards) > 0) {
		report(StepPick)
		candSkill := voice.ApplyNotes(bestSkill, res.Contrast, res.Hypos, res.Cards, s.Masks)
		if candSkill != bestSkill {
			candAns, _, _, candScore, nCalls, err := c.evalOnPairs(ctx, s, candSkill, scorePool)
			res.Calls += nCalls
			if err != nil {
				return res, err
			}
			if len(candAns) > 0 && (!hasScore || candScore < bestScore) {
				bestSkill = candSkill
				bestScore = candScore
				hasScore = true
				res.Changed = true
			}
		}
	}

	res.Skill = bestSkill
	res.Score = bestScore
	return res, nil
}
