package voice

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"dixi/internal/tone"
)

const minBand = 50 // 一檔少於這麼多則，看不準

// lengthLines 只寫差很多的，最多五條。
func lengthLines(rs []tone.LenRate) []string {
	type row struct {
		gap  float64
		text string
	}
	var rows []row
	for _, r := range rs {
		lo, hi := 101.0, -1.0
		var parts []string
		for b := range r.Rate {
			if r.N[b] >= minBand {
				lo, hi = min(lo, r.Rate[b]), max(hi, r.Rate[b])
				parts = append(parts, fmt.Sprintf("%s %s", tone.LenBands[b], tone.Num(r.Rate[b])))
			}
		}
		if len(parts) > 1 && hi-lo >= 12 && hi >= 2*lo+3 {
			rows = append(rows, row{hi - lo, strings.TrimSpace(r.Name) + "：" + strings.Join(parts, "，")})
		}
	}
	slices.SortStableFunc(rows, func(a, b row) int { return cmp.Compare(b.gap, a.gap) })
	var out []string
	for _, r := range rows[:min(5, len(rows))] {
		out = append(out, r.text)
	}
	return out
}
