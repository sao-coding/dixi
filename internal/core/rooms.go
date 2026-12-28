package core

import (
	"context"
	"fmt"

	"dixi/internal/chat"
	"dixi/internal/store"
	"dixi/internal/tone"
)

// Channel 決定 Discord 的一個頻道要不要算。紀錄都還在，隨時可以改回來。
func (c *Core) Channel(id string, off bool) error {
	return c.change(func(db *store.DB) error { return db.Channel(id, off) })
}

// Spot 是伺服器的一個頻道，channel 空的是整個伺服器。打開時才算，算過的會存起來。頻道全關掉了就是 nil。
func (c *Core) Spot(target, server, channel string, since int64) (*tone.Spot, error) {
	x, _, err := made(context.Background(), c, target, fmt.Sprintf("spot|%d|%q|%q", since, server, channel), func(lib *chat.Library) *tone.Spot { return tone.SpotOf(lib, server, channel, since) })
	return x, err
}
