package tonetest

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Pack 是要產生哪一種 Discord 官方資料包。都不填就是現在的寫法。
type Pack struct {
	CSV       bool // 2024 年以前：messages.csv，種類寫數字，時間有時區
	Bare      bool // 更舊的：編號前面沒有 c
	Local     bool // 資料夾名稱是別的語言
	NoAccount bool // 沒有勾「帳號」
	Lean      bool // 只有跟 WriteDirect 重疊的三個頻道，沒有多說別的話
}

// 資料包裡的虛構頻道。PackMe 和前三個頻道跟 WriteDirect 的一樣。
const (
	PackMe     = "100000000000000001"
	PackSolo   = "200000000000000011" // 只在資料包裡的一對一，名字是 green_tea
	PackGone   = "200000000000000012" // 對方刪掉帳號了
	PackMusic  = "200000000000000013" // 海洋館的另一個頻道
	PackThread = "200000000000000014" // 海洋館的討論串
	PackLeft   = "200000000000000015" // 已經退出的伺服器
	PackHall   = "200000000000000003" // 海洋館的大廳，WriteDirect 也有
)

// flake 是照時間編的 Discord 編號。
func flake(t time.Time, n int) string {
	return fmt.Sprint(uint64(t.UnixMilli()-1420070400000)<<22 | uint64(n&0xfff))
}

type packRow struct {
	id   string
	at   time.Time
	text string
	file string
}

// WritePackage 產生虛構的 Discord 官方資料包，資料夾是 dir/package，另外壓一份 dir/package.zip。
// 裡面只有「小測」（tester_01）自己說的話。
func WritePackage(dir string, p Pack) error {
	type obj = map[string]any
	root := filepath.Join(dir, "package")
	account, messages := "Account", "Messages"
	if p.Local {
		account, messages = "帳號", "訊息"
	}
	put := func(name string, b []byte) error {
		name = filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			return err
		}
		return os.WriteFile(name, b, 0o644)
	}
	putJSON := func(name string, v any) error {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		return put(name, b)
	}
	index := map[string]any{}
	chat := func(id, kind string, num int, name string, more obj, rows []packRow) error {
		folder := messages + "/c" + id + "/"
		if p.Bare {
			folder = messages + "/" + id + "/"
		}
		ch := obj{"id": id, "type": any(kind)}
		if p.CSV || p.Bare {
			ch["type"] = num
		}
		for k, v := range more {
			ch[k] = v
		}
		index[id] = name
		if err := putJSON(folder+"channel.json", ch); err != nil {
			return err
		}
		if p.CSV || p.Bare {
			var b bytes.Buffer
			w := csv.NewWriter(&b)
			w.Write([]string{"ID", "Timestamp", "Contents", "Attachments"})
			for _, r := range rows {
				w.Write([]string{r.id, r.at.UTC().Format("2006-01-02 15:04:05.000000") + "+00:00", r.text, r.file})
			}
			w.Flush()
			return put(folder+"messages.csv", b.Bytes())
		}
		out := []obj{}
		for i := len(rows) - 1; i >= 0; i-- { // 新的在前面
			r := rows[i]
			out = append(out, obj{"ID": json.Number(r.id), "Timestamp": r.at.UTC().Format("2006-01-02 15:04:05"), "Contents": r.text, "Attachments": r.file})
		}
		return putJSON(folder+"messages.json", out)
	}

	// 跟 WriteDirect 一樣的那幾則：編號、時間、內容都對得上
	start := time.Date(2025, 5, 1, 20, 0, 0, 123e6, time.FixedZone("", 8*3600))
	same := func(ch string, mine, of int) (out []packRow) {
		for i := mine; i < 60; i += of {
			r := packRow{id: fmt.Sprintf("13%s%012d", ch[15:], i), at: start.Add(time.Duration(i/of)*20*time.Hour + time.Duration(mine)*30*time.Second), text: fmt.Sprintf("第 %d 句話", i)}
			switch {
			case i == 21 && of == 2: // 通話不是訊息，資料包裡沒有
				continue
			case i == 11:
				r.text, r.file = "", "https://cdn.discordapp.com/attachments/1/9/cat.png?ex=1&is=2"
			}
			out = append(out, r)
		}
		return out
	}
	said := []string{"等等要不要一起吃飯", "哈哈哈哈好喔", "我先去洗澡啦", "真的假的 也太扯", "明天幾點集合", "笑死 你認真嗎", "好 我知道了", "這首歌很好聽欸", "剛剛在開會沒看到", "晚安啦"}
	own := func(from time.Time, n, gap int) (out []packRow) {
		if p.Lean {
			return nil
		}
		for i := range n {
			at := from.Add(time.Duration(i/3*gap)*time.Hour + time.Duration(i%3)*40*time.Second).Truncate(time.Millisecond)
			out = append(out, packRow{id: flake(at, i), at: at, text: said[(i*7+i/10)%len(said)]})
		}
		return out
	}
	day := func(y, m, d, h int) time.Time {
		return time.Date(y, time.Month(m), d, h, 15, 20, 345e6, start.Location())
	}

	sea := obj{"guild": obj{"id": "300000000000000001", "name": "海洋館"}}
	merge := func(a obj, k string, v any) obj {
		out := obj{k: v}
		for x, y := range a {
			out[x] = y
		}
		return out
	}
	err := chat("200000000000000001", "DM", 1, "Direct Message with blue_whale#0", obj{"recipients": []string{"100000000000000002", PackMe}},
		append(own(day(2025, 1, 3, 21), 90, 26), same("200000000000000001", 1, 2)...))
	if err == nil {
		err = chat("200000000000000002", "GROUP_DM", 3, "None", obj{"recipients": []string{"100000000000000002", "100000000000000003", PackMe}}, same("200000000000000002", 2, 3))
	}
	if err == nil {
		err = chat(PackHall, "GUILD_TEXT", 0, "大廳 in 海洋館", merge(sea, "name", "大廳"), same(PackHall, 2, 3))
	}
	if err == nil && !p.Lean {
		odd := own(day(2024, 6, 1, 22), 300, 60)
		odd[0].text = "第一行，有逗號\n第二行 \"引號\"\n<@100000000000000002> 看 <#200000000000000003> <:wow:500000000000000001>"
		for _, f := range []func() error{
			func() error {
				return chat(PackSolo, "DM", 1, "Direct Message with green_tea#0", obj{"recipients": []string{PackMe, "100000000000000004"}}, odd)
			},
			func() error {
				return chat(PackGone, "DM", 1, "Direct Message with Unknown Participant", obj{"recipients": []string{"Deleted User", PackMe}}, own(day(2024, 9, 1, 20), 45, 30))
			},
			func() error {
				return chat(PackMusic, "GUILD_TEXT", 0, "音樂 in 海洋館", merge(sea, "name", "音樂"), own(day(2025, 2, 1, 19), 120, 40))
			},
			func() error {
				return chat(PackThread, "PUBLIC_THREAD", 11, "演唱會 in 海洋館", merge(sea, "name", "演唱會"), own(day(2025, 3, 1, 19), 60, 20))
			},
			func() error {
				return chat(PackLeft, "GUILD_TEXT", 0, "電影 in 放映室", nil, own(day(2024, 8, 1, 23), 80, 30))
			},
			func() error { return chat("200000000000000016", "GUILD_TEXT", 0, "Unknown channel", nil, nil) }, // 沒說過話的
		} {
			if err = f(); err != nil {
				break
			}
		}
	}
	if err != nil {
		return err
	}
	if err := putJSON(messages+"/index.json", index); err != nil {
		return err
	}
	if !p.NoAccount {
		if err := putJSON(account+"/user.json", obj{"id": PackMe, "username": "tester_01", "global_name": "小測", "email": "nobody@example.com", "relationships": []any{}}); err != nil {
			return err
		}
	}
	// 下面這些跟聊天無關，不可以被當成別的東西
	if err := putJSON("Activities/Activities_1/users/user.json", obj{"id": "0b7e5a1c-1111-2222-3333-444455556666", "username": "someone_else"}); err != nil {
		return err
	}
	if err := put("Activity/analytics/events-2025-00000-of-00001.json", []byte(strings.Repeat(`{"event_type":"app_opened","guild":{}}`+"\n", 50))); err != nil {
		return err
	}
	if err := put("README.txt", []byte("fake")); err != nil {
		return err
	}
	return zipDir(root, filepath.Join(dir, "package.zip"))
}

func zipDir(root, to string) error {
	f, err := os.Create(to)
	if err != nil {
		return err
	}
	w := zip.NewWriter(f)
	err = filepath.WalkDir(root, func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, name)
		out, err := w.Create(filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		b, err := os.ReadFile(name)
		if err == nil {
			_, err = out.Write(b)
		}
		return err
	})
	if err == nil {
		err = w.Close()
	}
	if bad := f.Close(); err == nil {
		err = bad
	}
	return err
}
