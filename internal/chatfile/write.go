package chatfile

import (
	"archive/zip"
	"bufio"
	"cmp"
	"compress/flate"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"hash"
	"hash/crc32"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

var (
	// ErrExists：目的地已經有東西，而且沒有說可以換掉。
	ErrExists = errors.New("那個位置已經有檔案了")
	// ErrNotOurs：目的地的資料夾放著別的東西，不會動它。
	ErrNotOurs = errors.New("那個資料夾裡有別的東西，請換一個位置")
	errClosed  = errors.New("已經寫完或取消了")
)

var writeOptions = json.JoinOptions(json.Deterministic(true), jsontext.AllowInvalidUTF8(true))

// WriteOptions 是寫出的設定。
type WriteOptions struct {
	Exported  time.Time      // 匯出時間；不填就不寫，套件不會自己放現在的時間
	Generator string         // 是哪個軟體寫的
	Extra     Extra          // manifest 的 extra
	Unknown   jsontext.Value // manifest 裡不認得的欄位
	Replace   bool           // 目的地已經有上次匯出的檔案時換掉
}

// Writer 寫出資料夾或 zip。先寫在旁邊的暫存資料夾，Close 成功才換到真正的位置；
// 中途停下來時呼叫 Abort，不會留下半套。
//
//	w, err := chatfile.Create("備份.zip", chatfile.WriteOptions{})
//	defer w.Abort() // Close 之後再呼叫沒有作用
//	w.Person(p)
//	w.Chat(ctx, chat, messages) // 可以同時寫好幾個聊天
//	err = w.Close()
//
// 同樣的內容寫幾次都一模一樣，跟聊天寫入的先後無關。
type Writer struct {
	dest string
	opt  WriteOptions
	zip  bool
	tmp  string
	lim  Limits

	mu     sync.Mutex
	wg     sync.WaitGroup // 還在寫的聊天
	err    error
	done   bool
	people map[string][]byte
	chats  map[string]*written // 編號（小寫）→ 寫好的聊天
	media  map[string]*written // 位置（小寫）→ 寫好的媒體
	n      int
}

type written struct {
	chat    Chat
	name    string // 在資料夾或 zip 裡的位置
	tmp     string // 暫存檔
	crc     uint32
	size    int64
	packed  int64
	deflate bool
}

// Create 開始寫。dest 以 .zip 結尾就寫 zip，其他都是資料夾。
func Create(dest string, opt WriteOptions) (*Writer, error) {
	dest, err := filepath.Abs(dest)
	if err != nil {
		return nil, err
	}
	w := &Writer{dest: dest, opt: opt, zip: strings.EqualFold(filepath.Ext(dest), ".zip"), lim: Limits{}.fill(),
		people: map[string][]byte{}, chats: map[string]*written{}, media: map[string]*written{}}
	if err := w.checkDest(); err != nil {
		return nil, err
	}
	if w.tmp, err = os.MkdirTemp(filepath.Dir(dest), ".dixi-chat-*"); err != nil {
		return nil, quiet(err)
	}
	for _, d := range []string{"chats", "media"} {
		if err := os.Mkdir(filepath.Join(w.tmp, d), 0o755); err != nil {
			w.Abort()
			return nil, quiet(err)
		}
	}
	return w, nil
}

func (w *Writer) checkDest() error {
	info, err := os.Lstat(w.dest)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return quiet(err)
	}
	if w.zip {
		if !info.Mode().IsRegular() {
			return ErrNotOurs
		}
		if !w.opt.Replace {
			return ErrExists
		}
		return nil
	}
	if !info.IsDir() {
		return ErrNotOurs
	}
	list, err := os.ReadDir(w.dest)
	if err != nil {
		return quiet(err)
	}
	if len(list) == 0 {
		return nil
	}
	ours := false
	for _, e := range list {
		switch e.Name() {
		case "manifest.json":
			ours = isOurs(filepath.Join(w.dest, e.Name()))
		case "people.jsonl", "chats", "media":
		default:
			return ErrNotOurs // 選到桌面之類的地方，絕對不能整個換掉
		}
	}
	if !ours {
		return ErrNotOurs
	}
	if !w.opt.Replace {
		return ErrExists
	}
	return nil
}

func isOurs(name string) bool {
	f, err := os.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	head, _ := io.ReadAll(io.LimitReader(f, 200))
	return strings.Contains(strings.ReplaceAll(string(head), " ", ""), `"format":"`+Format+`"`)
}

// fail 記住第一個錯誤，之後 Close 就不會把半套換上去。
func (w *Writer) fail(err error) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.err == nil {
		w.err = err
	}
	return err
}

func (w *Writer) begin() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.done {
		return errClosed
	}
	if w.err != nil {
		return w.err
	}
	w.wg.Add(1)
	return nil
}

// Person 加一個帳號。同一個帳號加兩次沒關係，內容不同就是錯。
func (w *Writer) Person(p Person) error {
	if err := w.begin(); err != nil {
		return err
	}
	defer w.wg.Done()
	if p.ID == "" {
		return w.fail(errors.New("帳號沒有編號"))
	}
	b, err := json.Marshal(&p, writeOptions)
	if err == nil && len(b) > w.lim.Line {
		err = errLong
	}
	if err != nil {
		return w.fail(fmt.Errorf("帳號寫不出來：%w", err))
	}
	w.mu.Lock()
	old, ok := w.people[p.ID]
	w.people[p.ID] = b
	w.mu.Unlock()
	if ok && string(old) != string(b) {
		return w.fail(errors.New("同一個帳號編號有兩種內容"))
	}
	return nil
}

// Chat 寫一個聊天。c.ID 要能當檔名（看 SafeID），不行就先用 NewID 換一個。
// msgs 可以是 nil，代表只有名字沒有訊息（例如分類）。可以同時呼叫好幾次。
func (w *Writer) Chat(ctx context.Context, c Chat, msgs Messages) error {
	if err := w.begin(); err != nil {
		return err
	}
	defer w.wg.Done()
	if !SafeID(c.ID) {
		return w.fail(errors.New("聊天編號不能當檔名，請用 NewID 換一個"))
	}
	if c.Platform == "" || c.Kind == "" {
		return w.fail(errors.New("聊天沒有填 platform 或 kind"))
	}
	entry := &written{chat: c, name: "chats/" + c.ID + ".jsonl"}
	key := strings.ToLower(c.ID) // Windows 的檔名不分大小寫
	w.mu.Lock()
	_, dup := w.chats[key]
	w.chats[key] = entry
	w.mu.Unlock()
	if dup {
		return w.fail(errors.New("聊天編號重複"))
	}
	if msgs == nil {
		return nil
	}
	err := w.file(entry, true, func(out *bufio.Writer) error {
		n := 0
		var buf []byte
		for m, err := range msgs {
			if err != nil {
				return err
			}
			if n++; n%256 == 0 && ctx.Err() != nil {
				return ctx.Err()
			}
			var bad string
			if !settle(m, w.lim, 0, "", func(_ Level, field, text string) { bad = field + " " + text }) || bad != "" {
				return fmt.Errorf("第 %d 則不能寫：%s", n, bad)
			}
			if buf, err = json.Marshal(m, writeOptions); err != nil {
				return fmt.Errorf("第 %d 則寫不出來", n) // 不帶原本的錯誤，裡面可能有內容
			}
			if len(buf) >= w.lim.Line {
				return fmt.Errorf("第 %d 則%w", n, errLong)
			}
			out.Write(buf)
			if err := out.WriteByte('\n'); err != nil {
				return err
			}
		}
		return ctx.Err()
	})
	if err != nil {
		return w.fail(err)
	}
	return nil
}

// Media 放一個媒體檔，name 就是 part.path，一定要在 media/ 底下。
func (w *Writer) Media(name string, r io.Reader) error {
	if err := w.begin(); err != nil {
		return err
	}
	defer w.wg.Done()
	if !SafeMedia(name) {
		return w.fail(errors.New("媒體只能放在 media/ 底下"))
	}
	entry := &written{name: name}
	key := strings.ToLower(name)
	w.mu.Lock()
	_, dup := w.media[key]
	w.media[key] = entry
	w.mu.Unlock()
	if dup {
		return w.fail(errors.New("媒體位置重複"))
	}
	// 照片和影片本來就壓過了，zip 裡直接放原檔。
	if err := w.file(entry, false, func(out *bufio.Writer) error { _, err := io.Copy(out, r); return err }); err != nil {
		return w.fail(err)
	}
	return nil
}

type tally struct {
	w   io.Writer
	n   int64
	sum hash.Hash32
}

func (t *tally) Write(p []byte) (int, error) {
	n, err := t.w.Write(p)
	t.n += int64(n)
	if t.sum != nil {
		t.sum.Write(p[:n])
	}
	return n, err
}

var deflaters = sync.Pool{New: func() any {
	z, _ := flate.NewWriter(nil, flate.DefaultCompression)
	return z
}}

// file 把一個檔案寫進暫存資料夾。寫 zip 時先各自壓好，最後才照順序接起來，
// 所以能同時壓好幾個，結果又每次一樣。
func (w *Writer) file(e *written, deflate bool, fill func(*bufio.Writer) error) (err error) {
	e.deflate = deflate && w.zip
	if w.zip {
		w.mu.Lock()
		w.n++
		e.tmp = filepath.Join(w.tmp, fmt.Sprintf("%d.part", w.n))
		w.mu.Unlock()
	} else {
		e.tmp = filepath.Join(w.tmp, filepath.FromSlash(e.name))
		if err := os.MkdirAll(filepath.Dir(e.tmp), 0o755); err != nil {
			return quiet(err)
		}
	}
	f, err := os.OpenFile(e.tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return quiet(err)
	}
	defer func() { err = quiet(cmp.Or(err, f.Close())) }()
	disk := &tally{w: f}
	plain := &tally{w: disk}
	var z *flate.Writer
	if e.deflate {
		z = deflaters.Get().(*flate.Writer)
		defer deflaters.Put(z)
		z.Reset(disk)
		plain.w = z
	}
	if w.zip {
		plain.sum = crc32.NewIEEE()
	}
	out := bufio.NewWriterSize(plain, 64<<10)
	if err := fill(out); err != nil {
		return err
	}
	if err := out.Flush(); err != nil {
		return err
	}
	if z != nil {
		if err := z.Close(); err != nil {
			return err
		}
	}
	if plain.sum != nil {
		e.crc = plain.sum.Sum32()
	}
	e.size, e.packed = plain.n, disk.n
	return nil
}

// Close 寫完目錄，把成品換到真正的位置。之前有任何錯誤就不會換，並清掉暫存。
func (w *Writer) Close() error {
	w.mu.Lock()
	if w.done {
		w.mu.Unlock()
		return errClosed
	}
	w.done = true
	w.mu.Unlock()
	w.wg.Wait()
	defer os.RemoveAll(w.tmp)
	if w.err != nil {
		return w.err
	}

	man := Manifest{Format: Format, Version: Version, Exported: w.opt.Exported, Generator: w.opt.Generator,
		Extra: w.opt.Extra, Unknown: w.opt.Unknown, Chats: []Chat{}}
	var files []*written
	for _, k := range slices.Sorted(maps.Keys(w.chats)) {
		e := w.chats[k]
		man.Chats = append(man.Chats, e.chat)
		if e.tmp != "" {
			files = append(files, e)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(w.media)) {
		files = append(files, w.media[k])
	}
	manifest := &written{name: "manifest.json"}
	if err := w.file(manifest, true, func(out *bufio.Writer) error {
		return json.MarshalWrite(out, &man, writeOptions, jsontext.WithIndent("  "))
	}); err != nil {
		return fmt.Errorf("manifest.json 寫不出來：%w", err)
	}
	people := &written{name: "people.jsonl"}
	if err := w.file(people, true, func(out *bufio.Writer) error {
		for _, id := range slices.Sorted(maps.Keys(w.people)) {
			out.Write(w.people[id])
			out.WriteByte('\n')
		}
		return nil
	}); err != nil {
		return err
	}
	if w.zip {
		return w.closeZip(append([]*written{manifest, people}, files...))
	}
	if len(w.media) == 0 {
		os.Remove(filepath.Join(w.tmp, "media"))
	}
	return w.swap(w.tmp)
}

func (w *Writer) closeZip(files []*written) (err error) {
	name := filepath.Join(w.tmp, "out.zip")
	f, err := os.Create(name)
	if err != nil {
		return quiet(err)
	}
	defer f.Close()
	at := w.opt.Exported.UTC()
	if at.Year() < 1980 || at.Year() > 2100 {
		at = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	out := bufio.NewWriterSize(f, 256<<10)
	z := zip.NewWriter(out)
	for _, e := range files {
		h := &zip.FileHeader{Name: e.name, Method: zip.Store, CRC32: e.crc,
			CompressedSize64: uint64(e.packed), UncompressedSize64: uint64(e.size)}
		if e.deflate {
			h.Method = zip.Deflate
		}
		if strings.HasPrefix(e.name, "media/") {
			h.Flags |= 0x800 // 檔名是 UTF-8
		}
		// CreateRaw 不會自己把 Modified 換成舊式欄位。
		h.ModifiedDate = uint16(at.Day() + int(at.Month())<<5 + (at.Year()-1980)<<9)
		h.ModifiedTime = uint16(at.Second()/2 + at.Minute()<<5 + at.Hour()<<11)
		dst, err := z.CreateRaw(h)
		if err != nil {
			return err
		}
		src, err := os.Open(e.tmp)
		if err != nil {
			return quiet(err)
		}
		_, err = io.Copy(dst, src)
		src.Close()
		if err != nil {
			return quiet(err)
		}
		os.Remove(e.tmp) // 先清掉，暫時佔用的空間才不會變兩倍
	}
	if err := cmp.Or(z.Close(), out.Flush(), f.Sync(), f.Close()); err != nil {
		return quiet(err)
	}
	return w.swap(name)
}

// swap 把寫好的東西換到真正的位置；換不成就把原本的放回去。
func (w *Writer) swap(from string) error {
	if err := w.checkDest(); err != nil { // 寫的這段時間可能有人放了別的東西
		return err
	}
	if w.zip {
		return linkErr(rename(from, w.dest))
	}
	old := ""
	if _, err := os.Lstat(w.dest); err == nil {
		old = w.tmp + "-old"
		if err := rename(w.dest, old); err != nil {
			return linkErr(err)
		}
	}
	if err := rename(from, w.dest); err != nil {
		if old != "" {
			err = errors.Join(linkErr(err), linkErr(rename(old, w.dest)))
		}
		return linkErr(err)
	}
	if old != "" {
		os.RemoveAll(old)
	}
	return nil
}

// rename 遇到防毒軟體剛好在看檔案時會再試幾次。
func rename(from, to string) (err error) {
	for i := range 6 {
		if err = os.Rename(from, to); err == nil || !errors.Is(err, os.ErrPermission) {
			break
		}
		time.Sleep(time.Duration(i*50) * time.Millisecond)
	}
	return err
}

func linkErr(err error) error {
	if e, ok := errors.AsType[*os.LinkError](err); ok {
		return e.Err
	}
	return err
}

// Abort 放棄這次寫出，清掉暫存；原本的檔案不受影響。Close 之後呼叫沒有作用。
func (w *Writer) Abort() {
	w.mu.Lock()
	if w.done {
		w.mu.Unlock()
		return
	}
	w.done = true
	w.mu.Unlock()
	w.wg.Wait()
	os.RemoveAll(w.tmp)
}

// Copy 把一份資料原封不動寫到另一個位置，資料夾、zip、ChatLab 都可以當來源。
// 不能當檔名的聊天編號會換成 NewID，parent 也跟著換。回傳讀的時候遇到的問題。
func Copy(ctx context.Context, a *Archive, dest string, replace bool) (Issues, error) {
	m := a.Manifest()
	issues := a.Issues()
	w, err := Create(dest, WriteOptions{Exported: m.Exported, Generator: m.Generator, Extra: m.Extra, Unknown: m.Unknown, Replace: replace})
	if err != nil {
		return issues, err
	}
	defer w.Abort()
	for p, err := range a.People(ctx, &issues) {
		if err != nil {
			return issues, err
		}
		if err := w.Person(*p); err != nil {
			return issues, err
		}
	}
	safe := map[string]string{"": ""}
	used := map[string]bool{}
	for _, c := range m.Chats {
		id := c.ID
		if !SafeID(id) || used[strings.ToLower(id)] {
			id = NewID(c.Platform, c.ID)
		}
		used[strings.ToLower(id)] = true
		safe[c.ID] = id
	}
	var mu sync.Mutex
	media := map[string]bool{}
	res := ReadChats(ctx, a, m.Chats, 0, func(ctx context.Context, c Chat, s *Stream) (struct{}, error) {
		var msgs Messages
		if _, ok := a.files[c.ID]; ok {
			msgs = func(yield func(*Message, error) bool) {
				for m, err := range s.All() {
					if m != nil {
						for _, p := range m.Parts {
							if p.Path != "" {
								mu.Lock()
								media[p.Path] = true
								mu.Unlock()
							}
						}
					}
					if !yield(m, err) {
						return
					}
				}
			}
		}
		c.ID = safe[c.ID]
		c.Parent = or(safe[c.Parent], c.Parent)
		return struct{}{}, w.Chat(ctx, c, msgs)
	})
	for _, r := range res {
		issues.merge(r.Issues)
		if r.Err != nil {
			return issues, r.Err
		}
	}
	done := map[string]bool{}
	for _, name := range slices.Sorted(maps.Keys(media)) {
		f, err := a.Media(name)
		if err != nil || done[strings.ToLower(name)] {
			continue // 沒有附檔案很正常，path 照樣留著
		}
		done[strings.ToLower(name)] = true
		err = w.Media(name, f)
		f.Close()
		if err != nil {
			return issues, err
		}
	}
	return issues, w.Close()
}
