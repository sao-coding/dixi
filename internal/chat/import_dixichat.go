package chat

import (
	"archive/zip"
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"dixi/internal/chatfile"
	"dixi/internal/scratch"
)

// 這個檔案讀 dixi-chat 和 ChatLab，格式說明在 docs/format.md。怎麼寫在 pack.go。

// chatExport 是 dixi-chat 的 manifest.json（旁邊的 people.jsonl 和 chats/ 一起讀），或只有一個聊天的 .jsonl、ChatLab 的檔案。
// 裡面可以是任何平台，所以自己沒有來源，平台的名稱用檔案裡寫的，見 InfoOf。
type chatExport struct{ ext string }

// exchanged 是 Dixi 或 ChatLab 存出來的檔名。
var exchanged = regexp.MustCompile(`(?i)^(?:dixi|chatlab)`)

const manifest = "manifest.json"

func (x chatExport) About() About {
	return About{
		Ext:   x.ext,
		Alone: map[string]string{".json": "ChatLab 的 json", ".jsonl": "dixi-chat 的 jsonl"}[x.ext],
		File:  exchanged,
		Peek:  true,
	}
}

func (x chatExport) Match(f *Entry) bool {
	if x.ext == ".json" {
		if path.Base(f.Name) == manifest {
			var format string
			return f.Get("format", &format) && format == chatfile.Format
		}
		return isChatLab(f.Top())
	}
	if !f.Picked { // 這些是 manifest.json 會去讀的
		if _, err := fs.Stat(f.fsys, path.Join(path.Dir(f.Name), manifest)); err == nil {
			return false
		}
		if _, err := fs.Stat(f.fsys, path.Join(path.Dir(path.Dir(f.Name)), manifest)); err == nil && path.Base(path.Dir(f.Name)) == "chats" {
			return false
		}
	}
	return isChatLines(f.Head())
}

var hasTime = regexp.MustCompile(`"time"\s*:\s*"\d{4}-\d\d-\d\dT`)

func isChatLines(head []byte) bool {
	s := strings.TrimSpace(strings.TrimPrefix(string(head), "\ufeff"))
	for strings.HasPrefix(s, "#") { // ChatLab 可以有註解
		_, s, _ = strings.Cut(s, "\n")
		s = strings.TrimSpace(s)
	}
	return strings.HasPrefix(s, "{") && (hasTime.MatchString(s) || strings.Contains(s, `"_type"`) && strings.Contains(s, `"chatlab"`))
}

func (x chatExport) Read(f *Entry) *Part {
	f.body, f.top = nil, nil // 會自己一則一則讀，不用整個留著
	ctx := context.Background()
	a, done, err := f.archive(ctx)
	if err != nil {
		return &Part{Err: err}
	}
	defer done()
	out, err := readChats(ctx, a)
	if err != nil {
		return &Part{Err: err}
	}
	return out
}

// archive 打開這個檔案。
func (f *Entry) archive(ctx context.Context) (*chatfile.Archive, func(), error) {
	if path.Base(f.Name) == manifest {
		if z, ok := f.fsys.(*zip.ReadCloser); ok && swollen(z.File) {
			return nil, nil, chatfile.ErrTooBig
		}
		sub, err := fs.Sub(f.fsys, path.Dir(f.Name))
		if err != nil {
			return nil, nil, err
		}
		a, err := chatfile.Open(ctx, sub, chatfile.Limits{})
		return a, func() { a.Close() }, err
	}
	if st, err := os.Stat(f.Full); err == nil && st.Mode().IsRegular() {
		a, err := chatfile.OpenPath(ctx, f.Full, chatfile.Limits{})
		return a, func() { a.Close() }, err
	}
	// zip 裡的單一檔案要先放到暫存資料夾，讀完就刪
	dir, err := scratch.Make("dixi-*")
	if err != nil {
		return nil, nil, err
	}
	gone := func() { os.RemoveAll(dir) }
	name := filepath.Join(dir, "chat"+path.Ext(f.Name))
	if err := copyOut(f, name); err != nil {
		gone()
		return nil, nil, err
	}
	a, err := chatfile.OpenPath(ctx, name, chatfile.Limits{})
	if err != nil {
		gone()
		return nil, nil, err
	}
	return a, func() { a.Close(); gone() }, nil
}

func copyOut(f *Entry, to string) error {
	if z, ok := f.fsys.(*zip.ReadCloser); ok && swollen(z.File) {
		return chatfile.ErrTooBig
	}
	in, err := f.fsys.Open(f.Name)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

// swollen 是解開後大得離譜的 zip。
func swollen(fs []*zip.File) bool {
	var big, small uint64
	for _, f := range fs {
		big, small = big+min(f.UncompressedSize64, 1<<50), small+f.CompressedSize64
	}
	return big > 64<<20 && big/400 > small
}

// speaker 是檔案裡的一個帳號。
type speaker struct {
	name string // 寫法跟 Msg.Who 一樣
	id   string // 平台真正的編號，沒有就是空的
	user string
	bot  bool
}

// native 是平台真的有給的編號。我們自己算出來的不算，換一個檔案就不一定是同一個人。
func native(p *chatfile.Person) string {
	for _, i := range p.IDs {
		if i.Value != "" && !ourOwn.MatchString(i.Value) {
			return i.Value
		}
	}
	return ""
}

var (
	ourOwn   = regexp.MustCompile(`^[a-z0-9]{1,24}-[0-9a-f]{24}$`) // chatfile.NewID 的樣子
	longID   = regexp.MustCompile(`\d{5,}|[0-9a-fA-F-]{16,}`)
	cleanApp = regexp.MustCompile(`[^a-z0-9_.-]+`)
)

// nobody 是 ChatLab 規定每一則都要有人說，所以寫檔案時補上去的假帳號，見 chatfile 的 ghostName。
var nobody = map[[2]string]bool{{"system", "系統"}: true, {"unknown", "不明"}: true}

func readChats(ctx context.Context, a *chatfile.Archive) (*Part, error) {
	people, issues, err := chatfile.PeopleMap(ctx, a)
	if err != nil {
		return nil, err
	}
	out := &Part{Keys: map[*Conv]chatfile.ChatKey{}, Me: map[string]string{}, Bad: a.Issues().Errors + issues.Errors}
	at, ghost := map[string]*speaker{}, map[string]bool{}
	for id, p := range people {
		if p.Extra["chatlab"] != nil && nobody[[2]string{native(p), p.Name}] {
			ghost[id] = true
			continue
		}
		s := &speaker{id: native(p), bot: slices.Contains([]string{"bot", "webhook", "system", "official"}, p.Type)}
		var n personNote
		json.Unmarshal(p.Extra[dixi], &n)
		s.name, s.user = cmp.Or(p.Name, p.Remark), username(p.IDs)
		if s.name = withUser(p.Platform, s.name, s.user); n.Name != "" {
			s.name = n.Name
		}
		if s.name == "" {
			s.name = s.id
		}
		at[id] = s
		out.Names = append(append(out.Names, p.Name, p.Remark, s.user), p.OldNames...)
	}
	for _, ch := range a.Chats() {
		for _, m := range ch.Members {
			if m.Nick != "" {
				out.Names = append(out.Names, m.Nick)
			}
		}
	}
	out.Names = slices.DeleteFunc(out.Names, func(s string) bool { return s == "" })
	slices.Sort(out.Names)
	out.Names = slices.Compact(out.Names)

	chats := map[string]*chatfile.Chat{}
	var talks []chatfile.Chat
	list := a.Chats()
	for i := range list {
		chats[list[i].ID] = &list[i]
		if k := list[i].Kind; k != "space" && k != KindCategory {
			talks = append(talks, list[i])
		}
	}
	single := a.Manifest().Format == "" // 只有一個 .jsonl，編號是從檔名來的，改了檔名就不一樣
	type done struct {
		c   *Conv
		key chatfile.ChatKey
		me  string // 檔案裡寫的「你」的編號
	}
	res := chatfile.ReadChats(ctx, a, talks, 0, func(_ context.Context, ch chatfile.Chat, st *chatfile.Stream) (done, error) {
		ch.Members = slices.DeleteFunc(slices.Clone(ch.Members), func(m chatfile.Member) bool { return ghost[m.Person] })
		r := reading{ghost: ghost, chat: ch, people: people, at: at, chats: chats, single: single}
		c, key := r.conv(st)
		return done{c, key, r.me}, r.err
	})
	used := map[string][]string{} // 平台 → 用到的來源
	votes := map[string]map[string]int{}
	exported := int64(0)
	if t := a.Manifest().Exported; !t.IsZero() {
		exported = t.UnixMilli()
	}
	for _, x := range res {
		if out.Bad += x.Issues.Errors; x.Err != nil && x.Value.c == nil {
			continue
		}
		c := x.Value.c
		if c == nil {
			continue
		}
		out.Convs = append(out.Convs, c)
		if !c.known {
			out.Keys[c] = x.Value.key
		}
		if !slices.Contains(used[x.Chat.Platform], c.Source) {
			used[x.Chat.Platform] = append(used[x.Chat.Platform], c.Source)
		}
		if x.Value.me != "" {
			if votes[c.Source] == nil {
				votes[c.Source] = map[string]int{}
			}
			votes[c.Source][x.Value.me]++
		}
	}
	for src, n := range votes {
		out.Me[src] = ByCount(n)[0]
	}
	for id, s := range at {
		if s.id == "" {
			continue
		}
		p := *people[id]
		var n personNote
		json.Unmarshal(p.Extra[dixi], &n)
		for _, src := range used[p.Platform] {
			out.Accounts = append(out.Accounts, Account{Source: src, ID: s.id, Name: s.name, Seen: cmp.Or(n.Seen, exported), JSON: personRest(p, s.id)})
		}
	}
	slices.SortFunc(out.Accounts, func(a, b Account) int { return cmp.Or(cmp.Compare(a.Source, b.Source), cmp.Compare(a.ID, b.ID)) })
	return out, nil
}

// personRest 是 Account 裡沒有的部分。
func personRest(p chatfile.Person, id string) string {
	p.ID, p.Platform, p.Name = "", "", ""
	p.IDs = slices.DeleteFunc(slices.Clone(p.IDs), func(i chatfile.Identifier) bool { return i.Type == "id" && i.Value == id })
	p.Extra = lessNote(p.Extra)
	return compact(p, "id")
}

func lessNote(e chatfile.Extra) chatfile.Extra {
	if e[dixi] == nil {
		return e
	}
	out := chatfile.Extra{}
	for k, v := range e {
		if k != dixi {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// compact 寫成 JSON。drop 是一定會寫出來、但這裡不要的空欄位。都沒有內容就是空的。
func compact(v any, drop ...string) string {
	b, err := json.Marshal(v, jsontext.AllowInvalidUTF8(true))
	m := map[string]jsontext.Value{}
	if err != nil || json.Unmarshal(b, &m, loose) != nil {
		return ""
	}
	for _, k := range drop {
		if string(m[k]) == `""` {
			delete(m, k)
		}
	}
	if len(m) == 0 {
		return ""
	}
	if b, err = json.Marshal(m, json.Deterministic(true), jsontext.AllowInvalidUTF8(true)); err != nil {
		return ""
	}
	return string(b)
}

func (s *speaker) native() string {
	if s == nil {
		return ""
	}
	return s.id
}

// reading 是正在讀的一個聊天。
type reading struct {
	chat   chatfile.Chat
	people map[string]*chatfile.Person
	at     map[string]*speaker
	chats  map[string]*chatfile.Chat
	single bool
	ghost  map[string]bool

	names map[string]string // 這個聊天裡只有名字的人，同名的不同人要分得開
	taken map[string]bool
	me    string
	err   error
}

// name 是一個帳號在這個聊天裡叫什麼。
func (r *reading) name(id string) string {
	s := r.at[id]
	if s == nil {
		s = &speaker{name: id}
	} else if s.id != "" {
		return s.name
	}
	if n, ok := r.names[id]; ok {
		return n
	}
	n := s.name
	for k := 2; r.taken[n]; k++ {
		n = fmt.Sprintf("%s（%d）", cmp.Or(s.name, "沒有名字的人"), k)
	}
	r.names[id], r.taken[n] = n, true
	return n
}

// back 把檔案裡的編號換回平台的編號，沒有就換成名字。
func (r *reading) back(id string) string {
	if s := r.at[id]; s == nil {
		return id
	} else if s.id != "" {
		return s.id
	}
	return r.name(id)
}

func (r *reading) conv(st *chatfile.Stream) (*Conv, chatfile.ChatKey) {
	ch := &r.chat
	r.names, r.taken = map[string]string{}, map[string]bool{}
	var note chatNote
	json.Unmarshal(ch.Extra[dixi], &note)
	app := cleanApp.ReplaceAllString(strings.ToLower(ch.Platform), "")
	app = InfoOf(cmp.Or(app[:min(len(app), 40)], "unknown")).App
	c := &Conv{Source: app, Title: ch.Name, Kind: ch.Kind}
	if x, ok := infos[note.Source]; ok && x.App == app {
		c.Source = note.Source
	}
	if c.Kind == "unknown" {
		c.Kind = ""
	}
	if p := ch.Precision; p == "day" || p == Minute || p == Second {
		c.Precision = p
	}
	for _, m := range ch.Members {
		if n := r.name(m.Person); !slices.Contains(c.People, n) {
			c.People = append(c.People, n)
		}
	}
	whole := slices.ContainsFunc(ch.Missing, func(m chatfile.Missing) bool { return m.Type == "others" && m.From.IsZero() && m.To.IsZero() })
	mine := ""
	if len(ch.Me) > 0 {
		mine = ch.Me[0]
	}
	c.known = c.Source == note.Source && note.ID != "" && len(note.ID) < 400 && (strings.HasPrefix(note.ID, c.Source+":") || c.Source == DiscordSource && strings.HasPrefix(note.ID, "discord-dm:"))
	for m, err := range st.All() {
		if err != nil {
			r.err = err
			break
		}
		if mine == "" && m.From != "" && m.Out != nil && *m.Out {
			mine = m.From
		}
		own := c.known || m.From == "" || m.From == mine
		x := r.message(c, m, mine)
		x.Lone = x.Lone || whole && own
		c.Msgs = append(c.Msgs, x)
	}
	if len(c.Msgs) == 0 {
		return nil, chatfile.ChatKey{}
	}
	switch s := r.at[mine]; {
	case s != nil && s.id != "":
		r.me = ByID(s.id)
	case mine != "":
		r.me = r.name(mine)
	case slices.ContainsFunc(c.Msgs, func(m Msg) bool { return m.Who == unnamedMe }):
		r.me = unnamedMe
	}
	sort.SliceStable(c.Msgs, func(a, b int) bool { return c.Msgs[a].T < c.Msgs[b].T })

	key := r.key()
	if c.known {
		c.ID, c.Type, c.Parent = note.ID, note.Type, note.Parent
		if c.Server() {
			c.Title, c.Channel, c.Folder = note.Title, ch.Name, note.Folder
		}
	} else {
		c.round()
		c.ID = r.id(c, &key)
		r.place(c)
		if s := r.at[mine]; s != nil { // 名單的最後一個是你，見 Settle
			if i := slices.Index(c.People, r.name(mine)); i >= 0 {
				c.People = append(slices.Delete(c.People, i, i+1), r.name(mine))
			}
		}
		if len(c.People) == 2 && c.Title == "" && mine != "" {
			c.Title = c.People[0]
		}
		if c.Title == "" {
			c.Title = cmp.Or(Join(c.People[:min(len(c.People), 3)], "和"), InfoOf(c.Source).Name+" 聊天")
		}
	}
	c.JSON = r.rest(c)
	return c, key
}

// round 看時間是不是其實只到分鐘或秒。有些工具沒有寫，或只能寫到秒。
func (c *Conv) round() {
	if len(c.Msgs) < 20 || c.Precision != "" && c.Precision != Second {
		return
	}
	every := func(ms int64) bool { return !slices.ContainsFunc(c.Msgs, func(m Msg) bool { return m.T%ms != 0 }) }
	if every(60e3) {
		c.Precision = Minute
	} else if c.Precision == "" && every(1e3) {
		c.Precision = Second
	}
}

// key 用來認出是不是同一個聊天。只在這個檔案裡有意義的編號不能拿來比。
func (r *reading) key() chatfile.ChatKey {
	k := chatfile.KeyOf(r.chat, r.people)
	weak := map[string]bool{} // 沒有平台編號，只有這份檔案自己取的代號
	for id, p := range r.people {
		if len(p.IDs) == 0 && !ourOwn.MatchString(id) {
			weak[id] = true
		}
	}
	k.People = slices.DeleteFunc(k.People, func(s string) bool { return weak[s] })
	if weak[k.Me] {
		k.Me = ""
	}
	if k.Group != "" && !longID.MatchString(k.Group) || r.single && k.Group == r.chat.ID {
		k.Group = ""
	}
	return k
}

// id 給一個固定的編號，同一個檔案再匯入一次才認得出來。編號不夠用的時候，加上名稱和第一則訊息。
func (r *reading) id(c *Conv, k *chatfile.ChatKey) string {
	id := k.ID()
	if !k.Sure() {
		first, own := c.Msgs[0], r.chat.ID
		if r.single {
			own = ""
		}
		id = chatfile.NewID(InfoOf(c.Source).App, "loose", k.Kind, k.Name, own, strconv.FormatInt(first.T, 10), first.Text)
	}
	if c.Source == DiscordSource {
		return "discord-dm:" + id
	}
	return c.Source + ":" + id
}

// place 處理伺服器、分類和頻道。Discord 的同一個伺服器算一個對象，其他平台一個頻道一個。
func (r *reading) place(c *Conv) {
	var up []*chatfile.Chat
	seen := map[string]bool{r.chat.ID: true}
	for p := r.chats[r.chat.Parent]; p != nil && !seen[p.ID]; p = r.chats[p.Parent] {
		seen[p.ID] = true
		up = append(up, p)
	}
	if len(up) == 0 || up[len(up)-1].Kind != "space" {
		return
	}
	space := up[len(up)-1]
	if c.Source != DiscordSource {
		if space.Name != "" {
			c.Title = strings.TrimSpace(space.Name + " #" + r.chat.Name)
		}
		return
	}
	root := serverID + space.ID
	if !longID.MatchString(space.ID) {
		root += "-" + Hash("space|"+space.Name)
	}
	c.ID, c.Title, c.Channel, c.Parent = root+"/"+r.chat.ID, cmp.Or(space.Name, "Discord 伺服器"), cmp.Or(r.chat.Name, "頻道"), root
	if len(up) > 1 {
		c.Folder, c.Parent = up[0].Name, root+"/"+up[0].ID
	}
	switch c.Kind {
	case KindThread:
		c.Type = "GuildPublicThread"
	case KindForum:
		c.Type = "GuildForum"
	default:
		c.Type = "GuildTextChat"
	}
}

// rest 是 Conv 裡沒有的部分。
func (r *reading) rest(c *Conv) string {
	ch := r.chat
	lone, some := c.lone()
	ch.ID, ch.Platform, ch.Kind, ch.Name, ch.Parent, ch.Precision, ch.Me = "", "", "", "", "", "", nil
	var list []chatfile.Member
	for _, m := range ch.Members {
		if m.Nick != "" || len(m.Roles) > 0 || m.Title != "" || len(m.Unknown) > 0 {
			m.Person = r.back(m.Person)
			list = append(list, m)
		}
	}
	ch.Members = list
	ch.Missing = slices.DeleteFunc(slices.Clone(ch.Missing), func(m chatfile.Missing) bool { // 匯出時每次都會寫
		if len(m.Unknown) > 0 {
			return false
		}
		all := m.From.IsZero() && m.To.IsZero()
		return all && m.Type == "media" || some && !all && m.Type == "others" && m.From.Equal(lone.From) && m.To.Equal(lone.To)
	})
	if len(ch.Missing) == 0 {
		ch.Missing = nil
	}
	ch.Extra = lessNote(ch.Extra)
	return compact(ch, "id", "platform", "kind")
}

const unnamedMe, unnamedThem = "我", "對方" // 沒有帳號，只知道是不是自己發的

func (r *reading) message(c *Conv, m *chatfile.Message, mine string) Msg {
	out := Msg{T: m.Time.UnixMilli(), More: &More{ID: m.ID}}
	x := out.More
	if r.ghost[m.From] {
		m.From = ""
	}
	var note sayNote
	if v := m.Extra[dixi]; v != nil {
		json.Unmarshal(v, &note)
		m.Extra = lessNote(m.Extra)
	}
	if s := r.at[m.From]; s != nil {
		out.Who, x.By = r.name(m.From), s.id
		if m.As != nil && m.As.Name != "" && s.id != "" { // 沒有編號的人用名字認，不能換來換去
			out.Who = withUser(c.Source, m.As.Name, s.user)
			m.As.Name = ""
		}
	} else if m.From != "" {
		out.Who = r.name(m.From)
	} else if m.Out != nil {
		if out.Who = unnamedThem; *m.Out {
			if out.Who = unnamedMe; mine != "" {
				out.Who = r.name(mine)
				x.By = r.at[mine].native()
			}
		} else if len(r.chat.Members) == 2 && mine != "" {
			for _, p := range r.chat.Members {
				if p.Person != mine {
					out.Who, x.By = r.name(p.Person), r.at[p.Person].native()
				}
			}
		}
	}
	if m.As != nil && m.As.Name == "" && m.As.Title == "" && len(m.As.Unknown) == 0 {
		m.As = nil
	}
	out.Kind, out.Pic, out.Text = sayOf(c.Source, m)
	if out.Pic == Sticker {
		if p := mainOf(m); p != nil {
			out.Sticker = cleanStickerName(cmp.Or(p.Name, p.Emoji, p.ID))
		}
	}
	if s := r.at[m.From]; s != nil && s.bot { // 機器人說的不算聊天
		out.Kind = System
	}
	if note.Kind != nil && *note.Kind <= System {
		out.Kind = *note.Kind
	}
	if note.Pic != nil && *note.Pic <= Video {
		out.Pic = *note.Pic
	}
	if note.Text != nil {
		if s, err := strconv.Unquote(*note.Text); err == nil {
			out.Text = s
		}
	}
	if note.Who != nil {
		if s, err := strconv.Unquote(*note.Who); err == nil {
			out.Who = s
		}
	}

	out.Lone = note.Lone

	// 其他的原樣留著
	if m.Edited != nil && !m.Edited.At.IsZero() {
		x.Edited = m.Edited.At.UnixMilli()
	}
	if y := m.ReplyTo; y != nil {
		if y.Type == "message" {
			y.Type = ""
		}
		if y.Type == "" {
			x.Reply, y.ID = y.ID, ""
		}
		if y.Type == "" && y.From == "" && y.Text == "" && len(y.Unknown) == 0 {
			m.ReplyTo = nil
		}
	}
	if e := m.Event; e != nil && out.Kind == System && e.Type == "unknown" && e.By == "" && len(e.To) == 0 && e.Name == "" && len(e.Unknown) == 0 {
		m.Event = nil
	}
	if len(m.Parts) == 1 {
		if y := stand(out.Kind, out.Pic, out.Text); y != nil && compact(y) == compact(m.Parts[0]) {
			m.Parts = nil // 只說了有一張照片，種類已經記了
		}
	}
	eachRef(m, r.back)
	if r.at[m.From] != nil || out.Who != "" {
		m.From = ""
	}
	m.ID, m.Out, m.Text, m.Time = "", nil, "", time.Time{}
	x.JSON = compact(m)
	return out
}
