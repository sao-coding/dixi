// Package claudecli 用電腦上已經登入的 Claude Code（claude -p）跟 AI 對話，不需要 API key。
package claudecli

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
	"slices"
	"strconv"
	"strings"
	"time"

	"dixi/internal/scratch"
)

const (
	Writer  = "opus"   // 寫檔案
	Chatter = "sonnet" // 聊天，比較快
)

// Models 是可以選的模型別名，claude 自己會換成當下最新的版本。
var Models = []struct{ ID, Name string }{
	{"haiku", "Claude Haiku（最快）"},
	{"opus", "Claude Opus（寫得最細）"},
	{"sonnet", "Claude Sonnet"},
}

var ErrMissing = errors.New("這台電腦找不到 Claude Code。請先安裝並登入；已經裝了的話，到「設定」按「選位置」指給 Dixi。")

// Find 回傳 claude 的位置，找不到就是空字串。chosen 是使用者在設定裡手動選的，可以是空的。
func Find(chosen string) string {
	if p := os.Getenv("TONE_CLAUDE"); p != "" { // 測試用的替身；指到不存在的檔案就是「沒裝」
		return file(p)
	}
	if p := file(chosen); p != "" {
		return p
	}
	if p, err := exec.LookPath("claude"); err == nil {
		return p
	}
	home, _ := os.UserHomeDir()
	for _, p := range []string{
		filepath.Join(home, ".local", "bin", "claude.exe"), // 官方安裝程式
		filepath.Join(home, ".local", "bin", "claude"),
		under(os.Getenv("APPDATA"), "npm", "claude.cmd"),
	} {
		if p = file(p); p != "" {
			return p
		}
	}
	// Orca 自己帶的那一份，資料夾名稱是版本號，挑最新的。
	return newest(under(os.Getenv("APPDATA"), "orca", "agent-runtimes", "claude"))
}

// under 在 root 底下接路徑；root 是空的就不要變成相對路徑。
func under(root string, parts ...string) string {
	if root == "" {
		return ""
	}
	return filepath.Join(append([]string{root}, parts...)...)
}

func file(p string) string {
	if p == "" {
		return ""
	}
	if st, err := os.Stat(p); err != nil || st.IsDir() {
		return ""
	}
	return p
}

// newest 是 dir/<版本>/claude.exe 裡版本最新、而且檔案真的在的那一個。
func newest(dir string) string {
	if dir == "" {
		return ""
	}
	es, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var vs []string
	for _, e := range es {
		if e.IsDir() {
			vs = append(vs, e.Name())
		}
	}
	slices.SortFunc(vs, func(a, b string) int { return slices.Compare(version(b), version(a)) })
	for _, v := range vs {
		if p := file(filepath.Join(dir, v, "claude.exe")); p != "" {
			return p
		}
	}
	return ""
}

func version(s string) (out []int) {
	for _, x := range strings.Split(s, ".") {
		n, _ := strconv.Atoi(x)
		out = append(out, n)
	}
	return out
}

// system 換掉 Claude Code 原本寫程式用的系統提示。要做什麼全寫在送出的訊息裡。
// 只用中文和全形標點：claude 是 .cmd 時，參數會經過 cmd.exe。
const system = "你在 Dixi 這個寫作工具裡。照使用者訊息裡的說明做，只輸出它要的內容。"

// Args 是啟動 claude 的參數。web 是只開讀網頁的兩個工具，否則一個工具都不開。
func Args(model string, web bool) []string {
	a := []string{
		"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--include-partial-messages",
		"--model", model,
		"--system-prompt", system,
		// 不載入使用者自己的東西：CLAUDE.md、hooks、skills、外掛、MCP、設定檔。登入照常。
		"--safe-mode", "--strict-mcp-config", "--setting-sources", "", "--disable-slash-commands", "--no-chrome",
		// 對話不存到電腦上；沒有事先允許的動作一律拒絕。
		"--no-session-persistence", "--permission-mode", "dontAsk",
	}
	if web {
		return append(a, "--tools", web1, "--allowedTools", web1)
	}
	return append(a, "--tools", "")
}

const web1 = "WebFetch,WebSearch"

// Session 是一段連續的對話：程式一直開著。
type Session struct {
	cmd    *exec.Cmd
	in     io.WriteCloser
	out    *bufio.Reader
	cancel context.CancelFunc
	dir    string
	web    bool
	errs   strings.Builder
}

type event struct {
	Type    string   `json:"type"`
	Subtype string   `json:"subtype"`
	Tools   []string `json:"tools"`
	Event   struct {
		Type  string `json:"type"`
		Delta struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"delta"`
	} `json:"event"`
	Parent  string `json:"parent_tool_use_id"`
	IsError bool   `json:"is_error"`
	Result  string `json:"result"`
}

// Start 開一段對話。bin 是 Find 找到的位置。
func Start(bin, model string, web bool) (*Session, error) {
	if bin == "" {
		return nil, ErrMissing
	}
	// 在自己的空資料夾裡跑，沒有任何專案的東西可以讀。
	dir, err := scratch.Make("dixi")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Session{cancel: cancel, dir: dir, web: web}
	s.cmd = exec.CommandContext(ctx, bin, Args(model, web)...)
	s.cmd.Dir = dir
	s.cmd.Env = clean(os.Environ())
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
		return nil, fmt.Errorf("Claude Code 打不開：%w", err)
	}
	return s, nil
}

// clean 拿掉「我正在另一個 Claude Code 裡面」的記號，從那種終端機開 Dixi 才不會混在一起。登入用的不動。
func clean(env []string) []string {
	return slices.DeleteFunc(env, func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		switch strings.ToUpper(k) {
		case "CLAUDECODE", "CLAUDE_CODE_CHILD_SESSION", "CLAUDE_CODE_SESSION_ID", "CLAUDE_CODE_ENTRYPOINT",
			"CLAUDE_CODE_MESSAGING_SOCKET", "CLAUDE_CODE_MESSAGING_TOKEN", "CLAUDE_EFFORT":
			return true
		}
		return false
	})
}

// Ask 送一句話並等完整回覆。partial 會收到目前為止的文字，可以是 nil。
func (s *Session) Ask(ctx context.Context, text string, partial func(string)) (string, error) {
	stop := context.AfterFunc(ctx, s.cancel)
	defer stop()
	msg := map[string]any{"type": "user", "message": map[string]string{"role": "user", "content": text}}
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
		switch e.Type {
		case "system":
			// 保險：claude 回報開了不該開的工具就停下來。
			if e.Subtype == "init" {
				for _, t := range e.Tools {
					if !s.web || !slices.Contains(strings.Split(web1, ","), t) {
						s.cancel()
						return "", errors.New("Claude Code 開了 Dixi 沒有允許的工具，先停下來了。請更新 Claude Code 再試。")
					}
				}
			}
		case "stream_event":
			if e.Parent != "" {
				continue
			}
			switch {
			case e.Event.Type == "message_start": // 查完網頁會另起一段，之前的「我看一下」不算成品
				soFar = ""
			case e.Event.Delta.Type == "text_delta" && e.Event.Delta.Text != "":
				if soFar += e.Event.Delta.Text; partial != nil {
					partial(soFar)
				}
			}
		case "result":
			if e.IsError || e.Subtype != "success" {
				why := e.Result
				if why == "" {
					why = e.Subtype
				}
				return "", s.fail(ctx, why)
			}
			r := strings.TrimSpace(e.Result)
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
	return Explain(why)
}

// Explain 把 claude 回報的錯誤換成看得懂、知道怎麼辦的話。
func Explain(why string) error {
	l := strings.ToLower(why)
	has := func(ss ...string) bool {
		return slices.ContainsFunc(ss, func(x string) bool { return strings.Contains(l, x) })
	}
	switch {
	case has("/login", "log in", "logged in", "authenticat", "api key", "oauth", "401"):
		return errors.New("Claude Code 還沒登入。請先打開終端機執行 claude，照畫面登入，再回來按一次。")
	case has("usage limit", "hit your limit", "session limit", "weekly limit", "rate limit", "rate_limit", "quota", "credit balance", "429"):
		return errors.New("Claude Code 的使用額度用完了，請晚點再試，或到「設定」換成另一個 AI。")
	case has("unknown option", "unknown argument"):
		return errors.New("這台電腦的 Claude Code 版本太舊了。請更新（執行 claude update）再試。")
	case has("selected model", "model not found", "invalid model"):
		return errors.New("這個模型現在用不了。請到「設定」換一個模型。")
	case has("overloaded", "529"):
		return errors.New("Claude 現在太忙了，請晚點再試。")
	case why == "":
		return errors.New("Claude Code 中途停止了，請再試一次。")
	}
	if r := []rune(why); len(r) > 200 {
		why = string(r[:200]) + "…"
	}
	return errors.New("Claude Code 回報錯誤：" + why)
}

func (s *Session) Close() {
	s.in.Close()
	s.cancel()
	s.cmd.Wait()
	os.RemoveAll(s.dir)
}

// Is 看 p 是不是 Claude Code，使用者手動選檔案時用。
func Is(p string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, p, "--version")
	cmd.Env = clean(os.Environ())
	cmd.WaitDelay = 2 * time.Second
	hideWindow(cmd)
	out, err := cmd.Output()
	return err == nil && strings.Contains(string(out), "Claude Code")
}
