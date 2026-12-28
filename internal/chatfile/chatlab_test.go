package chatfile

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const labHead = `"chatlab":{"version":"0.0.2","exportedAt":1703001600,"generator":"g","description":"說明","new":1},
"meta":{"name":"交流群","platform":"wechat","type":"group","groupId":"38988428513","groupAvatar":"data:image/png;base64,AA","ownerId":"abc123","tz":"x"}`

var labMembers = []string{
	`{"platformId":"abc123","accountName":"張三","groupNickname":"群主-張三","aliases":["老張","三哥"],"avatar":"data:x","roles":[{"id":"owner"},{"id":"tech","name":"技術組"}],"level":9}`,
	`{"platformId":"def456","accountName":"李四","aliases":["小李"],"roles":[{"id":"admin"}]}`,
}

func labMessages() (out []string) {
	for i, k := range []int{0, 1, 2, 3, 4, 5, 7, 8, 20, 21, 22, 23, 24, 25, 26, 27, 80, 81, 99, 42} {
		content := `"內容"`
		if i%3 == 1 {
			content = "null"
		}
		out = append(out, fmt.Sprintf(`{"platformMessageId":"m%d","sender":"abc123","accountName":"張三","groupNickname":"群主-張三","timestamp":%d,"type":%d,"content":%s}`, i, 1703001600+i, k, content))
	}
	return append(out,
		`{"platformMessageId":"r1","sender":"def456","accountName":"當時的李四","groupNickname":"當時的暱稱","timestamp":1703002000,"type":25,"content":"收到","replyToMessageId":"m0","likes":[1,2]}`,
		`{"platformMessageId":"r2","sender":"def456","accountName":"李四","timestamp":1703002001,"type":0,"content":"種類寫文字但有回覆","replyToMessageId":"m0"}`,
		`{"sender":"ghi789","accountName":"不在名單","timestamp":1703002002,"type":0,"content":""}`)
}

func labJSON() string {
	return "{" + labHead + `,"more":{"k":7391827364518273645},"members":[` + strings.Join(labMembers, ",\n") + `],
"messages":[` + strings.Join(labMessages(), ",\n") + "]}"
}

func labJSONL() string {
	out := []string{"# 備註", `{"_type":"header",` + strings.ReplaceAll(labHead, "\n", "") + `,"more":{"k":7391827364518273645}}`}
	for _, m := range labMembers {
		out = append(out, `{"_type":"member",`+m[1:])
	}
	for _, m := range labMessages() {
		out = append(out, `{"_type":"message",`+m[1:])
	}
	return strings.Join(out, "\n") + "\n"
}

func toLab(t testing.TB, a *Archive, dest string) *ChatLabPlan {
	t.Helper()
	c := a.Chats()[0]
	people, _, err := PeopleMap(bg, a)
	if err != nil {
		t.Fatal(err)
	}
	msgs := a.Read(bg, c.ID).All()
	plan, err := PlanChatLab(bg, c, people, msgs)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteChatLab(bg, dest, plan, msgs, ChatLabOptions{Exported: a.Manifest().Exported, Generator: a.Manifest().Generator, Replace: true}); err != nil {
		t.Fatal(err)
	}
	return plan
}

// ChatLab → 我們 → 資料夾 → ChatLab，一個欄位都不能少。
func TestChatLabRoundTrip(t *testing.T) {
	dir := t.TempDir()
	for ext, body := range map[string]string{".json": labJSON(), ".jsonl": labJSONL()} {
		a := open(t, write(t, filepath.Join(dir, "in"+ext), body))
		if !a.ChatLab() {
			t.Fatal("沒有認出 ChatLab")
		}
		if r, err := a.Validate(bg); err != nil || !r.OK() || r.Messages != 23 {
			t.Error(ext, err, r.Issues.List)
		}
		mid := filepath.Join(dir, "mid"+ext+".zip")
		if is, err := Copy(bg, a, mid, false); err != nil || is.Errors > 0 {
			t.Fatal(err, is.List)
		}
		b := open(t, mid)
		if r, err := b.Validate(bg); err != nil || r.Messages != 23 {
			t.Error(err, r.Issues.List)
		} else if len(r.Issues.List) != 2 { // 不在共同清單的種類 42，和最後那則空的
			t.Error(r.Issues.List)
		}
		for _, out := range []string{"out.json", "out.jsonl"} {
			dest := filepath.Join(dir, out)
			plan := toLab(t, b, dest)
			if len(plan.Losses) > 0 {
				t.Errorf("ChatLab 來的不該少東西：%+v", plan.Losses)
			}
			compareLab(t, open(t, dest), a, dest)
		}
	}
}

func compareLab(t *testing.T, got, want *Archive, dest string) {
	t.Helper()
	if g, w := got.Chats()[0].ID, want.Chats()[0].ID; g != w {
		t.Error("聊天編號變了", g, w)
	}
	body, _ := os.ReadFile(dest)
	var doc struct {
		clHeader `json:",embed"`
		Members  []map[string]any `json:"members"`
		Messages []map[string]any `json:"messages"`
	}
	text := string(body)
	if strings.HasSuffix(dest, ".jsonl") {
		lines := strings.Split(strings.TrimSpace(text), "\n")
		var mem, msg []string
		for _, l := range lines[1:] {
			if strings.HasPrefix(l, `{"_type":"member"`) {
				mem = append(mem, l)
			} else {
				msg = append(msg, l)
			}
		}
		text = lines[0][:len(lines[0])-1] + `,"members":[` + strings.Join(mem, ",") + `],"messages":[` + strings.Join(msg, ",") + "]}"
	}
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, `7391827364518273645`) || doc.Chatlab.Description != "說明" || string(doc.Chatlab.Unknown) != `{"new":1}` ||
		string(doc.Meta.Unknown) != `{"tz":"x"}` || doc.Meta.GroupID != "38988428513" || doc.Meta.OwnerID != "abc123" || doc.Meta.GroupAvatar == "" || doc.Chatlab.ExportedAt != 1703001600 {
		t.Errorf("檔案頭少了東西：%+v", doc.clHeader)
	}
	has := func(what string, got map[string]any, want string) {
		var w map[string]any
		json.Unmarshal([]byte(want), &w)
		for k, v := range w {
			if fmt.Sprint(got[k]) != fmt.Sprint(v) {
				t.Errorf("%s 的 %s：%v，原本 %v", what, k, got[k], v)
			}
		}
	}
	for i, m := range labMembers {
		has(fmt.Sprintf("成員 %d", i), doc.Members[i], m)
	}
	for i, m := range labMessages() {
		has(fmt.Sprintf("訊息 %d", i), doc.Messages[i], m)
	}
}

func TestChatLabLosses(t *testing.T) {
	sets, _ := docExamples(t)
	a, err := Open(bg, sets["full"], Limits{})
	if err != nil {
		t.Fatal(err)
	}
	people, _, _ := PeopleMap(bg, a)
	want := map[string]string{
		"wechat-1": "money", "qq-1": "forward", "line-1": "media extra precision chat", "telegram-1": "parts media quote reactions extra",
		"whatsapp-1": "poll other expires person chat media", "discord-1": "origin mentions reactions subsecond extra person chat", "slack-1": "thread edited subsecond extra chat",
	}
	dir := t.TempDir()
	for _, c := range a.Chats() {
		codes, ok := want[c.ID]
		if !ok {
			continue
		}
		msgs := a.Read(bg, c.ID).All()
		plan, err := PlanChatLab(bg, c, people, msgs)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, l := range plan.Losses {
			got = append(got, l.Code)
			if l.Count == 0 || l.Text == "" {
				t.Error("少了說明或數量", l)
			}
		}
		for _, code := range strings.Fields(codes) {
			if !slices.Contains(got, code) {
				t.Errorf("%s 沒有說會少掉 %s：%v", c.ID, code, got)
			}
		}
		// 寫出去，再匯入時要認得是同一個聊天。
		for _, ext := range []string{".json", ".jsonl"} {
			dest := filepath.Join(dir, c.ID+ext)
			if err := WriteChatLab(bg, dest, plan, msgs, ChatLabOptions{}); err != nil {
				t.Fatal(err)
			}
			first, _ := os.ReadFile(dest)
			if err := WriteChatLab(bg, dest, plan, msgs, ChatLabOptions{Replace: true}); err != nil {
				t.Fatal(err)
			}
			if second, _ := os.ReadFile(dest); string(first) != string(second) {
				t.Error("寫兩次不一樣")
			}
			if c.ID == "qq-1" && !strings.Contains(string(first), `路人甲：吃火鍋嗎\n路人乙：[聊天記錄] 上次的\n　路人丙：上次吃過了`) {
				t.Error("合併轉發沒有攤平")
			}
			b := open(t, dest)
			if r, _ := b.Validate(bg); !r.OK() || r.Messages != 1 {
				t.Error(c.ID, r.Issues.List)
			}
			back, _, _ := PeopleMap(bg, b)
			if m := KeyOf(c, people).Match(KeyOf(b.Chats()[0], back)); c.Kind == "direct" && len(c.Members) == 0 && m == Different || c.Kind != "direct" && m != Same {
				t.Errorf("%s 再匯入認不得：%v", c.ID, m)
			}
		}
	}
	if left, _ := os.ReadDir(dir); len(left) != 14 {
		t.Error("留下了暫存檔")
	}
}

func labPrivate(owner, name string, ids ...string) string {
	var mem []string
	for _, id := range ids {
		mem = append(mem, fmt.Sprintf(`{"platformId":"%s","accountName":"名字%s"}`, id, id))
	}
	return fmt.Sprintf(`{"chatlab":{"version":"0.0.2","exportedAt":1},"meta":{"name":"%s","platform":"qq","type":"private"%s},"members":[%s],"messages":[{"sender":"%s","accountName":"名字%s","timestamp":1703001600,"type":0,"content":"x"}]}`,
		name, owner, strings.Join(mem, ","), ids[0], ids[0])
}

func TestChatLabPrivateIdentity(t *testing.T) {
	dir := t.TempDir()
	key := func(i int, body string) ChatKey {
		a := open(t, write(t, filepath.Join(dir, fmt.Sprintf("%d.json", i)), body))
		people, _, _ := PeopleMap(bg, a)
		k := KeyOf(a.Chats()[0], people)
		if k.Sure() && k.ID() != a.Chats()[0].ID {
			t.Error("KeyOf 跟匯入時算的編號不同")
		}
		return k
	}
	base := key(1, labPrivate(`,"ownerId":"1"`, "與小明的對話", "1", "2"))
	if m := base.Match(key(2, labPrivate("", "換了名稱", "2", "1"))); m != Same {
		t.Error("換名稱、換順序、沒寫 ownerId 就不認得", m)
	}
	if m := base.Match(key(3, labPrivate(`,"ownerId":"1"`, "與小明的對話", "1", "3"))); m != Different {
		t.Error("名稱一樣但不同人", m)
	}
	if m := base.Match(key(4, labPrivate("", "x", "2"))); m != Maybe {
		t.Error("只看得到一個人時應該是可能", m)
	}
	// 拿名字當編號：不能確定，而且兩個聊天的同名不能算同一個人。
	named := func(chat string) string {
		return strings.ReplaceAll(labPrivate("", chat, "小明", "我"), "名字", "")
	}
	a, b := key(5, named("聊天甲")), key(6, named("聊天乙"))
	if a.Sure() || a.Match(b) != Different || a.Match(key(7, named("聊天甲"))) != Maybe {
		t.Error("只有名字的時候判斷不對")
	}
	x, y := open(t, filepath.Join(dir, "5.json")), open(t, filepath.Join(dir, "6.json"))
	if x.Chats()[0].Members[0].Person == y.Chats()[0].Members[0].Person {
		t.Error("不同聊天的同名被當成同一個人")
	}
}

func TestChatLabBroken(t *testing.T) {
	secret := "秘密內容"
	good := `{"sender":"1","accountName":"a","timestamp":1703001600,"type":0,"content":"ok"}`
	bad := []string{
		`{"sender":"1","accountName":"a","timestamp":"` + secret + `","type":0,"content":"x"}`,
		`{"sender":"1","accountName":"a","type":0,"content":"` + secret + `"}`,
		`{"sender":"1","accountName":"a","timestamp":-5,"type":0,"content":"x"}`,
		`{"sender":"1","accountName":"a","timestamp":1e300,"type":0,"content":"x"}`,
	}
	ms := `{"sender":12345678901234567890,"accountName":"a","timestamp":1703001600123,"type":0,"content":"毫秒"}`
	dir := t.TempDir()
	// messages 放在最前面也要能讀。
	body := `{"messages":[` + "\n" + strings.Join(append(slices.Clone(bad), good, ms), ",\n") + "\n" + `],"meta":{"name":"n","platform":"QQ","type":"group"},"chatlab":{"version":"0.0.2","exportedAt":1}}`
	a := open(t, write(t, filepath.Join(dir, "a.json"), body))
	s := a.Read(bg, a.Chats()[0].ID)
	var got []Message
	for m, err := range s.All() {
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, *m)
	}
	if len(got) != 2 || !got[1].Time.Equal(time.UnixMilli(1703001600123)) || a.Chats()[0].Platform != "qq" {
		t.Errorf("%+v", got)
	}
	people, _, _ := PeopleMap(bg, a)
	if p := people[got[1].From]; p == nil || p.IDs[0].Value != "12345678901234567890" {
		t.Error("數字編號失真了")
	}
	for i, x := range s.Issues.List {
		if strings.Contains(x.String(), secret) || x.Line != i+2 && i < 4 || x.Item != i+1 && i < 4 {
			t.Errorf("第 %d 個回報不對：%s", i, x)
		}
	}
	// 寫到一半就斷掉。
	a = open(t, write(t, filepath.Join(dir, "b.json"), `{"chatlab":{"version":"0.0.2","exportedAt":1},"meta":{"name":"n","platform":"qq","type":"group"},"members":[],"messages":[`+good+","+good+`,{"sen`))
	n, failed := 0, false
	for _, err := range a.Read(bg, a.Chats()[0].ID).All() {
		if err != nil {
			failed = true
		} else {
			n++
		}
	}
	if n != 2 || !failed {
		t.Error("斷掉的檔案", n, failed)
	}
	for _, body := range []string{"", "{", "[]", `{"a":1}`, "null", strings.Repeat("[", 100000)} {
		if _, err := OpenPath(bg, write(t, filepath.Join(dir, "c.json"), body), Limits{}); !errors.Is(err, ErrFormat) {
			t.Errorf("%.20q 應該說看不懂：%v", body, err)
		}
	}
	// 一則大得離譜：不會整個吃進記憶體。
	huge := `{"chatlab":{"version":"0.0.2","exportedAt":1},"meta":{"name":"n","platform":"qq","type":"group"},"members":[{"platformId":"1","accountName":"a"}],"messages":[` + good + `,{"content":"` + strings.Repeat("a", 30<<20) + `"}]}`
	a = open(t, write(t, filepath.Join(dir, "d.json"), huge))
	var last error
	for _, err := range a.Read(bg, a.Chats()[0].ID).All() {
		last = err
	}
	if last == nil {
		t.Error("超大的一則沒有擋下來")
	}
}
