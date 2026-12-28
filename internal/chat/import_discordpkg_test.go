package chat_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/tonetest"
)

func readPack(t *testing.T, p tonetest.Pack) *chat.Library {
	t.Helper()
	dir := t.TempDir()
	if err := tonetest.WritePackage(dir, p); err != nil {
		t.Fatal(err)
	}
	folder, err := chat.Read([]string{filepath.Join(dir, "package")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	lib, err := chat.Read([]string{filepath.Join(dir, "package.zip")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if a, b := allSaid(folder), allSaid(lib); a != b {
		t.Errorf("資料夾和 zip 讀到的不一樣：\n%s\n%s", a, b)
	}
	return lib
}

// allSaid 把讀到的東西寫成一段字，拿來比兩份一不一樣。
func allSaid(lib *chat.Library) string {
	var out []string
	for _, c := range lib.Convs {
		for _, m := range c.Msgs {
			out = append(out, strings.Join([]string{c.ID, c.Type, c.Title, c.Channel, m.More.ID, time.UnixMilli(m.T).UTC().Format(time.DateTime), m.Who, m.Text}, "|"))
		}
	}
	slices.Sort(out)
	return strings.Join(out, "\n")
}

func conv(t *testing.T, lib *chat.Library, tail string) *chat.Conv {
	t.Helper()
	i := slices.IndexFunc(lib.Convs, func(c *chat.Conv) bool { return strings.HasSuffix(c.ID, tail) })
	if i < 0 {
		t.Fatalf("沒有 %s", tail)
	}
	return lib.Convs[i]
}

func TestDiscordPackage(t *testing.T) {
	lib := readPack(t, tonetest.Pack{})
	if lib.Self["discord"] == "" {
		t.Errorf("資料包有寫哪個是你：%v", lib.Self)
	}
	if len(lib.Convs) != 8 {
		t.Errorf("讀到 %d 個對話", len(lib.Convs))
	}
	for _, x := range []struct {
		id, full, title, channel, kind string
		n                              int
	}{
		{tonetest.PackSolo, "discord-dm:" + tonetest.PackSolo, "green_tea", "", "DirectTextChat", 300},
		{tonetest.PackGone, "discord-dm:" + tonetest.PackGone, "Discord 私訊 0012", "", "DirectTextChat", 45},
		{tonetest.PackMusic, "discord:300000000000000001/" + tonetest.PackMusic, "海洋館", "音樂", "GuildTextChat", 120},
		{tonetest.PackThread, "discord:300000000000000001/" + tonetest.PackThread, "海洋館", "演唱會", "GuildPublicThread", 60},
		{tonetest.PackLeft, "", "放映室", "電影", "GuildTextChat", 80},
	} {
		c := conv(t, lib, x.id)
		if x.full != "" && c.ID != x.full || c.Title != x.title || c.Channel != x.channel || c.Type != x.kind || len(c.Msgs) != x.n || !c.OnlyMe {
			t.Errorf("%s：%s %q %q %s %d 則，只有你 %v", x.id, c.ID, c.Title, c.Channel, c.Type, len(c.Msgs), c.OnlyMe)
		}
		for _, m := range c.Msgs {
			if !m.Lone {
				t.Fatalf("%s 有一則沒有標成只有你說的話", x.id)
			}
		}
	}
	if m := conv(t, lib, tonetest.PackSolo).Msgs[0]; m.Text != "第一行，有逗號\n第二行 \"引號\"\n@某人 看 #頻道 :wow:" || m.T%1000 != 345 {
		t.Errorf("第一則：%q，%d", m.Text, m.T)
	}
	i := slices.IndexFunc(conv(t, lib, ":200000000000000001").Msgs, func(m chat.Msg) bool { return m.Kind == chat.Media })
	if i < 0 {
		t.Error("附件沒有讀到")
	}
	// 每一種寫法讀出來都一樣
	want := allSaid(lib)
	for _, p := range []tonetest.Pack{{CSV: true}, {Bare: true}, {Local: true}} {
		if got := allSaid(readPack(t, p)); got != want {
			for i, l := range strings.Split(got, "\n") {
				if w := strings.Split(want, "\n"); i < len(w) && w[i] != l {
					t.Errorf("%+v 讀出來不一樣，例如\n%s\n%s", p, l, w[i])
					break
				}
			}
		}
	}
	// 沒有帳號資料也讀得到，而且還是知道都是你說的
	bare := readPack(t, tonetest.Pack{NoAccount: true})
	bare.Settle(nil)
	if len(bare.Convs) != 8 || bare.Me["discord"] == "" {
		t.Errorf("沒有帳號資料：%d 個對話，你是 %q", len(bare.Convs), bare.Me["discord"])
	}
}

func TestDiscordPackageBad(t *testing.T) {
	dir := t.TempDir()
	put := func(name, text string) {
		name = filepath.Join(dir, "package", name)
		os.MkdirAll(filepath.Dir(name), 0o755)
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const a, b, c, d = "Messages/c200000000000000021/", "Messages/c200000000000000022/", "Messages/c200000000000000023/", "Messages/c200000000000000024/"
	put(a+"channel.json", `{"id":"200000000000000021","type":"DM","recipients":["100000000000000001","100000000000000009"]}`)
	put(a+"messages.json", `[{"ID":1300000000000000001,"Timestamp":"2025-01-01 10:00:00","Contents":"好的","Attachments":""},{"ID":"x","Timestamp":"","Contents":"沒有時間"},{"ID":1300000000000000002,"Timestamp":"2025-01-01 10:01:00","Contents":null}]`)
	put(b+"messages.csv", "\ufeffID,Timestamp,Contents,Attachments\r\n1300000000000000003,2025-01-02 10:00:00.000000+00:00,有 \"引號\" 沒包好,\r\n1300000000000000004,2025-01-02 10:01:00+00:00,\"兩\n行\",\r\n")
	put(c+"messages.json", `{"壞掉`)
	put(d+"messages.json", `[]`)
	lib, err := chat.Read([]string{filepath.Join(dir, "package")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(lib.Convs) != 2 {
		t.Fatalf("讀到 %d 個對話", len(lib.Convs))
	}
	if x := conv(t, lib, "21"); len(x.Msgs) != 2 || x.Msgs[0].Text != "好的" || x.Type != "DirectTextChat" {
		t.Errorf("壞掉的那一則要跳過：%+v", x.Msgs)
	}
	if x := conv(t, lib, "22"); len(x.Msgs) != 2 || x.Msgs[0].Text != `有 "引號" 沒包好` || x.Msgs[1].Text != "兩\n行" {
		t.Errorf("csv：%+v", x.Msgs)
	}
}

func TestFindDiscordPackage(t *testing.T) {
	dir := t.TempDir()
	if err := tonetest.WritePackage(dir, tonetest.Pack{Lean: true}); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, "package.zip"), filepath.Join(dir, "package (1).zip")); err != nil {
		t.Fatal(err)
	}
	// 檔名一樣但不是資料包的，不可以認錯
	os.MkdirAll(filepath.Join(dir, "other", "node"), 0o755)
	os.WriteFile(filepath.Join(dir, "other", "package.json"), []byte(`{"name":"x","id":"1"}`), 0o644)
	var got []string
	for _, p := range chat.FindExports(dir) {
		if chat.AppOf(p) != "discord" {
			t.Errorf("%s 沒有認出是 Discord", filepath.Base(p))
		}
		got = append(got, filepath.Base(p))
	}
	slices.Sort(got)
	if !slices.Equal(got, []string{"package", "package (1).zip"}) {
		t.Errorf("找到 %q", got)
	}
}
