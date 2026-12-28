// Package scratch 是 Dixi 放暫存檔的地方。免安裝版要求檔案不亂放，所以放在資料夾裡的 tmp。
package scratch

import (
	"os"
	"path/filepath"
)

var dir string // 空的就是系統的暫存資料夾（測試和單獨使用套件的時候）

// Use 指定暫存檔放在哪個資料夾，空的是系統的。開始做事之前叫一次。
func Use(d string) {
	if a, err := filepath.Abs(d); d != "" && err == nil {
		d = a
	}
	dir = d
}

// Make 建一個暫存資料夾，用完的人要自己刪掉。
func Make(pattern string) (string, error) {
	if dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", err
		}
	}
	return os.MkdirTemp(dir, pattern)
}

// Clean 清掉上次沒刪到的（例如程式被強制關掉）。正在用的時候不要叫。
func Clean() {
	if dir != "" {
		os.RemoveAll(dir)
	}
}
