// Package assets 是包進程式裡的字型和圖示。
package assets

import "embed"

var (
	// Sans 是介面的中文字型。
	//go:embed NotoSansTC.ttf
	Sans []byte
	// Icons 是全部的圖示，在 icons/ 裡。
	//go:embed icons/*.svg
	Icons embed.FS
)
