package chatfile

import (
	"archive/zip"
	"bytes"
	"encoding/json/v2"
	"io"
	"testing"
	"time"
)

// 不管給什麼內容都不能當掉，而且讀得進來的東西寫出去再讀要一模一樣。
var small = Limits{Line: 4096, Depth: 40, Objects: 200, Forward: 4, Manifest: 8192, Chats: 20, File: 1 << 20}

func FuzzMessage(f *testing.F) {
	_, messages := docExamples(f)
	for _, m := range messages {
		f.Add([]byte(m))
	}
	f.Add([]byte(strange["chats/c1.jsonl"]))
	f.Add([]byte(`{"time":"2026-12-20T13:14:05Z","text":"\ud83d\u0000","id":"1"}` + "\n" + `{"time":"2026-12-20T13:14:05Z","id":"1"}`))
	f.Fuzz(func(t *testing.T, body []byte) {
		a, err := Open(bg, mapFS(map[string]string{"chats/x.jsonl": string(body)}), small)
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		n := 0
		for m, err := range a.Read(bg, "x").All() {
			if err != nil {
				return
			}
			if m.Time.IsZero() || !saneTime(m.Time) {
				t.Fatal("怪時間跑出來了")
			}
			b, err := json.Marshal(m, writeOptions)
			if err != nil {
				t.Fatal(err)
			}
			out.Write(b)
			out.WriteByte('\n')
			n++
		}
		big := small
		big.Line *= 8 // 轉義之後可能比較長
		b, _ := Open(bg, mapFS(map[string]string{"chats/x.jsonl": out.String()}), big)
		var again bytes.Buffer
		for m, err := range b.Read(bg, "x").All() {
			if err != nil {
				t.Fatal(err)
			}
			x, _ := json.Marshal(m, writeOptions)
			again.Write(x)
			again.WriteByte('\n')
			n--
		}
		if n != 0 || !bytes.Equal(again.Bytes(), out.Bytes()) {
			t.Fatalf("寫出去再讀不一樣\n%s\n%s", out.Bytes(), again.Bytes())
		}
	})
}

func FuzzManifest(f *testing.F) {
	sets, _ := docExamples(f)
	f.Add(sets["full"]["manifest.json"].Data, sets["full"]["people.jsonl"].Data)
	f.Add([]byte(strange["manifest.json"]), []byte(strange["people.jsonl"]))
	f.Fuzz(func(t *testing.T, man, people []byte) {
		a, err := Open(bg, mapFS(map[string]string{"manifest.json": string(man), "people.jsonl": string(people), "chats/x.jsonl": okLine}), small)
		if err != nil {
			return
		}
		if _, err := a.Validate(bg); err != nil {
			t.Fatal(err)
		}
		for _, c := range a.Chats() {
			if c.ID == "" {
				t.Fatal("空的聊天編號")
			}
		}
	})
}

func FuzzChatLab(f *testing.F) {
	f.Add([]byte(labJSON()), false)
	f.Add([]byte(labJSONL()), true)
	f.Add([]byte(labPrivate("", "x", "1", "2")), false)
	f.Fuzz(func(t *testing.T, body []byte, jsonl bool) {
		name := "x.json"
		if jsonl {
			name = "x.jsonl"
		}
		a, err := openSingle(bg, name, func(string) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }, small.fill())
		if err != nil {
			return
		}
		if _, err := a.Validate(bg); err != nil {
			t.Fatal(err)
		}
		c := a.Chats()[0]
		people, _, _ := PeopleMap(bg, a)
		msgs := a.Read(bg, c.ID).All()
		plan, err := PlanChatLab(bg, c, people, msgs)
		if err != nil {
			return
		}
		for m := range msgs {
			if _, err := plan.message(m); err != nil {
				t.Fatal(err)
			}
		}
	})
}

func FuzzZip(f *testing.F) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, n := range []string{"manifest.json", "people.jsonl", "chats/c1.jsonl"} {
		w, _ := z.CreateHeader(&zip.FileHeader{Name: n, Modified: time.Unix(1e9, 0)})
		w.Write([]byte(strange[n]))
	}
	z.Close()
	f.Add(buf.Bytes())
	f.Fuzz(func(t *testing.T, body []byte) {
		z, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
		if err != nil || guardZip(z, int64(len(body)), small.fill()) != nil {
			return
		}
		a, err := Open(bg, z, small)
		if err != nil {
			return
		}
		a.Validate(bg)
	})
}
