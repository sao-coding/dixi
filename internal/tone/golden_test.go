package tone_test

// 基準測試：把虛構資料跑出來的完整結果跟 testdata/golden 比。搬程式、整理詞表時，結果一個字都不能變。
// 故意要改結果時才用 TONE_GOLDEN=1 重寫。
//
// 為了每次都一樣，固定了這兩樣：時區（UTC+8）、Options.Now。沒有排除任何欄位；
// json:"-" 的 Result.Dots、Smell.From／To 另外放進去。

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

var goldenNow = time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

func fixZone(t *testing.T) {
	old := time.Local
	time.Local = time.FixedZone("golden", 8*3600)
	t.Cleanup(func() { time.Local = old })
}

// golden 比對或重寫一份基準。存成壓縮的完整 JSON，不同時講得出是哪一欄。
func golden(t *testing.T, name string, v any) {
	t.Helper()
	got, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join("testdata", "golden", name+".json.gz")
	if os.Getenv("TONE_GOLDEN") == "1" {
		var b bytes.Buffer
		w, _ := gzip.NewWriterLevel(&b, gzip.BestCompression)
		w.Write(got)
		w.Close()
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	want, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(got, want) {
		return
	}
	var a, b any
	json.Unmarshal(want, &a)
	json.Unmarshal(got, &b)
	var diffs []string
	diff("$", a, b, &diffs)
	t.Errorf("%s 跟基準不一樣（%d 處，列前 20 處）：\n%s", name, len(diffs), strings.Join(diffs[:min(len(diffs), 20)], "\n"))
}

func diff(path string, a, b any, out *[]string) {
	if len(*out) >= 200 {
		return
	}
	switch x := a.(type) {
	case map[string]any:
		if y, ok := b.(map[string]any); ok {
			keys := map[string]bool{}
			for k := range x {
				keys[k] = true
			}
			for k := range y {
				keys[k] = true
			}
			var ks []string
			for k := range keys {
				ks = append(ks, k)
			}
			slices.Sort(ks)
			for _, k := range ks {
				diff(path+"."+k, x[k], y[k], out)
			}
			return
		}
	case []any:
		if y, ok := b.([]any); ok {
			if len(x) != len(y) {
				*out = append(*out, fmt.Sprintf("%s：長度 %d → %d", path, len(x), len(y)))
			}
			for i := range min(len(x), len(y)) {
				diff(fmt.Sprintf("%s[%d]", path, i), x[i], y[i], out)
			}
			return
		}
	}
	if !reflect.DeepEqual(a, b) {
		*out = append(*out, fmt.Sprintf("%s：%v → %v", path, a, b))
	}
}

type smellAt struct {
	tone.Smell
	From, To int
}

func sniffAll(text string, k tone.Look) (out []smellAt) {
	for _, s := range tone.Sniff(text, k) {
		out = append(out, smellAt{s, s.From, s.To})
	}
	return out
}

// writeWords 產生一份把各種習慣、AI 味詞句都打過的匯出，橫跨好幾年，前後習慣不一樣。
func writeWords(dir string) error {
	const me = "測試本人"
	enc := func(s string) string {
		var b strings.Builder
		for _, c := range []byte(s) {
			b.WriteRune(rune(c))
		}
		return b.String()
	}
	always := []string{
		"老實說我覺得還好啦", "說實話真的有夠煩欸", "不是我不想去，是真的沒空喔", "重點是：沒錢吧", "值得一提的是這家很讚耶",
		"此外還要帶傘吧", "然後就是要提升使用體驗齁", "我們來提高一下協助的效率嗎", "幫助一下、支援一下、重要的事呢", "這個視頻的軟件很給力啊",
		"阿不就好棒棒", "呀這樣喔", "捏我不知道", "餒你說呢", "嘛也是", "囉唆什麼啦", "算了咧", "好哩", "對了", "我的",
		"誒你在幹嘛", "哦是喔", "噢原來", "ㄏㄏ好喔", "ㄅ要啦", "蛤", "蛤怎樣", "真的嗎", "你呢", "OK 可以 啊",
		"好,走吧!", "幾點?", "等等...好", "嗯…不行", "好耶～", "今天 好累", "go go 衝", "哈囉你好", "哈欠一直打", "你也是哈",
	}
	before := []string{"XD 太好笑", "QQ 好慘", "T_T 不要", "好喔 ^^", ">_< 救命", "無言 ==", "Orz 又來", "好啊 :)", "owo 可愛", "以前都這樣講喇叭啦", "超級無敵棒😂"}
	after := []string{"笑死我", "wwww 真的假的", "哈哈哈哈哈", "哈哈", "哈哈哈", "先這樣掰🥹", "很可以喔🥹", "狀況外欸"}
	type msg map[string]any
	for k, name := range []string{"王大明", "林小華", "陳美麗", "張三豐", "李四光"} {
		var ms []msg
		for i := range 400 {
			t := time.Date(2022, 1, 1, 20, k*7, 0, 0, time.Local).AddDate(0, 0, i*4+k).UnixMilli()
			say := func(who, text string) {
				t += 20e3
				ms = append(ms, msg{"sender_name": enc(who), "timestamp_ms": t, "content": enc(text)})
			}
			// 2024 以前和 2025 年 6 月以後各有一套寫法，才看得出新養成的和不用了的
			at := time.UnixMilli(t)
			recent, early := at.After(time.Date(2025, 6, 1, 0, 0, 0, 0, time.Local)), at.Year() < 2024
			say(name, "欸你覺得咖啡店那件事怎麼樣？")
			say(me, []string{"哪件事", "怎樣", "蛤哪個", "你說呢"}[(i+k)%4]) // 要有兩輪上文才能當範例
			say(name, "我想聽聽看"+[]string{"你的想法", "你怎麼說", "你要不要來"}[i%3])
			say(me, always[(i*7+k)%len(always)])
			say(me, always[(i*3+k*5+1)%len(always)])
			if recent {
				say(me, after[(i+k)%len(after)])
			} else if early {
				say(me, before[(i+k)%len(before)])
			}
			if i%9 == 0 {
				say(me, "我跟你說因為昨天那件事其實很簡單，所以我本來想說算了")
				say(me, "結果後來老闆突然跑來說一定要重做，真的超煩超扯")
				say(me, "然後我就推薦他去試試看別家，不過他好像覺得還好")
				say(me, "反正如果下次還這樣我就真的不管了啦")
			}
		}
		d := filepath.Join(dir, "instagram-words", "your_instagram_activity", "messages", "inbox", fmt.Sprintf("w%d", k))
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
		slices.Reverse(ms)
		b, err := json.Marshal(msg{"title": enc(name), "participants": []msg{{"name": enc(name)}, {"name": enc(me)}}, "messages": ms})
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(d, "message_1.json"), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func TestGoldenAnalyze(t *testing.T) {
	fixZone(t)
	discord := map[string]string{"discord": tonetest.DiscordMe}
	for _, c := range []struct {
		name  string
		write []func(string) error
		me    map[string]string
	}{
		{"fixture", []func(string) error{tonetest.WriteFixture, tonetest.WriteDiscord}, discord},
		{"years", []func(string) error{tonetest.WriteYears}, nil},
		{"teller", []func(string) error{tonetest.WriteTeller}, nil},
		{"groups", []func(string) error{tonetest.WriteGroups}, discord},
		{"persona", []func(string) error{tonetest.WritePersona}, nil},
		{"words", []func(string) error{writeWords}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, w := range c.write {
				if err := w(dir); err != nil {
					t.Fatal(err)
				}
			}
			lib, err := chat.Load([]string{dir}, c.me, nil)
			if err != nil {
				t.Fatal(err)
			}
			r, err := tone.Analyze(lib, tone.Options{Now: goldenNow})
			if err != nil {
				t.Fatal(err)
			}
			// 假的 AI 回覆：本人的話加上 AI 愛用的腔調
			var mine, ai [][]string
			ans := map[string][]string{}
			for i, q := range r.Questions {
				a := []string{[]string{"聽起來辛苦了，沒問題喔！", "好的，當然可以呢～", "其實我也覺得, 加油啦😊", "哇原來如此? 真的很棒欸", "嗯嗯…建議你好好休息。"}[i%5], strings.Join(q.Reply, "，")}
				mine, ai, ans[q.ID] = append(mine, q.Reply), append(ai, a), a
			}
			words := tone.Words{Avoid: []string{"沒問題", "當然", "辛苦了"}}
			for _, p := range r.Profile.Phrases {
				words.Phrases = append(words.Phrases, p.Word)
			}
			for _, p := range r.Profile.Openers {
				words.Openers = append(words.Openers, p.Word)
			}
			golden(t, c.name, map[string]any{
				"result":  r,
				"dots":    r.Dots,
				"facts":   r.Profile.Facts(),
				"mine":    r.Writing.Style.Mine(""),
				"never":   r.Writing.Style.Never(""),
				"summary": r.Writing.Style.Summary(),
				"compare": tone.Compare(mine, ai, ""),
				"gaps":    tone.CompareWords(mine, ai, words),
				"catch":   tone.Catch(lib, r.Profile.Avoid, nil, r.Questions, ans),
				// 用聊天算出來的基準查文章
				"sniff": sniffAll(tonetest.AIPost, tone.Look{Style: &r.Writing.Style, Place: tone.PlaceOf("blog")}),
				"words": sniffAll(strings.Join(sniffCorpus, "\n\n"), tone.Look{Style: &r.Writing.Style, Place: tone.PlaceOf("medium")}),
			})
		})
	}
}

// sniffCorpus 每一條 AI 味規則至少有一段會中。虛構的。
var sniffCorpus = []string{
	// 不是 A 而是 B 的各種寫法
	"露營不是逃離生活，而是重新認識自己。這不只是一頂帳篷，更是一種態度。與其說是旅行，不如說是修行。",
	"這不是工具。是一種態度。那不是結束。而是開始。",
	"我不是不想去，是真的沒空。他不是懶，是累了。",
	"不是錢的問題，也不是時間的問題，是心態。",
	// 開頭、結尾
	"在這個步調飛快的時代，露營早已成為許多人的選擇。",
	"隨著科技的快速發展，大家的生活都變了。",
	"作為一個上班族，週末特別珍貴。",
	"先說結論：很值得。",
	"你是否也曾想過去山上過一晚？",
	"帳篷搭好了。\n天也黑了。\n飯煮好了。\n也許這就是生活最真實的模樣。",
	"東西收完了。\n車開走了。\n天亮了。\n讓我們一起走進山林。\n歡迎在底下留言分享你的經驗。\n#露營 #週末",
	"上山了。\n下雨了。\n回家了。\n睡著了。\n你覺得呢？",
	"以下是為你整理的版本。\n\n當然！沒問題，如果你需要的話我可以再改。",
	"關於週末露營這件事，想講很久了。",
	// 句型
	"重點是：帳篷搭到一半就下雨了。答案很簡單：多練習。",
	"這是一款讓每個第一次上山露營的人都能安心使用的裝備。",
	"要帶帳篷、睡袋、爐子、頭燈、雨衣。先訂位；再買菜；最後出發。",
	// 用詞
	"這套方案賦能團隊、形成閉環，全方位提升體驗。值得一提的是，它至關重要。總而言之，不可或缺。",
	"老實說很累。說白了就是懶。懂的都懂，先別急。",
	"這個視頻的軟件很靠譜，短視頻和筆記本電腦的性價比都高。信息在服务器上。",
	"这个说明书我看了很久。",
	// 標點
	"好累,明天再說. 他說\"不要\"!真的嗎?就這樣;然後呢:“算了”。",
	"帳篷——就是那頂——倒了——我也倒了。",
	// 版面
	"## 準備\n內容。\n## 出發\n內容。\n## 抵達\n內容。\n## 回家\n內容。\n## 心得\n內容。",
	"- ⛺ 帳篷搭了很久\n- 🔥 火點不起來\n- 🌧 睡袋濕掉\n- 🍞 只剩吐司",
	"**重點一** 很累。**重點二** 很濕。**重點三** 很餓。**重點四** 很冷。",
	// 節奏
	"我今天早上去買菜。他昨天晚上去跑步。我們下午一起喝茶。大家週末都去爬山。老闆中午請吃便當。同事傍晚回家睡覺。弟弟假日都在打球。妹妹平常喜歡畫畫。",
	// 接話
	"第一天下雨了。\n此外，帳篷也破了。\n然而，火點不起來。\n因此，只能吃吐司。\n總之就回家了。\n最後，大家都感冒。",
	// 換詞
	"我們提升了速度，也提高了品質，還增強了信心。使用工具、運用資源、利用時間。這很重要，是關鍵，也是核心。",
	// 程式碼、網址、引號裡的不算
	"他說「說白了就是懶」。\n```\n軟件--默認\n```\n`軟件` https://example.com/软件,a ［某人］",
}

func TestGoldenSniff(t *testing.T) {
	fixZone(t)
	own := &tone.Style{Msgs: 1000, Sents: 100, CV: 0.8, Half: 80, Marks: map[string]float64{"—": 2, "、": 8}, Own: map[string]int{"contrast": 9, "老實說": 9, "然後": 9, "提升": 9, "提高": 9, "增強": 9, "cta": 9, "此外": 9}}
	flat := &tone.Style{Msgs: 1000, Sents: 10, Marks: map[string]float64{"—": 0.5}}
	got := map[string]any{}
	seen := map[string]bool{}
	whole := strings.Join(sniffCorpus, "\n\n")
	for i, text := range append(slices.Clone(sniffCorpus), whole, tonetest.AIPost, tonetest.HumanPost) {
		for _, k := range []struct {
			name string
			look tone.Look
		}{
			{"none", tone.Look{Place: tone.PlaceOf("blog")}},
			{"social", tone.Look{Place: tone.PlaceOf("threads"), Given: "週末露營，帳篷搭到一半下雨，很累"}},
			{"own", tone.Look{Place: tone.PlaceOf("readme"), Style: own}},
			{"flat", tone.Look{Place: tone.PlaceOf("medium"), Style: flat}},
		} {
			xs := sniffAll(text, k.look)
			for _, x := range xs {
				seen[x.Rule] = true
			}
			got[fmt.Sprintf("%02d-%s", i, k.name)] = xs
		}
		fixed, n := tone.FixMarks(text, nil, "")
		same, m := tone.FixMarks(text, own, "")
		got[fmt.Sprintf("%02d-fix", i)] = []any{fixed, n, same, m, tone.Size(text), tone.Smelly(tone.Sniff(text, tone.Look{Place: tone.PlaceOf("blog")}))}
	}
	for _, rule := range []string{tone.RuleContrast, tone.RuleFlat, tone.RuleHeads, tone.RuleList, tone.RuleEmoji, tone.RuleBold, tone.RuleDash, tone.RuleReveal, tone.RulePile,
		tone.RuleChina, tone.RuleMarks, tone.RuleOpen, tone.RuleClose, tone.RuleBuddy, tone.RuleBot, tone.RuleGlue, tone.RuleSwap, tone.RuleStack, tone.RuleHollow} {
		if !seen[rule] {
			t.Errorf("基準文章沒有涵蓋 %s", rule)
		}
	}
	got["mine"], got["never"] = own.Mine(""), own.Never("")
	golden(t, "sniff", got)
}
