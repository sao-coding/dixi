package chatfile

import (
	"archive/zip"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"hash/maphash"
	"io"
	"io/fs"
	"iter"
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
)

// Messages 是一則一則交出來的訊息。每次 range 都會從頭再讀一次。
// 遇到不能繼續的錯誤時，最後一次會是 (nil, err)；前面交出來的仍然有效。
type Messages = iter.Seq2[*Message, error]

// Archive 是打開的一份聊天紀錄：資料夾、zip、單一個 .jsonl，或 ChatLab 的檔案。
// 可以同時從好幾個 goroutine 讀不同的聊天。
type Archive struct {
	man    Manifest // Chats 另外放在 chats
	chats  []Chat
	files  map[string]string // 聊天編號 → 檔案
	labels map[string]string // 檔案 → 回報時的叫法
	people string            // people.jsonl，沒有就是空的
	found  []Person          // 沒有 people.jsonl 時從訊息整理出來的
	issues Issues
	lim    Limits
	open   func(name string) (io.ReadCloser, error)
	close  func() error
	single bool    // 只有一個檔案，沒有 media/
	lab    *clFile // ChatLab 的檔案才有
}

// OpenPath 打開資料夾、.zip、.jsonl 或 ChatLab 的 .json／.jsonl。
func OpenPath(ctx context.Context, name string, lim Limits) (*Archive, error) {
	lim = lim.fill()
	info, err := os.Stat(name)
	if err != nil {
		return nil, quiet(err)
	}
	if info.IsDir() {
		root, err := os.OpenRoot(name) // 連結指到外面時，Root 會擋下來
		if err != nil {
			return nil, quiet(err)
		}
		return keep(openFS(ctx, root.FS(), lim, root.Close))
	}
	if !info.Mode().IsRegular() {
		return nil, ErrFormat
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".zip":
		z, err := zip.OpenReader(name)
		if errors.Is(err, zip.ErrInsecurePath) {
			err = nil // 不安全的檔名在 guardZip 拿掉
		}
		if err != nil {
			return nil, quiet(err)
		}
		if err := guardZip(&z.Reader, info.Size(), lim); err != nil {
			z.Close()
			return nil, err
		}
		return keep(openFS(ctx, &z.Reader, lim, z.Close))
	case ".json", ".jsonl":
		return keep(openSingle(ctx, filepath.Base(name), func(string) (io.ReadCloser, error) {
			f, err := os.Open(name)
			return f, quiet(err)
		}, lim))
	}
	return nil, ErrFormat
}

// Open 從任何 fs.FS 讀，擺法跟資料夾一樣。
func Open(ctx context.Context, fsys fs.FS, lim Limits) (*Archive, error) {
	return keep(openFS(ctx, fsys, lim.fill(), func() error { return nil }))
}

func keep(a *Archive, err error) (*Archive, error) {
	if err != nil {
		a.close()
		return nil, err
	}
	return a, nil
}

// guardZip 拿掉不安全和重複的檔名，擋下解開後大得離譜的 zip。
func guardZip(z *zip.Reader, size int64, lim Limits) error {
	var total uint64
	seen := map[string]bool{}
	kept := z.File[:0]
	for _, f := range z.File {
		name := strings.TrimSuffix(strings.ReplaceAll(f.Name, `\`, "/"), "/")
		if !fs.ValidPath(name) || strings.Contains(name, ":") || seen[strings.ToLower(name)] {
			continue
		}
		seen[strings.ToLower(name)] = true
		if f.Flags&1 != 0 {
			return ErrPassword
		}
		if total += f.UncompressedSize64; f.UncompressedSize64 > 1<<50 || total > 1<<50 {
			return ErrTooBig
		}
		kept = append(kept, f)
	}
	z.File = kept
	// 小檔案的倍數沒有意義，超過 64 MiB 才看。archive/zip 解開時不會超過
	// 目錄寫的大小，所以看目錄就夠了。
	if total > 64<<20 && total > uint64(size)*uint64(lim.Ratio) {
		return ErrTooBig
	}
	return nil
}

func openFS(ctx context.Context, fsys fs.FS, lim Limits, done func() error) (*Archive, error) {
	a := &Archive{lim: lim, close: done, files: map[string]string{}, labels: map[string]string{}}
	top, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return a, quiet(err)
	}
	has := func(name string) bool {
		return slices.ContainsFunc(top, func(e fs.DirEntry) bool { return e.Name() == name })
	}
	if !has("manifest.json") && !has("chats") {
		// 很多人會把整個資料夾包成 zip，裡面就多一層。
		dirs := slices.DeleteFunc(slices.Clone(top), func(e fs.DirEntry) bool { return !e.IsDir() || e.Name() == "__MACOSX" })
		if len(dirs) != 1 {
			return a, ErrFormat
		}
		if fsys, err = fs.Sub(fsys, dirs[0].Name()); err != nil {
			return a, ErrFormat
		}
		if top, err = fs.ReadDir(fsys, "."); err != nil || !has("manifest.json") && !has("chats") {
			return a, ErrFormat
		}
	}
	a.open = func(name string) (io.ReadCloser, error) {
		f, err := fsys.Open(name)
		if err != nil {
			return nil, quiet(err)
		}
		if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
			f.Close()
			return nil, errors.New("不是一般的檔案")
		}
		return f, nil
	}
	if has("people.jsonl") {
		a.people = "people.jsonl"
	}

	// 只列 chats/ 裡真的有的檔案，之後都用這份清單找，不拿編號去拼路徑。
	onDisk := map[string]string{}
	var order []string
	if has("chats") {
		list, err := fs.ReadDir(fsys, "chats")
		if err != nil {
			a.issues.add(Issue{Level: Error, File: "chats", Text: "資料夾打不開"})
		}
		for _, e := range list {
			id, ok := strings.CutSuffix(e.Name(), ".jsonl")
			if !ok || e.IsDir() {
				continue
			}
			file := path.Join("chats", e.Name())
			order = append(order, id)
			onDisk[id] = file
			a.labels[file] = file
			if !SafeID(id) {
				a.labels[file] = fmt.Sprintf("chats 裡第 %d 個檔案", len(order))
			}
		}
	}
	if len(order) > lim.Chats {
		return a, ErrTooBig
	}

	if has("manifest.json") {
		if err := a.readManifest(ctx); err != nil {
			if ctx.Err() != nil || errors.Is(err, ErrNewer) || len(order) == 0 {
				return a, err
			}
			a.issues.add(Issue{Level: Error, File: "manifest.json", Text: "讀不完整，少掉的聊天會從訊息檔重新整理"})
		}
	} else {
		a.issues.add(Issue{Level: Warn, File: "manifest.json", Text: "沒有這個檔，聊天清單是從訊息檔重新整理的，名稱會是空的"})
	}

	seen := map[string]bool{}
	for i, c := range a.chats {
		seen[c.ID] = true
		if file := onDisk[c.ID]; file != "" {
			a.files[c.ID] = file
		} else if !slices.Contains([]string{"space", "category", "forum"}, c.Kind) {
			a.issues.add(Issue{Level: Error, File: "manifest.json", Field: fmt.Sprintf("chats[%d]", i), Text: "找不到這個聊天的訊息檔"})
		}
	}
	var lost []Chat
	for _, id := range order {
		if !seen[id] {
			lost = append(lost, Chat{ID: id})
			a.files[id] = onDisk[id]
			if has("manifest.json") {
				a.issues.add(Issue{Level: Warn, File: a.labels[onDisk[id]], Text: "manifest.json 沒有列到，已從內容重新整理"})
			}
		}
	}
	if err := a.rebuild(ctx, lost); err != nil {
		return a, err
	}
	return a, nil
}

// readManifest 一個聊天一個聊天解析，壞一個不影響別的。
func (a *Archive) readManifest(ctx context.Context) error {
	f, err := a.open("manifest.json")
	if err != nil {
		return err
	}
	defer f.Close()
	const file = "manifest.json"
	// 同名欄位由下面自己擋，這樣壞在後面時，前面讀到的還能用。
	d := jsontext.NewDecoder(&bounded{f, a.lim.Manifest}, jsontext.AllowInvalidUTF8(true))
	if t, err := d.ReadToken(); err != nil || t.Kind() != '{' {
		return ErrFormat
	}
	head := map[string]jsontext.Value{}
	seen := map[string]bool{}
	defer func() {
		// 除了 chats 以外的欄位一起解析；有壞的就一個一個試。
		b, _ := json.Marshal(head, json.Deterministic(true), jsontext.AllowInvalidUTF8(true))
		if _, err := decode(b, &a.man, a.lim); err != nil {
			field, text := explain(err)
			a.issues.add(Issue{Level: Error, File: file, Field: field, Text: text})
			a.man = Manifest{}
			for k, v := range head {
				one, _ := json.Marshal(map[string]jsontext.Value{k: v}, jsontext.AllowInvalidUTF8(true))
				m := a.man
				if _, err := decode(one, &m, a.lim); err == nil && knownNames()[k] {
					a.man = m
				}
			}
		}
		scrubAny(&a.man)
	}()
	for d.PeekKind() == '"' {
		t, err := d.ReadToken()
		if err != nil {
			return ErrFormat
		}
		key := t.String()
		if key != "chats" || d.PeekKind() != '[' {
			v, err := d.ReadValue()
			if err != nil {
				return ErrFormat
			}
			if key == "chats" {
				a.issues.add(Issue{Level: Error, File: file, Field: key, Text: "要用清單 [ ]"})
				continue
			}
			head[key] = v.Clone()
			if key == "version" {
				var s string
				if json.Unmarshal(v, &s) == nil && newer(s) {
					return ErrNewer
				}
			}
			continue
		}
		d.ReadToken()
		for i := 0; d.PeekKind() != ']'; i++ {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if i >= a.lim.Chats {
				return ErrTooBig
			}
			v, err := d.ReadValue()
			if err != nil {
				return ErrFormat
			}
			at := fmt.Sprintf("chats[%d]", i)
			var c Chat
			if _, err := decode(v, &c, a.lim); err != nil {
				field, text := explain(err)
				a.issues.add(Issue{Level: Error, File: file, Field: strings.TrimSuffix(at+"."+field, "."), Text: text})
				continue
			}
			if scrubAny(&c) {
				a.issues.add(Issue{Level: Warn, File: file, Field: at, Text: "有看不見的控制字元，已拿掉"})
			}
			if c.ID == "" {
				a.issues.add(Issue{Level: Error, File: file, Field: at + ".id", Text: "沒有填"})
				continue
			}
			if seen[c.ID] {
				a.issues.add(Issue{Level: Error, File: file, Field: at + ".id", Text: "跟前面的聊天重複，只用第一個"})
				continue
			}
			seen[c.ID] = true
			c.Platform = or(strings.ToLower(c.Platform), "unknown")
			c.Kind = or(c.Kind, "unknown")
			a.chats = append(a.chats, c)
		}
		if _, err := d.ReadToken(); err != nil {
			return ErrFormat
		}
	}
	if t, err := d.ReadToken(); err != nil || t.Kind() != '}' {
		return ErrFormat
	}
	var name string
	if json.Unmarshal(head["format"], &name) != nil || name != Format {
		if len(a.chats) == 0 {
			return ErrFormat
		}
		a.issues.add(Issue{Level: Error, File: file, Field: "format", Text: "要填 " + Format})
	}
	return nil
}

func newer(version string) bool {
	var n int
	_, err := fmt.Sscanf(version, "%d", &n)
	return err == nil && n > major
}

// openSingle 打開單一檔案：自己的 .jsonl，或 ChatLab 的 .json／.jsonl。
func openSingle(ctx context.Context, name string, open func(string) (io.ReadCloser, error), lim Limits) (*Archive, error) {
	a := &Archive{lim: lim, single: true, open: open, close: func() error { return nil },
		files: map[string]string{}, labels: map[string]string{name: "這個檔案"}}
	if stem := strings.TrimSuffix(name, path.Ext(name)); strings.EqualFold(path.Ext(name), ".json") {
		return a, a.openChatLab(ctx, name, false)
	} else if lab, err := a.isChatLab(name); err != nil {
		return a, err
	} else if lab {
		return a, a.openChatLab(ctx, name, true)
	} else {
		id := stem
		if !SafeID(id) {
			id = NewID("", stem)
		}
		a.files[id] = name
		a.issues.add(Issue{Level: Warn, File: "這個檔案", Text: "只有訊息，聊天的資料是從內容整理出來的"})
		if err := a.rebuild(ctx, []Chat{{ID: id}}); err != nil {
			return a, err
		}
		if len(a.found) == 0 { // 一則都沒有讀到
			if n, err := a.countOne(ctx, id); err != nil || n == 0 {
				return a, ErrFormat
			}
		}
		return a, nil
	}
}

func (a *Archive) countOne(ctx context.Context, id string) (n int, err error) {
	for _, err = range a.Read(ctx, id).All() {
		if err != nil {
			return n, err
		}
		return 1, nil
	}
	return 0, nil
}

// rebuild 讀過訊息，整理出 manifest 少掉的聊天。
func (a *Archive) rebuild(ctx context.Context, lost []Chat) error {
	if len(lost) == 0 {
		return ctx.Err()
	}
	platforms := map[string]string{}
	if a.people != "" {
		for p, err := range a.People(ctx, nil) {
			if err != nil {
				break
			}
			platforms[p.ID] = p.Platform
		}
	}
	type built struct {
		chat   Chat
		people []Person
	}
	res := ReadChats(ctx, a, lost, 0, func(_ context.Context, c Chat, s *Stream) (built, error) {
		index := map[string]int{}
		me := map[string]bool{}
		byPeople, byExtra := map[string]int{}, map[string]int{}
		var people []Person
		for m, err := range s.All() {
			if err != nil {
				break // 讀得到的部分照用，真正讀的時候會再回報一次
			}
			for k := range m.Extra {
				byExtra[k]++
			}
			if m.From == "" {
				continue
			}
			i, ok := index[m.From]
			if !ok {
				i = len(people)
				index[m.From] = i
				people = append(people, Person{ID: m.From})
				if p := platforms[m.From]; p != "" {
					byPeople[p]++
				}
			}
			if m.As != nil && m.As.Name != "" {
				people[i].Name = m.As.Name
			}
			if m.Out != nil && *m.Out && !me[m.From] {
				me[m.From] = true
				c.Me = append(c.Me, m.From)
			}
		}
		c.Platform = or(most(byPeople), or(most(byExtra), "unknown"))
		c.Kind = "unknown"
		if len(people) == 2 {
			c.Kind = "direct"
		} else if len(people) > 2 {
			c.Kind = "group"
		}
		for i := range people {
			people[i].Platform = c.Platform
			c.Members = append(c.Members, Member{Person: people[i].ID})
		}
		return built{c, people}, nil
	})
	seen := map[string]bool{}
	for _, r := range res {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if r.Err != nil {
			r.Value.chat = Chat{ID: r.Chat.ID, Platform: "unknown", Kind: "unknown"}
		}
		a.chats = append(a.chats, r.Value.chat)
		if a.people == "" {
			for _, p := range r.Value.people {
				if !seen[p.ID] {
					seen[p.ID] = true
					a.found = append(a.found, p)
				}
			}
		}
	}
	return nil
}

// most 找出次數最多的；一樣多就用字母順序，結果才會固定。
func most(n map[string]int) (best string) {
	for _, k := range slices.Sorted(maps.Keys(n)) {
		if n[k] > n[best] {
			best = k
		}
	}
	return best
}

// Manifest 回傳整份資料的說明，Chats 也在裡面。
func (a *Archive) Manifest() Manifest {
	m := a.man
	m.Chats = a.chats
	return m
}

// Chats 列出所有聊天，順序跟 manifest.json 一樣。
func (a *Archive) Chats() []Chat { return a.chats }

// Issues 是打開時發現的問題。讀人物和訊息時的問題另外回報。
func (a *Archive) Issues() Issues { return a.issues }

// ChatLab 說明這是不是 ChatLab 的檔案。
func (a *Archive) ChatLab() bool { return a.lab != nil }

// Close 關掉檔案。
func (a *Archive) Close() error { return a.close() }

// People 一個一個交出帳號。問題會加進 issues，不需要就給 nil。
func (a *Archive) People(ctx context.Context, issues *Issues) iter.Seq2[*Person, error] {
	if issues == nil {
		issues = &Issues{}
	}
	return func(yield func(*Person, error) bool) {
		if a.people == "" {
			for i := range a.found {
				p := a.found[i]
				if !yield(&p, nil) {
					return
				}
			}
			if a.lab != nil {
				a.lab.strangers(ctx, a, yield)
			}
			return
		}
		f, err := a.open(a.people)
		if err != nil {
			yield(nil, err)
			return
		}
		defer f.Close()
		const file = "people.jsonl"
		seen := map[string]bool{}
		l := newLines(&bounded{f, a.lim.File}, a.lim.Line)
		for {
			line, ok, err := nextLine(ctx, l, file, issues)
			if err != nil {
				yield(nil, err)
				return
			}
			if !ok {
				return
			}
			var p Person
			if !decodeLine(line, &p, a.lim, file, l.n, issues) {
				continue
			}
			if p.ID == "" {
				issues.add(Issue{Level: Error, File: file, Line: l.n, Field: "id", Text: "沒有填，這一行略過"})
				continue
			}
			if seen[p.ID] {
				issues.add(Issue{Level: Error, File: file, Line: l.n, Field: "id", Text: "跟前面的帳號重複，只用第一個"})
				continue
			}
			seen[p.ID] = true
			if !yield(&p, nil) {
				return
			}
		}
	}
}

// nextLine 拿下一行；太長的行記下來後跳過。ok=false 代表讀完了。
func nextLine(ctx context.Context, l *lines, file string, issues *Issues) (line []byte, ok bool, err error) {
	for {
		if l.n%256 == 0 && ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		line, err := l.next()
		switch {
		case err == nil:
			return line, true, nil
		case errors.Is(err, errLong):
			issues.add(Issue{Level: Error, File: file, Line: l.n, Text: "這一行太長，已略過"})
		case errors.Is(err, io.EOF):
			return nil, false, nil
		case errors.Is(err, ErrTooBig):
			issues.add(Issue{Level: Error, File: file, Line: l.n, Text: "檔案大得不正常，後面沒有讀"})
			return nil, false, err
		default:
			issues.add(Issue{Level: Error, File: file, Line: l.n, Text: "檔案從這裡開始壞掉，後面沒有讀"})
			return nil, false, fmt.Errorf("第 %d 行之後讀不出來：%w", l.n, quiet(err))
		}
	}
}

func decodeLine(line []byte, v any, lim Limits, file string, n int, issues *Issues) bool {
	replaced, err := decode(line, v, lim)
	if err != nil {
		field, text := "", err.Error()
		if !errors.Is(err, errDeep) && !errors.Is(err, errObjects) {
			field, text = explain(err)
		}
		issues.add(Issue{Level: Error, File: file, Line: n, Field: field, Text: text + "，這一行略過"})
		return false
	}
	if replaced {
		issues.add(Issue{Level: Warn, File: file, Line: n, Text: "有壞掉的字，已換成 �"})
	}
	if mayHaveControls(line) && scrubAny(v) {
		issues.add(Issue{Level: Warn, File: file, Line: n, Text: "有看不見的控制字元，已拿掉"})
	}
	return true
}

// Stream 是一個聊天的訊息。一個 Stream 同時只能有一個人讀。
type Stream struct {
	// Issues 是最近一次讀的時候遇到的問題。
	Issues Issues

	a    *Archive
	ctx  context.Context
	id   string
	file string
	line int            // 目前這則在第幾行
	item int            // 目前這則是第幾則，只有 .json 才有
	look func(*Message) // 檢查時用
}

// Read 準備讀一個聊天的訊息。
func (a *Archive) Read(ctx context.Context, id string) *Stream {
	return &Stream{a: a, ctx: ctx, id: id, file: a.labels[a.files[id]]}
}

// All 一則一則交出訊息，不會把整個檔案放進記憶體。壞掉的行略過並記在 Issues。
//
// 編號重複時：內容完全一樣的只留第一則；內容不同的都留著，但後面那則的編號會
// 清空，因為已經分不出別人回覆的是哪一則。
func (s *Stream) All() Messages {
	return func(yield func(*Message, error) bool) {
		s.Issues, s.line, s.item = Issues{}, 0, 0
		name, ok := s.a.files[s.id]
		if !ok {
			return // 只有名字、沒有訊息的聊天
		}
		if s.a.lab != nil {
			s.a.lab.read(s, name, s.unique(yield), yield)
			return
		}
		f, err := s.a.open(name)
		if err != nil {
			s.Issues.add(Issue{Level: Error, File: s.file, Text: "檔案打不開"})
			yield(nil, err)
			return
		}
		defer f.Close()
		emit := s.unique(yield)
		l := newLines(&bounded{f, s.a.lim.File}, s.a.lim.Line)
		for {
			line, ok, err := nextLine(s.ctx, l, s.file, &s.Issues)
			if err != nil {
				yield(nil, err)
				return
			}
			if !ok {
				return
			}
			s.line = l.n
			m := new(Message)
			if !decodeLine(line, m, s.a.lim, s.file, l.n, &s.Issues) || !settle(m, s.a.lim, 0, "", s.report) {
				continue
			}
			if !emit(line, m) {
				return
			}
		}
	}
}

func (s *Stream) report(lv Level, field, text string) {
	s.Issues.add(Issue{Level: lv, File: s.file, Line: s.line, Item: s.item, Field: field, Text: text})
}

// unique 處理重複的編號。只記雜湊，一百萬則大約 40 MB。
func (s *Stream) unique(yield func(*Message, error) bool) func(raw []byte, m *Message) bool {
	seen := map[uint64]uint64{}
	seed := maphash.MakeSeed()
	return func(raw []byte, m *Message) bool {
		if m.ID != "" {
			id, body := maphash.String(seed, m.ID), maphash.Bytes(seed, raw)
			if old, ok := seen[id]; !ok {
				seen[id] = body
			} else if old == body {
				s.report(Warn, "id", "跟前面某一則完全一樣，已略過")
				return true
			} else {
				s.report(Error, "id", "跟前面某一則的編號重複但內容不同，已清掉編號")
				m.ID = ""
			}
		}
		if s.look != nil {
			s.look(m)
		}
		return yield(m, nil)
	}
}

// Result 是一個聊天處理完的結果。
type Result[T any] struct {
	Chat   Chat
	Value  T
	Issues Issues
	Err    error
}

// ReadChats 同時讀好幾個聊天，每個聊天呼叫一次 fn。workers 是同時最多幾個，
// 0 就看電腦有幾個核心（最多 8）。
//
// 結果的順序跟 chats 一樣，跟誰先讀完無關；一個聊天出錯不影響別的。
func ReadChats[T any](ctx context.Context, a *Archive, chats []Chat, workers int, fn func(context.Context, Chat, *Stream) (T, error)) []Result[T] {
	if workers <= 0 {
		workers = min(runtime.GOMAXPROCS(0), 8)
	}
	out := make([]Result[T], len(chats))
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(workers, len(chats)) {
		wg.Go(func() {
			for i := range next {
				s := a.Read(ctx, chats[i].ID)
				r := Result[T]{Chat: chats[i]}
				if r.Err = ctx.Err(); r.Err == nil {
					r.Value, r.Err = fn(ctx, chats[i], s)
				}
				r.Issues = s.Issues
				out[i] = r
			}
		})
	}
	for i := range chats {
		next <- i
	}
	close(next)
	wg.Wait()
	return out
}

// Media 打開 part.path 指到的檔案。只接受 media/ 底下的位置。
func (a *Archive) Media(name string) (io.ReadCloser, error) {
	if !SafeMedia(name) || a.single {
		return nil, fs.ErrNotExist
	}
	return a.open(name)
}
