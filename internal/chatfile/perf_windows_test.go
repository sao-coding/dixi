package chatfile

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// 量時間和最高記憶體。每一項要分開跑，最高記憶體才準：
//
//	CHATFILE_PERF=D:/tmp go test -count=1 -v -run 'TestPerf/write-many.zip$' .
//
// 先跑 write-，再跑同名的 read-。
func TestPerf(t *testing.T) {
	dir := os.Getenv("CHATFILE_PERF")
	if dir == "" {
		t.Skip("設 CHATFILE_PERF=<資料夾> 才會跑")
	}
	const total = 1_000_000
	for _, set := range []struct {
		name  string
		chats int
	}{{"many", 1000}, {"big", 1}} {
		for _, ext := range []string{"", ".zip", ".json", ".jsonl"} {
			if set.chats > 1 && len(ext) > 4 {
				continue // ChatLab 一個檔案只有一個聊天
			}
			lab := ext == ".json" || ext == ".jsonl"
			if set.chats > 1 && lab {
				continue
			}
			dest := filepath.Join(dir, set.name+ext)
			t.Run("write-"+set.name+ext, func(t *testing.T) {
				defer measure(t, dest)()
				if lab {
					c, msgs := fakeChat(0), fakeMessages(0, total)
					plan, err := PlanChatLab(bg, c, nil, msgs)
					if err != nil {
						t.Fatal(err)
					}
					if err := WriteChatLab(bg, dest, plan, msgs, ChatLabOptions{Replace: true}); err != nil {
						t.Fatal(err)
					}
					return
				}
				w, err := Create(dest, WriteOptions{Replace: true})
				if err != nil {
					t.Fatal(err)
				}
				work := make(chan int)
				done := make(chan error)
				for range 8 {
					go func() {
						var err error
						for i := range work {
							err = w.Chat(bg, fakeChat(i), fakeMessages(i, total/set.chats))
						}
						done <- err
					}()
				}
				for i := range set.chats {
					work <- i
				}
				close(work)
				for range 8 {
					<-done
				}
				for i := range 1000 {
					w.Person(Person{ID: "p" + strconv.Itoa(i), Platform: "line", Name: "人" + strconv.Itoa(i)})
				}
				if err := w.Close(); err != nil {
					t.Fatal(err)
				}
			})
			t.Run("read-"+set.name+ext, func(t *testing.T) {
				defer measure(t, dest)()
				a := open(t, dest)
				t.Logf("打開（列出聊天）%v", time.Since(started))
				n := 0
				for _, r := range ReadChats(bg, a, a.Chats(), 0, func(_ context.Context, _ Chat, s *Stream) (n int, err error) {
					for _, err := range s.All() {
						if err != nil {
							return n, err
						}
						n++
					}
					return n, nil
				}) {
					if r.Err != nil || r.Issues.Errors > 0 {
						t.Fatal(r.Err, r.Issues.List)
					}
					n += r.Value
				}
				if n != total {
					t.Fatal(n)
				}
			})
		}
	}
}

var started time.Time

func measure(t *testing.T, name string) func() {
	started = time.Now()
	return func() {
		took := time.Since(started)
		var size int64
		filepath.Walk(name, func(_ string, i os.FileInfo, err error) error {
			if err == nil && !i.IsDir() {
				size += i.Size()
			}
			return nil
		})
		t.Logf("結果 %s 時間 %.2f 秒，最高記憶體 %d MB，檔案 %d MB", t.Name(), took.Seconds(), peak()>>20, size>>20)
	}
}

// peak 是這個程式到目前為止用過最多的實體記憶體。
func peak() uint64 {
	var c struct {
		cb, faults                       uint32
		peakWorkingSet, workingSet       uintptr
		quotaPeakPaged, quotaPaged       uintptr
		quotaPeakNonPaged, quotaNonPaged uintptr
		pagefile, peakPagefile           uintptr
	}
	c.cb = uint32(unsafe.Sizeof(c))
	h, _ := syscall.GetCurrentProcess()
	syscall.NewLazyDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo").Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(c.cb))
	return uint64(c.peakWorkingSet)
}

func fakeChat(i int) Chat {
	return Chat{ID: fmt.Sprintf("line-%04d", i), Platform: "line", Kind: "group", Name: fmt.Sprintf("群組 %d", i), Me: []string{"p0"},
		Members: []Member{{Person: "p0"}, {Person: "p1"}, {Person: "p2"}}}
}

func fakeMessages(chat, n int) Messages {
	words := []rune("今天明天吃什麼好了要不要一起去看電影我覺得可以但是有點累先這樣晚安早安哈嗯喔真的假的太扯笑死等等再說")
	return func(yield func(*Message, error) bool) {
		r := rand.New(rand.NewPCG(uint64(chat), 1))
		when := at
		for i := range n {
			when = when.Add(time.Duration(r.IntN(90_000)) * time.Millisecond)
			text := make([]rune, 3+r.IntN(25))
			for j := range text {
				text[j] = words[r.IntN(len(words))]
			}
			m := &Message{ID: strconv.FormatUint(r.Uint64(), 10), From: "p" + strconv.Itoa(r.IntN(3)), Time: when, Text: string(text)}
			switch i % 20 {
			case 3:
				m.ReplyTo = &Reply{ID: strconv.FormatUint(r.Uint64(), 10), Text: "引用的一句話"}
			case 7:
				m.Parts, m.Text = []Part{{Type: "photo", Width: 1280, Height: 720}}, "[照片]"
			case 11:
				m.Reactions = []Reaction{{Emoji: "👍", Count: new(int64(2)), By: []string{"p1", "p2"}}}
			}
			if !yield(m, nil) {
				return
			}
		}
	}
}
