package tone

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"dixi/internal/chat"
)

// 貼上來的長文不是你平常打字的樣子：做人格時不算用詞、標點、字數，也不挑進範例和考題。只看格式，不用 AI 猜。

// pasteLen 是「長」的起碼字數；平常就打很長的人，要超過自己九成五的訊息才算。
const pasteLen = 150

// templateRE 看的是別人寫好、被貼過來的字，跟你自己怎麼講話無關，所以繁簡都認。單獨的「转发」太常見，要有後文才算。
var (
	listRE     = regexp.MustCompile(`(?m)^[ \t]*(\d{1,2}[.、)）]|[-•‧●▪◆\*][ \t]|[①-⑳])`)
	markRE     = regexp.MustCompile(`\*\*[^*\n]+\*\*|(?m)^#{2,6}[ \t]`)
	templateRE = regexp.MustCompile(`以下(是|為|內容)|分享給(你|妳|大家|您)|轉(傳|貼|發)給|轉(自|貼自)|(資料|消息|文章)來源|原文(網址|連結)|詳情(請)?(見|看|點)|報名(連結|方式|表單)|活動(時間|地點|日期)|【[^】\n]{2,24}】|` +
		`以下(是|为|内容)|分享给(你|妳|大家|您)|转(发给|发自|发[:：]|自|载)|(资料|消息|文章)来源|原文(网址|链接)|详情(请)?(见|看|点)|报名(链接|方式|表单)|活动(时间|地点|日期)|阅读原文|閱讀原文|点击(下方|蓝字)|點擊(下方|藍字)`)
	URLRE   = regexp.MustCompile(`https?://\S+`)
	blankRE = regexp.MustCompile(`\n[ \t]*\n`)
)

// shaped 是長文看起來像排版過、或從別的地方複製來的。
func shaped(s string) bool {
	if len(listRE.FindAllString(s, 2)) >= 2 || markRE.MatchString(s) || templateRE.MatchString(s) {
		return true
	}
	paras, lines := 0, 0
	for _, p := range blankRE.Split(s, -1) {
		if strings.TrimSpace(p) != "" {
			paras++
		}
	}
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			lines++
		}
	}
	// 網址加上一大段說明
	return paras >= 3 || lines >= 6 || URLRE.MatchString(s) && chat.RuneLen(URLRE.ReplaceAllString(s, "")) > pasteLen
}

// pasted 看一則訊息是不是貼上的。over 是「超過幾個字才算長」。
func pasted(m *chat.Msg, over int) bool {
	return m.Fwd || chat.RuneLen(m.Text) > over && shaped(m.Text)
}

// forwarded 是匯出檔寫明這一則是轉傳的。
func forwarded(m *chat.Msg) bool {
	return m.Fwd || m.More != nil && (strings.Contains(m.More.JSON, `"forwarded_from"`) || strings.Contains(m.More.JSON, `"type":"forward"`))
}

// pasteOver 是你個人的門檻：九成五位數和 pasteLen 取大的。
func pasteOver(convs []*chat.Conv) int {
	var lens []int
	for _, c := range convs {
		for i := range c.Msgs {
			if m := &c.Msgs[i]; m.Me && m.Kind == chat.Text {
				lens = append(lens, chat.RuneLen(m.Text))
			}
		}
	}
	slices.Sort(lens)
	if len(lens) == 0 {
		return pasteLen
	}
	return max(pasteLen, lens[len(lens)*95/100])
}

// pasteKey 認一則訊息，使用者說「這是我自己打的」時記這個。
func pasteKey(c *chat.Conv, m *chat.Msg) string {
	return chat.Hash("paste|" + c.ID + "|" + strconv.FormatInt(m.T, 10) + "|" + m.Text)
}

// PastedMsg 是一則被當成貼上的訊息，只在本機顯示。
type PastedMsg struct {
	Key, With, Text string
	T               int64
	Fwd             bool // 匯出檔寫明是轉傳的
	Typed           bool // 使用者說是自己打的，已經放回去了
}
