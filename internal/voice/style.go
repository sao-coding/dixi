package voice

import (
	"fmt"
	"strings"

	"dixi/internal/tone"
)

// styleLines 把基準寫成給 AI 看的幾行。
func styleLines(st *tone.Style, id string) string {
	if !st.Known() {
		return ""
	}
	var b strings.Builder
	if st.Rhythmic() {
		how := "長短差不多"
		if st.CV >= tone.UnevenCV {
			how = "長短差很多，很長的一句後面會接很短的"
		}
		fmt.Fprintf(&b, "- 講長一點的事時，句子%s：平均 %s 個字，%s%% 是六個字以內的短句（聊天會斷得比較碎，寫文章可以長一點，但長短的落差要留著）\n", how, tone.Num(st.Mean), tone.Num(st.Short))
	}
	var no, yes []string
	for _, x := range []struct{ mark, name string }{{"—", "破折號"}, {"；", "分號"}, {"：", "冒號"}, {"、", "頓號"}} {
		if st.Marks[x.mark] < 0.3 {
			no = append(no, x.name)
		} else {
			yes = append(yes, fmt.Sprintf("%s %s", x.name, tone.Num(st.Marks[x.mark])))
		}
	}
	if len(no) > 0 {
		b.WriteString("- 幾乎不打" + strings.Join(no, "、") + "\n")
	}
	if len(yes) > 0 {
		b.WriteString("- 每 1000 字用幾個：" + strings.Join(yes, "、") + "\n")
	}
	if len(st.Links) > 0 {
		var ws []string
		for _, x := range st.Links {
			ws = append(ws, fmt.Sprintf("%s %s%%", x.Word, tone.Num(x.Me)))
		}
		b.WriteString("- 講一件事時常用來接話的詞（幾成的段落有）：" + strings.Join(ws, "、") + "\n")
	}
	if ws := st.Mine(id); len(ws) > 0 {
		b.WriteString("- 他自己本來就會這樣講，可以用，不要每段都用：" + strings.Join(ws, "、") + "\n")
	}
	if ws := st.Never(id); len(ws) > 0 {
		b.WriteString("- 他不會這樣寫：" + strings.Join(ws, "；") + "\n")
	}
	return b.String()
}
