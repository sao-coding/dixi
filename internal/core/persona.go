package core

import (
	"fmt"
	"maps"
	"slices"

	"dixi/internal/tone"
)

// 做人格時分清楚對象：使用者在這幾件事上的選擇。

func (s Settings) tags(o *tone.Options) {
	o.PartnerVoice, o.Typed, o.SkipWeeks = s.PartnerVoice, s.Typed, s.SkipWeeks
}

// tagKey 是會影響挑對話的那幾項，拿來認算過的能不能沿用。
func (s Settings) tagKey() string { return fmt.Sprint(s.Typed, s.SkipWeeks) }

// SetTyped 記下某一則被當成貼上的訊息其實是自己打的；on 是 false 就取消。
func (c *Core) SetTyped(key string, on bool) error {
	return c.SetSettings(func(s *Settings) { s.Typed = toggled(s.Typed, key, on) })
}

// SetSkipWeek 決定某一週做人格時用不用。week 是星期一的日期。
func (c *Core) SetSkipWeek(week string, skip bool) error {
	return c.SetSettings(func(s *Settings) { s.SkipWeeks = toggled(s.SkipWeeks, week, skip) })
}

// SetPartnerVoice 決定對另一半的口氣要不要寫進檔案。
func (c *Core) SetPartnerVoice(on bool) error {
	return c.SetSettings(func(s *Settings) { s.PartnerVoice = on })
}

// NotPartner 記住這個人不是另一半，不再問。
func (c *Core) NotPartner(person string) error {
	return c.SetSettings(func(s *Settings) {
		if !slices.Contains(s.NotPartner, person) {
			s.NotPartner = append(slices.Clone(s.NotPartner), person)
		}
	})
}

// 每次換一份新的，讀設定的人拿著的舊那份不會被改到
func toggled(m map[string]bool, key string, on bool) map[string]bool {
	n := maps.Clone(m)
	if n == nil {
		n = map[string]bool{}
	}
	if n[key] = on; !on {
		delete(n, key)
	}
	return n
}

// Pasted 是被當成貼上、做人格時略過的訊息，只在本機顯示。
func (c *Core) Pasted(s *State) ([]tone.PastedMsg, error) {
	c.data.Lock()
	defer c.data.Unlock()
	lib, err := c.view(s.Target)
	if err != nil {
		return nil, err
	}
	now := *s
	c.Carry(&now)
	o := now.options()
	c.Settings().tags(&o)
	since := int64(0)
	if s.Result != nil {
		since = s.Result.Since
	}
	return tone.NewSkip(lib, o).PastedList(lib, o, since), nil
}
