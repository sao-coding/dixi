package voice

import (
	"strings"

	"dixi/internal/tone"
)

// styleLines 把寫作基準裡明確的兩端和實際常用的接話詞寫成給 AI 看的幾行；
// 不寫平均字數、短句百分比和中間標點比例。
func styleLines(st *tone.Style, id string) string {
	if !st.Known() {
		return ""
	}
	var b strings.Builder
	if st.Rhythmic() && st.CV >= tone.UnevenCV {
		b.WriteString("- 講長一點的事時，句子長短差很多，很長的一句後面會接很短的（聊天會斷得比較碎，寫文章可以長一點，但長短的落差要留著）\n")
	}
	var no []string
	for _, x := range []struct{ mark, name string }{{"—", "破折號"}, {"；", "分號"}, {"：", "冒號"}, {"、", "頓號"}} {
		if st.Marks[x.mark] < tone.StyleMarkNeverPer1000 {
			no = append(no, x.name)
		}
	}
	if len(no) > 0 {
		b.WriteString("- 幾乎不打" + strings.Join(no, "、") + "\n")
	}
	if len(st.Links) > 0 {
		var ws []string
		for _, x := range st.Links {
			ws = append(ws, x.Word)
		}
		b.WriteString("- 講一件事時實際常用的接話詞（不寫比例、不要每段硬塞）：" + strings.Join(ws, "、") + "\n")
	}
	if ws := st.Mine(id); len(ws) > 0 {
		b.WriteString("- 他自己本來就會這樣講，可以用，不要每段都用：" + strings.Join(ws, "、") + "\n")
	}
	if ws := st.Never(id); len(ws) > 0 {
		b.WriteString("- 他不會這樣寫：" + strings.Join(ws, "；") + "\n")
	}
	return b.String()
}
