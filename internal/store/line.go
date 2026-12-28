package store

import (
	"database/sql"
	"encoding/json"
	"slices"

	"dixi/internal/chat"
)

// rejoin 讓這次讀到的 LINE 聊天接回以前匯入的。檔案裡沒有編號，要拿以前的訊息來對。
func rejoin(tx *sql.Tx, lib *chat.Library) error {
	if !slices.ContainsFunc(lib.Convs, func(c *chat.Conv) bool { return c.Source == chat.LineSource }) {
		return nil
	}
	var old []*chat.Conv
	at := map[int64]*chat.Conv{}
	rows, err := tx.Query(`SELECT n, id, title, members, type FROM conversations WHERE source=? ORDER BY n`, chat.LineSource)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var n int64
		var members string
		c := &chat.Conv{Source: chat.LineSource}
		if err := rows.Scan(&n, &c.ID, &c.Title, &members, &c.Type); err != nil {
			return err
		}
		json.Unmarshal([]byte(members), &c.People)
		at[n] = c
		old = append(old, c)
	}
	if err := rows.Err(); err != nil || len(old) == 0 {
		return err
	}
	ms, err := tx.Query(`SELECT m.conv, m.t, s.name, m.kind, m.body FROM messages m JOIN conversations c ON c.n=m.conv JOIN senders s ON s.n=m.sender WHERE c.source=? ORDER BY m.conv, m.t, m.n`, chat.LineSource)
	if err != nil {
		return err
	}
	defer ms.Close()
	for ms.Next() {
		var n int64
		var m chat.Msg
		if err := ms.Scan(&n, &m.T, &m.Who, &m.Kind, &m.Text); err != nil {
			return err
		}
		if c := at[n]; c != nil {
			c.Msgs = append(c.Msgs, m)
		}
	}
	if err := ms.Err(); err != nil {
		return err
	}
	lib.Rejoin(old)
	return nil
}
