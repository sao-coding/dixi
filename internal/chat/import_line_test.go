package chat_test

import (
	"archive/zip"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"dixi/internal/chat"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

func put(t *testing.T, name, s string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func readLine(t *testing.T, name, s string) *chat.Library {
	t.Helper()
	lib, err := chat.Read([]string{put(t, name, s)}, nil)
	if err != nil {
		t.Fatalf("%s：%v", name, err)
	}
	return lib
}

// show 把一則寫成一行，方便比對。
func show(m chat.Msg) string {
	k := map[chat.Kind]string{chat.Text: "", chat.Media: "圖", chat.System: "系"}[m.Kind]
	if k != "" {
		k += fmt.Sprint(m.Pic) + "|"
	}
	return time.UnixMilli(m.T).Format("2006-01-02 15:04") + "|" + m.Who + "|" + k + m.Text
}

func TestLineFormats(t *testing.T) {
	sticker, photo, audio, call, file, link := fmt.Sprint(chat.Sticker), fmt.Sprint(chat.Photo), fmt.Sprint(chat.Audio), fmt.Sprint(chat.Call), fmt.Sprint(chat.File), fmt.Sprint(chat.Link)
	for _, c := range []struct {
		name, file, text string
		title, kind      string
		want             []string
	}{
		{"台灣手機版", "[LINE]與小華的聊天.txt", "\ufeff[LINE] 與小華的聊天記錄\n儲存日期：2026/1/3 上午\u20099:05\n\n2026/1/2（週五）\n21:04\t小華\t在嗎\n21:04\t我 本人\t[貼圖]\n21:05\t小華\t通話時間 1:02:03\n21:06\t我 本人\t您已結束通話\n21:06\t小華\t未接來電\n21:07\t小華\t[LINE Pay]\n21:08\t小華\t[語音訊息]\n21:09\t\t小華已收回訊息\n21:10\t小華\thttps://example.com/a?b=1\n\n2026/1/3（週六）\n00:01\t我 本人\t跨日了\n",
			"小華", "DirectTextChat", []string{"2026-01-02 21:04|小華|在嗎", "2026-01-02 21:04|我 本人|圖" + sticker + "|", "2026-01-02 21:05|小華|系" + call + "|通話時間 1:02:03", "2026-01-02 21:06|我 本人|系" + call + "|您已結束通話", "2026-01-02 21:06|小華|系" + call + "|未接來電", "2026-01-02 21:07|小華|系0|[LINE Pay]", "2026-01-02 21:08|小華|圖" + audio + "|", "2026-01-02 21:09||系0|小華已收回訊息", "2026-01-02 21:10|小華|圖" + link + "|https://example.com/a?b=1", "2026-01-03 00:01|我 本人|跨日了"}},
		{"舊版上午下午、CRLF", "a.txt", "[LINE] 與User 1的聊天記錄\r\n儲存日期： 2020/02/12 02:42\r\n\r\n2017/11/20（一）\r\n上午12:05\tUser 1\t早\r\n下午04:46\tUser 1\ttesting\r\n下午12:09\tB\t☎ 通話時間0:53\r\n",
			"User 1", "DirectTextChat", []string{"2017-11-20 00:05|User 1|早", "2017-11-20 12:09|B|系" + call + "|☎ 通話時間0:53", "2017-11-20 16:46|User 1|testing"}},
		{"日文，多行有引號", "b.txt", "[LINE] ゆいとのトーク履歴\n保存日時：2020/03/19 11:26\n\n2014/10/13(月)\n13:47\tゆい\tこんにちは\n13:48\tけん\t\"一行目\n\n二行目「\"\"引用\"\"」\"\n13:48\tゆいがメッセージの送信を取り消しました\n13:49\tけん\t[写真]\n13:50\tゆい\t☎ 不在着信\n",
			"ゆい", "DirectTextChat", []string{"2014-10-13 13:47|ゆい|こんにちは", "2014-10-13 13:48|けん|一行目\n\n二行目「\"引用\"」", "2014-10-13 13:48||系0|ゆいがメッセージの送信を取り消しました", "2014-10-13 13:49|けん|圖" + photo + "|", "2014-10-13 13:50|ゆい|系" + call + "|☎ 不在着信"}},
		{"日文群組，午後", "c.txt", "[LINE] 旅行のトーク履歴\n保存日時：2024/08/01 00:00\n\n2024/08/01(木)\n午後3:04\tA\tやあ\n午後3:05\t\tCが参加しました。\n午後3:06\tB\tうん\n",
			"旅行", "DirectGroupTextChat", []string{"2024-08-01 15:04|A|やあ", "2024-08-01 15:05||系0|Cが参加しました。", "2024-08-01 15:06|B|うん"}},
		{"英文 iPhone", "d.txt", "[LINE] Chat history with Alice 🌷\nSaved on: 11/03/2025, 21:15\n\nSat, 11/01/2025\n12:05AM\tAlice 🌷\tStill awake?\n12:07AM\tBob\t[Sticker]\n12:00PM\tBob\t[File]\n12:03PM\t\tYou unsent a message.\n",
			"Alice 🌷", "DirectTextChat", []string{"2025-11-01 00:05|Alice 🌷|Still awake?", "2025-11-01 00:07|Bob|圖" + sticker + "|", "2025-11-01 12:00|Bob|圖" + file + "|", "2025-11-01 12:03||系0|You unsent a message."}},
		{"英文 Android，日在前面，AM 在後面有空格", "e.txt", "Chat history with Al\nSaved on: 3/11/2025, 21:15\n\nSat, 1/11/2025\n9:05 PM\tAl\thi (emoji)\n9:06 PM\tMe\t(emoji)\n9:07 PM\tMe\t☎ Canceled call\n\nSun, 2/11/2025\n9:00 AM\tAl\tyo\n",
			"Al", "DirectTextChat", []string{"2025-11-01 21:05|Al|hi", "2025-11-01 21:06|Me|圖" + sticker + "|", "2025-11-01 21:07|Me|系" + call + "|☎ Canceled call", "2025-11-02 09:00|Al|yo"}},
		{"英文群組，年在前面", "f.txt", "[LINE] Chat history in Trip\nSaved on: 2026/03/08, 22:10\n\n2026/01/25 Sun\n07:53\tA\tmorning\n07:54\tB\thi\n07:55\t\t\u2068A\u2069 added \u2068C\u2069 to the group.\n",
			"Trip", "DirectGroupTextChat", []string{"2026-01-25 07:53|A|morning", "2026-01-25 07:54|B|hi", "2026-01-25 07:55||系0|A added C to the group."}},
		{"電腦版，名字有空格，內容像時間", "[LINE] Amy Chen.txt", "2026.03.06 星期五\n08:10 Amy Chen 早 安\n08:11 大 明 早餐\n吃什麼\n08:12 Amy Chen 蛋餅\n08:13 大 明 貼圖\n08:14 Amy Chen 集合時間\n07:00 公園\n09:00 車站\n08:15 大 明 好\n08:16 Amy Chen已收回訊息\n2026.03.07 星期六\n10:00 Amy Chen 出發\n10:01 大 明 走\n",
			"Amy Chen", "DirectTextChat", []string{"2026-03-06 08:10|Amy Chen|早 安", "2026-03-06 08:11|大 明|早餐\n吃什麼", "2026-03-06 08:12|Amy Chen|蛋餅", "2026-03-06 08:13|大 明|圖" + sticker + "|", "2026-03-06 08:14|Amy Chen|集合時間\n07:00 公園\n09:00 車站", "2026-03-06 08:15|大 明|好", "2026-03-06 08:16||系0|Amy Chen已收回訊息", "2026-03-07 10:00|Amy Chen|出發", "2026-03-07 10:01|大 明|走"}},
		{"訊息裡有日期、時間、tab、空行", "[LINE]與小華的聊天 (1).txt", "[LINE] 與小華的聊天記錄\n儲存日期：2026/1/9 上午9:05\n\n2026/1/2（週五）\n21:04\t小華\t活動如下\n2026/1/8（週四）\n下午集合\n\n12:30 吃飯\n\n21:05\t我\t最後一行是日期\n\n2026/1/2（週五）\n21:06\t我\t欄位\t很多\n21:07\t小華\t\n21:08\t我\t[笑死]\n21:09\t我\t\"只有開頭有引號\n21:10\t我\t[照片] 這張好看\n\n2026/1/3（週六）\n09:00\t小華\t早\n",
			"小華", "DirectTextChat", []string{"2026-01-02 21:04|小華|活動如下\n2026/1/8（週四）\n下午集合\n\n12:30 吃飯", "2026-01-02 21:05|我|最後一行是日期\n\n2026/1/2（週五）", "2026-01-02 21:06|我|欄位\t很多", "2026-01-02 21:07|小華|圖0|", "2026-01-02 21:08|我|圖0|[笑死]", "2026-01-02 21:09|我|\"只有開頭有引號", "2026-01-02 21:10|我|[照片] 這張好看", "2026-01-03 09:00|小華|早"}},
		{"有日期但沒有訊息的日子", "i.txt", "[LINE] 與小華的聊天記錄\n儲存日期：2026/1/9 上午9:05\n\n2026/1/2（週五）\n21:04\t小華\t嗨\n\n2026/1/3（週六）\n\n2026/1/4（週日）\n\n2026/1/5（週一）\n09:00\t我\t早\n\n2026/1/6（週二）\n",
			"小華", "DirectTextChat", []string{"2026-01-02 21:04|小華|嗨", "2026-01-05 09:00|我|早"}},
		{"名字裡有 tab", "g.txt", "[LINE] 與小\t華的聊天記錄\n儲存日期：2026/1/3 上午9:05\n\n2026/1/2（週五）\n21:04\t小\t華\t在嗎\n21:05\t我\t在\n",
			"小\t華", "DirectTextChat", []string{"2026-01-02 21:04|小\t華|在嗎", "2026-01-02 21:05|我|在"}},
		{"真人講到 LINE 的功能", "h.txt", "[LINE] 與小華的聊天記錄\n儲存日期：2026/1/3 上午9:05\n\n2026/1/2（週五）\n21:04\t小華\t他已收回訊息欸\n21:05\t我\t我剛剛有未接來電\n21:06\t我\t貼圖\n21:07\t小華\t小華已收回訊息\n21:08\t小華\t好友送來 1 個貼圖\n",
			"小華", "DirectTextChat", []string{"2026-01-02 21:04|小華|他已收回訊息欸", "2026-01-02 21:05|我|我剛剛有未接來電", "2026-01-02 21:06|我|貼圖", "2026-01-02 21:07|小華|系0|小華已收回訊息", "2026-01-02 21:08|小華|系0|好友送來 1 個貼圖"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			lib := readLine(t, c.file, c.text)
			x := lib.Convs[0]
			var got []string
			for _, m := range x.Msgs {
				got = append(got, show(m))
			}
			if x.Source != chat.LineSource || x.Title != c.title || x.Type != c.kind {
				t.Errorf("來源 %q 標題 %q 種類 %q", x.Source, x.Title, x.Type)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("得到\n%q\n應該是\n%q", got, c.want)
			}
		})
	}
}

func TestLineLong(t *testing.T) {
	long := strings.Repeat("很長的一行\n\n", 3000)
	lib := readLine(t, "a.txt", "[LINE] 與小華的聊天記錄\n儲存日期：2026/1/3\n\n2026/1/2（週五）\n21:04\t小華\t"+long+"結尾\n21:05\t我\t喔\n")
	if ms := lib.Convs[0].Msgs; len(ms) != 2 || ms[0].Text != long+"結尾" {
		t.Errorf("%d 則，第一則 %d 字", len(ms), len(ms[0].Text))
	}
	s := tonetest.LineFile("[LINE] 與小華的聊天記錄", []time.Time{time.Date(2026, 1, 2, 3, 4, 0, 0, time.Local)}, [][2]string{{"小華", "記事本另存"}})
	b := []byte{}
	for _, u := range utf16.Encode([]rune(s)) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	if ms := readLine(t, "u.txt", string(b)).Convs[0].Msgs; ms[0].Text != "記事本另存" {
		t.Errorf("%q", ms[0].Text)
	}
}

// 不是 LINE 的文字檔不能認錯，別的平台裡互傳的檔案也不要。
func TestLineNot(t *testing.T) {
	good := tonetest.LineFile("[LINE] 與小華的聊天記錄", []time.Time{time.Date(2026, 1, 2, 3, 4, 0, 0, time.Local)}, [][2]string{{"小華", "嗨"}})
	for name, s := range map[string]string{
		"筆記.txt": "今天要買牛奶\n12:30 開會\n", "空的.txt": "", "line.txt": "[INFO] start\n",
		"日記.txt":                     "2026.03.06 星期五\n08:10 起床 刷牙\n09:00 出門 上班\n12:00 吃飯 便當\n18:00 回家 休息\n",
		"[LINE]沒有內容.txt":             "[LINE] 與小華的聊天記錄\n儲存日期：2026/1/3\n",
		"messages/inbox/x/a.txt":     good,
		"discord/x.json_Files/b.txt": good,
	} {
		p := put(t, name, s)
		if strings.Contains(name, "/") {
			p = strings.TrimSuffix(filepath.ToSlash(p), name)
		}
		if lib, err := chat.Read([]string{p}, nil); err == nil {
			t.Errorf("%s 被當成聊天：%d 個", name, len(lib.Convs))
		}
	}
	// 沒有開頭的電腦版，改過檔名也認得出來
	if n := len(readLine(t, "工作.txt", "2026.03.06 星期五\n08:10 甲 早\n08:11 乙 早\n08:12 甲 吃\n08:13 乙 好\n08:14 甲 走\n08:15 乙 喔\n").Convs[0].People); n != 2 {
		t.Errorf("%d 個人", n)
	}
}

func TestLineFind(t *testing.T) {
	d := t.TempDir()
	good := tonetest.LineFile("[LINE] 與小華的聊天記錄", []time.Time{time.Date(2026, 1, 2, 3, 4, 0, 0, time.Local)}, [][2]string{{"小華", "嗨"}})
	os.WriteFile(filepath.Join(d, "[LINE]與小華的聊天.txt"), []byte(good), 0o644)
	os.WriteFile(filepath.Join(d, "筆記.txt"), []byte(good), 0o644) // 檔名不像的不打開
	os.WriteFile(filepath.Join(d, "timeline.txt"), []byte("第一章\n"), 0o644)
	os.MkdirAll(filepath.Join(d, "LINE 紀錄"), 0o755)
	os.WriteFile(filepath.Join(d, "LINE 紀錄", "a.txt"), []byte(good), 0o644)
	os.MkdirAll(filepath.Join(d, "online-course"), 0o755)
	f, _ := os.Create(filepath.Join(d, "[LINE]備份.zip"))
	z := zip.NewWriter(f)
	w, _ := z.Create("聊天/[LINE]與小華的聊天.txt")
	w.Write([]byte(good))
	z.Close()
	f.Close()
	var got []string
	ps := chat.FindExports(d)
	for _, p := range ps {
		got = append(got, filepath.Base(p))
	}
	slices.Sort(got)
	if !slices.Equal(got, []string{"LINE 紀錄", "[LINE]備份.zip", "[LINE]與小華的聊天.txt"}) {
		t.Errorf("找到 %q", got)
	}
	lib, err := chat.Read(ps, nil)
	if err != nil || len(lib.Convs) != 1 || len(lib.Convs[0].Msgs) != 1 {
		t.Errorf("同一份加三次：%v %+v", err, lib)
	}
}

type lineSay struct {
	min       int
	who, text string
}

func lineOf(head string, ms ...lineSay) string {
	at, xs := make([]time.Time, len(ms)), make([][2]string, len(ms))
	for i, m := range ms {
		at[i], xs[i] = time.Date(2026, 1, 2, 9, m.min, 0, 0, time.Local), [2]string{m.who, m.text}
	}
	return tonetest.LineFile(head, at, xs)
}

// 哪個是你：一對一看標題，只有群組時要真的分得出來，不然就問。
func TestLineMe(t *testing.T) {
	one := func(who, me string) string {
		return lineOf("[LINE] 與"+who+"的聊天記錄", lineSay{0, who, "我是" + who}, lineSay{1, me, "嗨嗨"}, lineSay{2, who, who + "先走囉"})
	}
	group := func(name string, who ...string) string {
		var ms []lineSay
		for i, w := range who {
			ms = append(ms, lineSay{i, w, name + w})
		}
		return lineOf("[LINE] "+name+"的聊天記錄", ms...)
	}
	for name, c := range map[string]struct {
		files []string
		pick  string
		me    string
		mine  int
	}{
		"一個一對一":       {[]string{one("小華", "本人")}, "", "本人", 1},
		"只有對方說話":      {[]string{lineOf("[LINE] 與小華的聊天記錄", lineSay{0, "小華", "嗨"})}, "", "", 0},
		"標題和名字對不上":    {[]string{lineOf("[LINE] 與舊名字的聊天記錄", lineSay{0, "新名字", "嗨"}, lineSay{1, "本人", "嗨"})}, "", "", 0},
		"一個群組":        {[]string{group("甲", "A", "B", "C")}, "", "", 0},
		"一個群組，自己選":    {[]string{group("甲", "A", "B", "C")}, "B", "B", 1},
		"兩個群組只有一個人都在": {[]string{group("甲", "A", "B", "C"), group("乙", "A", "D", "E")}, "", "A", 2},
		"兩個群組兩個人都在":   {[]string{group("甲", "A", "B", "C"), group("乙", "A", "B", "E")}, "", "", 0},
		"我改過名字":       {[]string{one("小華", "本人"), one("小美", "本人"), one("小強", "新的我")}, "", "本人", 3},
		"跟群組一起":       {[]string{one("A", "本人"), group("甲", "A", "B", "本人")}, "", "本人", 2},
	} {
		d := t.TempDir()
		for i, s := range c.files {
			os.WriteFile(filepath.Join(d, fmt.Sprint(i, ".txt")), []byte(s), 0o644)
		}
		lib, err := chat.Load([]string{d}, map[string]string{"line": c.pick}, nil)
		if err != nil {
			t.Fatal(name, err)
		}
		mine := 0
		for _, x := range lib.Convs {
			for _, m := range x.Msgs {
				if m.Me {
					mine++
				}
			}
		}
		if lib.Me["line"] != c.me || mine != c.mine || len(lib.Candidates["line"]) == 0 {
			t.Errorf("%s：你是 %q，%d 則，可以選 %q", name, lib.Me["line"], mine, lib.Candidates["line"])
		}
	}
}

// 只有分鐘：回得多快要換算，長句也不能因為同一分鐘就當成自動回覆。
func TestLineMinutes(t *testing.T) {
	var ms []lineSay
	for i := range 20 {
		ms = append(ms, lineSay{i * 2, "小華", fmt.Sprint("問題", i)}, lineSay{i * 2, "本人", "我現在正在忙等一下再仔細回覆你這個問題喔好嗎謝謝"})
	}
	lib, err := chat.Load([]string{put(t, "a.txt", lineOf("[LINE] 與小華的聊天記錄", ms...))}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range lib.Convs[0].Msgs {
		if m.Kind != chat.Text {
			t.Fatalf("同一分鐘回的被當成自動回覆：%+v", lib.Muted)
		}
	}
	if r := lib.Repeats(nil); len(r) != 1 || r[0].N != 20 {
		t.Errorf("一直重複的長句還是要拿來問：%+v", r)
	}
	d := t.TempDir()
	if err := tonetest.WriteLine(d); err != nil {
		t.Fatal(err)
	}
	if lib, err = chat.Load([]string{d}, nil, nil); err != nil {
		t.Fatal(err)
	}
	r, err := tone.Analyze(lib, tone.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if lib.Me["line"] != tonetest.LineMe || len(lib.Convs) != 6 || r.Stats.WaitMe < 15 || r.Stats.WaitMe > 60 || r.Stats.WaitOthers < 60 {
		t.Errorf("你是 %q，%d 個聊天，你 %d 秒回，別人 %d 秒", lib.Me["line"], len(lib.Convs), r.Stats.WaitMe, r.Stats.WaitOthers)
	}
	for _, p := range r.Stats.People {
		if p.Room != (p.Name == "羽球團") || !p.Room && (p.Wait < 15 || p.Mine != 240) {
			t.Errorf("%+v", p)
		}
	}
	for _, p := range append(r.Examples, r.Questions...) {
		if s := fmt.Sprint(p.Context, p.Reply); strings.Contains(s, "通話") || strings.Contains(s, "收回") || strings.Contains(s, "未接") {
			t.Errorf("範例裡有 LINE 自己寫的字：%s", s)
		}
	}
}

func TestLineFast(t *testing.T) {
	p := put(t, "a.txt", tonetest.BigLine(100000))
	at := time.Now()
	lib, err := chat.Read([]string{p}, nil)
	if d := time.Since(at); err != nil || len(lib.Convs[0].Msgs) != 100000 || d > time.Second {
		t.Errorf("%v，花了 %v", err, d)
	} else {
		t.Log("10 萬行花了", d)
	}
}

// 分析範圍從哪天算起，不能被一個很久沒聊的 LINE 聊天往回拉。
func TestLineUntil(t *testing.T) {
	d := t.TempDir()
	if err := tonetest.WriteFixture(d); err != nil {
		t.Fatal(err)
	}
	since := func(last time.Time) int64 {
		at := []time.Time{last.AddDate(-6, 0, 0), last}
		os.WriteFile(filepath.Join(d, "[LINE]與小華的聊天.txt"), []byte(tonetest.LineFile("[LINE] 與小華的聊天記錄", at, [][2]string{{"小華", "嗨"}, {"本人", "嗨"}})), 0o644)
		lib, err := chat.Load([]string{d}, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, _, n, _ := tone.Pairs(lib, tone.Options{Years: 2})
		return n
	}
	lib, _ := chat.Load([]string{d}, nil, nil)
	last := int64(0)
	for _, c := range lib.Convs {
		last = max(last, c.Msgs[len(c.Msgs)-1].T)
	}
	was, now := since(time.UnixMilli(last)), since(time.UnixMilli(last).AddDate(0, -8, 0))
	// 起點照年份算：那個聊天自己的年份可以算進來，但不能把匯出日往回拉，讓更早的年份變成近期
	if a, b := time.UnixMilli(was).Year(), time.UnixMilli(now).Year(); b < a-1 {
		t.Errorf("起點從 %d 年變成 %d 年", a, b)
	}
}
