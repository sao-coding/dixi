package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"dixi/internal/chat"
)

// 為什麼這樣存：
//
//   - 編號、帳號、回覆哪一則會拿來認人和認訊息，所以是欄位。沒有的就是空的，SQLite 幾乎不佔位置。
//   - 其他的（表情回應、檔名、提到誰、紅包、合併轉發…）只有匯出時才用得到，全部放在 more，
//     用 dixi-chat 格式的寫法。新的平台多了什麼，不用再改資料庫，匯出時照抄就好。
//   - 訊息的 sender 一直是檔案裡寫的名字，也就是「當時的名字」；account 才是誰。改名只要改 accounts 一筆。
//     sum 是用 sender 算的，不能換，不然以前匯入的會認不出來。
//   - aliases 記得帳號用過哪些名字，以前選過的「你」和名單上的舊名字才對得到人。
//   - 舊版程式打開新的資料庫也還能用，只是看不到這些。
var tables = []string{
	`CREATE TABLE accounts(n INTEGER PRIMARY KEY, source TEXT NOT NULL, id TEXT NOT NULL, name TEXT NOT NULL, seen INTEGER NOT NULL, more TEXT NOT NULL DEFAULT '', UNIQUE(source, id))`,
	`CREATE TABLE aliases(account INTEGER NOT NULL, sender INTEGER NOT NULL, PRIMARY KEY(account, sender)) WITHOUT ROWID`,
	`ALTER TABLE messages ADD COLUMN mid TEXT`,                                // 平台給的訊息編號
	`ALTER TABLE messages ADD COLUMN account INTEGER`,                         // accounts.n
	`ALTER TABLE messages ADD COLUMN reply TEXT`,                              // 回覆哪一則的編號
	`ALTER TABLE messages ADD COLUMN edited INTEGER`,                          // 最後一次編輯的時間
	`ALTER TABLE messages ADD COLUMN more TEXT`,                               // dixi-chat 的一則訊息，扣掉其他欄位
	`ALTER TABLE conversations ADD COLUMN kind TEXT NOT NULL DEFAULT ''`,      // dixi-chat 的聊天種類
	`ALTER TABLE conversations ADD COLUMN parent TEXT NOT NULL DEFAULT ''`,    // 上一層的編號
	`ALTER TABLE conversations ADD COLUMN precision TEXT NOT NULL DEFAULT ''`, // 時間準到哪裡，空的是毫秒
	`ALTER TABLE conversations ADD COLUMN more TEXT NOT NULL DEFAULT ''`,
	`UPDATE conversations SET precision='` + chat.Minute + `' WHERE source='` + chat.LineSource + `'`,
}

// Backup 是更新資料庫之前留的那一份叫什麼。跟資料庫放在一起，刪掉所有資料時會一起刪。
func Backup(path string) string { return path + ".更新前的備份" }

// lacks 看少了哪幾批欄位。
func lacks(q interface {
	QueryRow(string, ...any) *sql.Row
}) (map[string]bool, error) {
	out := map[string]bool{}
	for step, x := range map[string][2]string{"channels": {"conversations", "off"}, "ids": {"messages", "mid"}, "lone": {"messages", "lone"}} {
		var n int
		if err := q.QueryRow(`SELECT count(*) FROM pragma_table_info(?) WHERE name=?`, x[0], x[1]).Scan(&n); err != nil {
			return nil, err
		}
		if n == 0 {
			out[step] = true
		}
	}
	return out, nil
}

// upgrade 幫舊版的資料庫加上後來才有的欄位，只做一次。有紀錄的話先備份；全部在同一次寫入裡做完，中途斷電就跟沒做過一樣。
func (d *DB) upgrade() error {
	if old, err := lacks(d.db); err != nil {
		return err
	} else if len(old) > 0 {
		if !d.Empty() {
			if err := d.backup(); err != nil {
				return fmt.Errorf("更新之前要先備份，但是存不了，請確認硬碟還有空間：%w", err)
			}
		}
		if err := d.tx(func(tx *sql.Tx) error {
			old, err := lacks(tx) // 再看一次，另一個視窗可能剛好也打開，已經做完了
			if err != nil {
				return err
			}
			if old["channels"] {
				if err := channels(tx); err != nil {
					return err
				}
			}
			if old["ids"] {
				for _, q := range tables {
					if _, err := tx.Exec(q); err != nil {
						return err
					}
				}
			}
			if old["lone"] { // 只有你說的話，不知道對方說了什麼，見 chat.Msg.Lone。其他的是空的
				if _, err := tx.Exec(`ALTER TABLE messages ADD COLUMN lone INTEGER`); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return d.upgradeMediaPic()
}

// upgradeMediaPic 從已經存著的 more 補上影片和 Discord 附件的細分種類，不用重新匯入。
func (d *DB) upgradeMediaPic() error {
	var done int
	if d.db.QueryRow(`SELECT 1 FROM facts WHERE k='media_pic'`).Scan(&done) == nil {
		return nil
	}
	return d.tx(func(tx *sql.Tx) error {
		var again int
		if tx.QueryRow(`SELECT 1 FROM facts WHERE k='media_pic'`).Scan(&again) == nil {
			return nil
		}
		rows, err := tx.Query(`SELECT m.n, m.sender, m.body, coalesce(m.mid, ''), coalesce(m.more, ''), c.source, c.precision
			FROM messages m JOIN conversations c ON c.n=m.conv WHERE m.kind=1 AND m.pic=? AND m.more IS NOT NULL`, chat.Photo)
		if err != nil {
			return err
		}
		type fix struct {
			n, sender int64
			body      string
			mid, prec string
			pic       chat.Pic
		}
		var fixes []fix
		for rows.Next() {
			var n, sender int64
			var body, mid, more, src, prec string
			if err := rows.Scan(&n, &sender, &body, &mid, &more, &src, &prec); err != nil {
				rows.Close()
				return err
			}
			if p := chat.PicFromMore(src, more); p != chat.Photo {
				fixes = append(fixes, fix{n, sender, body, mid, prec, p})
			}
		}
		if err := rows.Close(); err != nil {
			return err
		}
		for _, f := range fixes {
			if f.mid == "" && f.prec == "" {
				s := sumOf(f.sender, &chat.Msg{Kind: chat.Media, Pic: f.pic, Text: f.body})
				if _, err := tx.Exec(`UPDATE OR IGNORE messages SET pic=?, sum=? WHERE n=?`, f.pic, s, f.n); err != nil {
					return err
				}
			} else if _, err := tx.Exec(`UPDATE messages SET pic=? WHERE n=?`, f.pic, f.n); err != nil {
				return err
			}
		}
		_, err = tx.Exec(`INSERT OR REPLACE INTO facts(k, v) VALUES('media_pic', 1)`)
		return err
	})
}

// backup 存一份完整的資料庫。先寫到旁邊，寫完才換成正式的名字，看到檔案就一定是好的。
func (d *DB) backup() error {
	to := Backup(d.path)
	tmp := to + ".tmp"
	if err := os.Remove(tmp); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := d.db.Exec(`VACUUM INTO ?`, tmp); err != nil {
		os.Remove(tmp)
		return err
	}
	f, err := os.OpenFile(tmp, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	if err := errors.Join(f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(tmp, to)
}

// channels 加上頻道名稱、分類、類型，和使用者說這個頻道不算。
func channels(tx *sql.Tx) error {
	for _, c := range []string{`channel TEXT NOT NULL DEFAULT ''`, `folder TEXT NOT NULL DEFAULT ''`, `type TEXT NOT NULL DEFAULT ''`, `off INTEGER NOT NULL DEFAULT 0`} {
		if _, err := tx.Exec(`ALTER TABLE conversations ADD COLUMN ` + c); err != nil {
			return err
		}
	}
	// 大家都退出的群組，匯出的名單只剩一兩個人，要把說過話的人補回去才知道是群組
	rows, err := tx.Query(`SELECT c.n, c.title, c.members, s.name FROM (SELECT DISTINCT conv, sender FROM messages) m JOIN conversations c ON c.n=m.conv JOIN senders s ON s.n=m.sender
		WHERE c.source<>'discord' AND json_array_length(c.members)<=2 AND s.name<>'' ORDER BY m.conv, m.sender`)
	if err != nil {
		return err
	}
	at := map[int64]*chat.Conv{}
	for rows.Next() {
		var n int64
		var title, members, who string
		if err := rows.Scan(&n, &title, &members, &who); err != nil {
			rows.Close()
			return err
		}
		if at[n] == nil {
			at[n] = &chat.Conv{Title: title}
			json.Unmarshal([]byte(members), &at[n].People)
		}
		at[n].Msgs = append(at[n].Msgs, chat.Msg{Who: who})
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for n, c := range at {
		if c.Gather(); len(c.People) > 2 {
			b, _ := json.Marshal(c.People)
			if _, err := tx.Exec(`UPDATE conversations SET members=? WHERE n=?`, string(b), n); err != nil {
				return err
			}
		}
	}
	return nil
}
