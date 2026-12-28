package chatfile

import (
	"bufio"
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"reflect"
	"strings"
	"time"
	"unicode"
)

// Limits 是讀檔案時的上限，0 就用預設值。
type Limits struct {
	Line     int   // 一行（或 .json 裡的一則）最多幾個位元組，預設 16 MiB
	Depth    int   // JSON 最多包幾層，預設 128
	Objects  int   // 一行最多幾個物件，預設 100,000
	Forward  int   // 合併轉發最多包幾層，預設 16
	Manifest int64 // manifest.json 最大，預設 128 MiB
	Chats    int   // 最多幾個聊天，預設 200,000
	File     int64 // 一個檔案解開後最大，預設 32 GiB
	Ratio    int64 // zip 解開後最多是原本的幾倍，預設 400
}

func (l Limits) fill() Limits {
	l.Line = or(l.Line, 16<<20)
	l.Depth = or(l.Depth, 128)
	l.Objects = or(l.Objects, 100_000)
	l.Forward = or(l.Forward, 16)
	l.Manifest = or(l.Manifest, 128<<20)
	l.Chats = or(l.Chats, 200_000)
	l.File = or(l.File, 32<<30)
	l.Ratio = or(l.Ratio, 400)
	return l
}

func or[T comparable](v, def T) T {
	var zero T
	if v == zero {
		return def
	}
	return v
}

var (
	// ErrFormat：不是這個套件看得懂的檔案。
	ErrFormat = errors.New("這不是 dixi-chat 或 ChatLab 的檔案")
	// ErrNewer：檔案的大版本比這個套件新。
	ErrNewer = errors.New("這份檔案是比較新的格式，要更新軟體才能讀")
	// ErrTooBig：超過上限，可能是壞掉或故意做出來的檔案。
	ErrTooBig = errors.New("檔案大得不正常，先不讀")
	// ErrPassword：zip 有設密碼。
	ErrPassword = errors.New("這個 zip 有設密碼，請先解開")

	errLong    = errors.New("太長")
	errDeep    = errors.New("包太多層")
	errObjects = errors.New("一行裡的東西太多")
)

func quiet(err error) error {
	// 作業系統的錯誤會帶完整路徑，路徑裡可能有人名。
	if e, ok := errors.AsType[*fs.PathError](err); ok {
		return e.Err
	}
	return err
}

// bounded 在讀超過 left 時停下來。
type bounded struct {
	r    io.Reader
	left int64
}

func (b *bounded) Read(p []byte) (int, error) {
	if b.left <= 0 {
		return 0, ErrTooBig
	}
	n, err := b.r.Read(p[:min(int64(len(p)), b.left)])
	b.left -= int64(n)
	return n, err
}

// lines 一行一行讀，太長的一行會跳過去，不放進記憶體。
type lines struct {
	br  *bufio.Reader
	max int
	buf []byte
	n   int
}

func newLines(r io.Reader, max int) *lines {
	return &lines{br: bufio.NewReaderSize(r, 64<<10), max: max}
}

// next 回傳下一個不是空白的行；內容只在下次呼叫前有效。
func (l *lines) next() ([]byte, error) {
	for {
		l.buf = l.buf[:0]
		l.n++
		var long, done bool
		var line []byte
		for !done {
			chunk, err := l.br.ReadSlice('\n')
			switch {
			case err == nil:
				done = true
			case errors.Is(err, io.EOF):
				if len(chunk) == 0 && len(l.buf) == 0 && !long {
					return nil, io.EOF
				}
				done = true
			case !errors.Is(err, bufio.ErrBufferFull):
				return nil, err
			}
			if long = long || len(l.buf)+len(chunk) > l.max; long {
				continue
			}
			if done && len(l.buf) == 0 {
				line = chunk // 通常走這裡，不必多抄一次
			} else {
				l.buf = append(l.buf, chunk...)
				line = l.buf
			}
		}
		if long {
			l.buf = nil
			return nil, errLong
		}
		if l.n == 1 {
			line = bytes.TrimPrefix(line, []byte("\ufeff"))
		}
		if line = bytes.TrimSpace(line); len(line) > 0 {
			return line, nil
		}
	}
}

// decode 先擋掉太多層、太多東西的內容再解析。壞掉的字會換成 �，並回傳 true。
func decode(b []byte, v any, lim Limits) (replaced bool, err error) {
	objs, arrs := bytes.Count(b, []byte{'{'}), bytes.Count(b, []byte{'['})
	if objs > lim.Objects {
		return false, errObjects
	}
	if objs+arrs > lim.Depth && depth(b) > lim.Depth {
		return false, errDeep
	}
	err = json.Unmarshal(b, v)
	if _, bad := errors.AsType[*jsontext.SyntacticError](err); bad && !errors.Is(err, jsontext.ErrDuplicateName) {
		reflect.ValueOf(v).Elem().SetZero()
		if json.Unmarshal(b, v, jsontext.AllowInvalidUTF8(true)) == nil {
			return true, nil
		}
	}
	return false, err
}

func depth(b []byte) (deepest int) {
	d, quoted := 0, false
	for i := 0; i < len(b); i++ {
		switch c := b[i]; {
		case quoted && c == '\\':
			i++
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '{' || c == '[':
			d++
			deepest = max(deepest, d)
		case c == '}' || c == ']':
			d--
		}
	}
	return deepest
}

// mayHaveControls 很快地看一下有沒有可能藏了控制字元。
func mayHaveControls(b []byte) bool {
	return bytes.Contains(b, []byte(`\u00`)) || bytes.Contains(b, []byte(`\b`)) || bytes.Contains(b, []byte(`\f`)) ||
		bytes.IndexByte(b, 0x7f) >= 0 || bytes.IndexByte(b, 0xc2) >= 0
}

func stripControls(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
			return -1
		}
		return r
	}, s)
}

// scrub 拿掉所有文字裡的控制字元（換行和 Tab 會留著），回傳有沒有動到。
// raw、extra 和不認得的欄位不會動，它們寫出去時本來就會轉義。
func scrub(v reflect.Value) (changed bool) {
	switch v.Kind() {
	case reflect.String:
		if s := v.String(); s != "" {
			if t := stripControls(s); t != s {
				v.SetString(t)
				return true
			}
		}
	case reflect.Pointer:
		if !v.IsNil() {
			return scrub(v.Elem())
		}
	case reflect.Slice:
		if v.Type().Elem().Kind() == reflect.Uint8 {
			return false
		}
		for i := range v.Len() {
			changed = scrub(v.Index(i)) || changed
		}
	case reflect.Struct:
		if v.Type() == reflect.TypeFor[time.Time]() {
			return false
		}
		for i := range v.NumField() {
			changed = scrub(v.Field(i)) || changed
		}
	}
	return changed
}

func scrubAny(v any) bool { return scrub(reflect.ValueOf(v)) }

func saneTime(t time.Time) bool {
	y := t.UTC().Year()
	return y >= 1970 && y <= 2100
}

// SafeMedia 說明 path 是不是安全的媒體位置：一定在 media/ 底下，不能跳到外面。
func SafeMedia(p string) bool {
	return len(p) <= 400 && strings.HasPrefix(p, "media/") && fs.ValidPath(p) && !strings.ContainsAny(p, "\\:*?\"<>|\x00")
}

// settle 檢查一則訊息的時間、轉發層數和媒體位置，把不能信的欄位拿掉。
// 回傳 false 代表整則不能用。
func settle(m *Message, lim Limits, level int, field string, report func(Level, string, string)) bool {
	if level == 0 && m.Time.IsZero() {
		report(Error, field+"time", "沒有填，這是唯一一定要有的欄位")
		return false
	}
	if !m.Time.IsZero() && !saneTime(m.Time) {
		report(Error, field+"time", "時間不合理（要在 1970 到 2100 年之間）")
		if level == 0 {
			return false
		}
		m.Time = time.Time{}
	}
	if level > lim.Forward {
		report(Error, field+"messages", "合併轉發包太多層")
		return false
	}
	for i := range m.Parts {
		p := &m.Parts[i]
		at := func(name string) string { return fmt.Sprintf("%sparts[%d].%s", field, i, name) }
		if p.Path != "" && !SafeMedia(p.Path) {
			report(Error, at("path"), "只能指到 media/ 底下，已忽略")
			p.Path = ""
		}
		for j := range p.Messages {
			if !settle(&p.Messages[j], lim, level+1, at(fmt.Sprintf("messages[%d].", j)), report) {
				return false
			}
		}
	}
	return true
}
