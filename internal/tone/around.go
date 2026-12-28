package tone

import "dixi/internal/chat"

// Around 找出你跟某個人在那一刻說的那一則，連同前後的對話。找不到就是 nil。
func Around(lib *chat.Library, person string, t int64, start string) *Pair {
	for _, c := range lib.Convs {
		if c.Person != person || c.Aside {
			continue
		}
		for i, m := range c.Msgs {
			if m.T == t && m.Me && m.Kind == chat.Text && len(m.Text) >= len(start) && m.Text[:len(start)] == start {
				p := &Pair{Partner: c.Name, PartnerID: c.Person, Room: c.Room(), Channel: c.Channel, Source: c.Source, T: t, conv: c, from: i, to: i}
				p.Fill()
				return p
			}
		}
	}
	return nil
}
