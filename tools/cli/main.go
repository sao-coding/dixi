// 打包前先編好 dixi-cli 和匯出資料夾附帶的 dixi-voice（六個平台），放進安裝檔會一起帶走的資料夾。mygo build 會自動執行。
package main

import (
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
)

func main() {
	hosts := [][2]string{{"windows", ".exe"}, {"linux", ""}}
	for _, p := range hosts {
		c := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-o", "resources/"+p[0]+"-amd64/dixi-cli"+p[1], "./cmd/dixi-cli")
		c.Env = append(os.Environ(), "GOOS="+p[0], "GOARCH=amd64", "CGO_ENABLED=0")
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		if err := c.Run(); err != nil {
			log.Fatal(err)
		}
	}

	// 六個平台的 dixi-voice 先編到第一個資料夾，再複製到其他平台資料夾，省掉重複編譯。
	targets := [][2]string{
		{"windows", "amd64"},
		{"windows", "arm64"},
		{"linux", "amd64"},
		{"linux", "arm64"},
		{"darwin", "amd64"},
		{"darwin", "arm64"},
	}
	firstDir := filepath.Join("resources", hosts[0][0]+"-amd64", "dixi-voice-bin")
	if err := os.MkdirAll(firstDir, 0o755); err != nil {
		log.Fatal(err)
	}
	for _, t := range targets {
		name := "dixi-voice-" + t[0] + "-" + t[1]
		if t[0] == "windows" {
			name += ".exe"
		}
		out := filepath.Join(firstDir, name)
		c := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-o", out, "./cmd/dixi-voice")
		c.Env = append(os.Environ(), "GOOS="+t[0], "GOARCH="+t[1], "CGO_ENABLED=0")
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		if err := c.Run(); err != nil {
			log.Fatal(err)
		}
		for _, h := range hosts[1:] {
			dstDir := filepath.Join("resources", h[0]+"-amd64", "dixi-voice-bin")
			if err := os.MkdirAll(dstDir, 0o755); err != nil {
				log.Fatal(err)
			}
			if err := copyFile(out, filepath.Join(dstDir, name)); err != nil {
				log.Fatal(err)
			}
		}
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
