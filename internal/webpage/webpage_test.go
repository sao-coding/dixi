package webpage

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"dixi/internal/voice"
)

func TestFind(t *testing.T) {
	got := Find("看 https://a.example/x?q=1幫我寫，(https://b.example/y_(z)). https://a.example/x?q=1 還有 http://c.example/，https://d.example ftp://e.example")
	want := []string{"https://a.example/x?q=1", "https://b.example/y_(z)", "http://c.example/"}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

func TestRead(t *testing.T) {
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		send := func(kind, body string) { w.Header().Set("Content-Type", kind); w.Write([]byte(body)) }
		switch r.URL.Path {
		case "/page":
			send("text/html; charset=utf-8", `<html><head><title>小工具</title><meta name="description" content="簡單介紹"><style>x{}</style></head><body><nav>選單</nav><main><h1>安裝</h1><p>下載 <b>一下</b> 就好</p><ul><li>快</li></ul><pre>go run .
go test</pre></main><script>bad()</script><footer>頁尾</footer></body></html>`)
		case "/big5":
			send("text/html; charset=big5", "<p>\xa4\xa4\xa4\xe5</p>")
		case "/empty":
			send("text/html", `<html><head><title>app</title></head><body><div id="root"></div><script>x()</script></body></html>`)
		case "/png":
			send("image/png", "\x89PNG")
		case "/long":
			send("text/plain", strings.Repeat("字", voice.MaxFile))
		case "/no":
			w.WriteHeader(403)
		case "/o/r/blob/main/a.go":
			t.Error("blob 要改抓原始檔")
		case "/raw/o/r/main/a.go":
			send("text/plain", "package a")
		case "/api/repos/o/r":
			send("application/json", `{"full_name":"o/r","description":"一個工具","language":"Go"}`)
		case "/api/repos/o/r/contents":
			send("application/json", `[{"name":"cmd","type":"dir"},{"name":"go.mod","type":"file"}]`)
		case "/api/repos/o/r/readme":
			if !strings.Contains(r.Header.Get("Accept"), "raw") || r.Header.Get("User-Agent") != "Dixi" {
				t.Error("標頭不對")
			}
			send("text/plain", "# 讀我")
		default:
			w.WriteHeader(404)
		}
	}))
	defer web.Close()
	ctx := context.Background()
	if a := Read(ctx, web.URL+"/page"); !strings.Contains(a.Why, "自己電腦") || a.Text != "" {
		t.Errorf("本機位址不該讀：%+v", a)
	}
	AllowLocal = true
	gh, api, raw := GitHub, GitHubAPI, GitHubRaw
	GitHub, GitHubAPI, GitHubRaw = web.URL, web.URL+"/api", web.URL+"/raw"
	defer func() { AllowLocal, GitHub, GitHubAPI, GitHubRaw = false, gh, api, raw }()

	for path, want := range map[string][]string{
		"/page":               {"標題：小工具", "簡介：簡單介紹", "安裝", "下載 一下 就好", "- 快", "go run .\ngo test"},
		"/big5":               {"中文"},
		"/long":               {"後面太長，省略了"},
		"/o/r":                {"儲存庫：o/r", "簡介：一個工具", "最上層的檔案：cmd/、go.mod", "# 讀我"},
		"/o/r/blob/main/a.go": {"package a"},
	} {
		a := Read(ctx, web.URL+path)
		for _, w := range want {
			if a.Why != "" || !strings.Contains(a.Text, w) {
				t.Errorf("%s 沒有「%s」：%q %.500s", path, w, a.Why, a.Text)
			}
		}
		for _, no := range []string{"選單", "頁尾", "bad()", "x{}"} {
			if strings.Contains(a.Text, no) {
				t.Errorf("%s 不該有「%s」", path, no)
			}
		}
		if !a.Web || len(a.Text) > voice.MaxFile+100 {
			t.Errorf("%s：%d", path, len(a.Text))
		}
	}
	for path, why := range map[string]string{"/empty": "抓不到文字", "/png": "不是文字網頁", "/no": "不讓讀", "/gone": "找不到", "/x/private": "找不到"} {
		if a := Read(ctx, web.URL+path); !strings.Contains(a.Why, why) || a.Text != "" {
			t.Errorf("%s 要說「%s」：%+v", path, why, a)
		}
	}
}

// 設 DIXI_LIVE_WEB=1 才真的連出去，讀公開的網頁。
func TestLive(t *testing.T) {
	if os.Getenv("DIXI_LIVE_WEB") == "" {
		t.Skip("沒有設 DIXI_LIVE_WEB")
	}
	for _, u := range []string{"https://go.dev/doc/", "https://github.com/golang/example"} {
		a := Read(context.Background(), u)
		t.Logf("%s：%s %q\n%.600s", u, voice.SizeName(a.Size), a.Why, a.Text)
		if a.Why != "" {
			t.Fail()
		}
	}
}
