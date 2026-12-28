package store

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"dixi/internal/chat"
)

// Put 把讀到的紀錄加進來。同一則訊息只會存一次，刪掉的人不會再回來。
// 以前匯入時沒有記的編號、帳號、回覆對象和其他資料，再匯入一次就會補上。
func (d *DB) Put(lib *chat.Library, paths []string) (r Report, err error) {
	err = d.tx(func(tx *sql.Tx) error {
		if err := rejoin(tx, lib); err != nil {
			return err
		}
		if err := rehouse(tx, lib); err != nil {
			return err
		}
		p := &putter{tx: tx, r: &r, senders: map[string]int64{}, accounts: map[[2]string]int64{}, called: map[[2]int64]bool{}}
		if err := p.prepare(); err != nil {
			return err
		}
		for _, a := range lib.Folk.List() {
			if err := p.account(a); err != nil {
				return err
			}
		}
		var hasLine bool
		for _, c := range lib.Convs {
			if c.Source == chat.LineSource {
				hasLine = true
			}
			n, fresh, err := p.conv(c)
			if err != nil {
				return err
			}
			if n == 0 {
				continue
			}
			if err := p.messages(n, fresh, c); err != nil {
				return err
			}
		}
		if hasLine {
			if _, err := tx.Exec(`INSERT OR REPLACE INTO facts(k, v) VALUES('line_video', 1)`); err != nil {
				return err
			}
		}
		for _, n := range lib.Extra {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO names(name) VALUES(?)`, n); err != nil {
				return err
			}
		}
		var files []string
		for _, p := range paths { // 只記檔名。完整的位置換一台電腦就沒有用
			files = append(files, filepath.Base(p))
		}
		_, err = tx.Exec(`INSERT INTO imports(path, at, added, repeated) VALUES(?,?,?,?)`, strings.Join(files, "\n"), time.Now().UnixMilli(), r.Added, r.Repeated)
		return err
	})
	return r, err
}

type putter struct {
	tx       *sql.Tx
	r        *Report
	senders  map[string]int64
	accounts map[[2]string]int64 // 來源和編號
	called   map[[2]int64]bool   // 記過哪個帳號用過哪個名字

	add, more, fill, edit, full *sql.Stmt
}

func (p *putter) prepare() (err error) {
	for s, q := range map[**sql.Stmt]string{
		&p.add: `INSERT OR IGNORE INTO messages(conv, t, sender, kind, pic, body, sum, mid, account, reply, edited, more, lone) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		// 沒有編號的，內容多的那一份比較完整（例如後來又有人按了表情）
		&p.more: `UPDATE messages SET more=?1 WHERE conv=?2 AND t=?3 AND sum=?4 AND length(coalesce(more, ''))<length(?1)`,
		&p.fill: `UPDATE messages SET mid=?, account=?, reply=?, edited=?, more=? WHERE n=?`,
		&p.edit: `UPDATE OR IGNORE messages SET kind=?, pic=?, body=?, sum=?, edited=?, more=? WHERE n=?`,
		// 以前只有你說的話，現在有對方的那份來了，整則換掉
		&p.full: `UPDATE OR IGNORE messages SET t=?, sender=?, kind=?, pic=?, body=?, sum=?, account=?, reply=?, edited=?, more=?, lone=NULL WHERE n=?`,
	} {
		if *s, err = p.tx.Prepare(q); err != nil {
			return err
		}
	}
	return nil
}

func (p *putter) sender(name string) (int64, error) {
	if n, ok := p.senders[name]; ok {
		return n, nil
	}
	var n int64
	err := p.tx.QueryRow(`INSERT INTO senders(name) VALUES(?) ON CONFLICT(name) DO UPDATE SET name=name RETURNING n`, name).Scan(&n)
	p.senders[name] = n
	return n, err
}

// account 加進一個帳號。後來才匯入比較舊的檔案，名字不會改回去。
func (p *putter) account(a chat.Account) error {
	var n int64
	err := p.tx.QueryRow(`INSERT INTO accounts(source, id, name, seen, more) VALUES(?,?,?,?,?) ON CONFLICT(source, id) DO UPDATE SET
		name=iif(excluded.seen>=seen, excluded.name, name), more=iif(excluded.seen>=seen AND excluded.more<>'' OR more='', excluded.more, more), seen=max(seen, excluded.seen) RETURNING n`,
		a.Source, a.ID, a.Name, a.Seen, a.JSON).Scan(&n)
	p.accounts[[2]string{a.Source, a.ID}] = n
	return err
}

// conv 找到或加進一個對話。刪掉過的回傳 0。
func (p *putter) conv(c *chat.Conv) (n int64, fresh bool, err error) {
	var gone bool
	var old string
	err = p.tx.QueryRow(`SELECT n, gone, members FROM conversations WHERE id=?`, c.ID).Scan(&n, &gone, &old)
	switch {
	case err == sql.ErrNoRows:
		members, _ := json.Marshal(c.People)
		res, err := p.tx.Exec(`INSERT INTO conversations(id, source, title, members, person, channel, folder, type, kind, parent, precision, more) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
			c.ID, c.Source, c.Title, string(members), c.ID0(), c.Channel, c.Folder, c.Type, c.Form(), c.Parent, c.Precision, c.JSON)
		if err != nil {
			return 0, false, err
		}
		n, _ = res.LastInsertId()
		_, err = p.tx.Exec(`INSERT OR IGNORE INTO people(id, name) VALUES(?,?)`, c.ID0(), c.Title)
		p.r.Convs++
		return n, true, err
	case err != nil || gone:
		return 0, false, err
	}
	if c.OnlyMe { // 有對方的那份說了算
		return n, false, nil
	}
	b, _ := json.Marshal(c.People)
	if done, err := p.takeover(n, c, string(b)); done || err != nil {
		return n, false, err
	}
	// 後來有人加入群組，或是以前沒有記頻道名稱
	if c.Type != "" {
		if _, err := p.tx.Exec(`UPDATE conversations SET channel=?, folder=?, type=? WHERE n=?`, c.Channel, c.Folder, c.Type, n); err != nil {
			return 0, false, err
		}
	}
	var members []string
	json.Unmarshal([]byte(old), &members)
	was := len(members)
	for _, p := range c.People {
		if !slices.Contains(members, p) {
			members = slices.Insert(members, max(0, len(members)-1), p) // 最後一個是你，見 chat.Settle
		}
	}
	if len(members) > was {
		b, _ := json.Marshal(members)
		if _, err := p.tx.Exec(`UPDATE conversations SET members=? WHERE n=?`, string(b), n); err != nil {
			return 0, false, err
		}
	}
	all := *c
	all.People, all.Msgs = members, nil
	_, err = p.tx.Exec(`UPDATE conversations SET kind=?1, parent=?2, precision=?3, more=iif(?4<>'', ?4, more) WHERE n=?5`, all.Form(), c.Parent, c.Precision, c.JSON, n)
	return n, false, err
}

type (
	stamp struct {
		t, sum int64
	}
	row struct {
		n, t, edited int64
		pic          chat.Pic
		lone         bool
	}
	// before 是資料庫裡已經有的訊息，只有這次讀到的有編號時才要查。
	before struct {
		mid  map[string]row // 有編號的
		sum  map[stamp]int64
		same map[stamp]int64   // 還沒有編號的，時間和內容一樣，不管叫什麼名字
		when map[int64][]int64 // 還沒有編號的，只看時間
		used map[int64]bool
	}
)

func (p *putter) before(conv int64) (*before, error) {
	b := &before{map[string]row{}, map[stamp]int64{}, map[stamp]int64{}, map[int64][]int64{}, map[int64]bool{}}
	rows, err := p.tx.Query(`SELECT n, t, sum, coalesce(mid, ''), coalesce(edited, 0), iif(mid IS NULL, kind, 0), pic, iif(mid IS NULL, body, ''), lone IS NOT NULL FROM messages WHERE conv=?`, conv)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var x row
		var sum int64
		var mid string
		var m chat.Msg
		if err := rows.Scan(&x.n, &x.t, &sum, &mid, &x.edited, &m.Kind, &m.Pic, &m.Text, &x.lone); err != nil {
			return nil, err
		}
		x.pic = m.Pic
		if mid != "" {
			b.mid[mid] = x
			continue
		}
		b.sum[stamp{x.t, sum}] = x.n
		b.same[stamp{x.t, sumOf(0, &m)}] = x.n
		b.when[x.t] = append(b.when[x.t], x.n)
	}
	return b, rows.Err()
}

// find 找出以前匯入、還沒有編號的同一則：先看完全一樣的，再看改過名字的，最後是後來編輯過的（那一毫秒只有一則才算）。每一則只會配到一次。
func (b *before) find(m *chat.Msg, sum int64) (n int64) {
	if n = b.sum[stamp{m.T, sum}]; n == 0 || b.used[n] {
		n = b.same[stamp{m.T, sumOf(0, m)}]
	}
	if said := b.when[m.T]; n == 0 && m.More.Edited > 0 && len(said) == 1 {
		n = said[0]
	}
	if b.used[n] {
		return 0
	}
	if n != 0 {
		b.used[n] = true
	}
	return n
}

func sumOf(who int64, m *chat.Msg) int64 {
	h := fnv.New64a()
	fmt.Fprintf(h, "%d|%d|%d|%s", who, m.Kind, m.Pic, m.Text)
	return int64(h.Sum64())
}

func null[T comparable](v T) any {
	var zero T
	if v == zero {
		return nil
	}
	return v
}

func (p *putter) messages(conv int64, fresh bool, c *chat.Conv) error {
	var old *before
	if !fresh && slices.ContainsFunc(c.Msgs, func(m chat.Msg) bool { return m.More != nil && m.More.ID != "" }) {
		var err error
		if old, err = p.before(conv); err != nil {
			return err
		}
	}
	again := map[stamp]int{}
	for i := range c.Msgs {
		m := &c.Msgs[i]
		x := m.More
		if x == nil {
			x = &chat.More{}
		}
		name := cmp.Or(x.As, m.Who)
		who, err := p.sender(name)
		if err != nil {
			return err
		}
		var by int64
		if x.By != "" {
			k := [2]string{c.Source, x.By}
			if by = p.accounts[k]; by == 0 {
				if err := p.account(chat.Account{Source: c.Source, ID: x.By, Name: name, Seen: m.T}); err != nil {
					return err
				}
				by = p.accounts[k]
			}
			if k := [2]int64{by, who}; !p.called[k] {
				p.called[k] = true
				if _, err := p.tx.Exec(`INSERT OR IGNORE INTO aliases(account, sender) VALUES(?,?)`, by, who); err != nil {
					return err
				}
			}
		}
		sum := sumOf(who, m)
		if c.Vague() && x.ID != "" { // 有編號就不用數
			h := fnv.New64a()
			fmt.Fprintf(h, "%d|%d|%s|#%s", who, m.Pic, m.Text, x.ID)
			sum = int64(h.Sum64())
		} else if c.Vague() { // 時間不夠準，同一分鐘第幾次說一樣的話也要記，才不會少掉或重複
			h := fnv.New64a()
			fmt.Fprintf(h, "%d|%d|%s", who, m.Pic, m.Text)
			k := stamp{m.T, int64(h.Sum64())}
			if again[k]++; again[k] > 1 {
				fmt.Fprintf(h, "|%d", again[k])
			}
			sum = int64(h.Sum64())
		}
		if old != nil && x.ID != "" {
			was, ok := old.mid[x.ID]
			if ok && was.lone && !m.Lone {
				if _, err := p.full.Exec(m.T, who, m.Kind, m.Pic, m.Text, sum, null(by), null(x.Reply), null(x.Edited), null(x.JSON), was.n); err != nil {
					return err
				}
				p.r.Repeated++
				continue
			}
			if ok && m.Lone {
				p.r.Repeated++
				continue
			}
			if m.Lone { // 以前匯入、沒有編號的那份也有對方，留著它
				if n := old.find(m, sum); n != 0 || len(old.when[m.T]) == 1 {
					p.r.Repeated++
					continue
				}
			} else if ok && was.t == m.T {
				if x.Edited > was.edited || was.pic != m.Pic {
					if _, err := p.edit.Exec(m.Kind, m.Pic, m.Text, sum, max(x.Edited, was.edited), null(x.JSON), was.n); err != nil {
						return err
					}
				}
				p.r.Repeated++
				continue
			}
			if n := old.find(m, sum); !m.Lone && n != 0 {
				if _, err := p.fill.Exec(x.ID, null(by), null(x.Reply), null(x.Edited), null(x.JSON), n); err != nil {
					return err
				}
				if x.Edited > 0 { // 以前存的可能是改過之前的
					if _, err := p.edit.Exec(m.Kind, m.Pic, m.Text, sum, x.Edited, null(x.JSON), n); err != nil {
						return err
					}
				}
				p.r.Repeated++
				continue
			}
		}
		// 以前匯入的資料庫把影片、Discord 附件都存成 Photo，再匯入一次時直接更新，不重覆多一則
		if !fresh && m.Kind == chat.Media && m.Pic == chat.Video && x.ID == "" {
			var hit int64
			if c.Vague() {
				if p.tx.QueryRow(`SELECT n FROM messages WHERE conv=? AND t=? AND sender=? AND kind=1 AND pic=? AND body=? LIMIT 1`, conv, m.T, who, chat.Photo, m.Text).Scan(&hit) == nil {
					if _, err := p.tx.Exec(`UPDATE OR IGNORE messages SET pic=?, sum=? WHERE n=?`, m.Pic, sum, hit); err != nil {
						return err
					}
					p.r.Repeated++
					continue
				}
			} else {
				oldM := *m
				oldM.Pic = chat.Photo
				if res, err := p.tx.Exec(`UPDATE OR IGNORE messages SET pic=?, sum=? WHERE conv=? AND t=? AND sum=?`, m.Pic, sum, conv, m.T, sumOf(who, &oldM)); err != nil {
					return err
				} else if k, _ := res.RowsAffected(); k > 0 {
					p.r.Repeated++
					continue
				}
			}
		}
		res, err := p.add.Exec(conv, m.T, who, m.Kind, m.Pic, m.Text, sum, null(x.ID), null(by), null(x.Reply), null(x.Edited), null(x.JSON), null(m.Lone))
		if err != nil {
			return err
		}
		if k, _ := res.RowsAffected(); k > 0 {
			p.r.Added++
			continue
		}
		p.r.Repeated++
		if x.JSON != "" {
			if _, err := p.more.Exec(x.JSON, conv, m.T, sum); err != nil {
				return err
			}
		}
	}
	return nil
}
