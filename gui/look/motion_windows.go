package look

import (
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// KeepMotion 說明動畫是不是被遠端桌面關掉的。遠端連線會在那段期間關掉系統動畫，
// 但使用者自己的設定還存在登錄檔裡；自己關掉的人就照他的意思。
func KeepMotion() bool {
	const remoteSession = 0x1000
	if r, _, _ := windows.NewLazySystemDLL("user32.dll").NewProc("GetSystemMetrics").Call(remoteSession); r == 0 {
		return false
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, `Control Panel\Desktop`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	mask, _, err := k.GetBinaryValue("UserPreferencesMask")
	return err == nil && len(mask) > 4 && mask[4]&2 != 0
}
