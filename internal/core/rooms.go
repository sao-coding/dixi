package core

import (
	"dixi/internal/store"
	"dixi/internal/tone"
)

// Channel 決定 Discord 的一個頻道要不要算。紀錄都還在，隨時可以改回來。
func (c *Core) Channel(id string, off bool) error {
	return c.change(func(db *store.DB) error { return db.Channel(id, off) })
}

// Spot 是伺服器的一個頻道，channel 空的是整個伺服器。打開時才算，不拿著鎖，也不存起來。頻道全關掉了就是 nil。
func (c *Core) Spot(target, server, channel string, since int64) (*tone.Spot, error) {
	lib, err := c.from(target)
	if err != nil {
		return nil, err
	}
	return tone.SpotOf(lib, server, channel, since), nil
}
