package core_test

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"dixi/internal/chat"
	"dixi/internal/core"
	"dixi/internal/store"
	"dixi/internal/tone"
	"dixi/internal/tonetest"
)

// stored 把資料庫裡的東西全部寫成一段字，拿來比兩份一不一樣。
func stored(t *testing.T, dir string) string {
	t.Helper()
	d, err := store.Open(filepath.Join(dir, "dixi.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var out []string
	if err := d.Full(func(c *chat.Conv) bool {
		who := slices.Clone(c.People)
		slices.Sort(who)
		out = append(out, fmt.Sprintf("%s|%s|%s|%s|%s|%s|%q", c.ID, c.Type, c.Title, c.Channel, c.Folder, c.JSON, who))
		return true
	}, func(c *chat.Conv, m chat.Msg) error {
		out = append(out, fmt.Sprintf("%s|%s|%d|%s|%s|%d|%v|%s", c.ID, m.More.ID, m.T, m.Who, m.Text, m.Kind, m.Lone, m.More.JSON))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	ps, err := d.People()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ps {
		out = append(out, fmt.Sprintf("人|%s|%v|%s|%d|%d", p.Name, p.Room, p.Relation, p.Msgs, p.Alone))
	}
	slices.Sort(out)
	return strings.Join(out, "\n")
}

func firstDiff(a, b string) string {
	x, y := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := range min(len(x), len(y)) {
		if x[i] != y[i] {
			return x[i] + "\n" + y[i]
		}
	}
	return fmt.Sprintf("%d 列、%d 列", len(x), len(y))
}

// 資料包和 DiscordChatExporter 不管誰先匯入、還是一起匯入，結果都要一模一樣；再匯入一次不會多出東西。
func TestPackageOrder(t *testing.T) {
	var want, stats string
	for i, order := range [][][]string{{{"package.zip"}, {"discord-direct"}}, {{"discord-direct"}, {"package.zip"}}, {{"discord-direct", "package.zip"}}, {{"package.zip", "discord-direct"}}} {
		c, src := setup(t)
		if err := tonetest.WriteDirect(src, time.Date(2025, 8, 1, 0, 0, 0, 0, time.UTC), nil, 0, false); err != nil {
			t.Fatal(err)
		}
		if err := tonetest.WritePackage(src, tonetest.Pack{}); err != nil {
			t.Fatal(err)
		}
		leftServer(t, src)
		ig := []string{filepath.Join(src, "instagram-test")}
		if _, err := c.Import(ig, nil); err != nil {
			t.Fatal(err)
		}
		all := ig
		put := func() (n int) {
			for _, names := range order {
				var ps []string
				for _, x := range names {
					ps = append(ps, filepath.Join(src, x))
				}
				all = append(all, ps...)
				got, err := c.Import(ps, nil)
				if err != nil {
					t.Fatal(err)
				}
				n += got.Added
			}
			return n
		}
		put()
		if n := put(); n != 0 {
			t.Errorf("%v 再匯入一次多了 %d 則", order, n)
		}
		r, err := c.Analyze(&core.State{Paths: all})
		if err != nil {
			t.Fatal(err)
		}
		if r.Me["discord"] == "" {
			t.Errorf("%v 還要問哪個是你", order)
		}
		c.Close()
		got := stored(t, c.Dir)
		b, _ := json.MarshalIndent(r.Stats, "", " ")
		b = regexp.MustCompile(`"w": \d+`).ReplaceAllFunc(b, func(x []byte) []byte { // 這是名單上的第幾個，名單照匯入的先後排
			k, _ := strconv.Atoi(string(x[5:]))
			return []byte(r.DotNames[k])
		})
		if i == 0 {
			want, stats = got, string(b)
			continue
		}
		if strings.Contains(got, "discord:?") {
			t.Errorf("%v 退出的伺服器沒有對回真的編號", order)
		}
		if got != want {
			t.Errorf("%v 存的東西不一樣：\n%s", order, firstDiff(want, got))
		}
		if string(b) != stats {
			t.Errorf("%v 算出來的不一樣：\n%s", order, firstDiff(stats, string(b)))
		}
	}
	if strings.Count(want, "|第 1 句話|") != 4 {
		t.Errorf("同一則要只算一次")
	}
}

// leftServer 多寫一份 DiscordChatExporter 的檔案：資料包裡不知道編號的那個伺服器，這裡有真的編號。
func leftServer(t *testing.T, src string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(src, "discord-direct", tonetest.PackHall+".json"))
	if err != nil {
		t.Fatal(err)
	}
	s := strings.NewReplacer("300000000000000001", "300000000000000002", "海洋館", "放映室", tonetest.PackHall, tonetest.PackLeft, "大廳", "電影", "13003", "13015").Replace(string(b))
	if err := os.WriteFile(filepath.Join(src, "discord-direct", "left.json"), []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

// 以前的資料庫沒有 lone 這一欄，打開後要補上，匯入資料包也要正常。
func TestPackageOldDatabase(t *testing.T) {
	c, src := setup(t)
	if err := tonetest.WritePackage(src, tonetest.Pack{}); err != nil {
		t.Fatal(err)
	}
	ig, pack := filepath.Join(src, "instagram-test"), filepath.Join(src, "package.zip")
	if _, err := c.Import([]string{ig}, nil); err != nil {
		t.Fatal(err)
	}
	c.Close()
	was := stored(t, c.Dir)
	db, err := sql.Open("sqlite", filepath.Join(c.Dir, "dixi.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("ALTER TABLE messages DROP COLUMN lone"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if c, err = core.Open(c.Dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	if _, err := c.Analyze(&core.State{Paths: []string{ig}}); err != nil {
		t.Fatal(err)
	}
	c.Close()
	if now := stored(t, c.Dir); now != was {
		t.Errorf("升級後不一樣：\n%s", firstDiff(was, now))
	}
	got, err := c.Import([]string{pack}, nil)
	if err != nil || got.Added == 0 {
		t.Errorf("升級後匯入：%+v %v", got, err)
	}
}

// 只有你說的話，只能算用字和你說了幾則；多久回、誰先開口、像不像、連傳、給 AI 的對話都不能用。
func TestPackageStats(t *testing.T) {
	c, src := setup(t)
	if err := tonetest.WriteDirect(src, time.Date(2025, 8, 1, 0, 0, 0, 0, time.UTC), nil, 0, false); err != nil {
		t.Fatal(err)
	}
	if err := tonetest.WritePackage(src, tonetest.Pack{}); err != nil {
		t.Fatal(err)
	}
	pack := []string{filepath.Join(src, "package.zip")}
	if _, err := c.Import(pack, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Analyze(&core.State{Paths: pack}); err == nil || !strings.Contains(err.Error(), "只有你說的話") {
		t.Errorf("只有資料包時要說清楚：%v", err)
	}
	ig := []string{filepath.Join(src, "instagram-test")}
	if _, err := c.Import(ig, nil); err != nil {
		t.Fatal(err)
	}
	r, err := c.Analyze(&core.State{Paths: append(ig, pack...)})
	if err != nil {
		t.Fatal(err)
	}
	p := room(t, r, "green_tea")
	if p.Mine != 300 || p.Alone != 300 || !p.OnlyMe() || p.Wait != -1 || p.Start != -1 || p.Burst != 0 || p.Mate.Alike != -1 || len(p.Mate.Theirs)+len(p.Mate.Diffs) != 0 {
		t.Errorf("只有你說的話：%+v", p)
	}
	sea := room(t, r, "海洋館")
	if sea.Rank != 0 || len(sea.Talk) != 0 || !sea.OnlyMe() || sea.Share() != 0 {
		t.Errorf("伺服器不能排誰話最多：%+v", sea.RoomInfo)
	}
	for _, e := range r.Examples {
		if strings.HasPrefix(e.PartnerID, "discord") || e.Partner == "green_tea" || e.Partner == "海洋館" {
			t.Errorf("給 AI 的對話裡有只有你說的話：%s", e.Partner)
		}
	}
	// 跟沒有匯入資料包的時候比，有來有往才算得出來的都不能變
	c2, src2 := setup(t)
	ig2 := []string{filepath.Join(src2, "instagram-test")}
	if _, err := c2.Import(ig2, nil); err != nil {
		t.Fatal(err)
	}
	was, err := c2.Analyze(&core.State{Paths: ig2})
	if err != nil {
		t.Fatal(err)
	}
	pick := func(r *tone.Result) string {
		b, _ := json.Marshal([]any{r.Stats.Burst, r.Stats.Reply, r.Stats.WaitMe, r.Stats.WaitOthers, r.Stats.AskMe, r.Stats.Openers, r.Usable, len(r.Examples)})
		return string(b)
	}
	if a, b := pick(was), pick(r); a != b {
		t.Errorf("一來一往的統計變了：\n%s\n%s", a, b)
	}
	if r.Stats.Total <= was.Stats.Total {
		t.Errorf("你說的話要算進去：%d、%d", was.Stats.Total, r.Stats.Total)
	}
	j, err := c.Journey("", p.ID)
	if err != nil || j != nil {
		t.Errorf("只有你說的話，沒有你們兩個的從頭到現在：%+v %v", j, err)
	}

	// 後來拿到有對方的那份，就換成真的
	dc := []string{filepath.Join(src, "discord-direct")}
	if _, err := c.Import(dc, nil); err != nil {
		t.Fatal(err)
	}
	if r, err = c.Analyze(&core.State{Paths: slices.Concat(ig, pack, dc)}); err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(r.Stats.People, func(p tone.Person) bool { return !p.Room && p.Source == "discord" && p.Theirs > 0 })
	if i < 0 {
		t.Fatal("一對一沒有對方的話")
	}
	if p := r.Stats.People[i]; p.Alone != 90 || p.Mine-p.Alone > 30 || p.OnlyMe() {
		t.Errorf("混在一起的一對一：你 %d 則，其中 %d 則只有你，對方 %d 則", p.Mine, p.Alone, p.Theirs)
	}
}
