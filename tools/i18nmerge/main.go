// 合併、檢查三種語言的文字，寫回 locales/，再產生 catalog_gen.go。做法寫在 docs/I18N.md。
//
//	go run ./tools/i18nmerge                    只檢查和排序 locales/
//	go run ./tools/i18nmerge <片段資料夾>        把每一組的片段檔合併進去
//	go run ./tools/i18nmerge <片段資料夾> tone   只合併 tone 那一組，不管別組寫到哪裡
//
// 片段檔叫 <組名>.zh-Hant.json、<組名>.zh-Hans.json、<組名>.en.json。
// 有一個地方不對就什麼都不寫。結果只看片段檔和 locales/ 的內容，重跑幾次都一樣；同時執行會排隊。
package main

import (
	"fmt"
	"hash/fnv"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if _, err := os.Stat("mygo.json"); err != nil {
		return fmt.Errorf("要在專案的最上層執行")
	}
	free, err := lock()
	if err != nil {
		return err
	}
	defer free()

	const dir = "locales"
	all, err := readSet(dir, "")
	if err != nil {
		return err
	}
	if len(args) > 0 {
		names, err := fragments(args[0])
		if err != nil {
			return err
		}
		if len(args) > 1 {
			names = args[1:]
		}
		for _, g := range names {
			part, err := readSet(args[0], g+".")
			if err != nil {
				return err
			}
			if err := all.take(g, part); err != nil {
				return err
			}
			fmt.Printf("%s：%d 句\n", g, len(part[source].keys()))
		}
	}
	bad, warn := all.check()
	for _, x := range warn {
		fmt.Println("留意  " + x)
	}
	if len(bad) > 0 {
		for _, x := range bad {
			fmt.Println("要改  " + x)
		}
		return fmt.Errorf("有 %d 個地方要改，什麼都沒有寫", len(bad))
	}
	for _, l := range langs {
		if err := writeIfNew(filepath.Join(dir, l+".json"), all[l].json(l)); err != nil {
			return err
		}
	}
	// 產生函式之後，mygo 還會編譯一次程式找有沒有要給網頁用的東西。這個程式沒有，所以那一步失敗沒關係：
	// 別人正改到一半編譯不過時，也要能合併。
	out, err := exec.Command("go", "tool", "mygo", "generate").CombinedOutput()
	if err != nil && !strings.Contains(string(out), "✓ Wrote") && !strings.Contains(string(out), "are up to date") {
		return fmt.Errorf("mygo generate 沒有成功：%w\n%s", err, out)
	}
	os.Remove("locales.ts") // 給網頁用的，這裡用不到
	if err != nil {
		fmt.Printf("留意  文字合併好了，但是程式現在編譯不過：\n%s\n", out)
	}
	fmt.Printf("好了，三種語言各 %d 句\n", len(all[source].keys()))
	if idle := unused(all[source]); len(idle) > 0 {
		fmt.Printf("留意  %d 句還沒有人用：%s\n", len(idle), strings.Join(idle, "、"))
	}
	return nil
}

// fragments 是資料夾裡有哪幾組。
func fragments(dir string) ([]string, error) {
	fs, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range fs {
		g, _, _ := strings.Cut(filepath.Base(f), ".")
		if !slices.Contains(out, g) {
			out = append(out, g)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s 裡沒有片段檔", dir)
	}
	return out, nil
}

// writeIfNew 內容一樣就不動。先寫到旁邊再換過去，別人不會讀到一半的檔案。
func writeIfNew(p string, b []byte) error {
	if old, err := os.ReadFile(p); err == nil && string(old) == string(b) {
		return nil
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// lock 讓同一個專案一次只有一個人在合併。上次當掉沒收走的鎖，兩分鐘後就不算數。
func lock() (func(), error) {
	at, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	h := fnv.New64a()
	h.Write([]byte(strings.ToLower(at)))
	p := filepath.Join(os.TempDir(), fmt.Sprintf("dixi-i18nmerge-%x.lock", h.Sum64()))
	for end := time.Now().Add(3 * time.Minute); ; time.Sleep(200 * time.Millisecond) {
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			f.Close()
			return func() { os.Remove(p) }, nil
		}
		if st, e := os.Stat(p); e == nil && time.Since(st.ModTime()) > 2*time.Minute {
			os.Remove(p)
			continue
		}
		if time.Now().After(end) {
			return nil, fmt.Errorf("等太久了，一直有別人在合併：%w", err)
		}
	}
}

// unused 是程式裡沒有用到的句子。
func unused(c catalog) (out []string) {
	var all strings.Builder
	filepath.WalkDir("gui", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".go") {
			b, _ := os.ReadFile(p)
			all.Write(b)
			all.WriteByte('\n')
		}
		return nil
	})
	code := all.String()
	for _, k := range c.keys() {
		if strings.HasPrefix(k, "mygo.") {
			continue
		}
		if !hasWord(code, "locales."+strings.ToUpper(k[:1])+k[1:]) {
			out = append(out, k)
		}
	}
	return out
}

func hasWord(code, w string) bool {
	for {
		i := strings.Index(code, w)
		if i < 0 {
			return false
		}
		code = code[i+len(w):]
		if code == "" || !isWord(code[0]) {
			return true
		}
	}
}

func isWord(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
