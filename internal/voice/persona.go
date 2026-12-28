package voice

import (
	"fmt"
	"math"
	"strings"

	"dixi/internal/tone"
)

// personaText 是 SkillPrompt 裡「依平台調整」和外語那一段。只有數字，沒有原文。
func personaText(in Brief) string {
	var b strings.Builder
	var rows []string
	for _, id := range tone.AppOrder() {
		p, ok := in.Rel[tone.AppPrefix+id.App]
		if !ok {
			continue
		}
		if d := differs(p, in.Profile); d != "" {
			rows = append(rows, fmt.Sprintf("- 在 %s（%d 則）：%s\n", id.Name, p.Mine, d))
		}
	}
	if len(rows) > 0 {
		b.WriteString("\n# 依平台調整（只列跟平常差很多的，在檔案裡寫一小節「依平台調整」）\n" + strings.Join(rows, ""))
	}
	for _, s := range []tone.Script{tone.HanScript, tone.HangulScript, tone.KanaScript, tone.LatinScript} {
		p, ok := in.Rel[tone.LangPrefix+tone.ScriptKey[s]]
		if !ok {
			continue
		}
		size := "差不多長"
		switch {
		case p.Len > in.Profile.Len*5/4:
			size = "比平常長"
		case p.Len*5/4 < in.Profile.Len:
			size = "比平常短"
		}
		fmt.Fprintf(&b, "\n# 外語\n- 我跟 %d 個對象主要用%s聊（共 %d 則，一則中位數 %d 字，%s）。上面的統計和範例都沒有算這些。只有對方先用%s時，我才用%s。\n",
			p.People, tone.ScriptName[s], p.Mine, p.Len, size, tone.ScriptName[s], tone.ScriptName[s])
	}
	return b.String()
}

// differs 只寫跟平常差很多的項目，沒有就是空的。
func differs(p, usual tone.Profile) string {
	var out []string
	if r := float64(p.Len+1) / float64(usual.Len+1); (r >= 1.4 || r <= 0.72) && max(p.Len-usual.Len, usual.Len-p.Len) >= 3 {
		out = append(out, fmt.Sprintf("一則 %d 字（整體 %d 字）", p.Len, usual.Len))
	}
	if math.Abs(p.Burst-usual.Burst) >= 20 {
		out = append(out, fmt.Sprintf("連發 %s%%（整體 %s%%）", tone.Num(p.Burst), tone.Num(usual.Burst)))
	}
	var diff tone.Profile
	for i, x := range p.Rates {
		if i < len(usual.Rates) {
			diff.Rates = append(diff.Rates, tone.Rate{ID: x.ID, Name: x.Name, Me: x.Me, Others: usual.Rates[i].Me})
		}
	}
	n := 0
	for _, x := range diff.Distinct(len(diff.Rates)) {
		if r := (x.Me + 1) / (x.Others + 1); math.Abs(x.Me-x.Others) >= 5 && (r >= 1.8 || r <= 0.55) && n < 4 {
			out = append(out, fmt.Sprintf("每 100 則的%s %s（整體 %s）", strings.TrimSpace(x.Name), tone.Num(x.Me), tone.Num(x.Others)))
			n++
		}
	}
	return strings.Join(out, "；")
}
