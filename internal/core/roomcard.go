package core

import "dixi/internal/tone"

// RoomCard 算出群組或 Discord 伺服器分享長圖需要的完整時間、跨年時段變化、發言排行、開話題與頻道統計。
func (c *Core) RoomCard(target, room string) (tone.RoomCard, error) {
	lib, err := c.from(target)
	if err != nil {
		return tone.RoomCard{}, err
	}
	return tone.RoomCardOf(lib, room), nil
}
