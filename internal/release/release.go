// Package release 去 GitHub 看 Dixi 有沒有新版。只讀公開的版本資訊，不送任何你的資料。
package release

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// Repo 是發版的地方。
const Repo = "sao-coding/dixi"

// API 是查最新版的網址，測試時可以換掉。
var API = "https://api.github.com/repos/" + Repo + "/releases/latest"

// Page 是所有版本的下載頁，查不到單一版本的網址時用。
const Page = "https://github.com/" + Repo + "/releases/latest"

// Latest 是 GitHub 上最新的一版。
type Latest struct {
	Version string // 不含 v，例如 0.2.0
	URL     string // 那一版的下載頁
	Notes   string // 改版紀錄（Markdown）
}

// Check 查最新版；比 current 新才回傳，一樣或比較舊是 nil。
func Check(ctx context.Context, current string) (*Latest, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, API, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Dixi")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub %s", res.Status)
	}
	var got struct {
		Tag   string `json:"tag_name"`
		URL   string `json:"html_url"`
		Body  string `json:"body"`
		Draft bool   `json:"draft"`
		Pre   bool   `json:"prerelease"`
	}
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
		return nil, err
	}
	v := strings.TrimPrefix(got.Tag, "v")
	if got.Draft || got.Pre || !Newer(v, current) {
		return nil, nil
	}
	url := got.URL
	if !strings.HasPrefix(url, "https://github.com/") {
		url = Page
	}
	return &Latest{Version: v, URL: url, Notes: got.Body}, nil
}

// Newer 是 a 的版本號比 b 大。看不懂的版本號當作不比較新。
func Newer(a, b string) bool {
	x, ok1 := parts(a)
	y, ok2 := parts(b)
	if !ok1 || !ok2 {
		return false
	}
	for i := range 3 {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

func parts(v string) (out [3]int, ok bool) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	v, _, _ = strings.Cut(v, "-")
	v, _, _ = strings.Cut(v, "+")
	ps := strings.Split(v, ".")
	if len(ps) == 0 || len(ps) > 3 {
		return out, false
	}
	for i, p := range ps {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
