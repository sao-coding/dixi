package core

import (
	"errors"
	"strings"

	"dixi/internal/tone"
)

// Around 是點圖上某一點前後的完整對話。
func (c *Core) Around(target, person string, d tone.Dot) (*tone.Pair, error) {
	c.data.Lock()
	defer c.data.Unlock()
	lib, err := c.view(target)
	if err != nil {
		return nil, err
	}
	if p := tone.Around(lib, person, d.T, strings.TrimSuffix(d.Text, "…")); p != nil {
		return p, nil
	}
	return nil, errors.New("找不到這一則了，可能是紀錄換過。")
}
