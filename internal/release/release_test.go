package release

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.2.0", "0.1.1", true},
		{"v0.10.0", "0.9.9", true},
		{"0.1.1", "0.1.1", false},
		{"0.1.0", "0.1.1", false},
		{"1.0.0", "0.99.0", true},
		{"0.2", "0.1.9", true},
		{"0.2.0-rc.1", "0.1.1", true},
		{"", "0.1.1", false},
		{"0.2.0", "", false},
		{"abc", "0.1.0", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v，應該是 %v", c.a, c.b, got, c.want)
		}
	}
}

func TestCheck(t *testing.T) {
	body := `{"tag_name":"v0.2.0","html_url":"https://github.com/sao-coding/dixi/releases/tag/v0.2.0","body":"- new"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "Dixi" {
			t.Errorf("User-Agent 是 %q", r.Header.Get("User-Agent"))
		}
		w.Write([]byte(body))
	}))
	defer srv.Close()
	old := API
	API = srv.URL
	defer func() { API = old }()

	got, err := Check(context.Background(), "0.1.1")
	if err != nil || got == nil || got.Version != "0.2.0" || got.URL != "https://github.com/sao-coding/dixi/releases/tag/v0.2.0" || got.Notes != "- new" {
		t.Fatalf("有新版卻沒查到：%+v %v", got, err)
	}
	if got, err := Check(context.Background(), "0.2.0"); err != nil || got != nil {
		t.Fatalf("已經是最新版卻說有新版：%+v %v", got, err)
	}

	body = `{"tag_name":"v0.3.0","html_url":"https://evil.example/x"}`
	if got, _ := Check(context.Background(), "0.1.1"); got == nil || got.URL != Page {
		t.Fatalf("不是 GitHub 的網址要換成下載頁：%+v", got)
	}
	body = `{"tag_name":"v0.3.0","draft":true}`
	if got, _ := Check(context.Background(), "0.1.1"); got != nil {
		t.Fatalf("草稿不算新版：%+v", got)
	}
}
