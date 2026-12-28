package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"dixi/internal/chat"
	"dixi/internal/chatfile"
	"dixi/internal/store"
)

// 這個檔案把聊天紀錄存成別的軟體也讀得懂的檔案（dixi-chat 或 ChatLab），還有讀進這種檔案時，認出哪些是本來就有的聊天。

// ---------- 存出去 ----------

// Share 是要存出哪些聊天。
type Share struct {
	Who     []string // 人物編號，空的是全部
	Private bool     // 標成私密的、整個不算的也要
	ChatLab bool     // 存成 ChatLab，不然就是 dixi-chat
}

// Shared 是會存出多少東西，或存好了多少。
type Shared struct {
	Chats, Msgs int
	Private     int             // 因為私密沒有存的對象有幾個
	Skipped     int             // 時間不合理，格式放不進去的訊息
	Losses      []chatfile.Loss // 存成 ChatLab 會少掉什麼
}

// ShareName 是存檔時建議的檔名，看不出是誰的聊天。
func ShareName(chatLab, one bool) string {
	day := time.Now().Format("2006-01-02")
	switch {
	case chatLab && one:
		return "Dixi-ChatLab-" + day + ".json"
	case chatLab:
		return "Dixi-ChatLab-" + day
	}
	return "Dixi-聊天紀錄-" + day + ".zip"
}

// LossUnit 是 Loss.Count 的單位。
func LossUnit(code string) string {
	switch code {
	case "person":
		return "個帳號"
	case "chat":
		return "個聊天"
	}
	return "則"
}

// Sharing 是會存出幾個聊天、幾則，只看名單，很快。
func (o Share) Sharing(ps []store.Person) (out Shared) {
	for _, p := range ps {
		if len(o.Who) > 0 && !slices.Contains(o.Who, p.ID) {
			continue
		}
		if p.Relation == chat.Private && !o.Private {
			out.Private++
			continue
		}
		for _, a := range p.Accounts {
			if n := len(p.Channels); n == 0 && a.Msgs > 0 {
				out.Chats++
			}
		}
		for _, h := range p.Channels {
			if h.Msgs > 0 {
				out.Chats++
			}
		}
		out.Msgs += p.Msgs
	}
	return out
}

// packed 是換好寫法的一個聊天。
type packed struct {
	chat    chatfile.Chat
	shelves []chatfile.Chat
	msgs    []*chatfile.Message
	lone    int // 幾則只有你說的話
}

func (p *packed) all() chatfile.Messages {
	return func(yield func(*chatfile.Message, error) bool) {
		for _, m := range p.msgs {
			if !yield(m, nil) {
				return
			}
		}
	}
}

// walk 把要存的聊天一個一個換好寫法交給 fn，會同時跑好幾個。progress 收到 0 到 1，可以是 nil。
// 讀資料庫時一次只讀一些就放開，畫面才不用等到全部存完。
func (c *Core) walk(ctx context.Context, o Share, progress func(float64), fn func(*chat.Pack, *packed) error) (*chat.Pack, Shared, error) {
	ps, err := c.People()
	if err != nil {
		return nil, Shared{}, err
	}
	sum := o.Sharing(ps)
	total := sum.Msgs
	if total == 0 {
		return nil, sum, errors.New("沒有可以存的聊天")
	}
	sum.Chats, sum.Msgs = 0, 0
	want := map[string]bool{}
	for _, p := range ps {
		if (len(o.Who) == 0 || slices.Contains(o.Who, p.ID)) && (o.Private || p.Relation != chat.Private) {
			want[p.ID] = true
		}
	}

	var ids []string
	var me map[string]string
	var pack *chat.Pack
	if err := c.reading(func(db *store.DB) error {
		lib, err := c.library() // 要知道每個平台上哪個是你
		if err != nil {
			return err
		}
		me = lib.Me
		folk, err := db.Folk()
		if err != nil {
			return err
		}
		pack = chat.NewPack(folk, o.ChatLab)
		return db.Full(func(x *chat.Conv) bool {
			if want[x.Person] {
				ids = append(ids, x.ID)
			}
			return false
		}, nil)
	}); err != nil {
		return nil, sum, err
	}

	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	jobs := make(chan *chat.Conv)
	var wg sync.WaitGroup
	var chats, msgs, skipped, done atomic.Int64
	for range min(runtime.NumCPU(), 8) {
		wg.Go(func() {
			for c := range jobs {
				if ctx.Err() != nil {
					continue
				}
				x := &packed{}
				for _, m := range c.Msgs {
					if m.Lone {
						x.lone++
					}
				}
				c.OnlyMe = x.lone > 0 && x.lone == len(c.Msgs)
				x.chat, x.shelves = pack.Chat(c, c.Mine(me[c.Source]))
				if o.ChatLab && c.Server() { // ChatLab 沒有伺服器，寫在名稱裡才知道是哪裡的頻道
					x.chat.Name = strings.TrimSpace(c.Title + " #" + c.Channel)
				}
				for _, m := range c.Msgs {
					if y := pack.Message(c, m); y != nil {
						x.msgs = append(x.msgs, y)
					}
				}
				skipped.Add(int64(len(c.Msgs) - len(x.msgs)))
				if len(x.msgs) > 0 {
					if err := fn(pack, x); err != nil {
						stop(err)
						continue
					}
					chats.Add(1)
					msgs.Add(int64(len(x.msgs)))
				}
				if n := done.Add(int64(len(c.Msgs))); progress != nil {
					progress(min(1, float64(n)/float64(total)))
				}
			}
		})
	}
	const atOnce = 40
	for part := range slices.Chunk(ids, atOnce) {
		var cs []*chat.Conv
		if err := c.reading(func(db *store.DB) error {
			return db.Full(func(x *chat.Conv) bool {
				if ctx.Err() != nil || !slices.Contains(part, x.ID) {
					return false
				}
				cs = append(cs, x)
				return true
			}, func(x *chat.Conv, m chat.Msg) error {
				x.Msgs = append(x.Msgs, m)
				return nil
			})
		}); err != nil {
			stop(err)
		}
		for _, x := range cs {
			jobs <- x
		}
		if ctx.Err() != nil {
			break
		}
	}
	close(jobs)
	wg.Wait()
	if ctx.Err() != nil {
		return nil, sum, context.Cause(ctx)
	}
	sum.Chats, sum.Msgs, sum.Skipped = int(chats.Load()), int(msgs.Load()), int(skipped.Load())
	return pack, sum, nil
}

// reading 拿著 data 用一下資料庫。
func (c *Core) reading(fn func(*store.DB) error) error {
	c.data.Lock()
	defer c.data.Unlock()
	db, err := c.open()
	if err != nil {
		return err
	}
	return fn(db)
}

// plainly 是有些說法換成更白話的。
var plainly = map[string]string{
	"extra":     "各平台自己多記的小資料",
	"raw":       "平台原本給的樣子",
	"chat":      "是頻道還是討論串、在哪個伺服器，和少了哪些內容的說明",
	"person":    "帳號以前的名字、使用者名稱",
	"precision": "哪些時間只準到分鐘的記號",
	"subsecond": "一秒以內的先後，時間只留到秒",
}

// tally 把每個聊天會少掉的加起來，照一樣的順序。
type tally struct {
	mu sync.Mutex
	at map[string]*chatfile.Loss
}

func (t *tally) add(ls []chatfile.Loss) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.at == nil {
		t.at = map[string]*chatfile.Loss{}
	}
	for _, l := range ls {
		if t.at[l.Code] == nil {
			t.at[l.Code] = &chatfile.Loss{Code: l.Code, Text: cmp.Or(plainly[l.Code], l.Text)}
		}
		t.at[l.Code].Count += l.Count
	}
}

func (t *tally) list() (out []chatfile.Loss) {
	for _, l := range t.at {
		out = append(out, *l)
	}
	slices.SortFunc(out, func(a, b chatfile.Loss) int { // 少最多的在前面，單位不是則的放最後
		return cmp.Or(cmp.Compare(LossUnit(b.Code), LossUnit(a.Code)), cmp.Compare(b.Count, a.Count), cmp.Compare(a.Code, b.Code))
	})
	return out
}

// lab 算出一個聊天存成 ChatLab 的樣子，並記下會少掉什麼。
func (t *tally) lab(ctx context.Context, p *chat.Pack, x *packed) (*chatfile.ChatLabPlan, error) {
	plan, err := chatfile.PlanChatLab(ctx, x.chat, p.People(), x.all())
	if err != nil {
		return nil, err
	}
	t.add(plan.Losses)
	if x.lone > 0 {
		t.add([]chatfile.Loss{{Code: "lone", Text: "只有你說的話、沒有對方那邊的記號", Count: x.lone}})
	}
	return plan, nil
}

// PlanShare 全部看過一遍，算出存成 ChatLab 會少掉什麼，不會寫任何東西。
func (c *Core) PlanShare(ctx context.Context, o Share, progress func(float64)) (Shared, error) {
	var lost tally
	_, sum, err := c.walk(ctx, o, progress, func(p *chat.Pack, x *packed) error {
		if !o.ChatLab {
			return nil
		}
		_, err := lost.lab(ctx, p, x)
		return err
	})
	sum.Losses = lost.list()
	return sum, err
}

// Share 存出聊天紀錄。dixi-chat 的 to 以 .zip 結尾就是 zip，不然是資料夾；ChatLab 只有一個聊天時是檔案，好幾個時是新的資料夾，一個聊天一個檔案。
// 先寫在旁邊，全部寫好才換上。replace 是可以換掉同名的檔案。
func (c *Core) Share(ctx context.Context, to string, o Share, replace bool, progress func(float64)) (Shared, error) {
	now := time.Now().UTC().Truncate(time.Second)
	if o.ChatLab {
		return c.shareLab(ctx, to, o, replace, now, progress)
	}
	w, err := chatfile.Create(to, chatfile.WriteOptions{Exported: now, Generator: "Dixi", Replace: replace})
	if err != nil {
		return Shared{}, err
	}
	defer w.Abort()
	var mu sync.Mutex
	shelves, wrote := map[string]chatfile.Chat{}, map[string]bool{}
	pack, sum, err := c.walk(ctx, o, progress, func(_ *chat.Pack, x *packed) error {
		mu.Lock()
		wrote[x.chat.ID] = true
		for _, s := range x.shelves {
			shelves[s.ID] = s
		}
		mu.Unlock()
		return w.Chat(ctx, x.chat, x.all())
	})
	if err != nil {
		return sum, err
	}
	for id, s := range shelves {
		if !wrote[id] {
			if err := w.Chat(ctx, s, nil); err != nil {
				return sum, err
			}
		}
	}
	for _, p := range pack.People() {
		if err := w.Person(*p); err != nil {
			return sum, err
		}
	}
	return sum, w.Close()
}

func (c *Core) shareLab(ctx context.Context, to string, o Share, replace bool, now time.Time, progress func(float64)) (sum Shared, err error) {
	ext := strings.ToLower(filepath.Ext(to))
	one := ext == ".json" || ext == ".jsonl"
	if one {
		ps, err := c.People()
		if err != nil {
			return sum, err
		}
		if n := o.Sharing(ps).Chats; n > 1 {
			return sum, fmt.Errorf("ChatLab 一個檔案只能放一個聊天，這裡有 %d 個，請存到資料夾", n)
		}
	}
	dir := to
	if !one {
		if _, err := os.Lstat(to); err == nil {
			return sum, chatfile.ErrExists
		}
		if dir, err = os.MkdirTemp(filepath.Dir(to), ".dixi-chat-*"); err != nil {
			return sum, errors.New("這個位置不能存檔，請換一個")
		}
		defer os.RemoveAll(dir)
	}
	var lost tally
	_, sum, err = c.walk(ctx, o, progress, func(p *chat.Pack, x *packed) error {
		plan, err := lost.lab(ctx, p, x)
		if err != nil {
			return err
		}
		file := to
		if !one {
			file = filepath.Join(dir, x.chat.ID+".json")
		}
		return chatfile.WriteChatLab(ctx, file, plan, x.all(), chatfile.ChatLabOptions{Exported: now, Generator: "Dixi", Replace: replace})
	})
	sum.Losses = lost.list()
	if err != nil || one {
		return sum, err
	}
	if os.Rename(dir, to) != nil {
		return sum, errors.New("寫好了，但是換不到那個位置，請換一個位置再試")
	}
	return sum, nil
}

// ---------- 讀進來 ----------

// told 記下檔案裡寫的「你」，不用再問。只有這個平台以前沒有匯入過才算：別人給的檔案裡，「你」是他。
func (s *Settings) told(raw *chat.Library, had map[string]bool) {
	for src, who := range raw.Told {
		if me := s.Me[src]; had[src] || me != "" && me != "-" {
			continue
		}
		name := raw.Folk.Pick(src, who)
		if name == "" {
			continue
		}
		me, id := map[string]string{src: name}, map[string]string{}
		for k, v := range s.Me {
			if k != src {
				me[k] = v
			}
		}
		for k, v := range s.MeID {
			if k != src {
				id[k] = v
			}
		}
		if x := raw.Folk.ID(src, name); x != "" {
			id[src] = x
		}
		s.Me, s.MeID = me, id
	}
}

// reconcile 看從 dixi-chat 或 ChatLab 讀進來的聊天，是不是資料庫裡本來就有。確定是的，只留下沒有的訊息，接到原本的對話；
// 只能說可能是的，另外放著並記下來，之後問使用者。同一份訊息不會因為換了檔案格式就變成兩份。
func (c *Core) reconcile(db *store.DB, raw *chat.Library) (repeated int, maybe []string, err error) {
	if len(raw.Keys) == 0 {
		return 0, nil, nil
	}
	folk, err := db.Folk()
	if err != nil {
		return 0, nil, err
	}
	pack := chat.NewPack(folk, true)
	apps := map[string]bool{}
	for x := range raw.Keys {
		apps[chat.InfoOf(x.Source).App] = true
	}
	type had struct {
		c   *chat.Conv
		key chatfile.ChatKey
	}
	var all []had
	if err := db.Full(func(x *chat.Conv) bool {
		if apps[chat.InfoOf(x.Source).App] {
			all = append(all, had{c: x})
		}
		return false
	}, nil); err != nil {
		return 0, nil, err
	}
	for i := range all {
		all[i].key = pack.Key(all[i].c)
	}
	loaded := map[string]bool{}
	load := func(o *chat.Conv) error {
		if loaded[o.ID] {
			return nil
		}
		loaded[o.ID] = true
		return db.Full(func(x *chat.Conv) bool { return x.ID == o.ID }, func(_ *chat.Conv, m chat.Msg) error {
			o.Msgs = append(o.Msgs, m)
			return nil
		})
	}
	var out []*chat.Conv
	for _, x := range raw.Convs {
		key, ok := raw.Keys[x]
		if !ok {
			out = append(out, x)
			continue
		}
		key.Platform = chat.InfoOf(x.Source).App
		var same *chat.Conv
		var like []*chat.Conv
		for _, h := range all {
			if h.c.ID == x.ID {
				same = h.c
				break
			}
			switch match(key, h.key, h.c) {
			case chatfile.Same:
				same = cmp.Or(same, h.c)
			case chatfile.Maybe:
				like = append(like, h.c)
			}
		}
		switch {
		case same != nil && same.ID == x.ID && same.Precision == x.Precision: // 上次就是從同一種檔案來的，照平常的去掉重複
			out = append(out, x)
		case same != nil:
			if err := load(same); err != nil {
				return 0, nil, err
			}
			n := len(x.Msgs)
			x.Msgs = x.News(same)
			repeated += n - len(x.Msgs)
			if len(x.Msgs) > 0 {
				c.adopt(raw, folk, x, same)
				same.Msgs = append(same.Msgs, x.Msgs...) // 同一次又有另一份時，不要再加一次
				out = append(out, x)
			}
		default:
			out = append(out, x)
			for _, o := range like[:min(len(like), 3)] {
				maybe = append(maybe, o.ID0()+"|"+x.ID0())
			}
		}
	}
	raw.Convs = out
	return repeated, maybe, nil
}

// match 比對檔案裡的聊天和資料庫的。沒有平台編號的，資料庫這邊的編號是我們自己算的，對不起來不代表不是，只能看名稱。
func match(file, ours chatfile.ChatKey, o *chat.Conv) chatfile.Match {
	m := file.Match(ours)
	if m == chatfile.Same || file.Kind != ours.Kind || file.Platform != ours.Platform {
		return m
	}
	if g := file.Group; g != "" && (strings.HasSuffix(o.ID, "/"+g) || strings.HasSuffix(o.ID, ":"+g)) {
		return chatfile.Same
	}
	shared := 0
	for _, id := range file.People {
		if slices.Contains(ours.People, id) {
			if shared++; chat.Made(id) { // 只有名字的人，編號是跟著聊天算的，對得上就是同一個聊天
				return chatfile.Same
			}
		}
	}
	if file.Kind == "direct" && shared > 1 { // 偶爾有第三個人說話是平台的雜訊
		return chatfile.Same
	}
	made := func(id string) bool { return id == "" || chat.Made(id) }
	if ours.Kind == "direct" && !slices.ContainsFunc(ours.People, func(s string) bool { return !made(s) }) || ours.Kind != "direct" && made(ours.Group) {
		if m == chatfile.Different && ours.Name != "" && (ours.Name == file.Name || o.Server() && strings.TrimSpace(o.Title+" #"+o.Channel) == file.Name) {
			return chatfile.Maybe
		}
	}
	return m
}

// adopt 把 x 的訊息接到本來就有的對話 o，人名用原本的寫法。
func (c *Core) adopt(raw *chat.Library, folk *chat.Folk, x, o *chat.Conv) {
	rename := map[string]string{}
	for _, n := range x.People {
		if id := raw.Folk.ID(x.Source, n); id != "" {
			if now := folk.Name(o.Source, id); now != "" {
				rename[n] = now
			}
		}
	}
	if len(o.People) == 2 && len(x.People) == 2 && x.Form() == chat.KindDirect { // 只有兩個人，知道哪個是你就知道另一個
		mine := o.Mine(folk.Pick(o.Source, c.Settings().Mine()[o.Source]))
		me := raw.Folk.Pick(x.Source, raw.Told[x.Source])
		i, j := slices.Index(o.People, mine), slices.Index(x.People, me)
		if i >= 0 && j >= 0 {
			rename[me], rename[x.People[1-j]] = mine, o.People[1-i]
		}
	}
	for i := range x.Msgs {
		m := &x.Msgs[i]
		if n, ok := rename[m.Who]; ok {
			m.Who = n
		}
		if m.More != nil {
			m.More.As = ""
			if x.Source != o.Source { // 編號是跟著來源記的
				m.More.By = ""
			}
		}
	}
	people := o.People
	if o.Form() != chat.KindDirect {
		for _, n := range x.People {
			n = cmp.Or(rename[n], n)
			if !slices.Contains(people, n) {
				people = slices.Insert(slices.Clone(people), max(0, len(people)-1), n) // 最後一個是你
			}
		}
	}
	msgs := x.Msgs
	*x = *o
	x.People, x.Msgs = people, msgs
}

// asked 是讀檔時覺得可能是同一個聊天、還要問使用者的。at 用人物編號查。
func (c *Core) asked(lib *chat.Library, at map[string]store.Person, no []string) (out []Twin) {
	list := c.Settings().Maybe
	if len(list) == 0 {
		return nil
	}
	now, conv := map[string]string{}, map[string]*chat.Conv{}
	for _, x := range lib.Convs {
		if !x.OnlyMe {
			now[x.ID0()], conv[x.ID0()] = x.Person, x
		}
	}
	for _, s := range list {
		k, l, _ := strings.Cut(s, "|")
		a, b := at[now[k]], at[now[l]]
		if a.ID == "" || b.ID == "" || a.ID == b.ID || a.Room != b.Room || len(a.Channels)+len(b.Channels) > 0 || apart(no, ids(a), ids(b)) {
			continue
		}
		why := "名稱一樣，檔案裡沒有編號可以確定"
		if x, y := conv[k], conv[l]; x != nil && y != nil {
			if n := len(y.Msgs) - len(y.News(x)); n > 0 {
				why = fmt.Sprintf("名稱一樣，而且有 %d 則訊息一模一樣", n)
			}
		}
		out = append(out, Twin{a, b, []string{why}}) // 本來就有的那個放前面，名字用它的
	}
	return out
}
