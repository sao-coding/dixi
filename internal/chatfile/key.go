package chatfile

import (
	"encoding/json/v2"
	"regexp"
	"slices"
	"strings"
)

// ChatKey 用來認出「這是不是同一個聊天」。ChatLab 的一對一沒有聊天編號，所以用
// 雙方的帳號編號來認；換了聊天名稱、換了匯出工具都還是同一個。
type ChatKey struct {
	Platform string
	Kind     string   // direct 或 group
	Group    string   // 群組編號
	Me       string   // 自己的帳號編號，不知道就空白
	People   []string // 參與者的帳號編號；只有名字沒有編號時是空的
	Name     string   // 聊天名稱，沒有任何編號時才拿來猜
}

// Match 是兩個聊天比對的結果。
type Match int

const (
	Different Match = iota // 不同的聊天
	Maybe                  // 編號不夠，只能說可能是，要再看訊息有沒有重疊
	Same                   // 同一個聊天
)

func (k ChatKey) both() []string {
	p := slices.Clone(k.People)
	if k.Me != "" {
		p = append(p, k.Me)
	}
	p = slices.DeleteFunc(p, func(s string) bool { return s == "" })
	slices.Sort(p)
	return slices.Compact(p)
}

// Sure 說明編號夠不夠用來確定是哪個聊天。false 時 ID 只是用名稱算出來的。
func (k ChatKey) Sure() bool {
	return k.Kind == "group" && k.Group != "" || k.Kind == "direct" && len(k.both()) >= 2
}

var ourID = regexp.MustCompile(`^[a-z0-9]{1,24}-[0-9a-f]{24}$`)

// ID 是固定的聊天編號：同一個聊天不管匯入幾次都一樣，可以直接當檔名。
func (k ChatKey) ID() string {
	switch {
	case k.Kind == "group" && k.Group != "":
		if ourID.MatchString(k.Group) && strings.HasPrefix(k.Group, idPrefix(k.Platform)) {
			return k.Group // 本來就是 NewID 算出來的
		}
		return NewID(k.Platform, "group", k.Group)
	case k.Kind == "direct" && len(k.both()) > 0:
		return NewID(k.Platform, append([]string{"direct"}, k.both()...)...)
	}
	return NewID(k.Platform, "name", k.Kind, k.Name)
}

// Match 比對兩個聊天。
func (k ChatKey) Match(o ChatKey) Match {
	if k.Platform != o.Platform || k.Kind != o.Kind {
		return Different
	}
	if k.Kind == "group" && k.Group != "" && o.Group != "" {
		if k.ID() == o.ID() || k.Group == o.Group {
			return Same
		}
		return Different
	}
	if k.Kind == "direct" {
		a, b := k.both(), o.both()
		if k.Sure() && o.Sure() {
			if slices.Equal(a, b) {
				return Same
			}
			return Different
		}
		if len(a) > len(b) {
			a, b = b, a
		}
		if len(a) > 0 {
			for _, id := range a {
				if !slices.Contains(b, id) {
					return Different
				}
			}
			return Maybe // 有一份只看得到其中一個人
		}
	}
	if k.Name != "" && k.Name == o.Name {
		return Maybe
	}
	return Different
}

// KeyOf 算出一個聊天的 ChatKey。people 是帳號編號 → 帳號。
//
// 寫成 ChatLab 再讀回來，KeyOf 的結果會跟原本的 Match 成 Same。
func KeyOf(c Chat, people map[string]*Person) ChatKey {
	k := ChatKey{Platform: c.Platform, Kind: clKind(c.Kind), Name: c.Name}
	var ex clChatExtra
	lab := json.Unmarshal(c.Extra["chatlab"], &ex) == nil
	if k.Kind == "group" {
		k.Group = c.ID
		if lab {
			k.Group = ex.GroupID
		}
		return k
	}
	add := func(id string) string {
		p := people[id]
		if p != nil && len(p.IDs) == 0 && p.Extra["chatlab"] != nil {
			return "" // ChatLab 檔案裡拿名字充當編號的
		}
		native := platformID(p, id)
		k.People = append(k.People, native)
		return native
	}
	for _, m := range c.Members {
		add(m.Person)
	}
	for _, id := range c.Me {
		if native := add(id); k.Me == "" {
			k.Me = native
		}
	}
	k.People = k.both()
	return k
}

func clKind(kind string) string {
	if kind == "direct" || kind == "self" {
		return "direct"
	}
	return "group"
}

// platformID 是這個帳號在 ChatLab 裡的 platformId。
func platformID(p *Person, id string) string {
	if p == nil {
		return id
	}
	var ex clPersonExtra
	if json.Unmarshal(p.Extra["chatlab"], &ex) == nil && ex.PlatformID != "" {
		return ex.PlatformID
	}
	if len(p.IDs) > 0 && p.IDs[0].Value != "" {
		return p.IDs[0].Value
	}
	return p.ID
}
