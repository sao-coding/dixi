package store

import "database/sql"

// made 放算好的回顧、排行、對話清單。每次打開都從頭算的話，要先把幾十萬則讀進記憶體。
//
// 裡面有原句，也只對現在的紀錄有效，所以改到紀錄就要在同一次寫入裡一起清掉。
// 清除寫成觸發器而不是程式：新加的寫法不會漏掉，舊版程式打開同一份資料庫來改也一樣會清。
// 匯入、刪掉一個人都會動到下面這幾張表，messages 不用另外看，那裡一次會寫幾十萬筆。
const madeSchema = `
CREATE TABLE IF NOT EXISTS made(n INTEGER PRIMARY KEY, k TEXT NOT NULL UNIQUE, v BLOB NOT NULL);
CREATE TRIGGER IF NOT EXISTS made_import AFTER INSERT ON imports BEGIN DELETE FROM made; END;
CREATE TRIGGER IF NOT EXISTS made_conv_add AFTER INSERT ON conversations BEGIN DELETE FROM made; END;
CREATE TRIGGER IF NOT EXISTS made_conv_set AFTER UPDATE ON conversations BEGIN DELETE FROM made; END;
CREATE TRIGGER IF NOT EXISTS made_conv_del AFTER DELETE ON conversations BEGIN DELETE FROM made; END;
CREATE TRIGGER IF NOT EXISTS made_people_add AFTER INSERT ON people BEGIN DELETE FROM made; END;
CREATE TRIGGER IF NOT EXISTS made_people_set AFTER UPDATE ON people BEGIN DELETE FROM made; END;
CREATE TRIGGER IF NOT EXISTS made_people_del AFTER DELETE ON people BEGIN DELETE FROM made; END;
CREATE TRIGGER IF NOT EXISTS made_facts AFTER INSERT ON facts BEGIN DELETE FROM made; END;
CREATE TRIGGER IF NOT EXISTS made_names AFTER INSERT ON names BEGIN DELETE FROM made; END;`

// maxMade 是最多留幾份。排除的人每改一次就多一批，太舊的丟掉。
const maxMade = 6000

// Made 拿出算好的東西，沒有就是 nil。mark 是算的時候的條件（程式版本、時區、哪個是你…），不一樣就不能用。
func (d *DB) Made(mark, k string) []byte {
	var v []byte
	if d.db.QueryRow(`SELECT v FROM made WHERE k=? AND EXISTS (SELECT 1 FROM made WHERE k='' AND v=?)`, k, []byte(mark)).Scan(&v) != nil {
		return nil
	}
	return v
}

// Keep 存下算好的東西。條件跟上次不一樣的話，以前的全部丟掉。
func (d *DB) Keep(mark, k string, v []byte) error {
	return d.tx(func(tx *sql.Tx) error {
		var n int
		if tx.QueryRow(`SELECT 1 FROM made WHERE k='' AND v=?`, []byte(mark)).Scan(&n) != nil {
			if _, err := tx.Exec(`DELETE FROM made`); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO made(k, v) VALUES('', ?)`, []byte(mark)); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`INSERT OR REPLACE INTO made(k, v) VALUES(?, ?)`, k, v); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM made WHERE k<>'' AND n<=(SELECT max(n) FROM made)-?`, maxMade)
		return err
	})
}
