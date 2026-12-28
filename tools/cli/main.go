// 打包前先編好 dixi-cli，放進安裝檔會一起帶走的資料夾。mygo build 會自動執行。
package main

import (
	"log"
	"os"
	"os/exec"
)

func main() {
	for _, p := range [][2]string{{"windows", ".exe"}, {"linux", ""}} {
		c := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-o", "resources/"+p[0]+"-amd64/dixi-cli"+p[1], "./cmd/dixi-cli")
		c.Env = append(os.Environ(), "GOOS="+p[0], "GOARCH=amd64", "CGO_ENABLED=0")
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		if err := c.Run(); err != nil {
			log.Fatal(err)
		}
	}
}
