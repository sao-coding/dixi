package tone

import (
	"math"
	"strings"

	"dixi/internal/lang"
)

// Certainty 是這項習慣的統計靠不靠得住。
//   - estimable：樣本夠多、信賴區間寬度合理，可以安心判斷落在哪裡。
//   - rare：樣本夠多，但出現比例極低（上界仍在 EndNeverMax 以下），只判定為「幾乎不用」，不要拿精確比例當規則。
//   - undetermined：次數太少、信賴區間太寬，或區間跨過判斷邊界，不判定，避免把雜訊當習慣。
type Certainty string

const (
	CertEstimable    Certainty = "estimable"
	CertRare         Certainty = "rare"
	CertUndetermined Certainty = "undetermined"
)

// End 是這項習慣落在哪一端。
//   - never：幾乎不用（Wilson 95% 信賴區間上界 <= EndNeverMax）。
//   - always：幾乎總是（Wilson 95% 信賴區間下界 >= EndAlwaysMin）。
//   - middle：落在中間（不寫進風格提示，因為寫進去 AI 會做過頭）。
//   - unknown：不判定（樣本太少或區間跨過邊界，不寫進風格提示）。
type End string

const (
	EndNever   End = "never"
	EndAlways  End = "always"
	EndMiddle  End = "middle"
	EndUnknown End = "unknown"
)

const (
	// WilsonZ 是 95% 信賴區間的 z 值。
	// 取 95% 是在「避免把雜訊當習慣」和「一般聊天量判得出兩端」之間取平衡；
	// 99% 會讓只有幾百則的人連明顯兩端都變成不判定。
	WilsonZ = 1.959963984540054

	// EndMinN 是至少看過幾則訊息才開始判定。
	// 跟 tone.Enough（200 則）對齊：少於 200 則時就算 0 次，Wilson 95% 上界也接近 2% 以上，
	// 很容易把剛好沒出現當成「幾乎不用」。
	EndMinN = Enough

	// EndNeverMax 是「幾乎不用」的 Wilson 95% 信賴區間上界門檻（2%）。
	// 在 n=200、hits=0 時上界約 1.88% <= 2%，剛好判得出幾乎不用；
	// 在 n=1000、hits=10（1%）時上界約 1.83% <= 2%；
	// 而 3% 以上（例如每 30 則就用一次的語助詞）不會被誤判成幾乎不用。
	EndNeverMax = 0.02

	// EndAlwaysMin 是「幾乎總是」的 Wilson 95% 信賴區間下界門檻（90%）。
	// 下界 >= 90% 代表幾乎每一則都這樣做；在 n=200 時至少要 190/200（95%）才會判定，
	// 避免樣本不夠穩時誤寫成「幾乎總是」。
	EndAlwaysMin = 0.90

	// EndMaxWidth 是「中間／幾乎總是」允許的 Wilson 95% 信賴區間最大寬度（15 個百分點）。
	// 寬度超過 0.15 代表誤差範圍太大，先標 undetermined 不判定。
	EndMaxWidth = 0.15

	// StyleMarkNeverPer1000 是寫作基準裡某標點（每 1000 字）算「幾乎不打」的門檻。
	// 跟原本 styleLines 一致：每 1000 字不到 0.3 個（超過 3300 字才不到 1 個）就是幾乎不打。
	StyleMarkNeverPer1000 = 0.3
)

// 習慣分類，讓 tone 與 voice 用同一套規則分標點格式、笑法、語助詞和 emoji。
const (
	HabitFormat   = "format"
	HabitLaugh    = "laugh"
	HabitParticle = "particle"
	HabitEmoji    = "emoji"
)

// HabitGroup 回傳這項習慣代號屬於哪一類。
func HabitGroup(id string) string {
	switch {
	case strings.HasPrefix(id, lang.EndPrefix):
		return HabitParticle
	case id == lang.Emoji:
		return HabitEmoji
	case id == lang.Haha || id == lang.Xiaosi || id == lang.LaughXD || id == lang.LaughWWW || id == lang.LaughHHH:
		return HabitLaugh
	default:
		return HabitFormat
	}
}

// HabitStat 是一項習慣的出現次數、Wilson 信賴區間和兩端判定。
// 會序列化進 Profile.Ends，之後可直接匯出成 data/style.json。
type HabitStat struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Hits      int       `json:"hits"`
	Total     int       `json:"total"`
	Rate      float64   `json:"rate"`      // 實際比例（百分比 0..100）
	Low       float64   `json:"low"`       // Wilson 95% 信賴區間下界（百分比 0..100）
	High      float64   `json:"high"`      // Wilson 95% 信賴區間上界（百分比 0..100）
	Certainty Certainty `json:"certainty"` // estimable / rare / undetermined
	End       End       `json:"end"`       // never / always / middle / unknown
}

func round2(f float64) float64 { return math.Round(f*100) / 100 }

// Wilson 回傳 hits/total 的 95% Wilson 信賴區間（0..1）。total <= 0 時回傳 (0, 1)。
func Wilson(hits, total int) (lo, hi float64) {
	if total <= 0 {
		return 0, 1
	}
	hits = max(0, min(hits, total))
	n := float64(total)
	p := float64(hits) / n
	z2 := WilsonZ * WilsonZ
	denom := 1 + z2/n
	center := (p + z2/(2*n)) / denom
	half := (WilsonZ * math.Sqrt(p*(1-p)/n+z2/(4*n*n))) / denom
	return max(0, center-half), min(1, center+half)
}

// Classify 依 Wilson 95% 信賴區間判定這項習慣落在哪一端，以及可信度屬於哪一種。
func Classify(hits, total int) (End, Certainty) {
	if total < EndMinN {
		return EndUnknown, CertUndetermined
	}
	lo, hi := Wilson(hits, total)
	if hi <= EndNeverMax {
		return EndNever, CertRare
	}
	if lo >= EndAlwaysMin {
		if hi-lo > EndMaxWidth {
			return EndUnknown, CertUndetermined
		}
		return EndAlways, CertEstimable
	}
	// 區間太寬，或跨過「幾乎不用」／「幾乎總是」邊界時，不硬判。
	if hi-lo > EndMaxWidth || (lo < EndNeverMax && hi > EndNeverMax) || (lo < EndAlwaysMin && hi > EndAlwaysMin) {
		return EndUnknown, CertUndetermined
	}
	return EndMiddle, CertEstimable
}

// JudgeHabit 算出單一習慣的次數、Wilson 信賴區間和兩端判定。
func JudgeHabit(id, name string, hits, total int) HabitStat {
	hits = max(0, min(hits, max(0, total)))
	lo, hi := Wilson(hits, total)
	end, cert := Classify(hits, total)
	rate := 0.0
	if total > 0 {
		rate = round1(float64(hits) / float64(total) * 100)
	}
	return HabitStat{
		ID:        id,
		Name:      strings.TrimSpace(name),
		Hits:      hits,
		Total:     total,
		Rate:      rate,
		Low:       round2(lo * 100),
		High:      round2(hi * 100),
		Certainty: cert,
		End:       end,
	}
}

// EndOf 依固定代號找出該項習慣的判定。
func (p Profile) EndOf(id string) (HabitStat, bool) {
	for _, h := range p.Ends {
		if h.ID == id {
			return h, true
		}
	}
	return HabitStat{}, false
}

// hitCounts 數每一項習慣在 ms 裡出現了幾則（未加權的實際則數）。
func hitCounts(lp *lang.Pack, ms []string) []int {
	out := make([]int, len(lp.Features))
	const part = 2000
	parts := make([][]int, (len(ms)+part-1)/part)
	parallel(len(parts), func(k int) {
		n := make([]int, len(out))
		for j := k * part; j < min(len(ms), (k+1)*part); j++ {
			end := lp.Tail(ms[j])
			for i, f := range lp.Features {
				if f.End != "" && f.End == end || f.End == "" && f.Hit(ms[j]) {
					n[i]++
				}
			}
		}
		parts[k] = n
	})
	for _, n := range parts {
		for i := range n {
			out[i] += n[i]
		}
	}
	return out
}

// buildEnds 替每一項打字習慣算出次數、信賴區間與兩端判定。
func buildEnds(lp *lang.Pack, ms []string) []HabitStat {
	total := len(ms)
	if total == 0 {
		return nil
	}
	hits := hitCounts(lp, ms)
	out := make([]HabitStat, len(lp.Features))
	for i, f := range lp.Features {
		out[i] = JudgeHabit(f.ID, f.Name, hits[i], total)
	}
	return out
}
