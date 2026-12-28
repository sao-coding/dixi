package core_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dixi/internal/core"
	"dixi/internal/scratch"
)

func TestHome(t *testing.T) {
	t.Setenv("TONE_DATA", "")
	exe, err := os.Executable()
	must(t, err)
	got, err := core.Home()
	must(t, err)
	if got != core.Beside(exe) || filepath.Base(got) != "Dixi-data" {
		t.Errorf("資料夾應該在執行檔旁邊：%s", got)
	}
	t.Setenv("TONE_DATA", "別的地方")
	if d, _ := core.Home(); d != "別的地方" {
		t.Errorf("TONE_DATA 沒有優先：%s", d)
	}

	at := t.TempDir()
	dir := filepath.Join(at, core.DataName)
	must(t, core.Writable(dir))
	if es, _ := os.ReadDir(at); len(es) != 0 {
		t.Errorf("只是檢查就建了東西：%v", es)
	}
	must(t, os.Mkdir(dir, 0o700))
	must(t, core.Writable(dir))
	// 用「上一層其實是個檔案」代表寫不進去；Windows 沒辦法簡單做出唯讀資料夾
	file := filepath.Join(at, "檔案")
	must(t, os.WriteFile(file, nil, 0o600))
	if err := core.Writable(filepath.Join(file, core.DataName)); err == nil || !strings.Contains(err.Error(), "放到可以寫入的地方") {
		t.Errorf("寫不進去要講清楚：%v", err)
	}
}

func TestScratch(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), core.DataName, "tmp")
	scratch.Use(tmp)
	defer scratch.Use("")
	d, err := scratch.Make("dixi")
	must(t, err)
	if filepath.Dir(d) != tmp {
		t.Errorf("暫存放在 %s", d)
	}
	must(t, os.WriteFile(filepath.Join(d, "上次沒刪到"), nil, 0o600))
	scratch.Clean()
	if _, err := os.Stat(tmp); err == nil {
		t.Error("殘留沒有清掉")
	}
}
