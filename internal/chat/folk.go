package chat

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Account 是平台上的一個帳號，平台有給編號的才有。
type Account struct {
	Source, ID string
	Name       string // 最近的名字，寫法跟 Msg.Who 一樣
	Seen       int64  // 什麼時候的名字，比較舊的檔案後來才匯入也不會改回去
	JSON       string // dixi-chat 格式的一個人裡，這裡沒有的部分，跟 More.JSON 一樣的用法
}

// Folk 用帳號編號認人：改名還是同一個人，同名也不會混在一起。
//
// 統計和畫面都用名字分人，所以這裡給每個帳號一個不會重複的名字，換掉訊息上當時的名字。
// 沒有編號的平台完全不會動到。空的 Folk（nil）也可以用。
type Folk struct {
	list  []*Account // 照加進來的順序，同名時先來的不用加數字
	at    map[[2]string]*Account
	used  map[[2]string][]*Account // 誰用過這個名字
	label map[*Account]string
	by    map[[2]string]*Account // 現在的名字是誰
}

// Add 加進一個帳號，已經有的就留比較新的資料。
func (f *Folk) Add(a Account) {
	if f.at == nil {
		f.at, f.used = map[[2]string]*Account{}, map[[2]string][]*Account{}
	}
	k := [2]string{a.Source, a.ID}
	old := f.at[k]
	switch {
	case old == nil:
		old = &a
		f.at[k] = old
		f.list = append(f.list, old)
	case a.Seen >= old.Seen:
		a.JSON = cmp.Or(a.JSON, old.JSON)
		*old = a
	}
	f.label = nil
	f.Called(a.Source, a.ID, a.Name)
}

// Called 記得這個帳號用過這個名字。
func (f *Folk) Called(source, id, name string) {
	a, k := f.at[[2]string{source, id}], [2]string{source, name}
	if a != nil && name != "" && !slices.Contains(f.used[k], a) {
		f.used[k] = append(f.used[k], a)
	}
}

// List 是所有帳號。
func (f *Folk) List() (out []Account) {
	if f != nil {
		for _, a := range f.list {
			out = append(out, *a)
		}
	}
	return out
}

// Names 是所有帳號用過的名字。
func (f *Folk) Names() (out []string) {
	if f != nil {
		for k := range f.used {
			out = append(out, k[1])
		}
	}
	return out
}

func (f *Folk) labels() {
	if f.label != nil {
		return
	}
	f.label, f.by = map[*Account]string{}, map[[2]string]*Account{}
	for _, a := range f.list {
		name := cmp.Or(a.Name, a.ID)
		for n, base := 2, name; f.by[[2]string{a.Source, name}] != nil; n++ {
			name = fmt.Sprintf("%s（%d）", base, n)
		}
		f.label[a], f.by[[2]string{a.Source, name}] = name, a
	}
}

// Name 是這個帳號現在的名字，沒有這個帳號就是空的。
func (f *Folk) Name(source, id string) string {
	if f == nil || f.at[[2]string{source, id}] == nil {
		return ""
	}
	f.labels()
	return f.label[f.at[[2]string{source, id}]]
}

// Now 把以前的名字換成現在的。認不出是誰，或兩個帳號都用過，就原樣還回去。
func (f *Folk) Now(source, name string) string {
	if f == nil || len(f.list) == 0 {
		return name
	}
	f.labels()
	k := [2]string{source, name}
	if f.by[k] == nil && len(f.used[k]) == 1 {
		return f.label[f.used[k][0]]
	}
	return name
}

// ID 是現在叫這個名字的帳號編號，沒有就是空的。
func (f *Folk) ID(source, name string) string {
	if f != nil && len(f.list) > 0 {
		f.labels()
		if a := f.by[[2]string{source, name}]; a != nil {
			return a.ID
		}
	}
	return ""
}

const idMark = "\x00"

// ByID 是用帳號編號指定「你」，可以放在 Settle 的 me 裡。
func ByID(id string) string { return idMark + id }

// Pick 看設定裡選的「你」現在叫什麼名字。
func (f *Folk) Pick(source, me string) string { return f.pick(source, me) }

// pick 看使用者選的「你」現在叫什麼名字。
func (f *Folk) pick(source, me string) string {
	if id, ok := strings.CutPrefix(me, idMark); ok {
		return f.Name(source, id)
	}
	return f.Now(source, me)
}

// settle 把一個對話裡的名字都換成現在的。做兩次也不會錯。
func (f *Folk) settle(c *Conv) {
	if f == nil || len(f.list) == 0 {
		return
	}
	for i := range c.Msgs {
		if m := &c.Msgs[i]; m.More != nil && m.More.By != "" {
			m.More.As = cmp.Or(m.More.As, m.Who)
			m.Who = f.Call(c, m.More.By, m.More.As)
		}
	}
	seen := map[string]bool{}
	people := make([]string, 0, len(c.People))
	for _, p := range c.People {
		if p = f.Now(c.Source, p); p == "" || !seen[p] {
			seen[p] = true
			people = append(people, p)
		}
	}
	c.People = people
}

// Call 回傳這個帳號現在的名字，並記得在這個對話裡寫的是 as：同一個人在不同的伺服器可以有不同的暱稱。
// 照時間由舊到新呼叫，留最後的。沒有這個帳號就是 as。
func (f *Folk) Call(c *Conv, id, as string) string {
	who := f.Name(c.Source, id)
	switch {
	case who == "":
		return as
	case as != who && as != f.at[[2]string{c.Source, id}].Name: // 只差同名的數字，要留著才分得出來
		if c.nicks == nil {
			c.nicks = map[string]string{}
		}
		c.nicks[who] = as
	case c.nicks != nil:
		delete(c.nicks, who)
	}
	return who
}
