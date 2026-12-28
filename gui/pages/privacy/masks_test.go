package privacy

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/gui/app"
	"dixi/gui/guitest"
	"dixi/internal/chat"
	"dixi/internal/core"
	"dixi/internal/tone"
	"dixi/internal/voice"
)

// 遮字只換掉送出去的內容：畫面是原文，送給 AI 的、匯出的照樣遮。
func TestMaskOnlyOutgoing(t *testing.T) {
	r, _, log := guitest.Ready(t)
	r.App.Setting(func(s *core.Settings) { s.NoCheck = true })
	r.App.Edit(func(s *app.Saved) {
		s.Masks = []chat.Mask{{Word: "爬山", Label: "［某人］"}, {Word: "火鍋", Label: "［某人］"}, {Word: "天氣", Label: "［某人］"}}
		s.Fixes = []voice.Fix{{They: "要不要去爬山", Mine: "看天氣"}}
	})
	r.Click("AI 版的我")
	r.Click("做出 AI 版的我")
	r.Click("送出並開始")
	r.Wait("題目出好", func() bool {
		return r.Win.HasText("先傳一句試試") && !r.App.QuizBusy.Peek() && !r.App.Tune.Peek()
	})
	if err := r.Win.Focus("傳訊息給它"); err != nil {
		t.Fatal(err)
	}
	r.Win.Type("火鍋跟爬山選哪個")
	r.Click("傳送")
	r.Wait("回覆", func() bool { return !r.App.Replying.Peek() && r.Win.HasText("我不會這樣回") })
	st := r.App.State.Peek()
	sent, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"爬山", "火鍋", "天氣"} {
		if strings.Contains(string(sent), w) || strings.Contains(st.Prompt(), w) {
			t.Errorf("「%s」送出去了", w)
		}
	}
	if !strings.Contains(string(sent), "［某人］跟［某人］選哪個") {
		t.Error("聊天的內容沒有遮到")
	}
	r.See("火鍋跟爬山選哪個") // 畫面上是自己打的原文

	// 匯出的也遮
	r.App.Edit(func(s *app.Saved) { s.Skill += "\n約爬山就說好\n" })
	out := t.TempDir()
	if err := core.ExportSkill(r.App.State.Peek(), out); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"SKILL.md", "system-prompt.md"} {
		b, _ := os.ReadFile(filepath.Join(out, f))
		if strings.Contains(string(b), "爬山") || !strings.Contains(string(b), "［某人］") {
			t.Error("匯出的沒有遮：" + f)
		}
	}

	// 猜題：上文、兩個選項都是原文，AI 自己寫的代號照樣顯示
	st = r.App.State.Peek()
	q := st.Quiz()[0]
	for i := range st.Result.Questions {
		if p := &st.Result.Questions[i]; p.ID == q.ID {
			p.Reply = []string{"爬山可以啊"}
			p.Context = []tone.Turn{{Msgs: []string{"火鍋吃完要不要爬山"}}}
		}
	}
	st.Answers[q.ID] = []string{"［某人］好啊"}
	r.Click("猜猜哪句是我")
	r.See("火鍋吃完要不要爬山", "爬山可以啊", "［某人］好啊")
	r.Shot("mask-quiz")
	for _, x := range r.Win.Texts() {
		if x == "［某人］可以啊" {
			t.Error("猜題頁還是遮過的")
		}
	}

	// 對話頁：AI 會看到的地方是原文加淡底
	p := app.PeopleOf(r.App.State.Peek())
	i := slices.IndexFunc(p, func(p app.Person) bool {
		return slices.ContainsFunc(p.Pairs, func(x tone.Pair) bool {
			return slices.ContainsFunc(x.Full, func(l chat.Line) bool { return l.Hit && strings.Contains(l.Text, "火鍋") })
		})
	})
	if i >= 0 {
		r.App.Open(p[i].ID)
		r.Win.Advance(time.Second)
		if !strings.Contains(strings.Join(r.Win.Texts(), "\n"), "火鍋") {
			t.Errorf("完整對話看不到原文：%q", r.Win.Texts())
		}
		r.Shot("mask-talk")
	}
	r.Click("加一段對話")
	r.Wait("找完", func() bool { return !r.Win.HasText("正在找") })
	r.Win.Advance(time.Second)
	r.Shot("mask-add")
}

func TestMaskPreview(t *testing.T) {
	r, _, _ := guitest.Ready(t)
	say := func(x ...string) tone.Turn { return tone.Turn{Msgs: x} }
	st := r.App.State.Peek()
	st.Result.Examples = []tone.Pair{{ID: "a", PartnerID: "p", Partner: "王大明", T: 1000, Source: "instagram",
		Context: []tone.Turn{say("阿土哥今天有來嗎", "阿土哥阿土哥", "我們下次找阿土哥一起去看那個很久以前就說要看的展覽好不好")}, Reply: []string{"阿土哥說他沒空"},
		Full: []chat.Line{{T: 1000, Text: "阿土哥今天有來嗎", Hit: true}, {T: 2000, Text: "阿土哥說他沒空", Me: true, Hit: true}}}}
	st.Result.Questions = nil
	var dots []tone.Dot
	for i := range 600 { // 三十個對象，「週末」到處都有，「阿土哥」只跟一個人講
		d := tone.Dot{T: int64(i), Who: i % 30, Text: "在忙"}
		if i%5 == 0 {
			d.Text = fmt.Sprintf("週末第 %d 次約", i)
		}
		if i%30 == 7 {
			d.Text = "阿土哥來了"
		}
		dots = append(dots, d)
	}
	r.App.Dots.Set(dots)

	h := hitsOf(r.App, "阿土哥")
	if h.sent != 5 || h.msgs != 20 || h.common {
		t.Errorf("阿土哥：%+v", h)
	}
	if len(h.examples) != 3 || h.examples[0] != "阿土哥阿土哥" || h.examples[1] != "阿土哥說他沒空" || h.examples[2] != "阿土哥今天有來嗎" {
		t.Errorf("例句：%q", h.examples)
	}
	if h := hitsOf(r.App, "週末"); h.sent != 0 || h.msgs != 120 || !h.common || len(h.examples) != 3 {
		t.Errorf("週末：%+v", h)
	}
	if got := around("一二三四五六七八九十阿土哥一二三四五六七八九十", "阿土哥"); got != "…三四五六七八九十阿土哥一二三四五六七八…" {
		t.Error("截短：" + got)
	}

	r.App.Open("p")
	r.Win.Advance(time.Second)
	typeIn := func(w string) {
		if err := r.Win.Focus("例如綽號、公司"); err != nil {
			t.Fatal(err)
		}
		r.Win.Type(w)
		r.Win.Advance(time.Second)
	}
	words := func() (out []string) { return maskWords(r.App.State.Peek().Masks) }
	typeIn("阿土哥")
	r.See("送給 AI 的內容裡會遮掉 5 處，例如：")
	r.Shot("mask-preview")
	r.Click("遮掉")
	if !slices.Equal(words(), []string{"阿土哥"}) {
		t.Fatalf("一般的字按一次就加：%q", words())
	}
	r.Shot("mask-marked")
	r.See("阿土哥今天有來嗎")

	typeIn("週末")
	r.See("這次要送的內容裡沒有。你打過的訊息有 120 則用到，以後送出去一樣會遮，例如：")
	if r.Win.HasText("確定是名字嗎") || r.Win.HasText("這個字很常出現在普通的話裡，確定是名字嗎？") {
		t.Error("還沒按就跳提醒")
	}
	r.Click("遮掉")
	r.See("這個字很常出現在普通的話裡，確定是名字嗎？")
	if len(words()) != 1 {
		t.Fatalf("常見的字按一次就加了：%q", words())
	}
	r.Shot("mask-common")
	r.Click("確定是名字，遮掉")
	if !slices.Equal(words(), []string{"阿土哥", "週末"}) {
		t.Fatalf("按第二次沒有加：%q", words())
	}
}
