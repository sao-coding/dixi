package core

import "dixi/internal/tone"

// Journey 是你和一個人從頭到現在。跟找訊息一樣只讀記憶體裡的紀錄，不會擋到別的事。沒有說過話就是 nil。
func (c *Core) Journey(target, person string) (*tone.Journey, error) {
	lib, err := c.from(target)
	if err != nil {
		return nil, err
	}
	return tone.JourneyOf(lib, person), nil
}

// Ranks 是一個群組的排行，since 是分析從哪一天開始。頻道全關掉了就是 nil。
func (c *Core) Ranks(target, room string, since int64) (*tone.Ranks, error) {
	lib, err := c.from(target)
	if err != nil {
		return nil, err
	}
	return tone.RanksOf(lib, room, since), nil
}
