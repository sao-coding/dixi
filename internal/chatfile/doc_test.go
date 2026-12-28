package chatfile

import (
	"context"
	"encoding/json/jsontext"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

var fence = regexp.MustCompile("(?ms)^```(jsonl?) (\\S+)\r?\n(.*?)^```")

func readDoc(t testing.TB) string {
	b, err := os.ReadFile("../../docs/format.md")
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

// docExamples 把文件裡的範例變成一個個資料夾，message 是單獨的訊息。
func docExamples(t testing.TB) (sets map[string]fstest.MapFS, messages []string) {
	sets = map[string]fstest.MapFS{}
	for _, m := range fence.FindAllStringSubmatch(readDoc(t), -1) {
		if m[2] == "message" {
			v := jsontext.Value(m[3])
			if err := v.Compact(); err != nil {
				t.Fatalf("範例不是 JSON：%v\n%s", err, m[3])
			}
			messages = append(messages, string(v))
			continue
		}
		set, file, _ := strings.Cut(m[2], "/")
		if sets[set] == nil {
			sets[set] = fstest.MapFS{}
		}
		sets[set][file] = &fstest.MapFile{Data: []byte(m[3])}
	}
	return sets, messages
}

func TestDocExamples(t *testing.T) {
	sets, messages := docExamples(t)
	if len(sets) != 2 || len(messages) < 8 {
		t.Fatalf("範例少了：%d 組、%d 則", len(sets), len(messages))
	}
	for name, fsys := range sets {
		a, err := Open(context.Background(), fsys, Limits{})
		if err != nil {
			t.Fatal(name, err)
		}
		r, err := a.Validate(context.Background())
		if err != nil || r.Issues.Errors+r.Issues.Warns > 0 {
			t.Errorf("%s：%v %v", name, err, r.Issues.List)
		}
		if name == "full" {
			var got []string
			for _, c := range a.Chats() {
				if n := len(collect(t, a, c.ID)); n > 0 {
					got = append(got, c.Platform)
				}
			}
			want := []string{"wechat", "qq", "line", "telegram", "whatsapp", "discord", "slack"}
			if !slices.Equal(got, want) || r.Messages != 7 {
				t.Errorf("七個平台各一則：%v", got)
			}
		}
	}
	one := fstest.MapFS{}
	for i, m := range messages {
		one[fmt.Sprintf("chats/x%d.jsonl", i)] = &fstest.MapFile{Data: []byte(m)}
	}
	a, err := Open(context.Background(), one, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	r, _ := a.Validate(context.Background())
	if r.Messages != len(messages) || r.Issues.Errors+r.Issues.Warns != 1 { // 只有「沒有 manifest」
		t.Errorf("單獨的範例：%d 則 %v", r.Messages, r.Issues.List)
	}
}

// 文件的欄位表要跟程式的型別一模一樣，多一個少一個都不行。
func TestDocFields(t *testing.T) {
	doc := readDoc(t)
	row := regexp.MustCompile("(?m)^\\| `([a-z0-9_]+)` \\| (?:是)? ?\\|")
	for title, v := range map[string]any{
		"## manifest.json": Manifest{}, "### 聊天\n": Chat{}, "### 缺了什麼": Missing{}, "### 成員": Member{},
		"## people.jsonl": Person{}, "### 平台編號": Identifier{}, "## 訊息\n": Message{}, "### as": As{}, "### reply_to": Reply{},
		"### forwarded_from": Origin{}, "### event": Event{}, "### mentions": Mention{}, "### reactions": Reaction{},
		"### edited": Change{}, "所有欄位：": Part{},
	} {
		_, rest, ok := strings.Cut(doc, "\n"+title)
		if !ok {
			t.Errorf("文件沒有這一段：%s", title)
			continue
		}
		if i := strings.Index(rest, "\n#"); i >= 0 {
			rest = rest[:i]
		}
		var got, want []string
		for _, m := range row.FindAllStringSubmatch(rest, -1) {
			got = append(got, m[1])
		}
		for f := range reflect.TypeOf(v).Fields() {
			if n, _, _ := strings.Cut(f.Tag.Get("json"), ","); n != "" {
				want = append(want, n)
			}
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s 對不上\n文件 %v\n程式 %v", strings.TrimSpace(title), got, want)
		}
	}
	for _, list := range [][]string{Platforms, ChatKinds, PersonTypes, PartTypes, EventTypes, MoneyKinds, MentionTypes, ReplyTypes, Precisions, MissingTypes} {
		for _, v := range list {
			if !strings.Contains(doc, "`"+v+"`") {
				t.Errorf("文件沒有寫到 %s", v)
			}
		}
	}
}

func collect(t testing.TB, a *Archive, id string) (out []Message) {
	t.Helper()
	for m, err := range a.Read(context.Background(), id).All() {
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, *m)
	}
	return out
}

var at = time.Date(2026, 12, 20, 13, 14, 5, 0, time.UTC)
