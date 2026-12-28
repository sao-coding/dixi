package store

import (
	"database/sql"
	"encoding/json"

	"dixi/internal/chat"
)

// folk 讀出帳號和他們用過的名字。senders 是每個名字，alias 是某個來源的名字編號現在該叫什麼。
func (d *DB) folk() (f *chat.Folk, senders map[int64]string, alias map[string]map[int64]string, err error) {
	f, senders, alias = &chat.Folk{}, map[int64]string{}, map[string]map[int64]string{}
	as, err := d.accounts()
	if err != nil {
		return nil, nil, nil, err
	}
	for _, a := range as {
		f.Add(a)
	}
	if err := d.each(`SELECT n, name FROM senders`, func(r *sql.Rows) error {
		var n int64
		var s string
		err := r.Scan(&n, &s)
		senders[n] = s
		return err
	}); err != nil {
		return nil, nil, nil, err
	}
	type use struct {
		source string
		n      int64
	}
	var all []use
	if err := d.each(`SELECT a.source, a.id, l.sender FROM aliases l JOIN accounts a ON a.n=l.account ORDER BY l.account, l.sender`, func(r *sql.Rows) error {
		var u use
		var id string
		err := r.Scan(&u.source, &id, &u.n)
		f.Called(u.source, id, senders[u.n])
		all = append(all, u)
		return err
	}); err != nil {
		return nil, nil, nil, err
	}
	for _, u := range all {
		if alias[u.source] == nil {
			alias[u.source] = map[int64]string{}
		}
		alias[u.source][u.n] = f.Now(u.source, senders[u.n])
	}
	return f, senders, alias, nil
}

func (d *DB) accounts() (out []chat.Account, err error) {
	err = d.each(`SELECT source, id, name, seen, more FROM accounts ORDER BY n`, func(r *sql.Rows) error {
		var a chat.Account
		err := r.Scan(&a.Source, &a.ID, &a.Name, &a.Seen, &a.JSON)
		out = append(out, a)
		return err
	})
	return out, err
}

// Full 一則一則讀出存著的所有東西，匯出時用。跟 Library 不一樣：名字是當時的，More 都有，沒有套用合併和「不算」的設定。
// 先給 conv，再依時間給它的訊息；conv 回傳 false 就跳過這個對話。帳號在 Folk。中途不能再用這個資料庫。
func (d *DB) Full(conv func(*chat.Conv) bool, msg func(*chat.Conv, chat.Msg) error) error {
	var cs []*chat.Conv
	var ns []int64
	err := d.each(`SELECT n, id, source, title, members, person, channel, folder, type, off, kind, parent, precision, more FROM conversations WHERE gone=0 ORDER BY n`, func(r *sql.Rows) error {
		c, n, members := &chat.Conv{}, int64(0), ""
		err := r.Scan(&n, &c.ID, &c.Source, &c.Title, &members, &c.Person, &c.Channel, &c.Folder, &c.Type, &c.Off, &c.Kind, &c.Parent, &c.Precision, &c.JSON)
		json.Unmarshal([]byte(members), &c.People)
		cs, ns = append(cs, c), append(ns, n)
		return err
	})
	if err != nil {
		return err
	}
	for i, c := range cs {
		if !conv(c) {
			continue
		}
		if err := d.each(`SELECT m.t, s.name, m.kind, m.pic, m.body, coalesce(m.mid, ''), coalesce(a.id, ''), coalesce(m.reply, ''), coalesce(m.edited, 0), coalesce(m.more, ''), m.lone IS NOT NULL
			FROM messages m JOIN senders s ON s.n=m.sender LEFT JOIN accounts a ON a.n=m.account WHERE m.conv=? ORDER BY m.t, m.n`, func(r *sql.Rows) error {
			m := chat.Msg{More: &chat.More{}}
			x := m.More
			if err := r.Scan(&m.T, &m.Who, &m.Kind, &m.Pic, &m.Text, &x.ID, &x.By, &x.Reply, &x.Edited, &x.JSON, &m.Lone); err != nil {
				return err
			}
			return msg(c, m)
		}, ns[i]); err != nil {
			return err
		}
	}
	return nil
}

// Folk 是所有平台有給編號的帳號。
func (d *DB) Folk() (*chat.Folk, error) {
	f, _, _, err := d.folk()
	return f, err
}
