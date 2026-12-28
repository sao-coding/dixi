package chat

import (
	"archive/zip"
	"cmp"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"

	"dixi/internal/chatfile"
)

// 這個檔案只負責找檔案、分給認得的平台、把同一個對話接起來。每個平台怎麼讀在自己的檔案裡，見 platform.go。

// ErrNoChats 表示選的地方沒有可以用的聊天紀錄。
var ErrNoChats error

// alone 是可以直接選的那種檔案，例如 LINE 的 .txt。
func alone(name string) bool {
	return slices.ContainsFunc(platforms, func(p Platform) bool { a := p.About(); return a.Alone != "" && hasExt(name, a.Ext) })
}

// hasExt 是副檔名對不對，exts 用空白分開。
func hasExt(name, exts string) bool {
	return slices.ContainsFunc(strings.Fields(exts), func(x string) bool { return strings.EqualFold(path.Ext(name), x) })
}

// skipped 是有平台說不用打開的檔案。
func skipped(name string) bool {
	return slices.ContainsFunc(platforms, func(p Platform) bool { s, ok := p.(skipper); return ok && s.Skip(name) })
}

func openSource(p string) (fs.FS, func(), error) {
	st, err := os.Stat(p)
	if err != nil {
		return nil, nil, err
	}
	if st.IsDir() {
		return os.DirFS(p), func() {}, nil
	}
	if !hasExt(filepath.Base(p), ".zip") {
		_, exts := FileTypes()
		return nil, nil, fmt.Errorf("「%s」不是%s", filepath.Base(p), Join(append([]string{"資料夾"}, exts...), "或"))
	}
	z, err := zip.OpenReader(p)
	if err != nil {
		return nil, nil, fmt.Errorf("打不開「%s」：%w", filepath.Base(p), err)
	}
	return z, func() { z.Close() }, nil
}

// entries 找出 p 裡面副檔名對的檔案。用完要呼叫 done。
func entries(p string) (out []*Entry, done func(), err error) {
	if alone(p) {
		if st, err := os.Stat(p); err != nil {
			return nil, nil, err
		} else if !st.IsDir() {
			return []*Entry{{Name: filepath.Base(p), Full: p, Picked: true, fsys: os.DirFS(filepath.Dir(p))}}, func() {}, nil
		}
	}
	fsys, done, err := openSource(p)
	if err != nil {
		return nil, nil, err
	}
	err = fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // 讀不到的子資料夾略過
		}
		if !d.IsDir() && !skipped(name) && slices.ContainsFunc(platforms, func(p Platform) bool { return hasExt(name, p.About().Ext) }) {
			out = append(out, &Entry{Name: name, Full: p + "/" + name, fsys: fsys})
		}
		return nil
	})
	if err != nil {
		done()
		return nil, nil, err
	}
	return out, done, nil
}

// whose 是哪個平台認得這個檔案，都不認得就是 nil。
func whose(f *Entry) Platform {
	for _, p := range platforms {
		if hasExt(f.Name, p.About().Ext) && p.Match(f) {
			return p
		}
	}
	return nil
}

// Load 讀進匯出檔，並判斷哪個是你。
func Load(paths []string, me map[string]string, progress func(float64)) (*Library, error) {
	lib, err := Read(paths, progress)
	if err == nil {
		lib.Settle(me)
		lib.Quiet(Mute{})
	}
	return lib, err
}

// Read 讀進資料夾或 zip，原始檔只讀不改。progress 收到 0 到 1 的進度，可以是 nil。
func Read(paths []string, progress func(float64)) (*Library, error) {
	var files []*Entry
	for _, p := range paths {
		fs, done, err := entries(p)
		if err != nil {
			return nil, err
		}
		defer done()
		files = append(files, fs...)
	}

	parts, from := make([]*Part, len(files)), make([]Platform, len(files))
	var wg sync.WaitGroup
	var mu sync.Mutex
	done := 0
	next := make(chan int)
	for range min(runtime.NumCPU(), 8) {
		wg.Go(func() {
			for i := range next {
				if p := whose(files[i]); p != nil {
					parts[i], from[i] = p.Read(files[i]), p
				}
				files[i] = nil // 內容很大，讀完就放掉
				mu.Lock()
				done++
				if progress != nil && done%50 == 0 {
					progress(float64(done) / float64(len(files)))
				}
				mu.Unlock()
			}
		})
	}
	for i := range files {
		next <- i
	}
	close(next)
	wg.Wait()

	joinPacks(parts)
	housed(parts)
	lib := &Library{Folk: &Folk{}, Self: map[string]string{}, Told: map[string]string{}, Keys: map[*Conv]chatfile.ChatKey{}}
	var bad error
	at, loners := map[string]*Conv{}, map[Platform][]*Conv{}
	// add 接上同一個對話的其他份，回傳最後留下來的那個。
	add := func(c *Conv) *Conv {
		old := at[c.ID]
		switch {
		case old == nil:
			at[c.ID] = c
			lib.Convs = append(lib.Convs, c)
			return c
		case c.OnlyMe && !old.OnlyMe: // 有對方的那份說了算
			old.Msgs = append(old.Msgs, c.Msgs...)
		case old.OnlyMe && !c.OnlyMe:
			ms := old.Msgs
			*old = *c
			old.Msgs = append(ms, c.Msgs...)
		default:
			old.join(c)
		}
		return old
	}
	for i, p := range parts {
		if p == nil {
			continue
		}
		lib.Extra = append(lib.Extra, p.Names...)
		for _, a := range p.Accounts {
			lib.Folk.Add(a)
		}
		if p.Self != "" {
			lib.Self[from[i].About().Sources[0].ID] = p.Self
		}
		lib.Bad += p.Bad
		bad = cmp.Or(bad, p.Err)
		maps.Copy(lib.Keys, p.Keys)
		for src, who := range p.Me {
			lib.Told[src] = cmp.Or(lib.Told[src], who)
		}
		for _, c := range p.Convs {
			if add(c) != c {
				delete(lib.Keys, c)
			}
		}
		c := p.Conv
		if c == nil {
			continue
		}
		if _, ok := from[i].(joiner); ok {
			loners[from[i]] = append(loners[from[i]], c)
			continue
		}
		add(c)
	}
	for _, p := range platforms {
		if cs := loners[p]; len(cs) > 0 {
			for _, c := range p.(joiner).Join(cs) {
				add(c)
			}
		}
	}
	if len(lib.Convs) == 0 {
		if bad != nil {
			return nil, bad
		}
		return nil, ErrNoChats
	}
	slices.Sort(lib.Extra)
	lib.Extra = slices.Compact(lib.Extra)
	for _, c := range lib.Convs {
		if !c.Coarse() { // 只有分鐘的，自己的平台已經排好了
			sort.SliceStable(c.Msgs, func(a, b int) bool { return c.Msgs[a].T < c.Msgs[b].T })
			c.once()
		}
	}
	return lib, nil
}

// join 接上同一個對話的另一份。時間不夠準的，同一個時間說過幾次一樣的話，兩份取多的那份。
func (c *Conv) join(o *Conv) {
	for _, p := range o.People {
		if !slices.Contains(c.People, p) {
			c.People = append(c.People, p)
		}
	}
	if !c.Vague() && !o.Vague() {
		c.Msgs = append(c.Msgs, o.Msgs...)
		return
	}
	c.Msgs = append(c.Msgs, o.News(c)...)
	sort.SliceStable(c.Msgs, func(a, b int) bool { return c.Msgs[a].T < c.Msgs[b].T })
}

// unit 是時間準到幾毫秒。
func (c *Conv) unit() int64 {
	switch {
	case c.Precision == "day":
		return 24 * 60 * 60e3
	case c.Coarse():
		return 60e3
	case c.Precision == Second:
		return 1e3
	}
	return 1
}

// News 是 c 裡面 old 沒有的訊息。兩邊時間準的程度不一樣時照比較粗的比，同一個時間說過幾次一樣的話也算進去。
func (c *Conv) News(old *Conv) (out []Msg) {
	u := max(c.unit(), old.unit())
	type key struct {
		t    int64
		text string
	}
	at := func(m Msg) key { return key{m.T / u, visible(strings.TrimSpace(m.Text))} }
	id := func(m Msg) string {
		if m.More == nil {
			return ""
		}
		return m.More.ID
	}
	have, ids := map[key]int{}, map[string]bool{}
	mine := map[string]bool{}
	for _, m := range c.Msgs {
		mine[id(m)] = true
	}
	for _, m := range old.Msgs {
		if x := id(m); x != "" && mine[x] { // 用編號對得上的，不要再拿文字對一次
			ids[x] = true
		} else {
			have[at(m)]++
		}
	}
	for _, m := range c.Msgs {
		if ids[id(m)] {
			continue
		}
		if k := at(m); have[k] > 0 {
			have[k]--
			continue
		}
		out = append(out, m)
	}
	return out
}

// once 去掉重複的：同一份資料加兩次，或拆檔重疊。有編號就看編號，改過名字、編輯過也認得出是同一則。
func (c *Conv) once() {
	seen, at := map[Msg]bool{}, map[string]int{}
	out, swapped := c.Msgs[:0], false
	for _, m := range c.Msgs {
		id := ""
		if m.More != nil {
			id = m.More.ID
		}
		if id != "" {
			if i, ok := at[id]; ok && (m.Lone || out[i].Lone) { // 有對方的那份優先
				if out[i].Lone && !m.Lone {
					out[i], swapped = m, true
				}
				continue
			}
			if i, ok := at[id]; ok && out[i].T == m.T {
				if m.More.Edited > out[i].More.Edited {
					out[i] = m
				}
				continue
			}
		}
		if c.Vague() && id != "" { // 同一秒可以說兩次一樣的話，編號不同就是兩則
			at[id] = len(out)
			out = append(out, m)
			continue
		}
		k := m
		k.More = nil
		if seen[k] && !c.Vague() {
			continue
		}
		seen[k] = true
		if id != "" {
			at[id] = len(out)
		}
		out = append(out, m)
	}
	clear(c.Msgs[len(out):])
	if c.Msgs = out; swapped {
		sort.SliceStable(out, func(a, b int) bool { return out[a].T < out[b].T })
	}
}

// FindExports 在「下載」資料夾找看起來像聊天匯出的東西，讓第一次打開就能直接開始。
func FindExports(downloads string) []string {
	var out []string
	es, _ := os.ReadDir(downloads)
	for _, e := range es {
		p := filepath.Join(downloads, e.Name())
		if slices.ContainsFunc(platforms, func(x Platform) bool { return found(x, p, e.IsDir()) }) {
			out = append(out, p)
		}
	}
	return out
}

// found 是下載回來的 file 像不像這個平台的匯出。先看檔名，像的才打開。
func found(p Platform, file string, dir bool) bool {
	a, name := p.About(), filepath.Base(file)
	if !a.File.MatchString(name) {
		return false
	}
	if !dir && a.Alone != "" && hasExt(name, a.Ext) {
		return p.Match(&Entry{Name: name, Full: file, Picked: true, fsys: os.DirFS(filepath.Dir(file))})
	}
	if !dir && !hasExt(name, ".zip") {
		return false
	}
	fsys, done, err := openSource(file)
	if err != nil {
		return false
	}
	defer done()
	hit, looked, tried := false, 0, 0
	fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		looked++
		if err == nil && !d.IsDir() && hasExt(name, a.Ext) && !skipped(name) {
			if !a.Peek {
				hit = true
			} else {
				tried++
				hit = p.Match(&Entry{Name: name, Full: file + "/" + name, fsys: fsys})
			}
		}
		if hit || looked > 5000 || tried >= 20 {
			return fs.SkipAll
		}
		return nil
	})
	return hit
}
