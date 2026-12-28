package core

import (
	"context"
	"fmt"

	"dixi/internal/chat"
	"dixi/internal/tone"
)

// VoiceCard 算出「你的語氣」分享長圖需要的最長一次暢聊（不含對象名字）。
func (c *Core) VoiceCard(s *State) (tone.VoiceCard, error) {
	if s == nil || s.Result == nil {
		return tone.VoiceCard{}, nil
	}
	now := *s
	c.Carry(&now)
	since, skip := now.Result.Since, now.SkipPeople
	x, _, err := made(context.Background(), c, now.Target, fmt.Sprint("voicecard|", since, "|", skip), func(lib *chat.Library) tone.VoiceCard { return tone.VoiceCardOf(lib, since, skip) })
	return x, err
}
