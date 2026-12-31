package voice

import (
	"context"
	"fmt"
	"strings"

	"dixi/internal/chat"
	"dixi/internal/tone"
)

// MaxCritiqueRounds 是批改迴圈最多幾輪（每輪最多問 AI 一次挑錯、一次重寫）。
const MaxCritiqueRounds = 2

const maxCritiqueRefs = 6

func writeCritiqueRefs(b *strings.Builder, refs []tone.Pair, ms []chat.Mask) {
	if len(refs) == 0 {
		return
	}
	n := min(len(refs), maxCritiqueRefs)
	b.WriteString("\n# 我真的說過的原話（當作語氣標準）\n")
	for _, p := range refs[:n] {
		if len(p.Context) > 0 {
			they := chat.ApplyMasks(strings.Join(p.Context[len(p.Context)-1].Msgs, "／"), ms)
			fmt.Fprintf(b, "對方：%s\n", they)
		}
		mine := chat.ApplyMasks(strings.Join(p.Reply, "／"), ms)
		fmt.Fprintf(b, "我：%s\n", mine)
	}
}

// CritiquePrompt 請 AI 拿挑出的原話當標準，挑出目前回覆不像的地方。
// 夠像就直接回「通過」。
func CritiquePrompt(they, draft string, refs []tone.Pair, ms []chat.Mask, langID string) string {
	var b strings.Builder
	b.WriteString("請當語氣檢查員，拿下面「我真的說過的原話」當標準，檢查這句 AI 寫的草稿像不像我。" + noTools + `
只挑出真的不像的地方（例如太客套、太書面、用了我不會用的詞或標點、句子太長或太像客服）。
如果已經很像、不用改，只輸出兩個字：通過
如果要改，列 1 到 3 點具體問題，每點一行，不要自己重寫整句，也不要加多餘說明。
` + writeIn(langID, ""))
	writeCritiqueRefs(&b, refs, ms)
	b.WriteString("\n# 對方剛剛說\n" + chat.ApplyMasks(they, ms) + "\n")
	b.WriteString("\n# AI 寫的草稿（一行一則）\n" + chat.ApplyMasks(draft, ms) + "\n")
	return b.String()
}

// ParseCritique 判斷 AI 的批改結果是不是通過了。
func ParseCritique(out string) (pass bool, notes string) {
	s := strings.TrimSpace(strings.ReplaceAll(out, "\r\n", "\n"))
	if s == "" {
		return true, ""
	}
	clean := strings.Trim(s, "。！!．.「」『』\"' \t")
	switch strings.ToLower(clean) {
	case "通過", "通过", "ok", "pass", "沒問題", "没问题", "不用改":
		return true, ""
	}
	if strings.HasPrefix(clean, "通過") && chat.RuneLen(clean) <= 6 {
		return true, ""
	}
	return false, s
}

// RewritePrompt 請 AI 照批改意見重寫回覆。
func RewritePrompt(they, draft, critique string, refs []tone.Pair, ms []chat.Mask, langID string) string {
	var b strings.Builder
	b.WriteString("請照下面的檢查意見重寫這句回覆，讓它更像「我真的說過的原話」。" + noTools + `
只輸出重寫後的訊息，一則一行，不要加引號、名字或說明。不要編造原本沒提到的事實。
` + writeIn(langID, ""))
	writeCritiqueRefs(&b, refs, ms)
	b.WriteString("\n# 對方剛剛說\n" + chat.ApplyMasks(they, ms) + "\n")
	b.WriteString("\n# 目前的草稿\n" + chat.ApplyMasks(draft, ms) + "\n")
	b.WriteString("\n# 不像的地方\n" + chat.ApplyMasks(critique, ms) + "\n")
	return b.String()
}

// CritiqueLoop 執行批改迴圈：每輪先請 AI 挑錯，通過就提前停；否則請 AI 重寫，最多 rounds 輪（上限 MaxCritiqueRounds）。
// 回傳最後的草稿、實際重寫了幾輪，以及若有錯誤時最後的錯誤（失敗時 final 仍保留前一版可用內容）。
func CritiqueLoop(ctx context.Context, ask func(context.Context, string) (string, error), they, draft string, refs []tone.Pair, ms []chat.Mask, langID string, rounds int) (final string, used int, err error) {
	cur := strings.TrimSpace(draft)
	if cur == "" || rounds <= 0 || ask == nil {
		return cur, 0, nil
	}
	rounds = min(rounds, MaxCritiqueRounds)
	for range rounds {
		if ctx.Err() != nil {
			return cur, used, ctx.Err()
		}
		notes, err := ask(ctx, CritiquePrompt(they, cur, refs, ms, langID))
		if err != nil {
			return cur, used, err
		}
		pass, why := ParseCritique(notes)
		if pass {
			return cur, used, nil
		}
		next, err := ask(ctx, RewritePrompt(they, cur, why, refs, ms, langID))
		if err != nil {
			return cur, used, err
		}
		used++
		if trimmed := strings.TrimSpace(next); trimmed != "" {
			cur = trimmed
		} else {
			break
		}
	}
	return cur, used, nil
}
