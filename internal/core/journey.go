package core

import (
	"context"
	"fmt"

	"dixi/internal/chat"
	"dixi/internal/tone"
)

// Journey 是你和一個人從頭到現在。算過的會存起來。沒有說過話就是 nil。
func (c *Core) Journey(target, person string) (*tone.Journey, error) {
	j, _, err := made(context.Background(), c, target, "journey|"+person, func(lib *chat.Library) *tone.Journey { return tone.JourneyOf(lib, person) })
	return j, err
}

// Ranks 是一個群組的排行，since 是分析從哪一天開始。頻道全關掉了就是 nil。
func (c *Core) Ranks(target, room string, since int64) (*tone.Ranks, error) {
	r, _, err := made(context.Background(), c, target, fmt.Sprint("ranks|", since, "|", room), func(lib *chat.Library) *tone.Ranks { return tone.RanksOf(lib, room, since) })
	return r, err
}
