package tone

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/tonetest"
)

func at(s string) int64 {
	t, err := time.ParseInLocation("2006/1/2 15:04:05", s, time.Local)
	if err != nil {
		panic(err)
	}
	return t.UnixMilli()
}

// huntLib 是虛構的紀錄：合併過兩個帳號的人、群組、Discord 頻道、只記到分鐘的 LINE、私密的人。
func huntLib() *chat.Library {
	msg := func(t int64, who, text string) chat.Msg {
		return chat.Msg{Who: who, Me: who == "我本人", T: t, Text: text}
	}
	noon, min := at("2024/3/5 12:00:00"), at("2025/6/1 09:30:00")
	old := &chat.Conv{ID: "facebook:a", Source: "facebook", Person: "p1", Name: "王大明", People: []string{"王大明", "我本人"}, Msgs: []chat.Msg{
		msg(noon, "王大明", "晚餐吃火鍋"), msg(noon, "我本人", "火鍋好"), msg(noon, "王大明", "那就火 鍋\n了"), msg(noon+60e3, "我本人", "OK ＯＫ ok"),
		{Who: "王大明", T: noon + 120e3, Kind: chat.Media, Pic: chat.Photo}, {Who: "王大明", T: noon + 121e3, Kind: chat.System, Text: "火鍋自動回覆"},
	}}
	sealed := &chat.Conv{ID: "sealed:a", Source: chat.SealedSource, Person: "p1", Name: "王大明", People: []string{"王大明", "我本人"}, Msgs: []chat.Msg{
		msg(noon-86400e3, "王大明", "前一天的火鍋"), msg(noon+86400e3, "我本人", "隔天的火鍋"),
	}}
	room := &chat.Conv{ID: "instagram:g", Source: "instagram", Person: "p2", Name: "讀書會", Group: true, People: []string{"甲", "乙", "我本人"}, Msgs: []chat.Msg{
		msg(noon, "甲", "群組火鍋"), msg(noon, "乙", "群組火鍋"), msg(noon+1000, "我本人", "我不要火鍋"),
	}}
	ch := func(id string, t int64) *chat.Conv {
		return &chat.Conv{ID: "discord:9/" + id, Source: chat.DiscordSource, Person: "p3", Name: "登山社", Channel: id, People: []string{"貓王（cat）", "我本人"}, Msgs: []chat.Msg{msg(t, "貓王（cat）", id+"的火鍋")}}
	}
	line := &chat.Conv{ID: "line:a", Source: "line", Person: "p4", Name: "李小美", People: []string{"李小美", "我本人"}, Msgs: []chat.Msg{
		msg(min, "李小美", "第一句"), msg(min, "我本人", "第二句"), msg(min, "李小美", "第三句"), msg(min, "我本人", "第四句"),
	}}
	shy := &chat.Conv{ID: "instagram:s", Source: "instagram", Person: "p5", Name: "某某", Relation: chat.Private, People: []string{"某某", "我本人"}, Msgs: []chat.Msg{msg(noon, "某某", "祕密火鍋")}}
	return &chat.Library{Convs: []*chat.Conv{old, sealed, room, ch("閒聊", noon), ch("公告", noon+86400e3), line, shy}, Names: chat.NewNames()}
}

func hunt(t *testing.T, lib *chat.Library, q Query) (out []string, f Found) {
	t.Helper()
	f, err := Hunt(lib, context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	for i := range f.Hits {
		out = append(out, f.Said(i).Text)
	}
	return out, f
}

func TestHunt(t *testing.T) {
	lib := huntLib()
	all := []string{"前一天的火鍋", "晚餐吃火鍋", "火鍋好", "那就火 鍋\n了", "群組火鍋", "群組火鍋", "閒聊的火鍋", "我不要火鍋", "火鍋自動回覆", "隔天的火鍋", "公告的火鍋"}
	noon := at("2024/3/5 00:00:00")
	for _, x := range []struct {
		name string
		q    Query
		want []string
	}{
		{"全部，由舊到新，同一秒照原本的順序", Query{Text: "火鍋"}, all},
		{"一個字", Query{Text: "鍋"}, all},
		{"字中間有空白和換行", Query{Text: " 火\n鍋　了"}, []string{"那就火 鍋\n了"}},
		{"大小寫和全形", Query{Text: "Ｏk"}, []string{"OK ＯＫ ok"}},
		{"我說的", Query{Text: "火鍋", By: ByMe}, []string{"火鍋好", "我不要火鍋", "隔天的火鍋"}},
		{"別人說的，只找群組", Query{Text: "火鍋", By: ByThem, Kind: InGroup}, []string{"群組火鍋", "群組火鍋"}},
		{"合併過的人，兩個帳號都找", Query{Text: "火鍋", Where: "p1"}, []string{"前一天的火鍋", "晚餐吃火鍋", "火鍋好", "那就火 鍋\n了", "火鍋自動回覆", "隔天的火鍋"}},
		{"一對一", Query{Text: "第", Kind: InSolo}, []string{"第一句", "第二句", "第三句", "第四句"}},
		{"整個伺服器", Query{Text: "火鍋", Where: "p3"}, []string{"閒聊的火鍋", "公告的火鍋"}},
		{"一個頻道", Query{Text: "火鍋", Where: "discord:9/公告"}, []string{"公告的火鍋"}},
		{"平台", Query{Text: "火鍋", Source: chat.SealedSource}, []string{"前一天的火鍋", "隔天的火鍋"}},
		{"日期，結束那天不包含", Query{Text: "火鍋", From: noon - 86400e3, To: noon}, []string{"前一天的火鍋"}},
		{"私密的自己打開才有", Query{Text: "祕密", Private: true}, []string{"祕密火鍋"}},
		{"沒有打字", Query{Text: " 　\n"}, nil},
		{"照片沒有字，找不到", Query{Text: "照片"}, nil},
	} {
		got, f := hunt(t, lib, x.q)
		if !slices.Equal(got, x.want) {
			t.Errorf("%s：%q", x.name, got)
		}
		if n := map[bool]int{true: 0, false: 1}[x.q.Private]; f.Private != n {
			t.Errorf("%s：說有 %d 個私密的", x.name, f.Private)
		}
	}
	_, f := hunt(t, lib, Query{Text: "自動"})
	if x := f.Said(0); !x.Skipped || x.Me || x.Who != "王大明" {
		t.Errorf("沒有標出不算進統計：%+v", x)
	}
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if _, err := Hunt(lib, ctx, Query{Text: "火"}); !errors.Is(err, context.Canceled) {
		t.Errorf("作廢的查詢還在做：%v", err)
	}
}

func TestOpen(t *testing.T) {
	lib := huntLib()
	noon, min := at("2024/3/5 12:00:00"), at("2025/6/1 09:30:00")
	th := OpenThread(lib, "p1", noon)
	if th == nil || th.N != 8 || len(th.Sources) != 2 || th.Kind != InSolo {
		t.Fatalf("合併的人沒有接在一起：%+v", th)
	}
	for i := 1; i < th.N; i++ {
		if th.Hit(i).T < th.Hit(i-1).T {
			t.Fatal("沒有照時間排")
		}
	}
	if x := th.Said(th.Near(noon, "")); x.Text != "晚餐吃火鍋" {
		t.Errorf("停在 %q", x.Text)
	}
	if x := th.Said(th.Near(noon, "那就")); x.Text != "那就火 鍋\n了" {
		t.Errorf("同一秒的停錯：%q", x.Text)
	}
	if x := th.Said(5); x.What != "照片" || x.Text != "" {
		t.Errorf("照片：%+v", x)
	}
	if th.Near(0, "") != th.N-1 || th.Near(1, "") != 0 || th.Near(noon*2, "") != th.N-1 {
		t.Error("最前面或最後面不對")
	}
	// 結果裡的每一則都要對得到，連同一秒的
	_, f := hunt(t, lib, Query{Text: "火鍋", Where: "p1"})
	in, err := th.Marks(context.Background(), Query{Text: "火鍋"})
	if err != nil || len(in) != len(f.Hits) {
		t.Fatalf("%v %v", in, err)
	}
	for i, h := range f.Hits {
		if th.Place(h) != in[i] || th.Said(in[i]).Text != f.Said(i).Text || f.Place(h) != i {
			t.Errorf("第 %d 個對不起來", i)
		}
	}
	if in, _ = th.Marks(context.Background(), Query{Text: "火鍋", By: ByMe}); len(in) != 2 {
		t.Errorf("只看我說的有 %d 個", len(in))
	}
	// LINE 同一分鐘的四句，順序不能亂
	th = OpenThread(lib, "line:a", min)
	var got []string
	for i := range th.N {
		got = append(got, th.Said(i).Text)
	}
	if strings.Join(got, "") != "第一句第二句第三句第四句" || th.Near(min, "第三") != 2 {
		t.Errorf("LINE：%q", got)
	}
	// 群組看得到誰說的；伺服器挑那時候在講話的頻道；Discord 只留暱稱
	if th = OpenThread(lib, "p2", 0); th.Said(1).Who != "乙" || th.Kind != InGroup || th.Members != 3 {
		t.Errorf("群組：%+v", th)
	}
	if th = OpenThread(lib, "p3", noon+86000e3); th.Channel != "公告" || th.N != 1 || th.Said(0).Who != "貓王" {
		t.Errorf("頻道：%+v", th)
	}
	if th = OpenThread(lib, "p3", noon); th.Channel != "閒聊" {
		t.Errorf("頻道：%+v", th)
	}
	if OpenThread(lib, "沒有", 0) != nil {
		t.Error("不存在的也打得開")
	}
	if x := Threads(lib); len(x) != 6 || x[0].ID != "p1" || x[0].N != 8 || x[0].Mine != 3 || x[0].Theirs != 5 {
		t.Errorf("清單：%+v", x)
	} else {
		i := slices.IndexFunc(x, func(t Thread) bool { return t.ID == "p4" })
		if i < 0 || x[i].N != 4 || x[i].Mine != 2 || x[i].Theirs != 2 || x[i].Private {
			t.Errorf("聊得少的人應該也在清單裡：%+v", x)
		}
		j := slices.IndexFunc(x, func(t Thread) bool { return t.ID == "p5" })
		if j < 0 || !x[j].Private {
			t.Errorf("私密的人沒有標出來：%+v", x)
		}
	}
	if y := Years(lib); !slices.Equal(y, []int{2025, 2024}) {
		t.Errorf("年份：%v", y)
	}
}

func TestSnippet(t *testing.T) {
	show := func(ss []Span) (out string) {
		for _, x := range ss {
			if x.On {
				out += "[" + x.Text + "]"
			} else {
				out += x.Text
			}
		}
		return out
	}
	for _, x := range [][3]string{
		{"火鍋", "吃火 鍋嗎，火\n鍋", "吃[火 鍋]嗎，[火\n鍋]"},
		{"ok", "Ｏ K啦", "[Ｏ K]啦"},
		{"哈哈", "哈哈哈哈哈", "[哈哈哈哈]哈"},
		{"👍", "讚👍🏽了", "讚[👍🏽]了"},
		{"👨", "👨‍👩‍👧", "[👨‍👩‍👧]"},
		{"❤", "❤️好", "[❤️]好"},
		{"", "沒有找", "沒有找"},
	} {
		if got := show(NewFinder(x[0]).Mark(x[1])); got != x[2] {
			t.Errorf("找 %q：%q", x[0], got)
		}
	}
	f := NewFinder("目標")
	for _, n := range []int{0, 3, 30, 200} {
		for _, m := range []int{0, 3, 200} {
			got := show(f.Snippet(strings.Repeat("前", n)+"\n目標 "+strings.Repeat("後", m), 40))
			if !strings.Contains(got, "[目標]") || wide(got) > 42 {
				t.Errorf("前 %d 後 %d：%q", n, m, got)
			}
			if n == 200 && m == 200 {
				if k := strings.Index(got, "[") / 3; k < 7 || k > 11 {
					t.Errorf("沒有在中間：%q", got)
				}
			}
			if (n >= 30) != strings.HasPrefix(got, "…") || (m > 30) != strings.HasSuffix(got, "…") {
				t.Errorf("… 的位置不對，前 %d 後 %d：%q", n, m, got)
			}
		}
	}
	if got := show(NewFinder(strings.Repeat("長", 50)).Snippet("前面"+strings.Repeat("長", 50)+"後面", 40)); !strings.Contains(got, "["+strings.Repeat("長", 50)+"]") {
		t.Errorf("符合的被切掉：%q", got)
	}
}

// 九十萬則虛構的訊息，一次要在 0.2 秒內。只在設了 TONE_BENCH 時跑。
func TestHuntSpeed(t *testing.T) {
	if os.Getenv("TONE_BENCH") == "" {
		t.Skip()
	}
	bits := []string{"今天", "晚上", "等等", "好啊", "可以", "不要", "吃飯", "走吧", "哈哈哈哈哈", "累了", "ok ", "開會"}
	lib := &chat.Library{}
	for c := range 300 {
		v := &chat.Conv{ID: fmt.Sprint(c), Source: "facebook", Person: fmt.Sprint(c), Name: "甲"}
		for i := range 3000 {
			v.Msgs = append(v.Msgs, chat.Msg{T: int64(i*1000 + c), Me: i%2 == 0, Text: bits[i%12] + bits[(i/7+c)%12] + bits[(i/3)%12] + bits[(i/11)%12]})
		}
		lib.Convs = append(lib.Convs, v)
	}
	for _, q := range []string{"哈", "吃飯", "沒有這種話"} {
		t0 := time.Now()
		f, _ := Hunt(lib, context.Background(), Query{Text: q})
		d := time.Since(t0)
		t.Logf("%q %d 則，%v", q, len(f.Hits), d)
		if d > tonetest.Within(200*time.Millisecond) {
			t.Errorf("太慢：%v", d)
		}
	}
}
