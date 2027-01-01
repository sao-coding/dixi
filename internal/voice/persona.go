package voice

import (
	"fmt"
	"strings"

	"dixi/internal/tone"
)

// personaText 是 SkillPrompt 裡「依平台調整」和外語那一段。只列兩端差異，不寫中間比例或平均字數。
func personaText(in Brief) string {
	var b strings.Builder
	var rows []string
	for _, id := range tone.AppOrder() {
		p, ok := in.Rel[tone.AppPrefix+id.App]
		if !ok {
			continue
		}
		if ds := relDiff(p, in.Profile, "整體", 4); len(ds) > 0 {
			rows = append(rows, fmt.Sprintf("- 在 %s（%d 則）：%s\n", id.Name, p.Mine, strings.Join(ds, "；")))
		}
	}
	if len(rows) > 0 {
		b.WriteString("\n# 依平台調整（只列兩端和整體不一樣的，在檔案裡寫一小節「依平台調整」）\n" + strings.Join(rows, ""))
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
		fmt.Fprintf(&b, "\n# 外語\n- 我跟 %d 個對象主要用%s聊（共 %d 則，%s）。上面的統計和範例都沒有算這些。只有對方先用%s時，我才用%s。\n",
			p.People, tone.ScriptName[s], p.Mine, size, tone.ScriptName[s], tone.ScriptName[s])
	}
	return b.String()
}
