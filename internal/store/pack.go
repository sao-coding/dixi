package store

import (
	"database/sql"
	"strings"

	"dixi/internal/chat"
)

// rehouse 對好 Discord 官方資料包裡不知道是哪個伺服器的頻道。DiscordChatExporter 的檔案有寫，先匯入哪一份都要接得起來：
// 這次讀到的可以照資料庫裡的改，資料庫裡的也可以照這次讀到的改。
func rehouse(tx *sql.Tx, lib *chat.Library) error {
	home := chat.Homes{}
	var ids, old []string
	for _, c := range lib.Convs {
		if c.Source == chat.DiscordSource {
			home.Add(c.ID)
			ids = append(ids, c.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := tx.Query(`SELECT id FROM conversations WHERE source=?`, chat.DiscordSource)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		home.Add(id)
		old = append(old, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	to := home.Find(append(ids, old...))
	lib.Rehouse(to)
	for _, id := range old {
		if to[id] == "" {
			continue
		}
		space, _, _ := strings.Cut(to[id], "/")
		was, now := (&chat.Conv{ID: id}).ID0(), (&chat.Conv{ID: to[id]}).ID0()
		// 標過的關係要跟著走，只要有一邊說不算就是不算
		for _, q := range []struct {
			sql  string
			args []any
		}{
			{`INSERT OR IGNORE INTO people(id, name, relation) SELECT ?2, name, relation FROM people WHERE id=?1`, []any{was, now}},
			{`UPDATE people SET relation=f.relation FROM (SELECT relation FROM people WHERE id=?1) AS f WHERE id=?2 AND (people.relation='' OR f.relation=?3)`, []any{was, now, chat.Private}},
			{`UPDATE OR IGNORE conversations SET id=?2, parent=?3, person=iif(person=?4, ?5, person) WHERE id=?1`, []any{id, to[id], space, was, now}},
		} {
			if _, err := tx.Exec(q.sql, q.args...); err != nil {
				return err
			}
		}
	}
	if len(to) > 0 {
		_, err = tx.Exec(`DELETE FROM people WHERE id NOT IN (SELECT person FROM conversations) AND id NOT IN (SELECT person FROM conversations WHERE gone=0)`)
	}
	return err
}

// takeover 是這個對話以前只有你說的話，現在有對方的那份來了：名稱、名單都用那一份的，跟反過來匯入的結果一樣。
func (p *putter) takeover(n int64, c *chat.Conv, members string) (bool, error) {
	var one int
	switch err := p.tx.QueryRow(`SELECT 1 FROM messages WHERE conv=? AND lone IS NULL LIMIT 1`, n).Scan(&one); err {
	case nil:
		return false, nil
	case sql.ErrNoRows:
	default:
		return false, err
	}
	if err := p.tx.QueryRow(`SELECT 1 FROM messages WHERE conv=? LIMIT 1`, n).Scan(&one); err != nil {
		if err == sql.ErrNoRows {
			err = nil
		}
		return false, err
	}
	if _, err := p.tx.Exec(`UPDATE people SET name=?1 WHERE id=(SELECT person FROM conversations WHERE n=?2) AND name=(SELECT title FROM conversations WHERE n=?2)`, c.Title, n); err != nil {
		return false, err
	}
	_, err := p.tx.Exec(`UPDATE conversations SET title=?, members=?, channel=?, folder=?, type=?, kind=?, parent=?, precision=?, more=? WHERE n=?`,
		c.Title, members, c.Channel, c.Folder, c.Type, c.Form(), c.Parent, c.Precision, c.JSON, n)
	return true, err
}
