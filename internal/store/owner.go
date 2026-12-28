package store

import (
	"database/sql"

	"dixi/internal/chat"
)

// Owners 說每個帳號（合併前的人物編號）現在算在誰身上。
func (d *DB) Owners() (map[string]chat.Who, error) {
	out := map[string]chat.Who{}
	err := d.each(`SELECT c.id, c.person, coalesce(p.name, c.title), coalesce(p.relation, '') FROM conversations c LEFT JOIN people p ON p.id=c.person WHERE c.gone=0`, func(r *sql.Rows) error {
		var id string
		var w chat.Who
		err := r.Scan(&id, &w.Person, &w.Name, &w.Relation)
		out[(&chat.Conv{ID: id}).ID0()] = w
		return err
	})
	return out, err
}

// MergeAll 一次合併很多組，每組是 {留下的, 併過去的}。關係的規則跟 Merge 一樣，能不能合由呼叫的人先確認。
func (d *DB) MergeAll(ps [][2]string) error {
	return d.tx(func(tx *sql.Tx) error {
		for _, p := range ps {
			if _, err := tx.Exec(`UPDATE people SET relation=f.relation FROM (SELECT relation FROM people WHERE id=?2) AS f WHERE id=?1 AND (people.relation='' OR f.relation=?3)`, p[0], p[1], chat.Private); err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE conversations SET person=?1 WHERE person=?2`, p[0], p[1]); err != nil {
				return err
			}
		}
		return nil
	})
}
