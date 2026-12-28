// Package testhome 讓測試不會在這台電腦真正的使用者資料夾裡留下任何東西。
package testhome

import "os"

// Isolate 把系統的使用者資料夾都指到暫存資料夾，回傳的函式刪掉它。在 TestMain 裡用。
func Isolate() (remove func()) {
	d, err := os.MkdirTemp("", "dixi-test-home-*")
	if err != nil {
		panic(err)
	}
	for _, k := range []string{"APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME", "XDG_CACHE_HOME"} {
		os.Setenv(k, d)
	}
	return func() { os.RemoveAll(d) }
}
