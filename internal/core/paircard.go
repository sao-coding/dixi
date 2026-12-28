package core

import (
	"context"

	"dixi/internal/chat"
	"dixi/internal/tone"
)

// PairCard 算出一對一對象分享長圖需要的各時段分佈、跨年時段變化與最熱鬧的一天。
func (c *Core) PairCard(target, person string) (tone.PairCard, error) {
	x, _, err := made(context.Background(), c, target, "paircard|"+person, func(lib *chat.Library) tone.PairCard { return tone.PairCardOf(lib, person) })
	return x, err
}
