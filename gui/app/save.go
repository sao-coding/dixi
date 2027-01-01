package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"

	"dixi/gui/say"
	"dixi/locales"

	"github.com/egoist/mygo"
)

// 跳出系統的選擇視窗。回空字串就是按了取消。測試會換掉，不真的跳出視窗。
var (
	PickSave = func(name string) (string, error) {
		return mygo.Dialog.Save(mygo.SaveDialogOptions{Title: locales.FileSaveTitle(), DefaultPath: name})
	}
	PickFolder = func(title string) (string, error) {
		ps, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: title, Directory: true, CreateDirectories: true})
		if err != nil || len(ps) == 0 {
			return "", err
		}
		return ps[0], nil
	}
)

// Saving 數著還沒做完的背景存檔，測試要等它們結束才能往下。
var Saving sync.WaitGroup

// SkillFolder 是技能資料夾的名字，跟成品檔頭寫的名稱一致。
func (a *App) SkillFolder() string { return "dixi-" + a.Settings.Peek().FileName() }

// ExportSkillFolder 讓使用者選一個資料夾，在裡面建好語氣分身資料夾。裡面已經有東西就先問過。
func (a *App) ExportSkillFolder() {
	st, name := a.State.Peek(), a.SkillFolder()
	Saving.Go(func() {
		p, err := PickFolder(locales.FileFolderWhere())
		if err != nil || p == "" {
			a.Saved("", err)
			return
		}
		dir := filepath.Join(p, name)
		a.Post(func() {
			write := func() {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					a.Saved(dir, err)
					return
				}
				Saving.Go(func() {
					_, err := a.Core.ExportPack(st, dir)
					a.Saved(dir, err)
				})
			}
			if old, _ := os.ReadDir(dir); len(old) > 0 {
				a.Sure.Set(&Confirm{Title: locales.FileOverwrite(), Yes: locales.FileOverwriteYes(), Danger: true, Do: write,
					Text: locales.FileOverwriteText(dir)})
				return
			}
			write()
		})
	})
}

// WhyNotSaved 把存檔失敗的原因說成白話，認不出來的照原樣附上。
func WhyNotSaved(err error) string {
	var code syscall.Errno
	errors.As(err, &code)
	switch {
	case errors.Is(err, fs.ErrPermission):
		return locales.FileDenied()
	case runtime.GOOS == "windows" && (code == 32 || code == 33):
		return locales.FileBusy()
	case runtime.GOOS == "windows" && (code == 39 || code == 112), runtime.GOOS != "windows" && errors.Is(err, syscall.ENOSPC):
		return locales.FileDiskFull()
	case errors.Is(err, fs.ErrNotExist):
		return locales.FileNoFolder()
	case errors.Is(err, fs.ErrExist), errors.Is(err, syscall.ENOTDIR):
		return locales.FileInTheWay()
	}
	return say.Err(err)
}

// SaveAs 問要存在哪裡，再在背景寫檔。
func (a *App) SaveAs(name string, write func(path string) error) {
	Saving.Go(func() {
		p, err := PickSave(name)
		if err == nil && p != "" {
			err = write(p)
		}
		a.Saved(p, err)
	})
}

func (a *App) Saved(p string, err error) {
	a.Post(func() {
		if err != nil {
			a.Err.Set(locales.FileNotSaved(WhyNotSaved(err)))
		} else if p != "" {
			a.Say(locales.FileSaved(p))
		}
	})
}
