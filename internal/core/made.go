package core

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"reflect"
	"sync"
	"time"

	"dixi/internal/chat"
	"dixi/internal/tone"
)

// build 認出現在是哪一份程式。算法改了，以前算好的就不能用，用執行檔本身認才不會忘記改版本號。
// 認不出來就是空的，那就不存。
var build = sync.OnceValue(func() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	st, err := os.Stat(exe)
	if err != nil {
		return ""
	}
	return fmt.Sprint(st.Size(), st.ModTime().UnixNano())
})

// mark 是紀錄以外、所有會讓結果不一樣的條件。還沒找過同名的帳號時是空的：讀紀錄時可能會自動合併。
func (c *Core) mark() (mark string, gen int) {
	c.mu.Lock()
	set, gen := c.set, c.gen
	c.mu.Unlock()
	if !set.Paired || build() == "" {
		return "", gen
	}
	b, err := json.Marshal([]any{build(), set.Mine(), set.Mute})
	if err != nil {
		return "", gen
	}
	h := sha256.New()
	h.Write(b)
	for y := 2000; y <= time.Now().Year()+1; y++ { // 換了時區，每天從幾點開始算就不一樣
		for _, m := range []time.Month{1, 4, 7, 10} {
			_, off := time.Date(y, m, 1, 0, 0, 0, 0, time.Local).Zone()
			fmt.Fprint(h, off, ",")
		}
	}
	return hex.EncodeToString(h.Sum(nil)), gen
}

type box[T any] struct{ V T } // gob 不收單獨一個 nil

// made 拿出以前算好的；沒有才讀紀錄來算，算完存起來。name 要寫出所有會影響結果的條件。
// 算的時候不拿著鎖。算到一半紀錄變了就重算，gen 是結果屬於哪一次的內容。
func made[T any](ctx context.Context, c *Core, target, name string, count func(*chat.Library) T) (v T, gen int, err error) {
	k := target + "|" + name
	for {
		if err := ctx.Err(); err != nil {
			return v, 0, err
		}
		had, lib, gen, err := remember[T](c, k)
		if err != nil {
			return v, 0, err
		}
		if had != nil {
			return had.V, gen, nil
		}
		if err := ctx.Err(); err != nil {
			return v, 0, err
		}
		if target != "" {
			lib = lib.As(target)
		}
		x := box[T]{count(lib)}
		if c.keepMade(k, gen, x) {
			return x.V, gen, nil
		}
	}
}

// remember 找以前算好的，沒有的話給紀錄。
func remember[T any](c *Core, k string) (had *box[T], lib *chat.Library, gen int, err error) {
	c.data.Lock()
	defer c.data.Unlock()
	if mark, gen := c.mark(); mark != "" {
		db, err := c.open()
		if err != nil {
			return nil, nil, 0, err
		}
		if b := db.Made(mark, k); b != nil {
			var x box[T]
			err := gob.NewDecoder(bytes.NewReader(b)).Decode(&x)
			if err == nil {
				return &x, nil, gen, nil
			}
			log.Print(err) // 讀不回來就重算
		}
	}
	lib, err = c.library()
	return nil, lib, c.libGen, err
}

// keepMade 存下算好的。紀錄已經變了就不存，回傳 false。存不了只是下次要重算，不用打擾使用者。
func (c *Core) keepMade(k string, gen int, x any) bool {
	b, err := pack(x)
	c.data.Lock()
	defer c.data.Unlock()
	mark, now := c.mark()
	if now != gen {
		return false
	}
	if err == nil && mark != "" && c.db != nil { // 算的時候 Dixi 關掉了，不要又打開
		err = c.db.Keep(mark, k, b)
	}
	if err != nil {
		log.Print(err)
	}
	return true
}

// pack 轉成可以存的樣子，並確認讀回來一模一樣。少了欄位的寧可不存，也不要下次打開少一塊。
func pack(x any) ([]byte, error) {
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(x); err != nil {
		return nil, err
	}
	back := reflect.New(reflect.TypeOf(x))
	if err := gob.NewDecoder(bytes.NewReader(buf.Bytes())).DecodeValue(back); err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(back.Elem().Interface(), x) {
		return nil, fmt.Errorf("%T changed after a round trip, not stored", x)
	}
	return buf.Bytes(), nil
}

// warming 讓關掉資料庫之前可以停掉還在背景算的。
type warming struct {
	sync.Mutex
	stops []context.CancelFunc
	all   sync.WaitGroup
}

func (w *warming) start(ctx context.Context) context.Context {
	w.Lock()
	defer w.Unlock()
	ctx, stop := context.WithCancel(ctx)
	w.stops = append(w.stops, stop)
	w.all.Add(1)
	return ctx
}

func (w *warming) stop() {
	w.Lock()
	defer w.Unlock()
	for _, stop := range w.stops {
		stop()
	}
	w.stops = nil
	w.all.Wait()
}

// Warm 趁紀錄還在記憶體裡，先把常看的算好存起來，之後打開就不用再讀一次。hide 跟 Year 的一樣。
func (c *Core) Warm(ctx context.Context, s *State, hide map[string]bool) error {
	if s.Result == nil {
		return nil
	}
	ctx = c.warm.start(ctx)
	defer c.warm.all.Done()
	if _, err := c.Shelf(s.Target); err != nil || s.Target != "" {
		return err
	}
	if _, err := c.ReviewScopes(ctx, s, hide); err != nil {
		return err
	}
	_, ys, err := c.Year(ctx, s, hide, 0)
	for _, y := range ys {
		if err == nil {
			_, _, err = c.Year(ctx, s, hide, y)
		}
	}
	if err != nil {
		return err
	}
	_, yms, err := c.Month(ctx, s, hide, 0, tone.ReviewScope{})
	for _, ym := range yms[:min(len(yms), 12)] {
		if err == nil {
			_, _, err = c.Month(ctx, s, hide, ym, tone.ReviewScope{})
		}
	}
	if err != nil {
		return err
	}
	ps, err := c.People()
	if err != nil {
		return err
	}
	since := s.Result.Since
	for _, p := range ps {
		if err := ctx.Err(); err != nil {
			return err
		}
		switch {
		case p.Relation == chat.Private: // 要使用者自己說要看才打開
			continue
		case len(p.Channels) > 0:
			_, a := c.Spot("", p.ID, "", since)
			_, b := c.RoomCard("", p.ID)
			err = errors.Join(a, b)
		case p.Room:
			_, a := c.Ranks("", p.ID, since)
			_, b := c.RoomCard("", p.ID)
			err = errors.Join(a, b)
		default:
			_, a := c.Journey("", p.ID)
			_, b := c.PairCard("", p.ID)
			err = errors.Join(a, b)
		}
		if err != nil {
			return err
		}
	}
	_, err = c.VoiceCard(s)
	return err
}
