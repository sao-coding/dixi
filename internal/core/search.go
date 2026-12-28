package core

import (
	"context"
	"errors"

	"dixi/internal/chat"
	"dixi/internal/tone"
)

// 找訊息只讀記憶體裡的紀錄，對話清單會存起來。拿到紀錄就放開鎖，找的時候不會擋到別的事。

// ErrLocked 是這個對象標成私密，要使用者自己說要看才打開。
var ErrLocked = errors.New("這段對話標成私密，沒有打開。")

func (c *Core) from(target string) (*chat.Library, error) {
	lib, _, err := c.snapshot()
	if err != nil || target == "" {
		return lib, err
	}
	return lib.As(target), nil
}

// Hunt 在所有原始紀錄裡找訊息。打了新的字就取消 ctx，舊的會馬上停。
func (c *Core) Hunt(ctx context.Context, target string, q tone.Query) (tone.Found, error) {
	lib, err := c.from(target)
	if err != nil {
		return tone.Found{}, err
	}
	return tone.Hunt(lib, ctx, q)
}

// Shelf 是有哪些對話可以挑，和哪幾年有紀錄。
type Shelf struct {
	Threads []tone.Thread
	Years   []int
}

func (c *Core) Shelf(target string) (Shelf, error) {
	x, _, err := made(context.Background(), c, target, "shelf", func(lib *chat.Library) Shelf { return Shelf{tone.Threads(lib), tone.Years(lib)} })
	return x, err
}

// Record 打開一整段對話，id 和 t 見 tone.OpenThread。q 有字的話，marks 是裡面符合的是第幾則。
func (c *Core) Record(ctx context.Context, target, id string, t int64, q tone.Query) (th *tone.Thread, marks []int, err error) {
	lib, err := c.from(target)
	if err != nil {
		return nil, nil, err
	}
	if th = tone.OpenThread(lib, id, t); th == nil {
		return nil, nil, errors.New("找不到這段對話了，可能是紀錄換過。")
	}
	if th.Private && !q.Private {
		return nil, nil, ErrLocked
	}
	marks, err = th.Marks(ctx, q)
	return th, marks, err
}
