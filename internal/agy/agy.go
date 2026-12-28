// Package agy 用電腦上已經登入的 Antigravity CLI（agy）跟 AI 對話，不需要 API key。
package agy

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"dixi/internal/scratch"
)

const (
	Writer  = "gemini-4-neon-medium" // 寫檔案
	Chatter = "gemini-4-neon-low"    // 聊天，速度優先
)

var ErrMissing = errors.New("這台電腦找不到 Antigravity（agy）。請先安裝並登入，再回來按一次。")

// Find 回傳 agy 的位置，找不到就是空字串。
func Find() string {
	if p := os.Getenv("TONE_AGY"); p != "" { // 測試用的替身
		return p
	}
	if p, err := exec.LookPath("agy"); err == nil {
		return p
	}
	p := filepath.Join(os.Getenv("LOCALAPPDATA"), "agy", "bin", "agy.exe")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return ""
}

// Session 是一段連續的對話：程式一直開著，第二句起約三秒就回。
type Session struct {
	cmd    *exec.Cmd
	in     io.WriteCloser
	out    *bufio.Reader
	cancel context.CancelFunc
	dir    string
	errs   strings.Builder
}

type event struct {
	Event string `json:"event"`
	Step  struct {
		Type  string `json:"step_type"`
		Delta string `json:"text_delta"`
	} `json:"step_update"`
	Result struct {
		Status   string `json:"status"`
		Response string `json:"response"`
		Error    string `json:"error"`
	} `json:"result"`
}

func Start(model string) (*Session, error) {
	bin := Find()
	if bin == "" {
		return nil, ErrMissing
	}
	// 在空資料夾、沙箱裡跑，AI 看不到這台電腦上的其他檔案。
	dir, err := scratch.Make("dixi")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Session{cancel: cancel, dir: dir}
	s.cmd = exec.CommandContext(ctx, bin, "--model", model, "--sandbox", "--disable-slash-commands", "--input-format", "stream-json", "--output-format", "stream-json", "--print=")
	s.cmd.Dir = dir
	s.cmd.Stderr = &s.errs
	s.cmd.WaitDelay = 2 * time.Second
	hideWindow(s.cmd)
	if s.in, err = s.cmd.StdinPipe(); err == nil {
		var out io.ReadCloser
		if out, err = s.cmd.StdoutPipe(); err == nil {
			s.out = bufio.NewReaderSize(out, 1<<16)
			err = s.cmd.Start()
		}
	}
	if err != nil {
		cancel()
		os.RemoveAll(dir)
		return nil, fmt.Errorf("Antigravity 打不開：%w", err)
	}
	return s, nil
}

// Ask 送一句話並等完整回覆。partial 會收到目前為止的文字，可以是 nil。
func (s *Session) Ask(ctx context.Context, text string, partial func(string)) (string, error) {
	stop := context.AfterFunc(ctx, s.cancel)
	defer stop()
	msg := map[string]any{"event": "user", "message": map[string]string{"role": "user", "content": text}}
	if err := json.NewEncoder(s.in).Encode(msg); err != nil {
		return "", s.fail(ctx, "")
	}
	soFar := ""
	for {
		line, err := s.out.ReadBytes('\n')
		if err != nil {
			return "", s.fail(ctx, "")
		}
		var e event
		if json.Unmarshal(line, &e) != nil {
			continue
		}
		switch e.Event {
		case "step_update":
			if e.Step.Type == "agent_response" && e.Step.Delta != "" {
				if soFar += e.Step.Delta; partial != nil {
					partial(soFar)
				}
			}
		case "result":
			if e.Result.Status != "SUCCESS" {
				return "", s.fail(ctx, e.Result.Error)
			}
			r := strings.TrimSpace(e.Result.Response)
			if r == "" {
				r = strings.TrimSpace(soFar)
			}
			if r == "" {
				return "", errors.New("AI 沒有回答，請再試一次")
			}
			return r, nil
		}
	}
}

func (s *Session) fail(ctx context.Context, why string) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errors.New("等太久了，AI 沒有回應。請再試一次。")
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if why == "" {
		s.cancel()
		s.cmd.Wait() // 等結束後 errs 才是完整的
		why = strings.TrimSpace(s.errs.String())
	}
	l := strings.ToLower(why)
	switch {
	case strings.Contains(l, "login") || strings.Contains(l, "sign in") || strings.Contains(l, "auth"):
		return errors.New("Antigravity 還沒登入。請先打開它登入，再回來按一次。")
	case strings.Contains(l, "quota") || strings.Contains(l, "rate limit") || strings.Contains(l, "exhausted"):
		return errors.New("Antigravity 的使用額度用完了，請晚點再試。")
	case why == "":
		return errors.New("Antigravity 中途停止了，請再試一次。")
	}
	if r := []rune(why); len(r) > 200 {
		why = string(r[:200]) + "…"
	}
	return errors.New("Antigravity 回報錯誤：" + why)
}

func (s *Session) Close() {
	s.in.Close()
	s.cancel()
	s.cmd.Wait()
	os.RemoveAll(s.dir)
}

// Model 是 Antigravity 能用的一個模型。
type Model struct{ ID, Name string }

// Models 問 Antigravity 現在有哪些模型可以用。
func Models(ctx context.Context) ([]Model, error) {
	bin := Find()
	if bin == "" {
		return nil, ErrMissing
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "models")
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var ms []Model
	for _, l := range strings.Split(string(out), "\n") {
		if id, name, ok := strings.Cut(strings.TrimSpace(l), "\t"); ok {
			ms = append(ms, Model{strings.TrimSpace(id), strings.TrimSpace(name)})
		}
	}
	return ms, nil
}
