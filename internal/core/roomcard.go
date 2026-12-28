package core

import (
	"context"

	"dixi/internal/chat"
	"dixi/internal/tone"
)

// RoomCard 算出群組或 Discord 伺服器分享長圖需要的完整時間、跨年時段變化、發言排行、開話題與頻道統計。
func (c *Core) RoomCard(target, room string) (tone.RoomCard, error) {
	x, _, err := made(context.Background(), c, target, "roomcard|"+room, func(lib *chat.Library) tone.RoomCard { return tone.RoomCardOf(lib, room) })
	return x, err
}
