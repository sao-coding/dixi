package voice

import (
	"testing"

	"dixi/internal/lang"
	"dixi/internal/tone"
)

func knownStyle(period, comma, half float64) *tone.Style {
	return &tone.Style{
		Msgs:  500,
		Half:  half,
		Marks: map[string]float64{"。": period, "，": comma},
	}
}

func TestTidyChatRules(t *testing.T) {
	noEnd := knownStyle(0, 0, 0)
	withEnd := knownStyle(12, 20, 0)
	unknown := &tone.Style{Msgs: 10, Marks: map[string]float64{"。": 0, "，": 0}}
	avoid := []string{"好的", "當然", "聽起來", "其實", "沒問題", "了解", "嗯嗯", "呢", "哦", "呀", "～", "😊", "…", "！！"}

	cases := []struct {
		name   string
		in     string
		st     *tone.Style
		avoid  []string
		langID string
		want   string
	}{
		{
			name:  "切行去空行與多餘空白",
			in:    "  先吃飯  \n\n  等等再聊\r\n\r\n  好  ",
			st:    noEnd,
			avoid: nil,
			want:  "先吃飯\n等等再聊\n好",
		},
		{
			name:  "本人幾乎不打句尾句號逗號時刪除",
			in:    "我明天去。\n再跟你說，\n真的嗎？\n太好了！",
			st:    noEnd,
			avoid: nil,
			want:  "我明天去\n再跟你說\n真的嗎？\n太好了！",
		},
		{
			name:  "本人會打句號逗號時保留",
			in:    "我明天去。\n再跟你說，",
			st:    withEnd,
			avoid: nil,
			want:  "我明天去。\n再跟你說，",
		},
		{
			name:  "樣本不夠或 nil 時不亂刪句尾標點",
			in:    "我明天去。\n再跟你說，",
			st:    unknown,
			avoid: nil,
			want:  "我明天去。\n再跟你說，",
		},
		{
			name:  "nil Style 不刪句尾標點",
			in:    "好。",
			st:    nil,
			avoid: nil,
			want:  "好。",
		},
		{
			name:  "去外層成對引號但保留句子裡的引號",
			in:    "「我明天去」\n\"這樣可以\"\n“沒問題啦”\n「\"雙層\"」\n「甲」跟「乙」\n他回我「好啊」\n'don't'",
			st:    noEnd,
			avoid: nil,
			want:  "我明天去\n這樣可以\n沒問題啦\n雙層\n「甲」跟「乙」\n他回我「好啊」\n'don't'",
		},
		{
			name:  "去 AI 腔開頭詞、句尾語助詞與符號",
			in:    "「好的，聽起來不錯呢～😊」\n其實我覺得還好哦…\n對呀！！",
			st:    noEnd,
			avoid: avoid,
			want:  "不錯\n我覺得還好\n對！",
		},
		{
			name:  "不破壞實詞與問句語助詞",
			in:    "了解情況再說\n你明天去嗎？\n你呢？\n沒問題！",
			st:    noEnd,
			avoid: append(avoid, "嗎"),
			want:  "了解情況再說\n你明天去嗎？\n你呢？\n沒問題！",
		},
		{
			name:  "未列入 avoid 的詞與符號不動",
			in:    "聽起來不錯呢～😊",
			st:    noEnd,
			avoid: []string{"～"},
			want:  "聽起來不錯呢😊",
		},
		{
			name:  "整行被清光時若還有其他行就略過，全部清光則保留原句",
			in:    "😊\n明天見",
			st:    noEnd,
			avoid: avoid,
			want:  "明天見",
		},
		{
			name:  "全部都是避開詞時不回傳空字串",
			in:    "嗯嗯",
			st:    noEnd,
			avoid: avoid,
			want:  "嗯嗯",
		},
		{
			name:  "數字、網址、英文、程式碼、代號完全不動",
			in:    "我 10:30 到，費用 3.14 元，參考 https://example.com/a?x=1&y=2 跟 GitHub v1.2，找 ［某人］，大概 ~10 分鐘，指令 `好的，呢～`。",
			st:    noEnd,
			avoid: avoid,
			want:  "我 10:30 到，費用 3.14 元，參考 https://example.com/a?x=1&y=2 跟 GitHub v1.2，找 ［某人］，大概 ~10 分鐘，指令 `好的，呢～`",
		},
		{
			name:   "簡體中文收尾",
			in:     "\"当然，听起来不错呢～\"\n我明天 3 点到。",
			st:     noEnd,
			avoid:  []string{"当然", "听起来", "呢", "～"},
			langID: lang.ZhHans,
			want:   "不错\n我明天 3 点到",
		},
		{
			name:  "整篇用引號包住多行時先去掉外層",
			in:    "「第一句。\n第二句。」",
			st:    noEnd,
			avoid: nil,
			want:  "第一句\n第二句",
		},
		{
			name:  "全形波浪號在數字範圍裡保留，非數字旁或句尾才刪",
			in:    "明天3～5點有空\n大概 10 ～ 20 分鐘～\n下午 2:00～3:30，好～\n好～我明天去\n1～",
			st:    noEnd,
			avoid: []string{"～"},
			want:  "明天3～5點有空\n大概 10 ～ 20 分鐘\n下午 2:00～3:30，好\n好我明天去\n1",
		},
		{
			name:  "句中語助詞與哎呀不刪，行尾或句尾標點前才刪",
			in:    "哎呀！忘了\n哎呀！\n那你呢，要不要來\n不錯呢。明天見\n對呀？真的嗎\n不錯呢。\n對呀！！",
			st:    noEnd,
			avoid: []string{"呢", "呀", "！！"},
			want:  "哎呀！忘了\n哎呀！\n那你呢，要不要來\n不錯呢。明天見\n對呀？真的嗎\n不錯\n對！",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Tidy(tc.in, tc.st, tc.avoid, tc.langID, true)
			if got != tc.want {
				t.Errorf("\n輸入：%q\n得到：%q\n預期：%q", tc.in, got, tc.want)
			}
		})
	}
}

func TestTidyProseRules(t *testing.T) {
	noEnd := knownStyle(0, 0, 0)
	halfUser := knownStyle(0, 0, 80)
	avoid := []string{"好的", "聽起來", "呢", "～", "😊", "！！"}

	in := `「好的，我昨天去爬山,花了 2 小時.

回來的時候覺得不錯呢～😊
「他回我說好的，不錯呢。」
參考 https://example.com/hike?a=1&b=2，版本 v2.0。

` + "```go\n" + `// 好的，不錯呢～
s := "a,b."
` + "```" + `

收尾了！！` + "」"

	want := `我昨天去爬山，花了 2 小時。

回來的時候覺得不錯
「他回我說好的，不錯呢。」
參考 https://example.com/hike?a=1&b=2，版本 v2.0。

` + "```go\n" + `// 好的，不錯呢～
s := "a,b."
` + "```" + `

收尾了！`

	if got := Tidy(in, noEnd, avoid, lang.Default, false); got != want {
		t.Errorf("文章收尾不符：\n得到：\n%s\n\n預期：\n%s", got, want)
	}

	// 習慣打半形標點的人，不把半形改成全形。
	halfIn := "今天去吃飯,花了 200 元."
	if got := Tidy(halfIn, halfUser, nil, lang.Default, false); got != halfIn {
		t.Errorf("半形使用者標點被改掉：%q → %q", halfIn, got)
	}

	// 文章裡有「甲」跟「乙」不要拆引號，也不要切行或刪段落句號。
	keep := "「甲」跟「乙」。\n\n第二段。"
	if got := Tidy(keep, noEnd, nil, lang.Default, false); got != keep {
		t.Errorf("文章內容被動到：%q → %q", keep, got)
	}

	// 文章模式同樣保留數字範圍的全形「～」、句中語助詞與「哎呀」。
	proseKeep := "明天3～5點有空～\n哎呀！忘了。那你呢，要不要來。"
	proseWant := "明天3～5點有空\n哎呀！忘了。那你呢，要不要來。"
	if got := Tidy(proseKeep, noEnd, []string{"～", "呀", "呢"}, lang.Default, false); got != proseWant {
		t.Errorf("文章收尾誤刪：%q → %q，預期 %q", proseKeep, got, proseWant)
	}
}
