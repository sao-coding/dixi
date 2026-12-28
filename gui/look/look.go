// Package look 是畫面長什麼樣子：顏色、字型、按鈕、動畫，和每一頁都會用到的小元件。
package look

import (
	"log"
	"time"
	"unicode"

	"dixi/assets"
	"dixi/gui/say"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Sans 是介面的字型。Noto Sans TC 缺很多簡體字，混著用會一個粗一個細，所以簡體整套換成系統的。
// 英文用系統的英文字型在前面：中文字型的 ’ “ ” 是全形，會變成 doesn’ t。
func Sans() string {
	switch say.Lang() {
	case "en":
		return "Segoe UI, Noto Sans, Tone Sans, Microsoft JhengHei UI, Segoe UI Emoji, Dixi Emoji"
	case "zh-Hans":
		return "Microsoft YaHei UI, Noto Sans CJK SC, Noto Sans SC, Tone Sans, Segoe UI Emoji, Dixi Emoji"
	}
	return "Tone Sans, Microsoft JhengHei UI, Segoe UI Emoji, Dixi Emoji"
}

var Icons = map[string]*ui.SVG{}

func init() {
	if err := ui.RegisterFont(assets.Sans, "Tone Sans"); err != nil {
		log.Print(err)
	}
	fs, _ := assets.Icons.ReadDir("icons")
	for _, f := range fs {
		b, _ := assets.Icons.ReadFile("icons/" + f.Name())
		Icons[f.Name()[:len(f.Name())-4]] = ui.MustParseSVG(b)
	}
}

func Icon(name string, size float32) ui.Element {
	return ui.Icon(Icons[name]).Style(s.Width(size), s.Height(size), s.NoShrink(true))
}

// 整個程式只有一個強調色，而且只有一個意思：這是你的語氣。
// 你講過的話、AI 學你講的話、圖表上的你，都是這個顏色；其他人一律是灰的。
var (
	LightC = map[string]string{"base": "#ecedf0", "bg": "#ffffff", "side": "#f6f6f7", "them": "#ededf0", "hover": "#f2f2f4", "on": "#e2e2e6", "pick": "#ffffff", "edge": "#d9dadf", "line": "#e5e5e9", "text": "#17171a", "muted": "#5b5b65", "me": "#c8481d", "meText": "#c8481d"}
	DarkC  = map[string]string{"base": "#0b0b0d", "bg": "#18181b", "side": "#202024", "them": "#2b2b30", "hover": "#252529", "on": "#38383d", "pick": "#26262b", "edge": "#2e2e34", "line": "#2a2a30", "text": "#ececef", "muted": "#a0a0aa", "me": "#c54a21", "meText": "#ff8d62"}
)

// tint 是蓋上去的一層灰，放在底色或紙上都看得出來。
func tint(light, dark float32) s.Color {
	return s.LightDark(s.RGBA(23, 25, 35, light), s.RGBA(255, 255, 255, dark))
}

func pair(k string) s.Color { return s.LightDark(s.Hex(LightC[k]), s.Hex(DarkC[k])) }

func Themes() (light, dark *ui.Theme) {
	light, dark = ui.LightTheme(), ui.DarkTheme()
	for t, c := range map[*ui.Theme]map[string]string{light: LightC, dark: DarkC} {
		t.Background = s.Hex(c["bg"])
		t.Text, t.TextMuted, t.Border = s.Hex(c["text"]), s.Hex(c["muted"]), s.Hex(c["line"])
		*t = *t.WithAccent(s.Hex(c["me"]))
		t.AccentText = s.Hex("#ffffff")
		t.InactiveAccent = s.Color{} // 視窗不在最前面時，泡泡不要變灰
		t.Font, t.FontSize, t.Radius = Sans(), 14, 8
	}
	// 選單、輸入框的面跟 Them、OnC 同一層灰，放在底色上才不會糊掉
	light.Surface, light.SurfaceHover, light.SurfacePressed = s.RGBA(23, 25, 35, 0.075), s.RGBA(23, 25, 35, 0.12), s.RGBA(23, 25, 35, 0.12)
	dark.Surface, dark.SurfaceHover, dark.SurfacePressed = s.RGBA(255, 255, 255, 0.085), s.RGBA(255, 255, 255, 0.14), s.RGBA(255, 255, 255, 0.14)
	light.Danger, light.Success = s.Hex("#b3261e"), s.Hex("#1d7a4c")
	dark.Danger, dark.Success = s.Hex("#b93a32"), s.Hex("#5fc48f")
	return light, dark
}

var (
	// 整個視窗一個底色 Base，清單和導覽直接放在上面；正在看的內容是一張浮起來的紙，紙的顏色是 Palette.Background。
	// Pick 是底色上選到的那一項，跟紙同一個意思。Side 是紙上面淡淡一塊的底。
	Base, Side, Pick, Edge = pair("base"), pair("side"), pair("pick"), pair("edge")
	Them, Hover, OnC       = tint(0.075, 0.085), tint(0.05, 0.055), tint(0.12, 0.14)
	Me, MeText             = s.Palette.Accent, pair("meText")
	Seen                   = s.LightDark(s.RGBA(200, 72, 29, 0.07), s.RGBA(255, 141, 98, 0.08)) // AI 看得到的範圍

	Muted = s.TextColor(s.Palette.TextMuted)
	Bold  = s.FontWeight(s.Semibold)
	Tiny  = s.Of(s.FontSize(12), s.LineHeight(1.5))
	H1    = s.Of(s.FontSize(20), s.FontWeight(s.Bold), s.LineHeight(1.45))
	H2    = s.Of(s.FontSize(15), s.FontWeight(s.Bold), s.LineHeight(1.4))
	Fill  = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	Rest  = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
	One   = s.Of(s.SingleLine(true), s.MinWidth(0))
	Line  = s.BorderColor(s.Palette.Border)
	Hair  = Line
	Paper = s.Of(s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(Edge), s.Radius(10), s.Overflow(s.Clip))
	Press = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true, Opacity: true, Pose: true})
	push  = s.Pressed(s.Scale(0.96))
	Focus = s.FocusVisible(s.BorderColor(s.Palette.Focus))

	Bub   = s.Of(s.Padding(8, 13), s.Radius(18), s.Background(Them), s.MaxWidth(440), s.LineHeight(1.5), s.FontSize(15))
	BubMe = s.Of(Bub, s.Background(Me), s.TextColor(s.Hex("#ffffff")), s.SelectionColor(s.RGBA(255, 255, 255, 0.3)))
	Chip  = s.Of(s.TextColor(s.Palette.Text), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(5, 11), s.Radius(8), s.Background(Them), s.Hover(s.Background(OnC)), Press, push)
	Btn   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(7), s.Height(34), s.Padding(0, 13), s.Radius(8), s.NoShrink(true), s.FontWeight(s.Medium), Press, push)
	Plain = s.Of(Btn, s.Background(Them), s.Hover(s.Background(OnC)))
	Ghost = s.Of(Btn, s.Padding(0, 9), Muted, s.Hover(s.Background(Hover), s.TextColor(s.Palette.Text)))
	Solid = s.Of(Btn, s.Background(Me), s.TextColor(s.Hex("#ffffff")), s.Hover(s.Background(s.Palette.AccentHover)))
	Low   = s.MaxHeight(s.Percent(92)) // 視窗縮到最小時，彈出來的也要放得下
	Wrap  = s.Of(s.Wrap(true), s.Gap(8))
)

// Act 是按鈕，ic 是圖示名稱，可以不給。
func Act(look s.Attr, label, ic string) ui.Element {
	return ui.ButtonBase().Style(look).Children(func() {
		if ic != "" {
			Icon(ic, 16)
		}
		ui.Text(label)
	})
}

// Tool 是只有圖示的按鈕，滑過會顯示名稱。
func Tool(label, ic string) ui.Element {
	return ui.ButtonBase().Label(label).Tooltip(label).Style(Ghost, s.Width(34), s.Padding(0)).Children(func() { Icon(ic, 17) })
}

var faces = []string{"#4c6fa8", "#3c8074", "#7a66a6", "#8f6a24", "#4c7f48", "#99536e", "#397b93", "#75695a"}

func faceColor(id string) s.Color {
	n := 0
	for _, c := range id {
		n = n*31 + int(c)
	}
	return s.Hex(faces[uint(n)%uint(len(faces))])
}

// Face 是一個人的頭像：名字的第一個字，顏色固定跟著這個人。
func Face(id, name string, size float32) {
	letter := "?"
	for _, c := range name {
		if unicode.IsLetter(c) || unicode.IsDigit(c) {
			letter = string(unicode.ToUpper(c))
			break
		}
	}
	round(letter, faceColor(id), size)
}

func round(letter string, c s.Color, size float32) {
	ui.Box().Style(s.Width(size), s.Height(size), s.Radius(size/2), s.NoShrink(true), s.Background(c), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text(letter).Style(s.TextColor(s.Hex("#ffffff")), s.FontSize(size*0.42), s.FontWeight(s.Bold), s.LineHeight(1))
	})
}

// MyFace 是 AI 版的你：標誌裡那顆有眼睛的氣泡，放在你的橘色上。
func MyFace(size float32) {
	ui.Box().Style(s.Width(size), s.Height(size), s.Radius(size/2), s.NoShrink(true), s.Background(Me), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		k := size * 0.62 / 60 // 氣泡是 60×44，跟 charts.LogoMark 同一個比例
		ui.Box().Style(s.Width(60*k), s.Height(44*k), s.Radius(22*k), s.Background(s.Hex("#ffffff"))).Children(func() {
			for _, x := range []float32{15, 35} {
				ui.Box().Style(s.Position(s.Absolute), s.Left(x*k), s.Top(17*k), s.Width(10*k), s.Height(10*k), s.Radius(5*k), s.Background(Me))
			}
		})
	})
}

// Tabs 是分頁，直接放在底色上。選到的那個是一小張紙，會滑到新的位置，圖示變成你的橘色。icons 跟 names 一一對應。
func Tabs(at *ui.Signal[int], icons, names []string) {
	ui.Row().Role(ui.RoleTabList).Style(s.Gap(2), s.Align(s.Center)).Children(func() {
		for i, n := range names {
			on := func() bool { return at.Get() == i }
			ui.ButtonBase().Style(Btn, s.Padding(0, 13, 0, 11), s.Radius(9), Muted, Under(on), s.Hover(s.TextColor(s.Palette.Text), s.Background(Hover)),
				s.When(on, s.Of(s.TextColor(s.Palette.Text), Bold, s.Hover(s.Background(s.Transparent))))).
				OnClick(func() { at.Set(i) }).Children(func() {
				ui.Show(on, func() {
					ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), Fill, s.Radius(9), s.Background(Pick), s.BorderWidth(1), s.BorderColor(Edge), Moves(tabPill{}))
				})
				Icon(icons[i], 16).Style(Press, Muted, s.When(on, s.TextColor(MeText))) // 平常的顏色也要寫，不然會從透明開始變，閃一下
				ui.Text(n)
			})
		}
	})
}
