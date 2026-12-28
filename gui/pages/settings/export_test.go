package settings

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"dixi/gui/guitest"
	"dixi/internal/chat"
	"dixi/internal/chatfile"
	"dixi/internal/store"
	"dixi/internal/tonetest"
)

// filled 是已經匯入各種平台的畫面，都是虛構的。
func filled(t *testing.T) *guitest.Rig {
	dir := t.TempDir()
	if err := errors.Join(tonetest.WriteFixture(dir), tonetest.WriteGroups(filepath.Join(dir, "g")), tonetest.WriteServers(filepath.Join(dir, "s")), tonetest.WriteSealed(filepath.Join(dir, "e")),
		tonetest.WriteLine(filepath.Join(dir, "l")), tonetest.WriteDirect(filepath.Join(dir, "d"), time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC), tonetest.Nicks{}, 3, true),
		tonetest.WritePackage(filepath.Join(dir, "p"), tonetest.Pack{})); err != nil {
		t.Fatal(err)
	}
	r := guitest.Start(t, dir)
	r.App.Analyze([]string{dir}, nil)
	r.Wait("分析完成", func() bool { return r.App.Busy.Peek() == "" && r.App.State.Peek().Result != nil })
	return r
}

// where 讓選位置的視窗直接回答。
func where(t *testing.T, to string) *atomic.Value {
	was, name := askWhere, &atomic.Value{}
	name.Store("")
	askWhere = func(n string, folder bool) (string, error) {
		defer name.Store(n)
		if to == "" {
			return "", nil
		}
		return filepath.Join(to, n), nil
	}
	t.Cleanup(func() { askWhere = was })
	return name
}

func valid(r *guitest.Rig, file string) *chatfile.Report {
	r.Helper()
	x, err := chatfile.Validate(r.Context(), file, chatfile.Limits{})
	if err != nil {
		r.Fatal(err)
	}
	if len(x.Issues.List) > 0 {
		r.Errorf("%s：%v", filepath.Base(file), x.Issues.List)
	}
	return x
}

// 從設定存出全部，再匯入回來不能多出東西。
func TestShareAll(t *testing.T) {
	r, to := filled(t), t.TempDir()
	ps := r.App.Folk.Peek()
	i := slices.IndexFunc(ps, func(p store.Person) bool { return !p.Room && p.Msgs > 50 })
	if err := r.App.Core.Tag(ps[i].ID, chat.Private); err != nil {
		t.Fatal(err)
	}
	if now, err := r.App.Core.People(); err != nil {
		t.Fatal(err)
	} else {
		r.App.Folk.Set(now)
	}
	r.App.Page.Set("settings")
	r.Win.Advance(300 * time.Millisecond)
	r.ScrollTo("把聊天紀錄存出去")
	r.Shot("80-share-settings")
	name := where(t, "")
	r.Click("把聊天紀錄存出去")
	r.See("存出所有聊天紀錄", "私密的也要存", "選位置，存出去")
	r.Shot("81-share")
	r.Click("選位置，存出去") // 沒有選位置就回到原本的畫面
	r.Wait("問要存在哪裡", func() bool { return name.Load() != "" })
	zip := name.Load().(string)
	if r.App.Share.Peek() == nil || !strings.HasSuffix(zip, ".zip") {
		t.Errorf("沒有選位置不應該關掉，建議的檔名是 %q", zip)
	}

	where(t, to)
	r.Click("選位置，存出去")
	r.Wait("存好", func() bool { return r.App.Share.Peek() == nil })
	if got := valid(r, filepath.Join(to, zip)); got.Messages == 0 || got.Messages != sumOf(r.App.Folk.Peek())-ps[i].Msgs {
		t.Errorf("存了 %d 則", got.Messages)
	}
	r.App.OpenShare(nil)
	r.Win.Advance(300 * time.Millisecond)
	r.Click("私密的也要存")
	all := filepath.Join(to, "all")
	os.Mkdir(all, 0o755)
	where(t, all)
	r.Click("選位置，存出去")
	r.Wait("存好", func() bool { return r.App.Share.Peek() == nil })
	if got := valid(r, filepath.Join(all, zip)); got.Messages != sumOf(r.App.Folk.Peek()) {
		t.Errorf("連私密的存了 %d 則", got.Messages)
	}
	was := sumOf(r.App.Folk.Peek())
	r.App.Analyze([]string{filepath.Join(all, zip)}, nil)
	r.Wait("匯入回來", func() bool { return r.App.Busy.Peek() == "" })
	if n := sumOf(r.App.Folk.Peek()); n != was {
		t.Errorf("匯入自己存的檔案，從 %d 則變成 %d 則", was, n)
	}
	if e := r.App.Err.Peek(); e != "" {
		t.Error(e)
	}
}

func sumOf(ps []store.Person) (n int) {
	for _, p := range ps {
		n += p.Msgs
	}
	return n
}

// 給 ChatLab 之前要先說會少掉什麼；好幾個聊天放資料夾，一個聊天是一個檔案。
func TestShareLab(t *testing.T) {
	r, to := filled(t), t.TempDir()
	name := where(t, to)
	r.App.OpenShare(nil)
	r.Win.Advance(300 * time.Millisecond)
	r.Click("給 ChatLab")
	r.Wait("算好", func() bool { return r.Win.HasText("存出去的檔案不會有這些") })
	r.Shot("82-share-lab")
	for _, x := range r.Win.Texts() {
		if strings.HasPrefix(x, "還有 ") && strings.HasSuffix(x, " 種") {
			r.Click(x)
			break
		}
	}
	r.Shot("82-share-lab-more")
	r.Click("選位置，存出去")
	r.Wait("存好", func() bool { return r.App.Share.Peek() == nil })
	folder := name.Load().(string)
	fs, _ := os.ReadDir(filepath.Join(to, folder))
	if len(fs) < 5 {
		t.Fatalf("只有 %d 個檔案", len(fs))
	}
	valid(r, filepath.Join(to, folder, fs[0].Name()))

	ps := r.App.Folk.Peek()
	p := ps[slices.IndexFunc(ps, func(p store.Person) bool { return !p.Room && p.Msgs > 50 && len(p.Accounts) == 1 })]
	r.App.OpenShare(&p)
	r.Win.Advance(300 * time.Millisecond)
	r.See("存出跟「" + p.Name + "」的聊天")
	if r.Win.HasText("私密的也要存") {
		t.Error("只存一個人，不用問別的私密的")
	}
	r.Shot("83-share-one")
	r.Click("給 ChatLab")
	r.Wait("算好", func() bool {
		return r.Win.HasText("存出去的檔案不會有這些") || r.Win.HasText("這些聊天全部放得下，不會少東西。")
	})
	r.Click("選位置，存出去")
	r.Wait("存好", func() bool { return r.App.Share.Peek() == nil })
	one := name.Load().(string)
	if !strings.HasSuffix(one, ".json") {
		t.Errorf("一個聊天要是一個檔案：%s", one)
	}
	if got := valid(r, filepath.Join(to, one)); got.Messages != p.Msgs {
		t.Errorf("存了 %d 則，應該是 %d", got.Messages, p.Msgs)
	}
}

// 伺服器和群組的「更多」也能存。
func TestShareRoom(t *testing.T) {
	r := filled(t)
	ps := r.App.Folk.Peek()
	p := ps[slices.IndexFunc(ps, func(p store.Person) bool { return len(p.Channels) > 0 })]
	p.Relation = chat.Private
	r.App.OpenShare(&p)
	r.Win.Advance(300 * time.Millisecond)
	r.See("存出「"+p.Name+"」這個伺服器", "這是你標成私密或整個不算的，平常不會存出去。")
	r.Shot("84-share-server")
	r.Click("取消")
	if r.App.Share.Peek() != nil {
		t.Error("取消沒有關掉")
	}
}
