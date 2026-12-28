// Package gui 是 Dixi 的視窗程式。這一層把 app 的狀態和 pages/ 的每一頁接起來。
package gui

import (
	"log"
	"os"
	"path/filepath"

	"dixi/gui/app"
	"dixi/gui/say"
	"dixi/internal/core"
	"dixi/internal/scratch"
	"dixi/locales"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// keepHere 讓 MyGo 自己存的東西（語言、視窗位置、當機紀錄、快取）也放進資料夾。要在寫任何東西之前叫。
func keepHere(dir string) {
	mygo.App.SetPath(mygo.PathUserData, dir)
	mygo.App.SetPath(mygo.PathCache, filepath.Join(dir, "cache"))
	mygo.App.SetPath(mygo.PathLogs, filepath.Join(dir, "logs"))
}

// Run 打開視窗，關掉才回來。
func Run() {
	dir, err := core.Home()
	if err == nil {
		if a, e := filepath.Abs(dir); e == nil {
			dir = a
		}
	}
	keepHere(dir)
	if st, e := os.Stat(dir); e == nil && st.IsDir() {
		os.MkdirAll(filepath.Join(dir, "logs"), 0o700) // 當機紀錄在 Run 裡就要開
	}
	mygo.App.WhenReady(func() {
		say.UseLang()
		if err == nil {
			err = core.Writable(dir)
		}
		if err != nil {
			giveUp(err)
			return
		}
		openApp(dir)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// giveUp 用白話說明為什麼開不起來，然後結束。
func giveUp(err error) {
	log.Print(err)
	go func() {
		mygo.Dialog.Message(mygo.MessageOptions{Type: mygo.MessageError, Title: locales.ErrCannotStart(), Message: say.Err(err), Buttons: []string{locales.UiOk()}})
		mygo.App.Quit()
	}()
}

func openApp(dir string) {
	if err := os.MkdirAll(filepath.Join(dir, "logs"), 0o700); err != nil {
		giveUp(err)
		return
	}
	downloads := os.Getenv("TONE_DOWNLOADS")
	if downloads == "" {
		home, _ := os.UserHomeDir()
		downloads = filepath.Join(home, "Downloads")
	}
	a := app.New(dir, downloads)
	a.Splash.Set(true)
	scratch.Use(filepath.Join(dir, "tmp"))
	if !a.Core.Held() { // 另一個視窗開著的話，它可能正在用
		scratch.Clean()
	}
	a.Core.Hold()
	mygo.App.OnQuit(func() {
		a.CloseSession()
		a.ClosePen()
		a.Core.Release()
		a.Core.Close()
	})
	mygo.NewWindow(mygo.WindowOptions{Title: "Dixi", Width: 1200, Height: 800, MinWidth: 960, MinHeight: 600, TitleBarStyle: mygo.TitleBarHidden, Content: ui.View(func() { View(a) })})
}
