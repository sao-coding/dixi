// Package webpage 讀使用者貼的網址，把網頁變成可以給 AI 當素材的文字。
// 只有 Dixi 自己連出去讀；AI 不用任何權限。
package webpage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"dixi/internal/voice"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"
)

// Max 是一次最多讀幾個網址。
const Max = 3

const maxBody = 2 << 20 // 網頁最多抓多少

// 測試用：改指到本機的假網站。平常不讀本機和區域網路。
var (
	AllowLocal bool
	GitHub     = "https://github.com"
	GitHubAPI  = "https://api.github.com"
	GitHubRaw  = "https://raw.githubusercontent.com"
)

// 只收網址裡會出現的英數和符號，後面直接接中文也切得開。
var URLRE = regexp.MustCompile(`https?://[A-Za-z0-9\-._~:/?#\[\]@!$&*+,;=%()]+`)

// Find 找出一段話裡的網址，重複的只算一次，最多 Max 個。
func Find(text string) []string {
	var out []string
	for _, u := range URLRE.FindAllString(text, -1) {
		u = strings.TrimRight(u, ".,;:!?")
		for strings.HasSuffix(u, ")") && strings.Count(u, "(") < strings.Count(u, ")") {
			u = u[:len(u)-1]
		}
		if !slices.Contains(out, u) && len(out) < Max {
			out = append(out, u)
		}
	}
	return out
}

var client = &http.Client{
	Timeout: 20 * time.Second,
	Transport: &http.Transport{
		DialContext: (&net.Dialer{Timeout: 10 * time.Second, Control: func(_, addr string, _ syscall.RawConn) error {
			// 在真的連線前看位址：轉址、網域指到本機都擋得住。
			host, _, err := net.SplitHostPort(addr)
			ip := net.ParseIP(host)
			if !AllowLocal && (err != nil || ip == nil || !ip.IsGlobalUnicast() || ip.IsPrivate()) {
				return errLocal
			}
			return nil
		}}).DialContext,
	},
}

var errLocal = errors.New("這是自己電腦或區域網路的位址，不讀")

// Read 讀一個網址。讀不到不回錯誤，原因寫在 Why，一起帶給使用者和 AI。
func Read(ctx context.Context, address string) voice.Attach {
	a := voice.Attach{Name: address, Web: true}
	text, err := read(ctx, address)
	if err == nil && strings.TrimSpace(text) == "" {
		err = errors.New("抓不到文字，這種網頁要在瀏覽器裡才看得到內容")
	}
	if err != nil {
		a.Why = err.Error()
		return a
	}
	if len(text) > voice.MaxFile {
		n := voice.MaxFile
		for !utf8.RuneStart(text[n]) {
			n--
		}
		text = text[:n] + "\n（後面太長，省略了）"
	}
	a.Text, a.Size = text, len(text)
	return a
}

func read(ctx context.Context, address string) (string, error) {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" {
		return "", errors.New("網址看不懂")
	}
	g, _ := url.Parse(GitHub)
	if u.Host == g.Host {
		p := strings.Split(strings.Trim(u.Path, "/"), "/")
		switch {
		case len(p) == 2:
			if text, err := repo(ctx, p[0], strings.TrimSuffix(p[1], ".git")); !errors.Is(err, errBusy) {
				return text, err
			}
		case len(p) > 4 && p[2] == "blob":
			address = GitHubRaw + "/" + p[0] + "/" + p[1] + "/" + strings.Join(p[3:], "/")
		}
	}
	return page(ctx, address)
}

var errBusy = errors.New("網站暫時不讓讀")

// get 抓一個網址，回傳內容和它的種類。
func get(ctx context.Context, address, accept string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return nil, "", errors.New("網址看不懂")
	}
	req.Header.Set("User-Agent", "Dixi")
	req.Header.Set("Accept", accept)
	res, err := client.Do(req)
	var timeout net.Error
	switch {
	case errors.Is(err, errLocal):
		return nil, "", errLocal
	case errors.As(err, &timeout) && timeout.Timeout():
		return nil, "", errors.New("等太久，網站沒有回應")
	case err != nil:
		return nil, "", errors.New("連不上這個網站")
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == 404 || res.StatusCode == 410:
		return nil, "", errors.New("找不到這一頁，可能網址打錯，或要登入才看得到")
	case res.StatusCode == 401:
		return nil, "", errors.New("要登入才看得到")
	case res.StatusCode == 403 || res.StatusCode == 429:
		return nil, "", errBusy
	case res.StatusCode != 200:
		return nil, "", fmt.Errorf("網站回報錯誤（%d）", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil {
		return nil, "", errors.New("讀到一半斷掉了")
	}
	return b, res.Header.Get("Content-Type"), nil
}

// page 讀一般網頁或純文字檔。
func page(ctx context.Context, address string) (string, error) {
	b, kind, err := get(ctx, address, "text/html, text/plain, text/markdown, application/json;q=0.9, */*;q=0.1")
	if err != nil {
		return "", err
	}
	if kind == "" {
		kind = http.DetectContentType(b)
	}
	m, _, _ := mime.ParseMediaType(kind)
	if !strings.HasPrefix(m, "text/") && !strings.HasSuffix(m, "json") && !strings.HasSuffix(m, "xml") {
		return "", errors.New("不是文字網頁，可能是圖片、PDF 或影片")
	}
	r, err := charset.NewReader(bytes.NewReader(b), kind)
	if err != nil {
		return "", errors.New("看不懂這一頁的文字編碼")
	}
	if m != "text/html" && m != "application/xhtml+xml" {
		b, err = io.ReadAll(r)
		return string(b), err
	}
	doc, err := html.Parse(r)
	if err != nil {
		return "", errors.New("這一頁的格式讀不懂")
	}
	return pageText(doc), nil
}

var blank = regexp.MustCompile(`\n[ \t]*(\n[ \t]*)+`)

// pageText 留下標題、簡介和內文；選單、頁尾、程式碼以外的雜項丟掉。
func pageText(doc *html.Node) string {
	var title, about string
	var main *html.Node
	for n := range doc.Descendants() {
		switch {
		case n.DataAtom == atom.Title && title == "" && n.FirstChild != nil:
			title = strings.TrimSpace(n.FirstChild.Data)
		case n.DataAtom == atom.Meta && about == "" && (attr(n, "name") == "description" || attr(n, "property") == "og:description"):
			about = strings.TrimSpace(attr(n, "content"))
		case (n.DataAtom == atom.Main || n.DataAtom == atom.Article) && main == nil:
			main = n
		}
	}
	if main == nil {
		main = doc
	}
	var b strings.Builder
	var walk func(n *html.Node, pre bool)
	walk = func(n *html.Node, pre bool) {
		switch n.Type {
		case html.TextNode:
			t := n.Data
			if !pre {
				lead, tail := strings.TrimLeft(t, " \t\r\n") != t, strings.TrimRight(t, " \t\r\n") != t
				t = strings.Join(strings.Fields(t), " ")
				if lead {
					t = " " + t
				}
				if tail && t != " " {
					t += " "
				}
			}
			b.WriteString(t)
			return
		case html.ElementNode:
			switch n.DataAtom {
			case atom.Script, atom.Style, atom.Noscript, atom.Svg, atom.Nav, atom.Footer, atom.Template, atom.Iframe, atom.Select, atom.Button, atom.Head:
				return
			case atom.Li:
				b.WriteString("\n- ")
			case atom.P, atom.Div, atom.Br, atom.Tr, atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Section, atom.Pre, atom.Ul, atom.Ol, atom.Table:
				b.WriteString("\n")
			case atom.Td, atom.Th:
				b.WriteString(" ")
			}
			pre = pre || n.DataAtom == atom.Pre
		}
		for c := range n.ChildNodes() {
			walk(c, pre)
		}
		switch n.DataAtom {
		case atom.P, atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Pre:
			b.WriteString("\n")
		}
	}
	walk(main, false)
	body := strings.TrimSpace(blank.ReplaceAllString(b.String(), "\n\n"))
	if body == "" {
		return ""
	}
	head := ""
	if title != "" {
		head += "標題：" + title + "\n"
	}
	if about != "" {
		head += "簡介：" + about + "\n"
	}
	return head + "\n" + body
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

// repo 讀 GitHub 儲存庫首頁：直接要簡介、檔案清單和 README，比從網頁裡撈乾淨。
func repo(ctx context.Context, owner, name string) (string, error) {
	base := GitHubAPI + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name)
	raw, _, err := get(ctx, base, "application/vnd.github+json")
	if err != nil {
		return "", err
	}
	var info struct {
		Name        string   `json:"full_name"`
		Description string   `json:"description"`
		Language    string   `json:"language"`
		Homepage    string   `json:"homepage"`
		Topics      []string `json:"topics"`
	}
	if json.Unmarshal(raw, &info) != nil {
		return "", errBusy
	}
	var b strings.Builder
	line := func(k, v string) {
		if v != "" {
			b.WriteString(k + "：" + v + "\n")
		}
	}
	line("儲存庫", info.Name)
	line("簡介", info.Description)
	line("主要語言", info.Language)
	line("網站", info.Homepage)
	line("標籤", strings.Join(info.Topics, "、"))
	if raw, _, err := get(ctx, base+"/contents", "application/vnd.github+json"); err == nil {
		var files []struct{ Name, Type string }
		if json.Unmarshal(raw, &files) == nil {
			var names []string
			for _, f := range files {
				if f.Type == "dir" {
					f.Name += "/"
				}
				names = append(names, f.Name)
			}
			line("最上層的檔案", strings.Join(names, "、"))
		}
	}
	if raw, _, err := get(ctx, base+"/readme", "application/vnd.github.raw"); err == nil {
		b.WriteString("\nREADME：\n" + string(raw))
	} else {
		b.WriteString("\n（沒有讀到 README）\n")
	}
	return b.String(), nil
}
