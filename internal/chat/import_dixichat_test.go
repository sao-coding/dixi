package chat_test

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dixi/internal/chat"
)

func drop(t *testing.T, file, s string) string {
	t.Helper()
	os.MkdirAll(filepath.Dir(file), 0o755)
	if err := os.WriteFile(file, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

const (
	oneLine = `{"id":"1","time":"2025-01-01T00:00:00.5Z","from":"a","text":"虛構的早安"}
{"id":"2","time":"2025-01-01T00:01:00Z","from":"b","text":"[照片]","parts":[{"type":"photo"}],"reply_to":{"id":"1"}}
`
	labLines = `# 註解
{"_type":"header","chatlab":{"version":"0.0.2","exportedAt":1735689600},"meta":{"name":"虛構群","platform":"qq","type":"group","groupId":"123456"}}
{"_type":"member","platformId":"10001","accountName":"甲"}
{"_type":"message","sender":"10001","accountName":"甲","timestamp":1735689600,"type":0,"content":"虛構的一句"}
`
)

// 靠內容認，跟檔名、放在資料夾還是 zip 裡沒有關係。
func TestExchangeFiles(t *testing.T) {
	dir := t.TempDir()
	a := drop(t, filepath.Join(dir, "a", "隨便.jsonl"), oneLine)
	b := drop(t, filepath.Join(dir, "b", "群.jsonl"), labLines)
	z := filepath.Join(dir, "c.zip")
	f, _ := os.Create(z)
	w := zip.NewWriter(f)
	x, _ := w.Create("裡面/群.jsonl")
	x.Write([]byte(labLines))
	w.Close()
	f.Close()
	for _, c := range []struct {
		path string
		n    int
	}{{a, 2}, {filepath.Dir(a), 2}, {b, 1}, {filepath.Dir(b), 1}, {z, 1}} {
		lib, err := chat.Load([]string{c.path}, nil, nil)
		if err != nil {
			t.Errorf("%s：%v", c.path, err)
			continue
		}
		if len(lib.Convs) != 1 || len(lib.Convs[0].Msgs) != c.n {
			t.Errorf("%s：%d 個對話", c.path, len(lib.Convs))
			continue
		}
		if c.n == 2 {
			m := lib.Convs[0].Msgs[1]
			if m.Kind != chat.Media || m.Pic != chat.Photo || m.Text != "" || m.More.ID != "2" || m.More.Reply != "1" {
				t.Errorf("照片讀成 %+v %+v", m, m.More)
			}
		} else if v := lib.Convs[0]; v.Source != "qq" || v.Title != "虛構群" || !v.Group {
			t.Errorf("群組讀成 %q %q %v", v.Source, v.Title, v.Group)
		}
	}
	// 同一個聊天的兩份一起選，只算一次
	if lib, err := chat.Load([]string{b, z}, nil, nil); err != nil || len(lib.Convs) != 1 || len(lib.Convs[0].Msgs) != 1 {
		t.Errorf("同一份選兩次：%v", err)
	}
}

func TestExchangeBroken(t *testing.T) {
	dir := t.TempDir()
	drop(t, filepath.Join(dir, "manifest.json"), `{"format":"dixi-chat","version":"9.0","chats":[]}`)
	if _, err := chat.Load([]string{dir}, nil, nil); err == nil || err == chat.ErrNoChats {
		t.Errorf("比較新的格式要說清楚：%v", err)
	}
	// 壞掉一行，其他的還是要讀進來
	lib, err := chat.Load([]string{drop(t, filepath.Join(dir, "x", "a.jsonl"), oneLine+`{"id":"3","time":`+"\n")}, nil, nil)
	if err != nil || len(lib.Convs[0].Msgs) != 2 || lib.Bad == 0 {
		t.Errorf("%v %+v", err, lib)
	}
	// 別的 json 不能亂認
	if _, err := chat.Load([]string{drop(t, filepath.Join(dir, "y", "package.json"), `{"name":"x","messages":[]}`)}, nil, nil); err == nil {
		t.Error("不是聊天紀錄")
	} else if strings.Contains(err.Error(), dir) {
		t.Error("錯誤訊息有電腦路徑")
	}
	if got := chat.AppOf("Dixi-聊天紀錄-2026-01-01.zip"); got != "" {
		t.Error(got)
	}
}
