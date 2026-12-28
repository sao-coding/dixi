// Package store 把匯入的聊天紀錄存在本機的 SQLite，匯出檔搬走之後也能重算。
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"dixi/internal/chat"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS imports(id INTEGER PRIMARY KEY, path TEXT NOT NULL, at INTEGER NOT NULL, added INTEGER NOT NULL, repeated INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS people(id TEXT PRIMARY KEY, name TEXT NOT NULL, relation TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS conversations(n INTEGER PRIMARY KEY, id TEXT NOT NULL UNIQUE, source TEXT NOT NULL, title TEXT NOT NULL, members TEXT NOT NULL, person TEXT NOT NULL, gone INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS senders(n INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE);
CREATE TABLE IF NOT EXISTS messages(n INTEGER PRIMARY KEY, conv INTEGER NOT NULL, t INTEGER NOT NULL, sender INTEGER NOT NULL, kind INTEGER NOT NULL, pic INTEGER NOT NULL, body TEXT NOT NULL, sum INTEGER NOT NULL, UNIQUE(conv, t, sum));
CREATE TABLE IF NOT EXISTS names(name TEXT PRIMARY KEY) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS facts(k TEXT PRIMARY KEY, v INTEGER NOT NULL);
PRAGMA user_version=1;`

type DB struct {
	db   *sql.DB
	path string
}

// Open 打開資料庫，沒有就建立。
func Open(path string) (*DB, error) {
	dsn := "file:" + (&urlPath{filepath.ToSlash(path)}).String() + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=secure_delete(ON)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // 桌面程式一次只做一件事，不用搶
	d := &DB{db, path}
	_, err = db.Exec(schema)
	if err == nil {
		err = d.upgrade()
	}
	if err == nil { // 升級完才建，備份裡就不會有
		_, err = db.Exec(madeSchema)
	}
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("打不開聊天資料庫：%w", err)
	}
	return d, nil
}

type urlPath struct{ p string }

// String 只跳脫在 SQLite 的 URI 裡有特別意思的字。
func (u *urlPath) String() string {
	return strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(u.p)
}

func (d *DB) Close() error { return d.db.Close() }

// Report 是一次匯入加了多少東西。
type Report struct {
	Convs    int // 新的對話
	Added    int // 新的訊息
	Repeated int // 本來就有的訊息
	Bad      int // 檔案裡有幾個地方壞掉，讀不出來
}

func (d *DB) tx(fn func(*sql.Tx) error) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// Behind 是以前匯入過 Discord，但那時候只記了人名、沒有存對話，或是沒有記頻道名稱。
func (d *DB) Behind() bool {
	var n int
	return d.db.QueryRow(`SELECT 1 WHERE EXISTS (SELECT 1 FROM facts WHERE k='discord') AND NOT EXISTS (SELECT 1 FROM conversations WHERE source='discord')
		OR EXISTS (SELECT 1 FROM conversations WHERE source='discord' AND type='' AND gone=0) AND NOT EXISTS (SELECT 1 FROM facts WHERE k='channels')`).Scan(&n) == nil
}

// CaughtUp 記得已經從原本的檔案補過一次。檔案裡沒有的頻道再讀幾次也不會有，不用每次都重讀。
func (d *DB) CaughtUp() error {
	_, err := d.db.Exec(`INSERT OR REPLACE INTO facts(k, v) VALUES('channels', 1)`)
	return err
}

// Channel 決定一個頻道的訊息要不要算。
func (d *DB) Channel(id string, off bool) error {
	return d.one(`UPDATE conversations SET off=? WHERE id=?`, off, id)
}

// Empty 回報裡面是不是還沒有任何訊息。
func (d *DB) Empty() bool {
	var n int
	return d.db.QueryRow(`SELECT 1 FROM messages LIMIT 1`).Scan(&n) != nil
}

// Library 讀出所有紀錄，並套用合併和關係。me 是使用者指定過「你是誰」的平台，mute 是哪些訊息不算。
func (d *DB) Library(me map[string]string, mute chat.Mute) (*chat.Library, error) {
	folk, senders, alias, err := d.folk()
	if err != nil {
		return nil, err
	}
	lib := &chat.Library{Folk: folk}
	of, at := map[string]chat.Who{}, map[int64]*chat.Conv{}
	rows, err := d.db.Query(`SELECT c.n, c.id, c.source, c.title, c.members, c.person, c.channel, c.folder, c.type, c.off, c.kind, c.parent, c.precision, coalesce(p.name, ''), coalesce(p.relation, '') FROM conversations c LEFT JOIN people p ON p.id=c.person WHERE c.gone=0 ORDER BY c.n`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var n int64
		var members string
		var w chat.Who
		c := &chat.Conv{}
		if err := rows.Scan(&n, &c.ID, &c.Source, &c.Title, &members, &w.Person, &c.Channel, &c.Folder, &c.Type, &c.Off, &c.Kind, &c.Parent, &c.Precision, &w.Name, &w.Relation); err != nil {
			rows.Close()
			return nil, err
		}
		json.Unmarshal([]byte(members), &c.People)
		of[c.ID], at[n] = w, c
		lib.Convs = append(lib.Convs, c)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if len(lib.Convs) == 0 {
		return nil, chat.ErrNoChats
	}
	ids := map[int64]string{}
	if err := d.each(`SELECT n, id FROM accounts`, func(r *sql.Rows) error {
		var n int64
		var id string
		err := r.Scan(&n, &id)
		ids[n] = id
		return err
	}); err != nil {
		return nil, err
	}
	var c *chat.Conv
	var last int64
	var old map[int64]string
	var mids []string       // 這個對話每一則的編號
	var asks map[int]string // 第幾則回覆了哪個編號
	link := func() {
		if c != nil {
			answer(c, mids, asks)
		}
		mids, asks = mids[:0], nil
	}
	if err := d.each(`SELECT conv, t, sender, kind, pic, body, coalesce(account, 0), lone IS NOT NULL, instr(coalesce(more, ''), '"forwarded_from"') + instr(coalesce(more, ''), '"type":"forward"') > 0, iif(pic=1 OR (kind=0 AND instr(coalesce(more, ''), '"mentions"') > 0), coalesce(more, ''), ''), coalesce(mid, ''), coalesce(reply, '') FROM messages ORDER BY conv, t, n`, func(r *sql.Rows) error {
		var conv, who, by int64
		var m chat.Msg
		var more, mid, reply string
		if err := r.Scan(&conv, &m.T, &who, &m.Kind, &m.Pic, &m.Text, &by, &m.Lone, &m.Fwd, &more, &mid, &reply); err != nil {
			return err
		}
		if conv != last {
			link()
			if c, last = at[conv], conv; c != nil {
				old = alias[c.Source]
			}
		}
		if c == nil {
			return nil
		}
		if more != "" {
			if m.Kind == chat.Text {
				m.More = &chat.More{JSON: more}
			} else {
				m.Sticker = chat.StickerFromMore(more)
			}
		}
		m.Who = senders[who]
		if by != 0 {
			m.Who = folk.Call(c, ids[by], m.Who)
		} else if now := old[who]; now != "" { // 有編號之前匯入的，看這個名字是誰用過的
			m.Who = now
		}
		if reply != "" {
			if asks == nil {
				asks = map[int]string{}
			}
			asks[len(c.Msgs)] = reply
		}
		mids = append(mids, mid)
		c.Msgs = append(c.Msgs, m)
		return nil
	}); err != nil {
		return nil, err
	}
	link()
	var lineOld int
	if d.db.QueryRow(`SELECT 1 WHERE EXISTS (SELECT 1 FROM conversations WHERE source=? AND gone=0) AND NOT EXISTS (SELECT 1 FROM facts WHERE k='line_video')`, chat.LineSource).Scan(&lineOld) == nil {
		lib.LineOld = true
	}
	if err := d.each(`SELECT name FROM names`, func(r *sql.Rows) error {
		var s string
		err := r.Scan(&s)
		lib.Extra = append(lib.Extra, s)
		return err
	}); err != nil {
		return nil, err
	}
	lib.Settle(me)
	lib.Quiet(mute) // 讀出來才判斷，以前匯入的也有用，存的 kind 和 sum 不變
	// 加密聊天的標題要等知道哪個是你才定得下來，所以名字以 Settle 後的為準
	for _, c := range lib.Convs {
		if w := of[c.ID]; w.Person == c.ID0() {
			w.Name = c.Title
			of[c.ID] = w
		}
	}
	lib.Assign(of)
	return lib, nil
}

// answer 把按了回覆的接到原本那一則。mids 跟 c.Msgs 對齊，asks 是第幾則回覆了哪個編號。
func answer(c *chat.Conv, mids []string, asks map[int]string) {
	if len(asks) == 0 {
		return
	}
	want := map[string]*chat.To{}
	for i, id := range asks {
		if want[id] == nil {
			want[id] = &chat.To{}
		}
		c.Msgs[i].To = want[id]
	}
	for i, id := range mids {
		if x := want[id]; x != nil {
			x.Who, x.T = c.Msgs[i].Who, c.Msgs[i].T
		}
	}
}

func (d *DB) each(q string, fn func(*sql.Rows) error, args ...any) error {
	rows, err := d.db.Query(q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := fn(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// Account 是一個人在某個平台上的一個對話。
type Account struct {
	Conv, Source, Title string
	Msgs                int
	Alone               int // 其中幾則只有你說的話
}

// Channel 是 Discord 伺服器裡的一個頻道。Name 空的是匯入時還沒有記名稱。
type Channel struct {
	ID, Name, Folder, Type string
	Msgs                   int
	Off                    bool
}

// Person 是一個聊天對象，可能合併了好幾個帳號。Room 是群組或伺服器，裡面有很多人。
type Person struct {
	ID, Name, Relation string
	Accounts           []Account
	Msgs               int
	Alone              int // 其中幾則只有你說的話，不知道對方說了什麼
	Room               bool
	Members            int // 群組裡有幾個人，包含你
	Channels           []Channel
}

// People 列出聊天對象，一對一和群組都有，話多的在前面。
func (d *DB) People() ([]Person, error) {
	folk, _, _, err := d.folk()
	if err != nil {
		return nil, err
	}
	at, in := map[string]int{}, map[string]map[string]bool{}
	var out []Person
	err = d.each(`SELECT c.id, c.source, c.title, c.members, c.person, c.channel, c.folder, c.type, c.off, c.kind, coalesce(p.name, c.title), coalesce(p.relation, ''),
		(SELECT count(*) FROM messages m WHERE m.conv=c.n), (SELECT count(*) FROM messages m WHERE m.conv=c.n AND m.lone IS NOT NULL) FROM conversations c LEFT JOIN people p ON p.id=c.person WHERE c.gone=0 ORDER BY c.n`, func(r *sql.Rows) error {
		var a Account
		var members string
		var p Person
		var ch Channel
		var kind string
		if err := r.Scan(&a.Conv, &a.Source, &a.Title, &members, &p.ID, &ch.Name, &ch.Folder, &ch.Type, &ch.Off, &kind, &p.Name, &p.Relation, &a.Msgs, &a.Alone); err != nil {
			return err
		}
		c := &chat.Conv{ID: a.Conv, Source: a.Source, Title: a.Title, Type: ch.Type, Kind: kind}
		json.Unmarshal([]byte(members), &c.People)
		for i, p := range c.People { // 改過名字的還是同一個人
			c.People[i] = folk.Now(a.Source, p)
		}
		i, ok := at[p.ID]
		if !ok {
			i = len(out)
			at[p.ID] = i
			out, in[p.ID] = append(out, p), map[string]bool{}
		}
		out[i].Msgs += a.Msgs
		out[i].Alone += a.Alone
		out[i].Room = out[i].Room || c.IsRoom()
		for _, w := range c.People {
			in[p.ID][w] = true
		}
		out[i].Members = len(in[p.ID])
		if c.Server() { // 同一個伺服器的頻道算一個帳號
			ch.ID, ch.Msgs = a.Conv, a.Msgs
			out[i].Channels = append(out[i].Channels, ch)
			for k := range out[i].Accounts {
				if b := &out[i].Accounts[k]; (&chat.Conv{ID: b.Conv}).ID0() == c.ID0() {
					b.Msgs, b.Alone = b.Msgs+a.Msgs, b.Alone+a.Alone
					return nil
				}
			}
		}
		out[i].Accounts = append(out[i].Accounts, a)
		return nil
	})
	sort.SliceStable(out, func(a, b int) bool { return out[a].Msgs > out[b].Msgs })
	return out, err
}

// Tag 標記關係，空字串是取消。
func (d *DB) Tag(person, relation string) error {
	if relation != "" && relation != chat.Private && !slices.Contains(chat.Relations, relation) {
		return fmt.Errorf("沒有「%s」這種關係", relation)
	}
	return d.one(`UPDATE people SET relation=? WHERE id=?`, relation, person)
}

func (d *DB) one(q string, args ...any) error {
	r, err := d.db.Exec(q, args...)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return fmt.Errorf("找不到這個人")
	}
	return nil
}

// Joined 記得合併之前的樣子，按錯了可以完整還原。
type Joined struct {
	into, from, name string
	intoRel, fromRel string
	convs            []string // 原本是 from 的對話
}

// Merge 把 from 併進 into，名字用 into 的。into 沒標關係時沿用 from 的；只要有一邊是私密就是私密。
func (d *DB) Merge(into, from string) (Joined, error) {
	j := Joined{into: into, from: from}
	if into == from {
		return j, fmt.Errorf("這兩個本來就是同一個人")
	}
	ps, err := d.People()
	if err != nil {
		return j, err
	}
	what := func(id string) (kind int) { // 群組只能跟群組合併，伺服器都不行
		if i := slices.IndexFunc(ps, func(p Person) bool { return p.ID == id }); i >= 0 && ps[i].Room {
			if kind = 1; len(ps[i].Channels) > 0 {
				kind = 2
			}
		}
		return kind
	}
	if a, b := what(into), what(from); a != b || a == 2 {
		return j, fmt.Errorf("群組和伺服器不能跟別人合併")
	}
	err = d.tx(func(tx *sql.Tx) error {
		if err := tx.QueryRow(`SELECT relation FROM people WHERE id=?`, into).Scan(&j.intoRel); err != nil {
			return fmt.Errorf("找不到這個人")
		}
		if err := tx.QueryRow(`SELECT name, relation FROM people WHERE id=?`, from).Scan(&j.name, &j.fromRel); err != nil {
			return fmt.Errorf("找不到這個人")
		}
		rows, err := tx.Query(`UPDATE conversations SET person=? WHERE person=? RETURNING id`, into, from)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			j.convs = append(j.convs, id)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return err
		}
		if len(j.convs) == 0 { // 已經併到別人那裡了
			return fmt.Errorf("找不到這個人")
		}
		rel := j.intoRel
		if rel == "" || j.fromRel == chat.Private {
			rel = j.fromRel
		}
		_, err = tx.Exec(`UPDATE people SET relation=? WHERE id=?`, rel, into)
		return err
	})
	return j, err
}

// Undo 還原一次合併，兩邊的關係也變回原本的。
func (d *DB) Undo(j Joined) error {
	return d.tx(func(tx *sql.Tx) error {
		for _, id := range j.convs {
			if _, err := tx.Exec(`UPDATE conversations SET person=? WHERE id=? AND person=?`, j.from, id, j.into); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`UPDATE people SET relation=? WHERE id=?`, j.intoRel, j.into); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO people(id, name, relation) VALUES(?1,?2,?3) ON CONFLICT(id) DO UPDATE SET relation=?3`, j.from, j.name, j.fromRel)
		return err
	})
}

// Split 把合併過的人拆回一個帳號一個人，關係照舊。
func (d *DB) Split(person string) error {
	return d.tx(func(tx *sql.Tx) error {
		var rel string
		if err := tx.QueryRow(`SELECT relation FROM people WHERE id=?`, person).Scan(&rel); err != nil {
			return fmt.Errorf("找不到這個人")
		}
		rows, err := tx.Query(`SELECT id, title FROM conversations WHERE person=?`, person)
		if err != nil {
			return err
		}
		ids := map[string]string{}
		for rows.Next() {
			var id, title string
			if err := rows.Scan(&id, &title); err != nil {
				rows.Close()
				return err
			}
			ids[id] = title
		}
		if err := rows.Close(); err != nil {
			return err
		}
		for id, title := range ids {
			own := (&chat.Conv{ID: id}).ID0()
			if _, err := tx.Exec(`UPDATE conversations SET person=? WHERE id=?`, own, id); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO people(id, name, relation) VALUES(?1,?2,?3) ON CONFLICT(id) DO UPDATE SET relation=?3`, own, title, rel); err != nil {
				return err
			}
		}
		return nil
	})
}

// Forget 刪掉一個人的所有對話，只留下對話編號，之後再匯入同一份也不會回來。更新前的備份裡也有他，所以一起刪掉。
func (d *DB) Forget(person string) (n int, err error) {
	if err := os.Remove(Backup(d.path)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return 0, err
	}
	err = d.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`CREATE TEMP TABLE leaving AS SELECT DISTINCT account n FROM messages WHERE account IS NOT NULL AND conv IN (SELECT n FROM conversations WHERE person=?)`, person); err != nil {
			return err
		}
		r, err := tx.Exec(`DELETE FROM messages WHERE conv IN (SELECT n FROM conversations WHERE person=?)`, person)
		if err != nil {
			return err
		}
		k, _ := r.RowsAffected()
		n = int(k)
		r, err = tx.Exec(`UPDATE conversations SET gone=1, title='', members='[]', channel='', folder='', parent='', more='' WHERE person=?`, person)
		if err != nil {
			return err
		}
		if k, _ := r.RowsAffected(); k == 0 {
			return fmt.Errorf("找不到這個人")
		}
		for _, q := range []string{
			`DELETE FROM people WHERE id NOT IN (SELECT person FROM conversations WHERE gone=0)`,
			// 只在這裡說過話的帳號和名字，也不用留了
			`DELETE FROM accounts WHERE n IN (SELECT n FROM leaving) AND n NOT IN (SELECT account FROM messages WHERE account IS NOT NULL)`,
			`DELETE FROM aliases WHERE account NOT IN (SELECT n FROM accounts)`,
			`DELETE FROM senders WHERE n NOT IN (SELECT sender FROM messages) AND n NOT IN (SELECT sender FROM aliases)`,
			`DROP TABLE leaving`,
		} {
			if _, err := tx.Exec(q); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil { // 刪掉的內容不要留在暫存檔裡
		d.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	}
	return n, err
}

// Import 是一次匯入的紀錄。
type Import struct {
	Paths           []string // 檔名；以前匯入的是完整的位置
	At              int64
	Added, Repeated int
}

func (d *DB) Imports() (out []Import, err error) {
	err = d.each(`SELECT path, at, added, repeated FROM imports ORDER BY id DESC`, func(r *sql.Rows) error {
		var x Import
		var p string
		err := r.Scan(&p, &x.At, &x.Added, &x.Repeated)
		x.Paths = strings.Split(p, "\n")
		out = append(out, x)
		return err
	})
	return out, err
}
