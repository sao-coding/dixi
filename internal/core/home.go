package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// DataName 是放所有資料的資料夾，在執行檔旁邊，整個帶走就能換一台電腦用。
const DataName = "Dixi-data"

// Home 是放資料的地方，桌面程式和 dixi-cli 用同一個。
func Home() (string, error) {
	if d := os.Getenv("TONE_DATA"); d != "" { // 測試時換一個位置
		return d, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("找不到 Dixi 自己放在哪裡：%w", err)
	}
	return Beside(exe), nil
}

// Beside 是某個執行檔的資料夾。從捷徑或連結打開的，算在真正的檔案旁邊。
func Beside(exe string) string {
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return filepath.Join(filepath.Dir(exe), DataName)
}

// Writable 確認資料夾能寫。還沒有這個資料夾時只試上一層，只是檢查就不先建東西。
func Writable(dir string) error {
	at := dir
	if _, err := os.Stat(at); errors.Is(err, os.ErrNotExist) {
		at = filepath.Dir(dir)
	}
	f, err := os.CreateTemp(at, ".dixi-write-*")
	if err != nil {
		return fmt.Errorf("Dixi 沒辦法在「%s」裡存檔。請把整個 Dixi 資料夾放到可以寫入的地方，例如桌面或隨身碟，再打開一次。", filepath.Dir(dir))
	}
	f.Close()
	return os.Remove(f.Name())
}

// ErrOpen 是視窗正開著，這時候改會互相蓋掉。
var ErrOpen = errors.New("Dixi 的視窗正開著。先把它關掉再執行，不然兩邊的進度會互相蓋掉。")

func (c *Core) lockFile() string { return filepath.Join(c.Folder(), "open.pid") }

// Hold 記下視窗正開著。
func (c *Core) Hold() { os.WriteFile(c.lockFile(), []byte(strconv.Itoa(os.Getpid())), 0o600) }

func (c *Core) Release() { os.Remove(c.lockFile()) }

// Held 回報是不是有視窗正開著這個資料夾。
func (c *Core) Held() bool {
	b, err := os.ReadFile(c.lockFile())
	pid, err2 := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || err2 != nil || pid == os.Getpid() {
		return false
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	defer p.Release()
	// Windows 找不到就會出錯；其他系統要送一個空訊號才知道
	return os.PathSeparator == '\\' || p.Signal(syscall.Signal(0)) == nil
}
