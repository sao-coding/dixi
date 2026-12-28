package core

import (
	"slices"

	"dixi/internal/chat"
)

// SetMute 改哪些訊息不算講話。存的紀錄不會動，下次讀出來才套用。
func (c *Core) SetMute(fn func(*chat.Mute)) error {
	return c.SetSettings(func(s *Settings) {
		c.gen++
		m := chat.Mute{Rules: slices.Clone(s.Mute.Rules), Keep: slices.Clone(s.Mute.Keep)}
		fn(&m)
		s.Mute = m
	})
}

// Muted 是現在不算的訊息，和可能也不該算的。
func (c *Core) Muted() (now, maybe []chat.Muted, err error) {
	c.data.Lock()
	defer c.data.Unlock()
	lib, err := c.library()
	if err != nil {
		return nil, nil, err
	}
	return lib.Muted, lib.Repeats(c.Settings().Mute.Keep), nil
}

// TryMute 先看一條規則會去掉哪些，不會真的改。
func (c *Core) TryMute(r chat.Rule) (chat.Match, error) {
	c.data.Lock()
	defer c.data.Unlock()
	lib, err := c.library()
	if err != nil {
		return chat.Match{}, err
	}
	return lib.Match(r), nil
}
