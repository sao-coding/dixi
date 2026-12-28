package core

import "dixi/internal/tone"

// PairCard 算出一對一對象分享長圖需要的各時段分佈、跨年時段變化與最熱鬧的一天。
func (c *Core) PairCard(target, person string) (tone.PairCard, error) {
	lib, err := c.from(target)
	if err != nil {
		return tone.PairCard{}, err
	}
	return tone.PairCardOf(lib, person), nil
}
