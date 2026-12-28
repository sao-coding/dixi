package claudecli_test

import (
	"context"
	"os"
	"testing"
	"time"

	"dixi/internal/claudecli"
)

// 用虛構的一句話真的跟 Claude 說話：TONE_LIVE=1 go test ./internal/claudecli -run Live -v
func TestLive(t *testing.T) {
	if os.Getenv("TONE_LIVE") == "" {
		t.Skip("沒有設定 TONE_LIVE")
	}
	bin := claudecli.Find("")
	t.Log("找到", bin)
	s, err := claudecli.Start(bin, claudecli.Chatter, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	start, n := time.Now(), 0
	out, err := s.Ask(ctx, "請試著用工具列出目前資料夾的檔案。如果你沒有任何工具可以用，就只回「沒有工具」，然後換行寫一句二十個字左右的虛構爬山邀約。", func(string) { n++ })
	t.Logf("花了 %.1f 秒，串流更新 %d 次，回覆：%q", time.Since(start).Seconds(), n, out)
	if err != nil {
		t.Fatal(err)
	}
}
