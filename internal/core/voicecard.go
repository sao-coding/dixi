package core

import "dixi/internal/tone"

// VoiceCard 算出「你的語氣」分享長圖需要的最長一次暢聊（不含對象名字）。
func (c *Core) VoiceCard(s *State) (tone.VoiceCard, error) {
	if s == nil || s.Result == nil {
		return tone.VoiceCard{}, nil
	}
	now := *s
	c.Carry(&now)
	lib, err := c.from(now.Target)
	if err != nil {
		return tone.VoiceCard{}, err
	}
	return tone.VoiceCardOf(lib, now.Result.Since, now.SkipPeople), nil
}
