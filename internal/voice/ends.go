package voice

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"dixi/internal/lang"
	"dixi/internal/tone"
)

// goneSets 把使用者勾選「已經不用」的習慣整理成兩個集合：
// words 對照 emoji／口頭禪原文，ids 對照 HabitStat.ID。
func goneSets(hs []tone.Habit) (words, ids map[string]bool) {
	words, ids = map[string]bool{}, map[string]bool{}
	for _, x := range hs {
		if x.Word != "" {
			words[x.Word] = true
		}
		switch {
		case strings.HasPrefix(x.Key, "k:"):
			ids[strings.TrimPrefix(x.Key, "k:")] = true
		case strings.HasPrefix(x.Key, "p:"):
			ids[lang.EndPrefix+strings.TrimPrefix(x.Key, "p:")] = true
		case strings.HasPrefix(x.Key, "e:"):
			ids[lang.Emoji] = false // 單一 emoji 照 words 排除，不擋掉其他 emoji
		}
	}
	return words, ids
}

func habitCount(h tone.HabitStat) string {
	return fmt.Sprintf("%s（%d／%d 則）", h.Name, h.Hits, h.Total)
}

func particleName(h tone.HabitStat) string {
	return strings.TrimPrefix(h.Name, "句尾")
}

// endsText 只寫出兩端（幾乎不用、幾乎總是）和本人實際用的寫法（笑法、語助詞、emoji）。
// 中間比例和樣本太少無法判定的項目一律不寫，避免 AI 做過頭或把雜訊當習慣。
func endsText(p tone.Profile, goneWords, goneIDs map[string]bool) string {
	var b strings.Builder
	var neverFormat, neverLaugh, neverParticle []string
	var always []string
	var usedLaugh, usedParticle []string
	hasEmojiStat, emojiOK := false, false
	omitted := 0

	for _, h := range p.Ends {
		g := tone.HabitGroup(h.ID)
		if g == tone.HabitEmoji {
			hasEmojiStat = true
			emojiOK = h.Certainty == tone.CertEstimable && (h.End == tone.EndMiddle || h.End == tone.EndAlways)
		}
		if goneIDs[h.ID] {
			continue
		}
		switch h.End {
		case tone.EndNever:
			switch g {
			case tone.HabitLaugh:
				neverLaugh = append(neverLaugh, habitCount(h))
			case tone.HabitParticle:
				neverParticle = append(neverParticle, fmt.Sprintf("%s（%d／%d 則）", particleName(h), h.Hits, h.Total))
			default:
				neverFormat = append(neverFormat, habitCount(h))
			}
		case tone.EndAlways:
			always = append(always, habitCount(h))
			switch g {
			case tone.HabitLaugh:
				usedLaugh = append(usedLaugh, h.Name)
			case tone.HabitParticle:
				usedParticle = append(usedParticle, particleName(h))
			}
		case tone.EndMiddle:
			if h.Certainty != tone.CertEstimable {
				omitted++
				continue
			}
			switch g {
			case tone.HabitLaugh:
				usedLaugh = append(usedLaugh, h.Name)
			case tone.HabitParticle:
				usedParticle = append(usedParticle, particleName(h))
			default:
				// 標點、格式類的中間比例不寫進提示
				omitted++
			}
		default:
			omitted++
		}
	}

	if len(always) > 0 {
		b.WriteString("- 幾乎總是（寫進「說話方式」）：" + strings.Join(always, "、") + "\n")
	}
	if len(neverFormat) > 0 {
		b.WriteString("- 標點與格式幾乎不用（寫進「不要這樣」）：" + strings.Join(neverFormat, "、") + "\n")
	}
	if len(neverLaugh) > 0 {
		b.WriteString("- 笑法幾乎不用（寫進「不要這樣」）：" + strings.Join(neverLaugh, "、") + "\n")
	}
	if len(neverParticle) > 0 {
		b.WriteString("- 句尾語助詞幾乎不用（寫進「不要這樣」）：" + strings.Join(neverParticle, "、") + "\n")
	}
	if len(usedLaugh) > 0 {
		b.WriteString("- 實際會用的笑法（不寫比例、不要每句都用）：" + strings.Join(usedLaugh, "、") + "\n")
	}
	if len(usedParticle) > 0 {
		b.WriteString("- 實際會用的句尾語助詞（不寫比例、不要每句都用）：" + strings.Join(usedParticle, "") + "\n")
	}
	emojis := slices.DeleteFunc(slices.Clone(p.Emoji), func(e string) bool { return goneWords[e] })
	if len(emojis) > 0 && (!hasEmojiStat || emojiOK) {
		b.WriteString("- 實際會用的 emoji（由多到少，不寫比例、不要每句都用）：" + strings.Join(emojis, " ") + "\n")
	}
	if omitted > 0 {
		b.WriteString("- 中間比例和樣本太少無法判定的項目已省略（不要猜比例，也不要寫平均字數或一次幾則）。\n")
	}
	return b.String()
}

// relDiff 比較兩份 Profile 的兩端差異，只列出一邊落在幾乎不用／幾乎總是、而另一邊不是的項目，附實際次數。
// than 沒有 Ends 時，直接列出 p 自己的標點／格式／笑法／emoji 兩端。
func relDiff(p, than tone.Profile, usual string, limit int) []string {
	if len(p.Ends) == 0 {
		return nil
	}
	if len(than.Ends) == 0 {
		var out []string
		for _, h := range p.Ends {
			if tone.HabitGroup(h.ID) == tone.HabitParticle {
				continue
			}
			switch h.End {
			case tone.EndNever:
				out = append(out, "幾乎不用"+habitCount(h))
			case tone.EndAlways:
				out = append(out, "幾乎總是"+habitCount(h))
			}
			if len(out) >= limit {
				break
			}
		}
		return out
	}

	type diff struct {
		rank int
		gap  float64
		text string
	}
	var diffs []diff
	for _, h := range p.Ends {
		if h.End == tone.EndUnknown {
			continue
		}
		base, ok := than.EndOf(h.ID)
		if !ok || base.End == tone.EndUnknown || h.End == base.End {
			continue
		}
		// 一邊 never、一邊 always 排最前
		rank := 2
		if (h.End == tone.EndNever && base.End == tone.EndAlways) || (h.End == tone.EndAlways && base.End == tone.EndNever) {
			rank = 0
		} else if h.End == tone.EndNever || h.End == tone.EndAlways {
			rank = 1
		}
		name := h.Name
		if tone.HabitGroup(h.ID) == tone.HabitParticle {
			name = "句尾" + particleName(h)
		}
		var label string
		switch {
		case h.End == tone.EndNever:
			label = "幾乎不用" + name
		case h.End == tone.EndAlways:
			label = "幾乎總是" + name
		case base.End == tone.EndNever:
			label = "會用" + name
		default:
			label = "不是每次都" + name
		}
		gap := h.Rate - base.Rate
		if gap < 0 {
			gap = -gap
		}
		text := fmt.Sprintf("%s（%d／%d 則，%s %d／%d 則）", label, h.Hits, h.Total, usual, base.Hits, base.Total)
		diffs = append(diffs, diff{rank, gap, text})
	}
	slices.SortStableFunc(diffs, func(a, b diff) int {
		return cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(b.gap, a.gap))
	})
	var out []string
	for _, d := range diffs[:min(limit, len(diffs))] {
		out = append(out, d.text)
	}
	return out
}
